import test from 'node:test'
import assert from 'node:assert/strict'
import { mkdtempSync, writeFileSync, mkdirSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { DatabaseSync } from 'node:sqlite'

import { Bangumi } from '../../src/bangumi/index.js'
import { canonicalEyeColor, canonicalHairColor, canonicalTag } from '../../src/bangumi/tags.js'
import { assertToolEnabled, loadWorkspaceTools } from '../../src/chat/workspace-tools.js'
import { cleanSummary, parseInfobox } from '../../scripts/bangumi-import.mjs'

function fixture() {
  const dir = mkdtempSync(join(tmpdir(), 'dsh-bgm-'))
  const dbPath = join(dir, 'bangumi.db')
  const db = new DatabaseSync(dbPath)
  db.exec(`
    CREATE TABLE characters (id INTEGER PRIMARY KEY, name TEXT, cn_name TEXT, aliases TEXT, summary TEXT, collects INTEGER, comments INTEGER, gender TEXT);
    CREATE TABLE character_tags (character_id INTEGER, tag TEXT, PRIMARY KEY (character_id, tag));
    CREATE TABLE subjects (id INTEGER PRIMARY KEY, name TEXT, name_cn TEXT, score REAL, rank INTEGER, date TEXT, nsfw INTEGER DEFAULT 0, summary TEXT, tags TEXT, kind TEXT DEFAULT '动漫');
    CREATE TABLE links (character_id INTEGER, subject_id INTEGER, type INTEGER, ord INTEGER, PRIMARY KEY (character_id, subject_id));
  `)
  db.prepare('INSERT INTO characters VALUES (?, ?, ?, ?, ?, ?, ?, ?)')
    .run(1, 'ルルーシュ', '鲁路修', JSON.stringify(['L.L.']), '简介', 100, 5, '男')
  db.prepare('INSERT INTO characters VALUES (?, ?, ?, ?, ?, ?, ?, ?)')
    .run(2, 'C.C.', null, null, '魔女', 80, 3, '女')
  db.prepare('INSERT INTO characters VALUES (?, ?, ?, ?, ?, ?, ?, ?)')
    .run(3, 'NSFW 角色', '隐藏角色', null, '不该出现', 0, 0, '无')
  db.prepare('INSERT INTO characters VALUES (?, ?, ?, ?, ?, ?, ?, ?)')
    .run(4, '无性别角色', '无性别角色', null, '测试', 0, 0, '无')
  db.prepare('INSERT INTO characters VALUES (?, ?, ?, ?, ?, ?, ?, ?)')
    .run(5, '游戏角色', '游戏角色', null, '游戏', 0, 0, '男')
  db.prepare('INSERT INTO subjects VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)')
    .run(10, 'コードギアス', '反叛的鲁路修', 8.3, 84, '2008-04-06', 0, '简介', '["机战"]', '动漫')
  db.prepare('INSERT INTO subjects VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)')
    .run(11, 'R18 作品', '隐藏作品', 7.0, 9999, '2020-01-01', 1, 'nsfw', '[]', '动漫')
  db.prepare('INSERT INTO subjects VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)')
    .run(12, '2020 作品', '2020作品', 9.1, 20, '2020-04-01', 0, '简介', '[]', '动漫')
  db.prepare('INSERT INTO subjects VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)')
    .run(13, '某游戏', '某游戏', 8.0, 100, '2015-06-01', 0, '简介', '[]', '游戏')
  db.prepare('INSERT INTO links VALUES (?, ?, ?, ?)').run(1, 10, 1, 0)
  db.prepare('INSERT INTO links VALUES (?, ?, ?, ?)').run(2, 10, 2, 1)
  db.prepare('INSERT INTO links VALUES (?, ?, ?, ?)').run(3, 11, 1, 0)
  db.prepare('INSERT INTO links VALUES (?, ?, ?, ?)').run(1, 12, 2, 0)
  db.prepare('INSERT INTO links VALUES (?, ?, ?, ?)').run(4, 10, 3, 2)
  db.prepare('INSERT INTO links VALUES (?, ?, ?, ?)').run(5, 13, 1, 0)
  for (const row of [[1, '黑发'], [1, '花泽香菜'], [2, '银发'], [3, '不明']]) {
    db.prepare('INSERT OR IGNORE INTO character_tags VALUES (?, ?)').run(row[0], row[1])
  }
  db.close()
  return { dir, dbPath }
}

function client(dbPath) {
  return new Bangumi({ dbPath, mirrors: [], logger: { warn() {} } })
}

test('random never returns an nsfw subject even when links point at one', () => {
  const { dbPath } = fixture()
  const bgm = client(dbPath)
  for (let index = 0; index < 40; index++) {
    const picked = bgm.random()
    assert.ok(picked)
    assert.ok([10, 12].includes(picked.subject.id))
    assert.ok([1, 2, 4].includes(picked.character.id))
  }
  bgm.close()
})

test('random can be restricted to 主角', () => {
  const { dbPath } = fixture()
  const bgm = client(dbPath)
  for (let index = 0; index < 20; index++) {
    const picked = bgm.random({ role: '主角' })
    assert.equal(picked.subject.roleType, 1)
    assert.equal(picked.character.id, 1)
  }
  bgm.close()
})

test('minScore filters low-scored anime', () => {
  const { dbPath } = fixture()
  const bgm = client(dbPath)
  const picked = bgm.random({ minScore: 8 })
  assert.ok(picked.subject.score >= 8)
  bgm.close()
})

test('filters by gender, year and score comparison', () => {
  const { dbPath } = fixture()
  const bgm = client(dbPath)
  assert.equal(bgm.random({ gender: '女' }).character.id, 2)
  assert.equal(bgm.random({ gender: '无' }).character.id, 4)
  assert.equal(bgm.random({ year: 2020 }).subject.id, 12)
  assert.equal(bgm.random({ score: { op: '=', value: 8.3 } }).subject.id, 10)
  assert.equal(bgm.random({ score: { op: '>', value: 9 } }).subject.id, 12)
  bgm.close()
})

test('kind restricts the draw to one ACGN category', () => {
  const { dbPath } = fixture()
  const bgm = client(dbPath)
  for (let index = 0; index < 20; index++) {
    assert.ok([10, 12].includes(bgm.random().subject.id)) // default stays 动漫
  }
  assert.equal(bgm.random({ kind: '游戏' }).subject.id, 13)
  assert.ok([10, 12].includes(bgm.random({ kind: '动漫' }).subject.id))
  assert.ok([10, 12, 13].includes(bgm.random({ kind: 'acgn' }).subject.id))
  bgm.close()
})

test('fuzzy-matches tag words and reports unknown ones', () => {
  const { dbPath } = fixture()
  const bgm = client(dbPath)
  assert.equal(bgm.random({ tags: ['黑发'] }).character.id, 1)
  assert.equal(bgm.random({ tags: ['黑髪'] }).character.id, 1)
  assert.equal(bgm.random({ tags: ['黑头发'] }).character.id, 1)
  assert.deepEqual(bgm.matchTags(['黑头发']).missing, [])
  const missing = bgm.random({ tags: ['完全不存在的标签'] })
  assert.deepEqual(missing.missingTags, ['完全不存在的标签'])
  bgm.close()
})

test('search matches Chinese names and aliases', () => {
  const { dbPath } = fixture()
  const bgm = client(dbPath)
  assert.equal(bgm.searchCharacters('鲁路修')[0].id, 1)
  assert.equal(bgm.searchCharacters('L.L.')[0].id, 1)
  assert.equal(bgm.searchSubjects('鲁路修')[0].id, 10)
  bgm.close()
})

test('charactersOf lists the main cast first', () => {
  const { dbPath } = fixture()
  const bgm = client(dbPath)
  const cast = bgm.charactersOf(10)
  assert.deepEqual(cast.map(item => item.id), [1, 2, 4])
  bgm.close()
})

test('parses aliases out of a raw infobox', () => {
  const parsed = parseInfobox('{{Infobox Crt\r\n|简体中文名= 鲁路修\r\n|别名={\r\n[L.L.]\r\n[英文名|Lelouch]\r\n}\r\n|性别= 男\r\n}}')
  assert.equal(parsed.cn, '鲁路修')
  assert.deepEqual(parsed.aliases, ['L.L.', 'Lelouch'])
  assert.equal(parsed.fields['性别'], '男')
})

test('cleanSummary collapses CRLF and truncates', () => {
  assert.equal(cleanSummary('a\r\n\r\n\r\nb', 100), 'a\n\nb')
  assert.equal(cleanSummary('x'.repeat(20), 10).length, 10)
})

test('workspace tools.json disables a tool by name', () => {
  const root = mkdtempSync(join(tmpdir(), 'dsh-tools-'))
  mkdirSync(join(root, 'lili'))
  assert.doesNotThrow(() => assertToolEnabled({ workspaceRoot: root, botId: 'lili', toolName: 'qq_bangumi_random' }))
  writeFileSync(join(root, 'lili', 'tools.json'), JSON.stringify({ disabled: ['qq_bangumi_random'] }))
  assert.equal(loadWorkspaceTools(root, 'lili').disabled.has('qq_bangumi_random'), true)
  assert.throws(
    () => assertToolEnabled({ workspaceRoot: root, botId: 'lili', toolName: 'qq_bangumi_random' }),
    /tools\.json/,
  )
})

test('canonicalises hair/eye colour synonyms', () => {
  assert.equal(canonicalTag('金髪'), '金发')
  assert.equal(canonicalTag('棕髮'), '棕发')
  assert.equal(canonicalTag('长头发'), '长发')
  assert.equal(canonicalHairColor('黑色'), '黑发')
  assert.equal(canonicalHairColor('金色'), '金发')
  assert.equal(canonicalEyeColor('绿色'), '绿瞳')
  assert.equal(canonicalTag('花泽香菜'), '花泽香菜')
})
