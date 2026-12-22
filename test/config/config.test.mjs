import assert from 'node:assert/strict'
import { mkdtempSync, writeFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { loadConfig, normalizeConfig } from '../../src/config/index.js'

const created = []
function tempDir() {
  const dir = mkdtempSync(join(tmpdir(), 'dsh-qq-config-'))
  created.push(dir)
  return dir
}
test.after(() => {
  for (const dir of created) rmSync(dir, { recursive: true, force: true })
})

test('builds a usable config from env alone', () => {
  const { config, source } = normalizeConfig(null, {
    DSH_HOME: '/tmp/dsh-home',
    QQ_BOT_APP_ID: '123456',
    QQ_BOT_SECRET: 'super-secret',
  })
  assert.equal(source, 'env')
  assert.equal(config.mode, 'agent')
  assert.equal(config.workspaceRoot, join('/tmp/dsh-home', 'qq', 'workspaces'))
  assert.equal(config.stateDir, join('/tmp/dsh-home', 'qq', 'state'))
  assert.equal(config.kaomoji.enabled, true)
  assert.equal(config.aigengtu.enabled, true)
  assert.match(config.aigengtu.archiveRoot, /aigengtu_deepseek_archive$/)
  assert.equal(config.bots.length, 1)
  assert.deepEqual(
    { id: config.bots[0].id, appId: config.bots[0].appId, secret: config.bots[0].secret },
    { id: 'qq', appId: '123456', secret: 'super-secret' },
  )
})

test('env controls bot identity and mode', () => {
  const { config } = normalizeConfig(null, {
    DSH_HOME: '/tmp/dsh-home',
    QQ_BOT_APP_ID: '1',
    QQ_BOT_SECRET: 's',
    QQ_BOT_ID: 'my-bot',
    QQ_BOT_NAME: '我的机器人',
    DSH_QQ_MODE: 'echo',
    DSH_QQ_AIGENGTU_ARCHIVE: '/tmp/memes',
  })
  assert.equal(config.mode, 'echo')
  assert.equal(config.aigengtu.archiveRoot, '/tmp/memes')
  assert.equal(config.bots[0].id, 'my-bot')
  assert.equal(config.bots[0].name, '我的机器人')
})

test('missing credentials gives a clear error without a secret', () => {
  assert.throws(
    () => normalizeConfig(null, { DSH_HOME: '/tmp/dsh-home' }),
    /QQ_BOT_APP_ID/,
  )
})

test('file bot resolves secretEnv and inherits the single-bot env secret', () => {
  const env = { DSH_HOME: '/tmp/h', QQ_BOT_SECRET: 'from-env' }
  const { config, source } = normalizeConfig({
    bots: [{ id: 'bot', name: 'Bot', appId: '42', secretEnv: 'MISSING_VAR' }],
  }, env)
  assert.equal(source, 'file+env')
  assert.equal(config.bots[0].secret, 'from-env')
})

test('env overrides file mode, paths and agent route', () => {
  const { config } = normalizeConfig({
    mode: 'echo',
    workspaceRoot: '/old/workspaces',
    agent: { provider: 'old', model: 'old' },
    bots: [{ id: 'b', appId: '1', secret: 's' }],
  }, {
    DSH_HOME: '/new-home',
    DSH_QQ_MODE: 'observe',
    DSH_QQ_WORKSPACE_ROOT: '/new/workspaces',
    DSH_QQ_PROVIDER: 'new-provider',
    DSH_QQ_MODEL: 'new-model',
  })
  assert.equal(config.mode, 'observe')
  assert.equal(config.workspaceRoot, '/new/workspaces')
  assert.equal(config.agent.provider, 'new-provider')
  assert.equal(config.agent.model, 'new-model')
})

test('multiple bots need their own secrets and do not share env fallback', () => {
  const env = { DSH_HOME: '/tmp/h', QQ_BOT_APP_ID: '9', QQ_BOT_SECRET: 'shared' }
  assert.throws(
    () => normalizeConfig({
      bots: [
        { id: 'a', appId: '1', secret: 'a-secret' },
        { id: 'b', appId: '2' },
      ],
    }, env),
    /missing appId\/secret for bot\(s\): b/,
  )
})

test('disabled bots may omit credentials but at least one bot must be enabled', () => {
  const { config } = normalizeConfig({
    bots: [
      { id: 'on', appId: '1', secret: 's' },
      { id: 'off', enabled: false },
    ],
  }, { DSH_HOME: '/tmp/h' })
  assert.equal(config.bots.length, 2)

  assert.throws(
    () => normalizeConfig({ bots: [{ id: 'off', enabled: false }] }, { DSH_HOME: '/tmp/h' }),
    /no enabled QQ bot/,
  )
})

test('duplicate bot ids are rejected', () => {
  assert.throws(
    () => normalizeConfig({
      bots: [
        { id: 'same', appId: '1', secret: 's' },
        { id: 'same', appId: '2', secret: 't' },
      ],
    }, { DSH_HOME: '/tmp/h' }),
    /duplicate bot id "same"/,
  )
})

test('loadConfig falls back to env when the file does not exist', () => {
  const dir = tempDir()
  const env = {
    DSH_HOME: dir,
    DSH_QQ_CONFIG: join(dir, 'missing.json'),
    QQ_BOT_APP_ID: '1',
    QQ_BOT_SECRET: 's',
  }
  const result = loadConfig({}, env)
  assert.equal(result.error, null)
  assert.equal(result.source, 'env')
  assert.equal(result.config.bots[0].secret, 's')
})

test('loadConfig reports a broken config file', () => {
  const dir = tempDir()
  const path = join(dir, 'config.json')
  writeFileSync(path, '{ not json')
  const result = loadConfig({ configPath: path }, { DSH_HOME: dir, QQ_BOT_APP_ID: '1', QQ_BOT_SECRET: 's' })
  assert.equal(result.config, null)
  assert.match(result.error, /cannot parse/)
})

test('bootstrapConfig loads a config-specified env file before resolving secrets', async () => {
  const dir = tempDir()
  const envPath = join(dir, 'custom.env')
  const configPath = join(dir, 'config.json')
  writeFileSync(envPath, 'CUSTOM_BOT_SECRET=from-custom-env\n')
  writeFileSync(configPath, JSON.stringify({
    envFile: envPath,
    bots: [{ id: 'custom', appId: '123', secretEnv: 'CUSTOM_BOT_SECRET' }],
  }))
  const { bootstrapConfig } = await import('../../src/config/bootstrap.js')
  const previousHome = process.env.DSH_HOME
  process.env.DSH_HOME = dir
  try {
    const result = bootstrapConfig({ configPath })
    assert.equal(result.error, null)
    assert.equal(result.config.bots[0].secret, 'from-custom-env')
  } finally {
    if (previousHome === undefined) delete process.env.DSH_HOME
    else process.env.DSH_HOME = previousHome
    delete process.env.CUSTOM_BOT_SECRET
  }
})
