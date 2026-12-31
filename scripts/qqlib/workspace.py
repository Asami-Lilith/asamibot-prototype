"""On-disk workspace layout for the dsh-qq channel (Python port).

Mirrors the initialization helpers in src/chat/workspace.js.  Existing files
and directories are never deleted or overwritten.
"""

from __future__ import annotations

import json
import os
import re
from pathlib import Path

from .jsutil import js_iso_now, js_slice, js_to_string, js_truthy

WORKSPACE_MARKER = ".qq-workspace"

MARKER_CONTENT = (
    "# dsh-qq workspace root\n"
    "# This marker bounds AGENTS.md discovery to this bot workspace.\n"
)

TOOLS_TEMPLATE = (
    "{\n"
    '  "_doc": "把工具名放进 disabled 数组即可关闭；保存后下一回合生效。可用工具见 AGENTS.md。",\n'
    '  "disabled": []\n'
    "}\n"
)

_TEMPLATE_PATH = Path(__file__).resolve().parent / "bot_agents_template.txt"
_TEMPLATE_TEXT = None
_PLACEHOLDER_RE = re.compile(r"__BOT_(NAME|ID)__")


def bot_agents_template(bot) -> str:
    """Workspace-level AGENTS.md template (generated from src/chat/workspace.js)."""
    global _TEMPLATE_TEXT
    if _TEMPLATE_TEXT is None:
        with open(_TEMPLATE_PATH, "r", encoding="utf-8", newline="") as handle:
            _TEMPLATE_TEXT = handle.read()
    bot = bot if isinstance(bot, dict) else {}
    name = js_to_string(bot.get("name")) if js_truthy(bot.get("name")) else js_to_string(bot.get("id"))
    bot_id = js_to_string(bot.get("id"))

    def replace(match):
        return name if match.group(1) == "NAME" else bot_id

    return _PLACEHOLDER_RE.sub(replace, _TEMPLATE_TEXT)


def _chat_context(kind, chat_id, title, bot_id: str, first_seen_at=None) -> str:
    kind_label = "QQ 群" if kind == "group" else "QQ 私聊"
    first_seen = js_iso_now() if first_seen_at is None else js_to_string(first_seen_at)
    return (
        f"# {js_to_string(title)}\n"
        "\n"
        f"- 类型：{kind_label}\n"
        f"- bot：{js_to_string(bot_id)}\n"
        f"- openid：`{js_to_string(chat_id)}`\n"
        f"- 首次记录：{first_seen}\n"
        "\n"
        "## 记录\n"
        "\n"
        "原始消息按行追加在 `history.jsonl`（每条一个 JSON 对象）。\n"
    )


def safe_segment(value) -> str:
    """Make a value safe as a single path segment."""
    text = js_to_string(value)
    text = re.sub(r"[^A-Za-z0-9._-]+", "_", text)
    return js_slice(text, 0, 160)


def _write_if_missing(path: str, content: str, created: list) -> bool:
    if os.path.exists(path):
        return False
    with open(path, "w", encoding="utf-8", newline="") as handle:
        handle.write(content)
    created.append(path)
    return True


def _ensure_dir(path: str, created: list) -> None:
    if os.path.exists(path):
        return
    os.makedirs(path, exist_ok=True)
    created.append(path)


def bot_workspace_path(workspace_root: str, bot_id) -> str:
    """Path of one bot's workspace directory."""
    return os.path.join(workspace_root, safe_segment(bot_id))


def ensure_bot_workspace(workspace_root: str, bot: dict, dry_run: bool = False) -> dict:
    """Ensure the bot workspace exists."""
    bot = bot if isinstance(bot, dict) else {}
    root = os.path.join(workspace_root, safe_segment(bot.get("id")))
    created = []
    marker = os.path.join(root, WORKSPACE_MARKER)
    agents = os.path.join(root, "AGENTS.md")
    tools = os.path.join(root, "tools.json")
    if dry_run:
        for path in (
            root,
            os.path.join(root, "groups"),
            os.path.join(root, "users"),
            os.path.join(root, "tmp", "images"),
            marker,
            agents,
            tools,
        ):
            if not os.path.exists(path):
                created.append(path)
        return {"root": root, "created": created}
    _ensure_dir(root, created)
    _ensure_dir(os.path.join(root, "groups"), created)
    _ensure_dir(os.path.join(root, "users"), created)
    _ensure_dir(os.path.join(root, "tmp", "images"), created)
    _write_if_missing(marker, MARKER_CONTENT, created)
    _write_if_missing(agents, bot_agents_template(bot), created)
    _write_if_missing(tools, TOOLS_TEMPLATE, created)
    return {"root": root, "created": created}


def ensure_chat_workspace(
    workspace_root: str, bot: dict, chat: dict, dry_run: bool = False
) -> dict:
    """Ensure a chat subdirectory exists."""
    bot = bot if isinstance(bot, dict) else {}
    chat = chat if isinstance(chat, dict) else {}
    root = ensure_bot_workspace(workspace_root, bot, dry_run=dry_run)["root"]
    kind = chat.get("kind")
    chat_id = chat.get("chatId")
    folder = "groups" if kind == "group" else "users"
    directory = os.path.join(root, folder, safe_segment(chat_id))
    created = []
    context_path = os.path.join(directory, "CONTEXT.md")
    if dry_run:
        if not os.path.exists(directory):
            created.append(directory)
        if not os.path.exists(context_path):
            created.append(context_path)
        return {"dir": directory, "created": created}
    _ensure_dir(directory, created)
    title = chat.get("title") if js_truthy(chat.get("title")) else chat_id
    _write_if_missing(
        context_path,
        _chat_context(kind, chat_id, title, bot.get("id"), js_iso_now()),
        created,
    )
    return {"dir": directory, "created": created}


def load_chats(state_dir: str) -> dict:
    """Read the persisted chat index, tolerating a missing or corrupt file."""
    path = os.path.join(state_dir, "chats.json")
    if not os.path.exists(path):
        return {"version": 1, "chats": {}}
    try:
        with open(path, "r", encoding="utf-8", errors="replace") as handle:
            parsed = json.load(handle)
        if (
            isinstance(parsed, dict)
            and "chats" in parsed
            and js_truthy(parsed.get("chats"))
            and isinstance(parsed.get("chats"), (dict, list))
        ):
            return {"version": 1, "chats": parsed["chats"]}
    except Exception:  # noqa: BLE001 - a corrupt index must not block initialization
        pass
    return {"version": 1, "chats": {}}
