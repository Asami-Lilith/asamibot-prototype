#!/usr/bin/env python3
"""Minimal MCP stdio server (standard library only) used as a plugin example.

Methods: initialize, notifications/initialized, ping, tools/list, tools/call.
Tool: current_time(timezone_offset_hours?) -> local/offset ISO time.
"""
import datetime
import json
import sys

TOOLS = [
    {
        "name": "current_time",
        "description": "Return the current time, optionally at a fixed UTC offset.",
        "inputSchema": {
            "type": "object",
            "properties": {
                "utc_offset_hours": {"type": "number", "minimum": -12, "maximum": 14},
            },
        },
    }
]


def write(obj):
    sys.stdout.write(json.dumps(obj, ensure_ascii=False) + "\n")
    sys.stdout.flush()


def call_tool(name, args):
    if name != "current_time":
        return {"content": [{"type": "text", "text": "unknown tool: " + name}], "isError": True}
    offset = args.get("utc_offset_hours")
    if isinstance(offset, (int, float)) and -12 <= offset <= 14:
        tz = datetime.timezone(datetime.timedelta(hours=offset))
        now = datetime.datetime.now(tz).isoformat(timespec="seconds")
    else:
        now = datetime.datetime.now().astimezone().isoformat(timespec="seconds")
    return {"content": [{"type": "text", "text": now}]}


def main():
    for line in sys.stdin:
        line = line.strip()
        if not line:
            continue
        try:
            msg = json.loads(line)
        except Exception:
            write({"jsonrpc": "2.0", "id": None, "error": {"code": -32700, "message": "parse error"}})
            continue
        if "id" not in msg or msg.get("id") is None:
            continue  # notification
        method = msg.get("method")
        rid = msg.get("id")
        params = msg.get("params") or {}
        if method == "initialize":
            write({
                "jsonrpc": "2.0", "id": rid,
                "result": {
                    "protocolVersion": params.get("protocolVersion", "2025-06-18"),
                    "capabilities": {"tools": {"listChanged": False}},
                    "serverInfo": {"name": "example-clock", "version": "1.0.0"},
                },
            })
        elif method == "ping":
            write({"jsonrpc": "2.0", "id": rid, "result": {}})
        elif method == "tools/list":
            write({"jsonrpc": "2.0", "id": rid, "result": {"tools": TOOLS}})
        elif method == "tools/call":
            name = params.get("name", "")
            args = params.get("arguments") or {}
            if not isinstance(args, dict):
                args = {}
            write({"jsonrpc": "2.0", "id": rid, "result": call_tool(name, args)})
        else:
            write({"jsonrpc": "2.0", "id": rid, "error": {"code": -32601, "message": "method not found"}})


if __name__ == "__main__":
    main()
