# dsh-qq

> **仓库结构（2026-12）**
> - `lilith-bot/`：独立 Go 运行时，生产中的 LILI（莉莉丝）与 GM 两个 QQ 机器人都由它承载（频道/群/单聊、去重与可插入回合管线、记忆卡、可插拔 MCP 工具）。v0.7.0 游乐场扩展到 13 个模块，并新增 Go QQ 只读工具 `qq_arcade`、被动发图工具 `qq_arcade_image` 与 DSH 独立演练入口。见 [lilith-bot/README.md](lilith-bot/README.md) 与 [lilith-bot/docs/ARCADE.md](lilith-bot/docs/ARCADE.md)。
> - 根目录的 `dsh-qq`：DeepSeek Harness QQ 通道插件，已适配 **DSH 0.4.0-rc.2**（Node `^24.22.3 || >=26.13.1`）。DSH 侧的 QQ bot 当前均已停用（由 Go 服务承载），插件保留用于 DSH 原生托管场景，并提供只读 `qq_arcade` 插件调用 Go 二进制 `arcade-preview`。该插件默认使用 `~/lilith-bot/lilith-bot`，可用可信 `LILITH_BOT_BIN` 指定绝对路径；权限、图片附件与回退见 [lilith-bot/docs/DSH.md](lilith-bot/docs/DSH.md)。
> - `dsh-lilith-console/`：DSH 侧边栏 **莉莉丝控制台**。给不想手改文件的人编辑 lilith-bot 的日常配置（保存后由 Go 校验、PM2 重启并验证 `/readyz`，失败自动回滚），并可按已选群配置角色卡定时刷新（时间/星期/时区可改、漏跑只补一次、可立即刷新）。见 [dsh-lilith-console/README.md](dsh-lilith-console/README.md)。
> - 辅助脚本：`check`、颜文字校验、`doctor`、日志查看、Bangumi 导入、工作区初始化已迁移为 **Python 3.11+ 标准库**实现；DSH 插件入口 `index.js`/`src/**` 与强依赖 Node 的 `session-dump`、`validate-seed`、`dev/echo` 保留 JS（对照见 [scripts/README.md](scripts/README.md)）。后续的“去鱼味/二次元气息”调研见 [lilith-bot/docs/design/STYLE-RESEARCH.md](lilith-bot/docs/design/STYLE-RESEARCH.md)。
> - 人设文件不在本仓库：`skills/lilith-persona/`、`skills/zhao-yuxuan/` 等只部署到服务器。

DeepSeek Harness 的 QQ 通道插件（Host-only bundle）。用 QQ 官方机器人账号
（appId + secret）连上网关，把群聊和私聊变成 DSH 会话：

- `echo`：收到什么回什么，验证链路；
- `observe`：只收不回，安静地验证收消息与落盘；
- `agent`：每个群/私聊一个持久 DSH 会话，注入真实历史，只读运行，回复用被动消息发回。

只配置 `QQ_BOT_APP_ID` + `QQ_BOT_SECRET` 就能跑，不需要 JSON 配置文件。

> 生产中的两个 QQ bot 由 `lilith-bot/` 的 Go 服务承载，日常改配置/定时刷新角色卡用 `dsh-lilith-console/`（左侧边栏 → **莉莉丝控制台**）。控制台的 Host 半与 `dsh-qq` 是两个独立 bundle，可分别启停。

运行前置：Node `^24.22.3 || >=26.13.1`（DSH 0.4.0-rc.2）；`npm run check/doctor/init/logs/kaomoji:check`、`npm test` 与旧 `.mjs` 兼容入口需要 PATH 中有 `python3`（3.11+，只用标准库）。

## 快速开始

```bash
# 1. 安装节点依赖（仓库本身无 npm 依赖）
git clone <your-repo> dsh-qq
cd dsh-qq

# 2. 写凭据（不要提交进 git）
mkdir -p "${DSH_HOME:-$HOME/.dsh}"
cp .env.example "${DSH_HOME:-$HOME/.dsh}/.env"
$EDITOR "${DSH_HOME:-$HOME/.dsh}/.env"   # 填 QQ_BOT_APP_ID / QQ_BOT_SECRET

# 3. 检查配置和 token（不会打印 secret）
npm run doctor
```

然后在 DSH 的 Plugins 面板安装本目录，或使用 `plugin_manager` 的 `install_bundle`。
重启 DSH 后会看到：

```
[dsh-qq] config environment variables (mode=agent, bots=1)
[dsh-qq] gateway identifying (intents=33554432)
[dsh-qq] ready (session ...)
```

