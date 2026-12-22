import assert from 'node:assert/strict'
import { mkdtempSync, mkdirSync, writeFileSync, existsSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { AigengtuArchive, AIGENGTU_TONES } from '../../src/aigengtu/index.js'
import { registerTools } from '../../src/chat/tools.js'

const created = []
test.after(() => {
  for (const dir of created) rmSync(dir, { recursive: true, force: true })
})

const WEBP = Buffer.from('UklGRiIAAABXRUJQVlA4IBYAAAAwAQCdASoBAAEADsD+JaQAA3AAAAAA', 'base64')
const PNG = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=', 'base64')

function fixture() {
  const root = mkdtempSync(join(tmpdir(), 'dsh-qq-aigengtu-'))
  created.push(root)
  mkdirSync(join(root, 'archive', 'images', 'original'), { recursive: true })
  const row = (id, alt, tones, extra = {}) => ({
    id,
    alt,
    name: alt,
    is_meme: true,
    language: 'zh',
    caption_type: 'meme_caption',
    quote_value: 0.8,
    caption_tones: tones,
    src: `images/original/${id}.webp`,
    w: 512,
    h: 512,
    story: `story ${id}`,
    original: `https://example.test/${id}.webp`,
    ...extra,
  })
  const rows = [
    row('001', '可爱地歪头', { cute: 0.9, self_deprecating: 0.6 }),
    row('002', '摸摸头就好了', { cute: 0.8, healing: 0.7 }),
    row('003', '阴阳怪气地鼓掌', { sarcastic: 0.9 }),
    row('004', '不该出现的擦边', { cute: 0.9, suggestive: 0.9 }),
    row('005', '客观描述这张图', { cute: 0.9 }, { caption_type: 'descriptive' }),
    row('006', '我操，又错了', { cute: 0.9 }),
    row('007', '缺图', { cute: 0.9 }, { src: 'images/original/missing.webp' }),
    row('008', '引用价值太低', { cute: 0.9 }, { quote_value: 0.1 }),
  ]
  writeFileSync(join(root, 'archive', 'data.json'), JSON.stringify(rows))
  for (const id of ['001', '002', '003', '004', '005', '006', '008']) {
    writeFileSync(join(root, 'archive', 'images', 'original', `${id}.webp`), id === '002' ? PNG : WEBP)
  }
  return root
}

test('indexes only safe meme captions and keeps the tone groups', () => {
  const archive = new AigengtuArchive({ root: fixture() })
  assert.equal(archive.available, true)
  const stats = archive.stats()
  assert.equal(stats.items, 3)
  assert.equal(stats.byTone.cute, 2)
  assert.equal(stats.byTone.sarcastic, 1)
  assert.equal(stats.byTone.healing, 1)
  assert.equal(stats.byTone.aggressive, 0)
})

test('search returns unique captions, honors count, exclude, type and tone', () => {
  const archive = new AigengtuArchive({ root: fixture() })
  const first = archive.search({ tone: 'cute', count: 5, random: () => 0 })
  assert.equal(first.tone, 'cute')
  assert.equal(first.label, AIGENGTU_TONES.cute)
  assert.equal(first.total, 2)
  assert.equal(first.candidates.length, 2)
  assert.equal(new Set(first.candidates.map(item => item.id)).size, 2)

  const excluded = archive.search({ tone: 'cute', count: 5, exclude: ['001'], random: () => 0 })
  assert.deepEqual(excluded.candidates.map(item => item.id), ['002'])

  const typed = archive.search({ tone: 'cute', count: 5, type: 'character_line' })
  assert.equal(typed.total, 0)
  assert.throws(() => archive.search({ tone: 'nope' }), /unknown aigengtu tone/)
  assert.throws(() => archive.search({ tone: 'cute', count: 21 }), /count must be/)
})

test('get returns one exact image path and rejects unknown ids', () => {
  const root = fixture()
  const archive = new AigengtuArchive({ root })
  const item = archive.get('001')
  assert.equal(item.id, '001')
  assert.equal(item.caption, '可爱地歪头')
  assert.equal(item.imagePath, join(root, 'archive', 'images', 'original', '001.webp'))
  assert.equal(existsSync(item.imagePath), true)
  assert.throws(() => archive.get('999'), /unknown aigengtu id/)
})

test('qq_sticker searches archive captions and materializes an exact image', async () => {
  const root = fixture()
  const cacheDir = join(root, 'cache')
  mkdirSync(cacheDir, { recursive: true })
  const registered = []
  const ctx = {
    get(name) {
      if (name !== 'tools') return undefined
      return { register(tool) { registered.push(tool); return () => {} } }
    },
    effect(callback) { callback(); return () => {} },
  }
  const runtime = {
    workspaceRoot: root,
    listChats: () => [],
    canonicalBotId: botId => botId,
    stickersFor: () => ({
      search: () => [{ path: '/tmp/group-sticker.webp', hash: 'abc123', count: 3, labels: ['笑死'], lastSeenAt: '2026-12-08T00:00:00Z' }],
    }),
    imageCache: () => ({
      put({ data, ext }) {
        const path = join(cacheDir, `meme-${Date.now()}-${Math.random().toString(36).slice(2)}.${ext}`)
        writeFileSync(path, data)
        return { path, bytes: data.length }
      },
    }),
  }
  const logger = { warn() {}, info() {}, error() {} }
  registerTools(ctx, runtime, logger, {
    kaomoji: { enabled: false },
    aigengtu: { enabled: true, archiveRoot: root },
  })

  const tool = registered.find(item => item.name === 'qq_sticker')
  assert.ok(tool)
  const search = await tool.execute({ tone: 'cute', count: 2 })
  assert.equal(search.mode, 'archive-search')
  assert.equal(search.candidates.length, 2)
  assert.ok(search.candidates[0].tones.includes('可爱撒娇'))

  const withPaths = await tool.execute({ tone: 'cute', count: 2, withPaths: true })
  assert.ok(withPaths.candidates.every(candidate => candidate.path && existsSync(candidate.path)))

  const item = await tool.execute({ id: '001' })
  assert.equal(item.mode, 'archive-item')
  assert.equal(item.caption, '可爱地歪头')
  assert.equal(existsSync(item.path), true)
  assert.match(tool.output.render({}, item)[0].text, /read_image/)

  // The archive names every file .webp, but this one is actually PNG bytes.
  const pngItem = await tool.execute({ id: '002' })
  assert.equal(existsSync(pngItem.path), true)
  assert.match(pngItem.path, /\.png$/)

  const group = await tool.execute({ source: 'group', query: '笑', limit: 2 })
  assert.equal(group.mode, 'group-search')
  assert.equal(group.stickers[0].hash, 'abc123')
  assert.match(tool.output.render({}, group)[0].text, /群友表情包/)
})
