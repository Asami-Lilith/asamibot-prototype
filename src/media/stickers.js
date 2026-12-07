/**
 * Sticker (表情包) library built from what the group actually reuses.
 *
 * QQ gives bots no reaction data, so popularity is inferred: the same image
 * bytes seen more than once, or from more than one sender, is promoted from the
 * per-chat image log into `<bot workspace>/stickers/`. The surrounding message
 * text is kept as a label so the model can search it later without vision.
 *
 * @module dsh-qq/stickers
 */

import { createHash } from 'node:crypto'
import { copyFileSync, existsSync, mkdirSync, readFileSync, renameSync, statSync, unlinkSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

const IMAGE_EXT = new Set(['png', 'jpg', 'jpeg', 'gif', 'webp'])

function loadIndex(dir) {
  const path = join(dir, 'index.json')
  if (!existsSync(path)) return { version: 1, stickers: {} }
  try {
    const parsed = JSON.parse(readFileSync(path, 'utf8'))
    if (parsed && typeof parsed === 'object' && parsed.stickers && typeof parsed.stickers === 'object') return parsed
  } catch {
    // A corrupt index only costs the library; images are still on disk.
  }
  return { version: 1, stickers: {} }
}

/** Hash of image bytes, stable across restarts and chats. */
export function stickerHash(data) {
  return createHash('sha256').update(data).digest('hex').slice(0, 20)
}

export class StickerLibrary {
  #dir
  #index
  #config

  constructor({ dir, config = {} }) {
    this.#dir = dir
    this.#config = {
      minCount: Math.max(1, Number(config.minCount) || 2),
      maxStickers: Math.max(1, Number(config.maxCount) || 200),
      maxBytes: Math.max(0, Number(config.maxBytes) || 200 * 1024 * 1024),
      maxAgeDays: Math.max(0, Number(config.maxAgeDays) || 90),
    }
    mkdirSync(dir, { recursive: true })
    this.#index = loadIndex(dir)
  }

  #save() {
    const path = join(this.#dir, 'index.json')
    const temp = `${path}.tmp-${process.pid}`
    writeFileSync(temp, `${JSON.stringify(this.#index, null, 2)}\n`, 'utf8')
    renameSync(temp, path)
  }

  /**
   * Observe one image from the chat log.
   * @param {{ data: Buffer, ext: string, label?: string, sender?: string, at?: string }} input
   * @returns {{ promoted: boolean, count: number, path?: string }}
   */
  record({ data, ext, label, sender, at }) {
    const suffix = String(ext || 'jpg').replace(/^\./, '').toLowerCase()
    if (!IMAGE_EXT.has(suffix)) return { promoted: false, count: 0 }
    if (this.#config.maxBytes > 0 && data.length > this.#config.maxBytes) return { promoted: false, count: 0 }

    const hash = stickerHash(data)
    const entry = this.#index.stickers[hash] ?? {
      hash,
      ext: suffix,
      count: 0,
      senders: [],
      labels: [],
      firstSeenAt: at || new Date().toISOString(),
      lastSeenAt: at || new Date().toISOString(),
      promoted: false,
    }
    entry.count += 1
    entry.lastSeenAt = at || new Date().toISOString()
    if (sender && !entry.senders.includes(sender)) entry.senders.push(sender)
    const text = String(label ?? '').trim().slice(0, 80)
    if (text && !entry.labels.includes(text) && entry.labels.length < 5) entry.labels.push(text)

    const popular = entry.count >= this.#config.minCount || entry.senders.length >= 2
    const file = join(this.#dir, `${hash}.${suffix}`)
    if (popular && !entry.promoted) {
      try {
        writeFileSync(file, data)
        entry.promoted = true
      } catch {
        // Disk trouble must not break message handling.
      }
    }
    this.#index.stickers[hash] = entry
    if (entry.promoted) this.#prune()
    this.#save()
    return { promoted: entry.promoted, count: entry.count, path: entry.promoted ? file : undefined }
  }

  /** Search promoted stickers by label text; newest/most-used first. */
  search(query, limit = 5) {
    const words = String(query ?? '').toLowerCase().split(/\s+/).filter(Boolean)
    const all = Object.values(this.#index.stickers).filter(entry => entry.promoted)
    const matched = words.length === 0
      ? all
      : all.filter(entry => {
        const haystack = `${entry.labels.join(' ')} ${entry.hash}`.toLowerCase()
        return words.every(word => haystack.includes(word))
      })
    return matched
      .sort((a, b) => b.count - a.count || String(b.lastSeenAt).localeCompare(String(a.lastSeenAt)))
      .slice(0, Math.max(1, limit))
      .map(entry => ({
        path: join(this.#dir, `${entry.hash}.${entry.ext}`),
        hash: entry.hash,
        count: entry.count,
        labels: entry.labels,
        lastSeenAt: entry.lastSeenAt,
      }))
  }

  /** Drop oldest/least-used stickers beyond the count or age limits. */
  #prune(now = Date.now()) {
    const entries = Object.values(this.#index.stickers).filter(entry => entry.promoted)
    const cutoff = this.#config.maxAgeDays > 0 ? now - this.#config.maxAgeDays * 86_400_000 : 0
    let kept = entries
      .filter(entry => !cutoff || Date.parse(entry.lastSeenAt) >= cutoff)
      .sort((a, b) => b.count - a.count || String(b.lastSeenAt).localeCompare(String(a.lastSeenAt)))
      .slice(0, this.#config.maxStickers)
    const keep = new Set(kept.map(entry => entry.hash))
    for (const entry of entries) {
      if (keep.has(entry.hash)) continue
      entry.promoted = false
      try {
        unlinkSync(join(this.#dir, `${entry.hash}.${entry.ext}`))
      } catch {
        // already gone
      }
    }
  }

  /** Library size for logs and tools. */
  stats() {
    const promoted = Object.values(this.#index.stickers).filter(entry => entry.promoted)
    let bytes = 0
    for (const entry of promoted) {
      try {
        bytes += statSync(join(this.#dir, `${entry.hash}.${entry.ext}`)).size
      } catch {
        // ignore missing file
      }
    }
    return { count: promoted.length, bytes, dir: this.#dir }
  }

  /** Copy one promoted sticker into a chat-visible path (not needed today). */
  materialize(hash, target) {
    const entry = this.#index.stickers[hash]
    if (!entry?.promoted) return undefined
    const source = join(this.#dir, `${entry.hash}.${entry.ext}`)
    if (!existsSync(source)) return undefined
    copyFileSync(source, target)
    return target
  }
}