在群里 @ 机器人，或私聊它即可。工作区自动创建在 `$DSH_HOME/qq/workspaces/<botId>/`。

## 目录

```
dsh-qq/
├── index.js                  # DSH 插件入口（apply / inject）
├── src/
│   ├── config/               # env + 可选 JSON 配置解析
│   │   ├── index.js          # 默认值、env 覆盖、bot 凭据
│   │   ├── bootstrap.js      # 先读 .env 再解析 config
│   │   └── env.js            # KEY=VALUE 解析
│   ├── qq/                   # QQ 官方 OpenAPI 层
│   │   ├── bot.js            # token、网关、发送、重连、上传
│   │   ├── mention.js        # @ 判定（含他人 @ / bot 消息过滤）
│   │   ├── passive.js        # 被动回复窗口与 msg_seq
│   │   ├── cards.js          # 图文卡片（msg_type=8）
│   │   ├── markdown.js       # Markdown 图片分类与拼装
│   │   ├── reply-media.js    # 回复里的图片拆分 / 尺寸
│   │   └── rest.js           # #rest / #resume 休息开关
│   ├── chat/                 # 会话运行时与工作区
│   │   ├── runtime.js        # 多 bot 运行时、消息落盘、命令分发
│   │   ├── arcade.js         # 只读 qq_arcade 工具：arcade-preview、权限与图片附件
│   │   ├── history.js        # history.jsonl 读写与检索
│   │   ├── workspace.js      # 每 bot / 每群工作区布局
│   │   ├── workspace-tools.js# 工作区级工具开关
│   │   └── tools.js          # 暴露给模型的 qq_* 工具
│   ├── agent/                # DSH 会话桥
│   │   ├── channel.js        # 每 chat 一个会话、seed、回复切分
│   │   ├── seed.js           # 历史 → seed 事件
│   │   ├── quality.js        # 乱码 / 空回复检测
│   │   ├── tuning.js         # provider 参数收敛
│   │   ├── session-repair.js # 会话文件修复
│   │   └── zstd-frames.js    # zstd 帧工具
│   ├── media/                # 图片、表情包、语音、龙图
│   │   ├── images.js         # 入站图片存储 / 清理
│   │   ├── image-*.js        # 抓取、缓存、提取、搜索、管线
│   │   ├── stickers.js       # 群常用表情包
│   │   ├── tts.js            # MIMO TTS
│   │   └── dragon.js         # 龙图（可选）
│   ├── bangumi/              # Bangumi 离线索引（可选）
│   │   ├── index.js          # 查询 / 随机抽卡
│   │   ├── tags.js           # 标签归一化与同义词
│   │   └── command.js        # #角色 参数解析
│   ├── kaomoji/              # 精选颜文字（qq_kaomoji 工具）
│   │   ├── index.js          # 分组随机、数据校验
│   │   └── data.json         # 9 组，FontVibe 精选子集
│   ├── aigengtu/             # 本地表情包归档（qq_sticker 的 archive 源）
│   │   └── index.js          # 按文案语气检索、按 id 取图
│   ├── search-provider.js    # DSH web.search 适配
├── test/                     # 与 src 分组对应的 node:test
├── scripts/                  # 运维脚本：多数已迁移 Python（Bangumi 导入、工作区初始化、doctor、logs、check、颜文字校验）；session-dump/validate-seed 保留 JS（见 scripts/README.md）
├── docs/                     # 架构、配置、Bangumi、人设
├── skills/                   # 离线技能（QQ API v2、可选人设）
├── deploy/                   # 服务器部署（直接 tar/ssh，不使用 git）
├── dev/echo.mjs              # 不依赖 DSH 的独立回显 runner
├── THIRD_PARTY_NOTICES.md    # 第三方数据署名（FontVibe / Bangumi）
├── .env.example              # 凭据模板（无真实值）
└── config.example.json       # 可选高级配置模板（无真实值）
```

`dsh-lilith-console/` 是独立的 DSH 控制台 bundle：

```
dsh-lilith-console/
├── index.js                  # Host 插件：注册 /api/lilith-console、启动定时调度
├── client.js                 # 浏览器 bundle：左侧边栏入口与配置/调度页面
├── lib/                      # 白名单配置校验、原子写入/回滚、日历、健康检查、子进程封装
├── locale/                   # en/zh 插件显示信息
├── test/                     # node:test：配置/日程/回滚/HTTP
├── cordis.patch.yml          # bundle patch
├── icon.svg
└── README.md                 # 安装、字段范围、同步语义、环境变量与安全说明
```

