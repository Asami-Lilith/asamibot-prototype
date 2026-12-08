/**
 * Runtime configuration for the QQ channel.
 *
 * A JSON file is optional. The zero-config path is two environment variables:
 *
 *   QQ_BOT_APP_ID=...
 *   QQ_BOT_SECRET=...
 *
 * The file stays available for advanced setups (multiple bots, TTS, Bangumi,
 * ambient chat). Environment variables always win over file values, and bot
 * secrets are never written back to disk by this module.
 *
 * @module dsh-qq/config
 */

import { existsSync, readFileSync } from 'node:fs'
import { homedir } from 'node:os'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const APP_ID_KEYS = ['QQ_BOT_APP_ID', 'DSH_QQ_APP_ID', 'QQ_APP_ID']
const DEFAULT_AIGENGTU_ROOT = resolve(fileURLToPath(new URL('../../', import.meta.url)), '..', 'aigengtu_deepseek_archive')
const SECRET_KEYS = ['QQ_BOT_SECRET', 'DSH_QQ_APP_SECRET', 'QQ_APP_SECRET']

function firstEnv(env, keys) {
  for (const key of keys) {
    const value = env?.[key]
    if (typeof value === 'string' && value.trim()) return value.trim()
  }
  return ''
}

/** DSH home directory (`$DSH_HOME`, default `~/.dsh`). */
export function dshHome(env = process.env) {
  return env?.DSH_HOME?.trim() || join(homedir(), '.dsh')
}

export function defaultConfigPath(env = process.env) {
  return join(dshHome(env), 'qq', 'config.json')
}

export function defaultWorkspaceRoot(env = process.env) {
  return join(dshHome(env), 'qq', 'workspaces')
}

export function defaultStateDir(env = process.env) {
  return join(dshHome(env), 'qq', 'state')
}

export function defaultEnvFile(env = process.env) {
  return join(dshHome(env), '.env')
}

/** Build one bot config from environment variables, or null when neither credential is set. */
export function botFromEnv(env = process.env) {
  const appId = firstEnv(env, APP_ID_KEYS)
  const secret = firstEnv(env, SECRET_KEYS)
  if (!appId && !secret) return null
  return {
    id: env?.QQ_BOT_ID?.trim() || env?.DSH_QQ_BOT_ID?.trim() || 'qq',
    name: env?.QQ_BOT_NAME?.trim() || env?.DSH_QQ_BOT_NAME?.trim() || 'QQ Bot',
    appId,
    secret,
    enabled: true,
  }
}

function resolveBot(raw, index, { env, allowEnvFallback }) {
  const bot = { ...(raw || {}) }
  const fallback = allowEnvFallback ? botFromEnv(env) : null
  if (!bot.id) bot.id = fallback?.id || (index === 0 ? 'qq' : `bot${index + 1}`)
  if (!bot.name) bot.name = fallback?.name || bot.id
  if (!bot.appId && fallback?.appId) bot.appId = fallback.appId
  if (!bot.secret) {
    if (bot.secretEnv && env?.[bot.secretEnv]) bot.secret = String(env[bot.secretEnv]).trim()
    else if (fallback?.secret) bot.secret = fallback.secret
  }
  return bot
}

/**
 * Merge file config with environment overrides and resolve bot credentials.
 *
 * Throws with a user-facing message (never containing a secret value) when no
 * enabled bot can be built.
 */
export function normalizeConfig(fileConfig, env = process.env, { path = defaultConfigPath(env) } = {}) {
  let source = fileConfig ? 'file' : 'env'
  const config = { ...(fileConfig || {}) }

  config.mode = String(env?.DSH_QQ_MODE || config.mode || 'agent').toLowerCase()
  if (!['agent', 'echo', 'observe'].includes(config.mode)) {
    throw new Error(`invalid DSH_QQ_MODE "${config.mode}"; use agent, echo or observe`)
  }
  config.workspaceRoot = env?.DSH_QQ_WORKSPACE_ROOT || config.workspaceRoot || defaultWorkspaceRoot(env)
  config.stateDir = env?.DSH_QQ_STATE_DIR || config.stateDir || defaultStateDir(env)
  config.envFile = env?.DSH_QQ_ENV_FILE || config.envFile || defaultEnvFile(env)

  config.agent = { ...(config.agent || {}) }
  if (env?.DSH_QQ_PROVIDER) config.agent.provider = env.DSH_QQ_PROVIDER
  if (env?.DSH_QQ_MODEL) config.agent.model = env.DSH_QQ_MODEL

  config.kaomoji = { enabled: true, ...(config.kaomoji || {}) }
  config.aigengtu = { enabled: true, archiveRoot: DEFAULT_AIGENGTU_ROOT, ...(config.aigengtu || {}) }
  if (!config.aigengtu.archiveRoot) config.aigengtu.archiveRoot = DEFAULT_AIGENGTU_ROOT
  if (env?.DSH_QQ_AIGENGTU_ARCHIVE) config.aigengtu.archiveRoot = env.DSH_QQ_AIGENGTU_ARCHIVE

  const fromEnv = botFromEnv(env)
  let bots = Array.isArray(config.bots) ? config.bots : []
  if (bots.length === 0) {
    if (!fromEnv) {
      throw new Error(
        `no QQ bot configured: set QQ_BOT_APP_ID and QQ_BOT_SECRET`
        + ` (or create ${path} from config.example.json)`,
      )
    }
    bots = [fromEnv]
    source = fileConfig ? 'file+env' : 'env'
  } else {
    bots = bots.map((bot, index) => resolveBot(bot, index, { env, allowEnvFallback: bots.length === 1 }))
    if (fromEnv && bots.length === 1) source = 'file+env'
  }

  const enabled = bots.filter(bot => bot.enabled !== false)
  if (enabled.length === 0) throw new Error('no enabled QQ bot: set "enabled": true on at least one bot')
  const missing = enabled.filter(bot => !bot.appId || !bot.secret).map(bot => bot.id)
  if (missing.length > 0) {
    throw new Error(`missing appId/secret for bot(s): ${missing.join(', ')}; set QQ_BOT_APP_ID and QQ_BOT_SECRET`)
  }
  const ids = new Set()
  for (const bot of bots) {
    if (ids.has(bot.id)) throw new Error(`duplicate bot id "${bot.id}" in config`)
    ids.add(bot.id)
  }

  config.bots = bots
  return { config, source }
}

/** Resolve the optional config file path for one row/environment. */
export function configPathFor(rowConfig = {}, env = process.env) {
  return String(rowConfig?.configPath || '').trim()
    || env?.DSH_QQ_CONFIG?.trim()
    || defaultConfigPath(env)
}

/** Read the optional config file, or null when it does not exist. */
export function readConfigFile(path) {
  if (!existsSync(path)) return null
  return JSON.parse(readFileSync(path, 'utf8'))
}

/**
 * Read the optional config file and normalize it.
 * @returns {{ path: string, config: object | null, source: string, error: string | null }}
 */
export function loadConfig(rowConfig = {}, env = process.env) {
  const path = configPathFor(rowConfig, env)

  let fileConfig = null
  if (existsSync(path)) {
    try {
      fileConfig = readConfigFile(path)
    } catch (error) {
      return { path, config: null, source: 'file', error: `cannot parse ${path}: ${error.message}` }
    }
  }

  try {
    const { config, source } = normalizeConfig(fileConfig, env, { path })
    return { path, config, source, error: null }
  } catch (error) {
    return { path, config: null, source: fileConfig ? 'file' : 'env', error: error.message }
  }
}
