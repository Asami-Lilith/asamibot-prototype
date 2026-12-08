/**
 * Model-facing QQ tools. They share the same QQRuntime instance the gateway
 * uses, so a tool call and an incoming message cannot disagree about which
 * account or chat is meant.
 *
 * @module dsh-qq/tools
 */

import { existsSync, readFileSync } from 'node:fs'
import { join, resolve } from 'node:path'

import { Bangumi, BangumiNsfwError, BangumiOfflineError } from '../bangumi/index.js'
import { botIdFromWorkspace, isDragonWorkspace, renderDragon, sessionCwd } from '../media/dragon.js'
import { KAOMOJI_GROUP_IDS, pickKaomoji } from '../kaomoji/index.js'
import { AIGENGTU_TONES, AIGENGTU_TYPES, AigengtuArchive } from '../aigengtu/index.js'
import { searchHistory } from './history.js'
import { collectCandidates, downloadCandidates } from '../media/image-pipeline.js'
import { imageInfo } from '../media/images.js'
import { assertToolEnabled } from './workspace-tools.js'

const SEND_DESCRIPTION = [
  'Send a text message to a QQ group or a QQ private chat through the connected QQ bot.',
  'Use qq_list_chats first to find the exact bot, kind and target openid;',
  'replyToMsgId turns the message into a passive reply inside the 60-minute window.',
  'format="markdown" (default) renders headings/tables/images; format="text" sends plain text.',
  'For a link card use qq_send_card; QQ chat does not allow sending ark (msg_type=3) cards.',
].join(' ')

const VOICE_DESCRIPTION = [
  'Synthesize a reply with this bot\'s MIMO voice and send it as a QQ voice bubble.',
  'Use this when the user asks for a voice/语音 reply; other replies stay plain text.',
  'The text is read aloud verbatim, so keep it short and conversational (<=200 chars).',
  '`style` describes delivery (emotion, pace, whispering); `voice` describes the timbre and',
  'only works for bots configured with voice design. Keep both short and never impersonate',
  'a real person. Only the bot that owns the current workspace can be addressed.',
  'Set sing=true only when the user asks for singing and the bot supports it; singing uses the',
  'preset model with a built-in voice chosen by presetVoice (default from config):',
  'mimo_default (default, 中国集群=冰糖), 冰糖 (中文女声), 茉莉 (中文女声), 苏打 (中文男声),',
  '白桦 (中文男声), Mia (英文女声), Chloe (英文女声), Milo (英文男声), Dean (英文男声).',
  'Pick the voice whose language and gender best match the request; singing lyrics should be Chinese.',
].join(' ')

const IMAGE_DESCRIPTION = [
  'Send a local image file from the QQ workspace as a QQ image message.',
  'The path must point inside the bot workspace: a received imageRef under groups/<openid>/images/,',
  'or a fetched candidate under tmp/images/ from qq_find_images.',
  'Read the file first and only send images that fit the conversation and contain nothing sensitive.',
  'Set text only when you also want a short caption; it is sent as its own message before the image.',
  'For a reusable link (or when sending the same image more than once) use qq_image_url instead.',
].join(' ')

const IMAGE_LINK_DESCRIPTION = [
  'Upload a workspace image (or a public https image) to QQ as Markdown material and return a reusable',
  '`qqbot-media://image/v1/...` URL. Nothing is sent to the chat.',
  'Put the URL in a normal reply as `![说明](url)` (or pass it to qq_send_message); it keeps working in',
  'later messages and skips the rich-media upload each time. Uploads are cached by content, so asking',
  'twice is free. Use it when the user asks for an image link or the same image will be sent repeatedly.',
].join(' ')

const FIND_DESCRIPTION = [
  'Find images for a topic: run the web search, open the result pages, pick the best declared image',
  '(og:image / <img>) and download up to `limit` candidates into the bot workspace tmp/images cache.',
  'Returns local paths. Read a candidate with the read tool before sending it with qq_send_image,',
  'and never send an image that looks unrelated, political, sexual, violent or otherwise unsafe.',
  'Pass `url` instead of `query` to extract images from one known page.',
].join(' ')

const DRAGON_DESCRIPTION = [
  'Generate one DragonCanFly meme (a dragon head with your caption) and send it.',
  'Only available inside the workspace named by dragon.botId; other bots are refused.',
  'The caption is drawn into the image, so keep it short (roughly 20 Chinese characters).',
].join(' ')

const STICKER_DESCRIPTION = [
  'List the emoji/sticker images this group has reused, optionally filtered by caption keywords.',
  'Stickers are collected automatically from images the group sends more than once.',
  'Read a returned path before sending it with qq_send_image(path=...);',
  'skip anything political, sexual, violent or off-topic, and send at most one per reply.',
].join(' ')

const SEARCH_DESCRIPTION = [
  'Search the full, uncompacted QQ chat history on disk by keyword and return the matching',
  'messages with a few neighboring messages around each hit. The DSH session may have been',
  'compacted; this tool reads the original history.jsonl and is how older details are recovered.',
  'All keywords must appear in the message (case-insensitive).',
].join(' ')

const KAOMOJI_DESCRIPTION = [
  'Return a few random kaomoji candidates for one emotion group. This tool does not send anything.',
  'Use it when a reply naturally carries a face, then pick the candidate that fits and put it at the',
  'end of the reply or on its own line. Skip it for factual answers, tool results, or serious topics.',
  'Groups: shy (flustered/embarrassed), tsun (denying/tsundere), angry (scolding),',
  'sulk (exasperated/teasing), happy (pleased/praised), sad (hurt), panic (shocked),',
  'soft (gentle/relieved), smug (proud). Pass exclude with faces already used in the conversation.',
].join(' ')

const AIGENGTU_DESCRIPTION = [
  'Search the local aigengtu (GengJing / DeepSeek-chan) meme archive by caption tone.',
  'This does not send anything. Call it to get random captions, pick one id, then call it again',
  'with that id to copy the exact webp into the workspace; read the image before qq_send_image.',
  'Prefer this over plain text for short reactions, especially at an emotional beat; do not wait to be asked.',
  'Tones: cute, sarcastic, self_deprecating, healing, aggressive, chuuni_abstract, formal, meaningless.',
  'Optional type: meme_caption, character_line, wordplay, rant. count defaults to 10 (max 20);',
  'pass exclude with ids already shown. Set withPaths=true to materialize the candidates and skip the',
  'second lookup. The archive is searched by caption labels; image labels are ignored.',
].join(' ')

const LIST_DESCRIPTION = 'List QQ chats the dsh-qq channel knows about, with bot id, kind, openid, title and last activity.'

const sendParameters = {
  type: 'object',
  properties: {
    botId: { type: 'string', description: 'Configured bot id, e.g. "qq". Omit to use the first connected bot.' },
    kind: { type: 'string', enum: ['group', 'c2c'], description: 'Group chat or private (C2C) chat.' },
    target: { type: 'string', description: 'Group openid or user openid from qq_list_chats.' },
    text: { type: 'string', description: 'Message text to send.' },
    format: {
      type: 'string',
      enum: ['markdown', 'text'],
      description: 'markdown (default) keeps formatting and inline images; text is plain and safer for odd content.',
    },
    replyToMsgId: { type: 'string', description: 'Optional incoming message id to reply to passively.' },
    msgSeq: { type: 'integer', description: 'Optional passive reply sequence (1-5) for the same message id.' },
  },
  required: ['kind', 'target', 'text'],
  additionalProperties: false,
}

