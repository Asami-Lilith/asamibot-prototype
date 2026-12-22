#!/usr/bin/env node
/**
 * Decode and summarize DSH Session logs for a human.
 *
 * Session persistence writes `session.v4.jsonl.zstd` under
 * `$DSH_HOME/sessions/<encoded-workspace>/session-<id>/`. This script walks
 * them, decompresses the concatenated zstd frames, and prints the conversation
 * (user/assistant text) plus every tool call and result — which is how you see
 * what the agent actually did, including `web_search` queries.
 *
 * Usage:
 *   node scripts/session-dump.mjs                 # newest sessions, compact
 *   node scripts/session-dump.mjs --full          # do not truncate text
 *   node scripts/session-dump.mjs --id 2d8613d4   # one session id prefix
 *   node scripts/session-dump.mjs --list          # only list sessions
 */

import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs'
import { homedir } from 'node:os'
import { basename, join } from 'node:path'
import { createZstdDecompress } from 'node:zlib'
import { execFileSync } from 'node:child_process'

function parseArgs(argv) {
  const args = {}
  for (let i = 0; i < argv.length; i++) {
    if (!argv[i].startsWith('--')) continue
    const key = argv[i].slice(2)
    const next = argv[i + 1]
    if (next && !next.startsWith('--')) { args[key] = next; i++ } else args[key] = true
  }
  return args
}

async function decompress(path) {
  // DSH appends one zstd frame per flush, so the file is a concatenated stream.
  // Node's zstd stream stops after the first frame; the CLI decodes every frame.
  try {
    return execFileSync('zstd', ['-dc', path], { maxBuffer: 256 * 1024 * 1024 }).toString('utf8')
  } catch {
    const chunks = []
    const decoder = createZstdDecompress()
    decoder.on('data', chunk => chunks.push(chunk))
    await new Promise((resolve, reject) => {
      decoder.on('end', resolve)
      decoder.on('error', reject)
      decoder.end(readFileSync(path))
    })
    return Buffer.concat(chunks).toString('utf8')
  }
}

function textOf(content) {
  if (typeof content === 'string') return content
  if (!Array.isArray(content)) return ''
  return content
    .filter(block => block?.type === 'text' && typeof block.text === 'string')
    .map(block => block.text)
    .join('\n')
}

function clip(text, full) {
  const value = String(text ?? '').replace(/\s+/g, ' ').trim()
  return full ? value : value.length > 300 ? `${value.slice(0, 300)}…` : value
}

async function dumpSession(dir, { full }) {
  const file = join(dir, 'session.v4.jsonl.zstd')
  if (!existsSync(file)) return
  const text = await decompress(file)
  const events = text.split('\n').filter(Boolean).flatMap(line => {
    try { return [JSON.parse(line)] } catch { return [] }
  })
  const header = events[0]?.type === 'session' ? events[0] : undefined
  const request = events.find(event => event.type === 'request/header')
  console.log(`\n=== ${basename(dir)} | ${header?.cwd || ''} | ${events.length} events`)
  if (request) console.log(`  route: ${request.data?.provider}/${request.data?.model}`)

  for (const event of events) {
    switch (event.type) {
      case 'user/message': {
        const source = event.data?.source?.kind
        console.log(`  user(${source}): ${clip(textOf(event.data?.content), full)}`)
        break
      }
      case 'assistant/message': {
        const body = clip(textOf(event.data?.message?.content), full)
        if (body) console.log(`  assistant: ${body}`)
        break
      }
      case 'tool/call': {
        console.log(`  tool ${event.data?.name}: ${clip(event.data?.arguments, full)}`)
        break
      }
      case 'tool/result': {
        const body = clip(textOf(event.data?.content) || event.data?.meta?.summary, full)
        if (body) console.log(`    → ${body}`)
        break
      }
      case 'turn/end': {
        if (event.data?.reason?.kind && event.data.reason.kind !== 'completed') {
          console.log(`  turn ${event.data.turn} ended: ${event.data.reason.kind}`)
        }
        break
      }
      default:
        break
    }
  }
}

const args = parseArgs(process.argv.slice(2))
const root = args.root
  ? String(args.root)
  : join(process.env.DSH_HOME || join(homedir(), '.dsh'), 'sessions')
if (!existsSync(root)) {
  console.error(`sessions root not found: ${root}`)
  process.exit(1)
}

const sessions = []
for (const workspace of readdirSync(root)) {
  const workspaceDir = join(root, workspace)
  if (!statSync(workspaceDir).isDirectory()) continue
  for (const name of readdirSync(workspaceDir)) {
    const dir = join(workspaceDir, name)
    const file = join(dir, 'session.v4.jsonl.zstd')
    if (existsSync(file)) sessions.push({ dir, name, mtime: statSync(file).mtimeMs })
  }
}
sessions.sort((a, b) => b.mtime - a.mtime)
const selected = args.id
  ? sessions.filter(session => session.name.includes(String(args.id)))
  : sessions.slice(0, Number(args.limit) || 5)

if (args.list) {
  for (const session of selected) {
    console.log(`${new Date(session.mtime).toISOString()}  ${session.name}  ${session.dir}`)
  }
  process.exit(0)
}
if (selected.length === 0) {
  console.log('no sessions found')
  process.exit(0)
}
for (const session of selected) {
  await dumpSession(session.dir, { full: args.full === true })
}
