#!/usr/bin/env node
/**
 * Validate a generated history seed against the real DSH Session surface rules.
 *
 * This loads `@deepseek-ai/dsh-session` from a DSH installation and calls
 * `Session.create()`, which runs the same envelope and surface validation a
 * real Host uses. Run it on the server after deploying (or locally against the
 * Desktop app) whenever the seed builder changes.
 *
 * Usage:
 *   DSH_INSTALL_DIR=/path/to/node_modules/@deepseek-ai/dsh \
 *     node scripts/validate-seed.mjs
 *
 * `--session <path>` may point directly at the package directory instead.
 */

import { existsSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'

import { buildHistorySeed, describeSeed } from '../src/agent/seed.js'

function parseArgs(argv) {
  const args = {}
  for (let i = 0; i < argv.length; i++) {
    if (!argv[i].startsWith('--')) continue
    args[argv[i].slice(2)] = argv[i + 1]?.startsWith('--') ? true : argv[++i]
  }
  return args
}

const args = parseArgs(process.argv.slice(2))
const installDir = args.session || process.env.DSH_INSTALL_DIR
if (!installDir) {
  console.error('Set DSH_INSTALL_DIR to the @deepseek-ai/dsh package directory, or pass --session <dir>.')
  process.exit(1)
}
const libDir = existsSync(join(installDir, 'lib'))
  ? join(installDir, 'lib')
  : join(installDir, 'node_modules', '@deepseek-ai', 'dsh-session', 'lib')
const candidate = [
  join(installDir, 'node_modules', '@deepseek-ai', 'dsh-session', 'lib', 'index.js'),
  join(resolve(installDir), '..', 'dsh-session', 'lib', 'index.js'),
  join(libDir, 'index.js'),
].find(path => existsSync(path))
if (!candidate) {
  console.error(`cannot find dsh-session/lib/index.js next to ${installDir}`)
  process.exit(1)
}

const { Session, SessionId } = await import(pathToFileURL(candidate).href)

const records = [
  { at: '2026-11-24T10:00:00Z', sender: 'u1', content: '今天跑团谁来' },
  { at: '2026-11-24T10:00:10Z', sender: 'u1', content: '带我一个' },
  { at: '2026-11-24T10:00:20Z', sender: 'bot', content: '好，我开房' },
  { at: '2026-11-24T10:01:00Z', sender: 'u2', content: '龙图能生成吗' },
]
const seed = buildHistorySeed(records, { maxChars: 10_000 })
console.log('session module:', candidate)
console.log('seed:', JSON.stringify(describeSeed(seed.events)))

try {
  const session = Session.create(SessionId('seed-validation'), seed.events)
  console.log(`OK: seq=${session.seq} surfaceNodes=${session.surface?.nodes?.length ?? 'n/a'}`)
} catch (error) {
  console.error(`SEED INVALID: ${error.message}`)
  process.exit(1)
}