const sendOutput = {
  schema: {
    type: 'object',
    properties: { ok: { type: 'boolean' }, messageId: { type: 'string' } },
    required: ['ok'],
    additionalProperties: false,
  },
  render(_args, value) {
    return [{ type: 'text', text: value.ok ? `QQ message sent (id ${value.messageId || 'unknown'})` : 'QQ message not sent' }]
  },
}

const listOutput = {
  schema: {
    type: 'object',
    properties: {
      chats: {
        type: 'array',
        items: {
          type: 'object',
          properties: {
            botId: { type: 'string' },
            kind: { type: 'string' },
            chatId: { type: 'string' },
            title: { type: 'string' },
            lastMessageAt: { type: 'string' },
            messageCount: { type: 'integer' },
          },
          required: ['botId', 'kind', 'chatId'],
          additionalProperties: false,
        },
      },
    },
    required: ['chats'],
    additionalProperties: false,
  },
  render(_args, value) {
    if (!value.chats.length) return [{ type: 'text', text: 'No QQ chats recorded yet.' }]
    const lines = value.chats.map(chat =>
      `- ${chat.botId} ${chat.kind} ${chat.chatId} "${chat.title}" (${chat.messageCount ?? 0} msgs, last ${chat.lastMessageAt || 'never'})`)
    return [{ type: 'text', text: lines.join('\n') }]
  },
}

const imageParameters = {
  type: 'object',
  properties: {
    botId: { type: 'string', description: 'Configured bot id, e.g. "qq". Omit for the first connected bot.' },
    kind: { type: 'string', enum: ['group', 'c2c'], description: 'Group chat or private (C2C) chat.' },
    target: { type: 'string', description: 'Group openid or user openid from qq_list_chats.' },
    path: { type: 'string', description: 'Absolute path of a local image inside the QQ workspace.' },
    url: { type: 'string', description: 'Public https image URL; sent inline in Markdown, no upload.' },
    width: { type: 'integer', description: 'Display width in px for a url image (probed automatically when omitted).' },
    height: { type: 'integer', description: 'Display height in px for a url image (probed automatically when omitted).' },
    text: { type: 'string', description: 'Optional short caption shown above the image.' },
    replyToMsgId: { type: 'string', description: 'Optional incoming message id for a passive reply.' },
    msgSeq: { type: 'integer', description: 'Optional passive reply sequence (1-5).' },
  },
  required: ['kind', 'target'],
  additionalProperties: false,
}

const imageOutput = {
  schema: {
    type: 'object',
    properties: { ok: { type: 'boolean' }, messageId: { type: 'string' } },
    required: ['ok'],
    additionalProperties: false,
  },
  render(_args, value) {
    return [{ type: 'text', text: value.ok ? `QQ image sent (id ${value.messageId || 'unknown'})` : 'QQ image not sent' }]
  },
}

const imageLinkParameters = {
  type: 'object',
  properties: {
    botId: { type: 'string', description: 'Configured bot id; omit for the workspace bot.' },
    path: { type: 'string', description: 'Absolute path of a local image inside the QQ workspace.' },
    url: { type: 'string', description: 'Public https image URL to re-host on QQ.' },
  },
  additionalProperties: false,
}

const imageLinkOutput = {
  schema: {
    type: 'object',
    properties: {
      ok: { type: 'boolean' },
      url: { type: 'string' },
      markdown: { type: 'string' },
      cached: { type: 'boolean' },
    },
    required: ['ok', 'url'],
    additionalProperties: false,
  },
  render(_args, value) {
    if (!value.ok) return [{ type: 'text', text: 'No Markdown image URL produced.' }]
    const suffix = value.cached ? ' (already uploaded, reused)' : ''
    return [{ type: 'text', text: `Markdown image URL${suffix}:\n${value.markdown}\nPut it in a reply or send it with qq_send_message.` }]
  },
}

const voiceParameters = {
  type: 'object',
  properties: {
    botId: { type: 'string', description: 'Configured bot id, e.g. "qq". Omit for the first connected bot.' },
    kind: { type: 'string', enum: ['group', 'c2c'], description: 'Group chat or private (C2C) chat.' },
    target: { type: 'string', description: 'Group openid or user openid from qq_list_chats.' },
    text: { type: 'string', description: 'Text to read aloud as a voice message.' },
    style: { type: 'string', description: 'Optional delivery instruction, e.g. "轻快地小声说".' },
    voice: { type: 'string', description: 'Optional timbre description; only honored on voice-design bots.' },
    sing: { type: 'boolean', description: 'Sing instead of speaking (only on bots with singing enabled).' },
    presetVoice: { type: 'string', description: 'Built-in voice for singing: 冰糖 / 茉莉 / 苏打 / 白桦 / Mia / Chloe / Milo / Dean.' },
    replyToMsgId: { type: 'string', description: 'Optional incoming message id for a passive reply.' },
    msgSeq: { type: 'integer', description: 'Optional passive reply sequence (1-5).' },
  },
  required: ['kind', 'target', 'text'],
  additionalProperties: false,
}

const voiceOutput = {
  schema: {
    type: 'object',
    properties: { ok: { type: 'boolean' }, messageId: { type: 'string' } },
    required: ['ok'],
    additionalProperties: false,
  },
  render(_args, value) {
    return [{ type: 'text', text: value.ok ? `QQ voice sent (id ${value.messageId || 'unknown'})` : 'QQ voice not sent' }]
  },
}

const searchParameters = {
  type: 'object',
  properties: {
    botId: { type: 'string', description: 'Configured bot id, e.g. "qq".' },
    kind: { type: 'string', enum: ['group', 'c2c'], description: 'Group chat or private (C2C) chat.' },
    target: { type: 'string', description: 'Group openid or user openid from qq_list_chats.' },
    keywords: {
      type: 'array',
      items: { type: 'string' },
      description: 'One or more keywords; every keyword must appear in the message.',
    },
    limit: { type: 'integer', description: 'Maximum matched messages, default 5.' },
    context: { type: 'integer', description: 'Neighboring messages on each side, default 3.' },
  },
  required: ['botId', 'kind', 'target', 'keywords'],
  additionalProperties: false,
}

const searchOutput = {
  schema: {
    type: 'object',
    properties: {
      scanned: { type: 'integer' },
      path: { type: 'string' },
      matches: {
        type: 'array',
        items: {
          type: 'object',
          properties: {
            line: { type: 'integer' },
            at: { type: 'string' },
            sender: { type: 'string' },
            content: { type: 'string' },
            imageRef: { type: 'string' },
          },
          required: ['line'],
          additionalProperties: false,
        },
      },
    },
    required: ['scanned', 'matches'],
    additionalProperties: false,
  },
  render(_args, value) {
    const lines = value.matches.map(match => `- line ${match.line} [${match.at}] ${match.sender}: ${match.content}`)
    return [{ type: 'text', text: `Scanned ${value.scanned} messages.\n${lines.join('\n') || 'No matches.'}` }]
  },
}

