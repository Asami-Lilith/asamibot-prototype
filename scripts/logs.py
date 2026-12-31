#!/usr/bin/env python3
"""Human-readable PM2 log viewer for dsh-qq (Python port of logs.mjs).

Reads PM2 log files (or stdin), colours the level, expands event fields onto
indented lines, and filters by bot / group / event / level.
"""

from __future__ import annotations

import codecs
import math
import os
import re
import sys
import time

sys.dont_write_bytecode = True

from qqlib.jsutil import js_to_string, js_trim, js_truthy  # noqa: E402

LEVEL_RANK = {"debug": 10, "info": 20, "warn": 30, "error": 40}
LEVEL_STYLE = {
    "debug": {"symbol": "·", "color": "\x1b[90m"},
    "info": {"symbol": "ℹ", "color": "\x1b[36m"},
    "warn": {"symbol": "▲", "color": "\x1b[33m"},
    "error": {"symbol": "✖", "color": "\x1b[31m"},
}

HELP = """dsh-qq log viewer

  --file PATH      log file (repeatable; default logs/out.log)
  --lines N        read the last N lines (default 200)
  --follow         keep reading new lines
  --stdin          read from stdin (e.g. pm2 logs --raw)
  --bot ID         filter by bot id
  --group ID       filter by group/openid (prefix ok)
  --event NAME     filter by event name (substring)
  --level LEVEL    minimum level: debug|info|warn|error (default debug)
  --grep TEXT      filter the rendered line
  --no-color       disable ANSI colors"""

_PM2_RE = re.compile(r"^\d{4}-\d{2}-\d{2}T(\d{2}:\d{2}:\d{2})(?:\.\d+)?Z?:\s*(.*)$")
_MAIN_RE = re.compile(
    r"^(?:(\d{2}:\d{2}:\d{2}\.\d{3})\s+)?([ℹ▲✖·])\s+(DEBUG|INFO|WARN|ERROR)\s+(.*)$"
)
_FIELD_SPLIT_RE = re.compile(r"\s{2,}[A-Za-z0-9_.-]+=")
_FIELD_RE = re.compile(r'([A-Za-z0-9_.-]+)=("(?:[^"\\]|\\.)*"|\S+)')
_LEGACY_RE = re.compile(r"^(\d{2}:\d{2}:\d{2}(?:\.\d{3})?)\s+(.*)$")
_ERROR_WORD_RE = re.compile(r"\b(error|failed|exception)\b", re.IGNORECASE | re.ASCII)
_WARN_WORD_RE = re.compile(r"\b(warn|closed|reconnect|throttled|missing)\b", re.IGNORECASE | re.ASCII)
_CONTINUATION_RE = re.compile(r"^\s{2,}")
_ARROW_PREFIX_RE = re.compile(r"^↳\s*")


def js_number(value):
    """A close approximation of Number(value) for CLI option parsing."""
    if value is None:
        return float("nan")
    if isinstance(value, bool):
        return 1 if value else 0
    if isinstance(value, (int, float)):
        return value
    text = str(value).strip()
    if text == "":
        return 0
    if text in ("Infinity", "+Infinity"):
        return float("inf")
    if text == "-Infinity":
        return float("-inf")
    try:
        if re.fullmatch(r"0[xX][0-9a-fA-F]+", text):
            return int(text, 16)
        if re.fullmatch(r"0[bB][01]+", text):
            return int(text, 2)
        if re.fullmatch(r"0[oO][0-7]+", text):
            return int(text, 8)
        number = float(text)
    except ValueError:
        return float("nan")
    if number.is_integer() and abs(number) < 1e21:
        return int(number)
    return number


def _truthy_number(number, fallback):
    if isinstance(number, float) and math.isnan(number):
        return fallback
    if number == 0:
        return fallback
    return number


