/**
 * Network fetches for the image pipeline.
 *
 * Image URLs come from a language model, so every hop is checked against the
 * private-address space (SSRF), bodies are capped, and the decoded type comes
 * from magic bytes rather than a trusting `content-type`.
 *
 * @module dsh-qq/image-fetch
 */

import { lookup } from 'node:dns/promises'

const USER_AGENT = 'Mozilla/5.0 (compatible; dsh-qq/1.0; +https://github.com/deepseek-ai/dsh)'
const DEFAULT_TIMEOUT_MS = 15_000
const MAX_REDIRECTS = 3

const PRIVATE_V4 = /^(0\.|10\.|127\.|169\.254\.|172\.(1[6-9]|2\d|3[01])\.|192\.168\.|198\.1[89]\.|100\.(6[4-9]|[7-9]\d|1[01]\d|12[0-7])\.)/
const PRIVATE_V6 = /^(::1$|::ffff:127\.|f[cd][0-9a-f]{2}:|fe80:)/i

/** Whether one literal address or hostname is not routable on the public internet. */
export function isPrivateHost(host) {
  const value = String(host ?? '').trim().toLowerCase().replace(/^\[|\]$/g, '')
  if (!value) return true
  if (value === 'localhost' || value.endsWith('.localhost') || value.endsWith('.local')) return true
  if (/^\d+\.\d+\.\d+\.\d+$/.test(value)) return PRIVATE_V4.test(value) || value === '255.255.255.255'
  if (value.includes(':')) return PRIVATE_V6.test(value)
  return false
}

/** Validate a URL and reject anything pointing inside the host or a private network. */
export async function assertPublicUrl(raw) {
  let url
  try {
    url = new URL(String(raw ?? ''))
  } catch {
    throw new Error(`invalid url: ${String(raw ?? '').slice(0, 120)}`)
  }
  if (url.protocol !== 'http:' && url.protocol !== 'https:') throw new Error(`unsupported protocol: ${url.protocol}`)
  if (url.username || url.password) throw new Error('credentials in urls are not allowed')
  if (isPrivateHost(url.hostname)) throw new Error(`blocked host: ${url.hostname}`)
  const addresses = await lookup(url.hostname, { all: true }).catch(() => [])
  for (const entry of addresses) {
    if (isPrivateHost(entry.address)) throw new Error(`blocked address for ${url.hostname}: ${entry.address}`)
  }
  return url
}

/** Identify an image from its first bytes. */
export function sniffImage(buffer) {
  if (!buffer || buffer.length < 4) return undefined
  if (buffer[0] === 0xff && buffer[1] === 0xd8 && buffer[2] === 0xff) return 'jpg'
  if (buffer[0] === 0x89 && buffer[1] === 0x50 && buffer[2] === 0x4e && buffer[3] === 0x47) return 'png'
  if (buffer[0] === 0x47 && buffer[1] === 0x49 && buffer[2] === 0x46 && buffer[3] === 0x38) return 'gif'
  if (buffer.length >= 12 && buffer.toString('latin1', 0, 4) === 'RIFF' && buffer.toString('latin1', 8, 12) === 'WEBP') return 'webp'
  if (buffer[0] === 0x42 && buffer[1] === 0x4d) return 'bmp'
  return undefined
}

/** Read a response body with a hard byte cap. */
async function readCapped(response, maxBytes) {
  const chunks = []
  let total = 0
  for await (const chunk of response.body ?? []) {
    total += chunk.length
    if (total > maxBytes) throw new Error(`response larger than ${Math.round(maxBytes / 1024)}KB`)
    chunks.push(Buffer.from(chunk))
  }
  return Buffer.concat(chunks)
}

