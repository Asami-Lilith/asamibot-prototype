/** Small subprocess wrapper with bounded output; never uses a shell. */

import { execFile } from 'node:child_process'

export function runCommand(file, args, {
  timeoutMs = 30000,
  maxBuffer = 4 * 1024 * 1024,
  env,
  cwd,
  signal,
} = {}) {
  return new Promise((resolve, reject) => {
    execFile(file, args, {
      timeout: timeoutMs,
      maxBuffer,
      env: env ?? process.env,
      cwd,
      signal,
      windowsHide: true,
    }, (error, stdout, stderr) => {
      if (!error) {
        resolve({ stdout, stderr })
        return
      }
      const detail = (stderr || stdout || '').trim()
      const reason = detail !== ''
        ? detail.slice(0, 4000)
        : error.code === 'ENOENT'
          ? `${file}: executable not found`
          : error.killed
            ? 'process terminated (timeout or cancellation)'
            : error.message
      const wrapped = new Error(reason)
      wrapped.code = error.code || (error.killed ? 'killed' : 'exit')
      wrapped.stdout = stdout
      wrapped.stderr = stderr
      wrapped.killed = Boolean(error.killed)
      reject(wrapped)
    })
  })
}

/** Parse the single JSON object a Go CLI command writes to stdout. */
export function parseJsonOutput(stdout, what = 'command') {
  let value
  try {
    value = JSON.parse(stdout)
  } catch (error) {
    throw new Error(`${what} did not return JSON: ${error.message}`)
  }
  if (value === null || typeof value !== 'object' || Array.isArray(value)) {
    throw new Error(`${what} did not return a JSON object`)
  }
  return value
}