def parse_args(argv, color: bool = False) -> dict:
    args = {
        "files": [],
        "lines": 200,
        "level": "debug",
        "follow": False,
        "color": color,
        "stdin": False,
    }
    index = 0
    while index < len(argv):
        token = argv[index]
        if token == "--file":
            args["files"].append(argv[index + 1] if index + 1 < len(argv) else None)
            index += 2
            continue
        if token == "--lines":
            value = argv[index + 1] if index + 1 < len(argv) else None
            args["lines"] = _truthy_number(js_number(value), 200)
            index += 2
            continue
        if token == "--level":
            value = argv[index + 1] if index + 1 < len(argv) else None
            args["level"] = js_to_string(value if js_truthy(value) else "debug").lower()
            index += 2
            continue
        if token == "--bot":
            args["bot"] = argv[index + 1] if index + 1 < len(argv) else None
            index += 2
            continue
        if token == "--group":
            args["group"] = argv[index + 1] if index + 1 < len(argv) else None
            index += 2
            continue
        if token == "--event":
            args["event"] = argv[index + 1] if index + 1 < len(argv) else None
            index += 2
            continue
        if token == "--grep":
            args["grep"] = argv[index + 1] if index + 1 < len(argv) else None
            index += 2
            continue
        if token == "--follow":
            args["follow"] = True
            index += 1
            continue
        if token == "--stdin":
            args["stdin"] = True
            index += 1
            continue
        if token == "--no-color":
            args["color"] = False
            index += 1
            continue
        if token in ("--help", "-h"):
            args["help"] = True
            index += 1
            continue
        index += 1
    return args


def _split_pm2(line: str) -> dict:
    match = _PM2_RE.match(line)
    if match:
        return {"time": match.group(1), "text": match.group(2)}
    return {"time": "", "text": line}


def parse_line(line: str) -> dict:
    """Parse one plugin line into {time, level, name, fields, raw}."""
    pm2 = _split_pm2(line)
    text = pm2["text"]
    match = _MAIN_RE.match(text)
    if match:
        level = match.group(3).strip().lower()
        body = match.group(4)
        split_match = _FIELD_SPLIT_RE.search(body)
        split = split_match.start() if split_match else -1
        name = body[:split] if split >= 0 else body
        tail = body[split + 2:] if split >= 0 else ""
        fields = [(field.group(1), field.group(2)) for field in _FIELD_RE.finditer(tail)]
        return {
            "time": match.group(1) or pm2["time"],
            "level": level,
            "name": name,
            "fields": fields,
            "raw": line,
        }

    legacy = _LEGACY_RE.match(text)
    if legacy:
        body = legacy.group(2)
        if _ERROR_WORD_RE.search(body):
            level = "error"
        elif _WARN_WORD_RE.search(body):
            level = "warn"
        else:
            level = "info"
        return {
            "time": legacy.group(1) or pm2["time"],
            "level": level,
            "name": body,
            "fields": [],
            "raw": line,
        }
    return {"time": pm2["time"], "level": "info", "name": text, "fields": [], "raw": line}


def display_value(value: str) -> str:
    if value.startswith('"') and value.endswith('"'):
        return value[1:-1]
    return value


def matches(item: dict, args: dict, min_rank: int) -> bool:
    rank = LEVEL_RANK.get(item["level"])
    if rank is not None and rank < min_rank:
        return False
    fields = " ".join(f"{key}={display_value(value)}" for key, value in item["fields"])
    text = f"{item['name']} {fields}"
    if js_truthy(args.get("bot")):
        pattern = r"(?:^|\s)bot=" + js_to_string(args["bot"]) + r"(?:\s|$)"
        if not re.search(pattern, text):
            return False
    if js_truthy(args.get("group")):
        group = ""
        for key, value in item["fields"]:
            if key in ("group", "chat"):
                group = value
                break
        if not display_value(group).startswith(js_to_string(args["group"])):
            return False
    if js_truthy(args.get("event")) and js_to_string(args["event"]) not in item["name"]:
        return False
    if js_truthy(args.get("grep")) and js_to_string(args["grep"]) not in text:
        return False
    return True


def _colorize(level: str, text: str, enabled: bool) -> str:
    if not enabled:
        return text
    return LEVEL_STYLE[level]["color"] + text + "\x1b[0m"


