/**
 * Host side of the lilith-bot sidebar console:
 * - reads/applies operator config.json through Go validation + PM2 restart
 * - persists the per-group character-card refresh schedule
 * - runs memory-refresh for configured groups and exposes a small JSON API
 */

import { randomBytes } from 'node:crypto'
import { promises as fs } from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import {
  CONFIG_SCHEMA,
  SettingsError,
} from './schema.js'
import {
  applySettings,
  listSkills,
  readConfigDocument,
  readConfigView,
  revisionOf,
  serializeConfig,
} from './config.js'
import {
  defaultState,
  nextOccurrence,
  restoreState,
  sanitizeLastRun,
  systemTimeZone,
  validateScheduleInput,
} from './schedule.js'
import { healthSummary, waitForReady } from './health.js'
import { parseJsonOutput, runCommand } from './runner.js'

const ROUTE_PREFIX = '/api/lilith-console'
const MAX_BODY_BYTES = 512 * 1024

function positiveInt(value, fallback, minimum = 1) {
  const number = Number(value)
  return Number.isInteger(number) && number >= minimum ? number : fallback
}

function isoNow(nowMs) {
  return new Date(nowMs).toISOString()
}

function cleanText(value, max = 1000) {
  const text = typeof value === 'string' ? value.trim() : ''
  return text.length > max ? `${text.slice(0, max)}…` : text
}

function errorText(error) {
  if (!error) return 'unknown error'
  if (typeof error === 'string') return error
  return cleanText(String(error.message ?? error), 4000)
}

function safeDetail(body) {
  if (!body || typeof body !== 'object') return ''
  if (body.status === 'updated') {
    const pieces = []
    if (Number.isFinite(body.messages)) pieces.push(`messages=${body.messages}`)
    if (Number.isFinite(body.users)) pieces.push(`users=${body.users}`)
    if (Number.isFinite(body.cards)) pieces.push(`cards=${body.cards}`)
    return pieces.join(', ')
  }
  if (body.status === 'skipped') {
    const pieces = []
    if (typeof body.reason === 'string' && body.reason !== '') pieces.push(`reason=${body.reason}`)
    if (Number.isFinite(body.messages)) pieces.push(`messages=${body.messages}`)
    return pieces.join(', ')
  }
  return ''
}

function sanitizeTargetsPayload(data) {
  if (!data || typeof data !== 'object' || !Array.isArray(data.bots)) {
    throw new Error('memory-targets returned an unexpected payload')
  }
  return {
    bots: data.bots.map(bot => ({
      id: typeof bot.id === 'string' ? bot.id : '',
      name: typeof bot.name === 'string' ? bot.name : '',
      enabled: bot.enabled === true,
      available: bot.available === true,
      groups: Array.isArray(bot.groups)
        ? bot.groups.map(group => ({
          key: typeof group.key === 'string' ? group.key : '',
          kind: group.kind === 'guild_channel' ? 'guild_channel' : 'group',
          title: typeof group.title === 'string' ? group.title : '',
          messages: Number.isFinite(group.messages) ? group.messages : 0,
          lastAt: typeof group.lastAt === 'string' ? group.lastAt : '',
        })).filter(group => group.key !== '')
        : [],
    })).filter(bot => bot.id !== ''),
  }
}

function mapErrorStatus(error) {
  switch (error?.code) {
    case 'config_invalid':
    case 'schedule_invalid':
    case 'schedule_no_targets':
    case 'run_no_targets':
    case 'invalid_request':
      return 400
    case 'revision_conflict':
    case 'schedule_conflict':
    case 'run_busy':
      return 409
    case 'unsupported_media_type':
      return 415
    case 'payload_too_large':
      return 413
    case 'not_found':
      return 404
    case 'method_not_allowed':
      return 405
    case 'config_validate_failed':
      return 422
    case 'schedule_targets_unavailable':
      return 503
    case 'apply_failed':
    case 'apply_rollback_failed':
      return 502
    default:
      return 500
  }
}

function sendJson(res, status, body) {
  if (res.headersSent) {
    res.end()
    return
  }
  res.writeHead(status, {
    'content-type': 'application/json; charset=utf-8',
    'cache-control': 'no-store',
    'x-content-type-options': 'nosniff',
  })
  res.end(JSON.stringify(body))
}

