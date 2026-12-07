import test from 'node:test'
import assert from 'node:assert/strict'

import { markdownAlt, markdownImageContent } from '../../src/qq/markdown.js'

test('builds an image-only message', () => {
  assert.equal(
    markdownImageContent({ url: 'qqbot-media://image/v1/abc' }),
    '![图片](qqbot-media://image/v1/abc)',
  )
})

test('puts the caption above the image with a blank line', () => {
  assert.equal(
    markdownImageContent({ text: '你先别急', url: 'https://x/y.png' }),
    '你先别急\n\n![你先别急](https://x/y.png)',
  )
})

test('sanitizes alt text and supports explicit size', () => {
  assert.equal(markdownAlt('a\n[b]'), 'a  b')
  assert.equal(markdownAlt('', '图片'), '图片')
  assert.equal(
    markdownImageContent({ text: '图', url: 'https://x/y.png', width: 208, height: 320 }),
    '图\n\n![图 #208px #320px](https://x/y.png)',
  )
})

test('reads dimensions from common image headers', async () => {
  const { sniffSize } = await import('../../src/media/image-fetch.js')

  const png = Buffer.alloc(24)
  Buffer.from('89504e470d0a1a0a', 'hex').copy(png, 0)
  png.writeUInt32BE(320, 16)
  png.writeUInt32BE(208, 20)
  assert.deepEqual(sniffSize(png), { width: 320, height: 208 })

  const gif = Buffer.alloc(24)
  gif.write('GIF89a', 0, 'latin1')
  gif.writeUInt16LE(200, 6)
  gif.writeUInt16LE(150, 8)
  assert.deepEqual(sniffSize(gif), { width: 200, height: 150 })

  const jpeg = Buffer.alloc(40)
  jpeg.writeUInt16BE(0xffd8, 0)
  jpeg.writeUInt16BE(0xffc0, 2)
  jpeg.writeUInt16BE(11, 4)
  jpeg.writeUInt16BE(150, 7)
  jpeg.writeUInt16BE(200, 9)
  assert.deepEqual(sniffSize(jpeg), { width: 200, height: 150 })
})

test('classifies image urls for delivery', async () => {
  const { classifyImageUrl } = await import('../../src/qq/markdown.js')
  assert.equal(classifyImageUrl('https://x/a.gif'), 'gif')
  assert.equal(classifyImageUrl('https://x/a.GIF?w=1'), 'gif')
  assert.equal(classifyImageUrl('https://x/a.svg'), 'svg')
  assert.equal(classifyImageUrl('https://x/a.png'), 'static')
  assert.equal(classifyImageUrl('https://x/a.jpg#x'), 'static')
})