def format_item(item: dict, args: dict, min_rank: int) -> str:
    if not matches(item, args, min_rank):
        return ""
    style = LEVEL_STYLE[item["level"]]
    level = item["level"]
    head = (
        f"{item['time'] or '--:--:--'} {style['symbol']} "
        f"{_colorize(level, level.upper().ljust(5), bool(args.get('color')))}"
    )
    lines = [f"{head} {item['name']}"]
    if item["fields"]:
        rendered = "  ".join(f"{key}={display_value(value)}" for key, value in item["fields"])
        lines.append(f"         ↳ {rendered}")
    return "\n".join(lines)


def print_lines(text: str, args: dict, min_rank: int, out=None) -> None:
    out = sys.stdout if out is None else out
    for line in re.split(r"\r?\n", text):
        if not js_trim(line):
            continue
        if _CONTINUATION_RE.match(line):
            out.write(f"         ↳ {_ARROW_PREFIX_RE.sub('', js_trim(line))}\n")
            continue
        rendered = format_item(parse_line(line), args, min_rank)
        if rendered:
            out.write(rendered + "\n")
    out.flush()


def _js_integer(value):
    if isinstance(value, float):
        if math.isnan(value):
            return 0
        if math.isinf(value):
            return value
    return math.trunc(value)


def read_tail(path: str, lines, args: dict, min_rank: int, out=None) -> dict:
    if not os.path.exists(path):
        return {"offset": 0}
    size = os.stat(path).st_size
    window = max(64 * 1024, lines * 300)
    start = max(0, size - window)
    if isinstance(start, float):
        start = int(start)
    with open(path, "rb") as handle:
        handle.seek(start)
        data = handle.read()
    text = data.decode("utf-8", errors="replace")
    rows = re.split(r"\r?\n", text)
    slice_start = _js_integer(-lines - 1)
    if isinstance(slice_start, float):
        selected = rows[:] if slice_start < 0 else []
    elif slice_start < 0:
        selected = rows[max(0, len(rows) + slice_start):]
    else:
        selected = rows[slice_start:]
    print_lines("\n".join(selected), args, min_rank, out)
    return {"offset": size}


def follow(files, args: dict, min_rank: int, out=None, interval: float = 0.5):
    out = sys.stdout if out is None else out
    offsets = {path: os.stat(path).st_size for path in files}
    while True:
        for path in files:
            if not os.path.exists(path):
                continue
            size = os.stat(path).st_size
            previous = offsets.get(path, 0)
            if size < previous:
                offsets[path] = 0
            start = offsets.get(path, 0)
            if size <= start:
                continue
            with open(path, "rb") as handle:
                handle.seek(start)
                data = handle.read(size - start)
            print_lines(data.decode("utf-8", errors="replace"), args, min_rank, out)
            offsets[path] = size
        time.sleep(interval)


def _read_stdin(args: dict, min_rank: int, out=None) -> None:
    source = getattr(sys.stdin, "buffer", sys.stdin)
    decoder = codecs.getincrementaldecoder("utf-8")("replace")
    buffer = ""
    while True:
        chunk = source.read(65536)
        if not chunk:
            break
        decoded = chunk if isinstance(chunk, str) else decoder.decode(chunk)
        buffer += decoded
        rows = re.split(r"\r?\n", buffer)
        buffer = rows.pop()
        print_lines("\n".join(rows), args, min_rank, out)
    buffer += decoder.decode(b"", final=True)
    if buffer:
        print_lines(buffer, args, min_rank, out)


def main(argv=None, color=None):
    argv = sys.argv[1:] if argv is None else argv
    if color is None:
        color = sys.stdout.isatty()
    args = parse_args(argv, color=color)
    if args.get("help"):
        print(HELP)
        return 0
    min_rank = LEVEL_RANK.get(args["level"], 10)

    if not args["stdin"]:
        raw_files = args["files"] if args["files"] else ["logs/out.log"]
        files = [os.path.abspath(file) for file in raw_files]
        for path in files:
            if os.path.exists(path):
                read_tail(path, args["lines"], args, min_rank)
            else:
                print(f"[logs] not found: {path}", file=sys.stderr)
        if args["follow"]:
            try:
                follow(files, args, min_rank)
            except KeyboardInterrupt:
                return 130
        return 0

    _read_stdin(args, min_rank)
    return 0


if __name__ == "__main__":
    sys.exit(main())
