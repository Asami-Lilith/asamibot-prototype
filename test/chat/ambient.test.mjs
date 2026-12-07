import assert from 'node:assert/strict'
import { test } from 'node:test'

import { formatAmbientLine } from '../../src/agent/channel.js'
import { ambientTurnPayload } from '../../src/chat/runtime.js'

const at = '2026-12-07T05:38:42.919Z'

test('ambient line keeps the ordinary text as-is', () => {
  assert.equal(
    formatAmbientLine({ at, sender: 'alice', content: '晚上好' }),
    `[${at}] alice: 晚上好`,
  )
})

test('ambient line marks image-only messages', () => {
  assert.equal(
    formatAmbientLine({ at, sender: 'alice', content: '', images: [{ ref: 'images/000648-a.jpg' }] }),
    `[${at}] alice: （图片×1）`,
  )
})

test('ambient line counts every image in one message', () => {
  const images = [{ ref: 'images/a.jpg' }, { ref: 'images/b.jpg' }]
  assert.equal(
    formatAmbientLine({ at, sender: 'alice', content: '看看这个', images }),
    `[${at}] alice: （图片×2）看看这个`,
  )
})

test('ambient line tolerates a missing message', () => {
  assert.equal(formatAmbientLine(undefined), '[] : ')
})

test('ambient payload keeps image refs and the chat workspace directory', () => {
  const dir = '/tmp/lili/groups/abc'
  const payload = ambientTurnPayload({
    key: 'lili:group:abc',
    botId: 'lili',
    kind: 'group',
    chatId: 'abc',
    title: '群 abc',
    messages: [
      { at, sender: 'alice', content: '', id: 'm1', images: [{ ref: 'images/000648-a.jpg' }], seedCount: 3, dir },
      { at, sender: 'bob', content: '看这个', id: 'm2', images: [{ ref: 'images/000649-b.jpg' }], seedCount: 3, dir },
    ],
  })
  assert.equal(payload.via, 'ambient')
  assert.equal(payload.dir, dir)
  assert.equal(payload.msgId, 'm2')
  assert.equal(payload.messages[1].images[0].ref, 'images/000649-b.jpg')
})
