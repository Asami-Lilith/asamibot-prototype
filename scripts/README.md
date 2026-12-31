# scripts 迁移说明

`scripts/` 下的运维与开发辅助脚本以 Python 3.11 标准库实现为主，运行需要
`python3`（目标版本 3.11+），不引入第三方 Python 包。根目录的 `index.js` 与
`src/**` 仍是 DeepSeek Harness 插件的 Node 代码，保持 JS。

## 迁移对照

| 旧入口 | 新入口 | 状态 |
| --- | --- | --- |
| `check.mjs` | [`check.py`](check.py) | 已迁移；旧文件已删除 |
| `kaomoji-check.mjs` | [`kaomoji_check.py`](kaomoji_check.py) | 已迁移；旧文件已删除 |
| `doctor.mjs` | [`doctor.py`](doctor.py) | 已迁移；旧文件已删除 |
| [`logs.mjs`](logs.mjs) | [`logs.py`](logs.py) | 已迁移；旧路径保留为兼容转发器 |
| [`bangumi-import.mjs`](bangumi-import.mjs) | [`bangumi_import.py`](bangumi_import.py) | 已迁移；旧路径保留为兼容转发器与 helper 导出 |
| [`init-workspaces.mjs`](init-workspaces.mjs) | [`init_workspaces.py`](init_workspaces.py) | 已迁移；旧路径保留为兼容转发器 |
| [`validate-seed.mjs`](validate-seed.mjs) | 保留 JS | 见下 |
| [`session-dump.mjs`](session-dump.mjs) | 保留 JS | 见下 |
| [`dev/echo.mjs`](../dev/echo.mjs) | 保留 JS | 见下 |
| [`crawl-qq-docs.py`](crawl-qq-docs.py)、[`dragon-gen.py`](dragon-gen.py) | 原样保留 | 原本就是 Python |

### 每个迁移项

- [`check.py`](check.py)：从当前工作目录递归收集 `src/**/*.js`，再对 `index.js` 与这些文件
  逐个执行 `node --check`。入口、扫描范围与失败退出码保持不变。
- [`kaomoji_check.py`](kaomoji_check.py)：校验逻辑在 [`qqlib/kaomoji.py`](qqlib/kaomoji.py)，
  复刻 `src/kaomoji/index.js` 的分组、字符、emoji、稀有文字、显示宽度与重复检查，
  输出格式不变。数据仍读取 `src/kaomoji/data.json`。
- [`doctor.py`](doctor.py)：配置与环境加载在 [`qqlib/config.py`](qqlib/config.py)，
  复刻 `src/config/bootstrap.js`、`env.js`、`index.js` 中 CLI 需要的部分。保留原来的
  输出字段、appId 打码、`secret=set/MISSING`、token 端点、请求 JSON、10 秒超时与
  失败退出码。
- [`logs.py`](logs.py)：保留 tail、follow、stdin、bot/group/event/level/grep 过滤、
  续行渲染、ANSI 颜色与 `--help` 文案。`--follow` 追加读取与 Ctrl+C 退出 130 与旧行为一致。
- [`bangumi_import.py`](bangumi_import.py)：从 zip 或目录流式读取五个 JSONL，筛选规则、
  表结构、标签规范化、NSFW 过滤、孤儿角色清理与 meta 字段与旧脚本一致。标签规则在
  [`qqlib/bangumi_tags.py`](qqlib/bangumi_tags.py)。zip 读取改用标准库 `zipfile`，
  不再要求外部 `unzip`。
- [`init_workspaces.py`](init_workspaces.py)：工作区初始化逻辑在
  [`qqlib/workspace.py`](qqlib/workspace.py)，复刻 `src/chat/workspace.js` 的
  `.qq-workspace`、`AGENTS.md`、`tools.json`、`groups/`、`users/`、`tmp/images/` 与
  `CONTEXT.md`。干跑、实跑、幂等计数、输出顺序与 `--config`/`--root`/`--dry-run`
  参数不变。

