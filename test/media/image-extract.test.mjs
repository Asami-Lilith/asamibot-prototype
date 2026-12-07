import test from 'node:test'
import assert from 'node:assert/strict'

import { extractImageCandidates, resolveImageUrl } from '../../src/media/image-extract.js'

const PAGE = 'https://example.com/post/1'

test('prefers og:image over inline images', () => {
  const html = `
    <html><head>
      <meta property="og:image" content="/cover.jpg">
      <meta name="twitter:image" content="https://cdn.example.com/twitter.png">
    </head><body>
      <img src="/small-icon.png" width="32" height="32">
      <img src="https://cdn.example.com/photo.webp" width="1200" height="800">
    </body></html>`
  const found = extractImageCandidates(html, PAGE)
  assert.equal(found[0].url, 'https://example.com/cover.jpg')
  assert.equal(found[0].source, 'og:image')
  assert.ok(found.some(item => item.url === 'https://cdn.example.com/photo.webp'))
  assert.ok(!found.some(item => item.url.endsWith('small-icon.png')))
})

test('resolves relative references and drops unusable schemes', () => {
  assert.equal(resolveImageUrl('../a.png', 'https://example.com/x/y'), 'https://example.com/a.png')
  assert.equal(resolveImageUrl('data:image/png;base64,AAAA', PAGE), undefined)
  assert.equal(resolveImageUrl('/icon.svg', PAGE), undefined)
  assert.equal(resolveImageUrl('//cdn.example.com/a.jpg', PAGE), 'https://cdn.example.com/a.jpg')
})

test('reads srcset, data-src and JSON-LD', () => {
  const html = `
    <script type="application/ld+json">{"@type":"Article","image":["https://cdn.example.com/ld.png"]}</script>
    <img data-src="https://cdn.example.com/lazy.jpg" src="placeholder.gif" width="800" height="600">
    <img srcset="https://cdn.example.com/s.jpg 200w, https://cdn.example.com/l.jpg 1200w" width="640" height="480">`
  const urls = extractImageCandidates(html, PAGE).map(item => item.url)
  assert.ok(urls.includes('https://cdn.example.com/ld.png'))
  assert.ok(urls.includes('https://cdn.example.com/lazy.jpg'))
  assert.ok(urls.includes('https://cdn.example.com/l.jpg'))
  assert.ok(!urls.includes('placeholder.gif'))
})

test('caps the candidate list', () => {
  const html = Array.from({ length: 20 }, (_, i) => `<img src="/p${i}.jpg" width="500" height="400">`).join('')
  assert.equal(extractImageCandidates(html, PAGE, 4).length, 4)
})

test('parses direct image urls from a bing image page', async () => {
  const { parseBingImages } = await import('../../src/media/image-search-bing.js')
  const html = '<a m="{&quot;murl&quot;:&quot;https://pic.example.com/a.jpg&quot;,&quot;turl&quot;:&quot;x&quot;}"></a>'
    + '<a m="{&quot;murl&quot;:&quot;https://pic.example.com/b.jpg&quot;}"></a>'
    + '<a m="{&quot;murl&quot;:&quot;https://pic.example.com/a.jpg&quot;}"></a>'
  assert.deepEqual(parseBingImages(html), ['https://pic.example.com/a.jpg', 'https://pic.example.com/b.jpg'])
})
