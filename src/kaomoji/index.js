/**
 * Curated kaomoji groups used by the `qq_kaomoji` tool.
 *
 * The data is a small, QQ-friendly subset of the FontVibe Kaomoji Dataset
 * (CC BY 4.0). It is deliberately bundled instead of loaded from npm: the full
 * corpus is ~610 MB of JS heap, while this file is a few KB. Group names are
 * our own; the source dataset's emotion labels were used to pick candidates.
 *
 * @module dsh-qq/kaomoji
 */

import { readFileSync } from 'node:fs'

const DATA = JSON.parse(readFileSync(new URL('./data.json', import.meta.url), 'utf8'))

export const KAOMOJI_SOURCE = Object.freeze({ ...DATA.source })
export const KAOMOJI_GROUPS = Object.freeze(
  Object.fromEntries(
    Object.entries(DATA.groups || {}).map(([id, group]) => [
      id,
      Object.freeze({
        label: String(group.label || id),
        when: String(group.when || ''),
        faces: Object.freeze([...(group.faces || [])]),
      }),
    ]),
  ),
)

export const KAOMOJI_GROUP_IDS = Object.freeze(Object.keys(KAOMOJI_GROUPS))

const MAX_COUNT = 8
const MAX_WIDTH = 20

const FORBIDDEN = /[\n\r\t\u0000-\u001f\u007f\u200b-\u200f\u202a-\u202e\u2060-\u206f\ufeff]/
const EMOJI = /[\u{1f000}-\u{1faff}\ufe0f\u200d\u{1f3fb}-\u{1f3ff}]/u
const RARE_SCRIPT = /[\u0530-\u058f\u10a0-\u10ff\u0b80-\u0bff\u0c00-\u0c7f\u0c80-\u0cff\u0d00-\u0d7f\u0d80-\u0dff\u0f00-\u0fff\u1000-\u109f\u1780-\u17ff\u1800-\u18af\u0900-\u097f\u0980-\u09ff\u0a00-\u0a7f\u0a80-\u0aff\u0b00-\u0b7f]/u

/** Display width, counting CJK/full-width glyphs as two columns. */
export function displayWidth(text) {
  let width = 0
  for (const char of String(text)) {
    if (/\p{M}/u.test(char)) continue
    const code = char.codePointAt(0)
    const wide = code >= 0x1100 && (
      code <= 0x115f
      || code === 0x2329
      || code === 0x232a
      || (code >= 0x2e80 && code <= 0xa4cf && code !== 0x303f)
      || (code >= 0xac00 && code <= 0xd7a3)
      || (code >= 0xf900 && code <= 0xfaff)
      || (code >= 0xfe30 && code <= 0xfe6f)
      || (code >= 0xff00 && code <= 0xff60)
      || (code >= 0xffe0 && code <= 0xffe6)
    )
    width += wide ? 2 : 1
  }
  return width
}

/**
 * Validate the bundled data. Returns a list of human-readable problems.
 * Exported so the check script and tests can use the same rules as the tool.
 */
export function validateKaomojiData(data = DATA) {
  const errors = []
  const seen = new Map()
  const groups = data?.groups
  if (!groups || typeof groups !== 'object') return ['groups is missing']
  for (const [groupId, group] of Object.entries(groups)) {
    if (!/^[a-z][a-z0-9-]*$/.test(groupId)) errors.push(`invalid group id: ${groupId}`)
    if (!group?.label) errors.push(`${groupId}: missing label`)
    if (!Array.isArray(group?.faces) || group.faces.length < 4) {
      errors.push(`${groupId}: expected at least 4 faces`)
      continue
    }
    for (const face of group.faces) {
      if (typeof face !== 'string' || !face.trim()) {
        errors.push(`${groupId}: empty face`)
        continue
      }
      if (FORBIDDEN.test(face)) errors.push(`${groupId}: control/zero-width character in ${face}`)
      if (EMOJI.test(face)) errors.push(`${groupId}: emoji in ${face}`)
      if (RARE_SCRIPT.test(face)) errors.push(`${groupId}: rare script in ${face}`)
      if (displayWidth(face) > MAX_WIDTH) errors.push(`${groupId}: too wide (${displayWidth(face)}): ${face}`)
      if (seen.has(face)) errors.push(`${groupId}: duplicate ${face} (also in ${seen.get(face)})`)
      else seen.set(face, groupId)
    }
  }
  return errors
}

const DATA_ERRORS = validateKaomojiData(DATA)
if (DATA_ERRORS.length > 0) {
  throw new Error(`invalid kaomoji data:\n${DATA_ERRORS.join('\n')}`)
}

/** Get one group by id, or undefined. */
export function getKaomojiGroup(groupId) {
  return KAOMOJI_GROUPS[String(groupId || '')]
}

/**
 * Pick `count` random, unique candidates from one emotion group.
 *
 * @param {object} options
 * @param {string} options.group - One of KAOMOJI_GROUP_IDS.
 * @param {number} [options.count=3] - 1..8 candidates.
 * @param {string[]} [options.exclude] - Faces already used; omitted when possible.
 * @param {() => number} [options.random] - Injectable RNG for tests.
 * @returns {{group: string, label: string, when: string, candidates: string[]}}
 */
export function pickKaomoji({ group, count = 3, exclude = [], random = Math.random } = {}) {
  const selected = getKaomojiGroup(group)
  if (!selected) {
    throw new Error(`unknown kaomoji group "${group}"; use one of: ${KAOMOJI_GROUP_IDS.join(', ')}`)
  }
  const requested = Number(count)
  if (!Number.isInteger(requested) || requested < 1 || requested > MAX_COUNT) {
    throw new Error(`count must be an integer from 1 to ${MAX_COUNT}`)
  }
  if (!Array.isArray(exclude) || exclude.some(item => typeof item !== 'string')) {
    throw new Error('exclude must be an array of strings')
  }

  const excluded = new Set(exclude.map(item => item.trim()).filter(Boolean))
  let pool = selected.faces.filter(face => !excluded.has(face))
  if (pool.length === 0) pool = [...selected.faces]

  const copy = [...pool]
  const limit = Math.min(requested, copy.length)
  for (let index = 0; index < limit; index += 1) {
    const remaining = copy.length - index
    const offset = Math.min(remaining - 1, Math.floor(Math.max(0, random()) * remaining))
    const pick = index + offset
    ;[copy[index], copy[pick]] = [copy[pick], copy[index]]
  }

  return {
    group: String(group),
    label: selected.label,
    when: selected.when,
    candidates: copy.slice(0, limit),
  }
}
