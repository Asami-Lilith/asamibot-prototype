import assert from 'node:assert/strict'
import { test } from 'node:test'

import {
  KAOMOJI_GROUP_IDS,
  KAOMOJI_GROUPS,
  KAOMOJI_SOURCE,
  displayWidth,
  pickKaomoji,
  validateKaomojiData,
} from '../../src/kaomoji/index.js'

test('bundled kaomoji data is valid and every group has candidates', () => {
  assert.deepEqual(validateKaomojiData(), [])
  assert.ok(KAOMOJI_GROUP_IDS.length >= 8)
  for (const id of KAOMOJI_GROUP_IDS) {
    const group = KAOMOJI_GROUPS[id]
    assert.ok(group.label)
    assert.ok(group.faces.length >= 4)
    assert.equal(new Set(group.faces).size, group.faces.length)
  }
})

test('source keeps the CC BY 4.0 attribution text', () => {
  assert.equal(KAOMOJI_SOURCE.license, 'CC BY 4.0')
  assert.match(KAOMOJI_SOURCE.attribution, /FontVibe/)
  assert.match(KAOMOJI_SOURCE.attribution, /CC BY 4\.0/)
})

test('pick returns unique candidates from the requested group', () => {
  const picked = pickKaomoji({ group: 'shy', count: 4, random: () => 0.4 })
  assert.equal(picked.group, 'shy')
  assert.equal(picked.label, KAOMOJI_GROUPS.shy.label)
  assert.equal(picked.candidates.length, 4)
  assert.equal(new Set(picked.candidates).size, 4)
  for (const face of picked.candidates) assert.ok(KAOMOJI_GROUPS.shy.faces.includes(face))
})

test('exclude removes known faces and tolerates an all-excluded list', () => {
  const excluded = KAOMOJI_GROUPS.shy.faces.slice(0, 11)
  const picked = pickKaomoji({ group: 'shy', count: 1, exclude: excluded, random: () => 0 })
  assert.deepEqual(picked.candidates, [KAOMOJI_GROUPS.shy.faces[11]])

  const fallback = pickKaomoji({ group: 'shy', count: 2, exclude: KAOMOJI_GROUPS.shy.faces, random: () => 0 })
  assert.equal(fallback.candidates.length, 2)
})

test('invalid group, count or exclude are rejected', () => {
  assert.throws(() => pickKaomoji({ group: 'nope' }), /unknown kaomoji group/)
  assert.throws(() => pickKaomoji({ group: 'shy', count: 0 }), /count must be/)
  assert.throws(() => pickKaomoji({ group: 'shy', count: 9 }), /count must be/)
  assert.throws(() => pickKaomoji({ group: 'shy', exclude: 'x' }), /exclude must be/)
})

test('display width counts CJK and full-width glyphs as two columns', () => {
  assert.equal(displayWidth('(*/ω＼*)'), 8)
  assert.equal(displayWidth('(个_个)'), 7)
  assert.equal(displayWidth('Σ(°△°)'), 6)
})
