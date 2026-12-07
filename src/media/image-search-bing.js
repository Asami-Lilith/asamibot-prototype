/**
 * Bing image search fallback.
 *
 * Page extraction only works when a page declares its images (news, wikis,
 * most portals do). When it does not — or when the search result is a page a
 * bot cannot read — this fallback asks Bing's image search for direct image
 * URLs. It is a plain HTML fetch, no API key.
 *
 * @module dsh-qq/image-search-bing
 */

import { fetchPage } from './image-fetch.js'

const BING_IMAGES = 'https://cn.bing.com/images/search'

/** Pull direct image URLs out of a Bing image-search page. */
export function parseBingImages(html, limit = 8) {
  const urls = []
  const seen = new Set()
  for (const match of String(html ?? '').matchAll(/murl&quot;:&quot;(https?:\/\/[^&]+?)&quot;/g)) {
    const url = match[1].replace(/\\\//g, '/')
    if (!/^https?:\/\//.test(url) || /[<>\s]/.test(url) || seen.has(url)) continue
    seen.add(url)
    urls.push(url)
    if (urls.length >= limit) break
  }
  return urls
}

/**
 * Search Bing images for direct image URLs.
 * @returns {Promise<string[]>}
 */
export async function bingImageSearch(query, { limit = 8, signal } = {}) {
  const url = `${BING_IMAGES}?q=${encodeURIComponent(query)}&form=HDRSC2&first=1`
  const page = await fetchPage(url, { signal })
  return parseBingImages(page.html, limit)
}
