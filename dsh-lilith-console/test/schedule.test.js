import assert from 'node:assert/strict'
import test from 'node:test'
import {
  formatInZone,
  isValidTimeZone,
  localParts,
  nextOccurrence,
  defaultSchedule,
  restoreState,
  validateScheduleInput,
} from '../lib/schedule.js'

const base = {
  enabled: true,
  time: '04:30',
  weekdays: [1, 2, 3, 4, 5, 6, 7],
  timezone: 'Asia/Shanghai',
  lookbackMessages: 80,
  targets: [{ botId: 'lili', convKey: 'lili|group|G1', title: '一群', kind: 'group' }],
}

test('nextOccurrence uses the named time zone and strict future occurrences', () => {
  // 2025-12-31T19:30:00Z is 2026-01-01 03:30 in Shanghai.
  const now = Date.parse('2025-12-31T19:30:00.000Z')
  assert.equal(
    nextOccurrence(now, { ...base, time: '04:30' }),
    '2025-12-31T20:30:00.000Z',
  )
  // At the exact occurrence (04:30:00.000 local) the next one is the next day.
  const atTime = Date.parse('2025-12-31T20:30:00.000Z')
  assert.equal(
    nextOccurrence(atTime, { ...base, time: '04:30' }),
    '2026-01-01T20:30:00.000Z',
  )
  assert.equal(localParts(atTime, 'Asia/Shanghai').dateKey, '2026-01-01')
  assert.equal(localParts(atTime, 'Asia/Shanghai').time, '04:30')
})

test('nextOccurrence respects weekday selection', () => {
  // 2026-01-06T12:00Z is Tuesday 20:00 in Shanghai.
  const now = Date.parse('2026-01-06T12:00:00.000Z')
  const next = nextOccurrence(now, { ...base, time: '09:00', weekdays: [1] })
  assert.ok(next)
  const local = localParts(Date.parse(next), 'Asia/Shanghai')
  assert.equal(local.weekday, 1)
  assert.equal(local.time, '09:00')
  assert.equal(local.dateKey, '2026-01-12')
  assert.equal(next, '2026-01-12T01:00:00.000Z')
})

test('nextOccurrence skips a DST spring-forward gap', () => {
  // New York springs forward on 2026-03-08 at 02:00 local. 02:30 does not exist.
  const now = Date.parse('2026-03-08T06:00:00.000Z') // 01:00 EST
  const next = nextOccurrence(now, {
    ...base,
    time: '02:30',
    timezone: 'America/New_York',
  })
  assert.equal(next, '2026-03-09T06:30:00.000Z')
  assert.equal(localParts(Date.parse(next), 'America/New_York').time, '02:30')
})

test('schedule validation normalizes fields and rejects unsafe input', () => {
  const normalized = validateScheduleInput({
    ...base,
    weekdays: [5, 1, 5],
    targets: [
      base.targets[0],
      { ...base.targets[0] },
      { botId: 'gm', convKey: 'gm|guild_channel|C1', kind: 'guild_channel' },
    ],
  })
  assert.deepEqual(normalized.weekdays, [1, 5])
  assert.equal(normalized.targets.length, 2)
  assert.equal(normalized.targets[1].title, '')
  assert.equal(normalized.targets[1].kind, 'guild_channel')

  assert.throws(() => validateScheduleInput({ ...base, time: '24:00' }), error => error.code === 'schedule_invalid')
  assert.throws(() => validateScheduleInput({ ...base, timezone: 'Not/AZone' }), error => error.code === 'schedule_invalid')
  assert.throws(() => validateScheduleInput({ ...base, weekdays: [] }), error => error.code === 'schedule_invalid')
  assert.throws(() => validateScheduleInput({ ...base, weekdays: [0, 8] }), error => error.code === 'schedule_invalid')
  assert.throws(() => validateScheduleInput({ ...base, lookbackMessages: 2 }), error => error.code === 'schedule_invalid')
  assert.throws(() => validateScheduleInput({ ...base, enabled: true, targets: [] }), error => error.code === 'schedule_no_targets')
  assert.throws(() => validateScheduleInput({ ...base, targets: [{ botId: 'lili', convKey: 'gm|group|G1', kind: 'group' }] }), error => error.code === 'schedule_invalid')
  assert.throws(() => validateScheduleInput({ ...base, targets: [{ botId: 'lili', convKey: 'lili|c2c|U1', kind: 'group' }] }), error => error.code === 'schedule_invalid')
  assert.equal(validateScheduleInput({ ...base, enabled: false }).enabled, false)
})

test('restoreState falls back safely and keeps absolute occurrences for catch-up', () => {
  const future = '2099-01-01T01:00:00.000Z'
  const restored = restoreState({
    version: 1,
    schedule: { ...base, targets: base.targets, nextRunAt: future, revision: 7 },
    lastRun: null,
  }, { timeZone: 'Asia/Shanghai', now: Date.now() })
  assert.equal(restored.schedule.nextRunAt, future)
  assert.equal(restored.schedule.revision, 7)
  assert.equal(restored.schedule.enabled, true)

  const missed = restoreState({
    version: 1,
    schedule: { ...base, targets: base.targets, nextRunAt: '2000-01-01T00:00:00.000Z', revision: 3 },
    lastRun: null,
  }, { timeZone: 'Asia/Shanghai', now: Date.now() })
  assert.equal(missed.schedule.nextRunAt, '2000-01-01T00:00:00.000Z')

  assert.equal(restoreState({ version: 99 }, { now: Date.now() }).schedule.enabled, false)
  assert.equal(restoreState({ version: 1, schedule: { ...base, enabled: true, targets: [], revision: 2 } }, { now: Date.now() }).schedule.enabled, false)
  assert.equal(restoreState(null, { now: Date.now() }).schedule.enabled, false)
})

test('IANA zone helpers validate and format', () => {
  assert.equal(isValidTimeZone('Asia/Shanghai'), true)
  assert.equal(isValidTimeZone('Etc/UTC'), true)
  assert.equal(isValidTimeZone('UTC+8'), false)
  assert.equal(isValidTimeZone(''), false)
  assert.equal(formatInZone('2026-01-01T00:00:00.000Z', 'Asia/Shanghai', 'en-US') !== null, true)
  assert.equal(formatInZone('not-a-date', 'Asia/Shanghai'), null)
  assert.equal(defaultSchedule('Asia/Shanghai').timezone, 'Asia/Shanghai')
})
