/**
 * Bot-id matching helpers.
 *
 * A session cwd is an on-disk path. Windows paths are case-insensitive, so the
 * casing reported for `<workspaceRoot>/<botId>/...` can differ from the id in
 * config. Runtime maps stay keyed by the configured spelling; these helpers
 * centralize the bot-id case rules.
 *
 * @module dsh-qq/bot-id
 */

/**
 * Whether two bot ids name the same bot on one platform.
 * @param {unknown} a
 * @param {unknown} b
 * @param {NodeJS.Platform} [platform]
 * @returns {boolean}
 */
export function sameBotId(a, b, platform = process.platform) {
  if (typeof a !== 'string' || typeof b !== 'string') return false
  if (a === b) return true
  return platform === 'win32' && a.toLowerCase() === b.toLowerCase()
}

/**
 * Restore the configured spelling of a bot id read from a path.
 * Unknown ids and non-Windows platforms are returned unchanged.
 * @param {string | undefined} botId
 * @param {Iterable<unknown>} knownIds - configured bot ids.
 * @param {NodeJS.Platform} [platform]
 * @returns {string | undefined}
 */
export function canonicalBotId(botId, knownIds, platform = process.platform) {
  if (typeof botId !== 'string') return botId
  if (platform !== 'win32') return botId
  for (const known of knownIds ?? []) {
    if (typeof known === 'string' && sameBotId(known, botId, platform)) return known
  }
  return botId
}
