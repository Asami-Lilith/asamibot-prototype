#!/usr/bin/env node
/**
 * Plug-and-play check: resolve config, print non-secret settings, and verify
 * each enabled bot's appId/secret against the QQ token endpoint.
 *
 *   npm run doctor
 *
 * Secrets are never printed; only the first characters of the appId are shown.
 */

import { bootstrapConfig } from '../src/config/bootstrap.js'

const TOKEN_URL = 'https://bots.qq.com/app/getAppAccessToken'

function mask(value) {
  const text = String(value ?? '')
  if (text.length <= 6) return '*'.repeat(text.length)
  return `${text.slice(0, 4)}…${text.slice(-2)}`
}

const { path, config, source, error, envFile } = bootstrapConfig()
if (!config) {
  console.error(`[doctor] ${error}`)
  process.exit(1)
}

console.log(`[doctor] config        ${source === 'env' ? 'environment variables' : path}`)
console.log(`[doctor] env file      ${envFile.skipped ? '(none)' : envFile.path}`)
console.log(`[doctor] mode          ${config.mode}`)
console.log(`[doctor] workspaceRoot ${config.workspaceRoot}`)
console.log(`[doctor] stateDir      ${config.stateDir}`)

let failed = 0
for (const bot of config.bots) {
  if (bot.enabled === false) {
    console.log(`[doctor] bot ${bot.id}: disabled`)
    continue
  }
  console.log(`[doctor] bot ${bot.id}: appId=${mask(bot.appId)} secret=${bot.secret ? 'set' : 'MISSING'}`)
  try {
    const response = await fetch(TOKEN_URL, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ appId: bot.appId, clientSecret: bot.secret }),
      signal: AbortSignal.timeout(10_000),
    })
    const text = await response.text()
    let body = {}
    try { body = JSON.parse(text) } catch { body = {} }
    if (!response.ok || !body.access_token) {
      failed++
      console.error(`[doctor] bot ${bot.id}: token request failed (${response.status}) ${text.slice(0, 200)}`)
    } else {
      console.log(`[doctor] bot ${bot.id}: token ok (expires in ${body.expires_in || '?'}s)`)
    }
  } catch (error) {
    failed++
    console.error(`[doctor] bot ${bot.id}: ${error?.message || error}`)
  }
}

if (failed > 0) process.exit(1)
console.log('[doctor] ok')
