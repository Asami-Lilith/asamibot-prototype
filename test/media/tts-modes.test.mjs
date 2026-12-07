import test from 'node:test'
import assert from 'node:assert/strict'

import { buildTtsRequest } from '../../src/media/tts.js'
import { botIdFromWorkspace } from '../../src/media/dragon.js'

test('clone mode sends the reference sample and the style', () => {
  const body = buildTtsRequest({
    mode: 'clone',
    text: '你好',
    style: '温柔地',
    refDataUri: 'data:audio/wav;base64,AAA',
  })
  assert.equal(body.model, 'mimo-v2.5-tts-voiceclone')
  assert.equal(body.messages[0].content, '温柔地')
  assert.equal(body.messages[1].content, '你好')
  assert.equal(body.audio.voice, 'data:audio/wav;base64,AAA')
})

test('clone mode needs a reference sample', () => {
  assert.throws(() => buildTtsRequest({ mode: 'clone', text: 'hi' }), /reference audio/)
})

test('design mode merges the voice description with the style', () => {
  const body = buildTtsRequest({
    mode: 'design',
    text: '你好',
    voice: '二十岁出头的女性，声音清亮',
    style: '轻快地',
  })
  assert.equal(body.model, 'mimo-v2.5-tts-voicedesign')
  assert.equal(body.messages[0].content, '二十岁出头的女性，声音清亮；轻快地')
  assert.equal(body.messages[1].content, '你好')
  assert.equal(body.audio.voice, undefined)
  assert.equal(body.audio.format, 'wav')
})

test('design mode falls back to the configured prompt and refuses an empty one', () => {
  const withDefault = buildTtsRequest({ mode: 'design', text: 'hi', designPrompt: '沉稳的中年男声' })
  assert.equal(withDefault.messages[0].content, '沉稳的中年男声')
  assert.throws(() => buildTtsRequest({ mode: 'design', text: 'hi' }), /voice description/)
})

test('preset mode names a built-in voice', () => {
  const body = buildTtsRequest({ mode: 'preset', text: 'hi', voiceName: '冰糖' })
  assert.equal(body.model, 'mimo-v2.5-tts')
  assert.equal(body.audio.voice, '冰糖')
})

test('text is clipped to the configured budget', () => {
  const body = buildTtsRequest({ mode: 'design', text: '字'.repeat(50), designPrompt: '女声', maxChars: 10 })
  assert.equal(body.messages[1].content.length, 10)
})

test('workspace bot id is the first path segment', () => {
  const root = '/srv/workspaces'
  assert.equal(botIdFromWorkspace('/srv/workspaces/gm', root), 'gm')
  assert.equal(botIdFromWorkspace('/srv/workspaces/gm/groups/x', root), 'gm')
  assert.equal(botIdFromWorkspace('/srv/workspaces', root), undefined)
  assert.equal(botIdFromWorkspace('/tmp/x', root), undefined)
})

test('singing tags are stripped when the mode does not support singing', () => {
  const clone = buildTtsRequest({ mode: 'clone', text: '(唱歌)原谅我这一生不羁放纵爱自由', refDataUri: 'data:audio/wav;base64,AAA' })
  assert.equal(clone.messages[1].content, '原谅我这一生不羁放纵爱自由')
  const design = buildTtsRequest({ mode: 'design', text: '（sing）小星星', designPrompt: '女声' })
  assert.equal(design.messages[1].content, '小星星')
})

test('preset mode keeps the singing tag', () => {
  const body = buildTtsRequest({ mode: 'preset', text: '(唱歌)后来', voiceName: '冰糖' })
  assert.equal(body.messages[1].content, '(唱歌)后来')
})

test('singing always carries the preset tag', async () => {
  const { withSingingTag, PRESET_VOICES } = await import('../../src/media/tts.js')
  assert.equal(withSingingTag('后来'), '(唱歌)后来')
  assert.equal(withSingingTag('(唱歌)后来'), '(唱歌)后来')
  assert.equal(withSingingTag('（sing）后来'), '（sing）后来')
  assert.deepEqual(Object.keys(PRESET_VOICES), [
    'mimo_default', '冰糖', '茉莉', '苏打', '白桦', 'Mia', 'Chloe', 'Milo', 'Dean',
  ])
})
