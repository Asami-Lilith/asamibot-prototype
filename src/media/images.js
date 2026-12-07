/**
 * Per-chat image store: numbered files, a byte budget, and age-based cleanup.
 *
 * History records keep only a relative `imageRef`; the bytes live under
 * `<chat>/images/`. The DSH agent is read-only, so it may read a surviving
 * image but never writes or deletes one.
 *
 * @module dsh-qq/images
 */

import { createHash } from 'node:crypto'
import { existsSync, mkdirSync, readFileSync, renameSync, statSync, unlinkSync, writeFileSync } from 'node:fs'
import { extname, join } from 'node:path'

const DEFAULT_MAX_BYTES = 100 * 1024 * 1024
const DEFAULT_MAX_AGE_DAYS = 30
const MAX_IMAGE_BYTES = 20 * 1024 * 1024
const INDEX_NAME = 'index.json'
const PRUNED_NAME = 'pruned.jsonl'

const EXTENSIONS = {
  'image/jpeg': 'jpg',
  'image/jpg': 'jpg',
  'image/png': 'png',
  'image/gif': 'gif',
  'image/webp': 'webp',
  'image/bmp': 'bmp',
}

function imagesDir(chatDir) {
  return join(chatDir, 'images')
}

function indexPath(chatDir) {
  return join(imagesDir(chatDir), INDEX_NAME)
}

/** Read the image index, tolerating a missing or corrupt file. */
export function loadImageIndex(chatDir) {
  const path = indexPath(chatDir)
  if (!existsSync(path)) return { version: 1, images: [] }
  try {
    const parsed = JSON.parse(readFileSync(path, 'utf8'))
    if (parsed && Array.isArray(parsed.images)) return { version: 1, images: parsed.images }
  } catch {
    // The history still holds the references; a corrupt index only disables pruning.
  }
  return { version: 1, images: [] }
}

function saveImageIndex(chatDir, index) {
  const dir = imagesDir(chatDir)
  mkdirSync(dir, { recursive: true })
  const temp = join(dir, `${INDEX_NAME}.tmp-${process.pid}`)
  writeFileSync(temp, `${JSON.stringify({ version: 1, images: index.images }, null, 2)}\n`, 'utf8')
  renameSync(temp, indexPath(chatDir))
}

export function totalImageBytes(chatDir) {
  return loadImageIndex(chatDir).images
    .filter(entry => !entry.pruned)
    .reduce((sum, entry) => sum + (Number(entry.bytes) || 0), 0)
}

function extensionFor(contentType, filename) {
  const byType = EXTENSIONS[String(contentType || '').toLowerCase()]
  if (byType) return byType
  const byName = extname(String(filename || '')).replace('.', '').toLowerCase()
  return /^[a-z0-9]{1,5}$/.test(byName) ? byName : 'bin'
}

/** Whether one QQ attachment looks like an image we should download. */
export function isImageAttachment(attachment) {
  const type = String(attachment?.content_type || '').toLowerCase()
  if (type.startsWith('image/')) return true
  return /\.(png|jpe?g|gif|webp|bmp)$/i.test(String(attachment?.filename || ''))
}

/**
 * Download and store one incoming image.
 * @returns {Promise<{ref: string, bytes: number, width?: number, height?: number} | null>}
 */
export async function storeIncomingImage(chatDir, { seq, attachment, at = new Date().toISOString() }) {
  if (!isImageAttachment(attachment) || !attachment?.url) return null
  const declared = Number(attachment.size) || 0
  if (declared > MAX_IMAGE_BYTES) return null

  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), 30_000)
  timer.unref?.()
  let bytes
  try {
    const response = await fetch(attachment.url, { signal: controller.signal })
    if (!response.ok) throw new Error(`HTTP ${response.status}`)
    bytes = Buffer.from(await response.arrayBuffer())
  } finally {
    clearTimeout(timer)
  }
  if (bytes.byteLength === 0 || bytes.byteLength > MAX_IMAGE_BYTES) return null

  const hash = createHash('sha256').update(bytes).digest('hex').slice(0, 8)
  const ext = extensionFor(attachment.content_type, attachment.filename)
  const dir = imagesDir(chatDir)
  mkdirSync(dir, { recursive: true })
  const name = `${String(seq).padStart(6, '0')}-${hash}.${ext}`
  writeFileSync(join(dir, name), bytes)

  const index = loadImageIndex(chatDir)
  index.images.push({
    ref: `images/${name}`,
    bytes: bytes.byteLength,
    at,
    seq,
    width: Number(attachment.width) || undefined,
    height: Number(attachment.height) || undefined,
    original: attachment.filename || undefined,
  })
  saveImageIndex(chatDir, index)
  return {
    ref: `images/${name}`,
    bytes: bytes.byteLength,
    width: attachment.width,
    height: attachment.height,
    contentType: String(attachment.content_type || '').toLowerCase() || `image/${ext === 'jpg' ? 'jpeg' : ext}`,
  }
}

/**
 * Delete images older than `maxAgeDays` or beyond `maxBytes` (oldest first).
 * Deleted entries stay in the index with `pruned: true`, and each deletion is
 * appended to `images/pruned.jsonl`.
 * @returns {string[]} pruned refs
 */
export function pruneChatImages(chatDir, { maxBytes = DEFAULT_MAX_BYTES, maxAgeDays = DEFAULT_MAX_AGE_DAYS } = {}) {
  const index = loadImageIndex(chatDir)
  const now = Date.now()
  const maxAgeMs = Math.max(1, Number(maxAgeDays) || DEFAULT_MAX_AGE_DAYS) * 24 * 60 * 60 * 1000
  let total = index.images.filter(entry => !entry.pruned).reduce((sum, entry) => sum + (Number(entry.bytes) || 0), 0)
  const pruned = []
  const ordered = index.images
    .filter(entry => !entry.pruned)
    .map(entry => ({ entry, at: Date.parse(entry.at) || 0 }))
    .sort((a, b) => a.at - b.at)

  for (const { entry, at } of ordered) {
    const tooOld = now - at > maxAgeMs
    const tooLarge = total > maxBytes
    if (!tooOld && !tooLarge) continue
    const path = join(imagesDir(chatDir), entry.ref.replace(/^images\//, ''))
    try {
      if (existsSync(path)) {
        const actual = statSync(path).size
        unlinkSync(path)
        total -= actual
      } else {
        total -= Number(entry.bytes) || 0
      }
      entry.pruned = true
      entry.prunedAt = new Date().toISOString()
      pruned.push(entry.ref)
    } catch {
      // A file already removed by an operator is treated as pruned on the next pass.
    }
  }

  if (pruned.length > 0) {
    saveImageIndex(chatDir, index)
    mkdirSync(imagesDir(chatDir), { recursive: true })
    const lines = pruned.map(ref => JSON.stringify({ at: new Date().toISOString(), ref })).join('\n')
    writeFileSync(join(imagesDir(chatDir), PRUNED_NAME), `${lines}\n`, { flag: 'a' })
  }
  return pruned
}

export { DEFAULT_MAX_BYTES, DEFAULT_MAX_AGE_DAYS }
