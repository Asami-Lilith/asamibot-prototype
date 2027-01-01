/**
 * Read-only QQ arcade preview tool for DSH.
 *
 * Runs the fixed `arcade-preview` subcommand of the local lilith-bot binary
 * without a shell, passes one query on stdin, and admits generated PNG bytes
 * through the DSH attachment service for native image rendering.
 *
 * @module dsh-qq/arcade
 */

import { spawn } from 'node:child_process'
import { accessSync, constants, statSync } from 'node:fs'
import { homedir } from 'node:os'
import { dirname, isAbsolute, join } from 'node:path'
import { TextDecoder } from 'node:util'

import { botIdFromWorkspace, sessionCwd } from '../media/dragon.js'
import { assertToolEnabled } from './workspace-tools.js'

export const ARCADE_TOOL_NAME = 'qq_arcade'
export const ARCADE_SUBCOMMAND = 'arcade-preview'
export const ARCADE_TIMEOUT_MS = 5_000
export const ARCADE_MAX_CONCURRENCY = 2
export const ARCADE_MAX_STDOUT_BYTES = Math.floor(1.5 * 1024 * 1024)

const MAX_QUERY_BYTES = 2048
const MAX_PNG_BYTES = 1 << 20
const PNG_SIGNATURE = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])
const MINIMAL_ENV = Object.freeze({
  PATH: '/usr/bin:/bin',
  LANG: 'C',
  LC_ALL: 'C',
})

const ERROR_UNAVAILABLE = '游乐场演练暂时不可用，请稍后重试。'
const ERROR_TIMEOUT = '游乐场演练超时，请稍后重试。'
const ERROR_CANCELLED = '游乐场演练已取消。'
const ERROR_ARGS = 'qq_arcade 只接受一个 query 字符串字段。'
const ERROR_QUERY = 'query 必须是以 # 开头且不含控制字符的只读玩家指令。'
const ERROR_RESULT = '游乐场演练返回结果无效。'
const ERROR_HARBOR_READONLY = '雾港只读查询仅支持无参数、档案、教学、地图、身份卡、回顾、帮助，以及别名 #身份卡、#雾港地图、#继续；写入指令由玩家在正式会话亲自发送。'
const ERROR_NIGHT_READONLY = '雾港夜班只读查询仅支持 #跑团 无参、#团况、#跑团 状态、#跑团 教学、#跑团 帮助、#跑团 战报；开团 灯师|潜客|信使、加入 灯师|潜客|信使、出发、1/2、助阵、催场、离队、收团由玩家在正式会话亲自发送。'

const ARCADE_DESCRIPTION = [
  '独立模拟的只读 QQ 游乐场演练工具。',
  '它只运行固定本地子命令 arcade-preview，通过 stdin 提交一个以 # 开头的玩家指令，返回演练文本和可选的原生图片附件。',
  '它不访问 QQ 群聊或真实存档、不发送 QQ 消息、不写文件；当前结果仅用于排练，实际游戏行动请让玩家在正式聊天里发送对应 # 指令确认。',
  '雾港是其中的只读模块，身份只来自当前原始触发消息，参数不允许玩家、角色、群或身份覆盖字段；入港、启程、1、2、扎营、返航、接力、修灯、设置等写入指令会被拒绝，不代玩家操作。',
  '雾港夜班（模块 night）支持只读的 #团况、#跑团、#跑团 状态、#跑团 教学、#跑团 帮助、#跑团 战报；开团 灯师|潜客|信使、加入 灯师|潜客|信使、出发、1、2、助阵、催场、离队、收团等写指令会被拒绝，由群成员亲自操作，模型只作 GM 讲述与复盘。',
  '参数只接受 query，拒绝任何额外字段。',
].join('')

