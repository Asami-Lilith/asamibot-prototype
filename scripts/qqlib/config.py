"""Environment/config bootstrap shared by doctor.py and init_workspaces.py.

This mirrors src/config/bootstrap.js, src/config/env.js and
src/config/index.js for the subset the CLI scripts use.  It deliberately has
no third-party dependencies and stays compatible with Python 3.11.
"""

from __future__ import annotations

import json
import os
import re
from pathlib import Path

from .jsutil import js_nullish_string, js_or, js_to_string, js_truthy

APP_ID_KEYS = ("QQ_BOT_APP_ID", "DSH_QQ_APP_ID", "QQ_APP_ID")
SECRET_KEYS = ("QQ_BOT_SECRET", "DSH_QQ_APP_SECRET", "QQ_APP_SECRET")

# src/config/index.js resolves this relative to the repository root's parent.
DEFAULT_AIGENGTU_ROOT = str(Path(__file__).resolve().parents[3] / "aigengtu_deepseek_archive")

_ENV_LINE_RE = re.compile(r"^(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)$")


def _process_env(env=None):
    return os.environ if env is None else env


def _home_dir(env=None) -> str:
    source = _process_env(env)
    for key in ("HOME", "USERPROFILE"):
        value = source.get(key)
        if isinstance(value, str) and value:
            return value
    return os.path.expanduser("~")


def dsh_home(env=None) -> str:
    env = _process_env(env)
    value = env.get("DSH_HOME")
    if isinstance(value, str) and value.strip():
        return value.strip()
    return os.path.join(_home_dir(env), ".dsh")


def default_config_path(env=None) -> str:
    return os.path.join(dsh_home(env), "qq", "config.json")


def default_workspace_root(env=None) -> str:
    return os.path.join(dsh_home(env), "qq", "workspaces")


def default_state_dir(env=None) -> str:
    return os.path.join(dsh_home(env), "qq", "state")


def default_env_file(env=None) -> str:
    return os.path.join(dsh_home(env), ".env")


def _first_env(env, keys) -> str:
    for key in keys:
        value = env.get(key)
        if isinstance(value, str) and value.strip():
            return value.strip()
    return ""


def bot_from_env(env=None):
    """Build one bot config from env variables, or None when neither credential is set."""
    env = _process_env(env)
    app_id = _first_env(env, APP_ID_KEYS)
    secret = _first_env(env, SECRET_KEYS)
    if not app_id and not secret:
        return None
    bot_id = (env.get("QQ_BOT_ID") or "").strip() or (env.get("DSH_QQ_BOT_ID") or "").strip() or "qq"
    name = (env.get("QQ_BOT_NAME") or "").strip() or (env.get("DSH_QQ_BOT_NAME") or "").strip() or "QQ Bot"
    return {
        "id": bot_id,
        "name": name,
        "appId": app_id,
        "secret": secret,
        "enabled": True,
    }


def parse_env(content) -> dict:
    """Parse KEY=VALUE lines (optional export, quotes, comments)."""
    text = js_nullish_string(content)
    values = {}
    for line in re.split(r"\r?\n", text):
        trimmed = line.strip()
        if not trimmed or trimmed.startswith("#"):
            continue
        match = _ENV_LINE_RE.match(trimmed)
        if not match:
            continue
        value = match.group(2).strip()
        if (value.startswith('"') and value.endswith('"')) or (
            value.startswith("'") and value.endswith("'")
        ):
            value = value[1:-1]
        values[match.group(1)] = value
    return values


def load_env_file(path=None, env=None) -> dict:
    """Merge an env file into env without overwriting existing variables."""
    env = _process_env(env)
    if path is None:
        path = default_env_file(env)
    if not isinstance(path, (str, os.PathLike)):
        path = js_to_string(path)
    path = os.fspath(path)
    if not os.path.exists(path):
        return {"path": path, "loaded": 0, "skipped": True}
    with open(path, "r", encoding="utf-8", errors="replace") as handle:
        values = parse_env(handle.read())
    loaded = 0
    for key, value in values.items():
        if key in env:
            continue
        env[key] = value
        loaded += 1
    return {"path": path, "loaded": loaded, "skipped": False}


