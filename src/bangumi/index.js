/**
 * Bangumi data for QQ: a read-only SQLite index built from the official Archive,
 * plus a thin client for the public API mirror that serves character images.
 *
 * NSFW is excluded in three places:
 *   1. the importer drops `subject.nsfw == true` (and orphan characters);
 *   2. every query here repeats `s.nsfw = 0`;
 *   3. the API response is checked for `nsfw === true` before its image is used.
 *
 * The database lives outside the model's workspace; the model only ever sees the
 * structured results returned by the tools.
 *
 * @module dsh-qq/bangumi
 */

import { readFileSync, renameSync, statSync, writeFileSync } from 'node:fs'
import { DatabaseSync } from 'node:sqlite'

import { canonicalTag } from './tags.js'
import { downloadImage } from '../media/image-fetch.js'

const DEFAULT_TIMEOUT_MS = 35_000
const IMAGE_TIMEOUT_MS = 20_000
const ROLE_TYPES = { 主角: 1, 配角: 2, 客串: 3, any: 0 }
const SCORE_OPS = new Set(['>=', '>', '<=', '<', '='])

/** Public mirror is unreachable or slow; the caller falls back to text-only. */
export class BangumiOfflineError extends Error {}

/** The API marked the record as NSFW. */
export class BangumiNsfwError extends Error {}

/** Small on-disk cache of character/subject image URLs (Archive has none). */
class ImageUrlCache {
  #path
  #days
  #entries

  constructor(path, days) {
    this.#path = path
    this.#days = Math.max(1, Number(days) || 30)
    try {
      const parsed = JSON.parse(readFileSync(path, 'utf8'))
      this.#entries = parsed?.entries && typeof parsed.entries === 'object' ? parsed.entries : {}
    } catch {
      this.#entries = {}
    }
  }