/** Follow up to {@link MAX_REDIRECTS} hops, re-validating every target. */
async function fetchFollow(rawUrl, { headers, timeoutMs, maxBytes, signal }) {
  let current = await assertPublicUrl(rawUrl)
  for (let hop = 0; hop <= MAX_REDIRECTS; hop++) {
    const controller = new AbortController()
    const timer = setTimeout(() => controller.abort(new Error('timeout')), timeoutMs)
    timer.unref?.()
    const onAbort = () => controller.abort(signal?.reason)
    signal?.addEventListener('abort', onAbort, { once: true })
    try {
      const response = await fetch(current, {
        redirect: 'manual',
        signal: controller.signal,
        headers: { 'user-agent': USER_AGENT, accept: '*/*', ...headers },
      })
      if (response.status >= 300 && response.status < 400) {
        const location = response.headers.get('location')
        if (!location) throw new Error(`redirect without location from ${current.href}`)
        current = await assertPublicUrl(new URL(location, current).href)
        continue
      }
      if (!response.ok) throw new Error(`http ${response.status} from ${current.href}`)
      const data = await readCapped(response, maxBytes)
      return { data, contentType: response.headers.get('content-type') || '', url: current.href }
    } finally {
      clearTimeout(timer)
      signal?.removeEventListener('abort', onAbort)
    }
  }
  throw new Error(`too many redirects for ${rawUrl}`)
}

/**
 * Download one image.
 * @returns {Promise<{ data: Buffer, ext: string, contentType: string, url: string }>}
 */
export async function downloadImage(rawUrl, { maxBytes = 20 * 1024 * 1024, timeoutMs = DEFAULT_TIMEOUT_MS, signal } = {}) {
  const result = await fetchFollow(rawUrl, { headers: { accept: 'image/*,*/*;q=0.8' }, timeoutMs, maxBytes, signal })
  const ext = sniffImage(result.data)
  if (!ext) throw new Error(`not an image: ${result.contentType || 'unknown type'}`)
  // The declared content-type is often wrong (or generic); report the bytes.
  return { ...result, ext, contentType: `image/${ext === 'jpg' ? 'jpeg' : ext}` }
}

/** Fetch one HTML page for image extraction. */
export async function fetchPage(rawUrl, { maxBytes = 2 * 1024 * 1024, timeoutMs = DEFAULT_TIMEOUT_MS, signal } = {}) {
  const result = await fetchFollow(rawUrl, {
    headers: { accept: 'text/html,application/xhtml+xml;q=0.9,*/*;q=0.8' },
    timeoutMs,
    maxBytes,
    signal,
  })
  const type = result.contentType.toLowerCase()
  if (type && !type.includes('html') && !type.startsWith('text/')) {
    throw new Error(`not an html page: ${result.contentType}`)
  }
  return { html: result.data.toString('utf8'), url: result.url }
}

/**
 * Read pixel dimensions from an image header.
 * @param {Buffer} buffer - at least the image header bytes.
 * @returns {{ width: number, height: number } | undefined}
 */
export function sniffSize(buffer) {
  if (!buffer || buffer.length < 24) return undefined
  const kind = sniffImage(buffer)
  if (kind === 'png') {
    return { width: buffer.readUInt32BE(16), height: buffer.readUInt32BE(20) }
  }
  if (kind === 'gif') {
    return { width: buffer.readUInt16LE(6), height: buffer.readUInt16LE(8) }
  }
  if (kind === 'webp') {
    const chunk = buffer.toString('latin1', 12, 16)
    if (chunk === 'VP8X') {
      const width = 1 + buffer.readUIntLE(24, 3)
      const height = 1 + buffer.readUIntLE(27, 3)
      return { width, height }
    }
    if (chunk === 'VP8 ') {
      return { width: buffer.readUInt16LE(26) & 0x3fff, height: buffer.readUInt16LE(28) & 0x3fff }
    }
    return undefined
  }
  if (kind === 'jpg') {
    let offset = 2
    while (offset + 9 < buffer.length) {
      if (buffer[offset] !== 0xff) { offset += 1; continue }
      const marker = buffer[offset + 1]
      const length = buffer.readUInt16BE(offset + 2)
      if (marker >= 0xc0 && marker <= 0xc3) {
        return { width: buffer.readUInt16BE(offset + 7), height: buffer.readUInt16BE(offset + 5) }
      }
      offset += 2 + length
    }
  }
  return undefined
}

/**
 * Download just enough of a remote image to read its dimensions.
 * @returns {Promise<{ width: number, height: number } | undefined>}
 */
export async function probeImageSize(rawUrl, { timeoutMs = 8000, maxBytes = 1024 * 1024, signal } = {}) {
  try {
    const result = await fetchFollow(rawUrl, {
      headers: { accept: 'image/*,*/*;q=0.8' },
      timeoutMs,
      maxBytes,
      signal,
    })
    return sniffSize(result.data)
  } catch {
    return undefined
  }
}