[`qqlib/bot_agents_template.txt`](qqlib/bot_agents_template.txt) 是从
`src/chat/workspace.js` 的 `botAgentsTemplate()` 生成的 `AGENTS.md` 模板，
占位符为 `__BOT_NAME__` 与 `__BOT_ID__`。[`test/scripts/cli.test.mjs`](../test/scripts/cli.test.mjs)
中的一个测试会对比 Python 初始化写出的 `AGENTS.md` 与 JS 模板；如果 `src` 中的提示词
模板改动，需要同步重新生成该文件。

## 保留为 JS 的脚本与原因

- [`validate-seed.mjs`](validate-seed.mjs)：动态导入 DSH 安装目录里的
  `@deepseek-ai/dsh-session`，直接调用真实 `Session.create()` 校验 seed。seed 由
  [`src/agent/seed.js`](../src/agent/seed.js) 生成。用 Python 重写仍需要 Node 执行
  DSH 校验，保留 JS 可以避免与 `seed.js` 的结构漂移。
- [`session-dump.mjs`](session-dump.mjs)：需要解码拼接的 zstd 帧。Python 3.11
  标准库没有 zstd（`compression.zstd` 是 3.14 才有的模块），当前方案继续使用 Node
  内置 zstd 与 [`src/agent/zstd-frames.js`](../src/agent/zstd-frames.js)，保持
  `npm run sessions` 与现有测试不变，不引入 Go 工具链、第三方依赖或系统 `zstd` 命令。
- [`dev/echo.mjs`](../dev/echo.mjs)：依赖 `QQRuntime` 的网关、收发与日志对象，
  用于真实凭据下的端到端回显；它与 Node 运行时耦合，保留 JS。

## 旧路径兼容入口

以下旧入口仍可被现有文档、部署脚本或测试调用，内部用 `python3` 转发到新实现：

- [`logs.mjs`](logs.mjs)：`docs/CONFIG.md` 中的 `pm2 logs ... | node scripts/logs.mjs --stdin`
  仍然可用。它现在是纯命令行转发器，不再导出旧的 `parseLine`（仓库内没有导入方）。
- [`bangumi-import.mjs`](bangumi-import.mjs)：`docs/bangumi.md` 中的命令仍然可用。
  该文件保留 `characterProfile`、`subjectKind`、`parseInfobox`、`splitTags`、
  `normalizeGender`、`cleanSummary`、`parseArgs2` 导出，供
  [`test/bangumi/bangumi.test.mjs`](../test/bangumi/bangumi.test.mjs) 继续导入。
- [`init-workspaces.mjs`](init-workspaces.mjs)：`deploy/setup-server.sh` 仍通过
  `node .../scripts/init-workspaces.mjs` 初始化服务器工作区，参数与 stdio 原样转发。

兼容入口需要 PATH 上有 `python3`。`check.mjs`、`kaomoji-check.mjs`、`doctor.mjs`
经全仓 grep 后只被 `package.json` 引用，入口更新后已删除。

## package.json 脚本

```text
npm run check          -> python3 scripts/check.py
npm run doctor         -> python3 scripts/doctor.py
npm run init           -> python3 scripts/init_workspaces.py
npm run logs           -> python3 scripts/logs.py
npm run kaomoji:check  -> python3 scripts/kaomoji_check.py
npm test               -> node --test（其中一项测试用 python3 -B 运行 unittest discover）
npm run echo           -> node dev/echo.mjs（不变）
npm run sessions       -> node scripts/session-dump.mjs（不变）
npm run validate-seed  -> node scripts/validate-seed.mjs（不变）
```

传入 npm 参数时需要 `--`，例如 `npm run logs -- --follow`、`npm run init -- --dry-run`。

## 用法示例

