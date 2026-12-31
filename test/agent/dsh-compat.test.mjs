import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

const pkg = JSON.parse(readFileSync(new URL('../../package.json', import.meta.url), 'utf8'))
const index = readFileSync(new URL('../../index.js', import.meta.url), 'utf8')

test('declares DSH 0.4 and its Node floor', () => {
  assert.equal(pkg.engines.dsh, '^0.4.0-rc.2')
  assert.equal(pkg.engines.node, '^24.22.3 || >=26.13.1')
})

test('injects sessionData for seeded sessions on DSH 0.4', () => {
  assert.match(index, /export const inject = \[[^\]]*'sessionData'/)
})
