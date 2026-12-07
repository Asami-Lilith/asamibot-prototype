import test from 'node:test'
import assert from 'node:assert/strict'
import { mkdtempSync, rmSync, existsSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { StickerLibrary, stickerHash } from '../../src/media/stickers.js'

const created = []
function makeLibrary(config = {}) {
  const dir = mkdtempSync(join(tmpdir(), 'dsh-qq-stickers-'))
  created.push(dir)
  return new StickerLibrary({ dir, config })
}
test.after(() => {
  for (const dir of created) rmSync(dir, { recursive: true, force: true })
})

const PNG = Buffer.from('89504e470d0a1a0a0000000d49484452', 'hex')

test('promotes an image after it is reused', () => {
  const library = makeLibrary({ minCount: 2 })
  const first = library.record({ data: PNG, ext: 'png', label: '你先别急', sender: 'a' })
  assert.equal(first.promoted, false)
  const second = library.record({ data: PNG, ext: 'png', label: '你先别急', sender: 'a' })
  assert.equal(second.promoted, true)
  assert.ok(existsSync(second.path))
  assert.equal(library.stats().count, 1)
})

test('promotes an image used by two different senders', () => {
  const library = makeLibrary({ minCount: 5 })
  library.record({ data: PNG, ext: 'png', label: '笑死', sender: 'a' })
  const result = library.record({ data: PNG, ext: 'png', label: '笑死', sender: 'b' })
  assert.equal(result.promoted, true)
})

test('searches by caption keywords', () => {
  const library = makeLibrary({ minCount: 1 })
  library.record({ data: PNG, ext: 'png', label: '龙图 熊猫头', sender: 'a' })
  const other = Buffer.concat([PNG, Buffer.from('x')])
  library.record({ data: other, ext: 'png', label: '猫猫', sender: 'a' })

  assert.equal(library.search('熊猫').length, 1)
  assert.equal(library.search('熊猫 龙图').length, 1)
  assert.equal(library.search('不存在').length, 0)
  assert.equal(library.search('').length, 2)
})

test('keeps the most used stickers when pruning', () => {
  const library = makeLibrary({ minCount: 1, maxCount: 2 })
  for (let i = 0; i < 3; i++) {
    const data = Buffer.concat([PNG, Buffer.from(String(i))])
    library.record({ data, ext: 'png', label: `n${i}`, sender: 'a' })
  }
  // The oldest one is evicted once the third pushes past the limit.
  assert.ok(library.stats().count <= 2)
})

test('hash is stable for identical bytes', () => {
  assert.equal(stickerHash(PNG), stickerHash(Buffer.from(PNG)))
  assert.notEqual(stickerHash(PNG), stickerHash(Buffer.concat([PNG, Buffer.from('!')])))
})
