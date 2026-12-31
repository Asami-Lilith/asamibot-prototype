#!/usr/bin/env python3
"""unittest coverage for the Python CLI ports (Python 3.11 compatible)."""

import contextlib
import io
import json
import os
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import unittest
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPTS = ROOT / "scripts"
sys.dont_write_bytecode = True
sys.path.insert(0, str(SCRIPTS))

import bangumi_import  # noqa: E402
import logs as logs_cli  # noqa: E402
from qqlib import bangumi_tags  # noqa: E402
from qqlib import config as config_lib  # noqa: E402
from qqlib import kaomoji as kaomoji_lib  # noqa: E402
from qqlib import workspace as workspace_lib  # noqa: E402


def isolated_env(home, extra=None):
    """A subprocess env with all real DSH/QQ credential overrides removed."""
    env = {}
    skip_exact = {
        "DSH_HOME",
        "DSH_QQ_APP_ID",
        "DSH_QQ_APP_SECRET",
        "QQ_APP_ID",
        "QQ_APP_SECRET",
    }
    for key, value in os.environ.items():
        if key.startswith("DSH_QQ_") or key.startswith("QQ_BOT_") or key in skip_exact:
            continue
        env[key] = value
    env.update(
        {
            "HOME": str(home),
            "DSH_HOME": str(home),
            "PYTHONDONTWRITEBYTECODE": "1",
        }
    )
    if extra:
        env.update(extra)
    return env


def run_script(name, args=(), cwd=None, env=None, input_text=None):
    return subprocess.run(
        [sys.executable, "-B", str(SCRIPTS / name), *args],
        cwd=cwd,
        env=env,
        input=input_text,
        text=True,
        capture_output=True,
        check=False,
        timeout=120,
    )


class DoctorAndConfigTests(unittest.TestCase):
    def test_doctor_without_credentials(self):
        with tempfile.TemporaryDirectory() as tmp:
            home = Path(tmp)
            result = run_script("doctor.py", cwd=tmp, env=isolated_env(home))
            self.assertEqual(result.returncode, 1)
            self.assertEqual(result.stdout, "")
            expected = (
                "[doctor] no QQ bot configured: set QQ_BOT_APP_ID and QQ_BOT_SECRET"
                f" (or create {home / 'qq' / 'config.json'} from config.example.json)"
            )
            self.assertEqual(result.stderr.strip(), expected)

    def test_doctor_reports_malformed_config_without_network(self):
        with tempfile.TemporaryDirectory() as tmp:
            home = Path(tmp)
            (home / "qq").mkdir()
            config_path = home / "qq" / "config.json"
            config_path.write_text("{", encoding="utf-8")
            result = run_script("doctor.py", cwd=tmp, env=isolated_env(home))
            self.assertEqual(result.returncode, 1)
            self.assertEqual(result.stdout, "")
            self.assertTrue(
                result.stderr.startswith(f"[doctor] cannot parse {config_path}:"),
                result.stderr,
            )

    def test_env_loader_config_path_and_normalization(self):
        parsed = config_lib.parse_env(
            '# comment\n\nexport A="x y"\nB=\'q\'\nC=plain # kept\nNOT A LINE\n'
        )
        self.assertEqual(parsed, {"A": "x y", "B": "q", "C": "plain # kept"})
        self.assertEqual(config_lib.parse_env(None), {})

        with tempfile.TemporaryDirectory() as tmp:
            home = Path(tmp)
            env_file = home / "custom.env"
            env_file.write_text("A=file\nB=file\nC='quoted'\n", encoding="utf-8")
            env = {"A": "existing"}
            loaded = config_lib.load_env_file(str(env_file), env)
            self.assertFalse(loaded["skipped"])
            self.assertEqual(loaded["loaded"], 2)
            self.assertEqual(env, {"A": "existing", "B": "file", "C": "quoted"})
            missing = config_lib.load_env_file(str(home / "missing.env"), {})
            self.assertTrue(missing["skipped"])

            env = {"DSH_HOME": str(home), "DSH_QQ_CONFIG": str(home / "x.json")}
            self.assertEqual(
                config_lib.config_path_for({"configPath": "   "}, env),
                str(home / "x.json"),
            )
            self.assertEqual(
                config_lib.config_path_for({"configPath": " /my/cfg "}, env),
                "/my/cfg",
            )
            env["DSH_QQ_CONFIG"] = "   "
            self.assertEqual(
                config_lib.config_path_for({}, env),
                str(home / "qq" / "config.json"),
            )

            bot = config_lib.bot_from_env(
                {
                    "QQ_BOT_APP_ID": " app ",
                    "QQ_BOT_SECRET": "sec",
                    "QQ_BOT_ID": "   ",
                    "DSH_QQ_BOT_ID": "fallback",
                    "QQ_BOT_NAME": "",
                }
            )
            self.assertEqual(bot["id"], "fallback")
            self.assertEqual(bot["name"], "QQ Bot")
            self.assertEqual(bot["appId"], "app")

            file_config = {
                "bots": [
                    {"id": "one", "appId": "app", "secret": "sec"},
                    {"id": "off", "enabled": False, "appId": "a", "secret": "s"},
                ]
            }
            config, source = config_lib.normalize_config(
                file_config,
                {"DSH_HOME": str(home)},
                path=str(home / "qq" / "config.json"),
            )
            self.assertEqual(source, "file")
            self.assertEqual(config["mode"], "agent")
            self.assertEqual(config["workspaceRoot"], str(home / "qq" / "workspaces"))
            self.assertEqual(config["stateDir"], str(home / "qq" / "state"))
            self.assertEqual(config["bots"][0]["name"], "one")
            self.assertIsNot(config["bots"][0].get("enabled"), False)
            self.assertIs(config["bots"][1]["enabled"], False)
            with self.assertRaises(ValueError):
                config_lib.normalize_config(file_config, {"DSH_QQ_MODE": "bogus"})