## 配置

最简只需要两个变量，详见 [docs/CONFIG.md](docs/CONFIG.md)：

```bash
QQ_BOT_APP_ID=...
QQ_BOT_SECRET=...
```

也支持 `QQ_BOT_ID` / `QQ_BOT_NAME` / `DSH_QQ_MODE` / `DSH_QQ_PROVIDER` / `DSH_QQ_MODEL`
等覆盖项。JSON 配置只在多 bot、TTS、Bangumi、ambient 等高级场景才需要。

## 运行模式

`DSH_QQ_MODE` 或 `config.json` 的 `mode` 三选一：

| 模式 | 行为 |
|---|---|
| `echo` | 原样回显，用于验证 token/网关/发送 |
| `observe` | 只落盘不回复，用于安静观察 |
| `agent` | 每 chat 一个 DSH 会话：seed 注入历史、只读、followup、回传最终回复 |

`agent` 模式的关键选项（都可选）：

```json
"agent": {
  "provider": "", "model": "", "maxTokens": 5000, "timeoutMs": 240000,
  "temperature": null, "reasoningEffort": ""
},
"history": { "injectMaxChars": 180000 },
"images": { "maxBytesPerChat": 104857600, "maxAgeDays": 30 }
```

- `provider` / `model` 留空时用 DSH 当前默认模型；函数也支持 `DSH_QQ_PROVIDER` / `DSH_QQ_MODEL`。
- `history.injectMaxChars` 是首次创建会话时注入历史文本的预算（从最新往前取）。
- 会话创建后立刻追加 `sandbox/mode = read-only` 与 `approval/policy = never`。
- `agent.temperature`（0–2，`null` 表示不设置）由插件在 `agent/request` waterfall 里
  补进当次调用；只作用于本插件创建的会话。
- `agent.reasoningEffort`（`off` / `low` / `high` / `max`，空字符串表示深色默认）会在
  创建与 resume 时作为 `agentOptions` 传入。

## 本地联调（回显）

先准备一个 env 文件（不要把真实 secret 提交进仓库）：

```bash
cp .env.example .dev.env
$EDITOR .dev.env
node dev/echo.mjs --env ./.dev.env --seconds 90
```

连上网关后日志应出现：

```
[dev] env ... loaded 2 value(s)
[dsh-qq:qq] access token acquired
[dsh-qq:qq] gateway identifying (intents=33554432)
[dsh-qq:qq] ready (session ...)
```

注意：本机连网关时，服务器上的同名机器人实例不要同时在线，否则同一条消息会被两边各回一次。
`DSH_QQ_MODE=observe` 只收不回，适合安静验证。

## 在 DSH 里安装

1. 把凭据写进 `$DSH_HOME/.env`（默认 `~/.dsh/.env`）。
2. 用 Plugins 面板安装本目录，或 `plugin_manager` 的 `install_bundle`。
3. 首次启动默认 `agent` 模式；想先验证链路可在 `.env` 里设 `DSH_QQ_MODE=echo`，验证完改回。

## 系统提示词怎么生效

DSH 的系统提示词有两条互补的扩展路径，dsh-qq 两条都用得上：

1. **工作区级（每个 bot 一套）**：每个 bot 工作区里的 `AGENTS.md` 由
   `dsh-agent-instructions` 自动加载，会话的 `cwd` 落在哪个 bot 工作区，就用哪套
   `AGENTS.md`。插件会把 `.qq-workspace` 标记写进工作区，bundle patch 同时把
   `agent-instructions.projectRootMarkers` 扩成 `['.git', '.qq-workspace']`，这样
   AGENTS.md 发现范围被限制在该 bot 工作区内，不会爬到无关父目录。
   *注意：AGENTS.md 在 DSH 里是「持久的 workspace 指令消息」，不是逐字的 system role。*

2. **插件级（真正的 system prompt 段）**：Host 插件可以调用
   `ctx.systemPrompt.section({ name, order, text })`；通过某个 agent 的
   `agent.ctx.systemPrompt.section(...)`（或创建时的 `setup(agentCtx)`）注册，就只
   对该会话生效，并且同名段会遮蔽全局段。`complete: true` 还能让某一段成为**唯一**
   的系统提示词（全局只能有一段 complete）。`ctx.systemPrompt.context(...)` 则用于
   每步刷新的动态上下文（例如当前群最近消息）。

当前版本先把 **bot 级人设**放进各工作区的 `AGENTS.md`（改文件即生效，不用改代码）；
群级的动态上下文等 agent 模式接线后用 scoped section/context 注入。