def config_path_for(row_config=None, env=None) -> str:
    """Resolve the optional config file path for one row/environment."""
    env = _process_env(env)
    row = row_config if isinstance(row_config, dict) else {}
    path = js_to_string(row.get("configPath")) if js_truthy(row.get("configPath")) else ""
    path = path.strip()
    if path:
        return path
    value = env.get("DSH_QQ_CONFIG")
    if isinstance(value, str):
        value = value.strip()
        if value:
            return value
    return default_config_path(env)


def read_config_file(path: str):
    """Read the optional config file, or None when it does not exist."""
    if not os.path.exists(path):
        return None
    with open(path, "r", encoding="utf-8") as handle:
        return json.load(handle)


def _resolve_bot(raw, index: int, env, allow_env_fallback: bool) -> dict:
    bot = dict(raw) if isinstance(raw, dict) else {}
    fallback = bot_from_env(env) if allow_env_fallback else None
    if not js_truthy(bot.get("id")):
        bot["id"] = (fallback or {}).get("id") or ("qq" if index == 0 else f"bot{index + 1}")
    if not js_truthy(bot.get("name")):
        bot["name"] = (fallback or {}).get("name") or bot.get("id")
    if not js_truthy(bot.get("appId")) and fallback and js_truthy(fallback.get("appId")):
        bot["appId"] = fallback["appId"]
    if not js_truthy(bot.get("secret")):
        secret_env = bot.get("secretEnv")
        if js_truthy(secret_env) and secret_env in env and js_truthy(env.get(secret_env)):
            bot["secret"] = js_nullish_string(env.get(secret_env)).strip()
        elif fallback and js_truthy(fallback.get("secret")):
            bot["secret"] = fallback["secret"]
    return bot


