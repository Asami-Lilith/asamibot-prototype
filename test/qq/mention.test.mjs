import assert from 'node:assert/strict'
import { test } from 'node:test'

import { hasForeignMention, isBotMentioned, mentionedIds } from '../../src/qq/mention.js'

test('extracts mention targets from QQ markup', () => {
  assert.deepEqual(mentionedIds('<@!abc123> 你好 <@def456>'), ['abc123', 'def456'])
  assert.deepEqual(mentionedIds('没有提及'), [])
})

test('detects the bot openid and numeric id, but not other members', () => {
  const openid = '0123456789ABCDEF0123456789ABCDEF'
  const selfIds = [openid, '10000000000000000001']
  assert.equal(isBotMentioned(`<@!${openid}> 在吗`, selfIds), true)
  assert.equal(isBotMentioned('<@10000000000000000001> 在吗', selfIds), true)
  assert.equal(isBotMentioned('<@SOMEONEELSE> 在吗', selfIds), false)
  assert.equal(isBotMentioned('普通消息', selfIds), false)
  assert.equal(isBotMentioned(`<@!${openid}>`, []), false)
})

test('detects messages addressed to another bot or user', () => {
  assert.equal(hasForeignMention({ mentions: [], rawContent: '#角色' }), false)
  assert.equal(hasForeignMention({ mentions: [{ id: 'x' }], rawContent: '#角色' }), true)
  assert.equal(hasForeignMention({ mentions: [], rawContent: '<@!123> #角色' }), true)
  assert.equal(hasForeignMention({ mentions: [{ id: 'x' }], rawContent: '', mentioned: true }), false)
})
