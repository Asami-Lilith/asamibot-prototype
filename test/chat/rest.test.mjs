import assert from 'node:assert/strict'
import { test } from 'node:test'

import { backlogText, mayToggleRest, restCommand } from '../../src/qq/rest.js'

test('parses rest commands and ignores ordinary text', () => {
  assert.equal(restCommand('#rest'), 'rest')
  assert.equal(restCommand('/#rest'), 'rest')
  assert.equal(restCommand('/rest'), 'rest')
  assert.equal(restCommand('#休眠'), 'rest')
  assert.equal(restCommand('/#resume'), 'resume')
  assert.equal(restCommand('  #RESUME  '), 'resume')
  assert.equal(restCommand('#rest 先睡会'), 'rest')
  assert.equal(restCommand('休息一下'), undefined)
  assert.equal(restCommand('#resting'), undefined)
})

test('empty admin list allows anyone, a list restricts by sender', () => {
  assert.equal(mayToggleRest({}, 'u1'), true)
  assert.equal(mayToggleRest({ adminOpenIds: [] }, 'u1'), true)
  assert.equal(mayToggleRest({ adminOpenIds: ['u1'] }, 'u1'), true)
  assert.equal(mayToggleRest({ adminOpenIds: ['u1'] }, 'u2'), false)
})

test('renders a bounded backlog', () => {
  const text = backlogText({ backlog: [{ at: 't1', sender: 'u1', content: 'hi' }] })
  assert.match(text, /t1.*u1.*hi/)
})
