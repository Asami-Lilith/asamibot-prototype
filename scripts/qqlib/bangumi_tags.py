"""Tag normalization and synonyms (Python port of src/bangumi/tags.js)."""

from __future__ import annotations

import re

from .jsutil import JS_WS_RE, js_nullish_string, js_trim

CHAR_MAP = (
    (re.compile(r"[髪髮]"), "发"),
    (re.compile(r"黒"), "黑"),
    (re.compile(r"銀"), "银"),
    (re.compile(r"藍"), "蓝"),
    (re.compile(r"[綠緑]"), "绿"),
    (re.compile(r"紅"), "红"),
    (re.compile(r"黃"), "黄"),
)

HAIR = ["黑", "白", "金", "红", "银", "棕", "茶", "粉", "蓝", "青", "紫", "绿", "灰", "橙"]
EYE = HAIR

GENERIC = {}


def _register(canonical, terms):
    for term in terms:
        GENERIC[normalize_tag(term)] = canonical


def normalize_tag(text) -> str:
    """Lowercase, collapse spaces and fold Japanese/traditional variants."""
    value = js_nullish_string(text).lower()
    value = JS_WS_RE.sub(" ", value)
    value = js_trim(value)
    for pattern, replacement in CHAR_MAP:
        value = pattern.sub(replacement, value)
    return value


_register("黑发", ["黑发", "黑头发", "黑色头发", "黑髪", "黒髪"])
_register("白发", ["白发", "白头发", "白色头发", "白髪"])
_register("金发", ["金发", "金头发", "金色头发", "金髪", "金色"])
_register("红发", ["红发", "红头发", "红色头发", "赤发", "赤髪"])
_register("银发", ["银发", "银头发", "银色头发", "銀髪"])
_register("棕发", ["棕发", "棕头发", "棕色头发", "茶发", "茶色头发", "棕髪"])
_register("粉发", ["粉发", "粉头发", "粉色头发", "粉红头发"])
_register("蓝发", ["蓝发", "蓝头发", "蓝色头发", "青发", "藍髪"])
_register("紫发", ["紫发", "紫头发", "紫色头发"])
_register("绿发", ["绿发", "绿头发", "绿色头发", "緑髪"])
_register("灰发", ["灰发", "灰头发", "灰色头发"])
_register("长发", ["长发", "长头发", "长髪", "长发色"])
_register("短发", ["短发", "短头发", "短髪"])

for _color in EYE:
    _register(
        f"{_color}瞳",
        [f"{_color}瞳", f"{_color}眼", f"{_color}眼睛", f"{_color}色眼睛", f"{_color}色瞳"],
    )

_HAIR_RE = re.compile(r"^(.+?)(?:色|发|头发|髪)$")
_EYE_RE = re.compile(r"^(.+?)(?:色|瞳|眼|眼睛)$")


def canonical_tag(text) -> str:
    """Canonical form of a generic tag word."""
    value = normalize_tag(text)
    return GENERIC.get(value, value)


def canonical_hair_color(text) -> str:
    """Canonical hair colour: 黑色 / 黑髪 / 纯白色 / 灰白 -> 黑发 / 白发."""
    value = normalize_tag(text)
    mapped = GENERIC.get(value)
    if mapped is not None:
        return mapped
    match = _HAIR_RE.match(value)
    if match and match.group(1) in HAIR:
        return f"{match.group(1)}发"
    color = next((char for char in value if char in HAIR), None)
    return f"{color}发" if color else value


def canonical_eye_color(text) -> str:
    """Canonical eye colour: 绿色 / 绿瞳 -> 绿瞳."""
    value = normalize_tag(text)
    mapped = GENERIC.get(value)
    if mapped is not None:
        return mapped
    match = _EYE_RE.match(value)
    if match and match.group(1) in EYE:
        return f"{match.group(1)}瞳"
    color = next((char for char in value if char in EYE), None)
    return f"{color}瞳" if color else value
