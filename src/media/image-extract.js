/**
 * Extract plausible image URLs from one HTML page.
 *
 * DeepSeek search returns page URLs, not image URLs, so "find an image" means
 * fetch a page and rank its declared images. No DOM library is available in the
 * plugin (and pulling one in for three regex passes is not worth it), so this
 * module scans Open Graph / Twitter / JSON-LD metadata and `<img>` tags.
 *
 * @module dsh-qq/image-extract
 */

const META_KEYS = new Map([
  ['og:image', 100],
  ['og:image:url', 100],
  ['og:image:secure_url', 100],
  ['twitter:image', 90],
  ['twitter:image:src', 90],
])

/** Read one attribute from a raw tag, tolerating odd quoting. */
export function attr(tag, name) {
  const match = new RegExp(`\\b${name}\\s*=\\s*(?:"([^"]*)"|'([^']*)'|([^\\s>]+))`, 'i').exec(tag)
  return match ? (match[1] ?? match[2] ?? match[3] ?? '').trim() : ''
}

/** Absolute http(s) URL, or undefined when the reference is unusable. */
export function resolveImageUrl(raw, baseUrl) {
  const value = String(raw ?? '').trim()
  if (!value || /^(data|blob|javascript):/i.test(value)) return undefined
  let url
  try {
    url = new URL(value, baseUrl)
  } catch {
    return undefined
  }
  if (!/^https?:$/.test(url.protocol)) return undefined
  if (/[<>\s]|&lt;|&gt;/.test(url.href)) return undefined
  const lower = url.href.toLowerCase()
  if (/\.svg($|\?)/.test(lower)) return undefined
  if (/(^|\/)(1x1|pixel|spacer|blank)\.(gif|png)/.test(lower)) return undefined
  if (/(doubleclick|google-analytics|googletagmanager|scorecardresearch)\./.test(url.hostname)) return undefined
  return url.href
}

/** Largest candidate from a `srcset` value, falling back to its first URL. */
function pickFromSrcset(srcset) {
  const entries = String(srcset ?? '')
    .split(',')
    .map(part => part.trim().split(/\s+/))
    .filter(([url]) => Boolean(url))
    .map(([url, descriptor]) => ({ url, weight: Number.parseFloat(descriptor) || 0 }))
  if (entries.length === 0) return undefined
  entries.sort((a, b) => b.weight - a.weight)
  return entries[0].url
}

/** Collect `"image"` values from JSON-LD blocks. */
function jsonLdImages(html) {
  const found = []
  for (const match of html.matchAll(/<script\b[^>]*type\s*=\s*["']application\/ld\+json["'][^>]*>([\s\S]*?)<\/script>/gi)) {
    let data
    try {
      data = JSON.parse(match[1])
    } catch {
      continue
    }
    const walk = node => {
      if (typeof node === 'string') return
      if (Array.isArray(node)) {
        for (const item of node) walk(item)
        return
      }
      if (!node || typeof node !== 'object') return
      const image = node.image
      if (typeof image === 'string') found.push(image)
      else if (Array.isArray(image)) for (const item of image) if (typeof item === 'string') found.push(item)
      else if (image && typeof image === 'object' && typeof image.url === 'string') found.push(image.url)
      for (const value of Object.values(node)) if (value && typeof value === 'object') walk(value)
    }
    walk(data)
  }
  return found
}

/**
 * Rank image candidates found on a page.
 * @param {string} html - page source.
 * @param {string} baseUrl - page URL used to resolve relative references.
 * @param {number} limit - maximum candidates to return.
 * @returns {{ url: string, score: number, source: string, width?: number, height?: number }[]}
 */
export function extractImageCandidates(html, baseUrl, limit = 8) {
  const scored = new Map()
  const add = (raw, score, source, size = {}) => {
    const url = resolveImageUrl(raw, baseUrl)
    if (!url) return
    const previous = scored.get(url)
    if (previous && previous.score >= score) return
    scored.set(url, { url, score, source, ...size })
  }

  for (const tag of String(html ?? '').match(/<meta\b[^>]*>/gi) ?? []) {
    const key = (attr(tag, 'property') || attr(tag, 'name')).toLowerCase()
    const score = META_KEYS.get(key)
    if (score === undefined) continue
    add(attr(tag, 'content'), score, key)
  }

  for (const tag of String(html ?? '').match(/<link\b[^>]*>/gi) ?? []) {
    if ((attr(tag, 'rel') || '').toLowerCase() !== 'image_src') continue
    add(attr(tag, 'href'), 80, 'image_src')
  }

  for (const raw of jsonLdImages(String(html ?? ''))) add(raw, 70, 'json-ld')

  for (const tag of String(html ?? '').match(/<img\b[^>]*>/gi) ?? []) {
    const width = Number.parseInt(attr(tag, 'width'), 10) || 0
    const height = Number.parseInt(attr(tag, 'height'), 10) || 0
    const size = width > 0 && height > 0 ? { width, height } : {}
    // Declared dimensions are a weak signal; tiny images are almost always UI chrome.
    const areaScore = width > 0 && height > 0 ? Math.min(60, Math.round((width * height) / 5000)) : 0
    if (width > 0 && width < 64) continue
    if (height > 0 && height < 64) continue
    const srcset = pickFromSrcset(attr(tag, 'srcset'))
    add(attr(tag, 'data-src') || attr(tag, 'data-original') || srcset || attr(tag, 'src'), 40 + areaScore, 'img', size)
  }

  return [...scored.values()]
    .sort((a, b) => b.score - a.score)
    .slice(0, Math.max(0, limit))
}
