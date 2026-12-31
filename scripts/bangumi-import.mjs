#!/usr/bin/env node
/**
 * Compatibility entry for the Bangumi archive importer.
 *
 * The CLI implementation now lives in scripts/bangumi_import.py. This wrapper
 * keeps the long-standing `node scripts/bangumi-import.mjs ...` command
 * working for docs/deploy references, and keeps the helper exports imported
 * by test/bangumi/bangumi.test.mjs.
 */

import { spawnSync } from 'node:child_process'
import { join, resolve } from 'node:path'
import { parseArgs } from 'node:util'

const PROFILE_KEYS = ['声优', 'CV', '所属', '生日', '年龄', '身高', '体重', '血型', '星座', '出生地', '兴趣', '特技', '种族', '职业', '属性', '发色', '瞳色']

const SUBJECT_ANIME = 2
const SUBJECT_BOOK = 1
const SUBJECT_GAME = 4

/** Pick the human-readable infobox fields worth keeping for display. */
export function characterProfile(fields) {
  const profile = {}
  for (const key of PROFILE_KEYS) {
    const value = fields?.[key]
    if (!value) continue
    profile[key] = String(value).replace(/\s+/g, ' ').trim().slice(0, 120)
  }
  return Object.keys(profile).length > 0 ? profile : undefined
}

/** Map one subject row to 动漫 / 漫画 / 小说 / 游戏 (undefined = not ACGN). */
export function subjectKind(row) {
  if (row.type === SUBJECT_ANIME) return '动漫'
  if (row.type === SUBJECT_GAME) return '游戏'
  if (row.type === SUBJECT_BOOK) {
    const platform = row.platform
    if (platform === 1001 || platform === 1004) return '漫画'
    if (platform === 1002) return '小说'
  }
  return undefined
}


/** Pull `简体中文名`, `别名` and friends out of the raw wiki infobox. */
export function parseInfobox(infobox) {
  const out = { cn: '', aliases: [], fields: {} }
  if (!infobox) return out
  const text = String(infobox).replace(/\r\n/g, '\n')
  const lines = text.split('\n')
  let index = 0
  while (index < lines.length) {
    const match = /^\|\s*([^=]+?)\s*=\s*(.*)$/.exec(lines[index].trim())
    if (!match) { index += 1; continue }
    const key = match[1].trim()
    let value = match[2].trim()
    if (key === '别名') {
      // 别名 is a brace block; every line is `[name]` or `[key|value]`.
      const entries = []
      let depth = (value.match(/\{/g) || []).length - (value.match(/\}/g) || []).length
      index += 1
      while (index < lines.length && (depth > 0 || /^\[/.test(lines[index].trim()))) {
        const line = lines[index].trim()
        depth += (line.match(/\{/g) || []).length - (line.match(/\}/g) || []).length
        const item = /^\[(.*)\]$/.exec(line)
        if (item) {
          const raw = item[1]
          const pipe = raw.indexOf('|')
          const name = (pipe >= 0 ? raw.slice(pipe + 1) : raw).trim()
          if (name && !/^(纯假名|罗马字)$/.test(name)) entries.push(name)
        }
        index += 1
      }
      out.aliases.push(...entries)
      continue
    }
    if (key === '简体中文名') out.cn = value
    // Keep every field: tags come from 声优 / 属性 / 种族 / 职业 / 星座 / 兴趣 / 特技 / 发色 / 瞳色.
    out.fields[key] = value
    index += 1
  }
  out.aliases = [...new Set(out.aliases)].filter(name => name && name !== out.cn).slice(0, 12)
  return out
}

/** Split one infobox value into individual tags (`a、b/c` → a, b, c). */
export function splitTags(value, limit = 12) {
  const parts = String(value ?? '').split(/[、,，/／|]+/).map(part => part.trim()).filter(Boolean)
  return [...new Set(parts.map(part => part.slice(0, 40)))].slice(0, limit)
}

/** Map the free-text 性别 field onto 男 / 女 / 无 / undefined. */
export function normalizeGender(value) {
  const text = String(value ?? '').trim()
  if (!text) return undefined
  if (/无性|不明|未知|unknown|none/i.test(text)) return '无'
  if (/[男女]$/.test(text)) return text.endsWith('男') ? '男' : '女'
  if (/^男/.test(text)) return '男'
  if (/^女/.test(text)) return '女'
  return undefined
}

/** Normalize a wiki summary: drop CRLF, collapse runs of blank lines. */
export function cleanSummary(text, limit) {
  const value = String(text ?? '').replace(/\r\n/g, '\n').replace(/\n{3,}/g, '\n\n').trim()
  return value.length > limit ? `${value.slice(0, limit - 1).trimEnd()}…` : value
}

export function parseArgs2(argv) {
  return parseArgs({
    args: argv,
    options: {
      zip: { type: 'string' },
      dir: { type: 'string' },
      out: { type: 'string', default: 'state/bangumi.db' },
    },
    allowPositionals: false,
  }).values
}

const isMain = process.argv[1] && resolve(process.argv[1]) === import.meta.filename
if (isMain) {
  const result = spawnSync(
    'python3',
    [join(import.meta.dirname, 'bangumi_import.py'), ...process.argv.slice(2)],
    { stdio: 'inherit' },
  )
  if (result.error) {
    console.error(`[bangumi-import] ${result.error.message}`)
    process.exit(1)
  }
  if (result.signal) process.exit(1)
  process.exit(result.status ?? 1)
}
