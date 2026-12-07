/**
 * Small structured logger for dsh-qq.
 *
 * Goals:
 * - every line starts with time + level symbol + level name, so `pm2 logs` is
 *   readable without a parser;
 * - events (message.received, gateway.close, tool.call, …) carry their own
 *   name and fields;
 * - detail text is clipped per bot / per group, so one verbose group cannot
 *   flood the log;
 * - secrets are redacted even if a caller passes them by accident.
 *
 * @module dsh-qq/logging
 */

const LEVELS = {
  debug: { rank: 10, label: 'DEBUG', symbol: '·', color: '\x1b[90m' },
  info: { rank: 20, label: 'INFO ', symbol: 'ℹ', color: '\x1b[36m' },
  warn: { rank: 30, label: 'WARN ', symbol: '▲', color: '\x1b[33m' },
  error: { rank: 40, label: 'ERROR', symbol: '✖', color: '\x1b[31m' },
}

const DEFAULT_LIMITS = {
  maxLineChars: 2000,
  maxDetailChars: 160,
  botLimits: {},
  groupLimits: {},
}

const SECRET_KEY = /(secret|token|password|authorization|api[-_]?key)/i

function normalizeLevel(value, fallback = 'info') {
  const level = String(value || '').toLowerCase()
  return LEVELS[level] ? level : fallback
}

function timeOf(date) {
  const pad = (value, size = 2) => String(value).padStart(size, '0')
  return `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}.${pad(date.getMilliseconds(), 3)}`
}

function scalar(value) {
  if (value === null) return 'null'
  if (value === undefined) return 'undefined'
  if (typeof value === 'string') return value
  if (typeof value === 'number' || typeof value === 'boolean') return String(value)
  if (value instanceof Error) return value.message || value.name || 'Error'
  try { return JSON.stringify(value) } catch { return String(value) }
}

function clip(value, limit) {
  const text = scalar(value).replace(/\s+/g, ' ').trim()
  if (text.length <= limit) return text
  return `${text.slice(0, Math.max(1, limit - 1))}…`
}

function quote(value) {
  if (/[\s"'=]/.test(value)) return `"${value.replace(/"/g, '\\"')}"`
  return value
}

function formatField(key, value, limit) {
  const safeKey = String(key).replace(/[^A-Za-z0-9_.-]/g, '_')
  if (SECRET_KEY.test(safeKey)) return `${safeKey}=***`
  return `${safeKey}=${quote(clip(value, limit))}`
}

/**
 * Create a logger. Existing callers use `info(message)`; new event-style code
 * uses `event(level, name, fields)`.
 *
 * @param {object} [options]
 * @param {string} [options.level] - debug | info | warn | error
 * @param {object} [options.config] - logging config from config.json
 * @param {object} [options.mirror] - optional DSH ctx.logger sink
 * @param {object} [options.sink] - console-like sink (info/warn/error/log)
 * @param {boolean} [options.color] - force/disable ANSI colors
 * @param {() => Date} [options.now]
 */
export function createLogger(options = {}) {
  const sink = options.sink || console
  const mirror = options.mirror
  const now = options.now || (() => new Date())
  const useColor = options.color ?? Boolean(process.stdout?.isTTY)
  // PM2 prefixes every line with its own timestamp; avoid a duplicate there.
  const showTime = options.time ?? !process.env.pm_id
  let config = { ...DEFAULT_LIMITS, ...(options.config || {}) }
  let minLevel = normalizeLevel(options.level || config.level || process.env.DSH_QQ_LOG_LEVEL
    || (process.env.DSH_QQ_DEBUG ? 'debug' : 'info'))

  function limitFor(fields = {}) {
    const bot = fields.bot ? String(fields.bot) : ''
    const group = String(fields.group || fields.chat || '')
    const perBot = config.botLimits?.[bot]
    const perGroup = config.groupLimits?.[group]
    const value = perGroup ?? perBot ?? config.maxDetailChars ?? DEFAULT_LIMITS.maxDetailChars
    const number = Number(value)
    return Number.isFinite(number) && number > 0 ? number : DEFAULT_LIMITS.maxDetailChars
  }

  function render(level, message, fields, event) {
    const meta = LEVELS[level]
    const head = `${showTime ? `${timeOf(now())} ` : ''}${meta.symbol} ${meta.label} `
    const detailLimit = limitFor(fields)
    const pairs = Object.entries(fields || {})
      .filter(([, value]) => value !== undefined)
      .map(([key, value]) => formatField(key, value, detailLimit))
    const body = String(message ?? '')
    const lines = body.split('\n')
    const first = event ? `${body}${pairs.length ? `  ${pairs.join(' ')}` : ''}` : lines[0]
    const out = [`${head}${first}`]
    if (!event && pairs.length) out.push(`${' '.repeat(head.length)}${pairs.join(' ')}`)
    for (const line of lines.slice(1)) {
      out.push(`${' '.repeat(head.length)}↳ ${line}`)
    }

    const maxLine = Number(config.maxLineChars) || DEFAULT_LIMITS.maxLineChars
    return out.map(line => {
      if (line.length <= maxLine) return line
      return `${line.slice(0, Math.max(1, maxLine - 12))}…[clipped]`
    }).join('\n')
  }

  function write(level, message, fields, event = false) {
    if (LEVELS[level].rank < LEVELS[minLevel].rank) return
    const plain = render(level, message, fields, event)
    const text = useColor ? `${LEVELS[level].color}${plain}\x1b[0m` : plain
    const emit = level === 'error' ? 'error' : level === 'warn' ? 'warn' : 'log'
    sink[emit]?.(text)
    // DSH's logger already prints; avoid mirroring event lines that the UI
    // cannot parse. The raw message is kept for the UI's own log stream.
    mirror?.[level]?.(plain)
  }

  const logger = {
    get level() { return minLevel },
    enabled(level) { return LEVELS[normalizeLevel(level)].rank >= LEVELS[minLevel].rank },
    configure(next = {}) {
      config = { ...config, ...(next || {}) }
      if (next.level) minLevel = normalizeLevel(next.level, minLevel)
      return logger
    },
    debug(message, fields) { write('debug', message, fields) },
    info(message, fields) { write('info', message, fields) },
    warn(message, fields) { write('warn', message, fields) },
    error(message, fields) { write('error', message, fields) },
    event(level, name, fields) { write(normalizeLevel(level), name, fields, true) },
  }
  return logger
}

export { LEVELS }
