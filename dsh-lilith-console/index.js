/**
 * Host half of the lilith-bot sidebar console.
 *
 * The DSH web side registers the authenticated /api/lilith-console routes; the
 * Host half also runs the persisted weekly character-card refresh schedule.
 */

import { createConsole } from './lib/service.js'

export const name = 'lilith-console'

function makeLogger(ctx) {
  return (...args) => {
    const text = args.map(value => (typeof value === 'string' ? value : String(value))).join(' ')
    try {
      if (ctx.logger && typeof ctx.logger.info === 'function') {
        ctx.logger.info(text)
        return
      }
    } catch {
      // Fall back to the process stream below.
    }
    // DSH Web logs are captured by PM2; keep the console handle for one-line
    // lifecycle and failure messages without printing configuration values.
    console.info(text)
  }
}

export function apply(ctx) {
  const service = createConsole({ log: makeLogger(ctx) })
  ctx.effect(() => service.start(), 'lilith-console.scheduler()')
  ctx.inject(['webServer'], webCtx => {
    webCtx.effect(() => webCtx.webServer.register({
      kind: 'prefix',
      path: '/api/lilith-console',
      handler: (req, res) => service.handle(req, res),
    }), 'lilith-console.routes()')
  })
}
