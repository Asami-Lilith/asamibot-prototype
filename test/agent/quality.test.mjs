import test from 'node:test'
import assert from 'node:assert/strict'

import { inspectReply } from '../../src/agent/quality.js'

test('flags replacement characters', () => {
  const verdict = inspectReply('刚说的字段是指本\uFFFD\uFFFD，方便你写事件处理时利用。')
  assert.equal(verdict.garbled, true)
  assert.equal(verdict.reason, 'replacement')
})

test('flags a script soup', () => {
  const verdict = inspectReply('升汇总 province los ps отсутุกล Treatment等于נ artistic衝极点ilers')
  assert.equal(verdict.garbled, true)
  assert.equal(verdict.reason, 'script-soup')
})

test('leaves a normal Chinese reply alone', () => {
  const verdict = inspectReply('（轻轻整理了一下贝雷帽）我回来了。有什么需要我效劳的吗？')
  assert.equal(verdict.garbled, false)
})

test('tolerates a quoted foreign word', () => {
  const verdict = inspectReply('这个词的英文是 coherence，中文一般译作连贯性。')
  assert.equal(verdict.garbled, false)
})

test('empty text is not garbage', () => {
  assert.equal(inspectReply('').garbled, false)
})

test('detects delivery receipts but not real short replies', async () => {
  const { isMetaAck } = await import('../../src/agent/quality.js')
  for (const text of ['已回复。', '（已发送）', '已处理', '已回复', '已通知完毕']) {
    assert.equal(isMetaAck(text), true, text)
  }
  for (const text of ['收到', '好的', '已回复你的问题了吗', '我回复一下他的问题', '晚安']) {
    assert.equal(isMetaAck(text), false, text)
  }
})

test('detects near-duplicate replies', async () => {
  const { isDuplicateReply, similarity } = await import('../../src/agent/quality.js')
  const a = '找了一圈，回来的都是不相干的图标，一张能用的「大肥鱼」都没有，所以这次就不乱发了。你们群里要是存过，发一张，我收进图库。'
  const b = '找了一圈，回来的都是不相干的图标，一张能用的「大肥鱼」都没有，所以这次就不乱发了。你们群里要是存过，发一张过来，我收进图库。'
  const c = '好的，我这就去查一下 GTNH 的聚变堆配方。'
  assert.ok(similarity(a, b) > 0.9)
  assert.equal(isDuplicateReply(a, b), true)
  assert.equal(isDuplicateReply(a, c), false)
  assert.equal(isDuplicateReply('短句', '短句'), true)
})

test('silent markers are receipts too', async () => {
  const { isMetaAck } = await import('../../src/agent/quality.js')
  for (const text of ['（结束回合）', '(沉默)', '【保持沉默】', '（不回复）']) {
    assert.equal(isMetaAck(text), true, text)
  }
})
