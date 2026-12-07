/**
 * Search → page → image pipeline.
 *
 * DeepSeek search answers with pages, so this module turns each page into ranked
 * image candidates and then downloads a bounded number of them into the bot's
 * `tmp/images` cache. The model reads a cached file before sending, which is the
 * only reliable way to avoid posting icons, placeholders or unrelated pictures.
 *
 * @module dsh-qq/image-pipeline
 */

import { downloadImage, fetchPage } from './image-fetch.js'
import { extractImageCandidates } from './image-extract.js'
import { bingImageSearch } from './image-search-bing.js'

const MAX_PAGES = 5
const MAX_ATTEMPTS = 8

/**
 * Gather image candidates for one query or page.
 * @param {object} options
 * @param {string} [options.query] - search phrase.
 * @param {string} [options.pageUrl] - page to extract from instead of searching.
 * @param {number} [options.limit] - candidates to keep.
 * @param {(query: string, max: number, signal?: AbortSignal) => Promise<{sources?: {url?: string}[]}>} [options.search]
 * @param {AbortSignal} [options.signal]
 * @returns {Promise<{ candidates: object[], pages: string[], failures: object[] }>}
 */
export async function collectCandidates({ query, pageUrl, limit = 6, search, signal }) {
  const pages = []
  if (pageUrl) {
    pages.push(pageUrl)
  } else if (search && query) {
    const result = await search(query, MAX_PAGES, signal)
    for (const source of result?.sources ?? []) {
      if (source?.url) pages.push(source.url)
    }
  }

  const candidates = []
  const failures = []
  const seen = new Set()
  for (const page of pages.slice(0, MAX_PAGES)) {
    try {
      const fetched = await fetchPage(page, { signal })
      for (const candidate of extractImageCandidates(fetched.html, fetched.url, 8)) {
        if (seen.has(candidate.url)) continue
        seen.add(candidate.url)
        candidates.push({ ...candidate, pageUrl: fetched.url })
      }
    } catch (error) {
      failures.push({ url: page, error: error?.message || String(error) })
    }
    if (candidates.length >= limit * 4) break
  }

  // Page extraction is the primary path (it follows the DeepSeek search result
  // the model would have cited), but it fails on JS-only or 403 pages. A Bing
  // image search then supplies direct image URLs for the same phrase.
  if (query && candidates.length < limit * 2) {
    try {
      const direct = await bingImageSearch(query, { limit: limit * 3, signal })
      for (const url of direct) {
        if (seen.has(url)) continue
        seen.add(url)
        candidates.push({ url, score: 50, source: 'bing', pageUrl: 'https://cn.bing.com/images/search' })
      }
    } catch (error) {
      failures.push({ url: 'bing-images', error: error?.message || String(error) })
    }
  }

  return { candidates: candidates.slice(0, limit * 3), pages, failures }
}

/**
 * Download candidates until `limit` images are cached.
 * @returns {Promise<{ images: object[], skipped: object[] }>}
 */
export async function downloadCandidates({ candidates, cache, limit = 3, signal }) {
  const images = []
  const skipped = []
  let attempts = 0
  for (const candidate of candidates) {
    if (images.length >= limit || attempts >= MAX_ATTEMPTS) break
    attempts += 1
    try {
      const downloaded = await downloadImage(candidate.url, { signal })
      const stored = cache.put({
        data: downloaded.data,
        ext: downloaded.ext,
        url: candidate.url,
        pageUrl: candidate.pageUrl,
      })
      images.push({
        path: stored.path,
        bytes: stored.bytes,
        contentType: downloaded.contentType || `image/${downloaded.ext === 'jpg' ? 'jpeg' : downloaded.ext}`,
        imageUrl: candidate.url,
        pageUrl: candidate.pageUrl,
      })
    } catch (error) {
      skipped.push({ url: candidate.url, error: error?.message || String(error) })
    }
  }
  return { images, skipped }
}
