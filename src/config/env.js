/**
 * Minimal `.env` loader for the QQ channel.
 *
 * DSH's credentials-local provider serves credentials through its own service;
 * this plugin reads plain environment variables, so it loads the same file
 * itself. Existing process variables always win, so an operator can override a
 * value without editing the file.
 *
 * @module dsh-qq/env
 */

import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { homedir } from 'node:os'

/** Parse KEY=VALUE lines (optional `export`, quotes, comments). */
export function parseEnv(content) {
  const values = {}
  for (const line of String(content ?? '').split(/\r?\n/)) {
    const trimmed = line.trim()
    if (!trimmed || trimmed.startsWith('#')) continue
    const match = /^(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)$/.exec(trimmed)
    if (!match) continue
    let value = match[2].trim()
    if ((value.startsWith('"') && value.endsWith('"')) || (value.startsWith("'") && value.endsWith("'"))) {
      value = value.slice(1, -1)
    }
    values[match[1]] = value
  }
  return values
}

/**
 * Load an env file into `process.env` without overwriting existing variables.
 * @returns {{ path: string, loaded: number, skipped: boolean }}
 */
export function loadEnvFile(path = join(process.env.DSH_HOME || join(homedir(), '.dsh'), '.env')) {
  if (!existsSync(path)) return { path, loaded: 0, skipped: true }
  const values = parseEnv(readFileSync(path, 'utf8'))
  let loaded = 0
  for (const [key, value] of Object.entries(values)) {
    if (process.env[key] !== undefined) continue
    process.env[key] = value
    loaded++
  }
  return { path, loaded, skipped: false }
}
