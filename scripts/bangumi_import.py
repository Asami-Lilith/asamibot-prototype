#!/usr/bin/env python3
"""Build a small SQLite database from the official Bangumi Archive dump.

Python port of the original scripts/bangumi-import.mjs.  Zip members are
streamed with the standard-library zipfile module rather than an external
`unzip` command, and SQLite is accessed through the standard-library sqlite3
module.  The accepted files, field selection, filters, schema and tags match
the original importer.

Usage:
  python3 scripts/bangumi_import.py --zip "dump-2026-12-01.zip" --out state/bangumi.db
  python3 scripts/bangumi_import.py --dir ./dump --out state/bangumi.db
"""

from __future__ import annotations

import argparse
import io
import json
import os
import re
import sqlite3
import sys
import zipfile

sys.dont_write_bytecode = True

from qqlib.bangumi_tags import (  # noqa: E402
    canonical_eye_color,
    canonical_hair_color,
    canonical_tag,
)
from qqlib.jsutil import (  # noqa: E402
    JS_WS_RE,
    js_iso_now,
    js_json_stringify,
    js_len,
    js_nullish_string,
    js_or,
    js_slice,
    js_to_string,
    js_trim,
    js_trim_end,
    js_truthy,
)

PROFILE_KEYS = [
    "声优", "CV", "所属", "生日", "年龄", "身高", "体重", "血型", "星座",
    "出生地", "兴趣", "特技", "种族", "职业", "属性", "发色", "瞳色",
]

SUBJECT_ANIME = 2
SUBJECT_BOOK = 1
SUBJECT_GAME = 4

SCHEMA_SQL = """CREATE TABLE characters (
      id INTEGER PRIMARY KEY,
      name TEXT NOT NULL,
      cn_name TEXT,
      aliases TEXT,
      summary TEXT,
      collects INTEGER,
      comments INTEGER,
      gender TEXT,
      profile TEXT
    );
    CREATE TABLE subjects (
      id INTEGER PRIMARY KEY,
      name TEXT NOT NULL,
      name_cn TEXT,
      score REAL,
      rank INTEGER,
      date TEXT,
      nsfw INTEGER NOT NULL DEFAULT 0,
      summary TEXT,
      tags TEXT,
      kind TEXT NOT NULL DEFAULT '动漫'
    );
    CREATE TABLE character_tags (
      character_id INTEGER NOT NULL,
      tag TEXT NOT NULL,
      PRIMARY KEY (character_id, tag)
    );
    CREATE TABLE subject_tags (
      subject_id INTEGER NOT NULL,
      tag TEXT NOT NULL,
      PRIMARY KEY (subject_id, tag)
    );
    CREATE TABLE links (
      character_id INTEGER NOT NULL,
      subject_id INTEGER NOT NULL,
      type INTEGER NOT NULL,
      ord INTEGER,
      PRIMARY KEY (character_id, subject_id)
    );
    CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT);"""

KEPT_TAG_SQL = """CREATE TABLE kept_tag (tag TEXT PRIMARY KEY);
    INSERT INTO kept_tag SELECT tag FROM (
      SELECT tag FROM subject_tags GROUP BY tag ORDER BY count(*) DESC LIMIT 2500
    );
    DELETE FROM subject_tags WHERE tag NOT IN (SELECT tag FROM kept_tag);"""

JOIN_SQL = """INSERT OR IGNORE INTO character_tags (character_id, tag)
    SELECT l.character_id, st.tag
    FROM links l JOIN subject_tags st ON st.subject_id = l.subject_id;
    DROP TABLE subject_tags;
    DROP TABLE kept_tag;"""

INDEXES = (
    "CREATE INDEX links_subject ON links (subject_id)",
    "CREATE INDEX links_type ON links (type)",
    "CREATE INDEX characters_name ON characters (name)",
    "CREATE INDEX characters_gender ON characters (gender)",
    "CREATE INDEX subjects_kind ON subjects (kind)",
    "CREATE INDEX character_tags_tag ON character_tags (tag)",
    "CREATE INDEX subjects_name ON subjects (name)",
    "CREATE INDEX subjects_name_cn ON subjects (name_cn)",
)


def _is_number(value) -> bool:
    return isinstance(value, (int, float)) and not isinstance(value, bool)


def _num_eq(value, expected) -> bool:
    return _is_number(value) and value == expected


def character_profile(fields):
    """Pick the human-readable infobox fields worth keeping for display."""
    profile = {}
    if not isinstance(fields, dict):
        fields = {}
    for key in PROFILE_KEYS:
        value = fields.get(key)
        if not js_truthy(value):
            continue
        text = JS_WS_RE.sub(" ", js_to_string(value))
        profile[key] = js_slice(js_trim(text), 0, 120)
    return profile if profile else None


