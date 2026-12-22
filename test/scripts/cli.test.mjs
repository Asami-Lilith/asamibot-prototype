import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import * as zlib from 'node:zlib'

function runScript(script, ...args) {
  const file = join(import.meta.dirname, '../../scripts', script)
  return spawnSync(process.execPath, [file, ...args], { encoding: 'utf8' })
}

test('Bangumi CLI validates the source when launched directly', () => {
  const result = runScript('bangumi-import.mjs')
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
  const result = runScript('session-dump.mjs', '--root', root)
  assert.equal(result.status, 0, result.stderr)
  assert.match(result.stdout, /^=== session-123 \| example \| 1 events/m)
})
