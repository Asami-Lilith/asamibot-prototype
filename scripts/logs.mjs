#!/usr/bin/env node
/**
 * Human-readable PM2 log viewer for dsh-qq.
 *
 * The plugin writes lines like:
 *   16:18:49.123 ℹ INFO  message.received  bot=lili kind=group chat=… text="…"
 *
 * This CLI reads the PM2 log files (or stdin), colors the level, expands event
 * fields onto indented lines, and filters by bot / group / event / level.
 *
 * Usage:
 *   npm run logs
 *   node scripts/logs.mjs --follow
 *   node scripts/logs.mjs --file logs/out.log --level warn --bot lili
 *   node scripts/logs.mjs --event message.received --group 30D9431D --lines 50
 *   pm2 logs dsh-qq --raw --lines 100 | node scripts/logs.mjs --stdin
 */

import { createReadStream, existsSync, statSync } from 'node:fs'
import { resolve } from 'node:path'

const LEVEL_RANK = { debug: 10, info: 20, warn: 30, error: 40 }
const LEVEL_STYLE = {
  debug: { symbol: '·', color: '\x1b[90m' },
  info: { symbol: 'ℹ', color: '\x1b[36m' },
  warn: { symbol: '▲', color: '\x1b[33m' },
  error: { symbol: '✖', color: '\x1b[31m' },
}

function parseArgs(argv) {
  const args = { files: [], lines: 200, level: 'debug', follow: false, color: process.stdout.isTTY, stdin: false }
  for (let i = 0; i < argv.length; i++) {
    const token = argv[i]
    if (token === '--file') { args.files.push(argv[++i]); continue }
    if (token === '--lines') { args.lines = Number(argv[++i]) || 200; continue }
    if (token === '--level') { args.level = String(argv[++i] || 'debug').toLowerCase(); continue }
    if (token === '--bot') { args.bot = argv[++i]; continue }
    if (token === '--group') { args.group = argv[++i]; continue }
    if (token === '--event') { args.event = argv[++i]; continue }
    if (token === '--grep') { args.grep = argv[++i]; continue }
    if (token === '--follow') { args.follow = true; continue }
    if (token === '--stdin') { args.stdin = true; continue }
    if (token === '--no-color') { args.color = false; continue }
    if (token === '--help' || token === '-h') { args.help = true; continue }
  }
  return args
}

const args = parseArgs(process.argv.slice(2))
if (args.help) {
  console.log(`dsh-qq log viewer

  --file PATH      log file (repeatable; default logs/out.log)
  --lines N        read the last N lines (default 200)
  --follow         keep reading new lines
  --stdin          read from stdin (e.g. pm2 logs --raw)
  --bot ID         filter by bot id
  --group ID       filter by group/openid (prefix ok)
  --event NAME     filter by event name (substring)
  --level LEVEL    minimum level: debug|info|warn|error (default debug)
  --grep TEXT      filter the rendered line
  --no-color       disable ANSI colors`)
  process.exit(0)
}

const color = (level, text) => args.color ? `${LEVEL_STYLE[level].color}${text}\x1b[0m` : text
const minRank = LEVEL_RANK[args.level] ?? 10

/** Remove PM2's ISO timestamp, keeping its HH:MM:SS for display. */
function splitPm2(line) {
  const match = /^\d{4}-\d{2}-\d{2}T(\d{2}:\d{2}:\d{2})(?:\.\d+)?Z?:\s*(.*)$/.exec(line)
  return match ? { time: match[1], text: match[2] } : { time: '', text: line }
}