def normalize_config(file_config, env=None, path=None):
    """Merge file config with environment overrides and resolve bot credentials."""
    env = _process_env(env)
    if path is None:
        path = default_config_path(env)
    file_is_truthy = js_truthy(file_config)
    source = "file" if file_is_truthy else "env"
    config = dict(file_config) if isinstance(file_config, dict) else {}

    mode = js_or(env.get("DSH_QQ_MODE"), config.get("mode"), "agent")
    config["mode"] = js_to_string(mode).lower()
    if config["mode"] not in ("agent", "echo", "observe"):
        raise ValueError(f'invalid DSH_QQ_MODE "{config["mode"]}"; use agent, echo or observe')

    config["workspaceRoot"] = js_to_string(
        js_or(env.get("DSH_QQ_WORKSPACE_ROOT"), config.get("workspaceRoot"), default_workspace_root(env))
    )
    config["stateDir"] = js_to_string(
        js_or(env.get("DSH_QQ_STATE_DIR"), config.get("stateDir"), default_state_dir(env))
    )
    config["envFile"] = js_to_string(
        js_or(env.get("DSH_QQ_ENV_FILE"), config.get("envFile"), default_env_file(env))
    )

    agent = dict(config.get("agent")) if isinstance(config.get("agent"), dict) else {}
    if js_truthy(env.get("DSH_QQ_PROVIDER")):
        agent["provider"] = env.get("DSH_QQ_PROVIDER")
    if js_truthy(env.get("DSH_QQ_MODEL")):
        agent["model"] = env.get("DSH_QQ_MODEL")
    config["agent"] = agent

    kaomoji = {"enabled": True}
    if isinstance(config.get("kaomoji"), dict):
        kaomoji.update(config["kaomoji"])
    config["kaomoji"] = kaomoji

    aigengtu = {"enabled": True, "archiveRoot": DEFAULT_AIGENGTU_ROOT}
    if isinstance(config.get("aigengtu"), dict):
        aigengtu.update(config["aigengtu"])
    if not js_truthy(aigengtu.get("archiveRoot")):
        aigengtu["archiveRoot"] = DEFAULT_AIGENGTU_ROOT
    if js_truthy(env.get("DSH_QQ_AIGENGTU_ARCHIVE")):
        aigengtu["archiveRoot"] = env.get("DSH_QQ_AIGENGTU_ARCHIVE")
    config["aigengtu"] = aigengtu

    from_env = bot_from_env(env)
    bots = config.get("bots") if isinstance(config.get("bots"), list) else []
    if not bots:
        if from_env is None:
            raise ValueError(
                "no QQ bot configured: set QQ_BOT_APP_ID and QQ_BOT_SECRET"
                f" (or create {path} from config.example.json)"
            )
        bots = [from_env]
        source = "file+env" if file_is_truthy else "env"
    else:
        bots = [
            _resolve_bot(bot, index, env, allow_env_fallback=(len(bots) == 1))
            for index, bot in enumerate(bots)
        ]
        if from_env is not None and len(bots) == 1:
            source = "file+env"

    enabled = [bot for bot in bots if isinstance(bot, dict) and bot.get("enabled") is not False]
    if not enabled:
        raise ValueError('no enabled QQ bot: set "enabled": true on at least one bot')
    missing = [
        js_to_string(bot.get("id"))
        for bot in enabled
        if not js_truthy(bot.get("appId")) or not js_truthy(bot.get("secret"))
    ]
    if missing:
        raise ValueError(
            f"missing appId/secret for bot(s): {', '.join(missing)};"
            " set QQ_BOT_APP_ID and QQ_BOT_SECRET"
        )
    ids = set()
    for bot in bots:
        bot_id = js_to_string(bot.get("id")) if isinstance(bot, dict) else ""
        if bot_id in ids:
            raise ValueError(f'duplicate bot id "{bot_id}" in config')
        ids.add(bot_id)

    config["bots"] = bots
    return config, source


def load_config(row_config=None, env=None) -> dict:
    """Read the optional config file and normalize it."""
    env = _process_env(env)
    path = config_path_for(row_config, env)
    file_config = None
    if os.path.exists(path):
        try:
            file_config = read_config_file(path)
        except Exception as error:  # noqa: BLE001 - report any parse/read failure
            return {
                "path": path,
                "config": None,
                "source": "file",
                "error": f"cannot parse {path}: {error}",
            }
    try:
        config, source = normalize_config(file_config, env, path=path)
    except Exception as error:  # noqa: BLE001 - user-facing config errors
        return {
            "path": path,
            "config": None,
            "source": "file" if js_truthy(file_config) else "env",
            "error": str(error) or str(error.__class__.__name__),
        }
    return {"path": path, "config": config, "source": source, "error": None}


def bootstrap_config(row_config=None, env=None) -> dict:
    """Load the env file, then resolve and validate config."""
    env = _process_env(env)
    path = config_path_for(row_config, env)
    file_config = None
    if os.path.exists(path):
        try:
            file_config = read_config_file(path)
        except Exception:  # noqa: BLE001 - load_config() reports the parse error
            file_config = None

    # Precedence: explicit DSH_QQ_ENV_FILE, then config.envFile, then $DSH_HOME/.env.
    if js_truthy(env.get("DSH_QQ_ENV_FILE")):
        env_path = js_to_string(env.get("DSH_QQ_ENV_FILE"))
    elif isinstance(file_config, dict) and js_truthy(file_config.get("envFile")):
        env_path = js_to_string(file_config.get("envFile"))
    else:
        env_path = default_env_file(env)
    env_file = load_env_file(env_path, env)

    result = load_config(row_config, env)
    result["envFile"] = env_file
    return result
