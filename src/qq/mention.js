/**
 * Bot-mention detection for QQ group messages.
 *
 * With full-group-message delivery, every message arrives as
 * `GROUP_MESSAGE_CREATE`; being addressed is no longer implied by the event
 * type. QQ renders mentions as `<@!openid>` (sometimes `<@openid>`), so the
 * bot's own openid — not the numeric `/users/@me` id — is what appears.
 *
 * @module dsh-qq/mention
 */

/** Collect every `<@...>` mention target in one message. */
export function mentionedIds(content) {
  const ids = []
  for (const match of String(content ?? '').matchAll(/<@!?([^>]+)>/g)) {
    ids.push(match[1])
  }
  return ids
}

/** Whether the message mentions any of the bot's known identities. */
export function isBotMentioned(content, ids) {
  const candidates = new Set((ids ?? []).filter(Boolean).map(String))
  if (candidates.size === 0) return false
  return mentionedIds(content).some(id => candidates.has(id))
}

/**
 * Whether a group message @'s someone other than this bot.
 *
 * QQ strips the mention from `content` for the non-addressed bot and exposes it
 * in `mentions` instead, so the array is the reliable signal; the markup check
 * covers clients that leave `<@...>` in the text.
 */
export function hasForeignMention({ mentions, rawContent, mentioned }) {
  if (mentioned) return false
  if (Array.isArray(mentions) && mentions.length > 0) return true
  return /<@!?[^>]+>/.test(String(rawContent ?? ''))
}
