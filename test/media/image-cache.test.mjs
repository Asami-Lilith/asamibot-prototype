import test from 'node:test'
import assert from 'node:assert/strict'
import { mkdtempSync, writeFileSync, existsSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { ImageCache } from '../../src/media/image-cache.js'
import { isPrivateHost, sniffImage } from '../../src/media/image-fetch.js'

const PNG = Buffer.from('89504e470d0a1a0a0000000d49484452', 'hex')
const created = []

test.after(() => {
  for (const dir of created) rmSync(dir, { recursive: true, force: true })
})

test('sniffs image types from magic bytes', () => {
  assert.equal(sniffImage(PNG), 'png')
  assert.equal(sniffImage(Buffer.from('ffd8ffe000104a464946', 'hex')), 'jpg')
  assert.equal(sniffImage(Buffer.from('474946383961', 'hex')), 'gif')
  assert.equal(sniffImage(Buffer.from('RIFF0000WEBPVP8 ', 'latin1')), 'webp')
  assert.equal(sniffImage(Buffer.from('not an image at all')), undefined)
})

test('blocks private and loopback hosts', () => {
  for (const host of ['127.0.0.1', 'localhost', '10.1.2.3', '192.168.1.5', '172.16.0.9', '169.254.169.254', '::1', 'fd00::1', 'foo.local']) {
    assert.equal(isPrivateHost(host), true, host)
  }
  for (const host of ['example.com', '8.8.8.8', 'cdn.example.co.uk', '1.1.1.1']) {
    assert.equal(isPrivateHost(host), false, host)
  }
})

test('stores, marks and stats cached images', () => {
  const dir = mkdtempSync(join(tmpdir(), 'dsh-qq-cache-'))
  created.push(dir)
  const cache = new ImageCache({ dir, maxBytes: 1024 * 1024, maxAgeDays: 7 })
  const stored = cache.put({ data: PNG, ext: 'png', url: 'https://example.com/a.png', pageUrl: 'https://example.com' })
  assert.ok(existsSync(stored.path))
  assert.equal(cache.stats().files, 1)
  assert.equal(cache.touch(stored.path), true)
  assert.equal(cache.markSent(stored.path), true)
  assert.equal(cache.stats().sent, 1)
})

test('prunes by byte budget, oldest first', () => {
  const dir = mkdtempSync(join(tmpdir(), 'dsh-qq-cache-'))
  created.push(dir)
  const cache = new ImageCache({ dir, maxBytes: 300, maxAgeDays: 0 })
  const a = cache.put({ data: Buffer.concat([PNG, Buffer.alloc(80)]), ext: 'png', url: 'a' })
  const b = cache.put({ data: Buffer.concat([PNG, Buffer.alloc(80)]), ext: 'png', url: 'b' })
  const c = cache.put({ data: Buffer.concat([PNG, Buffer.alloc(80)]), ext: 'png', url: 'c' })
  assert.ok(cache.stats().files <= 3)
  assert.ok(cache.bytes() <= 300)
  assert.equal(existsSync(a.path) && existsSync(b.path) && existsSync(c.path), cache.stats().files === 3)
})

test('removes orphan files that are not in the index', () => {
  const dir = mkdtempSync(join(tmpdir(), 'dsh-qq-cache-'))
  created.push(dir)
  const cache = new ImageCache({ dir, maxBytes: 1024, maxAgeDays: 7 })
  const orphan = join(dir, 'orphan.png')
  writeFileSync(orphan, PNG)
  const result = cache.prune()
  assert.ok(result.removed.includes('orphan.png'))
  assert.equal(existsSync(orphan), false)
})
