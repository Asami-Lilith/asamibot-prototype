#!/usr/bin/env python3
"""Plug-and-play check: resolve config and verify QQ bot credentials.

Secrets are never printed; only the first characters of the appId are shown.
The token endpoint, payload and 10-second timeout match the original
scripts/doctor.mjs.
"""

import json
import sys
import urllib.error
import urllib.request

sys.dont_write_bytecode = True

from qqlib.config import bootstrap_config  # noqa: E402
from qqlib.jsutil import (  # noqa: E402
    js_nullish_string,
    js_slice,
    js_to_string,
    js_truthy,
)

TOKEN_URL = "https://bots.qq.com/app/getAppAccessToken"


def mask(value) -> str:
    text = js_nullish_string(value)
    if len(text) <= 6:
        return "*" * len(text)
    return f"{js_slice(text, 0, 4)}…{js_slice(text, -2)}"


def _post_token(bot: dict, timeout: float = 10.0):
    """POST the credentials; return (status, response text)."""
    body = json.dumps(
        {"appId": bot.get("appId"), "clientSecret": bot.get("secret")},
        ensure_ascii=False,
        separators=(",", ":"),
    ).encode("utf-8")
    request = urllib.request.Request(
        TOKEN_URL,
        data=body,
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            status = getattr(response, "status", None) or response.getcode()
            text = response.read().decode("utf-8", errors="replace")
            return status, text
    except urllib.error.HTTPError as error:
        try:
            text = error.read().decode("utf-8", errors="replace")
        finally:
            error.close()
        return error.code, text


def main() -> int:
    boot = bootstrap_config()
    config = boot.get("config")
    env_file = boot.get("envFile") or {}
    if not config:
        print(f"[doctor] {boot.get('error')}", file=sys.stderr)
        return 1

    source = boot.get("source")
    path = boot.get("path")
    print(f"[doctor] config        {'environment variables' if source == 'env' else path}")
    print(f"[doctor] env file      {'(none)' if env_file.get('skipped') else env_file.get('path')}")
    print(f"[doctor] mode          {js_to_string(config.get('mode'))}")
    print(f"[doctor] workspaceRoot {js_to_string(config.get('workspaceRoot'))}")
    print(f"[doctor] stateDir      {js_to_string(config.get('stateDir'))}")

    failed = 0
    for bot in config.get("bots", []):
        bot_id = js_to_string(bot.get("id"))
        if bot.get("enabled") is False:
            print(f"[doctor] bot {bot_id}: disabled")
            continue
        secret_state = "set" if js_truthy(bot.get("secret")) else "MISSING"
        print(
            f"[doctor] bot {bot_id}: appId={mask(bot.get('appId'))} secret={secret_state}"
        )
        try:
            status, text = _post_token(bot)
            try:
                body = json.loads(text)
            except Exception:  # noqa: BLE001 - non-JSON bodies are reported below
                body = {}
            if not isinstance(body, dict):
                body = {}
            if not (200 <= int(status) < 300) or not js_truthy(body.get("access_token")):
                failed += 1
                print(
                    f"[doctor] bot {bot_id}: token request failed ({status})"
                    f" {js_slice(text, 0, 200)}",
                    file=sys.stderr,
                )
            else:
                expires = body.get("expires_in") if js_truthy(body.get("expires_in")) else "?"
                print(f"[doctor] bot {bot_id}: token ok (expires in {js_to_string(expires)}s)")
        except Exception as error:  # noqa: BLE001 - report per-bot transport failures
            failed += 1
            message = str(error) or repr(error)
            print(f"[doctor] bot {bot_id}: {message}", file=sys.stderr)

    if failed > 0:
        return 1
    print("[doctor] ok")
    return 0


if __name__ == "__main__":
    sys.exit(main())
