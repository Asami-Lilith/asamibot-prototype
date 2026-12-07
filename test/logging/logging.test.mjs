import assert from 'node:assert/strict'
import { test } from 'node:test'

import { createLogger } from '../../src/logging.js'

function capture(options = {}) {
  const lines = []
  const logger = createLogger({
    color: false,
    now: () => new Date(2026, 11, 7, 16, 5, 3, 42),
    sink: {
      log: line => lines.push(...String(line).split('\n')),
      warn: line => lines.push(...String(line).split('\n')),
      error: line => lines.push(...String(line).split('\n')),
    },
    ...options,
  })
  return { logger, lines }
}

test('formats time, level symbol and level name', () => {
  const { logger, lines } = capture()
  logger.info('gateway open')
  assert.match(lines[0], /^16:05:03\.042 ℹ INFO {2}gateway open$/)
})

test('event lines show the event name and fields', () => {
  const { logger, lines } = capture()
  logger.event('info', 'message.received', { bot: 'qq', kind: 'group', chat: 'abc' })
  assert.match(lines[0], /ℹ INFO {2}message\.received {2}bot=qq kind=group chat=abc$/)
})

test('debug is hidden by default and visible after configure', () => {
  const { logger, lines } = capture()
  logger.debug('noise')
  assert.equal(lines.length, 0)
  logger.configure({ level: 'debug' })
  logger.debug('visible')
  assert.equal(lines.length, 1)
})

test('redacts secret-looking fields', () => {
  const { logger, lines } = capture()
  logger.event('warn', 'config.loaded', { bot: 'qq', secret: 'abc123', token: 'xyz' })
  assert.match(lines[0], /secret=\*\*\*/)
  assert.match(lines[0], /token=\*\*\*/)
  assert.doesNotMatch(lines[0], /abc123|xyz/)
})

test('clips detail per group and per bot', () => {
  const { logger, lines } = capture({
    config: {
      maxDetailChars: 20,
      botLimits: { botA: 8 },
      groupLimits: { groupA: 4 },
    },
  })
  logger.event('info', 'message.received', { bot: 'botA', chat: 'groupA', text: '1234567890' })
  logger.event('info', 'message.received', { bot: 'botA', text: '1234567890' })
  logger.event('info', 'message.received', { bot: 'botB', text: 'abcdefghijklmnopqrstuvwxyz' })
  assert.match(lines[0], /text=123…/)
  assert.match(lines[1], /text=1234567…/)
  assert.match(lines[2], /text=abcdefghijklmnopqrs…/)
})

test('indents extra message lines with a continuation symbol', () => {
  const { logger, lines } = capture()
  logger.error('first\nsecond\nthird')
  assert.match(lines[0], /first$/)
  assert.match(lines[1], /↳ second$/)
  assert.match(lines[2], /↳ third$/)
})

test('caps the whole line length', () => {
  const { logger, lines } = capture({ config: { maxLineChars: 40, maxDetailChars: 100 } })
  logger.info('x'.repeat(100))
  assert.ok(lines[0].length <= 40)
  assert.match(lines[0], /\[clipped\]$/)
})