async function readJsonBody(req) {
  const contentType = String(req.headers['content-type'] ?? '').toLowerCase()
  if (!contentType.startsWith('application/json')) {
    throw new SettingsError('unsupported_media_type', 'Content-Type must be application/json')
  }
  const chunks = []
  let size = 0
  for await (const chunk of req) {
    size += chunk.length
    if (size > MAX_BODY_BYTES) {
      throw new SettingsError('payload_too_large', 'Request body is too large')
    }
    chunks.push(chunk)
  }
  let body
  try {
    body = JSON.parse(Buffer.concat(chunks).toString('utf8') || '{}')
  } catch (error) {
    throw new SettingsError('invalid_request', `Invalid JSON body: ${error.message}`)
  }
  if (body === null || typeof body !== 'object' || Array.isArray(body)) {
    throw new SettingsError('invalid_request', 'Request body must be a JSON object')
  }
  return body
}

function tempPathFor(target) {
  return path.join(
    path.dirname(target),
    `.${path.basename(target)}.console-${process.pid}-${randomBytes(4).toString('hex')}.tmp`,
  )
}

async function atomicWrite(target, text, mode) {
  const temp = tempPathFor(target)
  try {
    await fs.mkdir(path.dirname(target), { recursive: true })
    await fs.writeFile(temp, text, { encoding: 'utf8', mode })
    try {
      await fs.chmod(temp, mode)
    } catch {
      // Best-effort on filesystems without POSIX modes.
    }
    await fs.rename(temp, target)
  } catch (error) {
    await fs.rm(temp, { force: true }).catch(() => {})
    throw error
  }
}

export class ConsoleService {
  constructor(options = {}) {
    const env = options.env ?? process.env
    const home = options.home ?? env.HOME ?? os.homedir()
    this.env = { ...process.env, ...env }
    this.botDir = path.resolve(options.botDir ?? env.LILITH_BOT_DIR ?? path.join(home, 'lilith-bot'))
    this.configPath = path.resolve(options.configPath ?? env.LILITH_CONSOLE_CONFIG ?? path.join(this.botDir, 'config.json'))
    this.binary = options.binary ?? env.LILITH_CONSOLE_BIN ?? path.join(this.botDir, 'lilith-bot')
    const dshHome = options.dshHome ?? env.DSH_HOME ?? path.join(home, '.dsh')
    this.stateFile = path.resolve(options.stateFile ?? env.LILITH_CONSOLE_STATE ?? path.join(dshHome, 'lilith-console', 'state.json'))
    this.pm2Bin = options.pm2Bin ?? env.LILITH_CONSOLE_PM2_BIN ?? 'pm2'
    this.pm2App = options.pm2App ?? env.LILITH_CONSOLE_PM2_APP ?? 'lilith-bot'
    this.pm2Home = options.pm2Home ?? env.PM2_HOME ?? path.join(home, '.pm2')
    this.run = options.run ?? runCommand
    this.fetchImpl = options.fetchImpl ?? globalThis.fetch
    this.now = options.now ?? (() => Date.now())
    this.log = options.log ?? (() => {})
    this.home = home
    this.skipRestart = options.skipRestart ?? env.LILITH_CONSOLE_RESTART === 'none'
    this.tickMs = positiveInt(options.tickMs ?? env.LILITH_CONSOLE_TICK_MS, 15000, 50)
    this.startDelayMs = positiveInt(options.startDelayMs ?? env.LILITH_CONSOLE_START_DELAY_MS, 1500, 0)
    this.commandTimeoutMs = positiveInt(options.commandTimeoutMs ?? env.LILITH_CONSOLE_COMMAND_TIMEOUT_MS, 60000, 100)
    this.restartTimeoutMs = positiveInt(options.restartTimeoutMs ?? env.LILITH_CONSOLE_RESTART_TIMEOUT_MS, 30000, 100)
    this.refreshTimeoutMs = positiveInt(options.refreshTimeoutMs ?? env.LILITH_CONSOLE_REFRESH_TIMEOUT_MS, 600000, 100)
    this.readyTimeoutMs = positiveInt(options.readyTimeoutMs ?? env.LILITH_CONSOLE_READY_TIMEOUT_MS, 30000, 100)
    this.readyIntervalMs = positiveInt(options.readyIntervalMs ?? env.LILITH_CONSOLE_READY_INTERVAL_MS, 350, 10)
    const defaultTz = options.timeZone ?? env.LILITH_CONSOLE_TIMEZONE ?? systemTimeZone()
    this.defaultTimeZone = defaultTz
    this.state = defaultState(defaultTz)
    this.running = null
    this.disposed = false
    this.abort = new AbortController()
    this.lock = Promise.resolve()
    this.timer = null
    this.startTimer = null
    this.loaded = Promise.resolve()
  }

