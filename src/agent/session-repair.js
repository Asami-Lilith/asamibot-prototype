/**
 * Repair a session log that replays in-process but fails validation on resume.
 *
 * The failure this targets is an anonymous surface event: `lacks an identified
 * message`. Older dsh-qq builds (and any caller that passes a bare
 * `{ content, source }` to `followup()`) stored user messages without `id` /
 * `role`, which the live session tolerates and the resume validator does not.
 * Repair fills the missing envelope fields, keeps every other byte of the
 * conversation, and rewrites the container as one frame per record.
 *
 * @module dsh-qq/session-repair
 */

import { randomUUID } from 'node:crypto'
import { existsSync, readFileSync, readdirSync, renameSync, writeFileSync } from 'node:fs'
import { homedir } from 'node:os'
import { join } from 'node:path'

import { decodeFrames, encodeFrame } from './zstd-frames.js'

/** Message role each surface event must carry. */
const ROLES = {
  'user/message': 'user',
  'system/message': 'system',
  'developer/message': 'developer',
  'assistant/message': 'assistant',
  'tool/result': 'tool',
}

const SOURCE_KIND = {
  user: 'user',
  system: 'system',
  developer: 'developer',
  assistant: 'model',
  tool: 'tool',
}

/**
 * Patch missing message identities in one JSONL event stream.
 * @param {string} text - decoded event lines.
 * @returns {{ text: string, repaired: number, lines: number }}
 */
export function repairEvents(text) {
  const lines = String(text).split('\n').filter(line => line.trim().length > 0)
  let repaired = 0

  const output = lines.map(line => {
    let event
    try {
      event = JSON.parse(line)
    } catch {
      return line
    }
    const role = ROLES[event?.type]
    if (!role) return line
    if (!event.data || typeof event.data !== 'object') event.data = {}
    const target = role === 'user' ? event.data : (event.data.message ??= {})
    if (typeof target.id === 'string' && target.id.length > 0) return line
    target.id = randomUUID()
    if (typeof target.role !== 'string') target.role = role
    if (!target.source || typeof target.source.kind !== 'string') target.source = { kind: SOURCE_KIND[role] }
    repaired += 1
    return JSON.stringify(event)
  })

  return { text: output.join('\n') + '\n', repaired, lines: lines.length }
}

/**
 * Rewrite one session container with anonymous surface events repaired.
 * @param {Buffer} bytes - current `.jsonl.zstd` contents.
 * @returns {{ bytes?: Buffer, repaired: number, lines: number }}
 */
export function repairSessionBytes(bytes) {
  const decoded = decodeFrames(bytes)
  const result = repairEvents(decoded)
  if (result.repaired === 0) return { repaired: 0, lines: result.lines }
  const frames = result.text.split('\n').filter(line => line.length > 0).map(line => encodeFrame(`${line}\n`))
  return { bytes: Buffer.concat(frames), repaired: result.repaired, lines: result.lines }
}

/**
 * Find the on-disk log of one session id under `$DSH_HOME/sessions`.
 * @param {string} sessionId - session identity.
 * @returns {string | undefined} absolute path of `session.v4.jsonl.zstd`.
 */
export function findSessionLog(sessionId) {
  const home = process.env.DSH_HOME || join(homedir(), '.dsh')
  const root = join(home, 'sessions')
  if (!existsSync(root)) return undefined
  for (const workspace of readdirSync(root, { withFileTypes: true })) {
    if (!workspace.isDirectory()) continue
    const candidate = join(root, workspace.name, String(sessionId), 'session.v4.jsonl.zstd')
    if (existsSync(candidate)) return candidate
  }
  return undefined
}

/**
 * Repair one session log in place, keeping the original as a backup.
 * @param {string} sessionId - session identity.
 * @returns {{ repaired: number, path: string } | undefined}
 */
export function repairSessionFile(sessionId) {
  const path = findSessionLog(sessionId)
  if (!path) return undefined
  const bytes = readFileSync(path)
  const result = repairSessionBytes(bytes)
  if (!result.bytes || result.repaired === 0) return { repaired: 0, path }
  renameSync(path, `${path}.corrupt-${Date.now()}`)
  writeFileSync(path, result.bytes)
  return { repaired: result.repaired, path }
}
