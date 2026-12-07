/**
 * Disk cache for images the bot fetches itself.
 *
 * Lives under `<bot workspace>/tmp/images` so the model can `read` a cached file
 * before sending it, while the DSH session stays read-only. Pruning is bounded
 * by both a byte budget and an age limit; entries are evicted least-recently
 * used first, and orphan files are removed so a crash cannot leak disk.
 *
 * @module dsh-qq/image-cache
 */

import { createHash } from 'node:crypto'
import { existsSync, mkdirSync, readFileSync, readdirSync, renameSync, statSync, unlinkSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

const INDEX = 'index.json'

export class ImageCache {
  #dir
  #maxBytes
  #maxAgeDays
  #items

  constructor({ dir, maxBytes = 200 * 1024 * 1024, maxAgeDays = 7 }) {
    this.#dir = dir
    this.#maxBytes = Math.max(0, Number(maxBytes) || 0)
    this.#maxAgeDays = Math.max(0, Number(maxAgeDays) || 0)
    mkdirSync(dir, { recursive: true })
    this.#items = loadIndex(dir)
  }

  get dir() {
    return this.#dir
  }

  #save() {
    const path = join(this.#dir, INDEX)
    const temp = `${path}.tmp-${process.pid}`
    writeFileSync(temp, `${JSON.stringify({ version: 1, items: this.#items }, null, 2)}\n`, 'utf8')
    renameSync(temp, path)
  }

  /** Store one downloaded image and return its absolute path. */
  put({ data, ext, url, pageUrl }) {
    const hash = createHash('sha1').update(data).digest('hex').slice(0, 12)
    const salt = Math.random().toString(36).slice(2, 8)
    const file = `${Date.now().toString(36)}-${hash}-${salt}.${ext}`
    const path = join(this.#dir, file)
    writeFileSync(path, data)
    const at = new Date().toISOString()
    this.#items[file] = { url, pageUrl, bytes: data.length, createdAt: at, lastUsedAt: at, sent: false }
    this.prune()
    this.#save()
    return { path, file, bytes: data.length }
  }

  /** Record that a cached file was used (keeps it out of the LRU edge). */
  touch(path) {
    const file = String(path).slice(String(path).lastIndexOf('/') + 1)
    const entry = this.#items[file]
    if (!entry) return false
    entry.lastUsedAt = new Date().toISOString()
    this.#save()
    return true
  }

  /** Mark one cached image as sent to a chat. */
  markSent(path) {
    const file = String(path).slice(String(path).lastIndexOf('/') + 1)
    const entry = this.#items[file]
    if (!entry) return false
    entry.sent = true
    entry.lastUsedAt = new Date().toISOString()
    this.#save()
    return true
  }

  /** Total bytes currently held by the cache. */
  bytes() {
    return Object.values(this.#items).reduce((sum, entry) => sum + (Number(entry.bytes) || 0), 0)
  }

  /**
   * Enforce the age and size budgets.
   * @returns {{ removed: string[], freed: number }}
   */
  prune(now = Date.now()) {
    const removed = []
    let freed = 0
    const drop = (file, entry) => {
      removed.push(file)
      freed += Number(entry?.bytes) || 0
      delete this.#items[file]
      try {
        unlinkSync(join(this.#dir, file))
      } catch {
        // already gone
      }
    }

    const cutoff = this.#maxAgeDays > 0 ? now - this.#maxAgeDays * 86_400_000 : 0
    for (const [file, entry] of Object.entries(this.#items)) {
      const at = Date.parse(entry.createdAt)
      if (!Number.isFinite(at) || (cutoff > 0 && at < cutoff)) drop(file, entry)
    }

    let total = this.bytes()
    if (this.#maxBytes > 0 && total > this.#maxBytes) {
      const ordered = Object.entries(this.#items)
        .sort((a, b) => Date.parse(a[1].lastUsedAt || a[1].createdAt) - Date.parse(b[1].lastUsedAt || b[1].createdAt))
      for (const [file, entry] of ordered) {
        if (total <= this.#maxBytes) break
        total -= Number(entry.bytes) || 0
        drop(file, entry)
      }
    }

    // Files without an index entry (crash between write and save) are garbage.
    for (const file of readdirSync(this.#dir)) {
      if (file === INDEX || file.endsWith('.tmp') || this.#items[file]) continue
      try {
        if (statSync(join(this.#dir, file)).isFile()) {
          removed.push(file)
          freed += statSync(join(this.#dir, file)).size
          unlinkSync(join(this.#dir, file))
        }
      } catch {
        // ignore
      }
    }

    if (removed.length > 0) this.#save()
    return { removed, freed }
  }

  /** Snapshot for logs and tools. */
  stats() {
    const items = Object.values(this.#items)
    return { dir: this.#dir, files: items.length, bytes: this.bytes(), sent: items.filter(entry => entry.sent).length }
  }
}

function loadIndex(dir) {
  const path = join(dir, INDEX)
  if (!existsSync(path)) return {}
  try {
    const parsed = JSON.parse(readFileSync(path, 'utf8'))
    if (parsed && typeof parsed === 'object' && parsed.items && typeof parsed.items === 'object') return parsed.items
  } catch {
    // A corrupt index only costs the cache; images are re-fetchable.
  }
  return {}
}
