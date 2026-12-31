#!/usr/bin/env node
/**
 * Compatibility launcher for the workspace initializer.
 *
 * The implementation now lives in scripts/init_workspaces.py. deploy and the
 * docs still invoke this path; it forwards arguments and stdio unchanged.
 */

import { spawnSync } from 'node:child_process'
import { join } from 'node:path'

const result = spawnSync(
  'python3',
  [join(import.meta.dirname, 'init_workspaces.py'), ...process.argv.slice(2)],
  { stdio: 'inherit' },
)
if (result.error) {
  console.error(`[init] ${result.error.message}`)
  process.exit(1)
}
if (result.signal) process.exit(1)
process.exit(result.status ?? 1)
