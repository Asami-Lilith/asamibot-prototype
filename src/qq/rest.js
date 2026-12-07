/**
 * Per-chat rest state for #rest / #resume.
 *
 * While a chat is resting, incoming messages are stored in `history.jsonl` and
 * appended to a bounded backlog; no agent turn runs. `#resume` clears the
 * state and hands the backlog to the agent as one context message.
 *
 * @module dsh-qq/rest
 */

import { existsSync, readFileSync, renameSync, writeFileSync, mkdirSync } from 'node:fs'
import { dirname, join } from 'node:path'

const MAX_BACKLOG = 50

/**
 * Parse a rest command from message text.
 * QQ command panels prefix the inserted text with `/`, so `/#rest`, `/rest`,
 * `#rest` and the Chinese aliases all count.
 */
export function restCommand(text) {
  const value = String(text ?? '').trim()
  const match = /^[/#]+\s*(rest|resume|休眠|唤醒)(?![A-Za-z])/i.exec(value)
  if (!match) return undefined
  const command = match[1].toLowerCase()
  if (command === 'rest' || command === '休眠') return 'rest'
  return 'resume'
}

export function loadRest(stateDir) {
  const path = join(stateDir, 'rest.json')
  if (!existsSync(path)) return {}
  try {
    const parsed = JSON.parse(readFileSync(path, 'utf8'))
    if (parsed && typeof parsed === 'object' && parsed.chats && typeof parsed.chats === 'object') {
      return parsed.chats
    }
  } catch {
    // A corrupt rest index only loses rest flags; history stays intact.
  }
  return {}
}

export function saveRest(stateDir, chats) {
  mkdirSync(stateDir, { recursive: true })
  const path = join(stateDir, 'rest.json')
  const temp = `${path}.tmp-${process.pid}`
  writeFileSync(temp, `${JSON.stringify({ version: 1, chats }, null, 2)}\n`, 'utf8')
  renameSync(temp, path)
}

/** Whether `sender` may switch this chat's rest state. Empty allow-list = anyone. */
export function mayToggleRest(config, sender) {
  const admins = config?.adminOpenIds
  if (!Array.isArray(admins) || admins.length === 0) return true
  return admins.includes(String(sender ?? ''))
}

export function appendBacklog(entry, message) {
  const backlog = entry.backlog ?? []
  backlog.push(message)
  if (backlog.length > MAX_BACKLOG) backlog.shift()
  entry.backlog = backlog
  return entry
}

export function backlogText(entry) {
  return (entry.backlog ?? [])
    .map(item => `[${item.at}] ${item.sender}: ${item.content}`)
    .join('\n')
}
