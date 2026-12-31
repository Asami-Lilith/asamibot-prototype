"""Small JavaScript-compatibility helpers used by the Python CLI ports.

Only the behaviour needed by the ported scripts is reproduced here.  The
server runs Python 3.11, so this module sticks to the standard library and to
APIs available in 3.11.
"""

from __future__ import annotations

import json
import math
import re
from datetime import datetime, timezone

# ECMAScript WhiteSpace + LineTerminator, including the BOM.
JS_WHITESPACE = "\t\n\v\f\r \u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000\ufeff"
_JS_WS_CLASS = "[" + JS_WHITESPACE + "]"
JS_WS_RE = re.compile(_JS_WS_CLASS + "+")
JS_TRIM_RE = re.compile(r"^" + _JS_WS_CLASS + r"+|" + _JS_WS_CLASS + r"+$")
JS_TRIM_END_RE = re.compile(_JS_WS_CLASS + r"+$")
_NON_BMP_RE = re.compile(r"[^\u0000-\uffff]")


def js_trim(text: str) -> str:
    """String.prototype.trim()."""
    return JS_TRIM_RE.sub("", text)


def js_trim_end(text: str) -> str:
    """String.prototype.trimEnd()."""
    return JS_TRIM_END_RE.sub("", text)


def js_truthy(value) -> bool:
    """JavaScript truthiness (empty arrays and objects are truthy)."""
    if value is None or value is False:
        return False
    if isinstance(value, bool):
        return True
    if isinstance(value, (int, float)):
        return not (value == 0 or (isinstance(value, float) and math.isnan(value)))
    if isinstance(value, str):
        return value != ""
    return True


def js_to_string(value) -> str:
    """A close approximation of String(value) for the values used here."""
    if value is None:
        return "null"
    if value is True:
        return "true"
    if value is False:
        return "false"
    if isinstance(value, int):
        return str(value)
    if isinstance(value, float):
        if math.isnan(value):
            return "NaN"
        if math.isinf(value):
            return "Infinity" if value > 0 else "-Infinity"
        if value == 0:
            return "0"
        if value.is_integer() and abs(value) < 1e21:
            return str(int(value))
        return repr(value)
    if isinstance(value, list):
        return ",".join("" if item is None else js_to_string(item) for item in value)
    if isinstance(value, dict):
        return "[object Object]"
    return str(value)


def js_nullish_string(value) -> str:
    """String(value ?? '')."""
    return "" if value is None else js_to_string(value)


def js_or(*values):
    """Return the first truthy value, or the last value when all are falsy."""
    for value in values[:-1]:
        if js_truthy(value):
            return value
    return values[-1] if values else None


def js_len(text: str) -> int:
    """String.length (UTF-16 code units)."""
    if _NON_BMP_RE.search(text) is None:
        return len(text)
    return len(text.encode("utf-16-le", "surrogatepass")) // 2


def js_slice(text: str, start: int, end=None) -> str:
    """String.prototype.slice(start, end) with integer arguments."""
    if start == 0 and end is not None and len(text) <= end and _NON_BMP_RE.search(text) is None:
        return text
    data = text.encode("utf-16-le", "surrogatepass")
    length = len(data) // 2

    def clamp(index: int) -> int:
        if index < 0:
            return max(length + index, 0)
        return min(index, length)

    begin = clamp(start)
    finish = length if end is None else clamp(end)
    if finish <= begin:
        return ""
    # A boundary that falls inside a surrogate pair becomes U+FFFD rather than
    # an unencodable lone surrogate.
    return data[begin * 2:finish * 2].decode("utf-16-le", "replace")


def js_json_stringify(value) -> str:
    """JSON.stringify(value) without insignificant whitespace."""
    return json.dumps(value, ensure_ascii=False, separators=(",", ":"))


def js_iso_now() -> str:
    """Date.prototype.toISOString() for the current instant."""
    return datetime.now(timezone.utc).isoformat(timespec="milliseconds").replace("+00:00", "Z")
