/**
 * Environment + config bootstrap shared by the plugin entry and the CLI
 * scripts. It loads the DSH `.env` file before resolving config so an
 * environment-only install (just QQ_BOT_APP_ID + QQ_BOT_SECRET) works.
 *
 * If the optional JSON config names its own `envFile`, that file is loaded
 * before credentials are resolved.
 *
 * @module dsh-qq/config/bootstrap
 */

import { configPathFor, defaultEnvFile, loadConfig, readConfigFile } from './index.js'
import { loadEnvFile } from './env.js'

/**
 * @param {object} [rowConfig] plugin row config (`configPath`).
 * @param {NodeJS.ProcessEnv} [env]
 * @returns {ReturnType<typeof loadConfig> & { envFile: { path: string, loaded: number, skipped: boolean } }}
 */
export function bootstrapConfig(rowConfig = {}, env = process.env) {
  const path = configPathFor(rowConfig, env)
  let fileConfig = null
  try {
    fileConfig = readConfigFile(path)
  } catch {
    // loadConfig() reports the parse error with the path context.
  }

  // Precedence: explicit DSH_QQ_ENV_FILE, then config.envFile, then $DSH_HOME/.env.
  const envFile = loadEnvFile(env.DSH_QQ_ENV_FILE || fileConfig?.envFile || defaultEnvFile(env))

  return { ...loadConfig(rowConfig, env), envFile }
}
