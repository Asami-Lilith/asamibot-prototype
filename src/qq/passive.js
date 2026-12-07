/**
 * Passive-reply window bookkeeping.
 *
 * QQ accepts a reply that quotes an inbound `msg_id` for 60 minutes after that
 * message (OpenAPI v2 发送群聊消息 / 发送单聊消息). The agent sometimes reaches
 * back into history and reuses an old id, which the API rejects with
 * `请求参数msg_id无效或越权`. Tracking arrival time turns that 400 into an
 * ordinary active message instead.
 *
 * @module dsh-qq/passive
 */

/** QQ's passive-reply window: 60 minutes per the v2 send-message docs. */
export const PASSIVE_WINDOW_MS = 60 * 60 * 1000

/** Leave headroom for upload + network latency before the window closes. */
export const PASSIVE_MARGIN_MS = 30 * 1000

/**
 * Decide whether a `replyToMsgId` is still usable.
 * @param {string | undefined} msgId - id the caller wants to quote.
 * @param {Map<string, number>} seenAt - inbound id → arrival timestamp.
 * @param {number} [now] - current timestamp.
 * @returns {string | undefined} the id when it is fresh, otherwise undefined.
 */
export function passiveTarget(msgId, seenAt, now = Date.now()) {
  if (!msgId) return undefined
  const key = String(msgId)
  const at = seenAt.get(key)
  if (at === undefined) return undefined
  if (now - at > PASSIVE_WINDOW_MS - PASSIVE_MARGIN_MS) return undefined
  return key
}

/**
 * Record one inbound id, dropping entries that can no longer be replied to.
 * @param {Map<string, number>} seenAt - inbound id → arrival timestamp.
 * @param {string | undefined} msgId - id to record.
 * @param {number} [now] - current timestamp.
 */
export function rememberInbound(seenAt, msgId, now = Date.now()) {
  if (!msgId) return
  seenAt.set(String(msgId), now)
  if (seenAt.size <= 64) return
  for (const [key, at] of seenAt) {
    if (now - at > PASSIVE_WINDOW_MS) seenAt.delete(key)
  }
}

/**
 * Choose the id a send should quote.
 *
 * A caller-supplied id wins when it is still fresh; otherwise the chat's most
 * recent inbound id is used, so tool sends stay passive even when the model
 * omits (or guesses) `replyToMsgId`. QQ group bots without active-message
 * permission depend on this.
 * @param {Map<string, number>} seenAt - inbound id → arrival timestamp.
 * @param {{ msgId?: string } | undefined} lastInbound - newest inbound id of the chat.
 * @param {string | undefined} msgId - caller-supplied id.
 * @param {number} [now] - current timestamp.
 * @returns {string | undefined} a fresh id, or undefined for an active message.
 */
export function resolveReplyId(seenAt, lastInbound, msgId, now = Date.now()) {
  return passiveTarget(msgId, seenAt, now) ?? passiveTarget(lastInbound?.msgId, seenAt, now)
}