def subject_kind(row):
    """Map one subject row to 动漫 / 漫画 / 小说 / 游戏 (None = not ACGN)."""
    if _num_eq(row.get("type"), SUBJECT_ANIME):
        return "动漫"
    if _num_eq(row.get("type"), SUBJECT_GAME):
        return "游戏"
    if _num_eq(row.get("type"), SUBJECT_BOOK):
        platform = row.get("platform")
        if _num_eq(platform, 1001) or _num_eq(platform, 1004):
            return "漫画"
        if _num_eq(platform, 1002):
            return "小说"
    return None


def parse_infobox(infobox):
    """Pull 简体中文名, 别名 and friends out of the raw wiki infobox."""
    out = {"cn": "", "aliases": [], "fields": {}}
    if not js_truthy(infobox):
        return out
    text = js_to_string(infobox).replace("\r\n", "\n")
    lines = text.split("\n")
    index = 0
    while index < len(lines):
        match = re.match(r"^\|\s*([^=]+?)\s*=\s*(.*)$", js_trim(lines[index]))
        if not match:
            index += 1
            continue
        key = js_trim(match.group(1))
        value = js_trim(match.group(2))
        if key == "别名":
            entries = []
            depth = value.count("{") - value.count("}")
            index += 1
            while index < len(lines) and (depth > 0 or js_trim(lines[index]).startswith("[")):
                line = js_trim(lines[index])
                depth += line.count("{") - line.count("}")
                item = re.fullmatch(r"\[(.*)\]", line)
                if item:
                    raw = item.group(1)
                    pipe = raw.find("|")
                    name = js_trim(raw[pipe + 1:] if pipe >= 0 else raw)
                    if name and not re.fullmatch(r"(纯假名|罗马字)", name):
                        entries.append(name)
                index += 1
            out["aliases"].extend(entries)
            continue
        if key == "简体中文名":
            out["cn"] = value
        out["fields"][key] = value
        index += 1
    unique = list(dict.fromkeys(out["aliases"]))
    out["aliases"] = [name for name in unique if name and name != out["cn"]][:12]
    return out


def split_tags(value, limit=12):
    """Split one infobox value into individual tags (`a、b/c` -> a, b, c)."""
    if limit <= 0:
        return []
    parts = re.split(r"[、,，/／|]+", js_nullish_string(value))
    seen = set()
    result = []
    for part in parts:
        part = js_trim(part)
        if not part:
            continue
        part = js_slice(part, 0, 40)
        if part in seen:
            continue
        seen.add(part)
        result.append(part)
        if len(result) >= limit:
            break
    return result


def normalize_gender(value):
    """Map the free-text 性别 field onto 男 / 女 / 无 / None."""
    text = js_trim(js_nullish_string(value))
    if not text:
        return None
    if re.search(r"无性|不明|未知|unknown|none", text, re.IGNORECASE):
        return "无"
    if re.search(r"[男女]$", text):
        return "男" if text.endswith("男") else "女"
    if re.match(r"^男", text):
        return "男"
    if re.match(r"^女", text):
        return "女"
    return None


def clean_summary(text, limit):
    """Normalize a wiki summary: drop CRLF, collapse runs of blank lines."""
    value = js_nullish_string(text).replace("\r\n", "\n")
    value = re.sub(r"\n{3,}", "\n\n", value)
    value = js_trim(value)
    if js_len(value) > limit:
        return js_trim_end(js_slice(value, 0, limit - 1)) + "…"
    return value


class _ArgumentParser(argparse.ArgumentParser):
    def error(self, message):
        self.print_usage(sys.stderr)
        raise ValueError(message)


def parse_args(argv):
    parser = _ArgumentParser(prog="bangumi-import", add_help=False, allow_abbrev=False)
    parser.add_argument("--zip", dest="zip", default=None)
    parser.add_argument("--dir", dest="dir", default=None)
    parser.add_argument("--out", dest="out", default="state/bangumi.db")
    return vars(parser.parse_args(argv))


def _read_lines(stream, accept, on_record, label):
    count = 0
    for line in stream:
        if not line.strip():
            continue
        count += 1
        if accept is not None and not accept(line):
            if count % 200_000 == 0:
                sys.stderr.write(f"  {label}: {count:,}\n")
            continue
        on_record(json.loads(line))
        if count % 200_000 == 0:
            sys.stderr.write(f"  {label}: {count:,}\n")
    return count


