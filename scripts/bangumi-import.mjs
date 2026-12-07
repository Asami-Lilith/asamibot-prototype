#!/usr/bin/env node
/**
 * Build a small SQLite database from the official Bangumi Archive dump.
 *
 * The dump is ~1.9 GB of JSON Lines. Loading it into memory is not an option on
 * a 2 GiB box, so every file is streamed line by line and only the fields the
 * QQ plugin needs are inserted:
 *
 *   characters(id, name, cn_name, aliases, summary, collects, comments)
 *   subjects  (id, name, name_cn, score, rank, date, nsfw, summary, tags)
 *   links     (character_id, subject_id, type, ord)     -- only anime subjects
 *
 * `links` is restricted to `subject.type == 2` (动画) and `character.role == 1`
 * (角色, not 机体/组织), and to relation types 1–3 (主角/配角/客串). The result is
 * a ~100 MB database that answers "random anime character" in milliseconds.
 *
 * Usage:
 *   node scripts/bangumi-import.mjs --zip "dump-2026-12-01.zip" --out state/bangumi.db
 *   node scripts/bangumi-import.mjs --dir ./dump --out state/bangumi.db
 *
 * Re-run it after replacing the dump; the database is rebuilt from scratch.
 */

import { spawn } from 'node:child_process'
import { createInterface } from 'node:readline'
import { existsSync, mkdirSync, rmSync, statSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { DatabaseSync } from 'node:sqlite'

import { canonicalEyeColor, canonicalHairColor, canonicalTag } from '../src/bangumi/tags.js'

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

/** Stream one JSONL file from a zip member, parsing only accepted lines. */
async function readFromZip(zip, entry, accept, onRecord, label) {
  const child = spawn('unzip', ['-p', zip, entry], { stdio: ['ignore', 'pipe', 'inherit'] })
  const rl = createInterface({ input: child.stdout, crlfDelay: Infinity })
  let count = 0
  for await (const line of rl) {
    if (!line.trim()) continue
    count += 1
    if (accept && !accept(line)) {
      if (count % 200_000 === 0) process.stderr.write(`  ${label}: ${count.toLocaleString()}\n`)
      continue
    }
    onRecord(JSON.parse(line))
    if (count % 200_000 === 0) process.stderr.write(`  ${label}: ${count.toLocaleString()}\n`)
  }
  await new Promise((resolveDone, reject) => {
    child.on('error', reject)
    child.on('close', code => (code === 0 ? resolveDone() : reject(new Error(`unzip ${entry} exited ${code}`))))
  })
  return count
}

/** Stream one JSONL file from a directory. */
async function readFromDir(path, accept, onRecord, label) {
  const { createReadStream } = await import('node:fs')
  const rl = createInterface({ input: createReadStream(path), crlfDelay: Infinity })
  let count = 0
  for await (const line of rl) {
    if (!line.trim()) continue
    count += 1
    if (accept && !accept(line)) {
      if (count % 200_000 === 0) process.stderr.write(`  ${label}: ${count.toLocaleString()}\n`)
      continue
    }
    onRecord(JSON.parse(line))
    if (count % 200_000 === 0) process.stderr.write(`  ${label}: ${count.toLocaleString()}\n`)
  }
  return count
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

async function main() {
  const { zip, dir, out } = parseArgs2(process.argv.slice(2))
  const source = zip ? resolve(zip) : dir ? resolve(dir) : null
  if (!source) throw new Error('pass --zip <dump.zip> or --dir <extracted dump>')
  if (zip && !existsSync(source)) throw new Error(`zip not found: ${source}`)
  const target = resolve(out)
  mkdirSync(dirname(target), { recursive: true })
  rmSync(target, { force: true })
  rmSync(`${target}-wal`, { force: true })
  rmSync(`${target}-shm`, { force: true })

  const read = zip
    ? (entry, accept, onRecord) => readFromZip(source, entry, accept, onRecord, entry)
    : (entry, accept, onRecord) => readFromDir(resolve(source, entry), accept, onRecord, entry)

  const db = new DatabaseSync(target)
  db.exec('PRAGMA journal_mode = OFF; PRAGMA synchronous = OFF; PRAGMA temp_store = MEMORY;')
  db.exec(`
    CREATE TABLE characters (
      id INTEGER PRIMARY KEY,
      name TEXT NOT NULL,
      cn_name TEXT,
      aliases TEXT,
      summary TEXT,
      collects INTEGER,
      comments INTEGER,
      gender TEXT,
      profile TEXT
    );
    CREATE TABLE subjects (
      id INTEGER PRIMARY KEY,
      name TEXT NOT NULL,
      name_cn TEXT,
      score REAL,
      rank INTEGER,
      date TEXT,
      nsfw INTEGER NOT NULL DEFAULT 0,
      summary TEXT,
      tags TEXT,
      kind TEXT NOT NULL DEFAULT '动漫'
    );
    CREATE TABLE character_tags (
      character_id INTEGER NOT NULL,
      tag TEXT NOT NULL,
      PRIMARY KEY (character_id, tag)
    );
    CREATE TABLE subject_tags (
      subject_id INTEGER NOT NULL,
      tag TEXT NOT NULL,
      PRIMARY KEY (subject_id, tag)
    );
    CREATE TABLE links (
      character_id INTEGER NOT NULL,
      subject_id INTEGER NOT NULL,
      type INTEGER NOT NULL,
      ord INTEGER,
      PRIMARY KEY (character_id, subject_id)
    );
    CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT);
  `)

  const anime = new Set()
  const kinds = new Map()
  const insertSubjectTag = db.prepare('INSERT OR IGNORE INTO subject_tags (subject_id, tag) VALUES (?, ?)')
  const insertSubject = db.prepare(
    'INSERT INTO subjects (id, name, name_cn, score, rank, date, nsfw, summary, tags, kind) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)'
  )
  process.stderr.write('subjects (ACGN, nsfw excluded)…\n')
  db.exec('BEGIN')
  await read('subject.jsonlines', line => !line.includes('"nsfw":true'), (row) => {
    const kind = subjectKind(row)
    if (!kind || row.nsfw === true) return
    if (kind === '动漫') anime.add(row.id)
    kinds.set(row.id, kind)
    const tags = Array.isArray(row.tags)
      ? JSON.stringify(row.tags.slice(0, 12).map(tag => tag.name))
      : null
    insertSubject.run(
      row.id,
      row.name || '',
      row.name_cn || null,
      typeof row.score === 'number' ? row.score : null,
      typeof row.rank === 'number' ? row.rank : null,
      row.date || null,
      0,
      kind === '动漫' ? cleanSummary(row.summary, 600) : null,
      kind === '动漫' ? tags : null,
      kind,
    )
    for (const tag of row.tags ?? []) {
      if (tag?.name) insertSubjectTag.run(row.id, canonicalTag(tag.name))
    }
  })
  db.exec('COMMIT')
  // Popular genre/media tags only: 18,875 distinct anime tags would swamp the
  // fuzzy matcher, ~1,600 tags must appear in at least 10 anime to survive.
  db.exec(`
    CREATE TABLE kept_tag (tag TEXT PRIMARY KEY);
    INSERT INTO kept_tag SELECT tag FROM (
      SELECT tag FROM subject_tags GROUP BY tag ORDER BY count(*) DESC LIMIT 2500
    );
    DELETE FROM subject_tags WHERE tag NOT IN (SELECT tag FROM kept_tag);
  `)

  const characters = new Set()
  const persons = new Map()
  const insertCharacter = db.prepare(
    'INSERT INTO characters (id, name, cn_name, aliases, summary, collects, comments, gender, profile) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)'
  )
  const insertTag = db.prepare('INSERT OR IGNORE INTO character_tags (character_id, tag) VALUES (?, ?)')
  process.stderr.write('characters…\n')
  db.exec('BEGIN')
  await read('character.jsonlines', line => line.includes('"role":1,'), (row) => {
    if (row.role !== 1) return
    const info = parseInfobox(row.infobox)
    characters.add(row.id)
    const gender = normalizeGender(info.fields['性别'])
    insertCharacter.run(
      row.id,
      row.name || '',
      info.cn || null,
      info.aliases.length ? JSON.stringify(info.aliases) : null,
      cleanSummary(row.summary, 700),
      row.collects ?? null,
      row.comments ?? null,
      gender ?? null,
      characterProfile(info.fields) ? JSON.stringify(characterProfile(info.fields)) : null,
    )
    // Only character-level traits are tagged: voice actor, hair/eye colour and
    // gender. Names stay out (qq_bangumi_search covers them) and so do subject
    // tags, which would add ~450k near-unique strings and make fuzzy matching slow.
    const tags = new Set()
    const canon = (tag, kind) => kind === 'hair'
      ? canonicalHairColor(tag)
      : kind === 'eye' ? canonicalEyeColor(tag) : canonicalTag(tag)
    const add = (value, limit, kind) => splitTags(value, limit).forEach(tag => tags.add(canon(tag, kind)))
    add(info.fields['声优'], 4)
    add(info.fields['CV'], 4)
    for (const key of ['属性', '屬性', '种族', '职业', '星座', '兴趣', '特技']) add(info.fields[key], 3)
    add(info.fields['发色'], 3, 'hair')
    add(info.fields['瞳色'], 3, 'eye')
    if (gender) tags.add(gender)
    for (const tag of tags) insertTag.run(row.id, tag)
  })
  db.exec('COMMIT')

  process.stderr.write('persons…\n')
  await read('person.jsonlines', line => line.includes('"type":1,'), (row) => {
    if (row.type === 1 && row.name) persons.set(row.id, row.name)
  })

  process.stderr.write('person-characters (voice actors)…\n')
  await read('person-characters.jsonlines', null, (row) => {
    if (row.type !== 0) return
    if (!kinds.has(row.subject_id) || !characters.has(row.character_id)) return
    const name = persons.get(row.person_id)
    if (!name) return
    for (const tag of splitTags(name, 1)) insertTag.run(row.character_id, tag.toLowerCase())
  })

  const insertLink = db.prepare('INSERT OR IGNORE INTO links (character_id, subject_id, type, ord) VALUES (?, ?, ?, ?)')
  process.stderr.write('subject-characters…\n')
  let links = 0
  db.exec('BEGIN')
  await read('subject-characters.jsonlines', null, (row) => {
    if (!kinds.has(row.subject_id)) return
    if (!characters.has(row.character_id)) return
    if (row.type < 1 || row.type > 3) return
    insertLink.run(row.character_id, row.subject_id, row.type, row.order ?? 0)
    links += 1
  })
  db.exec('COMMIT')
  db.exec(`
    INSERT OR IGNORE INTO character_tags (character_id, tag)
    SELECT l.character_id, st.tag
    FROM links l JOIN subject_tags st ON st.subject_id = l.subject_id;
    DROP TABLE subject_tags;
    DROP TABLE kept_tag;
  `)

  // A character whose every appearance is in an excluded (nsfw/non-anime) subject
  // is unreachable through `links`; drop it so no tool can ever surface it.
  const orphans = db.prepare('DELETE FROM characters WHERE id NOT IN (SELECT character_id FROM links)').run()
  const keptCharacters = db.prepare('SELECT count(*) AS n FROM characters').get().n
  process.stderr.write(`dropped ${orphans.changes} orphan character(s), kept ${keptCharacters}\n`)

  process.stderr.write('indexes…\n')
  db.exec(`
    CREATE INDEX links_subject ON links (subject_id);
    CREATE INDEX links_type ON links (type);
    CREATE INDEX characters_name ON characters (name);
    CREATE INDEX characters_gender ON characters (gender);
    CREATE INDEX subjects_kind ON subjects (kind);
    CREATE INDEX character_tags_tag ON character_tags (tag);
    CREATE INDEX subjects_name ON subjects (name);
    CREATE INDEX subjects_name_cn ON subjects (name_cn);
    INSERT INTO meta (key, value) VALUES
      ('source', '${zip ? 'zip' : 'dir'}'),
      ('built_at', '${new Date().toISOString()}'),
      ('anime_subjects', '${anime.size}'),
      ('acgn_subjects', '${kinds.size}'),
      ('characters', '${keptCharacters}'),
      ('links', '${links}'),
      ('nsfw_filtered', 'true'),
      ('with_tags', 'true');
  `)
  db.exec('ANALYZE; VACUUM;')
  db.close()

  const size = statSync(target).size
  process.stderr.write(
    `done: ${target} (${(size / 1024 / 1024).toFixed(1)} MB), anime=${anime.size}, characters=${characters.size}, links=${links}\n`
  )
}

const isMain = process.argv[1] && resolve(process.argv[1]) === resolve(new URL(import.meta.url).pathname)
if (isMain) {
  main().catch((error) => {
    console.error(error)
    process.exit(1)
  })
}
