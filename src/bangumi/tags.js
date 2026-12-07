/**
 * Tag normalization and synonyms for the Bangumi extension.
 *
 * The archive mixes simplified/traditional Chinese and Japanese spellings:
 * `黑髪`、`黒髪`、`棕髮`、`金色` all describe the same few colours. Tags are
 * canonicalised once at import time, and user words go through the same mapping
 * before fuzzy matching, so `金髪`、`金色`、`金发` all land on `金发`.
 *
 * @module dsh-qq/bangumi-tags
 */

const CHAR_MAP = [
  [/[髪髮]/g, '发'],
  [/黒/g, '黑'],
  [/銀/g, '银'],
  [/藍/g, '蓝'],
  [/[綠緑]/g, '绿'],
  [/紅/g, '红'],
  [/黃/g, '黄'],
]

/** Lowercase, collapse spaces and fold Japanese/traditional variants. */
export function normalizeTag(text) {
  let value = String(text ?? '').toLowerCase().replace(/\s+/g, ' ').trim()
  for (const [pattern, replacement] of CHAR_MAP) value = value.replace(pattern, replacement)
  return value
}

const HAIR = ['黑', '白', '金', '红', '银', '棕', '茶', '粉', '蓝', '青', '紫', '绿', '灰', '橙']
const EYE = HAIR

const GENERIC = new Map()
function register(canonical, terms) {
  for (const term of terms) GENERIC.set(normalizeTag(term), canonical)
}

register('黑发', ['黑发', '黑头发', '黑色头发', '黑髪', '黒髪'])
register('白发', ['白发', '白头发', '白色头发', '白髪'])
register('金发', ['金发', '金头发', '金色头发', '金髪', '金色'])
register('红发', ['红发', '红头发', '红色头发', '赤发', '赤髪'])
register('银发', ['银发', '银头发', '银色头发', '銀髪'])
register('棕发', ['棕发', '棕头发', '棕色头发', '茶发', '茶色头发', '棕髪'])
register('粉发', ['粉发', '粉头发', '粉色头发', '粉红头发'])
register('蓝发', ['蓝发', '蓝头发', '蓝色头发', '青发', '藍髪'])
register('紫发', ['紫发', '紫头发', '紫色头发'])
register('绿发', ['绿发', '绿头发', '绿色头发', '緑髪'])
register('灰发', ['灰发', '灰头发', '灰色头发'])
register('长发', ['长发', '长头发', '长髪', '长发色'])
register('短发', ['短发', '短头发', '短髪'])

for (const color of EYE) {
  register(`${color}瞳`, [`${color}瞳`, `${color}眼`, `${color}眼睛`, `${color}色眼睛`, `${color}色瞳`])
}

/** Canonical form of a generic tag word (used by the importer and query side). */
export function canonicalTag(text) {
  const value = normalizeTag(text)
  return GENERIC.get(value) ?? value
}

/** Canonical hair colour: `黑色`、`黑髪`、`纯白色`、`灰白` → `黑发` / `白发`. */
export function canonicalHairColor(text) {
  const value = normalizeTag(text)
  const mapped = GENERIC.get(value)
  if (mapped) return mapped
  const match = /^(.+?)(?:色|发|头发|髪)$/.exec(value)
  if (match && HAIR.includes(match[1])) return `${match[1]}发`
  const color = [...value].find(char => HAIR.includes(char))
  return color ? `${color}发` : value
}

/** Canonical eye colour: `绿色`、`绿瞳` → `绿瞳`. */
export function canonicalEyeColor(text) {
  const value = normalizeTag(text)
  const mapped = GENERIC.get(value)
  if (mapped) return mapped
  const match = /^(.+?)(?:色|瞳|眼|眼睛)$/.exec(value)
  if (match && EYE.includes(match[1])) return `${match[1]}瞳`
  const color = [...value].find(char => EYE.includes(char))
  return color ? `${color}瞳` : value
}
