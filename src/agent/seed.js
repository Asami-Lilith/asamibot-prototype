/**
 * Build a replayable Session seed from the real QQ history.
 *
 * A seed is a contiguous, sequence-numbered event list. Each historical
 * exchange becomes its own turn/step with one user message and (when present)
 * one assistant message, so DSH compaction can summarize older spans instead
 * of choking on one indivisible transcript message.
 *
 * Only message text is injected — never reasoning, tool calls, or images
 * (image references stay as plain path text).
 *
 * @module dsh-qq/seed
 */

import { randomUUID } from 'node:crypto'

const DEFAULT_MAX_CHARS = 180_000

/** Merge consecutive same-role records into one message. */
function groupByRole(records) {
  const groups = []
  for (const record of records) {
    const role = record.sender === 'bot' ? 'assistant' : 'user'
    const text = String(record.content || '').trim()
    if (!text) continue
    const image = record.imageRef || record.image?.ref ? `\n[图片：${record.imageRef || record.image.ref}]` : ''
    const last = groups.at(-1)
    if (last && last.role === role) {
      last.parts.push(`${text}${image}`)
    } else {
      groups.push({ role, parts: [`${text}${image}`] })
    }
  }
  return groups.map(group => ({ role: group.role, text: group.parts.join('\n') }))
}

/**
 * Build seed events from JSONL history records.
 * @param {object[]} records - parsed history.jsonl records in chronological order
 * @param {{ maxChars?: number }} [options]
 * @returns {{ events: object[], included: number, dropped: number, chars: number }}
 */
export function buildHistorySeed(records, { maxChars = DEFAULT_MAX_CHARS } = {}) {
  const usable = (records || []).filter(record =>
    typeof record?.content === 'string' && record.content.trim().length > 0)
  const chars = usable.reduce((sum, record) => sum + record.content.length, 0)

  // Keep the newest history that fits the injection budget, skipping a single
  // oversized message instead of letting it block all older context.
  const budget = Math.max(0, Number(maxChars) || DEFAULT_MAX_CHARS)
  const kept = []
  let used = 0
  for (let index = usable.length - 1; index >= 0; index--) {
    const length = usable[index].content.length + 16
    if (length > budget || used + length > budget) continue
    used += length
    kept.unshift(usable[index])
  }

  // A dialogue must open with the human side; drop leading bot-only records.
  const groups = groupByRole(kept)
  while (groups.length > 0 && groups[0].role === 'assistant') groups.shift()

  const events = []
  let seq = 0
  let clock = Date.now() - groups.length * 1000
  const push = (type, data, extra = {}) => {
    events.push({ type, seq: seq++, time: clock++, data, ...extra })
  }

  let turn = 1
  let pending = null
  const flush = () => {
    if (!pending) return
    const currentTurn = turn++
    push('turn/start', { turn: currentTurn })
    push('step/start', { turn: currentTurn, step: 1 })
    push('user/message', {
      id: randomUUID(),
      role: 'user',
      content: [{ type: 'text', text: pending.user }],
      source: { kind: 'user' },
    }, { surfaceOp: 'append' })
    if (pending.assistant) {
      push('assistant/message', {
        turn: currentTurn,
        step: 1,
        message: {
          id: randomUUID(),
          role: 'assistant',
          content: [{ type: 'text', text: pending.assistant }],
          source: { kind: 'model', provider: 'dsh-qq', model: 'imported-history' },
        },
        stream: [],
      }, { surfaceOp: 'append' })
    }
    push('step/end', { turn: currentTurn, step: 1 })
    push('turn/end', { turn: currentTurn, reason: { kind: 'completed' } })
    pending = null
  }

  for (const group of groups) {
    if (group.role === 'user') {
      flush()
      pending = { user: group.text, assistant: '' }
    } else if (pending) {
      pending.assistant = group.text
      flush()
    }
  }
  flush()

  if (events.length > 0) {
    // The loop writes its rendered system prompt before the step's first user
    // message. A seeded history therefore needs a system surface node that
    // (a) is the first surface node and (b) belongs to an open turn and step.
    // Inserting it between the first step/start and its user/message satisfies
    // both the surface-head and the resume replay validators.
    const firstTurn = events.find(event => event.type === 'turn/start')?.data.turn ?? 1
    const firstStep = events.find(event => event.type === 'step/start')?.data.step ?? 1
    const systemHead = {
      type: 'system/message',
      seq: 0,
      time: events[0].time,
      data: {
        turn: firstTurn,
        step: firstStep,
        message: {
          id: randomUUID(),
          role: 'system',
          content: [{ type: 'text', text: '（以下为此前的历史对话，供参考。）' }],
          source: { kind: 'system-prompt' },
        },
      },
      surfaceOp: 'append',
    }
    const at = events.findIndex(event => event.type === 'user/message')
    events.splice(at < 0 ? events.length : at, 0, systemHead)
    events.forEach((event, index) => { event.seq = index })
  }

  return { events, included: kept.length, dropped: usable.length - kept.length, chars }
}

/**
 * A short human-readable account of what the seed contains, for logs and tests.
 * @param {object[]} events
 */
export function describeSeed(events) {
  const messages = events.filter(event => event.type === 'user/message' || event.type === 'assistant/message')
  return {
    events: events.length,
    messages: messages.length,
    turns: events.filter(event => event.type === 'turn/start').length,
    firstSeq: events[0]?.seq,
    lastSeq: events.at(-1)?.seq,
  }
}
