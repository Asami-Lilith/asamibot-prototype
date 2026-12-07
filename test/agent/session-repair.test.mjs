import test from 'node:test'
import assert from 'node:assert/strict'

import { repairEvents, repairSessionBytes } from '../../src/agent/session-repair.js'
import { decodeFrames, encodeFrame } from '../../src/agent/zstd-frames.js'

const anonymous = JSON.stringify({ type: 'user/message', seq: 2, data: { content: [{ type: 'text', text: 'hi' }], source: { kind: 'user' } } })
const identified = JSON.stringify({ type: 'user/message', seq: 1, data: { id: 'abc', role: 'user', content: [], source: { kind: 'user' } } })

test('identifies anonymous surface events without touching others', () => {
  const result = repairEvents(`${identified}\n${anonymous}\n`)
  const lines = result.text.trim().split('\n').map(line => JSON.parse(line))
  assert.equal(result.repaired, 1)
  assert.equal(lines[0].data.id, 'abc')
  assert.equal(typeof lines[1].data.id, 'string')
  assert.equal(lines[1].data.role, 'user')
  assert.equal(lines[1].data.source.kind, 'user')
})

test('keeps an assistant message envelope intact', () => {
  const assistant = JSON.stringify({ type: 'assistant/message', seq: 3, data: { message: { role: 'assistant', content: [] } } })
  const result = repairEvents(`${assistant}\n`)
  const event = JSON.parse(result.text.trim())
  assert.equal(typeof event.data.message.id, 'string')
  assert.equal(event.data.message.role, 'assistant')
  assert.equal(event.data.message.source.kind, 'model')
})

test('round-trips a multi-frame container', () => {
  const frames = Buffer.concat([encodeFrame(`${identified}\n`), encodeFrame(`${anonymous}\n`)])
  const decoded = decodeFrames(frames)
  assert.equal(decoded.trim().split('\n').length, 2)
  const repaired = repairSessionBytes(frames)
  assert.equal(repaired.repaired, 1)
  const roundTrip = decodeFrames(repaired.bytes)
  const events = roundTrip.trim().split('\n').map(line => JSON.parse(line))
  assert.equal(events.length, 2)
  assert.equal(typeof events[1].data.id, 'string')
})

test('reports zero repairs for a clean log', () => {
  const frames = Buffer.concat([encodeFrame(`${identified}\n`)])
  assert.equal(repairSessionBytes(frames).repaired, 0)
})