const ARCADE_PARAMETERS = {
  type: 'object',
  properties: {
    query: {
      type: 'string',
      description: [
        '以 # 开头的只读中文玩家查询，例如 #游乐场、#游戏帮助 星图、#街报、',
        '#末班车 状态、#末班车 试跑 123、#冰箱 番茄 鸡蛋、#星图、#像素岛、#街景、#鱼缸、#鱼谱。',
        '雾港只读示例：#雾港、#继续、#雾港 教学、#雾港 档案、#雾港 地图、#雾港 身份卡、#身份卡、#雾港地图。',
        '雾港夜班只读示例：#团况、#跑团、#跑团 状态、#跑团 教学、#跑团 帮助、#跑团 战报。',
        '写实局或发车等游戏操作会被拒绝。',
      ].join(''),
    },
  },
  required: ['query'],
  additionalProperties: false,
}

const DIMENSIONS_SCHEMA = {
  type: 'object',
  properties: {
    width: { type: 'integer' },
    height: { type: 'integer' },
  },
  required: ['width', 'height'],
  additionalProperties: false,
}

const ARCADE_OUTPUT = {
  schema: {
    type: 'object',
    properties: {
      text: { type: 'string' },
      image: {
        type: 'object',
        properties: {
          attachmentId: { type: 'string' },
          mediaType: { type: 'string', enum: ['image/png'] },
          bytes: { type: 'integer' },
          width: { type: 'integer' },
          height: { type: 'integer' },
          name: { type: 'string' },
          coordinateSpace: DIMENSIONS_SCHEMA,
          originalDimensions: DIMENSIONS_SCHEMA,
        },
        required: ['attachmentId', 'mediaType', 'bytes', 'width', 'height'],
        additionalProperties: false,
      },
    },
    required: ['text'],
    additionalProperties: false,
  },
  render(_args, value) {
    const blocks = [{ type: 'text', text: value.text }]
    if (value.image) blocks.push({ type: 'image', attachment: value.image })
    return blocks
  },
}

function plainRecord(value) {
  if (typeof value !== 'object' || value === null || Array.isArray(value)) return false
  const prototype = Object.getPrototypeOf(value)
  return prototype === Object.prototype || prototype === null
}

function safePositiveInteger(value) {
  return Number.isSafeInteger(value) && value > 0
}

function copyDimensions(value) {
  if (!plainRecord(value)) return undefined
  if (!safePositiveInteger(value.width) || !safePositiveInteger(value.height)) return undefined
  return { width: value.width, height: value.height }
}

function copyAttachmentRef(value) {
  if (!plainRecord(value)
    || typeof value.attachmentId !== 'string' || value.attachmentId.length === 0
    || value.mediaType !== 'image/png'
    || !safePositiveInteger(value.bytes)
    || !safePositiveInteger(value.width)
    || !safePositiveInteger(value.height)) {
    return undefined
  }
  const ref = {
    attachmentId: value.attachmentId,
    mediaType: value.mediaType,
    bytes: value.bytes,
    width: value.width,
    height: value.height,
  }
  if (typeof value.name === 'string' && value.name.length > 0
    && !value.name.includes('/') && !value.name.includes('\\')) {
    ref.name = value.name
  }
  const coordinateSpace = copyDimensions(value.coordinateSpace)
  if (coordinateSpace) ref.coordinateSpace = coordinateSpace
  const originalDimensions = copyDimensions(value.originalDimensions)
  if (originalDimensions) ref.originalDimensions = originalDimensions
  return ref
}

function validateQuery(args) {
  if (!plainRecord(args)) throw new Error(ERROR_ARGS)
  const keys = Object.keys(args)
  if (keys.length !== 1 || keys[0] !== 'query' || typeof args.query !== 'string') {
    throw new Error(ERROR_ARGS)
  }
  const query = args.query
  if (query.length < 2 || !query.startsWith('#') || query.trim().length < 2
    || /[\p{Cc}]/u.test(query) || Buffer.byteLength(query, 'utf8') > MAX_QUERY_BYTES) {
    throw new Error(ERROR_QUERY)
  }
  return query
}

