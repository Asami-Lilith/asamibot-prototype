import test from 'node:test'
import assert from 'node:assert/strict'

import { PASSIVE_WINDOW_MS, passiveTarget, rememberInbound, resolveReplyId } from '../../src/qq/passive.js'

test('accepts a fresh inbound id', () => {
  const seen = new Map([['ROBOT1.0_a', 1_000]])
  assert.equal(passiveTarget('ROBOT1.0_a', seen, 2_000), 'ROBOT1.0_a')
})

test('drops unknown ids', () => {
  assert.equal(passiveTarget('ROBOT1.0_missing', new Map(), 2_000), undefined)
  assert.equal(passiveTarget(undefined, new Map(), 2_000), undefined)
})

test('drops ids inside the safety margin', () => {
  const seen = new Map([['a', 0]])
  assert.equal(passiveTarget('a', seen, PASSIVE_WINDOW_MS - 60_000), 'a')
  assert.equal(passiveTarget('a', seen, PASSIVE_WINDOW_MS - 10_000), undefined)
  assert.equal(passiveTarget('a', seen, PASSIVE_WINDOW_MS + 1), undefined)
})

test('rememberInbound records ids and prunes expired entries', () => {
  const seen = new Map()
  rememberInbound(seen, 'fresh', 20_000)
  assert.equal(seen.get('fresh'), 20_000)
  for (let i = 0; i < 70; i++) seen.set(`old-${i}`, 0)
  rememberInbound(seen, 'later', PASSIVE_WINDOW_MS + 30_000)
  assert.equal(seen.get('later'), PASSIVE_WINDOW_MS + 30_000)
  assert.equal(seen.has('old-0'), false)
})

test('falls back to the chat last inbound id', () => {
  const now = 10_000
  const seen = new Map([['newest', now - 1_000], ['older', now - 1_000]])
  assert.equal(resolveReplyId(seen, { msgId: 'newest' }, undefined, now), 'newest')
  assert.equal(resolveReplyId(seen, { msgId: 'newest' }, 'older', now), 'older')
  assert.equal(resolveReplyId(seen, { msgId: 'newest' }, 'made-up', now), 'newest')
  assert.equal(resolveReplyId(seen, undefined, 'made-up', now), undefined)
})