def read_from_zip(zip_path, entry, accept, on_record, label):
    """Stream one JSONL file from a zip member, parsing only accepted lines."""
    with zipfile.ZipFile(zip_path) as archive:
        with archive.open(entry) as raw:
            stream = io.TextIOWrapper(
                raw, encoding="utf-8", errors="replace", newline=None
            )
            return _read_lines(stream, accept, on_record, label)


def read_from_dir(path, accept, on_record, label):
    """Stream one JSONL file from a directory."""
    with open(path, "r", encoding="utf-8", errors="replace", newline=None) as stream:
        return _read_lines(stream, accept, on_record, label)


def _remove_if_exists(path):
    try:
        os.remove(path)
    except FileNotFoundError:
        pass


def main(argv=None):
    parsed = parse_args(sys.argv[1:] if argv is None else argv)
    zip_arg = parsed.get("zip")
    dir_arg = parsed.get("dir")
    out = parsed.get("out")
    source = (
        os.path.abspath(zip_arg)
        if js_truthy(zip_arg)
        else os.path.abspath(dir_arg) if js_truthy(dir_arg) else None
    )
    if not source:
        raise RuntimeError("pass --zip <dump.zip> or --dir <extracted dump>")
    if js_truthy(zip_arg) and not os.path.exists(source):
        raise RuntimeError(f"zip not found: {source}")
    target = os.path.abspath(out)
    os.makedirs(os.path.dirname(target), exist_ok=True)
    _remove_if_exists(target)
    _remove_if_exists(f"{target}-wal")
    _remove_if_exists(f"{target}-shm")

    def read(entry, accept, on_record):
        if js_truthy(zip_arg):
            return read_from_zip(source, entry, accept, on_record, entry)
        return read_from_dir(
            os.path.abspath(os.path.join(source, entry)), accept, on_record, entry
        )

    db = sqlite3.connect(target, isolation_level=None)
    try:
        db.execute("PRAGMA journal_mode = OFF")
        db.execute("PRAGMA synchronous = OFF")
        db.execute("PRAGMA temp_store = MEMORY")
        db.executescript(SCHEMA_SQL)

        anime = set()
        kinds = {}
        insert_subject_tag = db.cursor()
        insert_subject = db.cursor()

        def on_subject(row):
            kind = subject_kind(row)
            if not kind or row.get("nsfw") is True:
                return
            if kind == "动漫":
                anime.add(row.get("id"))
            kinds[row.get("id")] = kind
            tags_value = row.get("tags")
            if isinstance(tags_value, list):
                tags = js_json_stringify(
                    [
                        tag.get("name") if isinstance(tag, dict) else None
                        for tag in tags_value[:12]
                    ]
                )
            else:
                tags = None
            kind_is_anime = kind == "动漫"
            insert_subject.execute(
                "INSERT INTO subjects (id, name, name_cn, score, rank, date, nsfw, summary, tags, kind)"
                " VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
                (
                    row.get("id"),
                    js_or(row.get("name"), ""),
                    js_or(row.get("name_cn"), None),
                    row.get("score") if _is_number(row.get("score")) else None,
                    row.get("rank") if _is_number(row.get("rank")) else None,
                    js_or(row.get("date"), None),
                    0,
                    clean_summary(row.get("summary"), 600) if kind_is_anime else None,
                    tags if kind_is_anime else None,
                    kind,
                ),
            )
            tag_rows = row.get("tags")
            if tag_rows is None:
                tag_rows = []
            for tag in tag_rows:
                name = tag.get("name") if isinstance(tag, dict) else None
                if js_truthy(name):
                    insert_subject_tag.execute(
                        "INSERT OR IGNORE INTO subject_tags (subject_id, tag) VALUES (?, ?)",
                        (row.get("id"), canonical_tag(name)),
                    )

        sys.stderr.write("subjects (ACGN, nsfw excluded)…\n")
        db.execute("BEGIN")
        read("subject.jsonlines", lambda line: '"nsfw":true' not in line, on_subject)
        db.execute("COMMIT")
        db.executescript(KEPT_TAG_SQL)

        characters = set()
        persons = {}
        insert_character = db.cursor()
        insert_character_tag = db.cursor()

        def on_character(row):
            if not _num_eq(row.get("role"), 1):
                return
            info = parse_infobox(row.get("infobox"))
            characters.add(row.get("id"))
            gender = normalize_gender(info["fields"].get("性别"))
            profile = character_profile(info["fields"])
            insert_character.execute(
                "INSERT INTO characters (id, name, cn_name, aliases, summary, collects, comments, gender, profile)"
                " VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
                (
                    row.get("id"),
                    js_or(row.get("name"), ""),
                    js_or(info.get("cn"), None),
                    js_json_stringify(info["aliases"]) if info["aliases"] else None,
                    clean_summary(row.get("summary"), 700),
                    row.get("collects"),
                    row.get("comments"),
                    gender,
                    js_json_stringify(profile) if profile else None,
                ),
            )
            tags = {}

            def canon(tag, kind=None):
                if kind == "hair":
                    return canonical_hair_color(tag)
                if kind == "eye":
                    return canonical_eye_color(tag)
                return canonical_tag(tag)

            def add(value, limit, kind=None):
                for tag in split_tags(value, limit):
                    tags[canon(tag, kind)] = None

            add(info["fields"].get("声优"), 4)
            add(info["fields"].get("CV"), 4)
            for key in ["属性", "屬性", "种族", "职业", "星座", "兴趣", "特技"]:
                add(info["fields"].get(key), 3)
            add(info["fields"].get("发色"), 3, "hair")
            add(info["fields"].get("瞳色"), 3, "eye")
            if gender:
                tags[gender] = None
            for tag in tags:
                insert_character_tag.execute(
                    "INSERT OR IGNORE INTO character_tags (character_id, tag) VALUES (?, ?)",
                    (row.get("id"), tag),
                )

        sys.stderr.write("characters…\n")
        db.execute("BEGIN")
        read("character.jsonlines", lambda line: '"role":1,' in line, on_character)
        db.execute("COMMIT")

        sys.stderr.write("persons…\n")
        read(
            "person.jsonlines",
            lambda line: '"type":1,' in line,
            lambda row: persons.__setitem__(row.get("id"), row.get("name"))
            if _num_eq(row.get("type"), 1) and js_truthy(row.get("name"))
            else None,
        )

        sys.stderr.write("person-characters (voice actors)…\n")

        def on_person_character(row):
            if not _num_eq(row.get("type"), 0):
                return
            if row.get("subject_id") not in kinds or row.get("character_id") not in characters:
                return
            name = persons.get(row.get("person_id"))
            if not js_truthy(name):
                return
            for tag in split_tags(name, 1):
                insert_character_tag.execute(
                    "INSERT OR IGNORE INTO character_tags (character_id, tag) VALUES (?, ?)",
                    (row.get("character_id"), tag.lower()),
                )

        read("person-characters.jsonlines", None, on_person_character)

        insert_link = db.cursor()
        links = 0

        def on_subject_character(row):
            nonlocal links
            if row.get("subject_id") not in kinds:
                return
            if row.get("character_id") not in characters:
                return
            link_type = row.get("type")
            if not _num_eq(link_type, 1) and not _num_eq(link_type, 2) and not _num_eq(link_type, 3):
                return
            order = row.get("order")
            insert_link.execute(
                "INSERT OR IGNORE INTO links (character_id, subject_id, type, ord) VALUES (?, ?, ?, ?)",
                (
                    row.get("character_id"),
                    row.get("subject_id"),
                    link_type,
                    0 if order is None else order,
                ),
            )
            links += 1

        sys.stderr.write("subject-characters…\n")
        db.execute("BEGIN")
        read("subject-characters.jsonlines", None, on_subject_character)
        db.execute("COMMIT")
        db.executescript(JOIN_SQL)

        orphans = db.execute(
            "DELETE FROM characters WHERE id NOT IN (SELECT character_id FROM links)"
        )
        orphan_count = orphans.rowcount
        kept_characters = db.execute("SELECT count(*) AS n FROM characters").fetchone()[0]
        sys.stderr.write(
            f"dropped {orphan_count} orphan character(s), kept {kept_characters}\n"
        )

        sys.stderr.write("indexes…\n")
        for statement in INDEXES:
            db.execute(statement)
        meta = (
            ("source", "zip" if js_truthy(zip_arg) else "dir"),
            ("built_at", js_iso_now()),
            ("anime_subjects", str(len(anime))),
            ("acgn_subjects", str(len(kinds))),
            ("characters", str(kept_characters)),
            ("links", str(links)),
            ("nsfw_filtered", "true"),
            ("with_tags", "true"),
        )
        for key, value in meta:
            db.execute("INSERT INTO meta (key, value) VALUES (?, ?)", (key, value))
        db.execute("ANALYZE")
        db.execute("VACUUM")
    finally:
        db.close()

    size = os.path.getsize(target)
    sys.stderr.write(
        f"done: {target} ({size / 1024 / 1024:.1f} MB),"
        f" anime={len(anime)}, characters={len(characters)}, links={links}\n"
    )


def run_cli(argv=None) -> int:
    try:
        main(argv)
    except Exception as error:  # noqa: BLE001 - report a user-facing one-line error
        print(f"Error: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(run_cli())
