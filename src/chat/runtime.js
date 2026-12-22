/**
 * Transport-level QQ runtime: owns the bot connections, the chat index and the
 * on-disk message history. It contains no DSH dependency so it can run both
 * inside the Host plugin and from `dev/echo.mjs`.
 *
 * @module dsh-qq/runtime
 */

import { createHash } from 'node:crypto'
import { homedir } from 'node:os'
import { join, resolve, sep } from 'node:path'
import { existsSync, mkdirSync, readFileSync, renameSync, statSync, writeFileSync } from 'node:fs'
import { EventEmitter } from 'node:events'

import { readRecords } from './history.js'
import { canonicalBotId as canonicalizeBotId } from './bot-id.js'
import { ImageCache } from '../media/image-cache.js'
import { StickerLibrary } from '../media/stickers.js'
import { downloadImage, probeImageSize } from '../media/image-fetch.js'
import { Bangumi, BangumiNsfwError, BangumiOfflineError } from '../bangumi/index.js'
import { bangumiCommand } from '../bangumi/command.js'
import { buildTuwenCard } from '../qq/cards.js'
import { classifyImageUrl, markdownImageContent } from '../qq/markdown.js'
import {
  applyImageSizes,
  hasImageSize,
  imageAsLink,
  isInlineImageUrl,
  listImageEmbeds,
  partitionImageEmbeds,
} from '../qq/reply-media.js'
import { imageInfo, isImageAttachment, pruneChatImages, storeIncomingImage } from '../media/images.js'
import { passiveTarget, rememberInbound, resolveReplyId } from '../qq/passive.js'
import { MimoTts, PRESET_VOICES, withSingingTag } from '../media/tts.js'
import { INTENT_GROUP_AND_C2C, QQBot } from '../qq/bot.js'
import { hasForeignMention, isBotMentioned } from '../qq/mention.js'
import {
  appendBacklog,
  backlogText,
  loadRest,
  mayToggleRest,
  restCommand,
  saveRest,
} from '../qq/rest.js'
import {
  appendHistory,
  botWorkspacePath,
  chatKey,
  ensureBotWorkspace,
  ensureChatWorkspace,
  loadChats,
  saveChats,
} from './workspace.js'

/** Strip QQ mention markup from message content. */
export function cleanContent(content) {
  return String(content ?? '')
    .replace(/<@!?[A-Za-z0-9_-]+>/g, '')
    .replace(/^\s+|\s+$/g, '')
}

function firstOf(...values) {
  for (const value of values) {
    if (typeof value === 'string' && value.length > 0) return value
  }
  return ''
}

/**
 * Build the agent turn for one ambient batch.
 *
 * `messages` keeps the downloaded image refs and the chat workspace directory:
 * the agent channel needs the directory to re-open those files as attachments,
 * so an image-only ambient message is still readable by the model.
 */
export function ambientTurnPayload({ key, botId, kind, chatId, title, messages }) {
  return {
    key,
    botId,
    botName: botId,
    kind,
    chatId,
    title,
    content: messages.map(item => `${item.sender}: ${item.content}`).join('\n'),
    sender: '',
    via: 'ambient',
    messages,
    seedCount: messages[0]?.seedCount ?? 0,
    msgId: messages.at(-1)?.id ?? '',
    dir: messages.at(-1)?.dir,
    at: new Date().toISOString(),
  }
}

export class QQRuntime extends EventEmitter {
  #config
  #log
  #bots = new Map()
  #chats
  #stateDir
  #workspaceRoot
  #tts = new Map()
  #ttsSing = new Map()
  #ttsConfigs = new Map()
  #selfIds = new Map()
  #botConfigs = new Map()
  #msgSeqs = new Map()
  #msgSeenAt = new Map()
  #lastInbound = new Map()
  #ambient = new Map()
  #outbound = new Map()
  #bangumiClients = new Map()
  #bangumiCooldown = new Map()
  #rest = {}
  #counts = new Map()
  #commandsPath
  #commands = {}
  #lastMenuSync = new Map()
  #imageCaches = new Map()
  #mediaCache = new Map()
  #stickerLibs = new Map()
  #mediaCachePath
  #started = false

  constructor({ config, logger = console }) {
    super()
    if (!config || typeof config !== 'object') throw new Error('dsh-qq: config object is required')
    if (!Array.isArray(config.bots) || config.bots.length === 0) throw new Error('dsh-qq: config.bots must be a non-empty array')
    this.#config = config
    this.#log = logger
    this.#workspaceRoot = config.workspaceRoot || join(homedir(), '.dsh-qq', 'workspaces')
    this.#stateDir = config.stateDir || join(homedir(), '.dsh-qq', 'state')
    this.#chats = loadChats(this.#stateDir).chats
    this.#rest = loadRest(this.#stateDir)
    this.#commandsPath = join(this.#stateDir, 'commands.json')
    this.#commands = this.#loadCommands()
    this.#mediaCachePath = join(this.#stateDir, 'markdown-media.json')
    this.#loadMediaCache()
  }