function assertHarborReadOnly(query) {
  const fields = query.trim().replace(/^#/, '').split(/\s+/u)
  const command = fields[0] ?? ''
  const rest = fields.slice(1).join(' ')
  let isHarbor = false
  let allowed = false
  if (command === '雾港') {
    isHarbor = true
    allowed = ['', '档案', '教学', '地图', '身份卡', '回顾', '帮助'].includes(rest)
  } else if (command === '雾港地图' || command === '身份卡' || command === '继续') {
    isHarbor = true
    allowed = rest === ''
  }
  if (isHarbor && !allowed) throw new Error(ERROR_HARBOR_READONLY)
}

function assertNightReadOnly(query) {
  const fields = query.trim().replace(/^#/, '').split(/\s+/u)
  const command = fields[0] ?? ''
  const rest = fields.slice(1).join(' ')
  let isNight = false
  let allowed = false
  if (command === '团况') {
    isNight = true
    allowed = rest === ''
  } else if (command === '跑团') {
    isNight = true
    allowed = ['', '状态', '教学', '帮助', '战报'].includes(rest)
  }
  if (isNight && !allowed) throw new Error(ERROR_NIGHT_READONLY)
}

/**
 * Resolve the fixed local lilith-bot executable. Relative env paths are ignored
 * and fall back to the per-user default; a missing/non-executable file yields
 * undefined so the tool is not registered.
 */
export function resolveLilithBotBin({ env = process.env, home = homedir() } = {}) {
  const configured = typeof env?.LILITH_BOT_BIN === 'string' ? env.LILITH_BOT_BIN.trim() : ''
  const candidate = configured && isAbsolute(configured)
    ? configured
    : join(home, 'lilith-bot', 'lilith-bot')
  if (!isAbsolute(candidate)) return undefined
  try {
    if (!statSync(candidate).isFile()) return undefined
    accessSync(candidate, constants.X_OK)
    return candidate
  } catch {
    return undefined
  }
}

export function createLimiter(maxConcurrency) {
  let active = 0
  const queue = []

  function pump() {
    while (active < maxConcurrency && queue.length > 0) {
      const waiter = queue.shift()
      if (waiter.signal) waiter.signal.removeEventListener('abort', waiter.onAbort)
      if (waiter.signal?.aborted) {
        waiter.reject(new Error(ERROR_CANCELLED))
        continue
      }
      active += 1
      waiter.resolve(() => {
        active -= 1
        pump()
      })
    }
  }

  return {
    acquire(signal) {
      if (signal?.aborted) return Promise.reject(new Error(ERROR_CANCELLED))
      return new Promise((resolve, reject) => {
        const waiter = { resolve, reject, signal }
        waiter.onAbort = () => {
          const index = queue.indexOf(waiter)
          if (index >= 0) queue.splice(index, 1)
          waiter.signal?.removeEventListener('abort', waiter.onAbort)
          reject(new Error(ERROR_CANCELLED))
        }
        queue.push(waiter)
        signal?.addEventListener('abort', waiter.onAbort, { once: true })
        pump()
      })
    },
  }
}

function runPreviewProcess(bin, query, signal, { timeoutMs, maxStdoutBytes, spawnImpl }) {
  return new Promise((resolve, reject) => {
    if (signal?.aborted) {
      reject(new Error(ERROR_CANCELLED))
      return
    }

    let child
    try {
      child = spawnImpl(bin, [ARCADE_SUBCOMMAND], {
        cwd: dirname(bin),
        env: { ...MINIMAL_ENV },
        shell: false,
        stdio: ['pipe', 'pipe', 'pipe'],
        windowsHide: true,
      })
    } catch {
      reject(new Error(ERROR_UNAVAILABLE))
      return
    }

    let stdoutChunks = []
    let stdoutBytes = 0
    let failure
    let finished = false
    let timer

    const cleanup = () => {
      if (timer) clearTimeout(timer)
      timer = undefined
      signal?.removeEventListener('abort', onAbort)
    }

    const fail = error => {
      if (failure || finished) return
      failure = error
      cleanup()
      try { child.kill('SIGKILL') } catch {}
      if (child.pid == null) {
        finished = true
        reject(error)
      }
    }

    const onAbort = () => fail(new Error(ERROR_CANCELLED))
    signal?.addEventListener('abort', onAbort, { once: true })
    timer = setTimeout(() => fail(new Error(ERROR_TIMEOUT)), timeoutMs)

    child.once('error', () => {
      if (finished) return
      finished = true
      cleanup()
      reject(new Error(ERROR_UNAVAILABLE))
    })

    child.once('close', (code, exitSignal) => {
      if (finished) return
      finished = true
      cleanup()
      if (failure) {
        reject(failure)
      } else if (code !== 0 || exitSignal) {
        reject(new Error(ERROR_UNAVAILABLE))
      } else {
        resolve(Buffer.concat(stdoutChunks))
      }
    })

    child.stdout?.on('data', chunk => {
      if (failure || finished) return
      const bytes = Buffer.isBuffer(chunk) ? chunk : Buffer.from(chunk)
      stdoutBytes += bytes.length
      if (stdoutBytes > maxStdoutBytes) {
        fail(new Error(ERROR_RESULT))
        return
      }
      stdoutChunks.push(bytes)
    })
    child.stderr?.on('data', () => {})
    child.stdin?.on('error', () => {})

    try {
      child.stdin?.end(JSON.stringify({ query }), 'utf8')
    } catch {
      fail(new Error(ERROR_UNAVAILABLE))
    }
  })
}

function decodeBase64Png(value) {
  if (typeof value !== 'string' || value.length === 0 || value.length % 4 !== 0) {
    throw new Error(ERROR_RESULT)
  }
  if (!/^(?:[A-Za-z0-9+/]{4})*(?:[A-Za-z0-9+/]{2}==|[A-Za-z0-9+/]{3}=)?$/.test(value)) {
    throw new Error(ERROR_RESULT)
  }
  const data = Buffer.from(value, 'base64')
  if (data.toString('base64') !== value || data.length > MAX_PNG_BYTES) {
    throw new Error(ERROR_RESULT)
  }
  if (data.length < 24 || !data.subarray(0, 8).equals(PNG_SIGNATURE)
    || data.readUInt32BE(8) !== 13 || data.toString('ascii', 12, 16) !== 'IHDR') {
    throw new Error(ERROR_RESULT)
  }
  const width = data.readUInt32BE(16)
  const height = data.readUInt32BE(20)
  if (width === 0 || height === 0) throw new Error(ERROR_RESULT)
  return { data, width, height }
}

function parsePreviewOutput(stdout) {
  let decoded
  try {
    decoded = new TextDecoder('utf-8', { fatal: true }).decode(stdout)
  } catch {
    throw new Error(ERROR_RESULT)
  }
  let value
  try {
    value = JSON.parse(decoded)
  } catch {
    throw new Error(ERROR_RESULT)
  }
  if (!plainRecord(value) || Object.keys(value).some(key => key !== 'text' && key !== 'png')
    || typeof value.text !== 'string' || value.text.trim().length === 0) {
    throw new Error(ERROR_RESULT)
  }
  const png = Object.hasOwn(value, 'png') ? decodeBase64Png(value.png) : undefined
  return { text: value.text.trim(), png }
}

async function admitImage(ctx, png, logger) {
  let attachments
  try {
    attachments = ctx?.get?.('attachments')
    if (!attachments || typeof attachments.saveImage !== 'function') return undefined
    const ref = await attachments.saveImage({
      data: png.data,
      mediaType: 'image/png',
      name: 'qq-arcade.png',
    })
    return copyAttachmentRef(ref)
  } catch {
    logger?.warn?.('[dsh-qq] qq_arcade image attachment unavailable')
    return undefined
  }
}

function imageText(text, png, image) {
  if (!png) return text
  if (image) return text
  const detail = `已生成 PNG 图片（${png.width}×${png.height}，${png.data.length} 字节）`
  return `${text}\n（${detail}，但当前无法通过 DSH 附件服务原生展示；请在附件服务可用时重试，或把该 # 指令发给正式机器人查看。）`
}

/**
 * Register the independent read-only `qq_arcade` tool.
 *
 * @param {object} ctx - DSH plugin context.
 * @param {{ workspaceRoot?: string, canonicalBotId?: (id: string) => string } | undefined} runtime
 * @param {{ info?: Function, warn?: Function, error?: Function } | undefined} logger
 * @param {object} [options] - test-only timing/process overrides.
 * @returns {boolean} whether the tool was registered.
 */
export function registerArcade(ctx, runtime, logger, options = {}) {
  const tools = ctx?.get?.('tools') ?? ctx?.tools
  if (!tools || typeof tools.register !== 'function') {
    logger?.warn?.('[dsh-qq] ctx.tools is unavailable; qq_arcade not registered')
    return false
  }

  const bin = resolveLilithBotBin({
    env: options.env ?? process.env,
    home: options.home ?? homedir(),
  })
  if (!bin) {
    logger?.warn?.('[dsh-qq] lilith-bot executable unavailable; qq_arcade not registered')
    return false
  }

  const timeoutMs = Number.isFinite(options.timeoutMs) && options.timeoutMs > 0
    ? options.timeoutMs
    : ARCADE_TIMEOUT_MS
  const maxStdoutBytes = Number.isFinite(options.maxStdoutBytes) && options.maxStdoutBytes > 0
    ? options.maxStdoutBytes
    : ARCADE_MAX_STDOUT_BYTES
  const maxConcurrency = Number.isFinite(options.maxConcurrency) && options.maxConcurrency >= 1
    ? Math.floor(options.maxConcurrency)
    : ARCADE_MAX_CONCURRENCY
  const spawnImpl = options.spawnImpl ?? spawn
  const limiter = createLimiter(maxConcurrency)

  const tool = {
    name: ARCADE_TOOL_NAME,
    description: ARCADE_DESCRIPTION,
    parameters: ARCADE_PARAMETERS,
    output: ARCADE_OUTPUT,
    timeoutMs,
    isConcurrencySafe() {
      return true
    },
    async execute(args, exec) {
      if (runtime?.workspaceRoot) {
        const cwdBot = botIdFromWorkspace(sessionCwd(exec?.agent?.session), runtime.workspaceRoot)
        if (cwdBot) {
          const botId = runtime.canonicalBotId?.(cwdBot) || cwdBot
          assertToolEnabled({ workspaceRoot: runtime.workspaceRoot, botId, toolName: ARCADE_TOOL_NAME })
        }
      }

      const query = validateQuery(args)
      assertHarborReadOnly(query)
      assertNightReadOnly(query)
      const signal = exec?.signal
      const release = await limiter.acquire(signal)
      let stdout
      try {
        stdout = await runPreviewProcess(bin, query, signal, {
          timeoutMs,
          maxStdoutBytes,
          spawnImpl,
        })
      } finally {
        release()
      }

      const preview = parsePreviewOutput(stdout)
      const image = preview.png ? await admitImage(ctx, preview.png, logger) : undefined
      return {
        text: imageText(preview.text, preview.png, image),
        ...(image ? { image } : {}),
      }
    },
  }

  ctx.effect(() => {
    const dispose = tools.register(tool)
    return () => {
      if (typeof dispose === 'function') dispose()
    }
  }, `dsh-qq.tool(${ARCADE_TOOL_NAME})`)

  logger?.info?.(`[dsh-qq] registered tool ${ARCADE_TOOL_NAME}`)
  return true
}
