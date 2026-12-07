#!/usr/bin/env node
/**
 * Idempotent workspace initializer for the dsh-qq channel.
 *
 * Creates, for every configured bot:
 *   <workspaceRoot>/<botId>/.qq-workspace    (project-root marker for AGENTS.md discovery)
 *   <workspaceRoot>/<botId>/AGENTS.md        (workspace-level system prompt)
 *   <workspaceRoot>/<botId>/groups/
 *   <workspaceRoot>/<botId>/users/
 * and, for every chat already recorded in the state index, its
 * CONTEXT.md + directory. It never deletes or rewrites an existing file, so
 * newly joined groups can be added later without clearing history.
 *
 * Config comes from env (QQ_BOT_APP_ID / QQ_BOT_SECRET) or an optional file.
 *
 * Usage:
 *   node scripts/init-workspaces.mjs [--config PATH] [--root PATH] [--dry-run]
 */

import { resolve } from 'node:path'

import { bootstrapConfig } from '../src/config/bootstrap.js'
import { ensureBotWorkspace, ensureChatWorkspace, loadChats } from '../src/chat/workspace.js'

function parseArgs(argv) {
  const args = {}
  for (let i = 0; i < argv.length; i++) {
    if (!argv[i].startsWith('--')) continue
    const key = argv[i].slice(2)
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
const { path, config, source, error, envFile } = bootstrapConfig(args.config ? { configPath: args.config } : {})

if (!config) {
  console.error(`[init] ${error}`)
  process.exit(1)
}

const workspaceRoot = resolve(args.root || config.workspaceRoot)
const stateDir = resolve(config.stateDir)
const dryRun = args['dry-run'] === true

console.log(`[init] config        ${source === 'env' ? 'environment variables' : path}`)
console.log(`[init] env file      ${envFile.skipped ? '(none)' : envFile.path}`)
console.log(`[init] workspaceRoot ${workspaceRoot}`)
console.log(`[init] stateDir      ${stateDir}`)
console.log(`[init] dryRun        ${dryRun}`)

let created = 0
let kept = 0

function report(paths) {
  for (const item of paths) {
    created++
    console.log(`  + ${item}`)
  }
}

for (const bot of config.bots) {
  console.log(`\n[init] bot ${bot.id}`)
  const result = ensureBotWorkspace(workspaceRoot, bot, { dryRun })
  report(result.created)
  kept += Math.max(0, 7 - result.created.length)
}

const chats = Object.values(loadChats(stateDir).chats)
if (chats.length === 0) {
  console.log('\n[init] no recorded chats yet (state index is empty)')
} else {
  console.log(`\n[init] ${chats.length} recorded chat(s)`)
  for (const chat of chats) {
    const result = ensureChatWorkspace(workspaceRoot, { id: chat.botId, name: chat.botId }, {
      kind: chat.kind,
      chatId: chat.chatId,
      title: chat.title,
    }, { dryRun })
    report(result.created)
    kept += 2 - result.created.length
  }
}

console.log(`\n[init] done: ${created} created, ${kept} already present${dryRun ? ' (dry run, nothing written)' : ''}`)
