#!/usr/bin/env bash
# Build, test, publish and (re)start the Go bot on the server.
# Safe by default: never touches the legacy dsh-qq PM2 app or its config.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

GO="${GO:-go}"
# Required: SERVER=user@host TARGET=/home/<user>/lilith-bot
#           PM2_HOME=/home/<user>/.pm2 NODE_BIN_DIR=/home/<user>/.nvm/versions/node/vX/bin
SERVER="${SERVER:?set SERVER=user@host}"
TARGET="${TARGET:?set TARGET=/path/to/lilith-bot on the server}"
PM2_HOME="${PM2_HOME:?set PM2_HOME to the remote PM2 home}"
NODE_BIN_DIR="${NODE_BIN_DIR:?set NODE_BIN_DIR to the remote node bin directory}"
export GOCACHE="${GOCACHE:-/tmp/lilith-tools/gocache}"
export GOMODCACHE="${GOMODCACHE:-/tmp/lilith-tools/gomodcache}"
export GOPATH="${GOPATH:-/tmp/lilith-tools/gopath}"
export GOPROXY="${GOPROXY:-https://goproxy.cn,direct}"

echo "==> vet + tests (local)"
"$GO" vet ./...
"$GO" test ./... -count=1

echo "==> build linux/amd64"
export CGO_ENABLED=0 GOOS=linux GOARCH=amd64
"$GO" build -trimpath -ldflags "-s -w" -o dist/lilith-bot-linux-amd64 ./cmd/lilith-bot
REV="$(git rev-parse --short HEAD 2>/dev/null || echo nogit)-$(date -u +%Y%m%d.%H%M%S)"
tar -czf "dist/lilith-bot-${REV}.tar.gz" -C dist lilith-bot-linux-amd64
tar -czf "dist/lilith-bot-assets-${REV}.tar.gz" \
  --exclude='.DS_Store' --exclude='._*' \
  skills scripts plugins deploy README.md CHANGELOG.md docs

echo "==> upload"
ssh "$SERVER" "mkdir -p '$TARGET/releases/$REV' '$TARGET/logs'"
scp "dist/lilith-bot-${REV}.tar.gz" "dist/lilith-bot-assets-${REV}.tar.gz" "$SERVER:$TARGET/releases/$REV/"

echo "==> install release"
ssh "$SERVER" "set -euo pipefail
  cd '$TARGET/releases/$REV'
  tar -xzf 'lilith-bot-${REV}.tar.gz'
  tar -xzf 'lilith-bot-assets-${REV}.tar.gz'
  chmod +x lilith-bot-linux-amd64
  # Atomic binary swap + skills/docs refresh (config.json & data/ live in TARGET and are never overwritten).
  install -m 0755 lilith-bot-linux-amd64 '$TARGET/lilith-bot.new'
  mv -f '$TARGET/lilith-bot.new' '$TARGET/lilith-bot'
  mkdir -p '$TARGET/skills' '$TARGET/plugins' '$TARGET/scripts' '$TARGET/data' '$TARGET/docs'
  cp -R skills/. '$TARGET/skills/'
  cp -R scripts/. '$TARGET/scripts/'
  chmod 0755 '$TARGET/scripts/dragon-gen.py'
  cp -R plugins/. '$TARGET/plugins/'
  cp -R deploy/. '$TARGET/deploy/'
  cp -R docs/. '$TARGET/docs/'
  cp -f README.md '$TARGET/README.md'
  cp -f CHANGELOG.md '$TARGET/CHANGELOG.md'
  test -f '$TARGET/config.json' || { echo 'ERROR: $TARGET/config.json is missing; copy deploy/config.example.json and edit it before restarting'; exit 1; }
  export PATH=$NODE_BIN_DIR:\$PATH
  '$TARGET/lilith-bot' version
  # _live checks token, LLM and SearXNG without printing secrets.
  '$TARGET/lilith-bot' doctor -config '$TARGET/config.json' -live
  # ecosystem.config.cjs resolves paths from LILITH_BOT_TARGET (or cwd);
  # this remote shell is running inside the release directory, so set both.
  export LILITH_BOT_TARGET='$TARGET'
  cd '$TARGET'
  PM2_HOME='$PM2_HOME' pm2 startOrRestart '$TARGET/deploy/ecosystem.config.cjs' --update-env
  sleep 3
  PM2_HOME='$PM2_HOME' pm2 list | grep -E 'lilith-bot|dsh-qq' || true
  curl -fsS --max-time 5 http://127.0.0.1:15420/readyz || curl -fsS --max-time 5 http://127.0.0.1:15420/healthz
"
echo "==> deployed $REV"