## 语音（MIMO TTS，可选）

- `tts.enabled: true` 时插件加载 MIMO TTS；凭据是 `$DSH_HOME/.env` 的 `MIMO_API_KEY`，
  参考音频用 `tts.refAudioPath` 指定。
- 模型 `mimo-v2.5-tts-voiceclone`，OpenAI 兼容 `chat/completions`，返回 24kHz wav。
- agent 通过工具 `qq_send_voice` 发语音气泡：先上传 `file_type=3`，再以 `msg_type=7`
  发送；语音上传失败会回退成文件附件。
- 默认是「用户要求语音时才发」，普通回复仍是文本。

## 图片

- 入站图片下载到 `<chat>/images/`，文件名 `000123-<hash>.jpg`，与消息序号对应；
  `history.jsonl` 里的 `imageRef` 指向它。
- 下载后会作为图片附件交给模型（@ 消息和 ambient 都支持），模型可以真的看图。
- 每群上限 100MB、30 天过期；超限/过期从最旧开始清理，索引里标记 `pruned`。
- 提示词已告知 agent：图片可能已被清理，引用前先确认文件存在。
- 表情包 / face 只有 `faceType` / `faceId`，没有字节，读不到内容。

### 主动找图并发送（出站）

1. `qq_find_images({ query })`：用已配置的搜索拿候选页面 → 抓页面提取
   `og:image` / `twitter:image` / JSON-LD / `<img>`；页面不可读或图片不足时回退 Bing。
2. 下载到 `<bot workspace>/tmp/images/`，魔数校验真实类型，单张 ≤20MB、15s 超时。
3. 模型先 `read` 看一眼候选图，确认相关且无敏感内容，再 `qq_send_image`。
4. 要复用链接时用 `qq_image_url` 转存成 `qqbot-media://`；链接预览用 `qq_send_card`。

## 指令与 Bangumi（可选）

- QQ 命令面板只注册一个 `#角色`：随机角色 + 简介 + 封面，不经过模型；支持
  主角/配角/客串、动漫/漫画/小说/游戏、性别、年份、评分比较、标签。
- Bangumi 离线 SQLite：Archive 导入、NSFW 三层过滤、角色/作品/声优/标签检索；
  `qq_bangumi_*` 工具按工作区 `tools.json` 开关。
- 详见 [docs/bangumi.md](docs/bangumi.md)。

## 颜文字工具（可选）

`qq_kaomoji` 只把 9 个情绪组告诉模型，不把整库塞进上下文。模型调用时拿回几个随机候选，
自己挑一个写进回复；工具本身不发送消息。

| group | 场景 |
|---|---|
| `shy` | 害羞 / 慌乱 |
| `tsun` | 嘴硬 / 傲娇 |
| `angry` | 生气 / 说教 |
| `sulk` | 无奈 / 吐槽 |
| `happy` | 开心 / 被夸 |
| `sad` | 委屈 / 失落 |
| `panic` | 震惊 / 慌张 |
| `soft` | 温柔 / 放心 |
| `smug` | 得意 / 逞强 |

```text
qq_kaomoji({ group: "shy", count: 3, exclude: ["(*/ω＼*)"] })
→ { group, label, when, candidates: ["…", "…", "…"] }
```

`kaomoji.enabled: false` 可全局关闭；单个工作区也可以把 `qq_kaomoji` 放进 `tools.json`
的 `disabled` 数组。数据是 FontVibe 的精选子集（CC BY 4.0），只保留 QQ 里显示稳定的脸，
来源和改动见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。

## 表情包工具（archive + 群友图库）

`qq_sticker` 统一了两个来源：

- `source: "archive"`（默认）：读取本地 aigengtu 归档，只按**文案语气**检索，适合莉莉丝自己的
  日常和情绪反应；默认返回 10 条候选文案，传 `withPaths: true` 会同时把候选图复制到工作区缓存。
- `source: "group"`：检索群友实际复用过的表情包，适合群友开串、复读、有人刚发了相似表情包，
  或出现 déjà vu 时复刻群友挑的那张；可传 `query` 关键词，不传就取最常用的。

两种来源都只返回工作区路径，模型挑一张 `read_image` 看一眼，确认合适再用 `qq_send_image` 发出去。

| tone | 场景 |
|---|---|
| `cute` | 可爱撒娇 |
| `sarcastic` | 阴阳怪气 |
| `self_deprecating` | 自嘲破防 |
| `healing` | 治愈安慰 |
| `aggressive` | 攻击怼人（慎用） |
| `chuuni_abstract` | 中二抽象 |
| `formal` | 正经说明 |
| `meaningless` | 无意义占位 |