  /** Queue state/config mutations so overlapping requests cannot interleave writes. */
  serialize(fn) {
    const run = this.lock.then(fn, fn)
    this.lock = run.catch(() => {})
    return run
  }

  /** Load persisted state, arm timers, and return a disposer for Cordis effects. */
  start() {
    this.loaded = this.loadState().catch(error => {
      this.log(`[lilith-console] state load failed: ${errorText(error)}`)
      this.state = defaultState(this.defaultTimeZone)
    })
    this.timer = setInterval(() => {
      void this.tick().catch(error => this.log(`[lilith-console] tick failed: ${errorText(error)}`))
    }, this.tickMs)
    this.timer.unref?.()
    this.startTimer = setTimeout(() => {
      void this.tick().catch(error => this.log(`[lilith-console] tick failed: ${errorText(error)}`))
    }, this.startDelayMs)
    this.startTimer.unref?.()
    return () => this.dispose()
  }

  dispose() {
    if (this.disposed) return
    this.disposed = true
    if (this.timer) clearInterval(this.timer)
    if (this.startTimer) clearTimeout(this.startTimer)
    this.timer = null
    this.startTimer = null
    this.abort.abort()
  }

  async loadState() {
    let raw
    try {
      raw = await fs.readFile(this.stateFile, 'utf8')
    } catch (error) {
      if (error.code === 'ENOENT') return
      throw error
    }
    let parsed
    try {
      parsed = JSON.parse(raw)
    } catch (error) {
      this.log(`[lilith-console] ignoring corrupt schedule state: ${errorText(error)}`)
      return
    }
    this.state = restoreState(parsed, { timeZone: this.defaultTimeZone, now: this.now() })
  }

  async ensureLoaded() {
    await this.loaded
  }

  async runGo(args, { timeoutMs = this.commandTimeoutMs, signal } = {}) {
    return this.run(this.binary, args, {
      timeoutMs,
      env: this.env,
      cwd: this.botDir,
      signal,
    })
  }

  async listTargets() {
    const { stdout } = await this.runGo(['memory-targets', '-config', this.configPath])
    return sanitizeTargetsPayload(parseJsonOutput(stdout, 'memory-targets'))
  }

  async writeState(nextState) {
    await atomicWrite(this.stateFile, `${JSON.stringify(nextState, null, 2)}\n`, 0o600)
  }

  publicSchedule() {
    const schedule = this.state.schedule
    return {
      enabled: schedule.enabled,
      time: schedule.time,
      weekdays: [...schedule.weekdays],
      timezone: schedule.timezone,
      lookbackMessages: schedule.lookbackMessages,
      targets: schedule.targets.map(target => ({ ...target })),
      revision: schedule.revision,
      nextRunAt: schedule.nextRunAt,
      lastRun: this.state.lastRun ? sanitizeLastRun(this.state.lastRun) : null,
      running: this.running
        ? {
            trigger: this.running.trigger,
            startedAt: this.running.startedAt,
            total: this.running.total,
            completed: this.running.completed,
            current: this.running.current ? { ...this.running.current } : null,
          }
        : null,
    }
  }

  async buildState() {
    const document = await readConfigDocument(this.configPath)
    const config = readConfigView(document.config)
    let skills = []
    try {
      skills = await listSkills(document.config, { botDir: this.botDir, home: this.home })
    } catch (error) {
      this.log(`[lilith-console] skills listing failed: ${errorText(error)}`)
    }
    const health = await healthSummary(document.config, {
      fetchImpl: this.fetchImpl,
      timeoutMs: 1500,
    })
    let targets
    try {
      targets = await this.listTargets()
    } catch (error) {
      targets = { error: errorText(error) }
    }
    return {
      now: isoNow(this.now()),
      schema: CONFIG_SCHEMA,
      config: { revision: document.revision, values: config.values, bots: config.bots },
      skills,
      health,
      targets,
      schedule: this.publicSchedule(),
    }
  }

  async getState() {
    await this.ensureLoaded()
    return this.buildState()
  }

