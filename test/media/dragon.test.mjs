import test from 'node:test'
import assert from 'node:assert/strict'

import { botIdFromWorkspace, isDragonWorkspace, sessionCwd } from '../../src/media/dragon.js'

const scope = { workspaceRoot: '/srv/qq/workspaces', botId: 'dragon-bot' }

test('handles Windows drive paths and rejects other drives', { skip: process.platform !== 'win32' }, () => {
  const scope = { workspaceRoot: 'C:\\bots', botId: 'gm' }
  const cwd = 'C:\\bots\\gm\\groups\\123'
  assert.equal(botIdFromWorkspace(cwd, scope.workspaceRoot), 'gm')
  assert.equal(isDragonWorkspace(cwd, scope), true)
  assert.equal(botIdFromWorkspace('D:\\bots\\gm', scope.workspaceRoot), undefined)
  assert.equal(isDragonWorkspace('D:\\bots\\gm', scope), false)
  assert.equal(botIdFromWorkspace('c:\\bots\\GM\\groups\\123', scope.workspaceRoot), 'GM')
  assert.equal(isDragonWorkspace('c:\\bots\\GM\\groups\\123', scope), true)
})

test('allows the configured workspace and its children', () => {
  assert.equal(isDragonWorkspace('/srv/qq/workspaces/dragon-bot', scope), true)
  assert.equal(isDragonWorkspace('/srv/qq/workspaces/dragon-bot/tmp', scope), true)
})

test('refuses another bot workspace or a prefix lookalike', () => {
  assert.equal(isDragonWorkspace('/srv/qq/workspaces/other-bot', scope), false)
  assert.equal(isDragonWorkspace('/srv/qq/workspaces/dragon-bot2', scope), false)
  assert.equal(isDragonWorkspace(undefined, scope), false)
  assert.equal(isDragonWorkspace('/srv/qq/workspaces/dragon-bot', {}), false)
})

test('reads the cwd from session.header, with meta as a fallback', () => {
  assert.equal(sessionCwd({ header: { cwd: '/a/gm' } }), '/a/gm')
  assert.equal(sessionCwd({ meta: { cwd: '/a/gm' } }), '/a/gm')
  assert.equal(sessionCwd({ header: {} }), undefined)
  assert.equal(sessionCwd(undefined), undefined)
})

test('tolerates a trailing slash in the session cwd', () => {
  assert.equal(isDragonWorkspace('/srv/qq/workspaces/dragon-bot/', scope), true)
})
