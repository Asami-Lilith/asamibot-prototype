"""Kaomoji data validation used by kaomoji_check.py."""

from __future__ import annotations

import json
import re
import unicodedata
from pathlib import Path

from .jsutil import js_to_string, js_trim, js_truthy

DATA_PATH = Path(__file__).resolve().parents[2] / "src" / "kaomoji" / "data.json"

MAX_WIDTH = 20
_GROUP_ID_RE = re.compile(r"^[a-z][a-z0-9-]*$")
_FORBIDDEN_RE = re.compile(
    "[\n\r\t\x00-\x1f\x7f\u200b-\u200f\u202a-\u202e\u2060-\u206f\ufeff]"
)
_EMOJI_RE = re.compile(
    "[\U0001f000-\U0001faff\ufe0f\u200d\U0001f3fb-\U0001f3ff]"
)
_RARE_SCRIPT_RE = re.compile(
    "["
    "\u0530-\u058f\u10a0-\u10ff\u0b80-\u0bff\u0c00-\u0c7f\u0c80-\u0cff"
    "\u0d00-\u0d7f\u0d80-\u0dff\u0f00-\u0fff\u1000-\u109f\u1780-\u17ff"
    "\u1800-\u18af\u0900-\u097f\u0980-\u09ff\u0a00-\u0a7f\u0a80-\u0aff"
    "\u0b00-\u0b7f"
    "]"
)


def load_data(path=None):
    with open(path or DATA_PATH, "r", encoding="utf-8") as handle:
        return json.load(handle)


def display_width(text) -> int:
    """Display width, counting CJK/full-width glyphs as two columns."""
    width = 0
    for char in js_to_string(text):
        if unicodedata.category(char).startswith("M"):
            continue
        code = ord(char)
        wide = code >= 0x1100 and (
            code <= 0x115F
            or code == 0x2329
            or code == 0x232A
            or (0x2E80 <= code <= 0xA4CF and code != 0x303F)
            or (0xAC00 <= code <= 0xD7A3)
            or (0xF900 <= code <= 0xFAFF)
            or (0xFE30 <= code <= 0xFE6F)
            or (0xFF00 <= code <= 0xFF60)
            or (0xFFE0 <= code <= 0xFFE6)
        )
        width += 2 if wide else 1
    return width


def validate_kaomoji_data(data=None) -> list:
    """Validate bundled data; return a list of human-readable problems."""
    if data is None:
        data = load_data()
    errors = []
    seen = {}
    groups = data.get("groups") if isinstance(data, dict) else None
    # JS: `!groups || typeof groups !== "object"`; arrays are objects and are
    # iterated by Object.entries with stringified indices.
    if not isinstance(groups, (dict, list)):
        return ["groups is missing"]
    items = (
        groups.items()
        if isinstance(groups, dict)
        else ((str(index), group) for index, group in enumerate(groups))
    )
    for group_id, group in items:
        group_id = js_to_string(group_id)
        if not _GROUP_ID_RE.fullmatch(group_id):
            errors.append(f"invalid group id: {group_id}")
        group_dict = group if isinstance(group, dict) else {}
        if not js_truthy(group_dict.get("label")):
            errors.append(f"{group_id}: missing label")
        faces = group_dict.get("faces")
        if not isinstance(faces, list) or len(faces) < 4:
            errors.append(f"{group_id}: expected at least 4 faces")
            continue
        for face in faces:
            if not isinstance(face, str) or not js_trim(face):
                errors.append(f"{group_id}: empty face")
                continue
            if _FORBIDDEN_RE.search(face):
                errors.append(f"{group_id}: control/zero-width character in {face}")
            if _EMOJI_RE.search(face):
                errors.append(f"{group_id}: emoji in {face}")
            if _RARE_SCRIPT_RE.search(face):
                errors.append(f"{group_id}: rare script in {face}")
            width = display_width(face)
            if width > MAX_WIDTH:
                errors.append(f"{group_id}: too wide ({width}): {face}")
            if face in seen:
                errors.append(f"{group_id}: duplicate {face} (also in {seen[face]})")
            else:
                seen[face] = group_id
    return errors
