#!/usr/bin/env bash
# One-time server setup for dsh-qq (web profile on loopback + PM2).
#
# Run as the service user from the plugin checkout:
#   bash deploy/setup-server.sh
#
# Safe to re-run: it only creates missing files/entries and never removes chat
# history. Credentials are never written by this script; it only creates an
# empty .env with instructions.
set -euo pipefail

DSH_SERVER="${DSH_SERVER:-$(pwd)}"
DSH_HOME_DIR="${DSH_HOME:-$HOME/.dsh}"
PROFILE="${DSH_QQ_PROFILE:-qq}"
DSH_VERSION="${DSH_VERSION:-}"
NPM_REGISTRY="${NPM_REGISTRY:-https://registry.npmmirror.com}"
NODE_BIN="${NODE_BIN:-$(dirname "$(command -v node 2>/dev/null || echo /usr/bin/node)")}"
export PATH="$NODE_BIN:$PATH"

echo "==> dsh"
if command -v dsh >/dev/null 2>&1; then
  dsh --version
else
  if [ -n "$DSH_VERSION" ]; then
    npm install -g "@deepseek-ai/dsh@${DSH_VERSION}" --registry "$NPM_REGISTRY" --no-audit --no-fund
  else
    npm install -g "@deepseek-ai/dsh" --registry "$NPM_REGISTRY" --no-audit --no-fund
  fi
  dsh --version
fi

echo "==> directories"
mkdir -p "$DSH_SERVER"/{logs,workspaces,state}
mkdir -p "$DSH_HOME_DIR/qq"
chmod 700 "$DSH_HOME_DIR/qq" || true

echo "==> credentials"
touch "$DSH_HOME_DIR/.env"
chmod 600 "$DSH_HOME_DIR/.env"
if ! grep -q '^QQ_BOT_APP_ID=' "$DSH_HOME_DIR/.env" 2>/dev/null; then
  printf '%s\n' \
    "    Add the bot credentials to $DSH_HOME_DIR/.env, then re-run:" \
    "      QQ_BOT_APP_ID=..." \
    "      QQ_BOT_SECRET=..." \
    "    No config.json is required for a single bot."
else
  echo "    QQ_BOT_APP_ID already present"
fi

echo "==> pnpm (needed by dsh plugin)"
if ! command -v pnpm >/dev/null 2>&1; then
  npm install -g pnpm --registry "$NPM_REGISTRY" --no-audit --no-fund
fi
pnpm --version

echo "==> profile '$PROFILE' (web template on loopback)"
if [ -f "$DSH_HOME_DIR/profiles/$PROFILE/package.json" ]; then
  echo "    profile exists; leaving it alone"
else
  dsh --profile "$PROFILE" --from-default-profile web --dump-config >/dev/null
  echo "    created"
fi

echo "==> install the local bundle into the profile"
npm_config_registry="$NPM_REGISTRY" dsh plugin --profile "$PROFILE" add "$DSH_SERVER"

if [ -n "${DSH_QQ_MODEL_PATCH:-}" ]; then
  echo "==> model patch $DSH_QQ_MODEL_PATCH"
  PROFILE_PATCH="$DSH_HOME_DIR/profiles/$PROFILE/cordis.patch.yml"
  if [ ! -f "$PROFILE_PATCH" ] || grep -qx '\[\]' "$PROFILE_PATCH"; then
    cp "$DSH_QQ_MODEL_PATCH" "$PROFILE_PATCH"
  else
    echo "    profile patch already customized; merge $DSH_QQ_MODEL_PATCH manually"
  fi
fi

echo "==> seed workspaces"
if grep -q '^QQ_BOT_APP_ID=..*' "$DSH_HOME_DIR/.env"; then
  node "$DSH_SERVER/scripts/init-workspaces.mjs"
else
  echo "    skipped: fill QQ_BOT_APP_ID and QQ_BOT_SECRET in $DSH_HOME_DIR/.env first"
fi

echo "==> PM2"
if ! command -v pm2 >/dev/null 2>&1; then
  echo "    pm2 not installed; run the Host manually or install pm2"
elif pm2 describe dsh-qq >/dev/null 2>&1; then
  pm2 restart "$DSH_SERVER/deploy/ecosystem.config.cjs" --update-env
else
  pm2 start "$DSH_SERVER/deploy/ecosystem.config.cjs"
fi
command -v pm2 >/dev/null 2>&1 && pm2 save || true

printf '%s\n' "" "Done. Next:" "" \
  "  1. Ensure $DSH_HOME_DIR/.env has QQ_BOT_APP_ID and QQ_BOT_SECRET." \
  "  2. Configure a DSH model route before using agent mode." \
  "  3. Stop any other gateway consuming the same appId (only one may be online)." \
  "  4. Watch logs: pm2 logs dsh-qq --lines 100"