  async restartAndWait(config) {
    if (this.skipRestart) return { ok: true, skipped: true, error: '' }
    try {
      await this.run(this.pm2Bin, ['restart', this.pm2App, '--update-env'], {
        timeoutMs: this.restartTimeoutMs,
        env: { ...this.env, PM2_HOME: this.pm2Home },
        cwd: this.botDir,
      })
    } catch (error) {
      return { ok: false, skipped: false, error: `PM2 restart failed: ${errorText(error)}` }
    }
    const ready = await waitForReady(config, {
      fetchImpl: this.fetchImpl,
      timeoutMs: this.readyTimeoutMs,
      intervalMs: this.readyIntervalMs,
    })
    if (!ready.ok) {
      return {
        ok: false,
        skipped: Boolean(ready.skipped),
        error: ready.skipped
          ? 'admin loopback endpoint is disabled or unsafe; cannot verify the applied config'
          : ready.error,
      }
    }
    return { ok: true, skipped: false, version: ready.version }
  }

  /**
   * Validate a candidate with the Go binary, install it, restart and verify.
   * Any post-install failure restores the previous bytes and restarts again.
   */
  async installConfig(document, nextConfig) {
    const oldRaw = document.rawText
    const oldConfig = document.config
    const candidateText = serializeConfig(nextConfig)
    let stat
    try {
      stat = await fs.stat(this.configPath)
    } catch (error) {
      throw new SettingsError('config_unreadable', `Cannot stat ${this.configPath}: ${errorText(error)}`)
    }
    const mode = stat.mode & 0o777
    const temp = tempPathFor(this.configPath)
    let installed = false
    try {
      await fs.writeFile(temp, candidateText, { encoding: 'utf8', mode })
      await fs.chmod(temp, mode).catch(() => {})
      try {
        await this.runGo(['config', 'validate', '-config', temp], { timeoutMs: Math.min(this.commandTimeoutMs, 30000) })
      } catch (error) {
        throw new SettingsError('config_validate_failed', `lilith-bot rejected the candidate config: ${errorText(error)}`)
      }

      // A concurrent editor (not this console) may have written while the Go
      // validator was running; do not overwrite that work.
      let latest
      try {
        latest = await fs.readFile(this.configPath, 'utf8')
      } catch (error) {
        throw new SettingsError('config_unreadable', `Cannot re-read ${this.configPath}: ${errorText(error)}`)
      }
      if (revisionOf(latest) !== document.revision) {
        throw new SettingsError('revision_conflict', 'Configuration changed on disk while saving; refresh before retrying')
      }

      const backup = `${this.configPath}.console-backup`
      try {
        await atomicWrite(backup, oldRaw, 0o600)
      } catch (error) {
        throw new SettingsError('apply_failed', `Could not write the config backup: ${errorText(error)}`)
      }
      await fs.rename(temp, this.configPath)
      installed = true
      const applied = await this.restartAndWait(nextConfig)
      if (!applied.ok) {
        let rollbackOk = false
        let rollbackError = ''
        try {
          await atomicWrite(this.configPath, oldRaw, mode)
          const rolled = await this.restartAndWait(oldConfig)
          rollbackOk = rolled.ok
          rollbackError = rolled.error || ''
        } catch (error) {
          rollbackError = errorText(error)
        }
        if (!rollbackOk) {
          throw new SettingsError(
            'apply_rollback_failed',
            `Apply failed (${applied.error}) and restoring the previous config failed (${rollbackError || 'unknown error'})`,
          )
        }
        throw new SettingsError(
          'apply_failed',
          `Apply failed (${applied.error}); previous config was restored and lilith-bot restarted`,
        )
      }
    } finally {
      if (!installed) await fs.rm(temp, { force: true }).catch(() => {})
    }
  }

  async saveConfig(input) {
    if (!input || typeof input !== 'object' || Array.isArray(input)) {
      throw new SettingsError('config_invalid', 'Request body must be an object')
    }
    if (typeof input.expectedRevision !== 'string' || input.expectedRevision === '') {
      throw new SettingsError('config_invalid', 'expectedRevision is required')
    }
    if (!input.settings || typeof input.settings !== 'object' || Array.isArray(input.settings)) {
      throw new SettingsError('config_invalid', 'settings are required')
    }
    return this.serialize(async () => {
      await this.ensureLoaded()
      const document = await readConfigDocument(this.configPath)
      if (input.expectedRevision !== document.revision) {
        throw new SettingsError('revision_conflict', 'Configuration changed on disk; refresh before saving')
      }
      const skills = await listSkills(document.config, { botDir: this.botDir, home: this.home })
      const botIds = Array.isArray(document.config.bots)
        ? document.config.bots.map(bot => bot.id).filter(id => typeof id === 'string')
        : []
      const next = applySettings(document.config, input.settings, { skills, botIds })
      if (JSON.stringify(next) === JSON.stringify(document.config)) {
        return this.buildState()
      }
      await this.installConfig(document, next)
      return this.buildState()
    })
  }

