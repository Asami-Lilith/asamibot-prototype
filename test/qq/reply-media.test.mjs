import test from 'node:test'
import assert from 'node:assert/strict'

import {
  applyImageSizes,
  hasImageSize,
  imageAsLink,
  imageExtFromUrl,
  isInlineImageUrl,
  listImageEmbeds,
  partitionImageEmbeds,
  tidyText,
} from '../../src/qq/reply-media.js'

test('reads the extension from a URL path, ignoring query and fragment', () => {
  assert.equal(imageExtFromUrl('https://a.com/x/y.PNG?raw=1'), 'png')
  assert.equal(imageExtFromUrl('https://a.com/x/y.webp#x'), 'webp')
  assert.equal(imageExtFromUrl('https://a.com/noext'), '')
  assert.equal(imageExtFromUrl('not a url'), '')
  assert.equal(imageExtFromUrl('<https://a.com/y.gif>'), 'gif')
})

test('detects an already sized alt text', () => {
  assert.equal(hasImageSize('猫 #300px #200px'), true)
  assert.equal(hasImageSize('猫 # 300 px'), true)
  assert.equal(hasImageSize('猫'), false)
})

test('keeps png/jpg embeds inline and pulls everything else out', () => {
  const text = [
    '给你找了两张：',
    '',
    '![猫 #208px #320px](https://a.com/cat.png)',
    '![动图](https://a.com/loop.gif?x=1)',
    '![腰子](https://a.com/x.webp)',
    '还有 [普通链接](https://a.com/page)',
  ].join('\n')
  const { text: kept, media } = partitionImageEmbeds(text)
  assert.match(kept, /cat\.png/)
  assert.doesNotMatch(kept, /loop\.gif/)
  assert.doesNotMatch(kept, /x\.webp/)
  assert.match(kept, /\[普通链接\]\(https:\/\/a\.com\/page\)/)
  assert.deepEqual(media.map(item => [item.url, item.ext, item.inline]), [
    ['https://a.com/cat.png', 'png', true],
    ['https://a.com/loop.gif?x=1', 'gif', false],
    ['https://a.com/x.webp', 'webp', false],
  ])
})

test('collapses the blank lines left by removed embeds', () => {
  assert.equal(tidyText('a\n\n\n\nb'), 'a\n\nb')
  assert.equal(tidyText('a  \n b '), 'a\n b')
  assert.equal(tidyText('   '), '')
})

test('lists every embed with its index and raw form', () => {
  const text = '前 ![一](https://a.com/1.png) 中 ![二](https://a.com/2.webp) 后'
  const found = listImageEmbeds(text)
  assert.equal(found.length, 2)
  assert.equal(found[0].alt, '一')
  assert.equal(found[1].url, 'https://a.com/2.webp')
  assert.equal(text.slice(found[1].index, found[1].index + found[1].raw.length), found[1].raw)
})

test('rewrites only the embeds that have a measured size', () => {
  const text = '![猫](https://a.com/cat.png) ![狗](https://a.com/dog.jpg)'
  const sized = applyImageSizes(text, new Map([['https://a.com/cat.png', { width: 320, height: 208 }]]))
  assert.equal(sized, '![猫 #320px #208px](https://a.com/cat.png) ![狗](https://a.com/dog.jpg)')
  assert.equal(applyImageSizes(text, new Map()), text)
})

test('turns an unsupported embed into a plain link', () => {
  assert.equal(imageAsLink({ alt: '图 [x]', url: 'https://a.com/x.svg' }), '[图  x](https://a.com/x.svg)')
  assert.equal(imageAsLink({ alt: '', url: 'https://a.com/x.svg' }), '[图片](https://a.com/x.svg)')
})

test('treats qqbot-media material URLs as inline images', () => {
  assert.equal(isInlineImageUrl('qqbot-media://image/v1/abc'), true)
  assert.equal(isInlineImageUrl('https://a.com/x.png'), true)
  assert.equal(isInlineImageUrl('https://a.com/x.webp'), false)
  const { text, media } = partitionImageEmbeds('图：![猫](qqbot-media://image/v1/abc)')
  assert.equal(media[0].inline, true)
  assert.match(text, /qqbot-media:\/\/image\/v1\/abc/)
})