class KaomojiTests(unittest.TestCase):
    def test_display_width(self):
        self.assertEqual(kaomoji_lib.display_width("abc"), 3)
        self.assertEqual(kaomoji_lib.display_width("中文"), 4)
        self.assertEqual(kaomoji_lib.display_width("（"), 2)
        self.assertEqual(kaomoji_lib.display_width("e\u0301"), 1)

    def test_validate_bundled_and_fixture(self):
        self.assertEqual(kaomoji_lib.validate_kaomoji_data(), [])
        valid = {
            "groups": {
                "ok": {
                    "label": "OK",
                    "faces": ["(a)", "(b)", "(c)", "(d)"],
                }
            }
        }
        self.assertEqual(kaomoji_lib.validate_kaomoji_data(valid), [])
        invalid = {
            "groups": {
                "Bad": {
                    "label": "",
                    "faces": ["a", "a", "😀", "x\n"],
                },
                "ok": {"label": "Ok", "faces": ["f1"]},
            }
        }
        errors = kaomoji_lib.validate_kaomoji_data(invalid)
        self.assertEqual(
            errors,
            [
                "invalid group id: Bad",
                "Bad: missing label",
                "Bad: duplicate a (also in Bad)",
                "Bad: emoji in 😀",
                "Bad: control/zero-width character in x\n",
                "ok: expected at least 4 faces",
            ],
        )
        self.assertEqual(kaomoji_lib.validate_kaomoji_data({"groups": []}), [])
        self.assertEqual(kaomoji_lib.validate_kaomoji_data({"groups": "x"}), ["groups is missing"])

    def test_cli_output(self):
        with tempfile.TemporaryDirectory() as tmp:
            result = run_script(
                "kaomoji_check.py", cwd=tmp, env=isolated_env(Path(tmp))
            )
            self.assertEqual(result.returncode, 0, result.stderr)
            lines = result.stdout.splitlines()
            self.assertEqual(lines[0], "kaomoji data ok: 9 groups, 108 faces")
            self.assertEqual(
                lines[1],
                "source: Kaomoji data from FontVibe — https://fontvibe.ai/tools/kaomoji (CC BY 4.0)",
            )
            self.assertEqual(lines[2], "- shy    12  害羞 / 慌乱")
            self.assertEqual(len(lines), 11)