  resolveTargets(targets, listed, previous) {
    if (listed.error) {
      throw new SettingsError('schedule_targets_unavailable', `Cannot read the group list: ${listed.error}`)
    }
    const known = new Map()
    for (const bot of listed.bots) {
      for (const group of bot.groups) known.set(`${bot.id}\u0000${group.key}`, group)
    }
    const old = new Map()
    for (const target of previous) old.set(`${target.botId}\u0000${target.convKey}`, target)
    return targets.map(target => {
      const key = `${target.botId}\u0000${target.convKey}`
      const group = known.get(key)
      if (group) return { botId: target.botId, convKey: target.convKey, title: group.title, kind: group.kind }
      const stale = old.get(key)
      if (stale) return { botId: target.botId, convKey: target.convKey, title: stale.title, kind: stale.kind }
      throw new SettingsError('schedule_invalid', `Unknown group for bot ${target.botId}; refresh the group list`)
    })
  }

  async saveSchedule(input) {
    if (!input || typeof input !== 'object' || Array.isArray(input)) {
      throw new SettingsError('schedule_invalid', 'Request body must be an object')
    }
    if (!Number.isInteger(input.expectedRevision) || input.expectedRevision < 1) {
      throw new SettingsError('schedule_invalid', 'expectedRevision must be a positive integer')
    }
    return this.serialize(async () => {
      await this.ensureLoaded()
      if (input.expectedRevision !== this.state.schedule.revision) {
        throw new SettingsError('schedule_conflict', 'The schedule changed elsewhere; refresh before saving')
      }
      const normalized = validateScheduleInput(input.schedule)
      let listed
      try {
        listed = await this.listTargets()
      } catch (error) {
        throw new SettingsError('schedule_targets_unavailable', `Cannot read the group list: ${errorText(error)}`)
      }
      normalized.targets = this.resolveTargets(normalized.targets, listed, this.state.schedule.targets)
      if (normalized.enabled && normalized.targets.length === 0) {
        throw new SettingsError('schedule_no_targets', 'Enable at least one group before turning the schedule on')
      }
      const nowMs = this.now()
      const nextSchedule = {
        ...normalized,
        revision: this.state.schedule.revision + 1,
        nextRunAt: normalized.enabled ? nextOccurrence(nowMs, normalized) : null,
      }
      const nextState = {
        version: 1,
        schedule: nextSchedule,
        lastRun: this.state.lastRun,
      }
      await this.writeState(nextState)
      this.state = nextState
      return this.buildState()
    })
  }

  async tick() {
    await this.ensureLoaded()
    if (this.disposed) return
    const nowMs = this.now()
    const schedule = this.state.schedule
    if (!schedule.enabled || !schedule.nextRunAt || nowMs < Date.parse(schedule.nextRunAt)) return
    await this.serialize(async () => {
      if (this.disposed || this.running) return
      const current = this.state.schedule
      if (!current.enabled || !current.nextRunAt || this.now() < Date.parse(current.nextRunAt)) return
      const nextState = {
        version: 1,
        schedule: {
          ...current,
          targets: current.targets.map(target => ({ ...target })),
          weekdays: [...current.weekdays],
          nextRunAt: nextOccurrence(this.now(), current),
        },
        lastRun: this.state.lastRun,
      }
      await this.writeState(nextState)
      this.state = nextState
      if (current.targets.length > 0) {
        this.startRun('scheduled', current.targets.map(target => ({ ...target })), current.lookbackMessages)
      } else {
        this.log('[lilith-console] schedule was due but has no configured groups; skipped')
      }
    })
  }

  async runNow() {
    await this.ensureLoaded()
    if (this.running) throw new SettingsError('run_busy', 'A refresh is already running')
    const schedule = this.state.schedule
    if (schedule.targets.length === 0) {
      throw new SettingsError('run_no_targets', 'No groups are saved for this schedule yet')
    }
    this.startRun('manual', schedule.targets.map(target => ({ ...target })), schedule.lookbackMessages)
    return this.buildState()
  }

