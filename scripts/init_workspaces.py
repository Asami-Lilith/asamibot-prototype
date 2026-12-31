#!/usr/bin/env python3
"""Idempotent workspace initializer for the dsh-qq channel.

Creates, for every configured bot:
  <workspaceRoot>/<botId>/.qq-workspace    (project-root marker for AGENTS.md discovery)
  <workspaceRoot>/<botId>/AGENTS.md        (workspace-level system prompt)
  <workspaceRoot>/<botId>/groups/
  <workspaceRoot>/<botId>/users/
and, for every chat already recorded in the state index, its CONTEXT.md +
directory.  It never deletes or rewrites an existing file.

Usage:
  python3 scripts/init_workspaces.py [--config PATH] [--root PATH] [--dry-run]
"""

import os
import sys

sys.dont_write_bytecode = True

from qqlib.config import bootstrap_config  # noqa: E402
from qqlib.jsutil import js_to_string, js_truthy  # noqa: E402
from qqlib.workspace import (  # noqa: E402
    ensure_bot_workspace,
    ensure_chat_workspace,
    load_chats,
)


def parse_args(argv) -> dict:
    args = {}
    index = 0
    while index < len(argv):
        token = argv[index]
        if not token.startswith("--"):
            index += 1
            continue
        key = token[2:]
        next_value = argv[index + 1] if index + 1 < len(argv) else None
        if js_truthy(next_value) and not next_value.startswith("--"):
            args[key] = next_value
            index += 2
        else:
            args[key] = True
            index += 1
    return args


def main(argv=None) -> int:
    argv = sys.argv[1:] if argv is None else argv
    args = parse_args(argv)
    row_config = {"configPath": args["config"]} if js_truthy(args.get("config")) else {}
    boot = bootstrap_config(row_config)
    config = boot.get("config")
    env_file = boot.get("envFile") or {}
    if not config:
        print(f"[init] {boot.get('error')}", file=sys.stderr)
        return 1

    root_value = args.get("root") if js_truthy(args.get("root")) else config.get("workspaceRoot")
    workspace_root = os.path.abspath(js_to_string(root_value))
    state_dir = os.path.abspath(js_to_string(config.get("stateDir")))
    dry_run = args.get("dry-run") is True

    source = boot.get("source")
    print(f"[init] config        {'environment variables' if source == 'env' else boot.get('path')}")
    print(f"[init] env file      {'(none)' if env_file.get('skipped') else env_file.get('path')}")
    print(f"[init] workspaceRoot {workspace_root}")
    print(f"[init] stateDir      {state_dir}")
    print(f"[init] dryRun        {'true' if dry_run else 'false'}")

    created = 0
    kept = 0

    def report(paths):
        nonlocal created
        for path in paths:
            created += 1
            print(f"  + {path}")

    for bot in config.get("bots", []):
        print(f"\n[init] bot {js_to_string(bot.get('id'))}")
        result = ensure_bot_workspace(workspace_root, bot, dry_run=dry_run)
        report(result["created"])
        kept += max(0, 7 - len(result["created"]))

    chats_obj = load_chats(state_dir).get("chats")
    if isinstance(chats_obj, dict):
        chats = list(chats_obj.values())
    elif isinstance(chats_obj, list):
        chats = list(chats_obj)
    else:
        chats = []
    if not chats:
        print("\n[init] no recorded chats yet (state index is empty)")
    else:
        print(f"\n[init] {len(chats)} recorded chat(s)")
        for chat in chats:
            bot_id = chat.get("botId")
            result = ensure_chat_workspace(
                workspace_root,
                {"id": bot_id, "name": bot_id},
                {
                    "kind": chat.get("kind"),
                    "chatId": chat.get("chatId"),
                    "title": chat.get("title"),
                },
                dry_run=dry_run,
            )
            report(result["created"])
            kept += 2 - len(result["created"])

    suffix = " (dry run, nothing written)" if dry_run else ""
    print(f"\n[init] done: {created} created, {kept} already present{suffix}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