class LogsTests(unittest.TestCase):
    SAMPLE = (
        '2026-12-31T10:00:01.000Z: 10:00:01.000 ℹ INFO  message.received  bot=lili kind=group chat=30D9431D text="hello world" count=3\n'
        '10:00:02.500 ▲ WARN  gateway.closed  bot=lili reason="bye now" attempts=2\n'
        '10:00:03.000 ✖ ERROR  send.failed  bot=other chat=XYZ group=30D9431D err=boom\n'
        "10:00:04.000 · DEBUG  debug.detail  bot=lili x=1\n"
        "    continuation line with detail\n"
        "plain legacy line: reconnect scheduled\n"
    )

    def _args(self, *extra):
        args = logs_cli.parse_args(["--no-color", *extra], color=False)
        return args, logs_cli.LEVEL_RANK.get(args["level"], 10)

    def test_parse_format_and_filters(self):
        item = logs_cli.parse_line(self.SAMPLE.splitlines()[0])
        self.assertEqual(item["time"], "10:00:01.000")
        self.assertEqual(item["level"], "info")
        self.assertEqual(item["name"], "message.received")
        self.assertEqual(
            item["fields"],
            [
                ("bot", "lili"),
                ("kind", "group"),
                ("chat", "30D9431D"),
                ("text", '"hello world"'),
                ("count", "3"),
            ],
        )
        args, min_rank = self._args()
        self.assertEqual(
            logs_cli.format_item(item, args, min_rank),
            '10:00:01.000 ℹ INFO  message.received\n'
            "         ↳ bot=lili  kind=group  chat=30D9431D  text=hello world  count=3",
        )
        self.assertEqual(logs_cli.parse_line("12:00:00 something failed")["level"], "error")
        self.assertEqual(logs_cli.parse_line("12:00:01 reconnect later")["level"], "warn")
        self.assertEqual(logs_cli.parse_line("plain line")["level"], "info")

        args, min_rank = self._args("--level", "warn", "--bot", "lili")
        output = io.StringIO()
        logs_cli.print_lines(self.SAMPLE, args, min_rank, output)
        self.assertEqual(
            output.getvalue(),
            "10:00:02.500 ▲ WARN  gateway.closed\n"
            "         ↳ bot=lili  reason=bye now  attempts=2\n"
            "         ↳ continuation line with detail\n",
        )

    def test_cli_file_filters_stdin_help_and_tail(self):
        with tempfile.TemporaryDirectory() as tmp:
            work = Path(tmp)
            env = isolated_env(work)
            (work / "sample.log").write_text(self.SAMPLE, encoding="utf-8")
            result = run_script(
                "logs.py",
                ["--file", "sample.log", "--no-color", "--level", "warn", "--bot", "lili"],
                cwd=tmp,
                env=env,
            )
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertEqual(
                result.stdout,
                "10:00:02.500 ▲ WARN  gateway.closed\n"
                "         ↳ bot=lili  reason=bye now  attempts=2\n"
                "         ↳ continuation line with detail\n",
            )

            piped = run_script(
                "logs.py",
                ["--stdin", "--no-color"],
                cwd=tmp,
                env=env,
                input_text="10:00:06.000 ℹ INFO  stdin.event  bot=lili x=1\n",
            )
            self.assertEqual(piped.returncode, 0, piped.stderr)
            self.assertEqual(
                piped.stdout,
                "10:00:06.000 ℹ INFO  stdin.event\n"
                "         ↳ bot=lili  x=1\n",
            )

            helped = run_script("logs.py", ["--help"], cwd=tmp, env=env)
            self.assertEqual(helped.returncode, 0)
            self.assertTrue(helped.stdout.startswith("dsh-qq log viewer\n\n"))
            self.assertIn("  --no-color       disable ANSI colors\n", helped.stdout)

            missing = run_script(
                "logs.py", ["--file", "missing.log", "--no-color"], cwd=tmp, env=env
            )
            self.assertEqual(missing.returncode, 0)
            self.assertEqual(missing.stdout, "")
            self.assertEqual(
                missing.stderr,
                f"[logs] not found: {(work / 'missing.log').resolve()}\n",
            )

            tail = work / "tail.log"
            tail.write_text(
                "".join(f"10:00:0{i}.000 ℹ INFO  ev{i}\n" for i in range(5)),
                encoding="utf-8",
            )
            tailed = run_script(
                "logs.py",
                ["--file", "tail.log", "--lines", "2", "--no-color"],
                cwd=tmp,
                env=env,
            )
            self.assertEqual(tailed.returncode, 0, tailed.stderr)
            self.assertEqual(
                tailed.stdout,
                "10:00:03.000 ℹ INFO  ev3\n10:00:04.000 ℹ INFO  ev4\n",
            )

        colored, min_rank = logs_cli.parse_args([], color=True), 10
        item = logs_cli.parse_line(self.SAMPLE.splitlines()[0])
        self.assertIn("\x1b[36mINFO \x1b[0m", logs_cli.format_item(item, colored, min_rank))


@unittest.skipUnless(shutil.which("node"), "node is required for check.py")
class CheckTests(unittest.TestCase):
    def test_check_recurses_and_propagates_failure(self):
        with tempfile.TemporaryDirectory() as tmp:
            work = Path(tmp)
            env = isolated_env(work)
            (work / "src" / "nested").mkdir(parents=True)
            (work / "index.js").write_text("const ok = 1\n", encoding="utf-8")
            (work / "src" / "a.js").write_text("const a = 1\n", encoding="utf-8")
            (work / "src" / "nested" / "b.js").write_text("const b = 2\n", encoding="utf-8")
            # macOS resource forks copied with tar must not be checked as JS.
            (work / "src" / "._ghost.js").write_bytes(b"\x00\x05\x16\x07 not javascript")
            ok = run_script("check.py", cwd=tmp, env=env)
            self.assertEqual(ok.returncode, 0, ok.stderr)
            self.assertEqual(ok.stdout, "")

            (work / "src" / "nested" / "bad.js").write_text("const bad = ;\n", encoding="utf-8")
            bad = run_script("check.py", cwd=tmp, env=env)
            self.assertNotEqual(bad.returncode, 0)
            self.assertIn("bad.js", bad.stderr)


