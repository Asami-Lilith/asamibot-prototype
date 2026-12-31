/**
 * Loopback-only readback from lilith-bot's admin endpoints. The console never
 * proxies arbitrary URLs; only the configured loopback admin listener is used.
 */

function parseLoopbackListen(listen) {
  if (typeof listen !== 'string' || listen.length > 100) return null
  let host
  let portText
  if (listen.startsWith('[')) {
    const match = /^\[([^\]]+)\]:(\d+)$/.exec(listen)
    if (!match) return null
    host = match[1]
    portText = match[2]
    if (host !== '::1') return null
  } else {
    const at = listen.lastIndexOf(':')
    if (at <= 0) return null
    host = listen.slice(0, at)
    portText = listen.slice(at + 1)
    if (host !== '127.0.0.1' && host !== 'localhost') return null
  }
  if (!/^\d+$/.test(portText)) return null
  const port = Number(portText)
  if (!Number.isInteger(port) || port < 1 || port > 65535) return null
  return `http://${host === '::1' ? '[::1]' : '127.0.0.1'}:${port}`
}

/** Base URL for the configured loopback admin endpoint, or null when disabled/unsafe. */
export function adminBaseUrl(config) {
  const admin = config && typeof config.admin === 'object' && config.admin !== null ? config.admin : {}
  if (admin.enabled === false) return null
  const listen = typeof admin.listen === 'string' && admin.listen.trim() !== ''
    ? admin.listen
    : '127.0.0.1:15420'
  return parseLoopbackListen(listen)
}

function errorText(error) {
  return error && error.message ? String(error.message) : String(error)
}

async function requestAdmin(config, endpoint, { fetchImpl = globalThis.fetch, timeoutMs = 1500 } = {}) {
  const base = adminBaseUrl(config)
  if (!base) return { available: false, status: 0, ok: false, error: 'admin loopback endpoint is disabled or unsafe' }
  if (typeof fetchImpl !== 'function') return { available: true, status: 0, ok: false, error: 'fetch unavailable' }
  let signal
  try {
    signal = AbortSignal.timeout(timeoutMs)
  } catch {
    signal = undefined
  }
  try {
    const response = await fetchImpl(`${base}${endpoint}`, {
      method: 'GET',
      headers: { accept: 'application/json' },
      signal,
    })
    let body = null
    try {
      body = await response.json()
    } catch {
      // The status still tells us whether the endpoint answered usable JSON.
    }
    return { available: true, status: response.status, ok: response.ok, body }
  } catch (error) {
    return { available: true, status: 0, ok: false, error: errorText(error) }
  }
}

/** Safe summary for the sidebar; only readiness counters, never identities. */
export async function healthSummary(config, options = {}) {
  const response = await requestAdmin(config, '/healthz', options)
  if (!response.available) return { ok: false, error: response.error }
  if (!response.ok || !response.body || typeof response.body !== 'object') {
    return { ok: false, error: response.error || `lilith-bot /healthz returned HTTP ${response.status}` }
  }
  const bots = {}
  if (response.body.bots && typeof response.body.bots === 'object') {
    for (const [id, state] of Object.entries(response.body.bots)) {
      bots[id] = {
        ready: Boolean(state.ready),
        history: Number.isFinite(state.history) ? state.history : 0,
        inbox: Number.isFinite(state.inbox) ? state.inbox : 0,
      }
    }
  }
  return {
    ok: true,
    version: typeof response.body.version === 'string' ? response.body.version : '',
    uptimeSeconds: Number.isFinite(response.body.uptime_seconds) ? response.body.uptime_seconds : 0,
    bots,
  }
}

function abortError() {
  const error = new Error('readiness wait aborted')
  error.code = 'aborted'
  return error
}

function sleep(ms, signal) {
  return new Promise((resolve, reject) => {
    if (signal?.aborted) {
      reject(abortError())
      return
    }
    const timer = setTimeout(() => {
      signal?.removeEventListener('abort', onAbort)
      resolve()
    }, ms)
    timer.unref?.()
    function onAbort() {
      clearTimeout(timer)
      reject(abortError())
    }
    signal?.addEventListener('abort', onAbort, { once: true })
  })
}

/**
 * Wait for /readyz after a restart. If the admin endpoint is intentionally
 * disabled, apply cannot be verified through HTTP; the caller reports that
 * instead of treating it as ready.
 */
export async function waitForReady(config, {
  fetchImpl = globalThis.fetch,
  timeoutMs = 30000,
  intervalMs = 350,
  signal,
} = {}) {
  if (!adminBaseUrl(config)) return { ok: false, skipped: true, error: 'admin loopback endpoint is disabled' }
  const started = Date.now()
  let lastError = 'no response'
  while (Date.now() - started <= timeoutMs) {
    if (signal?.aborted) return { ok: false, skipped: false, error: 'readiness wait aborted', aborted: true }
    const response = await requestAdmin(config, '/readyz', {
      fetchImpl,
      timeoutMs: Math.max(500, Math.min(1500, timeoutMs - (Date.now() - started))),
    })
    if (response.available && response.ok && response.body && response.body.status === 'ok') {
      return {
        ok: true,
        skipped: false,
        version: typeof response.body.version === 'string' ? response.body.version : '',
        uptimeSeconds: Number.isFinite(response.body.uptime_seconds) ? response.body.uptime_seconds : 0,
      }
    }
    lastError = response.error || (response.body?.status ? `status ${response.body.status}` : `HTTP ${response.status}`)
    try {
      await sleep(intervalMs, signal)
    } catch {
      return { ok: false, skipped: false, error: 'readiness wait aborted', aborted: true }
    }
  }
  return { ok: false, skipped: false, error: `timed out waiting for /readyz (${lastError})` }
}

export const __test = { parseLoopbackListen }
