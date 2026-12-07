import test from 'node:test'
import assert from 'node:assert/strict'

import {
  REASONING_EFFORTS,
  normalizeReasoningEffort,
  normalizeTemperature,
  tuneProposal,
  withTemperature,
} from '../../src/agent/tuning.js'

test('normalizeTemperature accepts numbers inside the provider range', () => {
  assert.equal(normalizeTemperature(1.15), 1.15)
  assert.equal(normalizeTemperature('0.4'), 0.4)
  assert.equal(normalizeTemperature(0), 0)
  assert.equal(normalizeTemperature(2), 2)
})

test('normalizeTemperature rejects unset and out-of-range values', () => {
  for (const value of [null, undefined, '', -0.1, 2.01, 'warm', Number.NaN, Infinity]) {
    assert.equal(normalizeTemperature(value), undefined, String(value))
  }
})

test('normalizeReasoningEffort only accepts declared efforts', () => {
  assert.deepEqual(REASONING_EFFORTS, ['off', 'low', 'high', 'max'])
  assert.equal(normalizeReasoningEffort(' LOW '), 'low')
  for (const value of ['', 'medium', 'extreme', null, undefined]) {
    assert.equal(normalizeReasoningEffort(value), undefined, String(value))
  }
})

test('withTemperature copies config without mutating it', () => {
  const config = { provider: 'opencode-go', model: 'deepseek-v4.1-flash' }
  const tuned = withTemperature(config, 1.1)
  assert.equal(tuned.temperature, 1.1)
  assert.equal(config.temperature, undefined)
  assert.equal(withTemperature(config, undefined), config)
})

test('tuneProposal only touches managed configs and overrides a stale value', () => {
  const config = { provider: 'opencode-go', model: 'deepseek-v4.1-flash' }
  assert.equal(tuneProposal(config, 1.2, false), config)
  assert.equal(tuneProposal(config, undefined, true), config)
  assert.equal(tuneProposal({ ...config, temperature: 0.3 }, 1.2, true).temperature, 1.2)
  assert.equal(tuneProposal(config, 1.2, true).temperature, 1.2)
})