class InitWorkspaceTests(unittest.TestCase):
    def _write_config(self, home: Path, workspace_root: Path, state_dir: Path, **extra):
        config_dir = home / "qq"
        config_dir.mkdir(parents=True)
        config = {
            "mode": "observe",
            "workspaceRoot": str(workspace_root),
            "stateDir": str(state_dir),
            "envFile": str(home / "custom.env"),
            "bots": [
                {"id": "lili", "name": "莉莉丝", "appId": "1234567890", "secret": "sekret"},
                {"id": "gm bot/weird", "name": "GM", "appId": "0987654321", "secretEnv": "GM_SECRET"},
                {"id": "disabled", "enabled": False},
            ],
        }
        config.update(extra)
        config_path = config_dir / "config.json"
        config_path.write_text(json.dumps(config, ensure_ascii=False), encoding="utf-8")
        (home / "custom.env").write_text(
            'export GM_SECRET="gm-secret-value"\nUNUSED="x"\n', encoding="utf-8"
        )
        return config_path

    def test_dry_run_real_run_and_idempotence(self):
        with tempfile.TemporaryDirectory() as tmp:
            home = Path(tmp) / "home"
            home.mkdir()
            workspace_root = Path(tmp) / "workspaces"
            state_dir = Path(tmp) / "state"
            state_dir.mkdir()
            config_path = self._write_config(home, workspace_root, state_dir)
            (state_dir / "chats.json").write_text(
                json.dumps(
                    {
                        "version": 1,
                        "chats": {
                            "lili:group:G1": {
                                "botId": "lili",
                                "kind": "group",
                                "chatId": "G1",
                                "title": "测试群",
                                "firstSeenAt": "2026-12-31T00:00:00.000Z",
                            },
                            "gm bot/weird:group:G2": {
                                "botId": "gm bot/weird",
                                "kind": "group",
                                "chatId": "G2",
                                "title": "GM群",
                                "firstSeenAt": "2026-12-31T00:00:01.000Z",
                            },
                        },
                    },
                    ensure_ascii=False,
                ),
                encoding="utf-8",
            )
            env = isolated_env(home)

            dry = run_script(
                "init_workspaces.py", ["--dry-run"], cwd=tmp, env=env
            )
            self.assertEqual(dry.returncode, 0, dry.stderr)
            self.assertIn(f"[init] config        {config_path}", dry.stdout)
            self.assertIn(f"[init] env file      {home / 'custom.env'}", dry.stdout)
            self.assertIn("[init] dryRun        true", dry.stdout)
            self.assertIn("[init] done: 25 created, 0 already present (dry run, nothing written)", dry.stdout)
            self.assertFalse(workspace_root.exists())

            real = run_script("init_workspaces.py", cwd=tmp, env=env)
            self.assertEqual(real.returncode, 0, real.stderr)
            self.assertEqual(real.stderr, "")
            self.assertIn("[init] dryRun        false", real.stdout)
            self.assertIn("[init] done: 25 created, 0 already present", real.stdout)
            self.assertNotIn("sekret", real.stdout)
            self.assertNotIn("gm-secret-value", real.stdout)

            lili = workspace_root / "lili"
            self.assertEqual(
                (lili / ".qq-workspace").read_text(encoding="utf-8"),
                workspace_lib.MARKER_CONTENT,
            )
            self.assertEqual(
                (lili / "tools.json").read_text(encoding="utf-8"),
                workspace_lib.TOOLS_TEMPLATE,
            )
            self.assertEqual(
                (lili / "AGENTS.md").read_text(encoding="utf-8"),
                workspace_lib.bot_agents_template({"id": "lili", "name": "莉莉丝"}),
            )
            context = lili / "groups" / "G1" / "CONTEXT.md"
            context_text = context.read_text(encoding="utf-8")
            self.assertTrue(
                context_text.startswith(
                    "# 测试群\n\n- 类型：QQ 群\n- bot：lili\n- openid：`G1`\n"
                )
            )
            self.assertTrue((workspace_root / "gm_bot_weird" / "groups" / "G2" / "CONTEXT.md").exists())
            self.assertTrue((workspace_root / "disabled" / ".qq-workspace").exists())
            self.assertTrue((workspace_root / "lili" / "tmp" / "images").is_dir())

            again = run_script("init_workspaces.py", cwd=tmp, env=env)
            self.assertEqual(again.returncode, 0, again.stderr)
            self.assertIn("[init] done: 0 created, 25 already present", again.stdout)
            self.assertEqual(context.read_text(encoding="utf-8"), context_text)

    def test_root_override_and_env_only_config(self):
        with tempfile.TemporaryDirectory() as tmp:
            home = Path(tmp)
            root = home / "custom-root"
            env = isolated_env(
                home,
                {
                    "QQ_BOT_APP_ID": "123",
                    "QQ_BOT_SECRET": "secret",
                    "QQ_BOT_ID": "envbot",
                    "QQ_BOT_NAME": "Env Bot",
                },
            )
            result = run_script(
                "init_workspaces.py",
                ["--root", str(root), "--dry-run"],
                cwd=tmp,
                env=env,
            )
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertIn("[init] config        environment variables", result.stdout)
            self.assertIn("[init] env file      (none)", result.stdout)
            self.assertIn(f"[init] workspaceRoot {root}", result.stdout)
            self.assertIn("[init] dryRun        true", result.stdout)
            self.assertIn("[init] done: 7 created, 0 already present", result.stdout)
            self.assertFalse(root.exists())

    def test_explicit_config_flag(self):
        with tempfile.TemporaryDirectory() as tmp:
            home = Path(tmp) / "home"
            home.mkdir()
            alt = Path(tmp) / "alt.json"
            workspace_root = Path(tmp) / "alt-ws"
            alt.write_text(
                json.dumps(
                    {
                        "workspaceRoot": str(workspace_root),
                        "stateDir": str(Path(tmp) / "alt-state"),
                        "bots": [
                            {"id": "altbot", "name": "Alt", "appId": "a", "secret": "s"}
                        ],
                    }
                ),
                encoding="utf-8",
            )
            env = isolated_env(home)
            result = run_script(
                "init_workspaces.py",
                ["--config", str(alt), "--dry-run"],
                cwd=tmp,
                env=env,
            )
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertIn(f"[init] config        {alt}", result.stdout)
            self.assertIn("[init] done: 7 created, 0 already present", result.stdout)
            self.assertFalse(workspace_root.exists())