const kaomojiParameters = {
  type: 'object',
  properties: {
    group: {
      type: 'string',
      enum: [...KAOMOJI_GROUP_IDS],
      description: 'Emotion group: shy, tsun, angry, sulk, happy, sad, panic, soft or smug.',
    },
    count: {
      type: 'integer',
      minimum: 1,
      maximum: 8,
      description: 'Number of random, unique candidates to return. Default 3.',
    },
    exclude: {
      type: 'array',
      items: { type: 'string' },
      description: 'Faces already used in this conversation; omit them from the candidates.',
    },
  },
  required: ['group'],
  additionalProperties: false,
}

const kaomojiOutput = {
  schema: {
    type: 'object',
    properties: {
      group: { type: 'string' },
      label: { type: 'string' },
      when: { type: 'string' },
      candidates: { type: 'array', items: { type: 'string' } },
    },
    required: ['group', 'label', 'candidates'],
    additionalProperties: false,
  },
  render(_args, value) {
    const lines = value.candidates.map((face, index) => `${index + 1}. ${face}`)
    return [{
      type: 'text',
      text: `${value.group}（${value.label}）：\n${lines.join('\n')}\n挑一个合适的写进回复；候选只是参考，不合适就不用。`,
    }]
  },
}

const aigengtuParameters = {
  type: 'object',
  properties: {
    botId: { type: 'string', description: 'Configured bot id; omit for the current workspace bot.' },
    tone: {
      type: 'string',
      enum: [...Object.keys(AIGENGTU_TONES)],
      description: 'Caption tone: cute, sarcastic, self_deprecating, healing, aggressive, chuuni_abstract, formal or meaningless.',
    },
    count: {
      type: 'integer',
      minimum: 1,
      maximum: 20,
      description: 'Number of random captions to return. Default 10.',
    },
    type: {
      type: 'string',
      enum: [...Object.keys(AIGENGTU_TYPES)],
      description: 'Optional caption type: meme_caption, character_line, wordplay or rant.',
    },
    exclude: {
      type: 'array',
      items: { type: 'string' },
      description: 'Image ids already shown; omit them from the captions.',
    },
    id: {
      type: 'string',
      description: 'Exact image id. When set, skip the caption search and return the materialized image path.',
    },
    withPaths: {
      type: 'boolean',
      description: 'Materialize every returned caption and include its workspace path, saving a second lookup.',
    },
  },
  additionalProperties: false,
}

const aigengtuOutput = {
  schema: {
    type: 'object',
    properties: {
      mode: { type: 'string', enum: ['search', 'item'] },
      tone: { type: 'string' },
      label: { type: 'string' },
      total: { type: 'integer' },
      candidates: {
        type: 'array',
        items: {
          type: 'object',
          properties: {
            id: { type: 'string' },
            caption: { type: 'string' },
            type: { type: 'string' },
            typeLabel: { type: 'string' },
            tones: { type: 'array', items: { type: 'string' } },
            quote: { type: 'number' },
            width: { type: 'integer' },
            height: { type: 'integer' },
            path: { type: 'string' },
          },
          required: ['id', 'caption'],
          additionalProperties: false,
        },
      },
      id: { type: 'string' },
      caption: { type: 'string' },
      story: { type: 'string' },
      typeLabel: { type: 'string' },
      tones: { type: 'array', items: { type: 'string' } },
      quote: { type: 'number' },
      width: { type: 'integer' },
      height: { type: 'integer' },
      path: { type: 'string' },
      source: { type: 'string' },
    },
    required: ['mode'],
    additionalProperties: false,
  },
  render(_args, value) {
    if (value.mode === 'item') {
      return [{
        type: 'text',
        text: `[${value.id}] ${value.caption}\n${value.typeLabel || ''}；${(value.tones || []).join(' / ')}\n图片：${value.path}\n先用 read_image 看一眼，确认合适再 qq_send_image(path=...)。`,
      }]
    }
    if (!value.candidates?.length) {
      return [{ type: 'text', text: `${value.label || value.tone}：没有匹配的文案，换一个 tone 或去掉 type。` }]
    }
    const lines = value.candidates.map(item => {
      const head = `[${item.id}] ${item.caption}（${item.typeLabel || item.type}；${(item.tones || []).join(' / ')}）`
      return item.path ? `${head}\n    图片：${item.path}` : head
    })
    const hint = value.candidates.some(item => item.path)
      ? '挑一条，先用 read_image 看一眼，再 qq_send_image(path=...)。'
      : '选一个 id，再调 qq_aigengtu({ id }) 拿图片；发前先 read_image。'
    return [{
      type: 'text',
      text: `${value.label}（${value.tone}）候选：共 ${value.total} 条\n${lines.join('\n')}\n${hint}`,
    }]
  },
}

