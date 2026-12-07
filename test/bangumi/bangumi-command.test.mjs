import test from 'node:test'
import assert from 'node:assert/strict'

import { bangumiCommand } from '../../src/bangumi/command.js'

test('parses the basic draw commands', () => {
  for (const text of ['#角色', '/#角色', '#抽卡', '/抽卡', '#抽角色', '#随机角色', '#bangumi', '#random']) {
    const parsed = bangumiCommand(text)
    assert.equal(parsed.role, 'any', text)
    assert.deepEqual(parsed.tags, [], text)
    assert.equal(parsed.raw, text.trim(), text)
  }
})

test('accepts an optional role word', () => {
  assert.equal(bangumiCommand('#角色 主角').role, '主角')
  assert.equal(bangumiCommand('#抽卡 配角').role, '配角')
  assert.equal(bangumiCommand('/#角色 客串').role, '客串')
  assert.equal(bangumiCommand('#角色 main').role, '主角')
  assert.equal(bangumiCommand('#角色 cameo').role, '客串')
  assert.equal(bangumiCommand('#角色，主角').role, '主角')
  assert.equal(bangumiCommand('#角色：配角').role, '配角')
  assert.equal(bangumiCommand('#角色主角').role, '主角')
})

test('parses gender, year, score and tags in any order', () => {
  const parsed = bangumiCommand('#角色 主角 女 2018 8.5 长发 花泽香菜')
  assert.equal(parsed.role, '主角')
  assert.equal(parsed.gender, '女')
  assert.equal(parsed.year, 2018)
  assert.deepEqual(parsed.score, { op: '>=', value: 8.5 })
  assert.deepEqual(parsed.tags, ['长发', '花泽香菜'])
  assert.deepEqual(bangumiCommand('#角色 =8').score, { op: '=', value: 8 })
  assert.deepEqual(bangumiCommand('#角色 >7').score, { op: '>', value: 7 })
  assert.deepEqual(bangumiCommand('#角色 <=6.5').score, { op: '<=', value: 6.5 })
  assert.equal(bangumiCommand('#角色 无性别').gender, '无')
  assert.equal(bangumiCommand('#角色 12').tags.includes('12'), true)
})

test('parses ACGN category words', () => {
  assert.equal(bangumiCommand('#角色').kind, '动漫')
  assert.equal(bangumiCommand('#角色 游戏').kind, '游戏')
  assert.equal(bangumiCommand('#角色 漫畫 女').kind, '漫画')
  assert.equal(bangumiCommand('#角色 轻小说').kind, '小说')
  assert.equal(bangumiCommand('#角色 acgn').kind, 'acgn')
  assert.equal(bangumiCommand('#角色 anime 主角').kind, '动漫')
})

test('ignores ordinary messages and longer commands', () => {
  assert.equal(bangumiCommand('角色'), undefined)
  assert.equal(bangumiCommand('#角色们'), undefined)
  assert.deepEqual(bangumiCommand('#角色 随便').tags, ['随便'])
  assert.equal(bangumiCommand('#rest'), undefined)
  assert.equal(bangumiCommand('今天抽卡吗'), undefined)
})