def _write_bangumi_fixture(base: Path):
    dump = base / "dump"
    dump.mkdir()
    dumps = lambda row: json.dumps(row, ensure_ascii=False, separators=(",", ":"))

    subjects = [
        {
            "id": 100, "type": 2, "name": "アニメA", "name_cn": "动画A", "score": 8.5, "rank": 100,
            "date": "2020-01-01", "nsfw": False, "summary": "简介A\r\n\r\n\r\n第二段",
            "tags": [{"name": name} for name in [
                "机战", "黒髪", "原创", "校园", "恋爱", "科幻", "音乐", "奇幻", "冒险",
                "日常", "治愈", "热血", "第十三标签",
            ]],
        },
        {
            "id": 101, "type": 2, "name": "NSFW Anime", "name_cn": "不收录", "score": 9.0,
            "rank": 1, "date": "2021-01-01", "nsfw": True, "summary": "hidden",
            "tags": [{"name": "隐藏标签"}],
        },
        {
            "id": 102, "type": 4, "name": "Game B", "name_cn": "游戏B", "score": 7, "rank": 500,
            "date": "2022-05-05", "nsfw": False, "summary": "游戏简介不应收录",
            "tags": [{"name": "RPG"}, {"name": "冒险"}],
        },
        {
            "id": 103, "type": 1, "platform": 1002, "name": "Novel C", "name_cn": "小说C",
            "score": 6.5, "rank": 900, "date": "", "nsfw": False, "summary": "小说简介",
            "tags": [{"name": "轻小说"}],
        },
        {
            "id": 104, "type": 1, "platform": 1004, "name": "Manga D", "name_cn": "漫画D",
            "nsfw": False, "summary": "漫画简介", "tags": [{"name": "漫画"}],
        },
        {"id": 105, "type": 1, "platform": 9999, "name": "Other E", "nsfw": False, "tags": [{"name": "其他"}]},
        {
            "id": 106, "type": 2, "name": "", "name_cn": None, "rank": 5, "nsfw": False,
            "summary": "长" * 650, "tags": [{"name": "奇幻"}, {"name": ""}, {"name": "黒髪"}],
        },
    ]
    infobox_200 = (
        "{{Infobox Crt\r\n|简体中文名= 鲁路修\r\n|别名={\r\n[L.L.]\r\n[英文名|Lelouch]\r\n"
        "[纯假名]\r\n[罗马字]\r\n}\r\n|性别= 男\r\n|声优= 福山润、樱井孝宏\r\n"
        "|CV= 福山潤 / 樱井孝宏\r\n|属性= 学生、皇子\r\n|屬性= 皇子\r\n|种族= 人类\r\n"
        "|职业= 学生\r\n|星座= 射手座\r\n|兴趣= 下棋、国际象棋\r\n|特技= 指挥\r\n"
        "|发色= 黒髪\r\n|瞳色= 紫色\r\n|出生地= 神圣不列颠\r\n|身高= 178\r\n|体重= 0\r\n"
        "|年龄= 17\r\n}}"
    )
    infobox_201 = (
        "{{Infobox\r\n|简体中文名= C.C.\r\n|别名={\r\n[C.C.]\r\n}\r\n|性别= 女\r\n"
        "|声优= 野上由加奈\r\n|属性= 魔女\r\n|发色= 金髪\r\n|瞳色= 金色\r\n}}"
    )
    infobox_202 = "{{Infobox\r\n|简体中文名= 隐藏角色\r\n|性别= 无性\r\n}}"
    infobox_204 = "{{Infobox\r\n|拼音= xx\r\n}}"
    characters = [
        {"id": 200, "role": 1, "name": "ルルーシュ", "infobox": infobox_200, "summary": "简介\r\n\r\n\r\n第二段", "collects": 100, "comments": 5},
        {"id": 201, "role": 1, "name": "C.C.", "infobox": infobox_201, "summary": "魔女", "collects": 80, "comments": 3},
        {"id": 202, "role": 1, "name": "NSFW角色", "infobox": infobox_202, "summary": "只出现在隐藏作品", "collects": 0, "comments": 1},
        {"id": 203, "role": 2, "name": "配角机", "infobox": "", "summary": "不应导入"},
        {"id": 204, "role": 1, "name": "无关联角色", "infobox": infobox_204, "summary": None},
        {"id": 205, "role": 1, "name": "", "infobox": None, "summary": "", "collects": None, "comments": None},
    ]
    persons = [
        {"id": 300, "type": 1, "name": "福山润"},
        {"id": 301, "type": 2, "name": "不是声优"},
    ]
    person_characters = [
        {"person_id": 300, "character_id": 200, "subject_id": 100, "type": 0},
        {"person_id": 300, "character_id": 200, "subject_id": 100, "type": 1},
        {"person_id": 301, "character_id": 201, "subject_id": 100, "type": 0},
        {"person_id": 300, "character_id": 202, "subject_id": 101, "type": 0},
        {"person_id": 300, "character_id": 204, "subject_id": 100, "type": 0},
        {"person_id": 300, "character_id": 203, "subject_id": 100, "type": 0},
    ]
    subject_characters = [
        {"subject_id": 100, "character_id": 200, "type": 1, "order": 0},
        {"subject_id": 100, "character_id": 200, "type": 1, "order": 0},
        {"subject_id": 100, "character_id": 201, "type": 2, "order": 1},
        {"subject_id": 102, "character_id": 201, "type": 3, "order": 2},
        {"subject_id": 101, "character_id": 202, "type": 1, "order": 0},
        {"subject_id": 100, "character_id": 200, "type": 4, "order": 0},
        {"subject_id": 104, "character_id": 201, "type": 1, "order": 0},
        {"subject_id": 106, "character_id": 200, "type": 2, "order": 0},
        {"subject_id": 999, "character_id": 200, "type": 1, "order": 0},
        {"subject_id": 100, "character_id": 999, "type": 1, "order": 0},
    ]
    files = {
        "subject.jsonlines": subjects,
        "character.jsonlines": characters,
        "person.jsonlines": persons,
        "person-characters.jsonlines": person_characters,
        "subject-characters.jsonlines": subject_characters,
    }
    for name, rows in files.items():
        (dump / name).write_text(
            "".join(dumps(row) + "\n" for row in rows), encoding="utf-8"
        )
    zip_path = base / "dump.zip"
    with zipfile.ZipFile(zip_path, "w", compression=zipfile.ZIP_DEFLATED) as archive:
        for name in files:
            archive.write(dump / name, arcname=name)
    return dump, zip_path


