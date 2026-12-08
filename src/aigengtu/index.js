/**
 * Read-only access to the local aigengtu (GengJing / DeepSeek-chan) archive.
 *
 * The archive is a 3 GB folder of webp memes plus `archive/data.json`. It is
 * not bundled with the plugin: the path is configured with
 * `aigengtu.archiveRoot` or `DSH_QQ_AIGENGTU_ARCHIVE`.
 *
 * Searching uses the archive's **caption** labels, not its image-emotion
 * labels. Captions are the reliable axis; image classification is noisy. The
 * tool returns captions first, then materializes one exact image on demand so
 * the model can read it before sending it.
 *
 * @module dsh-qq/aigengtu
 */

import { existsSync, readFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'

export const AIGENGTU_TONES = Object.freeze({
  cute: '可爱撒娇',
  sarcastic: '阴阳怪气',
  self_deprecating: '自嘲破防',
  healing: '治愈安慰',
  aggressive: '攻击怼人',
  chuuni_abstract: '中二抽象',
  formal: '正经说明',
  meaningless: '无意义占位',
})

export const AIGENGTU_TYPES = Object.freeze({
  meme_caption: '梗吐槽',
  character_line: '角色台词',
  wordplay: '谐音双关',
  rant: '发疯宣泄',
})

const MEME_TYPES = new Set(Object.keys(AIGENGTU_TYPES))
const TONE_THRESHOLD = 0.5
const MIN_QUOTE = 0.35
const MAX_COUNT = 20

// Keep the archive's edgier captions out of a group chat by default. This only
// looks at the caption, which is the axis we are actually classifying by.
const BLOCKED_CAPTION = /我操|操你|妈的|他妈|傻逼|煞笔|婊子|妓女|约炮|上床|裸体|色情|强奸|滚你|死妈|尼玛/i

function clampRandom(random) {
  const value = Number(random())
  if (!Number.isFinite(value)) return 0
  return Math.max(0, Math.min(0.999999, value))
}

function sample(items, count, random) {
  const copy = [...items]
  const limit = Math.min(count, copy.length)
  for (let index = 0; index < limit; index += 1) {
    const remaining = copy.length - index
    const offset = Math.floor(clampRandom(random) * remaining)
    const pick = index + offset
    ;[copy[index], copy[pick]] = [copy[pick], copy[index]]
  }
  return copy.slice(0, limit)
}

/** One archive on disk. Construction is cheap; the JSON is parsed lazily. */
export class AigengtuArchive {
  #root
  #dataPath
  #dataDir
  #items = null
  #byTone = null

  constructor({ root } = {}) {
    this.#root = resolve(String(root || ''))
    this.#dataPath = this.#findDataPath()
    this.#dataDir = this.#dataPath ? dirname(this.#dataPath) : null
  }

  /** Whether a usable `data.json` was found. */
  get available() {
    return Boolean(this.#dataPath)
  }

  get root() {
    return this.#root
  }

  get dataPath() {
    return this.#dataPath
  }

  get dataDir() {
    return this.#dataDir
  }

  #findDataPath() {
    if (!this.#root) return null
    for (const candidate of [join(this.#root, 'archive', 'data.json'), join(this.#root, 'data.json')]) {
      if (existsSync(candidate)) return candidate
    }
    return null
  }

  /** Parse and index the archive. Safe to call repeatedly. */
  load() {
    if (this.#items) return this
    if (!this.#dataPath) {
      throw new Error(`aigengtu archive not found at ${this.#root || '(empty path)'}`)
    }
    let rows
    try {
      rows = JSON.parse(readFileSync(this.#dataPath, 'utf8'))
    } catch (error) {
      throw new Error(`cannot read aigengtu data.json: ${error?.message || error}`)
    }
    if (!Array.isArray(rows) || rows.length === 0) {
      throw new Error('aigengtu data.json is empty or not an array')
    }

    this.#items = new Map()
    this.#byTone = new Map(Object.keys(AIGENGTU_TONES).map(id => [id, []]))
    for (const row of rows) {
      const item = this.#normalize(row)
      if (!item) continue
      this.#items.set(item.id, item)
      for (const tone of item.tones) this.#byTone.get(tone.id)?.push(item)
    }
    return this
  }

  #normalize(row) {
    if (!row || typeof row !== 'object') return null
    const id = String(row.id || '').trim()
    const caption = String(row.alt || row.name || '').trim()
    if (!id || !caption) return null
    if (row.is_meme !== true || row.language !== 'zh') return null
    if (!MEME_TYPES.has(row.caption_type)) return null
    if (Number(row.quote_value) < MIN_QUOTE) return null
    if (Number(row.caption_tones?.suggestive) >= 0.5) return null
    if (BLOCKED_CAPTION.test(caption)) return null
    if (!row.src) return null

    const imagePath = join(this.#dataDir, String(row.src))
    if (!existsSync(imagePath)) return null

    const tones = Object.entries(row.caption_tones || {})
      .filter(([tone, probability]) => AIGENGTU_TONES[tone] && Number(probability) >= TONE_THRESHOLD)
      .sort((a, b) => Number(b[1]) - Number(a[1]))
      .map(([tone, probability]) => ({ id: tone, label: AIGENGTU_TONES[tone], probability: Number(probability) }))
    if (tones.length === 0) return null

    return {
      id,
      caption,
      story: String(row.story || ''),
      type: row.caption_type,
      typeLabel: AIGENGTU_TYPES[row.caption_type],
      tones,
      quote: Number(row.quote_value) || 0,
      width: Number(row.w) || undefined,
      height: Number(row.h) || undefined,
      imagePath,
      source: String(row.original || ''),
    }
  }

  /**
   * Pick random captions from one tone.
   * @returns {{tone:string,label:string,total:number,candidates:object[]}}
   */
  search({ tone, count = 10, type = '', exclude = [], random = Math.random } = {}) {
    this.load()
    const toneId = String(tone || '')
    const label = AIGENGTU_TONES[toneId]
    if (!label) {
      throw new Error(`unknown aigengtu tone "${tone}"; use one of: ${Object.keys(AIGENGTU_TONES).join(', ')}`)
    }
    const requested = Number(count)
    if (!Number.isInteger(requested) || requested < 1 || requested > MAX_COUNT) {
      throw new Error(`count must be an integer from 1 to ${MAX_COUNT}`)
    }
    const typeId = String(type || '')
    if (typeId && !AIGENGTU_TYPES[typeId]) {
      throw new Error(`unknown aigengtu caption type "${type}"; use one of: ${Object.keys(AIGENGTU_TYPES).join(', ')}`)
    }
    if (!Array.isArray(exclude) || exclude.some(value => typeof value !== 'string')) {
      throw new Error('exclude must be an array of strings')
    }

    const excluded = new Set(exclude.map(value => value.trim()).filter(Boolean))
    const pool = (this.#byTone.get(toneId) || [])
      .filter(item => (!typeId || item.type === typeId) && !excluded.has(item.id))
    const picked = sample(pool, requested, random)

    return {
      tone: toneId,
      label,
      total: pool.length,
      candidates: picked.map(item => ({
        id: item.id,
        caption: item.caption,
        type: item.type,
        typeLabel: item.typeLabel,
        tones: item.tones.slice(0, 3).map(({ id: id, label: label, probability }) => ({ id, label, probability })),
        quote: item.quote,
        width: item.width,
        height: item.height,
      })),
    }
  }

  /** Look up one exact image by id. */
  get(id) {
    this.load()
    const key = String(id || '').trim()
    const item = this.#items.get(key)
    if (!item) throw new Error(`unknown aigengtu id "${id}"`)
    return item
  }

  stats() {
    this.load()
    const byTone = Object.fromEntries([...this.#byTone.entries()].map(([id, items]) => [id, items.length]))
    return { items: this.#items.size, byTone }
  }
}
