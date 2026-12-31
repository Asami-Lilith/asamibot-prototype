import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import * as zlib from 'node:zlib'

import { botAgentsTemplate } from '../../src/chat/workspace.js'

const ROOT = join(import.meta.dirname, '../..')

function runNodeScript(script, ...args) {
  return spawnSync(process.execPath, [join(ROOT, 'scripts', script), ...args], {
    encoding: 'utf8',
  })
}

function runPythonScript(script, ...args) {
  return spawnSync('python3', ['-B', join(ROOT, 'scripts', script), ...args], {
    encoding: 'utf8',
    env: { ...process.env, PYTHONDONTWRITEBYTECODE: '1' },
  })
}

function isolatedEnv(overrides = {}) {
  const env = { ...process.env, PYTHONDONTWRITEBYTECODE: '1' }
  for (const key of Object.keys(env)) {
    if (key.startsWith('DSH_QQ_') || key.startsWith('QQ_BOT_') || key === 'DSH_HOME') delete env[key]
  }
  for (const key of ['QQ_APP_ID', 'QQ_APP_SECRET', 'DSH_QQ_APP_ID', 'DSH_QQ_APP_SECRET']) delete env[key]
  return { ...env, ...overrides }
}

test('Bangumi CLI validates the source when launched directly', () => {
  const result = runPythonScript('bangumi_import.py')
  assert.equal(result.status, 1, result.stderr)
  assert.match(result.stderr, /pass --zip .* or --dir/)
})

test('session dump prints only the session directory name', {
  skip: !zlib.zstdCompressSync,
}, t => {
  const root = mkdtempSync(join(tmpdir(), 'QQ 测试 '))
  t.after(() => rmSync(root, { recursive: true, force: true }))
  const dir = join(root, 'bot workspace', 'session-123')
  mkdirSync(dir, { recursive: true })
  const data = zlib.zstdCompressSync('{"type":"session","cwd":"example"}\n')
  writeFileSync(join(dir, 'session.v4.jsonl.zstd'), data)
  const result = runNodeScript('session-dump.mjs', '--root', root)
  assert.equal(result.status, 0, result.stderr)
  assert.match(result.stdout, /^=== session-123 \| example \| 1 events/m)
})

test('session dump decodes every concatenated frame', {
  skip: !zlib.zstdCompressSync,
}, t => {
  const root = mkdtempSync(join(tmpdir(), 'dsh-qq-cli-'))
  t.after(() => rmSync(root, { recursive: true, force: true }))
  const dir = join(root, 'workspace', 'session-multi')
  mkdirSync(dir, { recursive: true })
  const lines = [
    '{"type":"session","cwd":"example"}',
    '{"type":"user/message","data":{"source":{"kind":"group"},"content":[{"type":"text","text":"hello"}]}}',
    '{"type":"assistant/message","data":{"message":{"content":"world"}}}',
  ]
  const frames = lines.map(line => zlib.zstdCompressSync(`${line}\n`))
  writeFileSync(join(dir, 'session.v4.jsonl.zstd'), Buffer.concat(frames))
  const result = runNodeScript('session-dump.mjs', '--root', root)
  assert.equal(result.status, 0, result.stderr)
  assert.match(result.stdout, /^=== session-multi \| example \| 3 events/m)
  assert.match(result.stdout, /user\(group\): hello/)
  assert.match(result.stdout, /assistant: world/)
})

test('Python workspace initializer writes the same AGENTS.md as workspace.js', t => {
  const home = mkdtempSync(join(tmpdir(), 'dsh-qq-init-'))
  t.after(() => rmSync(home, { recursive: true, force: true }))
  const result = spawnSync('python3', ['-B', join(ROOT, 'scripts', 'init_workspaces.py')], {
    encoding: 'utf8',
    env: isolatedEnv({
      HOME: home,
      DSH_HOME: home,
      QQ_BOT_APP_ID: '1234567890',
      QQ_BOT_SECRET: 'test-secret',
      QQ_BOT_ID: 'tpl',
      QQ_BOT_NAME: '模板 机器人',
      DSH_QQ_ENV_FILE: join(home, 'missing.env'),
      DSH_QQ_WORKSPACE_ROOT: join(home, 'workspaces'),
      DSH_QQ_STATE_DIR: join(home, 'state'),
      DSH_QQ_CONFIG: join(home, 'missing-config.json'),
    }),
  })
  assert.equal(result.status, 0, result.stderr)
  const agents = join(home, 'workspaces', 'tpl', 'AGENTS.md')
  assert.equal(existsSync(agents), true)
  assert.equal(readFileSync(agents, 'utf8'), botAgentsTemplate({ id: 'tpl', name: '模板 机器人' }))
})

test('Python CLI unittest suite passes', () => {
  const result = spawnSync(
    'python3',
    ['-B', '-m', 'unittest', 'discover', '-s', 'test/scripts'],
    {
      cwd: ROOT,
      encoding: 'utf8',
      env: { ...process.env, PYTHONDONTWRITEBYTECODE: '1' },
      timeout: 120_000,
    },
  )
  const detail = [result.stdout, result.stderr, result.error?.message].filter(Boolean).join('\n')
  assert.equal(result.status, 0, detail)
})
