import test from 'node:test'
import assert from 'node:assert/strict'

import { buildTuwenCard } from '../../src/qq/cards.js'

const base = {
  title: '  iPhone 17 Pro 发布  ',
  description: '全新 A20 芯片\n钛金属机身',
  url: 'https://news.qq.com/a/1',
  picUrl: 'https://inews.gtimg.com/a.jpg',
}

test('builds a tuwen card and normalizes whitespace', () => {
  assert.deepEqual(buildTuwenCard(base), {
    type: 'tuwen',
    content: {
      title: 'iPhone 17 Pro 发布',
      description: '全新 A20 芯片 钛金属机身',
      url: 'https://news.qq.com/a/1',
      pic_url: 'https://inews.gtimg.com/a.jpg',
    },
  })
})

test('rejects non-https card links', () => {
  assert.throws(() => buildTuwenCard({ ...base, url: 'http://news.qq.com/a' }), /https/)
  assert.throws(() => buildTuwenCard({ ...base, picUrl: 'qqbot-media://image/v1/x' }), /https/)
})

test('rejects a missing or too long title/description', () => {
  assert.throws(() => buildTuwenCard({ ...base, title: '  ' }), /title/)
  assert.throws(() => buildTuwenCard({ ...base, title: 'x'.repeat(51) }), /title/)
  assert.throws(() => buildTuwenCard({ ...base, description: '' }), /description/)
  assert.throws(() => buildTuwenCard({ ...base, description: 'x'.repeat(201) }), /description/)
})

test('rejects links longer than the documented limit', () => {
  const long = `https://x.com/${'a'.repeat(1030)}`
  assert.throws(() => buildTuwenCard({ ...base, url: long }), /1024/)
})