  #loadMediaCache() {
    try {
      const parsed = JSON.parse(readFileSync(this.#mediaCachePath, 'utf8'))
      for (const [hash, entry] of Object.entries(parsed?.images ?? {})) {
        if (entry?.url) this.#mediaCache.set(hash, { url: entry.url, at: Number(entry.at) || 0 })
      }
    } catch {
      // A missing or corrupt cache only costs one re-upload.
    }
  }

  #saveMediaCache() {
    try {
      mkdirSync(this.#stateDir, { recursive: true })
      const images = Object.fromEntries(this.#mediaCache)
      writeFileSync(this.#mediaCachePath, `${JSON.stringify({ version: 1, images }, null, 2)}\n`, 'utf8')
    } catch (error) {
      this.#log.warn?.(`[dsh-qq] cannot persist markdown media cache: ${error?.message || error}`)
    }
  }

  /** TTS mode configured for one bot ("clone" | "design" | "preset"), if enabled. */
  voiceMode(botId) {
    return this.#tts.get(String(botId ?? ''))?.mode
  }

  /** Whether one bot may sing (preset model + built-in voice). */
  canSing(botId) {
    return Boolean(this.#ttsConfigs.get(String(botId ?? ''))?.singing?.enabled)
  }

  /**
   * Preset-voice engine used for singing, cached per bot and voice.
   * @param {string} botId - configured bot id.
   * @param {string} [voice] - preset voice id; defaults to the configured one.
   */
  #singingEngine(botId, voice) {
    const config = this.#ttsConfigs.get(String(botId ?? ''))
    if (!config?.singing?.enabled) throw new Error(`dsh-qq: bot "${botId}" cannot sing`)
    const chosen = String(voice || config.singing.defaultVoice || 'mimo_default')
    if (!Object.hasOwn(PRESET_VOICES, chosen)) {
      throw new Error(`dsh-qq: unknown preset voice "${chosen}"; pick one of ${Object.keys(PRESET_VOICES).join(', ')}`)
    }
    const key = `${botId}:${chosen}`
    let engine = this.#ttsSing.get(key)
    if (!engine) {
      engine = new MimoTts({
        config: { ...config, mode: 'preset', model: 'mimo-v2.5-tts', voice: chosen },
        logger: this.#log,
      })
      if (!engine.available) throw new Error('dsh-qq: singing engine is unavailable (missing MIMO_API_KEY)')
      this.#ttsSing.set(key, engine)
    }
    return engine
  }

  /** Lazily created sticker library for one bot. */
  stickersFor(botId) {
    const bot = this.#bots.get(botId) ?? [...this.#bots.values()][0]
    if (!bot) return undefined
    if (this.#config.stickers?.enabled === false) return undefined
    let library = this.#stickerLibs.get(bot.id)
    if (!library) {
      library = new StickerLibrary({
        dir: join(botWorkspacePath(this.#workspaceRoot, bot.id), 'stickers'),
        config: this.#config.stickers ?? {},
      })
      this.#stickerLibs.set(bot.id, library)
    }
    return library
  }

  /** Whether one bot sends replies as Markdown (msg_type=2) by default. */
  markdownEnabled(botId) {
    const botConfig = this.#botConfigs.get(String(botId ?? ''))
    if (botConfig?.markdown !== undefined) return botConfig.markdown === true
    return this.#config.markdown?.enabled === true
  }

  /** Whether one configured bot is currently connected. */
  hasBot(botId) {
    return this.#bots.has(String(botId ?? ''))
  }

  /**
   * Configured spelling of one bot id. Windows reports workspace paths
   * case-insensitively, so path-derived ids are folded back onto config here.
   */
  canonicalBotId(botId) {
    return canonicalizeBotId(botId, [...this.#botConfigs.keys(), ...this.#bots.keys()])
  }

  /** Lazily created on-disk cache for images the bot fetches itself. */
  imageCache(botId) {
    const bot = this.#bots.get(botId) ?? [...this.#bots.values()][0]
    if (!bot) throw new Error(`dsh-qq: no connected bot (requested "${botId ?? 'default'}")`)
    let cache = this.#imageCaches.get(bot.id)
    if (!cache) {
      cache = new ImageCache({
        dir: join(botWorkspacePath(this.#workspaceRoot, bot.id), 'tmp', 'images'),
        maxBytes: Number(this.#config.images?.cacheMaxBytes) || 200 * 1024 * 1024,
        maxAgeDays: Number(this.#config.images?.cacheMaxAgeDays) || 7,
      })
      this.#imageCaches.set(bot.id, cache)
    }
    return cache
  }

  /**
   * Drop a stale or unknown reply id so the send falls back to an active message.
   * @param {string | undefined} msgId - caller-supplied inbound id.
   * @returns {string | undefined} a still-valid id.
   */
  #passive(key, msgId) {
    // Callers sometimes pass the raw dispatch id ("GROUP_AT_MESSAGE_CREATE:xxx").
    const normalized = typeof msgId === 'string' && msgId.includes(':')
      ? msgId.slice(msgId.lastIndexOf(':') + 1)
      : msgId
    const valid = resolveReplyId(this.#msgSeenAt, this.#lastInbound.get(key), normalized)
    if (msgId && !valid) {
      this.#log.debug?.(`[dsh-qq] replyToMsgId dropped (expired or unknown): ${String(msgId).slice(0, 24)}`)
    }
    return valid
  }

  /** Allocate the next passive-reply sequence for one incoming message id. */
  #nextSeq(msgId) {
    if (!msgId) return undefined
    const key = String(msgId)
    const entry = this.#msgSeqs.get(key) ?? { seq: 0, at: Date.now() }
    // QQ accepts at most five replies tied to one inbound message.
    if (entry.seq >= 5) return 0
    entry.seq += 1
    entry.at = Date.now()
    this.#msgSeqs.set(key, entry)
    if (this.#msgSeqs.size > 500) {
      const cutoff = Date.now() - 10 * 60 * 1000
      for (const [id, value] of this.#msgSeqs) {
        if (value.at < cutoff) this.#msgSeqs.delete(id)
      }
    }
    return entry.seq
  }

  /** Whether voice replies are configured and usable. */
  get ttsAvailable() {
    return this.#tts.size > 0
  }

  /** Number of history records before the next append, initialized from disk when needed. */
  #countFor(key, botId, kind, chatId) {
    if (!this.#counts.has(key)) {
      this.#counts.set(key, readRecords(this.#workspaceRoot, { botId, kind, chatId }).records.length)
    }
    return this.#counts.get(key)
  }

  #loadCommands() {
    try {
      if (existsSync(this.#commandsPath)) {
        const parsed = JSON.parse(readFileSync(this.#commandsPath, 'utf8'))
        if (parsed && typeof parsed === 'object' && parsed.bots) return parsed.bots
      }
    } catch {
      // A corrupt index only costs one re-sync.
    }
    return {}
  }

  #saveCommands() {
    try {
      mkdirSync(this.#stateDir, { recursive: true })
      const temp = `${this.#commandsPath}.tmp-${process.pid}`
      writeFileSync(temp, `${JSON.stringify({ version: 1, bots: this.#commands }, null, 2)}\n`, 'utf8')
      renameSync(temp, this.#commandsPath)
    } catch (error) {
      this.#log.warn?.(`[dsh-qq] cannot save commands index: ${error?.message || error}`)
    }
  }

  /**
   * Register #rest / #resume as a QQ command panel (group) and C2C menu.
   * Best-effort: API failures are logged, never fatal.
   */
  async syncCommands({ botId, force = false } = {}) {
    // QQ counts CJK as two units: name ≤14, desc ≤30. Overshooting makes the
    // panel API answer 40030013「超出数量限制」, which reads like an item-count error.
    const clip = (text, max) => {
      let out = ''
      let used = 0
      for (const char of String(text ?? '')) {
        const cost = char.charCodeAt(0) > 0x7f ? 2 : 1
        if (used + cost > max) break
        out += char
        used += cost
      }
      return out
    }
    if (this.#config.commands?.enabled === false) return { skipped: true }
    const bot = this.#bots.get(botId) ?? [...this.#bots.values()][0]
    if (!bot) throw new Error(`dsh-qq: no connected bot (requested "${botId ?? 'default'}")`)
    const last = this.#lastMenuSync.get(bot.id) ?? 0
    if (!force && Date.now() - last < 60_000) return { skipped: true, reason: 'throttled' }

    const groups = [...new Set(Object.values(this.#chats)
      .filter(chat => chat.botId === bot.id && chat.kind === 'group')
      .map(chat => chat.chatId))].slice(0, 20)
    const entry = this.#commands[bot.id] ?? {}
    const items = [
      { type: 'command', name: '#rest', desc: '让机器人休眠' },
      { type: 'command', name: '#resume', desc: '唤醒并处理休眠消息' },
    ]
    if (this.#config.bangumi?.enabled === true) {
      // One entry only: 主角/配角/标签等参数由用户输入，不再拆成多条指令。
      items.push({ type: 'command', name: '#角色', desc: '随机角色，可加参数' })
    }
    for (const item of items) {
      item.name = clip(item.name, 14)
      item.desc = clip(item.desc, 30)
    }

    let panelId = entry.panelId
    try {
      if (groups.length > 0) {
        if (!panelId) {
          try {
            const existing = await bot.listPanels('group')
            const found = (existing?.records ?? []).find(record => record?.panel?.remark === 'dsh-qq commands')
            if (found?.panel_id) panelId = found.panel_id
          } catch (error) {
            this.#log.debug?.(`[dsh-qq:${bot.id}] cannot list panels: ${error?.message || error}`)
          }
        }
        if (panelId) {
          await bot.updatePanel(panelId, { items, remark: 'dsh-qq commands' })
          const known = new Set(entry.groups ?? [])
          const added = groups.filter(group => !known.has(group))
          if (added.length > 0) await bot.updatePanelTarget(panelId, { op: 'add', groupOpenids: added })
        } else {
          const created = await bot.createPanel({
            scope: 'group',
            target_type: 'specific',
            group_openids: groups,
            panel: { items, remark: 'dsh-qq commands' },
          })
          panelId = created?.panel_id
        }
      }
    } catch (error) {
      this.#log.warn?.(`[dsh-qq:${bot.id}] command panel sync failed: ${error?.message || error}`)
    }

    let menuVersion
    try {
      const result = await bot.updateMenu({
        items: [
          { type: 'send_message', name: '休眠', send_message: '#rest' },
          { type: 'send_message', name: '唤醒', send_message: '#resume' },
        ],
      })
      menuVersion = result?.version
    } catch (error) {
      this.#log.warn?.(`[dsh-qq:${bot.id}] custom menu sync failed: ${error?.message || error}`)
    }

    this.#lastMenuSync.set(bot.id, Date.now())
    this.#commands[bot.id] = { panelId, groups, menuVersion }
    this.#saveCommands()
    this.#log.info?.(`[dsh-qq:${bot.id}] commands synced: panel=${panelId ?? 'none'} groups=${groups.length} menu=${menuVersion ?? 'none'}`)
    return { panelId, groups, menuVersion }
  }

  /** Outbound message count for one chat (used to detect agent-initiated speech). */
  outboundCount(key) {
    return this.#outbound.get(key) ?? 0
  }

  get mode() { return this.#config.mode || 'echo' }
  get workspaceRoot() { return this.#workspaceRoot }
  get stateDir() { return this.#stateDir }
  get bots() { return [...this.#bots.values()] }

  /**
   * Start every enabled bot. A bot whose secret is missing is skipped with a
   * warning instead of failing the whole channel.
   */
  async start() {
    if (this.#started) return
    this.#started = true
    for (const botConfig of this.#config.bots) {
      const ttsConfig = botConfig.tts === undefined ? this.#config.tts : botConfig.tts
      if (!ttsConfig || ttsConfig.enabled === false) continue
      const tts = new MimoTts({ config: ttsConfig, logger: this.#log })
      if (!tts.available) {
        this.#log.warn?.(`[dsh-qq:${botConfig.id}] TTS configured but unavailable`
          + ` (mode=${tts.mode}, missing MIMO_API_KEY or reference audio); voice disabled for this bot`)
        continue
      }
      this.#tts.set(botConfig.id, tts)
      this.#ttsConfigs.set(botConfig.id, ttsConfig)
      this.#log.info?.(`[dsh-qq:${botConfig.id}] MIMO TTS enabled (mode=${tts.mode})`)
      if (ttsConfig.singing?.enabled) {
        this.#log.info?.(`[dsh-qq:${botConfig.id}] singing enabled (preset model, default voice `
          + `${ttsConfig.singing.defaultVoice || 'mimo_default'})`)
      }
    }
    for (const botConfig of this.#config.bots) {
      if (botConfig.enabled === false) {
        this.#log.info?.(`[dsh-qq] bot ${botConfig.id} disabled; skipping`)
        continue
      }
      const secret = String(botConfig.secret || (botConfig.secretEnv ? process.env[botConfig.secretEnv] : '') || '').trim()
      if (!secret) {
        this.#log.warn?.(`[dsh-qq] bot ${botConfig.id}: no secret (set QQ_BOT_SECRET or bots[].secretEnv); skipping`)
        continue
      }
      ensureBotWorkspace(this.#workspaceRoot, botConfig)
      this.#botConfigs.set(botConfig.id, botConfig)
      this.#selfIds.set(botConfig.id, process.env[botConfig.openIdEnv || 'BOT_OPENID']
        ? [process.env[botConfig.openIdEnv || 'BOT_OPENID']]
        : [])
      const bot = new QQBot({
        id: botConfig.id,
        name: botConfig.name,
        appId: botConfig.appId,
        secret,
        intents: botConfig.intents ?? INTENT_GROUP_AND_C2C,
        logger: this.#log,
      })
      bot.on('ready', sessionId => {
        this.#log.event?.('info', 'gateway.ready', { bot: bot.id, session: String(sessionId || '').slice(0, 8) })
        void bot.getSelf().then(self => {
          const ids = new Set(this.#selfIds.get(bot.id) ?? [])
          if (self?.id) ids.add(String(self.id))
          this.#selfIds.set(bot.id, [...ids])
          this.#log.info?.(`[dsh-qq:${bot.id}] self identity ${[...ids].map(id => id.length > 8 ? `…${id.slice(-8)}` : id).join(', ')}`)
        }).catch(error => this.#log.warn?.(`[dsh-qq:${bot.id}] cannot read self identity: ${error?.message || error}`))
        if (this.#config.commands?.auto !== false) {
          void this.syncCommands({ botId: bot.id }).catch(error => this.#log.debug?.(`[dsh-qq:${bot.id}] command sync skipped: ${error?.message || error}`))
        }
      })
      bot.on('error', error => {
        this.#log.event?.('error', 'gateway.error', { bot: bot.id, error: error?.message || error })
      })
      bot.on('event', packet => {
        void this.#handleEvent(bot, packet)
      })
      this.#bots.set(bot.id, bot)
      bot.start().catch(error => {
        this.#log.error?.(`[dsh-qq:${bot.id}] start failed: ${error?.message || error}`)
      })
    }
    this.#log.info?.(`[dsh-qq] runtime started, bots=${this.#bots.size}`)
  }

  async stop() {
    this.#started = false
    for (const buffer of this.#ambient.values()) clearTimeout(buffer.timer)
    this.#ambient.clear()
    await Promise.allSettled([...this.#bots.values()].map(bot => bot.stop()))
    this.#bots.clear()
    for (const client of this.#bangumiClients.values()) client.close?.()
    this.#bangumiClients.clear()
  }

  async #handleEvent(bot, packet) {
    const { type, data, id } = packet
    this.#log.event?.('debug', 'gateway.dispatch', { bot: bot.id, type, seq: packet.seq, id: String(id || '').slice(0, 12) })
    const atEvent = type === 'GROUP_AT_MESSAGE_CREATE'
    const kind = atEvent || type === 'GROUP_MESSAGE_CREATE'
      ? 'group'
      : type === 'C2C_MESSAGE_CREATE' ? 'c2c' : ''
    if (!kind) {
      // Membership / interaction / recall events are not handled yet, but they
      // are still useful in the log when debugging a group.
      this.#log.event?.('info', 'gateway.event.unhandled', {
        bot: bot.id,
        type,
        seq: packet.seq,
        group: data?.group_openid || data?.group_id,
        user: data?.author?.member_openid || data?.author?.user_openid || data?.openid,
      })
      return
    }

    const chatId = kind === 'group'
      ? firstOf(data?.group_openid, data?.group_id)
      : firstOf(data?.author?.user_openid, data?.author?.id)
    if (!chatId) {
      this.#log.warn?.(`[dsh-qq:${bot.id}] ${type} without chat id`)
      return
    }

    const rawId = firstOf(data?.id, id)
    const msgId = rawId.includes(':') ? rawId.slice(rawId.lastIndexOf(':') + 1) : rawId
    rememberInbound(this.#msgSeenAt, msgId)
    const rawContent = String(data?.content ?? '')
    const content = cleanContent(rawContent)
    const sender = kind === 'group'
      ? firstOf(data?.author?.member_openid, data?.author?.id, data?.author?.username)
      : firstOf(data?.author?.user_openid, data?.author?.id)
    const selfIds = this.#selfIds.get(bot.id) ?? []
    if (kind === 'group' && sender && selfIds.includes(sender)) {
      this.#log.debug?.(`[dsh-qq:${bot.id}] ignoring own group message`)
      return
    }
    // Bot messages (including our own echo) must never start a command or an ambient turn.
    if (kind === 'group' && data?.author?.bot === true) {
      this.#log.debug?.(`[dsh-qq:${bot.id}] ignoring bot-authored group message`)
      return
    }
    const mentioned = atEvent || (kind === 'group' && isBotMentioned(rawContent, selfIds))
    const foreignMention = kind === 'group'
      && hasForeignMention({ mentions: data?.mentions, rawContent, mentioned })
    const directed = kind === 'c2c' || mentioned
    const at = new Date().toISOString()
    const key = chatKey(bot.id, kind, chatId)
    if (msgId) this.#lastInbound.set(key, { msgId })

    const { dir } = ensureChatWorkspace(this.#workspaceRoot, { id: bot.id, name: bot.name }, {
      kind,
      chatId,
      title: kind === 'group' ? `群 ${chatId.slice(0, 8)}` : `用户 ${chatId.slice(0, 8)}`,
    })

    const previous = this.#chats[key]
    const seedCount = this.#countFor(key, bot.id, kind, chatId)
    const seq = (previous?.messageCount || 0) + 1
    const images = await this.#collectImages(dir, data?.attachments, seq, { bot, kind, chatId, label: content, sender })
    appendHistory(dir, {
      at, bot: bot.id, kind, chatId, msgId: id, sender, content,
      ...images.length > 0 ? { imageRef: images[0].ref, images } : {},
    })
    this.#counts.set(key, seedCount + 1)

    this.#chats[key] = {
      key,
      botId: bot.id,
      kind,
      chatId,
      title: previous?.title || (kind === 'group' ? `群 ${chatId.slice(0, 8)}` : `用户 ${chatId.slice(0, 8)}`),
      firstSeenAt: previous?.firstSeenAt || at,
      lastMessageAt: at,
      messageCount: (previous?.messageCount || 0) + 1,
    }
    saveChats(this.#stateDir, this.#chats)
    if (kind === 'group' && this.#config.commands?.auto !== false) {
      void this.syncCommands({ botId: bot.id }).catch(error => this.#log.debug?.(`[dsh-qq:${bot.id}] command sync skipped: ${error?.message || error}`))
    }
    this.#log.event?.('info', 'message.received', {
      bot: bot.id,
      kind,
      group: chatId,
      via: atEvent ? 'at' : mentioned ? 'mention' : 'ambient',
      sender: sender ? String(sender).slice(0, 12) : undefined,
      chars: String(content ?? '').length,
      images: images.length,
      text: content,
    })

    const command = restCommand(content)
    if (command) {
      await this.#toggleRest({ key, botId: bot.id, kind, chatId, sender, msgId, command, at, title: this.#chats[key].title })
      return
    }
    const draw = bangumiCommand(content)
    if (draw && !foreignMention && this.#config.bangumi?.enabled === true) {
      await this.#drawCharacter({ botId: bot.id, kind, chatId, msgId, draw })
      return
    }
    const restState = this.#rest[key]
    if (restState?.rested) {
      appendBacklog(restState, { at, sender, content, id: msgId })
      saveRest(this.#stateDir, this.#rest)
      this.#log.info?.(`[dsh-qq:${bot.id}] resting; stored ${String(content).slice(0, 30)}`)
      return
    }

    if (!directed) {
      if (foreignMention) {
        this.#log.debug?.(`[dsh-qq:${bot.id}] message @'s someone else; not joining`)
        return
      }
      if (this.mode === 'agent' && this.#config.ambient?.enabled === true) {
        this.#queueAmbient({
          key,
          botId: bot.id,
          kind,
          chatId,
          title: this.#chats[key].title,
          message: { at, sender, content, id: msgId, images, seedCount, dir },
        })
      } else {
        this.#log.debug?.(`[dsh-qq:${bot.id}] ambient message stored only (no @)`)
      }
      return
    }

    if (this.mode === 'echo') {
      await this.#echo(bot, kind, chatId, content, id)
      return
    }
    if (this.mode === 'agent') {
      this.emit('message', {
        key,
        botId: bot.id,
        botName: bot.name,
        kind,
        chatId,
        title: this.#chats[key].title,
        content,
        sender,
        via: atEvent ? 'at' : 'mention',
        msgId,
        at,
        dir,
        images,
        seedCount,
      })
      return
    }
    this.#log.warn?.(`[dsh-qq] mode "${this.mode}" has no handler wired; message stored only`)
  }

  /** Lazily open the Bangumi index for one bot (disabled → undefined). */
  #bangumiFor(botId) {
    const settings = this.#config.bangumi
    if (!settings || settings.enabled !== true) return undefined
    const cached = this.#bangumiClients.get(botId)
    if (cached) return cached
    const dbPath = settings.db ? resolve(String(settings.db)) : join(this.#stateDir, 'bangumi.db')
    if (!existsSync(dbPath)) {
      this.#log.warn?.(`[dsh-qq] bangumi db missing: ${dbPath}`)
      return undefined
    }
    const client = new Bangumi({
      dbPath,
      mirrors: settings.mirrors,
      timeoutMs: settings.timeoutMs,
      imageCacheDays: settings.imageCacheDays,
      imageCachePath: join(this.#stateDir, 'bangumi-images.json'),
      imageCache: this.imageCache(botId),
      logger: this.#log,
    })
    this.#bangumiClients.set(botId, client)
    return client
  }

  /**
   * `#角色` handler: one random character, a short intro, then the cover image.
   * It never starts an agent turn, so it answers immediately.
   */
  async #drawCharacter({ botId, kind, chatId, msgId, draw }) {
    const key = chatKey(botId, kind, chatId)
    const cooldown = Math.max(0, Number(this.#config.bangumi?.commandCooldownMs ?? 4000))
    const last = this.#bangumiCooldown.get(key) ?? 0
    if (Date.now() - last < cooldown) {
      this.#log.debug?.(`[dsh-qq:${botId}] #角色 throttled for ${chatId.slice(0, 8)}`)
      return
    }
    const client = this.#bangumiFor(botId)
    if (!client) return

    let picked
    try {
      picked = client.random({
        role: draw.role,
        kind: draw.kind,
        gender: draw.gender,
        year: draw.year,
        score: draw.score,
        tags: draw.tags,
        tagThreshold: this.#config.bangumi?.tagSimilarity,
      })
    } catch (error) {
      this.#log.warn?.(`[dsh-qq:${botId}] bangumi draw failed: ${error?.message || error}`)
      return
    }
    if (picked?.missingTags?.length) {
      await this.send({
        botId, kind, target: chatId, msgId,
        text: `没有找到这些标签：${picked.missingTags.join('、')}。换个词试试，比如声优名或「属性/种族/职业」。`,
      })
      return
    }
    if (!picked) {
      await this.send({ botId, kind, target: chatId, text: '没有符合条件的角色，去掉一两个条件再试。', msgId })
      return
    }
    this.#bangumiCooldown.set(key, Date.now())

    const { character, subject } = picked
    const detail = client.character(character.id)
    const voice = detail?.profile?.['声优'] || detail?.profile?.CV || ''
    const summary = String(character.summary ?? '').replace(/\s+/g, ' ').trim().slice(0, 120)
    const title = character.cnName && character.cnName !== character.name
      ? `${character.name}（${character.cnName}）`
      : character.name
    const meta = [
      `出自《${subject.nameCn || subject.name}》`,
      subject.score ? `评分 ${subject.score}` : '',
      subject.rank ? `排名 ${subject.rank}` : '',
      voice ? `声优 ${voice}` : '',
    ].filter(Boolean).join(' · ')
    const text = [`【随机角色】${title}`, meta, summary].filter(Boolean).join('\n')
    await this.send({ botId, kind, target: chatId, text, msgId })

    try {
      const image = await client.characterImage(character.id)
      if (image?.path) {
        await this.sendImage({ botId, kind, target: chatId, path: image.path, msgId })
      } else if (image?.url && this.markdownEnabled(botId)) {
        await this.sendImage({ botId, kind, target: chatId, url: image.url, msgId })
      } else {
        this.#log.info?.(`[dsh-qq:${botId}] #角色 ${character.id} has no cover`)
      }
    } catch (error) {
      if (error instanceof BangumiNsfwError) {
        this.#log.info?.(`[dsh-qq:${botId}] #角色 ${character.id} cover marked nsfw; text only`)
      } else {
        const note = error instanceof BangumiOfflineError ? '镜像暂时取不到图' : '取图失败'
        this.#log.warn?.(`[dsh-qq:${botId}] bangumi image failed: ${error?.message || error}`)
        await this.send({ botId, kind, target: chatId, text: `（${note}，先看文字吧）`, msgId }).catch(() => {})
      }
    }
  }

  /** Handle #rest / #resume for one chat. */
  async #toggleRest({ key, botId, kind, chatId, sender, msgId, command, at, title }) {
    if (!mayToggleRest(this.#config.rest, sender)) {
      await this.send({ botId, kind, target: chatId, text: '（你没有切换休眠状态的权限）', msgId })
      return
    }
    if (command === 'rest') {
      this.#rest[key] = { rested: true, since: at, by: sender, backlog: [] }
      saveRest(this.#stateDir, this.#rest)
      await this.send({ botId, kind, target: chatId, text: '好，我先休息一会儿。有事发 #resume 叫我。', msgId })
      return
    }
    const entry = this.#rest[key]
    const sleeping = entry?.rested === true
    this.#rest[key] = { rested: false, since: at }
    saveRest(this.#stateDir, this.#rest)
    if (!sleeping) {
      await this.send({ botId, kind, target: chatId, text: '我一直醒着。', msgId })
      return
    }
    const backlog = backlogText(entry)
    const prompt = backlog
      ? `（你刚从休眠中醒来。休眠期间群里收到这些消息：\n${backlog}\n请简要回应这些消息。）`
      : '（你刚从休眠中醒来，休眠期间没有新消息。）'
    this.emit('message', {
      key, botId, kind, chatId, title,
      content: prompt, sender: '', via: 'resume', msgId: msgId ?? '', at,
    })
  }

  /** Send one local image (inside the workspace) as a QQ image message. */
  async sendImage({ botId, kind, target, path, url, msgId, msgSeq, text, inline, width: widthHint, height: heightHint }) {
    const bot = this.#bots.get(botId) ?? [...this.#bots.values()][0]
    if (!bot) throw new Error(`dsh-qq: no connected bot (requested "${botId ?? 'default'}")`)
    // A public image URL needs no upload: Markdown can reference it directly.
    if (url) {
      // `kind` is the chat type (group/c2c); the URL kind is a different axis.
      const urlKind = classifyImageUrl(url)
      if (urlKind === 'svg') {
        throw new Error('QQ 不支持 SVG 图片；请改用 png/jpg，或先把 SVG 转成图片')
      }
      if (urlKind === 'gif') {
        // Markdown shows only the first frame of a gif; rich media keeps it animated.
        const downloaded = await downloadImage(String(url))
        const stored = this.imageCache(bot.id).put({
          data: downloaded.data,
          ext: downloaded.ext,
          url: String(url),
          pageUrl: String(url),
        })
        return await this.sendImage({ botId: bot.id, kind, target, path: stored.path, text, msgId, msgSeq })
      }
      // QQ renders an unsized Markdown image at its natural size, which overflows
      // a chat bubble; fill width/height when the caller did not supply them.
      let width = widthHint
      let height = heightHint
      if (!width || !height) {
        const size = await probeImageSize(String(url))
        if (size) {
          width = width ?? size.width
          height = height ?? size.height
        }
      }
      const image = markdownImageContent({ text, url: String(url), width, height })
      return await this.send({
        botId: bot.id,
        kind,
        target,
        text: image,
        msgId,
        msgSeq,
        markdown: this.markdownEnabled(bot.id) || undefined,
      })
    }
    const abs = resolve(String(path ?? ''))
    const root = resolve(this.#workspaceRoot)
    if (!abs.startsWith(root + sep) && abs !== root) {
      throw new Error('dsh-qq: image path must be inside the qq workspace')
    }
    const stat = statSync(abs)
    if (!stat.isFile() || stat.size === 0) throw new Error(`dsh-qq: not a readable image file: ${abs}`)
    if (stat.size > 20 * 1024 * 1024) throw new Error('dsh-qq: image is larger than 20MB')
    const data = readFileSync(abs)
    const actual = imageInfo(data)
    if (!actual) {
      throw new Error(`dsh-qq: unsupported image bytes (png/jpg/gif/webp expected): ${abs}`)
    }
    // Inlining a local file is opt-in: without a public URL the normal route is
    // rich media, and only `inline: true` uploads it as Markdown material.
    const asInline = inline === true && this.markdownEnabled(bot.id)
    if (asInline) {
      try {
        return await this.#sendMarkdownImage({ bot, kind, target, abs, text, msgId, msgSeq })
      } catch (error) {
        this.#log.warn?.(`[dsh-qq:${bot.id}] markdown image failed, using rich media: ${error?.message || error}`)
      }
    }
    if (text) {
      // The caption goes first so the image lands as the last, quoted message.
      await this.send({ botId: bot.id, kind, target, text, msgId })
    }
    const cacheKey = chatKey(bot.id, kind, target)
    msgId = this.#passive(cacheKey, msgId)
    const uploaded = await bot.uploadFile(kind, target, { fileType: 1, data })
    const fileInfo = uploaded?.file_info
    if (!fileInfo) throw new Error('dsh-qq: QQ image upload returned no file_info')

    const key = chatKey(bot.id, kind, target)
    const previous = this.#chats[key]
    const at = new Date().toISOString()
    this.#chats[key] = {
      key,
      botId: bot.id,
      kind,
      chatId: target,
      title: previous?.title || (kind === 'group' ? `群 ${target.slice(0, 8)}` : `用户 ${target.slice(0, 8)}`),
      firstSeenAt: previous?.firstSeenAt || at,
      lastMessageAt: at,
      messageCount: previous?.messageCount || 0,
    }
    saveChats(this.#stateDir, this.#chats)
    try {
      const { dir } = ensureChatWorkspace(this.#workspaceRoot, { id: bot.id, name: bot.name }, {
        kind,
        chatId: target,
        title: this.#chats[key].title,
      })
      appendHistory(dir, { at, bot: bot.id, kind, chatId: target, sender: 'bot', outbound: true, image: true, content: abs, msgId })
      this.#counts.set(key, this.#countFor(key, bot.id, kind, target) + 1)
    } catch (error) {
      this.#log.warn?.(`[dsh-qq:${bot.id}] cannot record image history: ${error?.message || error}`)
    }
    const seq = msgSeq ?? this.#nextSeq(msgId)
    if (seq === 0) throw new Error('dsh-qq: 这条消息的被动回复额度已用满（最多 5 条），等对方再发一条再回')
    this.#outbound.set(key, (this.#outbound.get(key) ?? 0) + 1)
    return await bot.sendMedia(kind, target, { file_info: fileInfo }, { msgId, msgSeq: seq })
  }

  /**
   * Upload image bytes as QQ Markdown material and return the reusable
   * `qqbot-media://` URL. Cached by content hash, so the same bytes are only
   * uploaded once even across replies and restarts.
   */
  async #materialUrl({ bot, data, fileName }) {
    const actual = imageInfo(data)
    if (!actual) throw new Error('dsh-qq: not a supported image file (png/jpg/gif/webp/bmp expected)')
    const hash = createHash('sha256').update(data).digest('hex').slice(0, 20)
    const cached = this.#mediaCache.get(hash)
    if (cached && Date.now() - cached.at <= 80 * 86_400_000) {
      return { url: cached.url, hash, cached: true }
    }
    const suffix = `.${actual.ext}`
    const uploaded = await bot.uploadMarkdownImage({
      data,
      fileName: fileName || `img-${hash}${suffix}`,
      contentType: actual.contentType,
    })
    this.#mediaCache.set(hash, { url: uploaded.url, at: Date.now() })
    this.#saveMediaCache()
    return { url: uploaded.url, hash, cached: false }
  }

  /**
   * Convert one image into a reusable Markdown material URL without sending it.
   * Accepts a workspace path or a public https URL (and passes a material URL
   * through unchanged), so the model can put the link in a normal reply later.
   */
  async uploadImageLink({ botId, path, url } = {}) {
    const bot = this.#bots.get(botId) ?? [...this.#bots.values()][0]
    if (!bot) throw new Error(`dsh-qq: no connected bot (requested "${botId ?? 'default'}")`)
    if (!path && !url) throw new Error('dsh-qq: image link needs a path or a url')
    if (path && url) throw new Error('dsh-qq: image link takes only one of path/url')
    if (url) {
      const raw = String(url).trim()
      if (raw.startsWith('qqbot-media://')) return { url: raw, hash: '', cached: true }
      const downloaded = await downloadImage(raw, { maxBytes: 20 * 1024 * 1024, timeoutMs: 15000 })
      return await this.#materialUrl({ bot, data: downloaded.data })
    }
    const abs = resolve(String(path ?? ''))
    const root = resolve(this.#workspaceRoot)
    if (!abs.startsWith(root + sep) && abs !== root) {
      throw new Error('dsh-qq: image path must be inside the qq workspace')
    }
    const stat = statSync(abs)
    if (!stat.isFile() || stat.size === 0) throw new Error(`dsh-qq: not a readable image file: ${abs}`)
    if (stat.size > 20 * 1024 * 1024) throw new Error('dsh-qq: image is larger than 20MB')
    const data = readFileSync(abs)
    if (!imageInfo(data)) throw new Error(`dsh-qq: unsupported image bytes: ${abs}`)
    return await this.#materialUrl({ bot, data })
  }

  /**
   * Upload one image as Markdown material (cached by content hash) and send it
   * inline, optionally under a caption, as a single msg_type=2 message.
   */
  async #sendMarkdownImage({ bot, kind, target, abs, text, msgId, msgSeq }) {
    const { url } = await this.#materialUrl({ bot, data: readFileSync(abs) })
    const content = markdownImageContent({ text, url })
    return await this.send({ botId: bot.id, kind, target, text: content, msgId, msgSeq, markdown: true })
  }

  /** Batch non-mention messages, then ask the agent whether to join in. */
  #queueAmbient({ key, botId, kind, chatId, title, message }) {
    const config = this.#config.ambient ?? {}
    const batchMs = Math.max(0, Number(config.batchMs) || 2500)
    const minIntervalMs = Math.max(0, Number(config.minIntervalMs) || 15000)
    const buffer = this.#ambient.get(key) ?? { messages: [], timer: null, lastTurnAt: 0 }
    buffer.messages.push(message)
    if (buffer.messages.length > 20) buffer.messages.shift()
    clearTimeout(buffer.timer)
    const wait = Math.max(batchMs, buffer.lastTurnAt + minIntervalMs - Date.now())
    buffer.timer = setTimeout(() => {
      buffer.timer = null
      this.#flushAmbient({ key, botId, kind, chatId, title })
    }, Math.max(0, wait))
    buffer.timer.unref?.()
    this.#ambient.set(key, buffer)
  }

  #flushAmbient({ key, botId, kind, chatId, title }) {
    const buffer = this.#ambient.get(key)
    if (!buffer || buffer.messages.length === 0) return
    const messages = buffer.messages
    buffer.messages = []
    const config = this.#config.ambient ?? {}
    const maxPerMinute = Math.max(1, Number(config.maxPerMinute) || 4)
    const now = Date.now()
    const recent = (buffer.turns ?? []).filter(at => now - at < 60_000)
    if (recent.length >= maxPerMinute) {
      this.#log.warn?.(`[dsh-qq:${botId}] ambient rate limit reached (${recent.length}/min); dropping ${messages.length} message(s)`)
      return
    }
    recent.push(now)
    buffer.turns = recent
    buffer.lastTurnAt = now
    this.#log.event?.('info', 'ambient.batch', { bot: botId, kind, group: chatId, count: messages.length })
    this.emit('message', ambientTurnPayload({ key, botId, kind, chatId, title, messages }))
  }

  /** Download image attachments, enforce the per-chat budget, and return refs. */
  async #collectImages(chatDir, attachments, seq, { bot, kind, chatId, label, sender } = {}) {
    if (!Array.isArray(attachments) || attachments.length === 0) return []
    const images = []
    for (const attachment of attachments) {
      if (!isImageAttachment(attachment)) continue
      try {
        const stored = await storeIncomingImage(chatDir, { seq, attachment, at: new Date().toISOString() })
        if (stored) {
          images.push(stored)
          this.#log.event?.('debug', 'image.stored', {
            bot: bot?.id,
            kind,
            group: chatId,
            ref: stored.ref,
            bytes: stored.bytes,
            width: stored.width,
            height: stored.height,
          })
          // Popular images graduate into the bot's sticker library, labelled by
          // the message text they arrived with.
          const library = bot ? this.stickersFor(bot.id) : undefined
          if (library) {
            try {
              const bytes = readFileSync(join(chatDir, stored.ref))
              const ext = String(stored.ref).split('.').pop()
              const result = library.record({ data: bytes, ext, label, sender })
              if (result.promoted) {
                this.#log.event?.('info', 'sticker.promoted', { bot: bot.id, group: chatId, count: result.count, path: result.path })
              }
            } catch (error) {
              this.#log.debug?.(`[dsh-qq] sticker record failed: ${error?.message || error}`)
            }
          }
        }
      } catch (error) {
        this.#log.warn?.(`[dsh-qq] image download failed: ${error?.message || error}`)
      }
    }
    if (images.length === 0) return images
    const maxBytes = Number(this.#config?.images?.maxBytesPerChat) || undefined
    const maxAgeDays = Number(this.#config?.images?.maxAgeDays) || undefined
    const pruned = pruneChatImages(chatDir, { maxBytes, maxAgeDays })
    if (pruned.length > 0) {
      this.#log.event?.('info', 'image.pruned', { bot: bot?.id, kind, group: chatId, count: pruned.length })
    }
    return images
  }

  async #echo(bot, kind, chatId, content, msgId) {
    const prefix = this.#config.echo?.prefix ?? '【回显】'
    const maxChars = Number(this.#config.echo?.maxChars) || 1200
    const text = `${prefix}${content || '(空消息)'}`.slice(0, maxChars)
    try {
      const result = kind === 'group'
        ? await bot.sendGroup(chatId, text, { msgId, msgSeq: 1 })
        : await bot.sendC2C(chatId, text, { msgId, msgSeq: 1 })
      this.#log.info?.(`[dsh-qq:${bot.id}] echo sent ${result?.id || ''}`)
    } catch (error) {
      this.#log.error?.(`[dsh-qq:${bot.id}] echo send failed: ${error?.message || error}`)
    }
  }

  /**
   * Pull Markdown images QQ cannot render out of the text and download them as
   * rich-media candidates. Links that are not real images (and svg, which QQ
   * never renders) fall back to ordinary Markdown links so no URL is lost.
   */
  async #prepareMarkdownMedia({ bot, text }) {
    const { text: kept, media } = partitionImageEmbeds(text)
    const attachments = []
    const links = []
    for (const item of media) {
      if (item.inline) continue
      if (item.ext === 'svg') {
        links.push(item)
        continue
      }
      try {
        const downloaded = await downloadImage(item.url, { maxBytes: 20 * 1024 * 1024, timeoutMs: 12000 })
        const stored = this.imageCache(bot.id).put({
          data: downloaded.data,
          ext: downloaded.ext,
          url: item.url,
          pageUrl: item.url,
        })
        attachments.push({ path: stored.path, ext: downloaded.ext, alt: item.alt, url: item.url })
      } catch (error) {
        this.#log.debug?.(`[dsh-qq:${bot.id}] image link kept as text: ${error?.message || error}`)
        links.push(item)
      }
    }
    const body = [kept, ...links.map(imageAsLink)].filter(Boolean).join('\n\n')
    return { text: await this.#sizeInlineImages(body), attachments }
  }

  /** Fill in `#Wpx #Hpx` for inline png/jpg embeds that omit their size. */
  async #sizeInlineImages(text) {
    // Material URLs are already sized by QQ and cannot be probed over the network.
    const embeds = listImageEmbeds(text).filter(item =>
      isInlineImageUrl(item.url)
      && !String(item.url).startsWith('qqbot-media://')
      && !hasImageSize(item.alt))
    if (embeds.length === 0) return text
    const sizes = new Map()
    await Promise.all(embeds.slice(0, 4).map(async (item) => {
      const size = await probeImageSize(item.url, { timeoutMs: 5000 })
      if (size) sizes.set(item.url, size)
    }))
    return applyImageSizes(text, sizes)
  }

  /** Send a text message via one bot. Used by tools and later by agent mode. */
  async send({ botId, kind, target, text, msgId, msgSeq, markdown }) {
    const bot = this.#bots.get(botId) ?? [...this.#bots.values()][0]
    if (!bot) throw new Error(`dsh-qq: no connected bot (requested "${botId ?? 'default'}")`)
    if (!text) throw new Error('dsh-qq: text is required')
    const key = chatKey(bot.id, kind, target)
    msgId = this.#passive(key, msgId)
    const asMarkdown = markdown ?? this.markdownEnabled(bot.id)

    let body = String(text)
    let attachments = []
    if (asMarkdown && body.includes('![')) {
      try {
        const prepared = await this.#prepareMarkdownMedia({ bot, text: body })
        body = prepared.text
        attachments = prepared.attachments
      } catch (error) {
        this.#log.warn?.(`[dsh-qq:${bot.id}] markdown media split failed: ${error?.message || error}`)
      }
    }
    const hasText = body.trim().length > 0
    if (!hasText && attachments.length === 0) throw new Error('dsh-qq: text is required')
    // One inbound message allows five passive replies: the text plus images.
    const budget = hasText ? 4 : 5
    if (attachments.length > budget) {
      this.#log.warn?.(`[dsh-qq:${bot.id}] dropping ${attachments.length - budget} image(s) over the passive-reply budget`)
      attachments = attachments.slice(0, budget)
    }

    let result
    if (hasText) {
      const seq = msgSeq ?? this.#nextSeq(msgId)
      if (seq === 0) throw new Error('dsh-qq: 这条消息的被动回复额度已用满（最多 5 条），等对方再发一条再回')
      this.#outbound.set(key, (this.#outbound.get(key) ?? 0) + 1)
      const deliver = (markdown) => kind === 'group'
        ? bot.sendGroup(target, body, { msgId, msgSeq: seq, markdown })
        : kind === 'c2c'
          ? bot.sendC2C(target, body, { msgId, msgSeq: seq, markdown })
          : (() => { throw new Error(`dsh-qq: unsupported kind "${kind}"`) })()
      try {
        result = await deliver(asMarkdown)
      } catch (error) {
        if (!asMarkdown) throw error
        // A platform or account that rejects msg_type 2 must not swallow the reply.
        this.#log.warn?.(`[dsh-qq:${bot.id}] markdown reply rejected, retrying as text: ${error?.message || error}`)
        result = await deliver(false)
      }

      this.#log.event?.('info', 'message.sent', {
        bot: bot.id,
        kind,
        group: target,
        seq,
        markdown: asMarkdown,
        chars: body.length,
        msgId: msgId ? String(msgId).slice(0, 12) : undefined,
      })

      const previous = this.#chats[key]
      const at = new Date().toISOString()
      this.#chats[key] = {
        key,
        botId: bot.id,
        kind,
        chatId: target,
        title: previous?.title || (kind === 'group' ? `群 ${target.slice(0, 8)}` : `用户 ${target.slice(0, 8)}`),
        firstSeenAt: previous?.firstSeenAt || at,
        lastMessageAt: at,
        messageCount: previous?.messageCount || 0,
      }
      saveChats(this.#stateDir, this.#chats)
      try {
        const { dir } = ensureChatWorkspace(this.#workspaceRoot, { id: bot.id, name: bot.name }, {
          kind,
          chatId: target,
          title: this.#chats[key].title,
        })
        appendHistory(dir, { at, bot: bot.id, kind, chatId: target, sender: 'bot', outbound: true, content: body, msgId })
        this.#counts.set(key, this.#countFor(key, bot.id, kind, target) + 1)
      } catch (error) {
        this.#log.warn?.(`[dsh-qq:${bot.id}] cannot record outbound history: ${error?.message || error}`)
      }
    }

    // Unsupported Markdown formats (gif/webp/...) go out as rich media so they
    // actually render; a failure here must not lose the text that was sent.
    for (const item of attachments) {
      try {
        await this.sendImage({ botId: bot.id, kind, target, path: item.path, msgId })
      } catch (error) {
        this.#log.warn?.(`[dsh-qq:${bot.id}] rich image send failed: ${error?.message || error}`)
      }
    }
    return result
  }

  /** Synthesize with MIMO TTS and send the result as a QQ voice bubble. */
  async sendVoice({ botId, kind, target, text, msgId, msgSeq, voice, style, sing, presetVoice }) {
    const bot = this.#bots.get(botId) ?? [...this.#bots.values()][0]
    if (!bot) throw new Error(`dsh-qq: no connected bot (requested "${botId ?? 'default'}")`)
    if (!text) throw new Error('dsh-qq: text is required')
    const tts = sing ? this.#singingEngine(bot.id, presetVoice) : this.#tts.get(bot.id)
    if (!tts) throw new Error(`dsh-qq: TTS is not enabled for bot "${bot.id}"`)

    const read = sing ? withSingingTag(text) : text
    const { buffer, filename } = await tts.synthesize(read, { voice, style })
    let uploaded
    try {
      uploaded = await bot.uploadFile(kind, target, { fileType: 3, data: buffer })
    } catch (error) {
      this.#log.warn?.(`[dsh-qq:${bot.id}] voice upload rejected, falling back to file: ${error?.message || error}`)
      uploaded = await bot.uploadFile(kind, target, { fileType: 4, data: buffer, fileName: filename })
    }
    const fileInfo = uploaded?.file_info
    if (!fileInfo) throw new Error('dsh-qq: QQ media upload returned no file_info')
    const key = chatKey(bot.id, kind, target)
    msgId = this.#passive(key, msgId)
    const seq = msgSeq ?? this.#nextSeq(msgId)
    if (seq === 0) throw new Error('dsh-qq: 这条消息的被动回复额度已用满（最多 5 条），等对方再发一条再回')
    this.#outbound.set(key, (this.#outbound.get(key) ?? 0) + 1)
    const result = await bot.sendMedia(kind, target, { file_info: fileInfo }, { msgId, msgSeq: seq })

    const previous = this.#chats[key]
    const at = new Date().toISOString()
    this.#chats[key] = {
      key,
      botId: bot.id,
      kind,
      chatId: target,
      title: previous?.title || (kind === 'group' ? `群 ${target.slice(0, 8)}` : `用户 ${target.slice(0, 8)}`),
      firstSeenAt: previous?.firstSeenAt || at,
      lastMessageAt: at,
      messageCount: previous?.messageCount || 0,
    }
    saveChats(this.#stateDir, this.#chats)
    try {
      const { dir } = ensureChatWorkspace(this.#workspaceRoot, { id: bot.id, name: bot.name }, {
        kind,
        chatId: target,
        title: this.#chats[key].title,
      })
      appendHistory(dir, { at, bot: bot.id, kind, chatId: target, sender: 'bot', outbound: true, voice: true, content: text, msgId })
      this.#counts.set(key, this.#countFor(key, bot.id, kind, target) + 1)
    } catch (error) {
      this.#log.warn?.(`[dsh-qq:${bot.id}] cannot record voice history: ${error?.message || error}`)
    }
    return result
  }

  /** Send a link card (msg_type=8). URL and cover image must be public https. */
  async sendCard({ botId, kind, target, title, description, url, picUrl, msgId, msgSeq }) {
    const bot = this.#bots.get(botId) ?? [...this.#bots.values()][0]
    if (!bot) throw new Error(`dsh-qq: no connected bot (requested "${botId ?? 'default'}")`)
    const card = buildTuwenCard({ title, description, url, picUrl })
    const key = chatKey(bot.id, kind, target)
    msgId = this.#passive(key, msgId)
    const seq = msgSeq ?? this.#nextSeq(msgId)
    if (seq === 0) throw new Error('dsh-qq: 这条消息的被动回复额度已用满（最多 5 条），等对方再发一条再回')
    this.#outbound.set(key, (this.#outbound.get(key) ?? 0) + 1)
    const result = await bot.sendCard(kind, target, card, { msgId, msgSeq: seq })

    const previous = this.#chats[key]
    const at = new Date().toISOString()
    this.#chats[key] = {
      key,
      botId: bot.id,
      kind,
      chatId: target,
      title: previous?.title || (kind === 'group' ? `群 ${target.slice(0, 8)}` : `用户 ${target.slice(0, 8)}`),
      firstSeenAt: previous?.firstSeenAt || at,
      lastMessageAt: at,
      messageCount: previous?.messageCount || 0,
    }
    saveChats(this.#stateDir, this.#chats)
    try {
      const { dir } = ensureChatWorkspace(this.#workspaceRoot, { id: bot.id, name: bot.name }, {
        kind,
        chatId: target,
        title: this.#chats[key].title,
      })
      appendHistory(dir, {
        at,
        bot: bot.id,
        kind,
        chatId: target,
        sender: 'bot',
        outbound: true,
        card: true,
        content: `[卡片] ${card.content.title}`,
        msgId,
      })
      this.#counts.set(key, this.#countFor(key, bot.id, kind, target) + 1)
    } catch (error) {
      this.#log.warn?.(`[dsh-qq:${bot.id}] cannot record card history: ${error?.message || error}`)
    }
    return result
  }

  /** Known chats sorted by most recent message. */
  listChats() {
    return Object.values(this.#chats).sort((a, b) => (b.lastMessageAt || '').localeCompare(a.lastMessageAt || ''))
  }
}
