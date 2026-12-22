import test from 'node:test'
import assert from 'node:assert/strict'

import { canonicalBotId, sameBotId } from '../../src/chat/bot-id.js'

test('bot ids are case-sensitive outside Windows', () => {
  assert.equal(sameBotId('dragon', 'dragon', 'linux'), true)
  assert.equal(sameBotId('dragon', 'Dragon', 'linux'), false)
  assert.equal(sameBotId('dragon', 'Dragon', 'darwin'), false)
})

test('Windows bot ids match regardless of case', () => {
  assert.equal(sameBotId('gm', 'GM', 'win32'), true)
  assert.equal(sameBotId('DragonBot', 'dragonbot', 'win32'), true)
  assert.equal(sameBotId('gm', 'qq', 'win32'), false)
})

test('missing or non-string bot ids never match', () => {
  assert.equal(sameBotId(undefined, undefined), false)
  assert.equal(sameBotId('gm', undefined), false)
  assert.equal(sameBotId('gm', null), false)
  assert.equal(sameBotId(1, 1), false)
})

test('Windows path-derived bot ids fold back to the configured spelling', () => {
  const known = ['qq', 'DragonBot', 'GM']
  assert.equal(canonicalBotId('gm', known, 'win32'), 'GM')
  assert.equal(canonicalBotId('dragonbot', known, 'win32'), 'DragonBot')
  assert.equal(canonicalBotId('QQ', known, 'win32'), 'qq')
  assert.equal(canonicalBotId('GM', known, 'win32'), 'GM')
})

test('canonical spelling is left alone on POSIX and for unknown bots', () => {
  const known = ['DragonBot', 'GM']
  assert.equal(canonicalBotId('gm', known, 'linux'), 'gm')
  assert.equal(canonicalBotId('gm', known, 'win32'), 'GM')
  assert.equal(canonicalBotId('dragon', known, 'win32'), 'dragon')
  assert.equal(canonicalBotId(undefined, known, 'win32'), undefined)
})