  get(key) {
    const entry = this.#entries[key]
    if (!entry?.url) return undefined
    if (Date.now() - (Number(entry.at) || 0) > this.#days * 86_400_000) return undefined
    return entry.url
  }

  set(key, url) {
    this.#entries[key] = { url, at: Date.now() }
    try {
      const temp = `${this.#path}.tmp`
      writeFileSync(temp, `${JSON.stringify({ version: 1, entries: this.#entries })}\n`, 'utf8')
      renameSync(temp, this.#path)
    } catch {
      // A cache write failure must never break a reply.
    }
  }
}

function levenshtein(a, b) {
  const rows = a.length + 1
  const cols = b.length + 1
  let previous = Array.from({ length: cols }, (_, index) => index)
  for (let row = 1; row < rows; row++) {
    const current = [row]
    for (let col = 1; col < cols; col++) {
      const cost = a[row - 1] === b[col - 1] ? 0 : 1
      current[col] = Math.min(current[col - 1] + 1, previous[col] + 1, previous[col - 1] + cost)
    }
    previous = current
  }
  return previous[cols - 1]
}

/**
 * 0–1 similarity for tag matching: exact/substring wins, otherwise normalized
 * edit distance. "长发" vs "长头发" = 0.67, "银发" vs "金发" = 0.5.
 */
export function tagSimilarity(a, b) {
  const x = String(a ?? '').toLowerCase()
  const y = String(b ?? '').toLowerCase()
  if (!x || !y) return 0
  if (x === y) return 1
  if (x.includes(y) || y.includes(x)) return 0.85
  return 1 - levenshtein(x, y) / Math.max(x.length, y.length)
}

function parseJsonObject(text) {
  try {
    const value = JSON.parse(text ?? 'null')
    return value && typeof value === 'object' && !Array.isArray(value) ? value : undefined
  } catch {
    return undefined
  }
}

function parseJsonArray(text) {
  try {
    const value = JSON.parse(text ?? '[]')
    return Array.isArray(value) ? value : []
  } catch {
    return []
  }
}

export class Bangumi {
  #db
  #dbPath
  #dbMtime = 0
  #maxRowid = 0
  #mirrors
  #timeoutMs
  #logger
  #images
  #imageCache
  #distinctTags
  #matchCache = new Map()

  /**
   * @param {object} options
   * @param {string} options.dbPath
   * @param {string[]} [options.mirrors]
   * @param {number} [options.timeoutMs]
   * @param {number} [options.imageCacheDays]
   * @param {string} options.imageCachePath
   * @param {(file: string) => string} [options.imageCacheDir] - absolute cache dir getter
   * @param {object} options.imageCache - ImageCache instance (per bot)
   * @param {object} [options.logger]
   */
  constructor({ dbPath, mirrors = [], timeoutMs, imageCacheDays, imageCachePath, imageCache, logger }) {
    this.#dbPath = dbPath
    this.#db = new DatabaseSync(dbPath, { readOnly: true })
    this.#dbMtime = statSync(dbPath).mtimeMs
    this.#maxRowid = Number(this.#db.prepare('SELECT max(rowid) AS n FROM links').get()?.n) || 0
    this.#mirrors = (mirrors?.length ? mirrors : ['https://bgmapi.anibt.net']).map(url => url.replace(/\/+$/, ''))
    this.#timeoutMs = Math.max(5_000, Number(timeoutMs) || DEFAULT_TIMEOUT_MS)
    this.#logger = logger ?? console
    this.#images = new ImageUrlCache(imageCachePath, imageCacheDays)
    this.#imageCache = imageCache
  }

  get available() {
    return this.#maxRowid > 0
  }

  close() {
    try {
      this.#db.close()
    } catch {
      // already closed
    }
  }

  /** Public API base that answered last (for diagnostics). */
  get mirror() {
    return this.#mirrors[0]
  }

  /** Reopen when the weekly rebuild replaced the file (mtime changes). */
  #ensureFresh() {
    let mtime
    try {
      mtime = statSync(this.#dbPath).mtimeMs
    } catch {
      return
    }
    if (mtime === this.#dbMtime) return
    try {
      this.#db.close()
    } catch {
      // ignore: the old handle may already be gone
    }
    this.#db = new DatabaseSync(this.#dbPath, { readOnly: true })
    this.#dbMtime = mtime
    this.#maxRowid = Number(this.#db.prepare('SELECT max(rowid) AS n FROM links').get()?.n) || 0
    this.#distinctTags = undefined
    this.#matchCache.clear()
  }

  #randomStart() {
    return 1 + Math.floor(Math.random() * this.#maxRowid)
  }

  #distinctTagList() {
    if (!this.#distinctTags) {
      this.#distinctTags = this.#db.prepare('SELECT DISTINCT tag FROM character_tags').all().map(row => row.tag)
    }
    return this.#distinctTags
  }

  /**
   * Resolve free-text words to stored tags with fuzzy matching.
   * @returns {{ resolved: Array<{ word: string, tags: string[] }>, missing: string[] }}
   */
  matchTags(words, { threshold = 0.6, limit = 8 } = {}) {
    this.#ensureFresh()
    const tags = this.#distinctTagList()
    const resolved = []
    const missing = []
    for (const word of words) {
      const canonical = canonicalTag(word)
      const cacheKey = `${threshold}:${limit}:${canonical}`
      let picked = this.#matchCache.get(cacheKey)
      if (!picked) {
        const scored = []
        for (const tag of tags) {
          const score = tagSimilarity(canonical, tag)
          if (score >= threshold) scored.push({ tag, score })
        }
        scored.sort((a, b) => b.score - a.score)
        picked = scored.slice(0, limit).map(item => item.tag)
        if (this.#matchCache.size > 400) this.#matchCache.clear()
        this.#matchCache.set(cacheKey, picked)
      }
      if (picked.length === 0) missing.push(word)
      else resolved.push({ word, tags: picked })
    }
    return { resolved, missing }
  }

  /**
   * One random anime character. Filters are ANDed: role, gender, release year,
   * score comparison and one or more tag groups (each word must match a tag).
   */
  random({ role = 'any', gender, year, minScore = 0, score, tags = [], tagThreshold = 0.6, kind = '动漫' } = {}) {
    this.#ensureFresh()
    const roleType = ROLE_TYPES[role] ?? 0
    const where = ['s.nsfw = 0', 'l.type IN (1, 2, 3)']
    const params = []
    if (kind && kind !== 'acgn') {
      where.push('s.kind = ?')
      params.push(kind)
    }
    if (roleType) {
      where.push('l.type = ?')
      params.push(roleType)
    }
    if (gender) {
      where.push('c.gender = ?')
      params.push(gender)
    }
    if (year) {
      where.push('substr(s.date, 1, 4) = ?')
      params.push(String(year))
    }
    if (score && SCORE_OPS.has(score.op)) {
      where.push(`s.score ${score.op} ?`)
      params.push(Number(score.value))
    } else if (Number(minScore) > 0) {
      where.push('s.score >= ?')
      params.push(Number(minScore))
    }
    if (tags.length > 0) {
      const { resolved, missing } = this.matchTags(tags, { threshold: tagThreshold })
      if (missing.length > 0) return { missingTags: missing }
      // Every word must match one of its candidate tags. This runs in SQL so the
      // other filters can narrow the same scan; a 12-probe random sampler used to
      // give up on sparse year+score+tag combinations even when rows existed.
      for (const item of resolved) {
        where.push(`EXISTS (SELECT 1 FROM character_tags ct WHERE ct.character_id = c.id AND ct.tag IN (${item.tags.map(() => '?').join(', ')}))`)
        params.push(...item.tags)
      }
    }

    const select = `
      SELECT c.id AS character_id, c.name, c.cn_name, c.summary, c.collects, c.comments, c.gender,
             s.id AS subject_id, s.name AS subject_name, s.name_cn AS subject_name_cn,
             s.score, s.rank, l.type AS role_type
      FROM links l
      JOIN characters c ON c.id = l.character_id
      JOIN subjects s ON s.id = l.subject_id
      WHERE ${where.join(' AND ')}`

    const pick = this.#db.prepare(`${select} AND l.rowid >= ? ORDER BY l.rowid LIMIT 1`)
    for (let attempt = 0; attempt < 6; attempt++) {
      const row = pick.get(...params, this.#randomStart())
      if (row) return this.#shape(row)
    }
    const fallback = this.#db.prepare(`${select} ORDER BY RANDOM() LIMIT 1`)
    const row = fallback.get(...params)
    return row ? this.#shape(row) : undefined
  }

  /** Character ids carrying any of these canonical tags. */
  #tagCharacters(tags) {
    const rows = this.#db.prepare(
      `SELECT DISTINCT character_id FROM character_tags WHERE tag IN (${tags.map(() => '?').join(', ')})`,
    ).all(...tags)
    return rows.map(row => row.character_id)
  }

  searchCharacters(keyword, limit = 5) {
    this.#ensureFresh()
    const like = `%${String(keyword).replace(/[%_]/g, '')}%`
    const rows = this.#db.prepare(`
      SELECT c.id, c.name, c.cn_name, c.summary, c.collects,
             (SELECT count(*) FROM links l WHERE l.character_id = c.id) AS subjects
      FROM characters c
      WHERE c.name LIKE ? OR c.cn_name LIKE ? OR c.aliases LIKE ?
      ORDER BY c.collects DESC
      LIMIT ?`).all(like, like, like, limit)
    return rows.map(row => ({ ...row }))
  }

  searchSubjects(keyword, limit = 5) {
    this.#ensureFresh()
    const like = `%${String(keyword).replace(/[%_]/g, '')}%`
    const rows = this.#db.prepare(`
      SELECT id, name, name_cn, score, rank, date,
             (SELECT count(*) FROM links l WHERE l.subject_id = subjects.id) AS characters
      FROM subjects
      WHERE (name LIKE ? OR name_cn LIKE ?)
      ORDER BY score DESC
      LIMIT ?`).all(like, like, limit)
    return rows.map(row => ({ ...row }))
  }

  character(id) {
    this.#ensureFresh()
    const row = this.#db.prepare('SELECT * FROM characters WHERE id = ?').get(Number(id))
    if (!row) return undefined
    return { ...row, profile: parseJsonObject(row.profile) }
  }

  subject(id) {
    this.#ensureFresh()
    return this.#db.prepare('SELECT * FROM subjects WHERE id = ?').get(Number(id))
  }

  /** Main characters of one subject, ordered by 主角/配角/客串 then the wiki order. */
  charactersOf(subjectId, limit = 10) {
    this.#ensureFresh()
    return this.#db.prepare(`
      SELECT c.id, c.name, c.cn_name, l.type AS role_type
      FROM links l JOIN characters c ON c.id = l.character_id
      WHERE l.subject_id = ? AND l.type IN (1, 2, 3)
      ORDER BY l.type, l.ord
      LIMIT ?`).all(Number(subjectId), limit).map(row => ({ ...row }))
  }

  /** Subjects this character appears in (anime only, NSFW already excluded). */
  subjectsOf(characterId, limit = 5) {
    this.#ensureFresh()
    return this.#db.prepare(`
      SELECT s.id, s.name, s.name_cn, s.score, s.rank, l.type AS role_type
      FROM links l JOIN subjects s ON s.id = l.subject_id
      WHERE l.character_id = ? AND s.nsfw = 0
      ORDER BY l.type, s.score DESC
      LIMIT ?`).all(Number(characterId), limit).map(row => ({ ...row }))
  }

  #shape(row) {
    const character = {
      id: row.character_id,
      name: row.name,
      cnName: row.cn_name || '',
      summary: row.summary || '',
      collects: row.collects ?? 0,
      comments: row.comments ?? 0,
      gender: row.gender || '',
    }
    const subject = {
      id: row.subject_id,
      name: row.subject_name,
      nameCn: row.subject_name_cn || '',
      score: row.score,
      rank: row.rank || 0,
      roleType: row.role_type,
    }
    return { character, subject }
  }

  /** Fetch one JSON document from the first mirror that answers. */
  async #api(path) {
    let lastError
    for (const base of this.#mirrors) {
      const controller = new AbortController()
      const timer = setTimeout(() => controller.abort(new Error('timeout')), this.#timeoutMs)
      timer.unref?.()
      try {
        const response = await fetch(`${base}${path}`, {
          signal: controller.signal,
          headers: { accept: 'application/json', 'user-agent': 'dsh-qq/bangumi' },
        })
        if (!response.ok) throw new Error(`http ${response.status} from ${base}${path}`)
        return await response.json()
      } catch (error) {
        lastError = error
        this.#logger?.warn?.(`[dsh-qq] bangumi mirror failed (${base}): ${error?.message || error}`)
      } finally {
        clearTimeout(timer)
      }
    }
    throw new BangumiOfflineError(`bangumi mirror unreachable: ${lastError?.message || 'unknown'}`)
  }

  /**
   * Resolve a character cover into the bot image cache.
   * @returns {Promise<{ url: string, path?: string } | undefined>}
   */
  async characterImage(characterId) {
    const key = `c:${characterId}`
    const cached = this.#images.get(key)
    if (cached) return await this.#storeImage(characterId, cached)
    const data = await this.#api(`/v0/characters/${characterId}`)
    if (data?.nsfw === true) throw new BangumiNsfwError(`character ${characterId} is nsfw`)
    const url = data?.images?.medium || data?.images?.large || data?.images?.common
    if (!url) return undefined
    this.#images.set(key, url)
    return await this.#storeImage(characterId, url)
  }

  async #storeImage(characterId, url) {
    if (!this.#imageCache) return { url }
    try {
      const image = await downloadImage(url, { timeoutMs: IMAGE_TIMEOUT_MS, maxBytes: 20 * 1024 * 1024 })
      const stored = this.#imageCache.put({
        data: image.data,
        ext: image.ext,
        url,
        pageUrl: `https://bgm.tv/character/${characterId}`,
      })
      return { url, path: stored.path }
    } catch (error) {
      this.#logger?.warn?.(`[dsh-qq] bangumi image download failed: ${error?.message || error}`)
      return { url }
    }
  }

  /** Subject cover, same caching rules. */
  async subjectImage(subjectId) {
    const key = `s:${subjectId}`
    const cached = this.#images.get(key)
    if (cached) return await this.#storeImage(subjectId, cached)
    const data = await this.#api(`/v0/subjects/${subjectId}`)
    if (data?.nsfw === true) throw new BangumiNsfwError(`subject ${subjectId} is nsfw`)
    const url = data?.images?.medium || data?.images?.large || data?.images?.common
    if (!url) return undefined
    this.#images.set(key, url)
    return await this.#storeImage(subjectId, url)
  }
}

/** Parse the wiki infobox of one character (aliases etc.) for tool output. */
export function characterInfobox(infobox) {
  const fields = {}
  for (const match of String(infobox ?? '').matchAll(/^\|\s*([^=\n]+?)\s*=\s*(.+)$/gm)) {
    fields[match[1].trim()] = match[2].trim()
  }
  return fields
}
