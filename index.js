/**
 * DSH Host plugin entry for the QQ channel.
 *
 * The plugin is usable with environment variables alone:
 *
 *   QQ_BOT_APP_ID=...
 *   QQ_BOT_SECRET=...
 *
 * A JSON config file is optional and only needed for advanced setups
 * (multiple bots, TTS, Bangumi, ambient chat). See docs/CONFIG.md.
 *
 * @module dsh-qq
 */

import { constants as fsConstants, copyFileSync, existsSync, mkdirSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { bootstrapConfig } from './src/config/bootstrap.js'
import { defaultWorkspaceRoot, readConfigFile } from './src/config/index.js'
import { createLogger } from './src/logging.js'
import { QQRuntime } from './src/chat/runtime.js'
import { botWorkspacePath, safeSegment } from './src/chat/workspace.js'
import { AgentChannel } from './src/agent/channel.js'
import { registerAccountSearch } from './src/search-provider.js'
import { registerTools } from './src/chat/tools.js'
import { registerArcade } from './src/chat/arcade.js'

export const name = 'dsh-qq'
// sessionData is required by DSH >= 0.4 for seeding a new agent session with
// imported QQ history (agents.create() only accepts an empty session there).
export const inject = ['tools', 'agents', 'sessionData']

function loggerFor(ctx) {
  // DSH's logger sink is not always attached to the process streams (the sdk/web
  // profiles differ), so lifecycle lines also go to stdout/stderr for PM2. The
  // structured logger adds level labels, event names and per-bot/group limits.
  return createLogger({
    mirror: ctx.logger,
    level: process.env.DSH_QQ_LOG_LEVEL || (process.env.DSH_QQ_DEBUG ? 'debug' : 'info'),
  })
}

export { loadConfig } from './src/config/index.js'

function noEnabledQqBotError(error) {
  return typeof error === 'string' && error.startsWith('no enabled QQ bot:')
}

function arcadeWorkspaceRoot(configPath, rowConfig) {
  const envRoot = process.env.DSH_QQ_WORKSPACE_ROOT
  if (typeof envRoot === 'string' && envRoot.trim()) return envRoot.trim()
  if (typeof rowConfig?.workspaceRoot === 'string' && rowConfig.workspaceRoot.trim()) {
    return rowConfig.workspaceRoot.trim()
  }
  try {
    const fileConfig = readConfigFile(configPath)
    if (typeof fileConfig?.workspaceRoot === 'string' && fileConfig.workspaceRoot.trim()) {
      return fileConfig.workspaceRoot.trim()
    }
  } catch {}
  return defaultWorkspaceRoot()
}

const HARBOR_SKILL_SOURCE = fileURLToPath(new URL('./skills/qq-harbor/SKILL.md', import.meta.url))

function resolveBotWorkspace(workspaceRoot, botId) {
  if (typeof botId !== 'string' || botId.length === 0 || botId.length > 160) return undefined
  if (botId === '.' || botId === '..' || safeSegment(botId) !== botId) {
    return undefined
  }
  const root = resolve(workspaceRoot)
  const dir = resolve(botWorkspacePath(workspaceRoot, botId))
  return dirname(dir) === root ? dir : undefined
}

export function syncHarborSkills(workspaceRoot, bots, logger) {
  if (!workspaceRoot || !existsSync(HARBOR_SKILL_SOURCE)) {
    logger?.warn?.('[dsh-qq] bundled qq-harbor skill unavailable')
    return 0
  }
  let copied = 0
  for (const bot of Array.isArray(bots) ? bots : []) {
    const botDir = resolveBotWorkspace(workspaceRoot, bot?.id)
    if (!botDir) continue
    const target = join(botDir, '.dsh', 'skills', 'qq-harbor', 'SKILL.md')
    if (existsSync(target)) continue
    try {
      mkdirSync(dirname(target), { recursive: true })
      copyFileSync(HARBOR_SKILL_SOURCE, target, fsConstants.COPYFILE_EXCL)
      copied += 1
    } catch (error) {
      if (error?.code === 'EEXIST') continue
      logger?.warn?.(`[dsh-qq] cannot install qq-harbor skill: ${error?.message || error}`)
    }
  }
  return copied
}

export function apply(ctx, rowConfig = {}) {
  const logger = loggerFor(ctx)
  try {
    return applyInner(ctx, rowConfig, logger)
  } catch (error) {
    logger.error(`[dsh-qq] apply failed: ${error?.stack || error}`)
    throw error
  }
}

function applyInner(ctx, rowConfig, logger) {
  const { path, config, source, error, envFile } = bootstrapConfig(rowConfig)
  if (!config) {
    if (noEnabledQqBotError(error)) {
      const workspaceRoot = arcadeWorkspaceRoot(path, rowConfig)
      let bots = []
      try {
        const fileConfig = readConfigFile(path)
        if (Array.isArray(fileConfig?.bots)) bots = fileConfig.bots
      } catch {}
      syncHarborSkills(workspaceRoot, bots, logger)
      if (registerArcade(ctx, { workspaceRoot }, logger)) {
        logger.info('[dsh-qq] all QQ bots disabled; qq_arcade registered without starting the QQ gateway')
        return
      }
    }
    logger.error(`[dsh-qq] ${error}`)
    return
  }
  logger.configure(config.logging)

  const where = source === 'env' ? 'environment variables' : source === 'file+env' ? `${path} + environment` : path
  logger.info(`[dsh-qq] config ${where} (mode=${config.mode}, bots=${config.bots.length})`)
  logger.info(envFile.skipped
    ? `[dsh-qq] env file not found: ${envFile.path}`
    : `[dsh-qq] env file ${envFile.path}: loaded ${envFile.loaded} value(s)`)

  let runtime
  try {
    runtime = new QQRuntime({ config, logger })
  } catch (error) {
    logger.error(`[dsh-qq] invalid config: ${error?.stack || error}`)
    return
  }
  syncHarborSkills(runtime.workspaceRoot, config.bots, logger)

  ctx.effect(() => {
    runtime.start().catch(error => logger.error(`[dsh-qq] start failed: ${error?.message || error}`))
    return () => {
      void runtime.stop().catch(error => logger.error(`[dsh-qq] stop failed: ${error?.message || error}`))
    }
  }, 'dsh-qq.lifecycle()')

  if (config.mode === 'agent') {
    const channel = new AgentChannel({ ctx, runtime, config, logger })
    ctx.effect(() => () => channel.dispose(), 'dsh-qq.agent-channel()')
    logger.info('[dsh-qq] agent mode: one DSH session per QQ chat')
  }

  ctx.inject(['web'], webCtx => {
    if (config.search?.accountProvider === 'custom') {
      webCtx.effect(() => registerAccountSearch(webCtx, { logger }), 'dsh-qq.web-search()')
    }
    void webCtx.web.searchReady?.()
      .then(ready => logger.info(`[dsh-qq] web search ready: ${ready}`))
      .catch(error => logger.warn(`[dsh-qq] web search readiness check failed: ${error?.message || error}`))
  })

  registerTools(ctx, runtime, logger, config)
  registerArcade(ctx, runtime, logger)
  logger.info('[dsh-qq] plugin applied')

  return { runtime }
}
