#!/usr/bin/env bash
# Deploy dsh-qq directly over SSH. The server intentionally has no git checkout.
#
#   npm run deploy
#   bash deploy/deploy.sh --dry-run
#   DSH_QQ_SERVER=user@host DSH_QQ_TARGET=/path bash deploy/deploy.sh --no-restart
#
# Runtime data (node_modules/state/workspaces/logs/config.json/.env) lives only on
# the server and is never uploaded or deleted. Code directories are replaced as a
# whole, so files removed locally also disappear remotely.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SERVER="${DSH_QQ_SERVER:?set DSH_QQ_SERVER=user@host}"
TARGET="${DSH_QQ_TARGET:?set DSH_QQ_TARGET=/path/on/server}"
NODE_BIN="${DSH_QQ_NODE_BIN:-}"

dry_run=0
restart=1
for arg in "$@"; do
  case "$arg" in
    --dry-run) dry_run=1 ;;
    --no-restart) restart=0 ;;
    *) echo "unknown argument: $arg" >&2; exit 2 ;;
  esac
done


echo "==> $ROOT -> $SERVER:$TARGET"
if [ "$dry_run" -eq 1 ]; then
  echo "    would replace: src test scripts docs deploy dev skills locale"
  echo "    would keep:    node_modules state workspaces logs config.json .env"
  echo "    would run tests + pm2 restart on the server"
  exit 0
fi

echo "==> uploading"
COPYFILE_DISABLE=1 tar czf - --no-xattrs \
  --exclude='./.git' \
  --exclude='./node_modules' \
  --exclude='./runtime' \
  --exclude='./state' \
  --exclude='./workspaces' \
  --exclude='./logs' \
  --exclude='./tmp' \
  --exclude='./config.json' \
  --exclude='./.env' \
  --exclude='*.log' \
  -C "$ROOT" . | ssh "$SERVER" 'cat > /tmp/dsh-qq-deploy.tar.gz'

echo "==> extracting"
ssh "$SERVER" "set -e
  mkdir -p '$TARGET'
  tar tzf /tmp/dsh-qq-deploy.tar.gz >/dev/null
  cd '$TARGET'
  rm -rf src test scripts docs deploy dev skills locale
  tar xzf /tmp/dsh-qq-deploy.tar.gz
  rm -f /tmp/dsh-qq-deploy.tar.gz"

echo "==> tests on $SERVER"
ssh "$SERVER" "${NODE_BIN:+export PATH=$NODE_BIN:\$PATH; }cd '$TARGET' && node --test 2>&1 | tail -n 6"

if [ "$restart" -eq 1 ]; then
  echo "==> restarting dsh-qq"
  ssh "$SERVER" "${NODE_BIN:+export PATH=$NODE_BIN:\$PATH; }cd '$TARGET' && DSH_QQ_ROOT='$TARGET' pm2 startOrRestart deploy/ecosystem.config.cjs --update-env >/dev/null && pm2 list | grep dsh-qq"
fi

echo "==> deployed"
