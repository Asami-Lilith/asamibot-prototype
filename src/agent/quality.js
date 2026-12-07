/**
 * Cheap sanity check for model output before it reaches a QQ chat.
 *
 * Sampling at a high temperature on a non-thinking route occasionally degenerates
 * into byte-level junk (`U+FFFD`) or a soup of unrelated scripts. Both are cheap
 * to detect and pointless to send, so the channel drops such a reply and asks the
 * agent once for a fresh one.
 *
 * @module dsh-qq/quality
 */

const REPLACEMENT = /\uFFFD/

// Scripts that never appear in this bot's normal Chinese replies in bulk.
const FOREIGN_SCRIPTS = [
  /[\u0400-\u04FF]/g, // Cyrillic
  /[\u0590-\u05FF]/g, // Hebrew
  /[\u0600-\u06FF]/g, // Arabic
  /[\u0E00-\u0E7F]/g, // Thai
  /[\uAC00-\uD7AF]/g, // Hangul
]
const CJK = /[\u4E00-\u9FFF]/g

/**
 * Decide whether one assistant reply looks like sampling garbage.
 * @param {string} text - assembled assistant text.
 * @returns {{ garbled: boolean, reason?: 'replacement' | 'script-soup' }}
 */
export function inspectReply(text) {
  const value = String(text ?? '')
  if (value.length === 0) return { garbled: false }
  if (REPLACEMENT.test(value)) return { garbled: true, reason: 'replacement' }

  let foreign = 0
  for (const pattern of FOREIGN_SCRIPTS) foreign += (value.match(pattern) ?? []).length
  const cjk = (value.match(CJK) ?? []).length
  // A short reply may legitimately quote a foreign word; the degenerate case is
  // a run of foreign script that equals or outweighs the Chinese around it.
  if (foreign >= 5 && cjk < foreign * 2) return { garbled: true, reason: 'script-soup' }
  return { garbled: false }
}

const META_ACK = /^[\s（(【\[]*(?:(?:已|我)?\s*(?:回复|发送|回话|处理|发完|送达|通知)(?:了|完毕|完成|好)?|(?:结束回合|回合结束|结束|保持沉默|沉默|不回复|不发言|略|无))\s*[）)】\]]*[。.!！~～]?$/u

/**
 * Whether a reply is just a delivery receipt ("已回复。", "（已发送）").
 *
 * These are the model commenting on its own tool call; sending them shows the
 * user a pointless second message, so both the auto-send path and the QQ tools
 * drop them.
 * @param {string} text
 * @returns {boolean}
 */
export function isMetaAck(text) {
  return META_ACK.test(String(text ?? '').trim())
}

/**
 * Normalize text for duplicate detection: drop whitespace, punctuation and emoji
 * so a reworded copy of the same sentence still compares as similar.
 * @param {string} text
 * @returns {string}
 */
export function normalizeForCompare(text) {
  return String(text ?? '')
    .toLowerCase()
    .replace(/[\s\p{P}\p{S}]+/gu, '')
}

/** Dice coefficient over character bigrams. */
export function similarity(a, b) {
  const left = normalizeForCompare(a)
  const right = normalizeForCompare(b)
  if (!left || !right) return 0
  if (left === right) return 1
  if (Math.min(left.length, right.length) < 6) return 0
  const grams = new Map()
  for (let i = 0; i < left.length - 1; i++) {
    const gram = left.slice(i, i + 2)
    grams.set(gram, (grams.get(gram) ?? 0) + 1)
  }
  let hits = 0
  for (let i = 0; i < right.length - 1; i++) {
    const gram = right.slice(i, i + 2)
    const count = grams.get(gram) ?? 0
    if (count > 0) {
      grams.set(gram, count - 1)
      hits += 1
    }
  }
  return (2 * hits) / ((left.length - 1) + (right.length - 1))
}

/**
 * Whether two outbound messages are effectively the same reply.
 * @param {string} a
 * @param {string} b
 * @param {number} [threshold]
 */
export function isDuplicateReply(a, b, threshold = 0.82) {
  return similarity(a, b) >= threshold
}
