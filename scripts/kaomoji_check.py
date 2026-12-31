#!/usr/bin/env python3
"""Validate the bundled kaomoji groups without starting the bot.

Run with `npm run kaomoji:check`.
"""

import json
import sys

sys.dont_write_bytecode = True

from qqlib.jsutil import js_to_string, js_truthy  # noqa: E402
from qqlib.kaomoji import DATA_PATH, validate_kaomoji_data  # noqa: E402


def _display_value(char) -> str:
    return js_to_string(char)


def main():
    with open(DATA_PATH, "r", encoding="utf-8") as handle:
        data = json.load(handle)

    errors = validate_kaomoji_data(data)
    if errors:
        print(f"kaomoji data invalid ({len(errors)}):", file=sys.stderr)
        for error in errors:
            print(f"- {error}", file=sys.stderr)
        return 1

    groups = data.get("groups") or {}
    group_ids = list(groups.keys())
    total = sum(len(groups[group_id].get("faces", [])) for group_id in group_ids)
    source = data.get("source") if isinstance(data.get("source"), dict) else {}
    print(f"kaomoji data ok: {len(group_ids)} groups, {total} faces")
    print(f"source: {_display_value(source.get('attribution'))}")
    for group_id in group_ids:
        group = groups[group_id]
        label = group.get("label") if js_truthy(group.get("label")) else group_id
        count = len(group.get("faces", []))
        print(f"- {str(group_id).ljust(6)} {str(count).rjust(2)}  {_display_value(label)}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
