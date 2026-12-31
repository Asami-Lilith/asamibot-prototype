/**
 * Pure schedule helpers. The console keeps one weekly time-of-day schedule;
 * each occurrence is armed as an absolute instant so a DSH restart catches up
 * a missed occurrence once instead of replaying every missed day.
 */

import { SettingsError } from './schema.js'

const TIME = /^([01]\d|2[0-3]):[0-5]\d$/
const KINDS = new Set(['group', 'guild_channel'])
export const MAX_LOOKBACK = 500
export const MIN_LOOKBACK = 4
export const SCHEDULE_LOOKBACK_DEFAULT = 80

export function systemTimeZone() {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || 'Asia/Shanghai'
  } catch {
    return 'Asia/Shanghai'
  }
}

export function isPlainObject(value) {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
}

export function isValidTimeZone(zone) {
  if (typeof zone !== 'string' || zone.trim() === '' || zone.length > 100) return false
  try {
    new Intl.DateTimeFormat('en-US', { timeZone: zone }).format(new Date())
    return true
  } catch {
    return false
  }
}

export function defaultSchedule(timeZone = systemTimeZone()) {
  return {
    enabled: false,
    time: '04:00',
    weekdays: [1, 2, 3, 4, 5, 6, 7],
    timezone: isValidTimeZone(timeZone) ? timeZone : 'Asia/Shanghai',
    lookbackMessages: SCHEDULE_LOOKBACK_DEFAULT,
    targets: [],
    revision: 1,
    nextRunAt: null,
  }
}

export function defaultState(timeZone = systemTimeZone()) {
  return { version: 1, schedule: defaultSchedule(timeZone), lastRun: null }
}

function makeFormatter(timeZone) {
  return new Intl.DateTimeFormat('en-US', {
    timeZone,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
  })
}

function partsFromFormatter(ms, formatter) {
  const values = {}
  for (const part of formatter.formatToParts(new Date(ms))) {
    if (part.type !== 'literal') values[part.type] = part.value
  }
  const year = Number(values.year)
  const month = Number(values.month)
  const day = Number(values.day)
  const hour = Number(values.hour) % 24
  const minute = Number(values.minute)
  const weekday0 = new Date(Date.UTC(year, month - 1, day)).getUTCDay()
  return {
    year,
    month,
    day,
    hour,
    minute,
    weekday: weekday0 === 0 ? 7 : weekday0,
    dateKey: `${String(year).padStart(4, '0')}-${String(month).padStart(2, '0')}-${String(day).padStart(2, '0')}`,
    time: `${String(hour).padStart(2, '0')}:${String(minute).padStart(2, '0')}`,
  }
}

/** Local calendar fields for an instant in a named IANA zone. */
export function localParts(ms, timeZone) {
  return partsFromFormatter(ms, makeFormatter(timeZone))
}

/** Format an ISO instant for display in a zone using the optional locale. */
export function formatInZone(iso, timeZone, locale = 'zh-CN') {
  if (typeof iso !== 'string' || Number.isNaN(Date.parse(iso))) return null
  try {
    return new Intl.DateTimeFormat(locale, {
      timeZone: isValidTimeZone(timeZone) ? timeZone : undefined,
      dateStyle: 'medium',
      timeStyle: 'short',
    }).format(new Date(iso))
  } catch {
    return null
  }
}

/**
 * First matching weekly occurrence strictly after now.
 * Scans minute boundaries in absolute time, so DST gaps/overlaps follow the
 * browser/server ICU rules instead of assuming a fixed UTC offset.
 */
export function nextOccurrence(nowMs, schedule) {
  if (!schedule || typeof schedule.time !== 'string' || !TIME.test(schedule.time)) return null
  if (!Array.isArray(schedule.weekdays) || schedule.weekdays.length === 0) return null
  if (!isValidTimeZone(schedule.timezone)) return null
  const weekdays = new Set(schedule.weekdays)
  const formatter = makeFormatter(schedule.timezone)
  let cursor = Math.floor(nowMs / 60000) * 60000 + 60000
  // A valid weekday set and time always has an occurrence within eight days.
  const limit = cursor + 24 * 60 * 60 * 1000 * 9
  while (cursor <= limit) {
    const parts = partsFromFormatter(cursor, formatter)
    if (weekdays.has(parts.weekday) && parts.time === schedule.time) {
      return new Date(cursor).toISOString()
    }
    cursor += 60000
  }
  return null
}

function normalizeTarget(target, index) {
  if (!isPlainObject(target)) {
    throw new SettingsError('schedule_invalid', `targets[${index}] must be an object`)
  }
  const botId = typeof target.botId === 'string' ? target.botId.trim() : ''
  const convKey = typeof target.convKey === 'string' ? target.convKey.trim() : ''
  if (botId === '') throw new SettingsError('schedule_invalid', `targets[${index}].botId is required`)
  if (botId.length > 100) throw new SettingsError('schedule_invalid', `targets[${index}].botId is too long`)
  if (convKey === '' || convKey.length > 300) {
    throw new SettingsError('schedule_invalid', `targets[${index}].convKey is invalid`)
  }
  const pieces = convKey.split('|')
  if (pieces.length !== 3 || pieces[0] !== botId || !KINDS.has(pieces[1]) || pieces[2] === '') {
    throw new SettingsError('schedule_invalid', `targets[${index}].convKey is not a group of ${botId}`)
  }
  const title = typeof target.title === 'string' ? target.title.slice(0, 200) : ''
  const kind = typeof target.kind === 'string' && KINDS.has(target.kind) ? target.kind : pieces[1]
  return { botId, convKey, title, kind }
}