```bash
# Python 入口
python3 scripts/check.py
python3 scripts/doctor.py
python3 scripts/init_workspaces.py --dry-run
python3 scripts/init_workspaces.py --root ./workspaces
python3 scripts/logs.py --help
python3 scripts/logs.py --file logs/out.log --level warn --bot lili
python3 scripts/kaomoji_check.py
python3 scripts/bangumi_import.py --zip dump-YYYY-MM-DD.zip --out state/bangumi.db
python3 scripts/bangumi_import.py --dir ./dump --out state/bangumi.db

# 旧路径由兼容入口转发
node scripts/logs.mjs --file logs/out.log --no-color
node scripts/bangumi-import.mjs --zip dump-YYYY-MM-DD.zip --out state/bangumi.db
node scripts/init-workspaces.mjs --dry-run

# 保留为 JS 的脚本
node scripts/session-dump.mjs --list
node scripts/validate-seed.mjs --session /path/to/dsh-session
node dev/echo.mjs --env ./.dev.env --seconds 90
```

`bangumi_import.py` 延续旧入口的参数集合：仅接受 `--zip`、`--dir`、`--out`，
未知参数（包括 `--help`）仍以退出码 1 结束。`doctor.py` 与 `init_workspaces.py`
沿用旧脚本的参数解析行为（doctor 不解析命令行参数；init 支持
`--config`、`--root`、`--dry-run`）。`logs.py` 的 `--help` 文案与旧脚本一致。

## 测试

```bash
npm run check
npm test

# 单独运行 Python 部分
python3 -B -m unittest discover -s test/scripts
```

Python 测试覆盖 doctor 无凭据与坏配置、env 文件优先级、kaomoji 校验、logs 解析/过滤/
stdin/tail/help、check 的递归与失败传播、init 的干跑/实跑/幂等/参数覆盖，以及 Bangumi
helper 与 zip/dir 小样本导入。测试只使用临时目录、假凭据和本地样本，不调用 QQ 网络
接口。`npm test` 运行 `node --test`，其中
[`test/scripts/cli.test.mjs`](../test/scripts/cli.test.mjs) 的一个测试会以
`python3 -B -m unittest discover -s test/scripts` 执行 Python 套件；
`deploy/deploy.sh` 直接执行的 `node --test` 因此也会覆盖 Python 测试。服务器需要 PATH
上有 `python3`。

## 兼容性注意

- 目标运行环境是 Python 3.11.6。本次开发机只有 Python 3.12 与 3.14，没有 3.11
  解释器；全部 Python 文件通过 `ast.parse(..., feature_version=(3, 11))` 语法检查，
  测试在 3.12 与 3.14 下通过。上线前可以在 3.11.6 上再跑一次
  `npm test`。
- `doctor.py` 的 token 请求使用 `urllib.request`。端点、JSON 载荷、10 秒超时、
  HTTP 非 2xx 与无 `access_token` 的判定和输出格式与旧脚本一致；传输层异常的错误
  文本来自 Python，与 Node `fetch` 的文本不同。
- `bangumi_import.py` 使用 Python 标准库 SQLite。参考小样本上应用表
  （`characters`、`subjects`、`character_tags`、`links`、`meta`）的数据与 DDL 逐行一致；
  Python 的 SQLite 编译启用了 STAT4，`ANALYZE` 会额外生成内部表 `sqlite_stat4`，
  数据库文件大小也不同（小样本 86016 字节对 73728 字节）。插件只读取应用表，
  这不影响查询语义。错误输出现在是单行 `Error: ...`，旧脚本会再打印 Node 栈。
- `logs.py`、`init_workspaces.py`、`bangumi_import.py` 的纯 Python 入口与旧 `.mjs`
  兼容入口都要求 PATH 上有 `python3`。`npm run check`/`doctor`/`init`/`logs`/
  `kaomoji:check` 与 `npm test` 同样如此。
- 根目录 README 与 `docs/` 未在本轮修改，其中仍展示部分旧 `.mjs` 命令；这些命令通过
  上述兼容入口继续工作，新入口的用法以本文件为准。