class BangumiTests(unittest.TestCase):
    def test_tag_helpers(self):
        self.assertEqual(bangumi_tags.canonical_tag("金髪"), "金发")
        self.assertEqual(bangumi_tags.canonical_tag("棕髮"), "棕发")
        self.assertEqual(bangumi_tags.canonical_tag("长头发"), "长发")
        self.assertEqual(bangumi_tags.canonical_tag("花泽香菜"), "花泽香菜")
        self.assertEqual(bangumi_tags.canonical_hair_color("黑色"), "黑发")
        self.assertEqual(bangumi_tags.canonical_hair_color("金色"), "金发")
        self.assertEqual(bangumi_tags.canonical_eye_color("绿色"), "绿瞳")
        self.assertEqual(bangumi_tags.canonical_eye_color("红眼"), "红瞳")

    def test_parsing_helpers(self):
        parsed = bangumi_import.parse_infobox(
            "{{Infobox Crt\r\n|简体中文名= 鲁路修\r\n|别名={\r\n[L.L.]\r\n[英文名|Lelouch]\r\n}\r\n|性别= 男\r\n}}"
        )
        self.assertEqual(parsed["cn"], "鲁路修")
        self.assertEqual(parsed["aliases"], ["L.L.", "Lelouch"])
        self.assertEqual(parsed["fields"]["性别"], "男")
        self.assertEqual(bangumi_import.clean_summary("a\r\n\r\n\r\nb", 100), "a\n\nb")
        self.assertEqual(len(bangumi_import.clean_summary("x" * 20, 10)), 10)
        self.assertEqual(bangumi_import.normalize_gender("男"), "男")
        self.assertEqual(bangumi_import.normalize_gender("女性"), "女")
        self.assertEqual(bangumi_import.normalize_gender("无性"), "无")
        self.assertEqual(bangumi_import.normalize_gender("unknown"), "无")
        self.assertIsNone(bangumi_import.normalize_gender("雌"))
        self.assertEqual(bangumi_import.split_tags("a、b/c", 12), ["a", "b", "c"])
        self.assertEqual(bangumi_import.split_tags("a、a、b", 2), ["a", "b"])
        self.assertEqual(bangumi_import.subject_kind({"type": 2}), "动漫")
        self.assertEqual(bangumi_import.subject_kind({"type": 4}), "游戏")
        self.assertEqual(bangumi_import.subject_kind({"type": 1, "platform": 1002}), "小说")
        self.assertEqual(bangumi_import.subject_kind({"type": 1, "platform": 1004}), "漫画")
        self.assertIsNone(bangumi_import.subject_kind({"type": 1, "platform": 9999}))
        self.assertEqual(
            bangumi_import.character_profile({"声优": " 福山润 ", "体重": "0", "空": ""}),
            {"声优": "福山润", "体重": "0"},
        )
        self.assertIsNone(bangumi_import.character_profile({}))

    def test_cli_argument_validation(self):
        with tempfile.TemporaryDirectory() as tmp:
            env = isolated_env(Path(tmp))
            no_args = run_script("bangumi_import.py", cwd=tmp, env=env)
            self.assertEqual(no_args.returncode, 1)
            self.assertEqual(no_args.stdout, "")
            self.assertIn("pass --zip <dump.zip> or --dir <extracted dump>", no_args.stderr)
            helped = run_script("bangumi_import.py", ["--help"], cwd=tmp, env=env)
            self.assertEqual(helped.returncode, 1)
            unknown = run_script("bangumi_import.py", ["--nope"], cwd=tmp, env=env)
            self.assertEqual(unknown.returncode, 1)
            missing = run_script(
                "bangumi_import.py", ["--zip", str(Path(tmp) / "nope.zip")], cwd=tmp, env=env
            )
            self.assertEqual(missing.returncode, 1)
            self.assertIn("zip not found:", missing.stderr)

    def test_import_zip_and_dir_end_to_end(self):
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            env = isolated_env(base)
            dump, zip_path = _write_bangumi_fixture(base)
            outputs = {}
            for source_flag, source_path, label in (
                ("--zip", zip_path, "zip"),
                ("--dir", dump, "dir"),
            ):
                target = base / f"{label}.db"
                result = run_script(
                    "bangumi_import.py",
                    [source_flag, str(source_path), "--out", str(target)],
                    cwd=tmp,
                    env=env,
                )
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(result.stdout, "")
                self.assertIn("subjects (ACGN, nsfw excluded)…", result.stderr)
                self.assertIn("dropped 3 orphan character(s), kept 2", result.stderr)
                self.assertIn("anime=2, characters=5, links=6", result.stderr)
                outputs[label] = target

            zip_target = outputs["zip"]
            with contextlib.closing(sqlite3.connect(zip_target)) as db:
                tables = {
                    row[0]
                    for row in db.execute(
                        "SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'"
                    )
                }
                self.assertEqual(
                    tables, {"characters", "subjects", "character_tags", "links", "meta"}
                )
                meta = dict(db.execute("SELECT key, value FROM meta"))
                self.assertEqual(meta["source"], "zip")
                self.assertEqual(meta["anime_subjects"], "2")
                self.assertEqual(meta["acgn_subjects"], "5")
                self.assertEqual(meta["characters"], "2")
                self.assertEqual(meta["links"], "6")
                self.assertEqual(meta["nsfw_filtered"], "true")
                self.assertEqual(meta["with_tags"], "true")
                self.assertRegex(
                    meta["built_at"], r"^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z$"
                )
                self.assertEqual(
                    [list(row) for row in db.execute("PRAGMA table_info(characters)")],
                    [
                        [0, "id", "INTEGER", 0, None, 1],
                        [1, "name", "TEXT", 1, None, 0],
                        [2, "cn_name", "TEXT", 0, None, 0],
                        [3, "aliases", "TEXT", 0, None, 0],
                        [4, "summary", "TEXT", 0, None, 0],
                        [5, "collects", "INTEGER", 0, None, 0],
                        [6, "comments", "INTEGER", 0, None, 0],
                        [7, "gender", "TEXT", 0, None, 0],
                        [8, "profile", "TEXT", 0, None, 0],
                    ],
                )
                self.assertEqual(
                    [list(row) for row in db.execute("PRAGMA table_info(subjects)")],
                    [
                        [0, "id", "INTEGER", 0, None, 1],
                        [1, "name", "TEXT", 1, None, 0],
                        [2, "name_cn", "TEXT", 0, None, 0],
                        [3, "score", "REAL", 0, None, 0],
                        [4, "rank", "INTEGER", 0, None, 0],
                        [5, "date", "TEXT", 0, None, 0],
                        [6, "nsfw", "INTEGER", 1, "0", 0],
                        [7, "summary", "TEXT", 0, None, 0],
                        [8, "tags", "TEXT", 0, None, 0],
                        [9, "kind", "TEXT", 1, "'动漫'", 0],
                    ],
                )
                self.assertEqual(
                    [row[0] for row in db.execute("SELECT id FROM subjects ORDER BY id")],
                    [100, 102, 103, 104, 106],
                )
                kinds = dict(db.execute("SELECT id, kind FROM subjects"))
                self.assertEqual(
                    kinds,
                    {100: "动漫", 102: "游戏", 103: "小说", 104: "漫画", 106: "动漫"},
                )
                self.assertEqual(
                    db.execute("SELECT count(*) FROM subjects WHERE nsfw != 0").fetchone()[0],
                    0,
                )
                tags_106 = db.execute("SELECT summary, tags FROM subjects WHERE id=106").fetchone()
                self.assertEqual(len(tags_106[0]), 600)
                self.assertTrue(tags_106[0].endswith("…"))
                self.assertEqual(
                    json.loads(tags_106[1]),
                    ["奇幻", "", "黒髪"],
                )
                tags_100 = json.loads(
                    db.execute("SELECT tags FROM subjects WHERE id=100").fetchone()[0]
                )
                self.assertEqual(len(tags_100), 12)
                self.assertEqual(tags_100[0], "机战")
                self.assertEqual(tags_100[-1], "热血")

                characters = {
                    row[0]: row[1:]
                    for row in db.execute(
                        "SELECT id, name, cn_name, aliases, gender, profile FROM characters"
                    )
                }
                self.assertEqual(set(characters), {200, 201})
                name_200, cn_200, aliases_200, gender_200, profile_200 = characters[200]
                self.assertEqual(name_200, "ルルーシュ")
                self.assertEqual(cn_200, "鲁路修")
                self.assertEqual(json.loads(aliases_200), ["L.L.", "Lelouch"])
                self.assertEqual(gender_200, "男")
                profile = json.loads(profile_200)
                self.assertEqual(profile["声优"], "福山润、樱井孝宏")
                self.assertEqual(profile["体重"], "0")
                self.assertEqual(list(profile)[0], "声优")
                self.assertEqual(profile["发色"], "黒髪")
                self.assertIsNone(characters[201][2])
                self.assertEqual(characters[201][3], "女")
                self.assertIsNone(
                    db.execute("SELECT summary FROM subjects WHERE id=102").fetchone()[0]
                )
                self.assertEqual(
                    [list(row) for row in db.execute(
                        "SELECT character_id, subject_id, type, ord FROM links"
                        " ORDER BY character_id, subject_id"
                    )],
                    [
                        [200, 100, 1, 0],
                        [200, 106, 2, 0],
                        [201, 100, 2, 1],
                        [201, 102, 3, 2],
                        [201, 104, 1, 0],
                    ],
                )
                char_tags = {
                    (row[0], row[1])
                    for row in db.execute("SELECT character_id, tag FROM character_tags")
                }
                self.assertIn((200, "黑发"), char_tags)
                self.assertIn((200, "紫瞳"), char_tags)
                self.assertIn((200, "男"), char_tags)
                self.assertIn((200, "福山润"), char_tags)
                self.assertIn((200, "原创"), char_tags)
                self.assertIn((200, "第十三标签"), char_tags)
                self.assertIn((201, "rpg"), char_tags)
                self.assertIn((201, "金发"), char_tags)
                self.assertIn((201, "漫画"), char_tags)
                # The original importer deletes orphan characters but leaves their tags.
                self.assertIn((202, "无"), char_tags)
                self.assertIn((204, "福山润"), char_tags)
                self.assertFalse(
                    db.execute(
                        "SELECT count(*) FROM sqlite_master WHERE name IN ('subject_tags','kept_tag')"
                    ).fetchone()[0]
                )
                zip_tables = {
                    table: list(db.execute(f'SELECT * FROM "{table}" ORDER BY 1, 2'))
                    for table in ("characters", "subjects", "character_tags", "links")
                }

            with contextlib.closing(sqlite3.connect(outputs["dir"])) as db:
                self.assertEqual(
                    db.execute("SELECT value FROM meta WHERE key='source'").fetchone()[0], "dir"
                )
                dir_tables = {
                    table: list(db.execute(f'SELECT * FROM "{table}" ORDER BY 1, 2'))
                    for table in ("characters", "subjects", "character_tags", "links")
                }
            self.assertEqual(zip_tables, dir_tables)


if __name__ == "__main__":
    unittest.main()