/** Validate and normalize one schedule request's editable fields. */
export function validateScheduleInput(input) {
  if (!isPlainObject(input)) throw new SettingsError('schedule_invalid', 'schedule must be an object')
  if (typeof input.enabled !== 'boolean') {
    throw new SettingsError('schedule_invalid', 'schedule.enabled must be true or false')
  }
  if (typeof input.time !== 'string' || !TIME.test(input.time)) {
    throw new SettingsError('schedule_invalid', 'schedule.time must be HH:MM (00:00–23:59)')
  }
  if (!Array.isArray(input.weekdays) || input.weekdays.length === 0) {
    throw new SettingsError('schedule_invalid', 'schedule.weekdays must contain at least one weekday')
  }
  const weekdays = new Set()
  for (const day of input.weekdays) {
    if (!Number.isInteger(day) || day < 1 || day > 7) {
      throw new SettingsError('schedule_invalid', 'schedule.weekdays must use ISO weekdays 1 through 7')
    }
    weekdays.add(day)
  }
  if (!isValidTimeZone(input.timezone)) {
    throw new SettingsError('schedule_invalid', 'schedule.timezone must be an IANA time zone such as Asia/Shanghai')
  }
  if (!Number.isInteger(input.lookbackMessages)
      || input.lookbackMessages < MIN_LOOKBACK || input.lookbackMessages > MAX_LOOKBACK) {
    throw new SettingsError('schedule_invalid', `schedule.lookbackMessages must be an integer from ${MIN_LOOKBACK} to ${MAX_LOOKBACK}`)
  }
  if (!Array.isArray(input.targets) || input.targets.length > 200) {
    throw new SettingsError('schedule_invalid', 'schedule.targets must be an array of at most 200 groups')
  }
  const targets = []
  const seen = new Set()
  for (let index = 0; index < input.targets.length; index += 1) {
    const target = normalizeTarget(input.targets[index], index)
    const key = `${target.botId}\u0000${target.convKey}`
    if (seen.has(key)) continue
    seen.add(key)
    targets.push(target)
  }
  if (input.enabled && targets.length === 0) {
    throw new SettingsError('schedule_no_targets', 'Enable at least one group before turning the schedule on')
  }
  return {
    enabled: input.enabled,
    time: input.time,
    weekdays: [...weekdays].sort((a, b) => a - b),
    timezone: input.timezone,
    lookbackMessages: input.lookbackMessages,
    targets,
  }
}

/**
 * Normalize persisted state. Corrupt or future-version content falls back to a
 * safe disabled schedule instead of preventing the Host plugin from starting.
 */
export function restoreState(raw, { timeZone = systemTimeZone(), now = Date.now() } = {}) {
  const fallback = defaultState(timeZone)
  if (!isPlainObject(raw) || raw.version !== 1 || !isPlainObject(raw.schedule)) return fallback
  let schedule
  try {
    const enabled = raw.schedule.enabled === true
    const targets = Array.isArray(raw.schedule.targets)
      ? raw.schedule.targets.map(normalizeTarget)
      : []
    // Validate all editable fields without tripping the enabled-without-targets
    // rule, then restore the persisted flag.
    schedule = validateScheduleInput({
      ...raw.schedule,
      enabled: false,
      targets,
    })
    schedule.enabled = enabled && schedule.targets.length > 0
  } catch {
    return fallback
  }
  schedule.revision = Number.isInteger(raw.schedule.revision) && raw.schedule.revision > 0
    ? raw.schedule.revision
    : 1
  const next = raw.schedule.nextRunAt
  schedule.nextRunAt = typeof next === 'string' && !Number.isNaN(Date.parse(next)) ? next : null
  if (schedule.enabled && schedule.nextRunAt === null) {
    schedule.nextRunAt = nextOccurrence(now, schedule)
  }
  return {
    version: 1,
    schedule,
    lastRun: isPlainObject(raw.lastRun) ? sanitizeLastRun(raw.lastRun) : null,
  }
}

function sanitizeResult(raw) {
  if (!isPlainObject(raw)) return null
  return {
    botId: typeof raw.botId === 'string' ? raw.botId : '',
    convKey: typeof raw.convKey === 'string' ? raw.convKey : '',
    title: typeof raw.title === 'string' ? raw.title : '',
    ok: raw.ok === true,
    status: raw.status === 'updated' || raw.status === 'skipped' ? raw.status : 'error',
    detail: typeof raw.detail === 'string' ? raw.detail.slice(0, 1000) : '',
    durationMs: Number.isFinite(raw.durationMs) ? raw.durationMs : 0,
  }
}

function sanitizeLastRun(raw) {
  if (!isPlainObject(raw)) return null
  const results = Array.isArray(raw.results) ? raw.results.map(sanitizeResult).filter(Boolean) : []
  return {
    trigger: raw.trigger === 'scheduled' ? 'scheduled' : 'manual',
    startedAt: typeof raw.startedAt === 'string' ? raw.startedAt : '',
    finishedAt: typeof raw.finishedAt === 'string' ? raw.finishedAt : '',
    ok: raw.ok === true,
    results,
  }
}

export { sanitizeLastRun }
