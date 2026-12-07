/**
 * Small helpers for QQ Markdown messages (msg_type=2).
 *
 * QQ renders a deliberately limited subset: headings, emphasis, links, images,
 * ordered/unordered lists, quotes, horizontal rules and line breaks. Tables,
 * fenced code, mermaid and LaTeX are not rendered.
 *
 * @module dsh-qq/markdown
 */

/** Strip characters that would break an image alt text or a link label. */
export function markdownAlt(text, fallback = '图片') {
  const value = String(text ?? '').replace(/[[\]\n\r]/g, ' ').trim().slice(0, 60)
  return value || fallback
}

/**
 * Build the content of one image message: optional caption, blank line, image.
 * @param {{ text?: string, url: string, width?: number, height?: number }} options
 * @returns {string}
 */
export function markdownImageContent({ text, url, width, height }) {
  const size = width && height ? ` #${Math.round(width)}px #${Math.round(height)}px` : ''
  const image = `![${markdownAlt(text)}${size}](${url})`
  const caption = String(text ?? '').trim()
  return caption ? `${caption}\n\n${image}` : image
}

/**
 * Classify an image URL for delivery purposes.
 *
 * QQ renders Markdown images only for png/jpg; a gif shows its first frame and
 * an svg does not load at all, so both must take the rich-media route (or be
 * rejected).
 * @param {string} url
 * @returns {'gif' | 'svg' | 'static'}
 */
export function classifyImageUrl(url) {
  const path = String(url ?? '').split(/[?#]/)[0].toLowerCase()
  if (path.endsWith('.gif')) return 'gif'
  if (path.endsWith('.svg')) return 'svg'
  return 'static'
}
