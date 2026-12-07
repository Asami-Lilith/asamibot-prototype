import assert from 'node:assert/strict'
import { test } from 'node:test'

import { buildHistorySeed, describeSeed } from '../../src/agent/seed.js'

const records = [
  { at: '2026-11-24T10:00:00Z', sender: 'u1', content: '今天跑团谁来' },
  { at: '2026-11-24T10:00:10Z', sender: 'u1', content: '带我一个' },
  { at: '2026-11-24T10:00:20Z', sender: 'bot', content: '好，我开房' },
  { at: '2026-11-24T10:01:00Z', sender: 'u2', content: '龙图能生成吗' },
]

test('seed keeps chronological turns with contiguous seq numbers', () => {
  const { events, included } = buildHistorySeed(records, { maxChars: 10000 })
  assert.equal(included, 4)
  assert.deepEqual(describeSeed(events), {
    events: 12,
    messages: 3,
    turns: 2,
    firstSeq: 0,
    lastSeq: 11,
  })
  assert.deepEqual(events.map(event => event.seq), Array.from({ length: 12 }, (_, index) => index))
  assert.deepEqual(events.map(event => event.type), [
    'turn/start', 'step/start', 'system/message', 'user/message', 'assistant/message', 'step/end', 'turn/end',
    'turn/start', 'step/start', 'user/message', 'step/end', 'turn/end',
  ])
})

test('seed assistant events wrap the message and carry no reasoning', () => {
  const { events } = buildHistorySeed(records, { maxChars: 10000 })
  const assistant = events.find(event => event.type === 'assistant/message')
  assert.equal(typeof assistant.data.turn, 'number')
  assert.equal(typeof assistant.data.step, 'number')
  assert.equal(assistant.data.message.role, 'assistant')
  assert.equal(assistant.data.message.source.kind, 'model')
  assert.deepEqual(assistant.data.message.content, [{ type: 'text', text: '好，我开房' }])
  assert.deepEqual(assistant.data.stream, [])
  assert.equal(assistant.surfaceOp, 'append')
})

test('seed merges consecutive same-role messages', () => {
  const { events } = buildHistorySeed(records.slice(0, 2), { maxChars: 10000 })
  const user = events.find(event => event.type === 'user/message')
  assert.equal(user.data.content[0].text, '今天跑团谁来\n带我一个')
})

test('seed skips a single oversized message instead of dropping older context', () => {
  const withHuge = [
    { sender: 'u1', content: '旧消息' },
    { sender: 'u1', content: 'x'.repeat(5000) },
    { sender: 'bot', content: '新回复' },
  ]
  const { events, dropped } = buildHistorySeed(withHuge, { maxChars: 1000 })
  assert.equal(dropped, 1)
  const user = events.find(event => event.type === 'user/message')
  assert.equal(user.data.content[0].text, '旧消息')
})

test('seed opens with a user message even when history starts with the bot', () => {
  const botFirst = [
    { sender: 'bot', content: '开场白' },
    { sender: 'u1', content: '你好' },
    { sender: 'bot', content: '你好呀' },
  ]
  const { events } = buildHistorySeed(botFirst, { maxChars: 10000 })
  assert.equal(events[0].type, 'turn/start')
  assert.equal(events[1].type, 'step/start')
  assert.equal(events[2].type, 'system/message')
  const firstMessage = events.find(event => event.type === 'user/message')
  assert.equal(firstMessage.data.content[0].text, '你好')
})
