/**
 * DeepSeek account-backed web search.
 *
 * The shipped `deepseek-official` provider only reuses the signed-in account
 * token when the chat route itself is `deepseek-account`; this deployment chats
 * through `opencode-go`, where it insists on `DEEPSEEK_API_KEY`. This provider
 * always authenticates with the account grant (`x-dsh-auth-token`), so a
 * DeepSeek account login is enough and the search stays in the free
 * server-side `web_search` model turn.
 *
 * @module dsh-qq/search-provider
 */

const ENDPOINT = 'https://api.deepseek.com/anthropic/v1/messages'
const MODEL = 'deepseek-v4-flash'

function sourceOf(block) {
  if (!block || typeof block !== 'object') return null
  const url = typeof block.url === 'string' ? block.url : ''
  if (!url) return null
  return {
    url,
    ...typeof block.title === 'string' && block.title.length > 0 ? { title: block.title } : {},
    ...typeof block.page_age === 'string' && block.page_age.length > 0 ? { publishedAt: block.page_age } : {},
  }
}

/** Extract sources and answer text from one Anthropic Messages response. */
export function parseSearchResponse(payload, maxResults) {
  const sources = []
  const texts = []
  for (const block of payload?.content ?? []) {
    if (block?.type === 'text' && typeof block.text === 'string') texts.push(block.text)
    if (block?.type === 'web_search_tool_result' && Array.isArray(block.content)) {
      for (const item of block.content) {
        const source = sourceOf(item)
        if (source) sources.push(source)
      }
    }
  }
  const unique = []
  const seen = new Set()
  for (const source of sources) {
    if (seen.has(source.url)) continue
    seen.add(source.url)
    unique.push(source)
  }
  const limited = typeof maxResults === 'number' && maxResults > 0 ? unique.slice(0, maxResults) : unique
  const content = texts.join('\n').trim()
  return {
    sources: limited,
    ...content.length > 0 ? { content } : {},
    truncated: limited.length < unique.length,
  }
}

/**
 * Register the account search provider on `ctx.web`.
 * @returns the disposer, or undefined when the web service is absent.
 */
export function registerAccountSearch(ctx, { logger = console } = {}) {
  const web = ctx.get('web')
  if (!web) {
    logger.warn?.('[dsh-qq] ctx.web is unavailable; DeepSeek account search not registered')
    return undefined
  }

  const provider = {
    id: 'deepseek-account-search',
    title: 'DeepSeek account search',
    description: {
      en: 'DeepSeek server-side web search billed to the signed-in DeepSeek account; no per-search fee.',
      zh: '使用已登录 DeepSeek 账号的服务端网页搜索，不收单次搜索费。',
    },
    available: () => Boolean(ctx.get('deepseekAccount')),
    async ready() {
      const account = ctx.get('deepseekAccount')
      if (!account) return false
      try {
        const token = await account.resolveToken(ENDPOINT)
        return typeof token === 'string' && token.length > 0
      } catch {
        return false
      }
    },
    async search(request, signal) {
      const account = ctx.get('deepseekAccount')
      if (!account) throw new Error('DeepSeek account is not available')
      const token = await account.resolveToken(ENDPOINT)
      if (!token) throw new Error('DeepSeek account is not signed in')
      const response = await fetch(ENDPOINT, {
        method: 'POST',
        headers: {
          'x-dsh-auth-token': token,
          'anthropic-version': '2023-06-01',
          'content-type': 'application/json',
        },
        body: JSON.stringify({
          model: MODEL,
          max_tokens: 2048,
          messages: [{ role: 'user', content: request.query }],
          tools: [{
            type: 'web_search_20250305',
            name: 'web_search',
            max_uses: Math.max(1, Math.min(5, Number(request.maxResults) || 3)),
          }],
        }),
        signal,
      })
      const text = await response.text()
      if (!response.ok) {
        throw new Error(`DeepSeek search HTTP ${response.status}: ${text.slice(0, 300)}`)
      }
      let payload
      try { payload = JSON.parse(text) } catch { throw new Error('DeepSeek search returned non-JSON') }
      return parseSearchResponse(payload, request.maxResults)
    },
  }

  const dispose = web.registerSearchProvider(provider)
  logger.info?.('[dsh-qq] registered web search provider deepseek-account-search')
  return dispose
}
