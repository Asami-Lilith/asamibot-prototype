/**
 * Inline-image policy for outbound Markdown replies.
 *
 * QQ renders a Markdown image only for png/jpg. A gif shows its first frame,
 * and webp / avif / bmp / svg are not rendered at all, so those links have to
 * leave the text and be delivered as rich media (msg_type 7) instead.
 *
 * @module dsh-qq/reply-media
 */

/** Extensions QQ renders inside a Markdown image. */
export const INLINE_IMAGE_EXTS = new Set(['png', 'jpg', 'jpeg'])

/** `![alt](url "title")` — alt may already carry `#Wpx #Hpx`. */
const IMAGE_PATTERN = String.raw`!\[([^\]\n]*)\]\(\s*(<[^>\n]*>|[^)\s]+)(?:\s+(?:"[^"]*"|'[^']*'|\([^)]*\)))?\s*\)`

/** Lower-case extension of a URL path, or '' when there is none. */
export function imageExtFromUrl(url) {
  const raw = String(url ?? '').trim().replace(/^<|>$/g, '')
  try {
    const u = new URL(raw)
    const match = /\.([a-z0-9]{2,5})$/i.exec(u.pathname)
    return match ? match[1].toLowerCase() : ''
  } catch {
    const match = /\.([a-z0-9]{2,5})(?:[?#].*)?$/i.exec(raw)
    return match ? match[1].toLowerCase() : ''
  }
}

/** Whether an image alt text already pins its display size. */
export function hasImageSize(alt) {
  return /#\s*\d+\s*px/i.test(String(alt ?? ''))
}

/**
 * Whether QQ can render this URL inside Markdown as-is.
 *
 * png/jpg are the documented formats; `qqbot-media://` is QQ's own material
 * URL (returned by the media-images upload), which always renders and must not
 * be downloaded or re-uploaded.
 */
export function isInlineImageUrl(url) {
  const raw = String(url ?? '').trim()
  if (/^qqbot-media:\/\//i.test(raw)) return true
  return INLINE_IMAGE_EXTS.has(imageExtFromUrl(raw))
}

/** Collapse whitespace left behind when an image embed is removed. */
export function tidyText(text) {
  return String(text ?? '')
    .replace(/[ \t]+\n/g, '\n')
    .replace(/\n{3,}/g, '\n\n')
    .trim()
}

/**
 * Split a Markdown text into what stays inline (png/jpg) and the embeds that
 * must be delivered as rich media.
 *
 * Inline embeds are kept verbatim; non-inline ones are removed from the text
 * and returned so the caller can download and re-send them as attachments.
 * Blank lines left by the removal are collapsed.
 *
 * @param {string} text
 * @returns {{ text: string, media: Array<{ alt: string, url: string, ext: string, inline: boolean }> }}
 */
export function partitionImageEmbeds(text) {
  const source = String(text ?? '')
  const media = []
  let kept = ''
  let lastIndex = 0
  const re = new RegExp(IMAGE_PATTERN, 'g')
  let match
  while ((match = re.exec(source))) {
    kept += source.slice(lastIndex, match.index)
    const alt = (match[1] ?? '').trim()
    const url = match[2].replace(/^<|>$/g, '')
    const ext = imageExtFromUrl(url)
    const inline = isInlineImageUrl(url)
    media.push({ alt, url, ext, inline })
    if (inline) kept += match[0]
    lastIndex = match.index + match[0].length
  }
  kept += source.slice(lastIndex)
  return { text: tidyText(kept), media }
}

/**
 * Rewrite the inline png/jpg embeds that lack a size, using measured pixels.
 * @param {string} text
 * @param {Map<string, { width: number, height: number }>} sizes - keyed by URL.
 */
export function applyImageSizes(text, sizes) {
  if (!sizes?.size) return String(text ?? '')
  const re = new RegExp(IMAGE_PATTERN, 'g')
  let out = ''
  let lastIndex = 0
  let match
  while ((match = re.exec(String(text ?? '')))) {
    const alt = (match[1] ?? '').trim()
    const url = match[2].replace(/^<|>$/g, '')
    const size = sizes.get(url)
    if (!size) continue
    out += text.slice(lastIndex, match.index)
    out += `![${alt || '图片'} #${Math.round(size.width)}px #${Math.round(size.height)}px](${url})`
    lastIndex = match.index + match[0].length
  }
  out += text.slice(lastIndex)
  return out
}

/** Every Markdown image embed in the text, in order. */
export function listImageEmbeds(text) {
  const found = []
  const re = new RegExp(IMAGE_PATTERN, 'g')
  let match
  while ((match = re.exec(String(text ?? '')))) {
    found.push({
      alt: (match[1] ?? '').trim(),
      url: match[2].replace(/^<|>$/g, ''),
      raw: match[0],
      index: match.index,
    })
  }
  return found
}

/** One ordinary Markdown link, used when an embed cannot become an image. */
export function imageAsLink({ alt, url }) {
  const label = String(alt ?? '').replace(/[[\]\n\r]/g, ' ').trim() || '图片'
  return `[${label}](${url})`
}