/** Register the QQ tools on the Host tool registry. */
export function registerTools(ctx, runtime, logger, config) {
  const tools = ctx.get('tools')
  if (!tools) {
    logger.warn('[dsh-qq] ctx.tools is unavailable; QQ tools not registered')
    return
  }

  const aigengtu = config?.aigengtu && config.aigengtu.enabled !== false
    ? new AigengtuArchive({ root: config.aigengtu.archiveRoot })
    : null
  if (aigengtu && !aigengtu.available) {
    logger.warn(`[dsh-qq] aigengtu archive not found at ${aigengtu.root}; qq_aigengtu disabled`)
  }
  const materialized = new Map()

  const materializeAigengtu = (item, botId) => {
    const key = `${botId || 'default'}:${item.id}`
    let path = materialized.get(key)
    if (path && existsSync(path)) return path
    const data = readFileSync(item.imagePath)
    // The archive names every file .webp, but some are actually PNG/JPEG.
    // read_image validates the extension against the bytes, so store with the
    // real extension instead of trusting the filename.
    const actual = imageInfo(data)
    if (!actual) throw new Error(`aigengtu image has unsupported bytes: ${item.imagePath}`)
    const stored = runtime.imageCache(botId).put({
      data,
      ext: actual.ext,
      url: item.source,
      pageUrl: 'https://aigengtu.com/',
    })
    path = stored.path
    materialized.set(key, path)
    return path
  }

  const sendTool = {
    name: 'qq_send_message',
    description: SEND_DESCRIPTION,
    parameters: sendParameters,
    output: sendOutput,
    async execute(args) {
      const result = await runtime.send({
        botId: args.botId,
        kind: args.kind,
        target: args.target,
        text: args.text,
        markdown: args.format === 'text' ? false : undefined,
        msgId: args.replyToMsgId,
        msgSeq: args.msgSeq,
      })
      return { ok: true, messageId: String(result?.id ?? '') }
    },
  }

  const listTool = {
    name: 'qq_list_chats',
    description: LIST_DESCRIPTION,
    parameters: { type: 'object', properties: {}, additionalProperties: false },
    output: listOutput,
    async execute() {
      return {
        chats: runtime.listChats().map(chat => ({
          botId: chat.botId,
          kind: chat.kind,
          chatId: chat.chatId,
          title: chat.title,
          lastMessageAt: chat.lastMessageAt,
          messageCount: chat.messageCount,
        })),
      }
    },
  }

  const searchTool = {
    name: 'qq_search_history',
    description: SEARCH_DESCRIPTION,
    parameters: searchParameters,
    output: searchOutput,
    async execute(args) {
      const result = searchHistory({
        workspaceRoot: runtime.workspaceRoot,
        botId: args.botId,
        kind: args.kind,
        chatId: args.target,
        keywords: args.keywords,
        limit: args.limit ?? 5,
        context: args.context ?? 3,
      })
      return {
        scanned: result.scanned,
        path: result.path,
        matches: result.matches.map(match => ({
          line: match.line,
          at: match.at,
          sender: match.sender,
          content: match.content,
          imageRef: match.imageRef,
        })),
      }
    },
  }

  const voiceTool = {
    name: 'qq_send_voice',
    description: VOICE_DESCRIPTION,
    parameters: voiceParameters,
    output: voiceOutput,
    async execute(args, exec) {
      // A bot may only speak through the workspace that owns it: the clone voice
      // and the design prompt must never cross over between bots.
      const cwdBot = botIdFromWorkspace(sessionCwd(exec?.agent?.session), runtime.workspaceRoot)
      if (!cwdBot) throw new Error('qq_send_voice 只能由 QQ 工作区内的会话调用')
      const botId = args.botId ?? cwdBot
      if (botId !== cwdBot) {
        throw new Error(`qq_send_voice 只能发给当前工作区的 bot（${cwdBot}），不能用 ${botId} 发声`)
      }
      const mode = runtime.voiceMode(botId)
      if (args.sing && !runtime.canSing(botId)) {
        throw new Error(`当前 bot（${botId}）没有开启唱歌；只能用文字或普通语音`)
      }
      const result = await runtime.sendVoice({
        botId,
        kind: args.kind,
        target: args.target,
        text: args.text,
        voice: mode === 'design' && !args.sing ? args.voice : undefined,
        style: args.style,
        sing: Boolean(args.sing),
        presetVoice: args.presetVoice,
        msgId: args.replyToMsgId,
        msgSeq: args.msgSeq,
      })
      return { ok: true, messageId: String(result?.id ?? '') }
    },
  }

  const syncTool = {
    name: 'qq_sync_commands',
    description: 'Re-register the QQ command panel (#rest / #resume) and the C2C custom menu for the known groups.',
    parameters: {
      type: 'object',
      properties: { botId: { type: 'string', description: 'Configured bot id; omit for the first connected bot.' } },
      additionalProperties: false,
    },
    output: {
      schema: {
        type: 'object',
        properties: { ok: { type: 'boolean' }, panelId: { type: 'string' }, groups: { type: 'integer' }, menuVersion: { type: 'integer' } },
        required: ['ok'],
        additionalProperties: false,
      },
      render(_args, value) {
        return [{ type: 'text', text: value.ok
          ? `Commands synced: panel ${value.panelId || 'none'}, ${value.groups ?? 0} group(s), menu v${value.menuVersion ?? '-'}`
          : 'Command sync skipped' }]
      },
    },
    async execute(args) {
      const result = await runtime.syncCommands({ botId: args.botId, force: true })
      return {
        ok: true,
        panelId: String(result?.panelId ?? ''),
        groups: result?.groups?.length ?? 0,
        menuVersion: Number(result?.menuVersion) || 0,
      }
    },
  }

  const imageTool = {
    name: 'qq_send_image',
    description: IMAGE_DESCRIPTION,
    parameters: imageParameters,
    output: imageOutput,
    async execute(args) {
      if (!args.path && !args.url) throw new Error('qq_send_image 需要 path 或 url 之一')
      if (args.path && args.url) throw new Error('qq_send_image 只能二选一：path 或 url')
      const result = await runtime.sendImage({
        botId: args.botId,
        kind: args.kind,
        target: args.target,
        path: args.path,
        url: args.url,
        width: args.width,
        height: args.height,
        text: args.text,
        msgId: args.replyToMsgId,
        msgSeq: args.msgSeq,
      })
      return { ok: true, messageId: String(result?.id ?? '') }
    },
  }

  const CARD_DESCRIPTION = [
    'Send a QQ link card (msg_type=8, card.type="tuwen") to a group or private chat.',
    'Use it when the user wants a structured preview: a title, a short description,',
    'a https link and a https cover image. title <=50 chars, description <=200 chars,',
    'both URLs must be public https (<=1024 chars). Nothing is rendered inline, so this',
    'works even where Markdown fails. QQ chat cannot send ark (msg_type=3) cards.',
    'Read skills/qq-api-v2 for the exact official limits when unsure.',
  ].join(' ')

  const cardParameters = {
    type: 'object',
    properties: {
      botId: { type: 'string', description: 'Configured bot id, e.g. "qq". Omit for the first connected bot.' },
      kind: { type: 'string', enum: ['group', 'c2c'], description: 'Group chat or private (C2C) chat.' },
      target: { type: 'string', description: 'Group openid or user openid from qq_list_chats.' },
      title: { type: 'string', description: 'Card title, 1-50 characters.' },
      description: { type: 'string', description: 'Card summary, 1-200 characters.' },
      url: { type: 'string', description: 'https link that the card opens.' },
      picUrl: { type: 'string', description: 'https cover image URL.' },
      replyToMsgId: { type: 'string', description: 'Optional incoming message id for a passive reply.' },
      msgSeq: { type: 'integer', description: 'Optional passive reply sequence (1-5).' },
    },
    required: ['kind', 'target', 'title', 'description', 'url', 'picUrl'],
    additionalProperties: false,
  }

  const cardOutput = {
    schema: {
      type: 'object',
      properties: { ok: { type: 'boolean' }, messageId: { type: 'string' } },
      required: ['ok'],
      additionalProperties: false,
    },
    render(_args, value) {
      return [{ type: 'text', text: value.ok ? `QQ card sent (id ${value.messageId || 'unknown'})` : 'QQ card not sent' }]
    },
  }

  const cardTool = {
    name: 'qq_send_card',
    description: CARD_DESCRIPTION,
    parameters: cardParameters,
    output: cardOutput,
    async execute(args) {
      const result = await runtime.sendCard({
        botId: args.botId,
        kind: args.kind,
        target: args.target,
        title: args.title,
        description: args.description,
        url: args.url,
        picUrl: args.picUrl,
        msgId: args.replyToMsgId,
        msgSeq: args.msgSeq,
      })
      return { ok: true, messageId: String(result?.id ?? '') }
    },
  }

  const imageLinkTool = {
    name: 'qq_image_url',
    description: IMAGE_LINK_DESCRIPTION,
    parameters: imageLinkParameters,
    output: imageLinkOutput,
    async execute(args, exec) {
      if (!args.path && !args.url) throw new Error('qq_image_url 需要 path 或 url 之一')
      if (args.path && args.url) throw new Error('qq_image_url 只能二选一：path 或 url')
      const cwdBot = botIdFromWorkspace(sessionCwd(exec?.agent?.session), runtime.workspaceRoot)
      if (!cwdBot) throw new Error('qq_image_url 只能由 QQ 工作区内的会话调用')
      const botId = args.botId ?? cwdBot
      if (botId !== cwdBot) {
        throw new Error(`qq_image_url 只能转存当前工作区 bot（${cwdBot}）的图片，不能用 ${botId}`)
      }
      const uploaded = await runtime.uploadImageLink({ botId, path: args.path, url: args.url })
      return {
        ok: true,
        url: uploaded.url,
        markdown: `![图片](${uploaded.url})`,
        cached: uploaded.cached === true,
      }
    },
  }

  const findParameters = {
    type: 'object',
    properties: {
      botId: { type: 'string', description: 'Configured bot id, e.g. "qq". Omit for the first connected bot.' },
      query: { type: 'string', description: 'What the image should show, in natural language.' },
      url: { type: 'string', description: 'Optional page URL to extract images from instead of searching.' },
      limit: { type: 'integer', description: 'How many candidates to download (1-5, default 3).' },
    },
    additionalProperties: false,
  }

  const findOutput = {
    schema: {
      type: 'object',
      properties: {
        ok: { type: 'boolean' },
        images: {
          type: 'array',
          items: {
            type: 'object',
            properties: {
              path: { type: 'string' },
              pageUrl: { type: 'string' },
              imageUrl: { type: 'string' },
              bytes: { type: 'integer' },
              contentType: { type: 'string' },
            },
            required: ['path', 'imageUrl'],
            additionalProperties: false,
          },
        },
        pages: { type: 'array', items: { type: 'string' } },
        skipped: { type: 'integer' },
        cacheBytes: { type: 'integer' },
      },
      required: ['ok', 'images'],
      additionalProperties: false,
    },
    render(_args, value) {
      if (!value.ok) return [{ type: 'text', text: `No image could be fetched (${value.skipped ?? 0} download(s) failed).` }]
      const lines = value.images.map(image => `- ${image.path} (${image.contentType}, ${Math.round((image.bytes || 0) / 1024)}KB)`).join('\n')
      return [{ type: 'text', text: `Fetched ${value.images.length} image candidate(s); read one before sending:\n${lines}` }]
    },
  }

  const findTool = {
    name: 'qq_find_images',
    description: FIND_DESCRIPTION,
    parameters: findParameters,
    output: findOutput,
    async execute(args, exec) {
      const web = ctx.get('web')
      const limit = Math.min(5, Math.max(1, Number(args.limit) || 3))
      const search = web
        ? (query, maxResults, signal) => web.search({ query, maxResults }, signal)
        : undefined
      if (!search && !args.url) throw new Error('dsh-qq: web search is unavailable and no url was given')
      const cache = runtime.imageCache(args.botId)
      const signal = exec?.signal
      const collected = await collectCandidates({
        query: args.query,
        pageUrl: args.url,
        limit,
        search,
        signal,
      })
      const downloaded = await downloadCandidates({ candidates: collected.candidates, cache, limit, signal })
      const stats = cache.stats()
      return {
        ok: downloaded.images.length > 0,
        images: downloaded.images,
        pages: collected.pages,
        skipped: downloaded.skipped.length + collected.failures.length,
        cacheBytes: stats.bytes,
      }
    },
  }

  const stickerTool = {
    name: 'qq_sticker_list',
    description: STICKER_DESCRIPTION,
    parameters: {
      type: 'object',
      properties: {
        botId: { type: 'string', description: 'Configured bot id; defaults to the current workspace bot.' },
        query: { type: 'string', description: 'Optional keywords matched against the sticker captions.' },
        limit: { type: 'integer', description: 'How many stickers to return (1-10, default 5).' },
      },
      additionalProperties: false,
    },
    output: {
      schema: {
        type: 'object',
        properties: {
          ok: { type: 'boolean' },
          stickers: {
            type: 'array',
            items: {
              type: 'object',
              properties: {
                path: { type: 'string' },
                hash: { type: 'string' },
                count: { type: 'integer' },
                labels: { type: 'array', items: { type: 'string' } },
                lastSeenAt: { type: 'string' },
              },
              required: ['path', 'hash'],
              additionalProperties: false,
            },
          },
        },
        required: ['ok', 'stickers'],
        additionalProperties: false,
      },
      render(_args, value) {
        if (value.stickers.length === 0) return [{ type: 'text', text: 'No reusable sticker matched.' }]
        return [{ type: 'text', text: `Found ${value.stickers.length} sticker(s):\n`
          + value.stickers.map(item => `- ${item.path} (${item.count}×, ${item.labels.join(' / ') || '无标签'})`).join('\n') }]
      },
    },
    async execute(args, exec) {
      const cwdBot = botIdFromWorkspace(sessionCwd(exec?.agent?.session), runtime.workspaceRoot)
      const botId = args.botId ?? cwdBot
      const library = runtime.stickersFor(botId)
      if (!library) throw new Error('表情包库未启用')
      const limit = Math.min(10, Math.max(1, Number(args.limit) || 5))
      const stickers = library.search(args.query, limit)
      return { ok: stickers.length > 0, stickers }
    },
  }

  const dragonTool = {
    name: 'qq_dragon_image',
    description: DRAGON_DESCRIPTION,
    parameters: {
      type: 'object',
      properties: {
        text: { type: 'string', description: 'Caption drawn onto the meme.' },
        botId: { type: 'string', description: 'Bot id; defaults to the configured dragon bot.' },
        kind: { type: 'string', enum: ['group', 'c2c'], description: 'Group chat or private chat.' },
        target: { type: 'string', description: 'Group openid or user openid.' },
        replyToMsgId: { type: 'string', description: 'Optional inbound message id for a passive reply.' },
      },
      required: ['text', 'kind', 'target'],
      additionalProperties: false,
    },
    output: {
      schema: {
        type: 'object',
        properties: { ok: { type: 'boolean' }, path: { type: 'string' }, messageId: { type: 'string' } },
        required: ['ok'],
        additionalProperties: false,
      },
      render(_args, value) {
        return [{ type: 'text', text: value.ok ? `龙图已发送 (${value.path})` : '龙图未发送' }]
      },
    },
    async execute(args, exec) {
      const dragon = config?.dragon ?? {}
      const scope = { workspaceRoot: runtime.workspaceRoot, botId: dragon.botId }
      const cwd = sessionCwd(exec?.agent?.session)
      if (!dragon.enabled) throw new Error('qq_dragon_image 未启用')
      if (!isDragonWorkspace(cwd, scope)) {
        throw new Error('qq_dragon_image 只在 dragon.botId 指定的工作区可用；当前会话不能生成龙图')
      }
      if (!runtime.hasBot(dragon.botId)) {
        throw new Error(`qq_dragon_image 需要 dragon.botId="${dragon.botId}" 在线；当前没有连接`)
      }
      const outDir = join(runtime.workspaceRoot, dragon.botId, 'tmp', 'dragon')
      const rendered = await renderDragon({ text: args.text, config: dragon, outDir, signal: exec?.signal })
      const result = await runtime.sendImage({
        botId: args.botId ?? dragon.botId,
        kind: args.kind,
        target: args.target,
        path: rendered.path,
        msgId: args.replyToMsgId,
      })
      return { ok: true, path: rendered.path, messageId: String(result?.id ?? '') }
    },
  }


const PROFILE_FIELDS = {
  voice: ['声优', 'CV'],
  affiliation: ['所属'],
  birthday: ['生日'],
  age: ['年龄'],
  height: ['身高'],
  weight: ['体重'],
  bloodType: ['血型'],
  constellation: ['星座'],
  birthPlace: ['出生地'],
  hobby: ['兴趣'],
  skill: ['特技'],
  race: ['种族'],
  job: ['职业'],
  attribute: ['属性'],
  hair: ['发色'],
  eyes: ['瞳色'],
}

/** Map the stored Chinese infobox keys onto the tool's stable English names. */
function profileOut(profile) {
  if (!profile) return undefined
  const out = {}
  for (const [key, names] of Object.entries(PROFILE_FIELDS)) {
    const value = names.map(name => profile[name]).find(Boolean)
    if (value) out[key] = String(value).slice(0, 120)
  }
  return Object.keys(out).length > 0 ? out : undefined
}

const profileSchema = {
  type: 'object',
  properties: Object.fromEntries(Object.keys(PROFILE_FIELDS).map(key => [key, { type: 'string' }])),
  additionalProperties: false,
}

  const BANGUMI_ROLE = { 任意: 'any', 主角: '主角', 配角: '配角', 客串: '客串' }
  const bangumiConfig = config?.bangumi ?? {}
  const bangumiClients = new Map()

  function bangumiFor(botId) {
    if (bangumiConfig.enabled !== true) throw new Error('Bangumi 扩展未启用（config.bangumi.enabled）')
    const cached = bangumiClients.get(botId)
    if (cached) return cached
    const dbPath = resolve(bangumiConfig.db || join(runtime.stateDir, 'bangumi.db'))
    if (!existsSync(dbPath)) throw new Error(`Bangumi 数据库不存在：${dbPath}（先跑 scripts/bangumi-import.mjs）`)
    const client = new Bangumi({
      dbPath,
      mirrors: bangumiConfig.mirrors,
      timeoutMs: bangumiConfig.timeoutMs,
      imageCacheDays: bangumiConfig.imageCacheDays,
      imageCachePath: join(runtime.stateDir, 'bangumi-images.json'),
      imageCache: runtime.imageCache(botId),
      logger,
    })
    bangumiClients.set(botId, client)
    return client
  }

  const bangumiRandomTool = {
    name: 'qq_bangumi_random',
    description: [
      'Draw one random anime character from the local Bangumi Archive index (no network needed for the draw).',
      'role picks 主角/配角/客串 (default 任意); gender picks 男/女/无; year is a 4-digit release year;',
      'score is a comparison like ">=8", ">7.5", "=8.0" (bare number means at least); minScore is the old',
      'shortcut for score >= N. tags is a list of fuzzy words matched against voice actor names and',
      'character attributes (属性/种族/职业/星座/兴趣/特技/发色…), e.g. ["长发","花泽香菜"].',
      'Returns the character name, source anime, score/rank and a one-paragraph summary, plus a downloaded',
      'cover image path inside the bot workspace (send it with qq_send_image). NSFW records are excluded',
      'on import and again at query time, and a cover is dropped when the API marks the record NSFW.',
      'Send a short intro yourself: name, source, score, one sentence. Do not paste the whole summary.',
    ].join(' '),
    parameters: {
      type: 'object',
      properties: {
        botId: { type: 'string', description: 'Configured bot id; omit for the workspace bot.' },
        role: { type: 'string', enum: ['任意', '主角', '配角', '客串'], description: 'Character role in the source work.' },
        kind: { type: 'string', enum: ['动漫', '漫画', '小说', '游戏', 'acgn'], description: 'Source category; default 动漫 (anime only), acgn = all four.' },
        gender: { type: 'string', enum: ['男', '女', '无'], description: 'Character gender as stored in the wiki.' },
        year: { type: 'integer', description: '4-digit release year of the source anime.' },
        score: { type: 'string', description: 'Score comparison, e.g. ">=8", ">7.5", "=8.0"; bare number means at least.' },
        minScore: { type: 'number', description: 'Shortcut for score >= this (0-10); default 0.' },
        tags: {
          type: 'array',
          items: { type: 'string' },
          description: 'Fuzzy tag words, e.g. ["长发","花泽香菜"]; every word must match.',
        },
      },
      additionalProperties: false,
    },
    output: {
      schema: {
        type: 'object',
        properties: {
          ok: { type: 'boolean' },
          character: {
            type: 'object',
            properties: {
              id: { type: 'integer' },
              name: { type: 'string' },
              cnName: { type: 'string' },
              summary: { type: 'string' },
              collects: { type: 'integer' },
            },
            required: ['id', 'name'],
            additionalProperties: false,
          },
          subject: {
            type: 'object',
            properties: {
              id: { type: 'integer' },
              name: { type: 'string' },
              nameCn: { type: 'string' },
              score: { type: 'number' },
              rank: { type: 'integer' },
              roleType: { type: 'integer' },
            },
            required: ['id', 'name'],
            additionalProperties: false,
          },
          imagePath: { type: 'string' },
          imageUrl: { type: 'string' },
          pageUrl: { type: 'string' },
          profile: profileSchema,
          note: { type: 'string' },
        },
        required: ['ok', 'character', 'subject'],
        additionalProperties: false,
      },
      render(_args, value) {
        if (!value.ok) return [{ type: 'text', text: '没有抽到符合条件的角色' }]
        const lines = [
          `${value.character.name}${value.character.cnName ? `（${value.character.cnName}）` : ''}`,
          `出自《${value.subject.nameCn || value.subject.name}》${value.subject.score ? ` · 评分 ${value.subject.score}` : ''}${value.subject.rank ? ` · 排名 ${value.subject.rank}` : ''}${value.profile?.voice ? ` · 声优 ${value.profile.voice}` : ''}`,
          value.character.summary ? value.character.summary.slice(0, 160) : '',
          value.imagePath ? `图片：${value.imagePath}` : (value.note || '暂无图片'),
        ].filter(Boolean)
        return [{ type: 'text', text: lines.join('\n') }]
      },
    },
    async execute(args, exec) {
      const cwdBot = botIdFromWorkspace(sessionCwd(exec?.agent?.session), runtime.workspaceRoot)
      if (!cwdBot) throw new Error('qq_bangumi_random 只能由 QQ 工作区内的会话调用')
      const botId = args.botId ?? cwdBot
      if (botId !== cwdBot) throw new Error(`qq_bangumi_random 只能使用当前工作区的 bot（${cwdBot}）`)
      const client = bangumiFor(botId)
      let score
      const scoreMatch = /^\s*(>=|<=|==|>|<|=)?\s*(\d+(?:\.\d+)?)\s*$/.exec(String(args.score ?? ''))
      if (scoreMatch) {
        const value = Number(scoreMatch[2])
        if (value >= 0 && value <= 10) score = { op: scoreMatch[1] === '==' ? '=' : (scoreMatch[1] || '>='), value }
      }
      const picked = client.random({
        role: BANGUMI_ROLE[args.role] ?? 'any',
        kind: args.kind || '动漫',
        gender: args.gender,
        year: args.year,
        score,
        minScore: args.minScore,
        tags: Array.isArray(args.tags) ? args.tags.slice(0, 4) : [],
        tagThreshold: bangumiConfig.tagSimilarity,
      })
      if (picked?.missingTags?.length) {
        return {
          ok: false,
          character: { id: 0, name: '' },
          subject: { id: 0, name: '' },
          note: `没有找到这些标签：${picked.missingTags.join('、')}`,
        }
      }
      if (!picked) {
        return { ok: false, character: { id: 0, name: '' }, subject: { id: 0, name: '' }, note: '没有符合条件的角色' }
      }
      const detail = client.character(picked.character.id)
      const output = {
        ok: true,
        character: picked.character,
        subject: picked.subject,
        pageUrl: `https://bgm.tv/character/${picked.character.id}`,
      }
      const profile = profileOut(detail?.profile)
      if (profile) output.profile = profile
      try {
        const image = await client.characterImage(picked.character.id)
        if (image?.path) output.imagePath = image.path
        if (image?.url) output.imageUrl = image.url
      } catch (error) {
        if (error instanceof BangumiNsfwError) {
          output.note = '这张角色图被标记为 NSFW，已跳过'
        } else {
          output.note = error instanceof BangumiOfflineError ? '镜像暂时不可达，先发文字' : `取图失败：${error.message}`
        }
      }
      return output
    },
  }


  const bangumiCharacterTool = {
    name: 'qq_bangumi_character',
    description: [
      'Look up one character by Bangumi character id: name, summary, gender, voice actor, height,',
      'birthday, affiliation and other infobox fields, plus the anime/manga/game works they appear in',
      'and a downloaded cover image path. Use after qq_bangumi_search to answer questions about a',
      'specific character. NSFW records are excluded.',
    ].join(' '),
    parameters: {
      type: 'object',
      properties: {
        botId: { type: 'string', description: 'Configured bot id; omit for the workspace bot.' },
        id: { type: 'integer', description: 'Bangumi character id (from qq_bangumi_search).' },
      },
      required: ['id'],
      additionalProperties: false,
    },
    output: {
      schema: {
        type: 'object',
        properties: {
          ok: { type: 'boolean' },
          character: {
            type: 'object',
            properties: {
              id: { type: 'integer' },
              name: { type: 'string' },
              cnName: { type: 'string' },
              gender: { type: 'string' },
              summary: { type: 'string' },
              collects: { type: 'integer' },
            },
            required: ['id', 'name'],
            additionalProperties: false,
          },
          profile: profileSchema,
          subjects: {
            type: 'array',
            items: {
              type: 'object',
              properties: {
                id: { type: 'integer' },
                name: { type: 'string' },
                nameCn: { type: 'string' },
                roleType: { type: 'integer' },
              },
              required: ['id', 'name'],
              additionalProperties: false,
            },
          },
          imagePath: { type: 'string' },
          note: { type: 'string' },
        },
        required: ['ok', 'character'],
        additionalProperties: false,
      },
      render(_args, value) {
        if (!value.ok) return [{ type: 'text', text: '没有找到这个角色' }]
        const c = value.character
        const lines = [
          `${c.name}${c.cnName ? `（${c.cnName}）` : ''}`,
          [value.profile?.voice ? `声优 ${value.profile.voice}` : '', value.profile?.height || '', value.profile?.birthday || ''].filter(Boolean).join(' · '),
          c.summary ? c.summary.slice(0, 180) : '',
          value.subjects?.length ? `登场：${value.subjects.slice(0, 5).map(s => s.nameCn || s.name).join('、')}` : '',
        ].filter(Boolean)
        return [{ type: 'text', text: lines.join('\n') }]
      },
    },
    async execute(args, exec) {
      const cwdBot = botIdFromWorkspace(sessionCwd(exec?.agent?.session), runtime.workspaceRoot)
      if (!cwdBot) throw new Error('qq_bangumi_character 只能由 QQ 工作区内的会话调用')
      const client = bangumiFor(cwdBot)
      const row = client.character(args.id)
      if (!row) return { ok: false, character: { id: Number(args.id), name: '' } }
      const output = {
        ok: true,
        character: {
          id: row.id,
          name: row.name,
          cnName: row.cn_name || '',
          gender: row.gender || '',
          summary: row.summary || '',
          collects: row.collects ?? 0,
        },
        subjects: client.subjectsOf(row.id, 8).map(item => ({
          id: item.id,
          name: item.name,
          nameCn: item.name_cn || '',
          roleType: item.role_type ?? 0,
        })),
      }
      const profile = profileOut(row.profile)
      if (profile) output.profile = profile
      try {
        const image = await client.characterImage(row.id)
        if (image?.path) output.imagePath = image.path
      } catch (error) {
        output.note = error instanceof BangumiOfflineError ? '镜像暂时不可达，封面跳过' : `取封面失败：${error.message}`
      }
      return output
    },
  }

  const bangumiSearchTool = {
    name: 'qq_bangumi_search',
    description: [
      'Search the local Bangumi index by name: kind="character" searches character names/aliases,',
      'kind="subject" searches anime titles. Returns up to `limit` candidates with ids and scores,',
      'so a follow-up qq_bangumi_subject can fetch details. NSFW titles are not in the index.',
    ].join(' '),
    parameters: {
      type: 'object',
      properties: {
        botId: { type: 'string', description: 'Configured bot id; omit for the workspace bot.' },
        kind: { type: 'string', enum: ['character', 'subject'], description: 'What to search.' },
        keywords: { type: 'string', description: 'Name or part of it, Chinese or Japanese.' },
        limit: { type: 'integer', description: 'Max results, 1-10 (default 5).' },
      },
      required: ['kind', 'keywords'],
      additionalProperties: false,
    },
    output: {
      schema: {
        type: 'object',
        properties: {
          ok: { type: 'boolean' },
          kind: { type: 'string' },
          items: {
            type: 'array',
            items: {
              type: 'object',
              properties: {
                id: { type: 'integer' },
                name: { type: 'string' },
                cnName: { type: 'string' },
                score: { type: 'number' },
                rank: { type: 'integer' },
                extra: { type: 'string' },
              },
              required: ['id', 'name'],
              additionalProperties: false,
            },
          },
        },
        required: ['ok', 'kind', 'items'],
        additionalProperties: false,
      },
      render(_args, value) {
        if (!value.items.length) return [{ type: 'text', text: '没有匹配到条目' }]
        return [{ type: 'text', text: value.items
          .map(item => `- ${item.name}${item.cnName ? `（${item.cnName}）` : ''} #${item.id}${item.score ? ` ★${item.score}` : ''}${item.extra ? ` · ${item.extra}` : ''}`)
          .join('\n') }]
      },
    },
    async execute(args, exec) {
      const cwdBot = botIdFromWorkspace(sessionCwd(exec?.agent?.session), runtime.workspaceRoot)
      if (!cwdBot) throw new Error('qq_bangumi_search 只能由 QQ 工作区内的会话调用')
      const client = bangumiFor(cwdBot)
      const limit = Math.min(10, Math.max(1, Number(args.limit) || 5))
      if (args.kind === 'subject') {
        const rows = client.searchSubjects(args.keywords, limit)
        return {
          ok: true,
          kind: 'subject',
          items: rows.map(row => ({
            id: row.id,
            name: row.name,
            cnName: row.name_cn || '',
            score: row.score ?? undefined,
            rank: row.rank ?? undefined,
            extra: `${row.characters ?? 0} 位角色${row.date ? ` · ${row.date}` : ''}`,
          })),
        }
      }
      const rows = client.searchCharacters(args.keywords, limit)
      return {
        ok: true,
        kind: 'character',
        items: rows.map(row => ({
          id: row.id,
          name: row.name,
          cnName: row.cn_name || '',
          extra: `${row.subjects ?? 0} 部作品`,
        })),
      }
    },
  }

  const bangumiSubjectTool = {
    name: 'qq_bangumi_subject',
    description: [
      'Fetch one anime from the local index by subject id: original/Chinese title, score, rank, air date,',
      'tags and summary, plus the first 10 characters (with role type) and a downloaded cover image path.',
      'Use after qq_bangumi_search to answer "这部番怎么样".',
    ].join(' '),
    parameters: {
      type: 'object',
      properties: {
        botId: { type: 'string', description: 'Configured bot id; omit for the workspace bot.' },
        id: { type: 'integer', description: 'Bangumi subject id (from qq_bangumi_search).' },
      },
      required: ['id'],
      additionalProperties: false,
    },
    output: {
      schema: {
        type: 'object',
        properties: {
          ok: { type: 'boolean' },
          subject: {
            type: 'object',
            properties: {
              id: { type: 'integer' },
              name: { type: 'string' },
              nameCn: { type: 'string' },
              score: { type: 'number' },
              rank: { type: 'integer' },
              date: { type: 'string' },
              tags: { type: 'array', items: { type: 'string' } },
              summary: { type: 'string' },
            },
            required: ['id', 'name'],
            additionalProperties: false,
          },
          characters: {
            type: 'array',
            items: {
              type: 'object',
              properties: {
                id: { type: 'integer' },
                name: { type: 'string' },
                cnName: { type: 'string' },
                roleType: { type: 'integer' },
              },
              required: ['id', 'name'],
              additionalProperties: false,
            },
          },
          imagePath: { type: 'string' },
          note: { type: 'string' },
        },
        required: ['ok', 'subject'],
        additionalProperties: false,
      },
      render(_args, value) {
        if (!value.ok) return [{ type: 'text', text: '没有找到这个条目' }]
        const s = value.subject
        const lines = [
          `${s.nameCn || s.name}${s.nameCn && s.nameCn !== s.name ? `（${s.name}）` : ''}`,
          [s.score ? `评分 ${s.score}` : '', s.rank ? `排名 ${s.rank}` : '', s.date || ''].filter(Boolean).join(' · '),
          s.tags?.length ? `标签：${s.tags.join(' / ')}` : '',
          s.summary ? s.summary.slice(0, 200) : '',
          value.characters?.length ? `角色：${value.characters.slice(0, 6).map(c => c.cnName || c.name).join('、')}` : '',
        ].filter(Boolean)
        return [{ type: 'text', text: lines.join('\n') }]
      },
    },
    async execute(args, exec) {
      const cwdBot = botIdFromWorkspace(sessionCwd(exec?.agent?.session), runtime.workspaceRoot)
      if (!cwdBot) throw new Error('qq_bangumi_subject 只能由 QQ 工作区内的会话调用')
      const client = bangumiFor(cwdBot)
      const row = client.subject(args.id)
      if (!row) return { ok: false, subject: { id: Number(args.id), name: '' } }
      let tags = []
      try { tags = JSON.parse(row.tags ?? '[]') } catch { tags = [] }
      const output = {
        ok: true,
        subject: {
          id: row.id,
          name: row.name,
          nameCn: row.name_cn || '',
          score: row.score ?? undefined,
          rank: row.rank ?? undefined,
          date: row.date || '',
          tags,
          summary: row.summary || '',
        },
        characters: client.charactersOf(row.id, 10).map(item => ({
          id: item.id,
          name: item.name,
          cnName: item.cn_name || '',
          roleType: item.role_type,
        })),
      }
      try {
        const image = await client.subjectImage(row.id)
        if (image?.path) output.imagePath = image.path
      } catch (error) {
        output.note = error instanceof BangumiOfflineError ? '镜像暂时不可达，封面跳过' : `取封面失败：${error.message}`
      }
      return output
    },
  }

  const kaomojiTool = {
    name: 'qq_kaomoji',
    description: KAOMOJI_DESCRIPTION,
    parameters: kaomojiParameters,
    output: kaomojiOutput,
    async execute(args) {
      return pickKaomoji(args)
    },
  }

  const aigengtuTool = {
    name: 'qq_aigengtu',
    description: AIGENGTU_DESCRIPTION,
    parameters: aigengtuParameters,
    output: aigengtuOutput,
    async execute(args, exec) {
      const cwdBot = botIdFromWorkspace(sessionCwd(exec?.agent?.session), runtime.workspaceRoot)
      const botId = args.botId || cwdBot
      if (args.id) {
        const item = aigengtu.get(args.id)
        const path = materializeAigengtu(item, botId)
        return {
          mode: 'item',
          id: item.id,
          caption: item.caption,
          story: item.story,
          typeLabel: item.typeLabel,
          tones: item.tones.map(tone => tone.label),
          quote: item.quote,
          width: item.width,
          height: item.height,
          path,
          source: item.source,
        }
      }
      if (!args.tone) throw new Error('qq_aigengtu 需要 tone，或传 id 获取某张图')
      const result = aigengtu.search({
        tone: args.tone,
        count: args.count ?? 10,
        type: args.type,
        exclude: args.exclude,
      })
      const candidates = result.candidates.map(item => ({ ...item, tones: item.tones.map(tone => tone.label) }))
      if (args.withPaths) {
        for (const candidate of candidates) {
          try {
            candidate.path = materializeAigengtu(aigengtu.get(candidate.id), botId)
          } catch {
            // A missing image should not lose the caption candidates.
          }
        }
      }
      return {
        mode: 'search',
        tone: result.tone,
        label: result.label,
        total: result.total,
        candidates,
      }
    },
  }

  const registered = [sendTool, listTool, searchTool, voiceTool, imageTool, imageLinkTool, cardTool, findTool, stickerTool, syncTool]
  if (config?.kaomoji?.enabled !== false) registered.splice(registered.length - 1, 0, kaomojiTool)
  if (aigengtu?.available) registered.splice(registered.length - 1, 0, aigengtuTool)
  if (config?.bangumi?.enabled) registered.splice(registered.length - 1, 0, bangumiRandomTool, bangumiSearchTool, bangumiSubjectTool, bangumiCharacterTool)
  if (config?.dragon?.enabled) registered.splice(registered.length - 1, 0, dragonTool)

  for (const tool of registered) {
    const execute = tool.execute.bind(tool)
    tool.execute = async (args, exec) => {
      try {
        const cwdBot = botIdFromWorkspace(sessionCwd(exec?.agent?.session), runtime.workspaceRoot)
        if (cwdBot) assertToolEnabled({ workspaceRoot: runtime.workspaceRoot, botId: cwdBot, toolName: tool.name })
        return await execute(args, exec)
      } catch (error) {
        logger.error(`[dsh-qq] tool ${tool.name} failed: ${error?.message || error}`)
        throw error
      }
    }
    ctx.effect(() => {
      const dispose = tools.register(tool)
      return () => dispose()
    }, `dsh-qq.tool(${tool.name})`)
  }

  logger.info(`[dsh-qq] registered tools ${registered.map(tool => tool.name).join(', ')}`)
}