```text
qq_sticker({ source: "archive", tone: "self_deprecating", count: 12, withPaths: true })
→ { mode: "archive-search", candidates: [{ id, caption, typeLabel, tones, path }, ...] }

qq_sticker({ source: "archive", id: "002" })
→ { mode: "archive-item", caption, path: "<workspace>/tmp/images/....png" }

qq_sticker({ source: "group", query: "笑死" })
→ { mode: "group-search", stickers: [{ path, count, labels }, ...] }
```

归档约 3GB，**不随仓库分发**；默认找仓库同级的 `aigengtu_deepseek_archive`，也可以用
`aigengtu.archiveRoot` 或 `DSH_QQ_AIGENGTU_ARCHIVE` 指定。归档不存在时 `qq_sticker` 的 archive
源不可用，group 源仍可单独工作。

## 人设 skill

人设放在 bot 工作区的 skill 目录：

```
workspaces/<bot>/.dsh/skills/<persona>/SKILL.md
```

`skill-filesystem` 扫描 `<projectRoot>/.dsh/skills`，每个 bot 工作区互相隔离。
人设文件是私有内容，**不随本仓库发布**；请把 `skills/<persona>/SKILL.md` 放到对应 bot 的工作区，
或在本地/服务器工作目录提供后部署。

## 测试

```bash
npm run check
npm test
npm run doctor      # 校验 env + QQ token
npm run logs        # 格式化查看 PM2 日志
npm run init        # 手动初始化工作区（Python 实现）
```

`npm test` 同时通过桥接测试执行 `python3 -B -m unittest discover -s test/scripts`（16 项 Python 测试），并会自动发现 `dsh-lilith-console/test/*.test.js`（Host + Client 契约 28 项）；Node 测试合计 185 项（184 pass / 1 个既有平台跳过）。`npm run check` 除 Python 语法检查外也会 `node --check` 控制台的 Host/Client 入口；控制台自己的 `npm --prefix dsh-lilith-console test` 可单独运行。Python 版本要求 3.11+。

## 查看 DSH 会话与工具调用

```bash
node scripts/session-dump.mjs --list
node scripts/session-dump.mjs --limit 3
node scripts/session-dump.mjs --id <id>
```

## 初始化工作区

通常插件启动时会自动建；也可以手动补：

```bash
npm run init
# 或 python3 scripts/init_workspaces.py；旧 node scripts/init-workspaces.mjs 仍作为兼容转发器可用
```

幂等：已存在的目录和文件不会被动；新群出现后再跑一次即可。

## 部署

仓库本身不带服务器信息。示例脚本使用 `tar` + `ssh`，目标由环境变量指定：

```bash
DSH_QQ_SERVER=user@host DSH_QQ_TARGET=/path/to/dsh-qq npm run deploy
```

脚本会替换代码目录、保留 `node_modules/ state/ workspaces/ logs/ config.json .env`，
然后在服务器跑测试并 `pm2 restart`。详见 [deploy/README.md](deploy/README.md)。

## 安全

- `.env`、`config.json`、工作区、历史、日志、数据库都在 `.gitignore` 里。
- `config.example.json` / `.env.example` 只有占位符。
- 不要在 issue、截图、日志里贴 AppSecret；泄露后到 QQ 开放平台重置并更新服务器。

## 数据来源

- **颜文字**：`src/kaomoji/data.json` 是 [FontVibe Kaomoji Dataset](https://github.com/Funovate/fontvibe-kaomoji)
  的精选子集，按 [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) 使用；本仓库做了删减、
  重新分组和标注。完整署名与改动说明见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
- **表情包**：本地 `aigengtu_deepseek_archive` 来自 <https://aigengtu.com>（梗鲸）的 DeepSeek娘
  公开索引与图片，图片版权归原作者与站点所有；仓库只包含检索代码，不包含 3GB 归档。
  下架入口：<https://aigengtu.com/takedown>。
- **Bangumi**：工具读取的 SQLite 由 [bangumi/Archive](https://github.com/bangumi/Archive) 的公开
  Wiki 数据导出在本地构建；Archive、dump 和数据库都不进入本仓库。展示时保留「Bangumi 番组计划」出处。
- **QQ 官方 API 文档**：`skills/qq-api-v2/` 是本地离线副本，已在 `.gitignore` 中排除，不随仓库分发。

## License

代码 MIT，见 [LICENSE](LICENSE)；第三方数据许可见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
