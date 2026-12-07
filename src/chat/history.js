/**
 * Read-only access to the full, never-compacted QQ history on disk.
 *
 * The DSH session may be compressed by compaction; `history.jsonl` under each
 * chat directory is the source of truth and this module is how the agent gets
 * back to it.
 *
 * @module dsh-qq/history
 */

import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

import { safeSegment } from './workspace.js'

/** Read every JSONL record from one chat directory, skipping malformed lines. */
export function readRecords(workspaceRoot, { botId, kind, chatId }) {
  const dir = join(
    workspaceRoot,
    safeSegment(botId),
    kind === 'group' ? 'groups' : 'users',
    safeSegment(chatId),
  )
  const path = join(dir, 'history.jsonl')
  if (!existsSync(path)) return { path, records: [] }
  const records = []
  for (const line of readFileSync(path, 'utf8').split('\n')) {
    if (!line.trim()) continue
    try {
      records.push(JSON.parse(line))
    } catch {
      // A partially written trailing line must not hide the rest of the history.
    }
  }
  return { path, records }
}

function haystack(record) {
  const parts = [record.sender, record.content, record.imageRef, record.image?.ref]
  return parts.filter(part => typeof part === 'string').join('\n').toLowerCase()
}

/**
 * Keyword search over one chat's real history.
 * @param {object} options
 * @param {string} options.workspaceRoot
 * @param {string} options.botId
 * @param {'group'|'c2c'} options.kind
 * @param {string} options.chatId
 * @param {string[]} options.keywords - every keyword must appear (case-insensitive)
 * @param {number} [options.limit] - max matched messages, defaults to 5
 * @param {number} [options.context] - neighboring messages on each side, defaults to 3
 * @returns {{ matches: object[], scanned: number, path: string }}
 */
export function searchHistory({ workspaceRoot, botId, kind, chatId, keywords, limit = 5, context = 3 }) {
  const cleaned = (keywords || []).map(keyword => String(keyword).trim().toLowerCase()).filter(Boolean)
  if (cleaned.length === 0) throw new Error('qq_search_history: at least one keyword is required')
  const { path, records } = readRecords(workspaceRoot, { botId, kind, chatId })
  const matches = []
  for (let index = 0; index < records.length && matches.length < limit; index++) {
    const text = haystack(records[index])
    if (!cleaned.every(keyword => text.includes(keyword))) continue
    const from = Math.max(0, index - context)
    const to = Math.min(records.length, index + context + 1)
    matches.push({
      line: index + 1,
      at: records[index].at || '',
      sender: records[index].sender || '',
      content: records[index].content || '',
      imageRef: records[index].imageRef || records[index].image?.ref || '',
      context: records.slice(from, to).map((record, offset) => ({
        line: from + offset + 1,
        at: record.at || '',
        sender: record.sender || '',
        content: record.content || '',
        imageRef: record.imageRef || record.image?.ref || '',
      })),
    })
  }
  return { matches, scanned: records.length, path }
}

/** Render one search result as plain text for the model. */
export function renderMatches(result) {
  if (result.matches.length === 0) {
    return `No history matched. Scanned ${result.scanned} messages in ${result.path}.`
  }
  const lines = [`Matched ${result.matches.length} message(s) out of ${result.scanned}:`]
  for (const match of result.matches) {
    lines.push('', `## Match at line ${match.line} (${match.at})`)
    for (const item of match.context) {
      const marker = item.line === match.line ? '>' : ' '
      const image = item.imageRef ? ` [image ${item.imageRef}]` : ''
      lines.push(`${marker} ${item.line}. [${item.at}] ${item.sender}: ${item.content}${image}`)
    }
  }
  return lines.join('\n')
}
