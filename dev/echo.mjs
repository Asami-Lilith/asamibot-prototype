#!/usr/bin/env node
/**
 * Standalone echo runner: connects the configured QQ bots and echoes group /
 * private messages back, without a running DSH Host. This is the first
 * end-to-end check of token, gateway, receive and send.
 *
 * Credentials can come from the env, from `--env FILE`, or from the optional
 * config file. The runner forces mode=echo so it never starts an agent turn.
 *
 * Usage:
 *   node dev/echo.mjs --env ./.env --seconds 60
 *   node dev/echo.mjs --config ~/.dsh/qq/config.json --seconds 60
 *
 * With no --seconds it runs until Ctrl+C.
 */

import { resolve } from 'node:path'

import { QQRuntime } from '../src/chat/runtime.js'
import { bootstrapConfig } from '../src/config/bootstrap.js'
import { loadEnvFile } from '../src/config/env.js'

function parseArgs(argv) {
  const args = {}
  for (let i = 0; i < argv.length; i++) {
    const token = argv[i]
    if (!token.startsWith('--')) continue
    const key = token.slice(2)
    const next = argv[i + 1]
    if (next && !next.startsWith('--')) {
      args[key] = next
      i++
    } else {
      args[key] = true
    }
  }
  return args
}

const args = parseArgs(process.argv.slice(2))
const envFile = args.env ? loadEnvFile(resolve(args.env)) : null
if (envFile) console.log(`[dev] env ${envFile.path}: loaded ${envFile.loaded} value(s)`)

const { path, config, source, error } = bootstrapConfig(args.config ? { configPath: args.config } : {})
if (!config) {
  console.error(`[dev] ${error}`)
  process.exit(1)
}
config.mode = 'echo'

const logger = {
  info: message => console.log(message),
  warn: message => console.warn(message),
  error: message => console.error(message),
  debug: message => process.env.DSH_QQ_DEBUG ? console.log(message) : undefined,
}

const runtime = new QQRuntime({ config, logger })
let stopping = false

async function stop(code = 0) {
  if (stopping) return
  stopping = true
  console.log('[dev] stopping')
  await runtime.stop()
  const chats = runtime.listChats()
  if (chats.length) {
    console.log(`[dev] known chats: ${chats.length}`)
    for (const chat of chats.slice(0, 10)) {
      console.log(`  - ${chat.botId} ${chat.kind} ${chat.chatId} (${chat.messageCount} msgs)`)
    }
  }
  process.exit(code)
}

process.on('SIGINT', () => void stop(0))
process.on('SIGTERM', () => void stop(0))
process.on('uncaughtException', error => {
  console.error(`[dev] uncaught: ${error?.stack || error}`)
  void stop(1)
})
process.on('unhandledRejection', error => {
  console.error(`[dev] unhandled rejection: ${error?.stack || error}`)
})

console.log(`[dev] config ${source === 'env' ? 'environment' : path}`)
console.log(`[dev] workspaceRoot ${runtime.workspaceRoot}`)
console.log(`[dev] stateDir ${runtime.stateDir}`)
console.log(`[dev] mode ${runtime.mode}`)

await runtime.start()
console.log('[dev] started; @ the bot in a QQ group (or send a private message) now')

const seconds = Number(args.seconds)
if (Number.isFinite(seconds) && seconds > 0) {
  setTimeout(() => void stop(0), seconds * 1000)
}
