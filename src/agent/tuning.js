/**
 * Per-request generation tuning for QQ agents.
 *
 * DSH's agent loop carries only `provider` / `model` / `reasoningEffort` /
 * `maxTokens` in the session request header; `temperature` is a per-call
 * `LlmCallControls` field that nothing in the loop sets. The `agent/request`
 * waterfall is the one hook that can propose it, and the loop persists the
 * resolved config into `request/header`, so the value survives resumes and
 * applies to every later turn of the same session without a core patch.
 *
 * @module dsh-qq/tuning
 */

/** Reasoning efforts the configured route declares; anything else is dropped. */
export const REASONING_EFFORTS = ['off', 'low', 'high', 'max']

/**
 * Validate a configured temperature.
 * @param {unknown} value - raw config value.
 * @returns {number | undefined} a finite value in `[0, 2]`, or `undefined` to
 *   leave the provider default untouched.
 */
export function normalizeTemperature(value) {
  if (value === null || value === undefined || value === '') return undefined
  const temperature = Number(value)
  if (!Number.isFinite(temperature) || temperature < 0 || temperature > 2) return undefined
  return temperature
}

/**
 * Validate a configured reasoning effort.
 * @param {unknown} value - raw config value.
 * @returns {string | undefined} one of {@link REASONING_EFFORTS}, or `undefined`
 *   to accept the route's default.
 */
export function normalizeReasoningEffort(value) {
  const effort = String(value ?? '').trim().toLowerCase()
  return REASONING_EFFORTS.includes(effort) ? effort : undefined
}

/**
 * Add a temperature to one proposed call config without mutating the input.
 * @param {object} config - the config returned by the next waterfall listener.
 * @param {number | undefined} temperature - validated temperature.
 * @returns {object} the same config, or a copy carrying `temperature`.
 */
export function withTemperature(config, temperature) {
  if (temperature === undefined) return config
  return { ...config, temperature }
}

/**
 * Decide what one `agent/request` listener should return.
 *
 * Unmanaged agents (subagents, other plugins' sessions) stay untouched. For a
 * managed agent the configured value wins over the one folded into the existing
 * `request/header`, so editing `agent.temperature` retunes live sessions on
 * their next turn instead of being pinned to the first value ever sent.
 * @param {object} config - config proposed by the rest of the waterfall.
 * @param {number | undefined} temperature - validated temperature.
 * @param {boolean} managed - whether this channel owns the agent.
 * @returns {object} the config to hand back to the loop.
 */
export function tuneProposal(config, temperature, managed) {
  if (!managed) return config
  return withTemperature(config, temperature)
}
