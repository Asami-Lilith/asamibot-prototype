/**
 * Per-workspace tool switches.
 *
 * Each bot workspace can carry a `tools.json` at its root:
 *
 *   {
 *     "_doc": "把工具名放进 disabled 数组即可关闭，保存后下一回合生效。",
 *     "disabled": ["qq_dragon_image"]
 *   }
 *
 * The file is readable by the model (it sits inside the read-only workspace),
 * but only the human edits it. A missing file means "everything enabled", so old
 * workspaces keep working. The parsed file is cached by mtime, so a toggle costs
 * one stat call per tool invocation.
 *
 * @module dsh-qq/workspace-tools
 */

import { readFileSync, statSync } from 'node:fs'
import { join } from 'node:path'

const cache = new Map()

/** Path of the switch file for one bot workspace. */
export function workspaceToolsPath(workspaceRoot, botId) {
  return join(workspaceRoot, botId, 'tools.json')
}

/**
 * Read (and cache) the switch file.
 * @returns {{ disabled: Set<string>, path: string, error?: string }}
 */
export function loadWorkspaceTools(workspaceRoot, botId) {
  const path = workspaceToolsPath(workspaceRoot, botId)
  let stamp = 0
  try {
    stamp = statSync(path).mtimeMs
  } catch {
    return { disabled: new Set(), path }
  }
  const hit = cache.get(path)
  if (hit && hit.stamp === stamp) return hit.config
  let config = { disabled: new Set(), path }
  try {
    const parsed = JSON.parse(readFileSync(path, 'utf8'))
    const disabled = Array.isArray(parsed?.disabled) ? parsed.disabled.map(String) : []
    config = { disabled: new Set(disabled), path }
  } catch (error) {
    config = { disabled: new Set(), path, error: error?.message || String(error) }
  }
  cache.set(path, { stamp, config })
  return config
}

/** Throw when the current workspace disabled this tool. */
export function assertToolEnabled({ workspaceRoot, botId, toolName }) {
  const config = loadWorkspaceTools(workspaceRoot, botId)
  if (config.disabled.has(toolName)) {
    throw new Error(
      `工具 ${toolName} 已在 ${botId}/tools.json 中被禁用；需要时让管理员把它从 disabled 里移除`,
    )
  }
}
