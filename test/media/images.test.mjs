import assert from 'node:assert/strict'
import { mkdtempSync, mkdirSync, writeFileSync, existsSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { isImageAttachment, loadImageIndex, pruneChatImages } from '../../src/media/images.js'

const created = []

function makeChat() {
  const dir = mkdtempSync(join(tmpdir(), 'dsh-qq-img-'))
  mkdirSync(join(dir, 'images'), { recursive: true })
  created.push(dir)
  return dir
}

// /tmp is a small tmpfs on the deployment host; never leave the fixtures behind.
test.after(() => {
  for (const dir of created) rmSync(dir, { recursive: true, force: true })
})

function addImage(chatDir, name, bytes, at, extra = {}) {
  writeFileSync(join(chatDir, 'images', name), Buffer.alloc(bytes, 1))
  const index = loadImageIndex(chatDir)
  const existing = index.images.filter(entry => entry.ref !== `images/${name}`)
  writeFileSync(join(chatDir, 'images', 'index.json'), JSON.stringify({
    version: 1,
    images: [...existing, { ref: `images/${name}`, bytes, at, seq: extra.seq ?? 1 }],
  }))
}

test('recognizes image attachments by type or filename', () => {
  assert.equal(isImageAttachment({ content_type: 'image/png' }), true)
  assert.equal(isImageAttachment({ filename: 'x.JPG' }), true)
  assert.equal(isImageAttachment({ content_type: 'application/pdf', filename: 'a.pdf' }), false)
})

test('prunes by age and keeps the index entry marked', () => {
  const chat = makeChat()
  const old = new Date(Date.now() - 40 * 24 * 3600 * 1000).toISOString()
  const recent = new Date().toISOString()
  addImage(chat, '000001-old.jpg', 100, old, { seq: 1 })
  addImage(chat, '000002-new.jpg', 100, recent, { seq: 2 })

  const pruned = pruneChatImages(chat, { maxBytes: 10_000, maxAgeDays: 30 })
  assert.deepEqual(pruned, ['images/000001-old.jpg'])
  assert.equal(existsSync(join(chat, 'images', '000001-old.jpg')), false)
  assert.equal(existsSync(join(chat, 'images', '000002-new.jpg')), true)

  const index = loadImageIndex(chat)
  const entry = index.images.find(item => item.ref === 'images/000001-old.jpg')
  assert.equal(entry.pruned, true)
  assert.match(readFileSync(join(chat, 'images', 'pruned.jsonl'), 'utf8'), /000001-old/)
})

test('prunes oldest images when the byte budget is exceeded', () => {
  const chat = makeChat()
  const now = new Date()
  // 6MB + 6MB with a 10MB budget: the older one must go. Small files keep the
  // test cheap on hosts where /tmp is a tmpfs.
  addImage(chat, '000001-a.jpg', 6 * 1024 * 1024, new Date(now - 2000).toISOString(), { seq: 1 })
  addImage(chat, '000002-b.jpg', 6 * 1024 * 1024, new Date(now - 1000).toISOString(), { seq: 2 })

  const pruned = pruneChatImages(chat, { maxBytes: 10 * 1024 * 1024, maxAgeDays: 30 })
  assert.deepEqual(pruned, ['images/000001-a.jpg'])
  assert.equal(existsSync(join(chat, 'images', '000002-b.jpg')), true)
})

test('identifies real image bytes instead of trusting QQ metadata', async () => {
  const dir = makeChat()
  const jpeg = Buffer.from([0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 0x4a, 0x46, 0x49, 0x46, 0x00, 0x01])
  const previous = globalThis.fetch
  globalThis.fetch = async () => ({
    ok: true,
    arrayBuffer: async () => jpeg.buffer.slice(jpeg.byteOffset, jpeg.byteOffset + jpeg.byteLength),
  })
  try {
    const stored = await import('../../src/media/images.js').then(({ storeIncomingImage }) => storeIncomingImage(dir, {
      seq: 7,
      attachment: { url: 'https://example.test/x', content_type: 'image/png', filename: 'x.png' },
    }))
    assert.match(stored.ref, /\.jpg$/)
    assert.equal(stored.contentType, 'image/jpeg')
    assert.equal(existsSync(join(dir, stored.ref)), true)
  } finally {
    globalThis.fetch = previous
  }
})

test('reads dimensions from the bytes and rejects non-images', async () => {
  const dir = makeChat()
  const png = Buffer.alloc(33)
  Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]).copy(png, 0)
  png.writeUInt32BE(1080, 16)
  png.writeUInt32BE(1037, 20)
  const previous = globalThis.fetch
  globalThis.fetch = async () => ({
    ok: true,
    arrayBuffer: async () => png.buffer.slice(png.byteOffset, png.byteOffset + png.byteLength),
  })
  try {
    const { storeIncomingImage } = await import('../../src/media/images.js')
    const stored = await storeIncomingImage(dir, {
      seq: 8,
      attachment: { url: 'https://example.test/y', content_type: 'image/jpeg', filename: 'y.jpg' },
    })
    assert.match(stored.ref, /\.png$/)
    assert.deepEqual({ width: stored.width, height: stored.height, type: stored.contentType },
      { width: 1080, height: 1037, type: 'image/png' })

    globalThis.fetch = async () => ({
      ok: true,
      arrayBuffer: async () => new TextEncoder().encode('<html>nope</html>').buffer,
    })
    await assert.rejects(
      () => storeIncomingImage(dir, { seq: 9, attachment: { url: 'https://example.test/z', content_type: 'image/png' } }),
      /not a supported image/,
    )
  } finally {
    globalThis.fetch = previous
  }
})
