#!/usr/bin/env node
/**
 * Compatibility launcher for the log viewer.
 *
 * The implementation now lives in scripts/logs.py; this keeps the old
 * `node scripts/logs.mjs ...` command shown in docs working.
 */

import { spawnSync } from 'node:child_process'
import { join } from 'node:path'

const result = spawnSync(
  'python3',
  [join(import.meta.dirname, 'logs.py'), ...process.argv.slice(2)],
  { stdio: 'inherit' },
)
if (result.error) {
  console.error(`[logs] ${result.error.message}`)
  process.exit(1)
}
if (result.signal) process.exit(1)
process.exit(result.status ?? 1)
