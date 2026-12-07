/**
 * QQ 图文卡片（msg_type=8, card.type="tuwen"）的构造与校验。
 *
 * 官方文档要求：title 1–50 字符、description 1–200 字符，url 与 pic_url 必须是
 * https 且长度不超过 1024。这里在发送前就拦住，避免拿到 22006 / 40034008 这类
 * 含糊的远端错误。
 *
 * @module dsh-qq/cards
 */

const MAX_TITLE = 50
const MAX_DESCRIPTION = 200
const MAX_URL = 1024

function oneLine(text) {
  return String(text ?? '').replace(/[\r\n\t]+/g, ' ').replace(/\s+/g, ' ').trim()
}

function httpsUrl(value, label) {
  const url = String(value ?? '').trim()
  if (!url) throw new Error(`卡片 ${label} 不能为空`)
  if (url.length > MAX_URL) throw new Error(`卡片 ${label} 超过 ${MAX_URL} 字符`)
  if (!/^https:\/\//i.test(url)) throw new Error(`卡片 ${label} 必须是 https 链接`)
  return url
}

/**
 * Build the `card` object for msg_type=8.
 * @param {{ title: string, description: string, url: string, picUrl: string }} input
 */
export function buildTuwenCard({ title, description, url, picUrl }) {
  const cleanTitle = oneLine(title)
  const cleanDescription = oneLine(description)
  if (!cleanTitle) throw new Error('卡片 title 不能为空')
  if (cleanTitle.length > MAX_TITLE) throw new Error(`卡片 title 最多 ${MAX_TITLE} 个字符`)
  if (!cleanDescription) throw new Error('卡片 description 不能为空')
  if (cleanDescription.length > MAX_DESCRIPTION) throw new Error(`卡片 description 最多 ${MAX_DESCRIPTION} 个字符`)
  return {
    type: 'tuwen',
    content: {
      title: cleanTitle,
      description: cleanDescription,
      url: httpsUrl(url, 'url'),
      pic_url: httpsUrl(picUrl, 'picUrl'),
    },
  }
}
