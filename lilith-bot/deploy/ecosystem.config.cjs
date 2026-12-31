// PM2 process definition for the Go bot. Paths are derived from the target
// directory so the file is portable; when PM2 is started from the bot's
// checkout/deploy directory, process.cwd() is that target.
//
// Install once:   pm2 start deploy/ecosystem.config.cjs --update-env
// After deploy:   pm2 startOrRestart deploy/ecosystem.config.cjs --update-env
// Logs:           <target>/data/logs/lilith-bot.log (rotating) + PM2 out/err
//
// The Go bot opens one WebSocket per enabled bot. Never run two copies with
// the same config (the per-bot flock in data/bots/<id>/LOCK enforces this).
const path = require('node:path')

const target = process.env.LILITH_BOT_TARGET || process.cwd()

module.exports = {
  apps: [
    {
      name: 'lilith-bot',
      script: path.join(target, 'lilith-bot'),
      args: ['run', '-config', path.join(target, 'config.json')],
      cwd: target,
      interpreter: 'none',
      exec_mode: 'fork',
      instances: 1,
      autorestart: true,
      restart_delay: 3000,
      max_restarts: 30,
      max_memory_restart: '512M',
      min_uptime: '15s',
      time: true,
      merge_logs: true,
      out_file: path.join(target, 'logs', 'out.log'),
      error_file: path.join(target, 'logs', 'err.log'),
      env: { NODE_ENV: 'production' },
    },
  ],
}