  startRun(trigger, targets, lookbackMessages) {
    if (this.running) throw new SettingsError('run_busy', 'A refresh is already running')
    const job = {
      trigger,
      startedAt: isoNow(this.now()),
      total: targets.slice().length,
      completed: 0,
      current: null,
    }
    this.running = job
    void this.executeRun(job, targets, lookbackMessages)
  }

  async executeRun(job, targets, lookbackMessages) {
    const results = []
    let unexpected = null
    try {
      for (const target of targets) {
        if (this.disposed) break
        job.current = { botId: target.botId, convKey: target.convKey, title: target.title }
        const started = this.now()
        let result
        try {
          const { stdout } = await this.runGo([
            'memory-refresh',
            '-config', this.configPath,
            '-bot', target.botId,
            '-conv', target.convKey,
            '-limit', String(lookbackMessages),
          ], { timeoutMs: this.refreshTimeoutMs, signal: this.abort.signal })
          const body = parseJsonOutput(stdout, 'memory-refresh')
          if (body.status === 'updated' || body.status === 'skipped') {
            result = {
              botId: target.botId,
              convKey: target.convKey,
              title: target.title,
              ok: true,
              status: body.status,
              detail: safeDetail(body),
              durationMs: Math.max(0, this.now() - started),
            }
          } else {
            result = {
              botId: target.botId,
              convKey: target.convKey,
              title: target.title,
              ok: false,
              status: 'error',
              detail: 'memory-refresh returned an unexpected status',
              durationMs: Math.max(0, this.now() - started),
            }
          }
        } catch (error) {
          if (this.disposed) break
          result = {
            botId: target.botId,
            convKey: target.convKey,
            title: target.title,
            ok: false,
            status: 'error',
            detail: errorText(error),
            durationMs: Math.max(0, this.now() - started),
          }
        }
        results.push(result)
        job.completed = results.length
        job.current = null
        if (!result.ok) {
          // Keep going: one failing group must not cancel the other configured
          // groups. The aggregate result reports the failure.
        }
      }
    } catch (error) {
      unexpected = error
      this.log(`[lilith-console] refresh run failed: ${errorText(error)}`)
    } finally {
      job.current = null
      if (!this.disposed) {
        if (unexpected) {
          results.push({
            botId: '',
            convKey: '',
            title: '',
            ok: false,
            status: 'error',
            detail: errorText(unexpected),
            durationMs: 0,
          })
        }
        const lastRun = {
          trigger: job.trigger,
          startedAt: job.startedAt,
          finishedAt: isoNow(this.now()),
          ok: results.every(result => result.ok),
          results,
        }
        this.running = null
        try {
          await this.serialize(async () => {
            if (this.disposed) return
            const nextState = {
              ...this.state,
              lastRun,
            }
            await this.writeState(nextState)
            this.state = nextState
          })
        } catch (error) {
          this.log(`[lilith-console] could not persist last refresh: ${errorText(error)}`)
        }
      } else {
        this.running = null
      }
    }
  }

  async handle(req, res) {
    try {
      const url = new URL(req.url ?? '/', 'http://127.0.0.1')
      if (!url.pathname.startsWith(ROUTE_PREFIX)) {
        throw new SettingsError('not_found', 'Not found')
      }
      const subpath = url.pathname.slice(ROUTE_PREFIX.length) || '/'
      if (req.method === 'GET' && subpath === '/state') {
        sendJson(res, 200, await this.getState())
        return
      }
      if (req.method !== 'POST') {
        res.setHeader('allow', subpath === '/state' ? 'GET' : 'POST')
        throw new SettingsError('method_not_allowed', 'Method not allowed')
      }
      if (subpath !== '/config' && subpath !== '/schedule' && subpath !== '/run') {
        throw new SettingsError('not_found', 'Not found')
      }
      const body = await readJsonBody(req)
      let state
      if (subpath === '/config') {
        state = await this.saveConfig(body)
      } else if (subpath === '/schedule') {
        state = await this.saveSchedule(body)
      } else {
        state = await this.runNow()
      }
      sendJson(res, 200, { state })
    } catch (error) {
      if (!error || typeof error.code !== 'string') {
        this.log(`[lilith-console] request failed: ${errorText(error)}`)
      }
      const status = mapErrorStatus(error)
      sendJson(res, status, {
        error: {
          code: typeof error?.code === 'string' && error.code !== '' ? error.code : 'internal_error',
          message: errorText(error),
        },
      })
    }
  }
}

export function createConsole(options = {}) {
  return new ConsoleService(options)
}
