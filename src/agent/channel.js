/**
 * Agent mode: turn each QQ chat into one persistent DSH session.
 *
 * - One session per chat (`state/sessions.json`), created with a seed built from
 *   the real history and resumed across Host restarts.
 * - The session is pinned read-only and approval-free right after creation.
 * - Incoming messages are delivered as ordinary user messages; assistant text
 *   from that turn is sent back to QQ as a passive reply.
 *
 * @module dsh-qq/agent-channel
 */

import { existsSync, mkdirSync, readFileSync, writeFileSync, renameSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { randomUUID } from 'node:crypto'

import { readRecords } from '../chat/history.js'
import { buildHistorySeed, describeSeed } from './seed.js'
import { inspectReply, isMetaAck } from './quality.js'
import { repairSessionFile } from './session-repair.js'
import { normalizeReasoningEffort, normalizeTemperature, tuneProposal } from './tuning.js'
import { botWorkspacePath } from '../chat/workspace.js'
import { imageInfo } from '../media/images.js'

const MAX_REPLY_CHARS = 3000
const MAX_REPLY_CHUNKS = 5
const MAX_BATCH_MESSAGES = 20
const MAX_QUEUE_PAYLOADS = 50

/**
 * One line of the ambient transcript. An image-only message has no text, so
 * the count is spelled out here; the bytes are attached to the same turn.
 */
export function formatAmbientLine(item) {
  const count = Array.isArray(item?.images) ? item.images.length : 0
  const marker = count > 0 ? `（图片×${count}）` : ''
  return `[${item?.at ?? ''}] ${item?.sender ?? ''}: ${marker}${item?.content ?? ''}`
}

function payloadEntries(payload) {
  if (payload?.via === 'ambient' && Array.isArray(payload.messages)) {
    return payload.messages.map(item => ({
      at: item.at,
      sender: item.sender,
      content: item.content,
      images: item.images ?? [],
      id: item.id,
      dir: item.dir,
      seedCount: item.seedCount,
    }))
  }
  return [{
    at: payload?.at,
    sender: payload?.sender,
    content: payload?.content,
    images: payload?.images ?? [],
    id: payload?.msgId,
    dir: payload?.dir,
    seedCount: payload?.seedCount,
  }]
}

/**
 * Combine messages that arrived while the previous agent turn was still
 * running. The first message of the previous turn is already in context, so
 * only the queued payloads are included here.
 *
 * The result deliberately keeps one `msgId` (the newest) because QQ passive
 * replies are tied to a single inbound message. The agent is told to answer
 * the accumulated messages in one turn and to merge tool calls where possible.
 */
export function mergeBatchedPayloads(payloads, { maxMessages = MAX_BATCH_MESSAGES } = {}) {
  const list = Array.isArray(payloads) ? payloads : []
  if (list.length === 0) return null

  const all = []
  for (const payload of list) all.push(...payloadEntries(payload))

  const seen = new Set()
  const unique = []
  for (const entry of all) {
    const marker = entry.id ? `id:${entry.id}` : `${entry.at}|${entry.sender}|${entry.content}`
    if (seen.has(marker)) continue
    seen.add(marker)
    unique.push(entry)
  }
  unique.sort((a, b) => String(a.at ?? '').localeCompare(String(b.at ?? '')))

  const kept = unique.length > maxMessages ? unique.slice(-maxMessages) : unique
  const last = kept.at(-1) ?? {}
  const lastPayload = list.at(-1) ?? {}
  const images = []
  const imageRefs = new Set()
  for (const entry of kept) {
    for (const image of entry.images ?? []) {
      if (!image?.ref || imageRefs.has(image.ref)) continue
      imageRefs.add(image.ref)
      images.push(image)
    }
  }

  return {
    key: lastPayload.key,
    botId: lastPayload.botId,
    botName: lastPayload.botName,
    kind: lastPayload.kind,
    chatId: lastPayload.chatId,
    title: lastPayload.title,
    content: kept.map(entry => formatAmbientLine(entry)).join('\n'),
    sender: last.sender ?? '',
    via: list.some(payload => payload.via !== 'ambient') ? 'batched' : 'ambient',
    msgId: last.id || lastPayload.msgId || '',
    at: last.at || lastPayload.at || new Date().toISOString(),
    dir: last.dir || lastPayload.dir,
    images,
    seedCount: last.seedCount ?? lastPayload.seedCount ?? 0,
    messages: kept,
    batchCount: kept.length,
    batchDropped: unique.length - kept.length,
  }
}

/** Extract visible text from one assistant message. */
function assistantText(message) {
  return (message?.content ?? [])
    .filter(block => block?.type === 'text' && typeof block.text === 'string')
    .map(block => block.text)
    .join('\n')
    .trim()
}

/**
 * Split a reply across the passive-reply budget.
 *
 * QQ allows at most 5 replies per incoming message, and one message carries up
 * to 3000 Markdown / 2000 text code points. Everything is packed into that
 * budget — the payload is divided evenly instead of being cut at a fixed 1200
 * characters — and only content beyond `maxChars * maxChunks` comes back as
 * `rest` for a follow-up "继续" turn.
 *
 * @param {string} text - reply to deliver.
 * @param {{ maxChars?: number, maxChunks?: number }} [budget]
 * @returns {{ chunks: string[], rest: string }}
 */
export function splitReply(text, { maxChars = MAX_REPLY_CHARS, maxChunks = MAX_REPLY_CHUNKS } = {}) {
  const trimmed = String(text ?? '').trim()
  if (!trimmed) return { chunks: [], rest: '' }

  const budget = maxChars * maxChunks
  let body = trimmed
  let rest = ''
  if (trimmed.length > budget) {
    let cut = trimmed.lastIndexOf('\n', budget)
    if (cut < budget * 0.6) cut = budget
    body = trimmed.slice(0, cut).trimEnd()
    rest = trimmed.slice(cut).trimStart()
  }

  const count = Math.max(1, Math.min(maxChunks, Math.ceil(body.length / maxChars)))
  const size = Math.ceil(body.length / count)
  const chunks = []
  let remaining = body
  while (remaining.length > 0 && chunks.length < count) {
    if (chunks.length === count - 1) {
      chunks.push(remaining)
      break
    }
    let cut = remaining.lastIndexOf('\n', size)
    if (cut < size * 0.5) cut = size
    chunks.push(remaining.slice(0, cut).trimEnd())
    remaining = remaining.slice(cut).trimStart()
  }
  return { chunks: chunks.filter(Boolean), rest }
}

/** QQ only allows five passive replies per inbound message. */
function isReplyBudgetError(error) {
  return String(error?.message || error).includes('被动回复额度')
}

function loadPending(path) {
  try {
    const parsed = JSON.parse(readFileSync(path, 'utf8'))
    return parsed?.pending && typeof parsed.pending === 'object' ? parsed.pending : {}
  } catch {
    return {}
  }
}

function savePendingFile(path, pending) {
  mkdirSync(dirname(path), { recursive: true })
  writeFileSync(path, `${JSON.stringify({ version: 1, pending }, null, 2)}\n`, 'utf8')
}

function loadSessions(path) {
  if (!existsSync(path)) return {}
  try {
    const parsed = JSON.parse(readFileSync(path, 'utf8'))
    if (parsed && typeof parsed === 'object' && parsed.sessions && typeof parsed.sessions === 'object') {
      return parsed.sessions
    }
  } catch {
    // A corrupt index only costs one re-injection; never block message handling.
  }
  return {}
}

function saveSessions(path, sessions) {
  mkdirSync(dirname(path), { recursive: true })
  const temp = `${path}.tmp-${process.pid}`
  writeFileSync(temp, `${JSON.stringify({ version: 1, sessions }, null, 2)}\n`, 'utf8')
  renameSync(temp, path)
}

export class AgentChannel {
  #ctx
  #runtime
  #config
  #log
  #sessionsPath
  #pendingPath
  #sessions
  #handles = new Map()
  #buffers = new Map()
  #active = new Set()
  #batches = new Map()
  #unsubscribe
  #tuningUnsubscribe
  #temperature
  #disposed = false

  constructor({ ctx, runtime, config, logger }) {
    this.#ctx = ctx
    this.#runtime = runtime
    this.#config = config
    this.#log = logger
    this.#sessionsPath = join(runtime.stateDir, 'sessions.json')
    this.#pendingPath = join(runtime.stateDir, 'pending-replies.json')
    this.#sessions = loadSessions(this.#sessionsPath)
    this.#temperature = normalizeTemperature(config?.agent?.temperature)
    if (config?.agent?.temperature != null && this.#temperature === undefined) {
      logger.warn?.(`[dsh-qq] agent.temperature ${JSON.stringify(config.agent.temperature)} ignored: expected a number in 0–2`)
    }
    runtime.on('message', this.#onMessage)
    this.#unsubscribe = ctx.on('session/event', this.#onSessionEvent)
    this.#tuningUnsubscribe = ctx.on('agent/request', this.#onAgentRequest)
    const effort = normalizeReasoningEffort(config?.agent?.reasoningEffort)
    logger.event?.('info', 'agent.tuning', {
      temperature: this.#temperature ?? 'provider-default',
      reasoningEffort: effort ?? 'provider-default',
    })
  }

  dispose() {
    this.#disposed = true
    this.#runtime.off('message', this.#onMessage)
    this.#unsubscribe?.()
    this.#tuningUnsubscribe?.()
    for (const handle of this.#handles.values()) {
      void handle.dispose().catch(() => {})
    }
    this.#handles.clear()
    this.#active.clear()
    this.#batches.clear()
  }

  /**
   * Propose the configured temperature for a QQ-owned agent's next call.
   *
   * The loop runs this waterfall for every step, then folds the returned config
   * into `request/header`. Scoping to handles this channel created keeps
   * unrelated agents (e.g. delegated subagents) on their own defaults.
   */
  #onAgentRequest = async ({ agent }, next) => {
    const config = await next()
    return tuneProposal(config, this.#temperature, this.#handles.has(agent.id))
  }

  /**
   * Pin one live agent to the configured route.
   *
   * `agents.resume()` treats provider/model as a fallback: a session that once
   * recorded a different route keeps it. QQ sessions must never drift onto the
   * account route, so the configured selection is asserted explicitly, and the
   * selection event also carries the reasoning effort.
   */
  #pinModel(handle) {
    const provider = this.#config?.agent?.provider
    const model = this.#config?.agent?.model
    if (!provider || !model) return
    const effort = normalizeReasoningEffort(this.#config?.agent?.reasoningEffort)
    const current = handle.agent.model?.current?.()
    const same = current
      && current.provider === provider
      && current.model === model
      && (current.reasoningEffort ?? undefined) === (effort ?? undefined)
    if (same) return
    try {
      handle.agent.model?.select?.({ provider, model, ...(effort ? { reasoningEffort: effort } : {}) })
      this.#log.info?.(`[dsh-qq] pinned ${handle.agent.id} to ${provider}/${model}`
        + `${effort ? ` (${effort})` : ''} (was ${current ? `${current.provider}/${current.model}` : 'unset'})`)
    } catch (error) {
      this.#log.warn?.(`[dsh-qq] cannot pin model on ${handle.agent.id}: ${error?.message || error}`)
    }
  }

  /**
   * Build a fully identified user message.
   *
   * `followup()` takes a `UserMessage`; passing only `{ content, source }` stores
   * an anonymous event that replays fine in-process but fails validation when
   * the session is resumed after a restart (`lacks an identified message`).
   */
  #userMessage(content) {
    return { id: randomUUID(), role: 'user', content, source: { kind: 'user' } }
  }

  /** Route and output controls applied to both new and resumed sessions. */
  #agentOptions() {
    const options = {}
    if (this.#config?.agent?.provider) options.provider = this.#config.agent.provider
    if (this.#config?.agent?.model) options.model = this.#config.agent.model
    if (this.#config?.agent?.maxTokens) options.maxTokens = this.#config.agent.maxTokens
    const effort = normalizeReasoningEffort(this.#config?.agent?.reasoningEffort)
    if (effort) options.reasoningEffort = effort
    return options
  }

  /** Park the tail of an over-budget reply so 「继续」 can deliver it. */
  #savePending(key, text) {
    try {
      const pending = loadPending(this.#pendingPath)
      pending[key] = { text, at: new Date().toISOString() }
      savePendingFile(this.#pendingPath, pending)
    } catch (error) {
      this.#log.warn?.(`[dsh-qq] cannot park pending reply: ${error?.message || error}`)
    }
  }

  #takePending(key) {
    try {
      const pending = loadPending(this.#pendingPath)
      const entry = pending[key]
      if (!entry?.text) return ''
      delete pending[key]
      savePendingFile(this.#pendingPath, pending)
      return String(entry.text)
    } catch {
      return ''
    }
  }

  #onSessionEvent = (session, event) => {
    if (!event?.type) return
    const sessionId = String(session?.id ?? '').slice(0, 8)
    if (event.type === 'turn/start') {
      this.#log.event?.('debug', 'agent.turn.start', { session: sessionId })
      return
    }
    if (event.type === 'turn/end') {
      this.#log.event?.('debug', 'agent.turn.end', { session: sessionId })
      return
    }
    if (event.type === 'tool/call') {
      this.#log.event?.('debug', 'agent.tool.call', {
        session: sessionId,
        tool: event.data?.name,
        args: event.data?.arguments,
      })
      return
    }
    if (event.type === 'tool/result') {
      this.#log.event?.('debug', 'agent.tool.result', {
        session: sessionId,
        tool: event.data?.name,
        ok: event.data?.isError !== true,
        result: event.data?.content,
      })
      return
    }
    if (event.type !== 'assistant/message') return
    const buffer = this.#buffers.get(session.id)
    if (!buffer?.collecting) return
    const text = assistantText(event.data?.message)
    if (text) buffer.parts.push(text)
  }

  #onMessage = (payload) => {
    if (this.#disposed) return
    const key = payload.key
    if (this.#active.has(key)) {
      const batch = this.#batches.get(key) ?? []
      batch.push(payload)
      if (batch.length > MAX_QUEUE_PAYLOADS) batch.shift()
      this.#batches.set(key, batch)
      this.#log.event?.('info', 'agent.message.queued', {
        bot: payload.botId,
        kind: payload.kind,
        group: payload.chatId,
        via: payload.via || 'at',
        pending: batch.length,
      })
      return
    }
    void this.#drain(key, payload)
  }

  async #drain(key, first) {
    this.#active.add(key)
    let payload = first
    try {
      while (payload && !this.#disposed) {
        await this.#answer(payload)
        const queued = this.#batches.get(key)
        this.#batches.delete(key)
        payload = queued?.length ? mergeBatchedPayloads(queued) : null
        if (payload) {
          this.#log.event?.('info', 'agent.batch.merged', {
            bot: payload.botId,
            kind: payload.kind,
            group: payload.chatId,
            count: payload.batchCount,
            dropped: payload.batchDropped || undefined,
          })
        }
      }
    } finally {
      this.#active.delete(key)
      // A message can arrive between the loop's last check and this cleanup.
      const queued = this.#batches.get(key)
      if (queued?.length) {
        this.#batches.delete(key)
        const merged = mergeBatchedPayloads(queued)
        if (merged) void this.#drain(key, merged)
      }
    }
  }

  async #answer(payload) {
    const { botId, kind, chatId, content, msgId, sender, title, via, messages, images, dir, seedCount, batchCount = 1, batchDropped = 0 } = payload
    try {
      // A parked tail (from an over-budget reply) is delivered first when the
      // user asks to continue; it does not start an agent turn.
      if (via !== 'ambient' && /^继续[发下看]?[。！!]?$/.test(String(content ?? '').trim())) {
        if (await this.#deliverPending(payload)) return
      }
      const handle = await this.#ensureAgent({ botId, kind, chatId, title, seedCount })
      const session = handle.agent.session
      const sessionId = session.id

      const buffer = { collecting: true, parts: [] }
      this.#buffers.set(sessionId, buffer)
      const before = this.#runtime.outboundCount(payload.key)
      const imageSources = via === 'ambient'
        ? (messages ?? []).flatMap(item => item.images ?? [])
        : images ?? []
      this.#log.event?.('info', 'agent.turn.start', {
        bot: botId,
        kind,
        group: chatId,
        via: via || 'at',
        chars: String(content ?? '').length,
        images: imageSources.length,
        ...(batchCount > 1 ? { batched: batchCount } : {}),
      })
      let prompt
      if (via === 'resume') {
        prompt = content
      } else if (via === 'ambient') {
        const lines = (messages ?? []).map(formatAmbientLine).join('\n')
        const batchNote = batchCount > 1
          ? `（其中 ${batchCount} 条是上一回合期间积压合并的${batchDropped ? `，另有 ${batchDropped} 条较早的已省略` : ''}；可以一次处理，减少发送工具调用次数。）`
          : ''
        prompt = [
          '（QQ 群里最近的消息，没有 @ 你。你可以选择插话，也可以保持沉默。）',
          batchNote,
          lines,
          ...(imageSources.length > 0 ? ['（消息里的图片已经直接给你了，能看的话就据此评论。）'] : []),
          '',
          `要插话就调用 qq_send_message（botId=${botId}, kind=${kind}, target=${chatId}${msgId ? `, replyToMsgId=${msgId}` : ''}），需要语音就用 qq_send_voice；`,
          '不想说就直接结束回合，不要输出准备发送的文字，也不要解释你为什么沉默。',
        ].filter(Boolean).join('\n')
      } else if (via === 'batched') {
        const header = kind === 'group'
          ? `（QQ 群消息，发送者：${sender || 'unknown'}；kind=group, target=${chatId}）`
          : `（QQ 私聊消息；kind=c2c, target=${chatId}）`
        const note = batchCount > 1
          ? `（你上一条消息还没处理完，下面 ${batchCount} 条消息按时间顺序积压合并${batchDropped ? `，另有 ${batchDropped} 条较早的已省略` : ''}。请一次性处理，不要逐条回复；能合并就合并，减少 qq_send_message / qq_send_image / qq_send_voice 的调用次数。）`
          : ''
        prompt = [header, note, content].filter(Boolean).join('\n')
      } else {
        const hint = via === 'mention' ? '，有人在群里 @ 了你' : ''
        // Tools that need an explicit target (card / image / voice) read it here.
        prompt = kind === 'group'
          ? `（QQ 群消息，发送者：${sender || 'unknown'}${hint}；kind=group, target=${chatId}）\n${content}`
          : `（QQ 私聊消息；kind=c2c, target=${chatId}）\n${content}`
      }

      const contentBlocks = [{ type: 'text', text: prompt }]
      if (imageSources.length > 0 && dir) {
        const attachments = this.#ctx.get('attachments')
        for (const image of imageSources.slice(0, 4)) {
          try {
            if (!attachments) throw new Error('attachment service unavailable')
            const data = readFileSync(join(dir, image.ref))
            // QQ metadata is sometimes wrong (PNG declared, JPEG bytes); DSH
            // validates the declared MIME against the magic bytes.
            const actual = imageInfo(data)
            const mediaType = actual?.contentType || (image.contentType === 'image/jpg' ? 'image/jpeg' : image.contentType)
            if (!['image/png', 'image/jpeg', 'image/webp', 'image/gif'].includes(mediaType)) {
              this.#log.event?.('warn', 'image.attach.skipped', {
                bot: botId, group: chatId, ref: image.ref, contentType: mediaType,
              })
              continue
            }
            const name = actual ? String(image.ref).replace(/\.[^.]+$/, `.${actual.ext}`) : image.ref
            const ref = await attachments.saveImage({ data, mediaType, name })
            contentBlocks.push({ type: 'image', attachment: ref })
          } catch (error) {
            this.#log.warn?.(`[dsh-qq:${botId}] image attach failed: ${error?.message || error}`)
          }
        }
      }

      if (imageSources.length > 0 && dir) {
        contentBlocks.push({
          type: 'text',
          text: `（附带图片的工作区路径：${imageSources.map(image => join(dir, image.ref)).join(', ')}；需要转发可用 qq_send_image。）`,
        })
      }

      handle.agent.followup(this.#userMessage(contentBlocks))
      await handle.agent.whenIdle()
      buffer.collecting = false

      if (via === 'resume') {
        prompt = content
      } else if (via === 'ambient') {
        const spoke = this.#runtime.outboundCount(payload.key) > before
        this.#log.event?.('info', 'agent.turn.end', {
          bot: botId,
          kind,
          group: chatId,
          via: 'ambient',
          outcome: spoke ? 'spoke' : 'silent',
        })
        return
      }

      let reply = buffer.parts.join('\n').trim()
      if (!reply) {
        this.#log.warn?.(`[dsh-qq:${botId}] session ${sessionId} finished with no assistant text`)
        return
      }
      if (isMetaAck(reply)) {
        // The model is reporting on its own tool call; the user does not need it.
        this.#log.info?.(`[dsh-qq:${botId}] dropped delivery receipt: ${reply}`)
        return
      }

      // Degenerate sampling (replacement chars or a script soup) would be sent
      // verbatim; ask once for a replacement before giving up on this turn.
      const first = inspectReply(reply)
      if (first.garbled) {
        this.#log.warn?.(`[dsh-qq:${botId}] dropped garbled reply (${first.reason}), asking again`)
        buffer.parts.length = 0
        handle.agent.followup(this.#userMessage([
          { type: 'text', text: '（你上一条输出出现了乱码，不要把它发出去。请用中文重新简短回答一次。）' },
        ]))
        await handle.agent.whenIdle()
        reply = buffer.parts.join('\n').trim()
        const second = inspectReply(reply)
        if (!reply || second.garbled) {
          this.#log.warn?.(`[dsh-qq:${botId}] reply still garbled after retry (${second.reason ?? 'empty'}); dropping`)
          return
        }
      }

      const markdown = this.#runtime.markdownEnabled?.(botId) ?? false
      const { chunks, rest } = splitReply(reply, { maxChars: markdown ? 3000 : 2000 })
      let parked = rest
      if (rest) {
        // Beyond the passive-reply budget the tail is parked until the user asks
        // for it; otherwise it would be silently truncated in the last chunk.
        chunks[chunks.length - 1] = `${chunks[chunks.length - 1]}\n\n（内容较长，回复「继续」查看后续）`
        this.#log.info?.(`[dsh-qq:${botId}] reply parked ${rest.length} char(s) for 继续`)
      }
      for (let index = 0; index < chunks.length; index++) {
        try {
          await this.#runtime.send({
            botId,
            kind,
            target: chatId,
            text: chunks[index],
            msgId,
          })
        } catch (error) {
          if (!isReplyBudgetError(error)) throw error
          // QQ only allows five passive replies per inbound message; keep the
          // rest for 「继续」 instead of burning the turn.
          const unsent = chunks.slice(index).join('\n\n')
          parked = [unsent, parked].filter(Boolean).join('\n\n')
          this.#log.warn?.(`[dsh-qq:${botId}] passive budget used up, parked ${unsent.length} char(s)`)
          break
        }
      }
      if (parked) this.#savePending(payload.key, parked)
      this.#log.event?.('info', 'agent.turn.end', {
        bot: botId,
        kind,
        group: chatId,
        via: via || 'at',
        chunks: chunks.length,
        chars: reply.length,
        parked: parked ? parked.length : 0,
      })
    } catch (error) {
      this.#log.error?.(`[dsh-qq:${botId}] agent answer failed: ${error?.stack || error}`)
    }
  }

  /** Deliver the parked tail of a previous over-budget reply. */
  async #deliverPending(payload) {
    const { botId, kind, chatId, msgId } = payload
    const text = this.#takePending(payload.key)
    if (!text) return false
    const markdown = this.#runtime.markdownEnabled?.(botId) ?? false
    const { chunks, rest } = splitReply(text, { maxChars: markdown ? 3000 : 2000 })
    let parked = rest
    if (rest) {
      chunks[chunks.length - 1] = `${chunks[chunks.length - 1]}\n\n（还有后续，回复「继续」查看）`
    }
    for (let index = 0; index < chunks.length; index++) {
      try {
        await this.#runtime.send({ botId, kind, target: chatId, text: chunks[index], msgId })
      } catch (error) {
        if (!isReplyBudgetError(error)) throw error
        parked = [chunks.slice(index).join('\n\n'), parked].filter(Boolean).join('\n\n')
        break
      }
    }
    if (parked) this.#savePending(payload.key, parked)
    this.#log.info?.(`[dsh-qq:${botId}] delivered ${chunks.length} parked chunk(s) to ${kind} ${chatId.slice(0, 8)}`)
    return true
  }

  /** Load, resume, or create the agent bound to one chat. */
  async #ensureAgent({ botId, kind, chatId, title, seedCount }) {
    const key = `${botId}:${kind}:${chatId}`
    const mapped = this.#sessions[key]
    const live = mapped ? this.#ctx.agents.get(mapped.sessionId) : undefined

    if (live) {
      this.#buffers.set(live.id, this.#buffers.get(live.id) ?? { collecting: false, parts: [] })
      return this.#handles.get(live.id) ?? { agent: live, dispose: async () => {} }
    }
    if (this.#handles.has(mapped?.sessionId)) return this.#handles.get(mapped.sessionId)

    let handle
    if (mapped?.sessionId) {
      const resumeOptions = {
        resumeSessionId: mapped.sessionId,
        agentOptions: this.#agentOptions(),
        setup: await this.#presetSetup(),
      }
      try {
        handle = await this.#ctx.agents.resume(resumeOptions)
        this.#log.event?.('info', 'agent.session.resumed', { bot: botId, session: String(mapped.sessionId).slice(0, 8) })
      } catch (error) {
        // A log written before messages carried identities still replays live but
        // fails the resume validator; repair it and retry before giving up.
        if (this.#repairSession(mapped.sessionId, error)) {
          try {
            handle = await this.#ctx.agents.resume(resumeOptions)
            this.#log.event?.('info', 'agent.session.resumed', { bot: botId, session: String(mapped.sessionId).slice(0, 8), repaired: true })
          } catch (retryError) {
            this.#log.warn?.(`[dsh-qq:${botId}] resume ${mapped.sessionId} still failed after repair: ${retryError?.message || retryError}`)
          }
        } else {
          this.#log.warn?.(`[dsh-qq:${botId}] resume ${mapped.sessionId} failed, creating a new session: ${error?.message || error}`)
        }
      }
    }
    if (!handle) handle = await this.#createAgent({ botId, kind, chatId, title, seedCount })

    this.#pinModel(handle)
    this.#handles.set(handle.agent.id, handle)
    this.#buffers.set(handle.agent.id, this.#buffers.get(handle.agent.id) ?? { collecting: false, parts: [] })
    this.#sessions[key] = {
      key,
      botId,
      kind,
      chatId,
      sessionId: handle.agent.id,
      createdAt: this.#sessions[key]?.createdAt ?? new Date().toISOString(),
      lastMessageAt: new Date().toISOString(),
    }
    saveSessions(this.#sessionsPath, this.#sessions)
    return handle
  }

  /**
   * Repair one unreadable session log when the failure is a validation error.
   * @returns whether a repair was applied (and a resume is worth retrying).
   */
  #repairSession(sessionId, error) {
    const message = String(error?.message || error)
    if (!/lacks an identified message|failed validation|SessionFormatError/.test(message)) return false
    try {
      const result = repairSessionFile(String(sessionId))
      if (!result) return false
      if (result.repaired === 0) {
        this.#log.warn?.(`[dsh-qq] session ${sessionId} needs no repair but still fails validation`)
        return false
      }
      this.#log.warn?.(`[dsh-qq] repaired session ${sessionId}: ${result.repaired} anonymous event(s)`)
      return true
    } catch (repairError) {
      this.#log.warn?.(`[dsh-qq] session repair failed for ${sessionId}: ${repairError?.message || repairError}`)
      return false
    }
  }

  /** Compose the configured/default preset for one agent scope. */
  async #presetSetup() {
    const presets = this.#ctx.get('agentPresets')
    if (!presets) return undefined
    const preset = await presets.resolve(this.#config?.agent?.preset)
    return async agentCtx => { await presets.mount(agentCtx, preset.id) }
  }

  async #createAgent({ botId, kind, chatId, title, seedCount }) {
    const workspace = botWorkspacePath(this.#runtime.workspaceRoot, botId)
    const records = readRecords(this.#runtime.workspaceRoot, { botId, kind, chatId }).records
    // The runtime reports how many records existed before the triggering message
    // (or the first message of an ambient batch) was appended. Using the count,
    // not "drop the last record", avoids seeding the current prompt twice when
    // several messages landed before this turn started.
    const boundary = Number.isInteger(seedCount) ? Math.min(seedCount, records.length) : Math.max(0, records.length - 1)
    const history = records.slice(0, boundary)
    const budget = Number(this.#config?.history?.injectMaxChars) || 180_000
    const seed = buildHistorySeed(history, { maxChars: budget })
    const agentOptions = this.#agentOptions()

    const sessionId = randomUUID()
    const meta = { cwd: workspace }

    // A raw agents.create() does not compose an agent preset on its own; mount
    // the configured/default preset so the session gets the standard tools
    // (web_search, read, bash, schedule, ...) and prompt sections.
    const presets = this.#ctx.get('agentPresets')
    if (presets) {
      const preset = await presets.resolve(this.#config?.agent?.preset)
      meta.agentPreset = preset.id
    }
    const setup = await this.#presetSetup()
    const common = { agentOptions, ...(setup ? { setup } : {}) }

    let handle
    if (seed.events.length > 0) {
      // DSH >= 0.4: agents.create() refuses a non-empty seed / parent lineage.
      // Seeded history is constructed as SessionData and handed to the agent
      // factory through agents.createFromData(); ownership of `data` moves to
      // the registry on success, so do not close it here.
      const sessionData = this.#ctx.get('sessionData')
      if (!sessionData) throw new Error('dsh-qq: sessionData service unavailable (requires DSH >= 0.4.0-rc.2)')
      const data = await sessionData.create(sessionId, meta, { seed: seed.events })
      handle = await this.#ctx.agents.createFromData(data, common)
    } else {
      // A fresh session with no history still uses the ordinary factory.
      handle = await this.#ctx.agents.create({ sessionId, meta, ...common })
    }

    // Pin the session read-only and approval-free before the first model step.
    try {
      handle.agent.session.append('sandbox/mode', { mode: 'read-only' })
      handle.agent.session.append('approval/policy', { policy: 'never' })
    } catch (error) {
      this.#log.warn?.(`[dsh-qq:${botId}] cannot pin read-only mode: ${error?.message || error}`)
    }

    this.#log.info?.(`[dsh-qq:${botId}] created session ${sessionId} for ${kind} ${chatId.slice(0, 8)} `
      + `(${title || ''}) seed=${JSON.stringify(describeSeed(seed.events))} dropped=${seed.dropped}`)
    return handle
  }
}
