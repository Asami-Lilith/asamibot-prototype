// PM2 process definition for a server-side dsh-qq Host.
//
// The channel runs the `web` profile with the dsh-qq bundle installed into it;
// the Web UI stays bound to loopback. Paths come from the environment so the
// same file works on any server:
//
//   DSH_QQ_ROOT   checkout directory (default: cwd when `pm2 start` runs)
//   DSH_HOME      DSH home (default: $HOME/.dsh)
//   DSH_QQ_NODE   node binary (default: the node that loaded this file)
//   DSH_QQ_PROFILE / DSH_QQ_PORT
const path = require('node:path')

const root = process.env.DSH_QQ_ROOT || process.cwd()
const home = process.env.DSH_HOME || path.join(process.env.HOME || '', '.dsh')
const node = process.env.DSH_QQ_NODE || process.execPath
const dsh = process.env.DSH_QQ_BIN || path.join(path.dirname(node), 'dsh')
const profile = process.env.DSH_QQ_PROFILE || 'qq'
const port = process.env.DSH_QQ_PORT || '15419'

module.exports = {
  apps: [
    {
      name: 'dsh-qq',
      script: dsh,
      interpreter: node,
      args: `--profile ${profile} --port ${port} --host 127.0.0.1 --no-open`,
      cwd: root,
      env: {
        DSH_HOME: home,
        NODE_ENV: 'production',
      },
      autorestart: true,
      restart_delay: 5000,
      max_restarts: 20,
      max_memory_restart: '700M',
      out_file: path.join(root, 'logs', 'out.log'),
      error_file: path.join(root, 'logs', 'err.log'),
      merge_logs: true,
      time: true,
    },
  ],
}