/** Parse one plugin line into { time, level, name, fields, raw }. */
export function parseLine(line) {
  const pm2 = splitPm2(line)
  const text = pm2.text
  const match = /^(?:(\d{2}:\d{2}:\d{2}\.\d{3})\s+)?([ℹ▲✖·])\s+(DEBUG|INFO|WARN|ERROR)\s+(.*)$/.exec(text)
  if (match) {
    const level = match[3].trim().toLowerCase()
    const body = match[4]
    const split = body.search(/\s{2,}[\w.-]+=/)
    const name = split >= 0 ? body.slice(0, split) : body
    const tail = split >= 0 ? body.slice(split + 2) : ''
    const fields = []
    for (const part of tail.matchAll(/([\w.-]+)=("(?:[^"\\]|\\.)*"|\S+)/g)) fields.push([part[1], part[2]])
    return { time: match[1] || pm2.time, level, name, fields, raw: line }
  }

  const legacy = /^(\d{2}:\d{2}:\d{2}(?:\.\d{3})?)\s+(.*)$/.exec(text)
  if (legacy) {
    const body = legacy[2]
    const level = /\b(error|failed|exception)\b/i.test(body) ? 'error'
      : /\b(warn|closed|reconnect|throttled|missing)\b/i.test(body) ? 'warn'
        : 'info'
    return { time: legacy[1] || pm2.time, level, name: body, fields: [], raw: line }
  }
  return { time: pm2.time, level: 'info', name: text, fields: [], raw: line }
}

function displayValue(value) {
  return value.startsWith('"') && value.endsWith('"') ? value.slice(1, -1) : value
}

function matches(item) {
  if (LEVEL_RANK[item.level] < minRank) return false
  const text = `${item.name} ${item.fields.map(([k, v]) => `${k}=${displayValue(v)}`).join(' ')}`
  if (args.bot && !new RegExp(`(?:^|\\s)bot=${args.bot}(?:\\s|$)`).test(text)) return false
  if (args.group) {
    const group = item.fields.find(([key]) => key === 'group' || key === 'chat')?.[1] ?? ''
    if (!displayValue(group).startsWith(args.group)) return false
  }
  if (args.event && !item.name.includes(args.event)) return false
  if (args.grep && !text.includes(args.grep)) return false
  return true
}

function format(item) {
  if (!matches(item)) return ''
  const style = LEVEL_STYLE[item.level]
  const head = `${item.time || '--:--:--'} ${style.symbol} ${color(item.level, item.level.toUpperCase().padEnd(5))}`
  const lines = [`${head} ${item.name}`]
  if (item.fields.length) {
    const rendered = item.fields.map(([key, value]) => `${key}=${displayValue(value)}`)
    // Wrap fields on a second line, indented under the event name.
    lines.push(`         ↳ ${rendered.join('  ')}`)
  }
  return lines.join('\n')
}

function printLines(text) {
  for (const line of text.split(/\r?\n/)) {
    if (!line.trim()) continue
    if (/^\s{2,}/.test(line)) {
      console.log(`         ↳ ${line.trim().replace(/^↳\s*/, '')}`)
      continue
    }
    const rendered = format(parseLine(line))
    if (rendered) console.log(rendered)
  }
}

async function readTail(file, lines) {
  if (!existsSync(file)) return { offset: 0 }
  const size = statSync(file).size
  const start = Math.max(0, size - Math.max(64 * 1024, lines * 300))
  const chunks = []
  await new Promise((resolvePromise, reject) => {
    const stream = createReadStream(file, { start, encoding: 'utf8' })
    stream.on('data', chunk => chunks.push(chunk))
    stream.on('error', reject)
    stream.on('end', resolvePromise)
  })
  const text = chunks.join('')
  const rows = text.split(/\r?\n/)
  printLines(rows.slice(-lines - 1).join('\n'))
  return { offset: size }
}

async function follow(files) {
  const offsets = new Map()
  for (const file of files) offsets.set(file, statSync(file).size)
  setInterval(() => {
    for (const file of files) {
      if (!existsSync(file)) continue
      const size = statSync(file).size
      const previous = offsets.get(file) ?? 0
      if (size < previous) offsets.set(file, 0)
      const start = offsets.get(file) ?? 0
      if (size <= start) continue
      const stream = createReadStream(file, { start, end: size - 1, encoding: 'utf8' })
      let buffer = ''
      stream.on('data', chunk => { buffer += chunk })
      stream.on('end', () => {
        printLines(buffer)
        offsets.set(file, size)
      })
    }
  }, 500)
}

if (!args.stdin) {
  const files = (args.files.length ? args.files : ['logs/out.log']).map(file => resolve(file))
  for (const file of files) {
    if (existsSync(file)) await readTail(file, args.lines)
    else console.error(`[logs] not found: ${file}`)
  }
  if (args.follow) await follow(files)
} else {
  process.stdin.setEncoding('utf8')
  let buffer = ''
  process.stdin.on('data', chunk => {
    buffer += chunk
    const rows = buffer.split(/\r?\n/)
    buffer = rows.pop() ?? ''
    printLines(rows.join('\n'))
  })
  process.stdin.on('end', () => { if (buffer) printLines(buffer) })
}
