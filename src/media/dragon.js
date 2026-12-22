/**
 * DragonCanFly bridge (one configured bot only).
 *
 * The dragon meme generator is a trained Python package with an image library
 * and Pillow compositing; it stays where it is and the plugin shells out to it.
 * The tool is registered globally but refuses to run outside the GM workspace,
 * so other bots cannot call it.
 *
 * @module dsh-qq/dragon
 */

import { spawn } from 'node:child_process'
import { mkdirSync } from 'node:fs'
import { isAbsolute, join, relative, sep } from 'node:path'

/**
 * Read the working directory of one agent session.
 *
 * DSH exposes it as `session.header.cwd`; older shapes used `session.meta.cwd`,
 * and reading the wrong one silently disabled the workspace guard.
 * @param {object | undefined} session - agent session.
 * @returns {string | undefined}
 */
export function sessionCwd(session) {
  const header = session?.header
  if (header && typeof header.cwd === 'string' && header.cwd) return header.cwd
  const meta = session?.meta
  if (meta && typeof meta.cwd === 'string' && meta.cwd) return meta.cwd
  return undefined
}

function workspaceRelativePath(root, cwd) {
  const path = relative(root, cwd)
  // On Windows, a different drive yields an absolute path.
  if (isAbsolute(path) || path === '..' || path.startsWith(`..${sep}`)) return undefined
  return path
}

/**
 * Derive the bot id from a session cwd inside the workspace root.
 * @param {string | undefined} cwd - calling agent's session cwd.
 * @param {string} workspaceRoot - configured workspace root.
 * @returns {string | undefined} the first path segment, when the cwd is inside.
 */
export function botIdFromWorkspace(cwd, workspaceRoot) {
  if (!cwd || !workspaceRoot) return undefined
  return workspaceRelativePath(workspaceRoot, cwd)?.split(sep)[0] || undefined
}

/**
 * Whether one agent workspace is the bot workspace this feature belongs to.
 * @param {string | undefined} cwd - the calling agent's session cwd.
 * @param {{ workspaceRoot: string, botId: string }} scope - configured scope.
 * @returns {boolean}
 */
export function isDragonWorkspace(cwd, scope) {
  if (!cwd || !scope?.workspaceRoot || !scope?.botId) return false
  return workspaceRelativePath(join(scope.workspaceRoot, scope.botId), cwd) !== undefined
}

/**
 * Render one dragon meme through the Python package.
 * @param {object} options
 * @param {string} options.text - caption used to pick the image and draw text.
 * @param {object} options.config - dragon config (pythonPath, scriptPath, dataDir, packageSrc).
 * @param {string} options.outDir - directory for the PNG.
 * @param {AbortSignal} [options.signal]
 * @returns {Promise<{ path: string }>}
 */
export async function renderDragon({ text, config, outDir, signal }) {
  const python = config.pythonPath || 'python3'
  const script = config.scriptPath
  if (!script) throw new Error('dsh-qq: dragon.scriptPath is not configured')
  mkdirSync(outDir, { recursive: true })
  const args = [script, String(text), '--out-dir', outDir]
  if (config.dataDir) args.push('--data-dir', config.dataDir)

  const timeoutMs = Number(config.timeoutMs) || 20_000
  return await new Promise((resolve, reject) => {
    const child = spawn(python, args, {
      env: {
        ...process.env,
        ...(config.packageSrc ? { PYTHONPATH: config.packageSrc } : {}),
      },
      signal,
      timeout: timeoutMs,
      stdio: ['ignore', 'pipe', 'pipe'],
    })
    let stdout = ''
    let stderr = ''
    child.stdout.on('data', chunk => { stdout += chunk })
    child.stderr.on('data', chunk => { stderr += chunk })
    child.on('error', error => reject(new Error(`dsh-qq: dragon generator failed: ${error.message}`)))
    child.on('close', code => {
      if (code !== 0) {
        reject(new Error(`dsh-qq: dragon generator exited ${code}: ${stderr.trim().slice(-400) || 'no stderr'}`))
        return
      }
      const line = stdout.trim().split('\n').pop() || ''
      try {
        const parsed = JSON.parse(line)
        if (!parsed?.path) throw new Error('missing path')
        resolve({ path: String(parsed.path) })
      } catch {
        reject(new Error(`dsh-qq: dragon generator returned unexpected output: ${line.slice(0, 200)}`))
      }
    })
  })
}
