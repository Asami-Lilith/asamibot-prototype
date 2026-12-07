#!/usr/bin/env node
/**
 * Validate the bundled kaomoji groups without starting the bot.
 * Run with `npm run kaomoji:check`.
 */

import {
  KAOMOJI_GROUP_IDS,
  KAOMOJI_GROUPS,
  KAOMOJI_SOURCE,
  validateKaomojiData,
} from '../src/kaomoji/index.js'

const errors = validateKaomojiData()
if (errors.length > 0) {
  console.error(`kaomoji data invalid (${errors.length}):`)
  for (const error of errors) console.error(`- ${error}`)
  process.exit(1)
}

const total = KAOMOJI_GROUP_IDS.reduce((sum, id) => sum + KAOMOJI_GROUPS[id].faces.length, 0)
console.log(`kaomoji data ok: ${KAOMOJI_GROUP_IDS.length} groups, ${total} faces`)
console.log(`source: ${KAOMOJI_SOURCE.attribution}`)
for (const id of KAOMOJI_GROUP_IDS) {
  const group = KAOMOJI_GROUPS[id]
  console.log(`- ${id.padEnd(6)} ${String(group.faces.length).padStart(2)}  ${group.label}`)
}
