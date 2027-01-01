# lilith-bot

QQ 机器人「莉莉丝」的 Go 重构版：一个低内存、可交叉编译的独立服务，取代 Node/DSH
插件 dsh-qq 的 QQ 边缘与 Agent 运行时。功能以 dsh-qq 为基线，并在协议正确性、去重、
插入式对话、权限、日志、频道支持上重做。

- 语言/部署：Go 1.27，静态二进制（linux/amd64），无 Node 常驻进程、无 CGO、无 DSH 运行时依赖。
- 会话类型：**群聊 @ / 群聊全量（ambient）/ 单聊 C2C / 频道 @（AT_MESSAGE_CREATE）/ 频道全量（私域）/ 频道私信**。
- 人设（**仅服务器部署，不进 Git**）：`skills/lilith-persona/SKILL.md`（去 DeepSeek 鱼味版）与 `skills/zhao-yuxuan/SKILL.md`（GM 人设版）；通用渠道操作手册内嵌在二进制里。
- 多 bot 模块化配置：`bots[]` 可分别指定 `persona`、per-bot `tts` 覆盖（如 lili=clone、gm=design/200 字）、`model/reasoning/maxTokens`；`qq_dragon_image` 只对 `dragon.botId` 指定的 bot 暴露；两个 bot 共 22 MB RSS 实测。
- 记忆卡：每会话 `chat:<conv_key>`、每群成员 `user:<conv_key>:<user_id>`，prompt 注入、工具读写、
  回合结束异步抽取、版本历史；同一套数据通过 `memory-mcp` 暴露给 DSH。定时/手动“角色卡整合”
  （`memory-refresh`）使用独立的 `prompts/refresh.md`，在 `flock` 下与自动抽取串行，避免两者同时
  基于旧卡写回；它绕过 `memory.autoUpdate`，但仍要求 `memory.enabled`。
- 工具：`qq_send_message` / `qq_send_image` / `qq_send_voice` / `qq_send_card` / `qq_sticker` /
  `qq_kaomoji` / `qq_find_images` / `qq_search_history` / `qq_list_chats` / `view_image` /
  `web_search` / `web_fetch` / `qq_bangumi_search` / `qq_bangumi_random` / `qq_bangumi_subject` / `qq_bangumi_character` /
  `qq_dragon_image` / `qq_arcade` / `qq_arcade_image` / `memory_*`；外部 MCP 插件（`plugins/<name>/plugin.json`）即插即用；
  每 bot 的 `tools.json` 热加载开关。
- 游乐场 0.8.0：`#游乐场` 分类看菜单，`#游戏帮助 模块名` 看可复制示例。生活与协作含 `#街报`、`#凑局`、`#冰箱`，连载创作含 `#猫旅`/`#旅册`、`#造街`/`#街景`、`#剧场`/`#片单`，游戏含 `#雾港`、`#末班车`、`#深潜`、`#破译`、`#钓鱼`/`#鱼缸`/`#鱼谱`、`#星图`/`#像素岛`、`#擂台`/`#碰运气`、`#灯阵`。`#星图`/`#像素岛` 支持随机、8 位世界码、风格与配方；`#末班车 试跑 [123]` 玩家与模型共用只读演练入口。
- 雾港 0.8.0：`#雾港` 六程航行含灯师/信使/潜客、灯油/货舱、扎营、返航、共享塔光与接力；首次启程只结算一次街铺/猫旅/末班车进度加成，`#街报` 汇总本群航况。支持 `/` 与 `#` 别名、身份卡/地图 PNG、像素岛复现短语与只读查询；玩家手册与情景教学见 [docs/HARBOR.md](docs/HARBOR.md)。
- 模型与 DSH 游乐场入口：Go QQ 实际模型使用 `qq_arcade` 按只读白名单查询当前定向会话、雾港状态与试跑，使用 `qq_arcade_image` 被动发送程序图及雾港身份卡/地图。DSH `qq_arcade` 插件调用 `arcade-preview` 独立演练，默认二进制 `~/lilith-bot/lilith-bot`，可用可信 `LILITH_BOT_BIN` 覆盖。权限边界、图片附件与回退见 [docs/DSH.md](docs/DSH.md)，玩法与限制见 [docs/ARCADE.md](docs/ARCADE.md)。

## 快速开始

```bash
go build -o lilith-bot ./cmd/lilith-bot
cp deploy/config.example.json config.json   # 改路径/凭据环境变量名
./lilith-bot doctor -config config.json -live
./lilith-bot run -config config.json
```

凭据只放在 `envFile`（例如 `~/.dsh/.env`）：

| 变量 | 用途 |
|---|---|
| `QQ_LILI_SECRET` | 莉莉丝 bot 的 app secret（`secretEnv` 缺省时按 bot id 推导为 `QQ_<ID>_SECRET`） |
| `OPENCODE_API_KEY` | OpenAI 兼容 LLM 调用密钥（默认 `https://opencode.ai/zen/go/v1`、`deepseek-v4.1-flash`） |
| `BOT_OPENID` / `GM_OPENID` | bot 的群/C2C openid（用于 `<@...>` 判定；也可从 mentions.is_you 得到） |
| `MIMO_API_KEY` | MIMO TTS（可选） |

`config.json` 的额外字段与默认值见 [docs/CONFIG.md](docs/CONFIG.md)。

## 与 dsh-qq 的功能对照

| 能力 | dsh-qq（旧） | lilith-bot（新） |
|---|---|---|
| 群 @ / 群全量 / C2C | 有 | 有（规范化后按 `msg_id+msg_idx` 持久去重） |
| 频道 @ / 频道全量 / 频道私信 | 无 | 有（协议层入站 + 出站 `/channels`、`/dms`；全量/私信需相应权限） |
| 入站去重 | 无 | SQLite 持久 dedup，重启保留，事务提交成功后才推进 resume seq |
| 回合中收到新消息 | 堆到下回合 | **插入当前回合**：流可中断重试，工具边界 `TakeSteer` |
| 工具先发一部分 | 可，但最终文本会再发一次 | 可；最终文本去重、同 turn+同内容出站幂等 |
| 被动回复 | 内存态、C2C 错按 5、先占号 | SQLite 持久 `msg_id→seq`，群 5 / C2C 4，区分失败语义 |
| 会话 / 历史 / 压缩后检索 | 会话在 DSH、history.jsonl | SQLite history + 镜像 JSONL + `qq_search_history`；按预算注入 |
| 人设 / 去鱼味 | SKILL 需手动且与 AGENTS 冲突 | 去鱼味+二次元轻小说气息的方向重写（私有服务器文件）；**45 条、16 类**检测规则 + 安全 sanitize；`style.rewrite` 仅在 `medium`/`high` 命中时调用一次 LLM（默认关） |
| 图片 / 贴纸 / 颜文字 / Bangumi / TTS / Dragon / 找图 | Node 实现 | Go 重写，修 SSRF 固定 IP、流式大小限制、路径越权、NSFW 过滤覆盖等 |
| 工具开关 / 扩展 | DSH 全局工具 + tools.json | 每 bot `tools.json` 热加载；内置工具 + 外部 MCP stdio 插件热加载/重启 |
| 日志 | 同步文本 / PM2 | slog JSON、异步有界队列（满则丢弃并计数）、轮转、字段脱敏/截断、`/metrics` |
| 记忆 | 无 | 记忆卡（chat/user）+ 注入 + 工具 + 异步抽取 + MCP（可选） |

## 目录

```
cmd/lilith-bot/          CLI: run | doctor | style-check | arcade-preview | memory-mcp | memory-refresh | memory-targets | config validate | import-legacy | version
internal/qq/             认证、REST（群/单聊/频道/私信/上传/素材）、WebSocket 状态机、入站规范化
internal/outbound/       幂等出站、被动 seq、切分、markdown→text 回退、outbox、主动降级
internal/agent/          persona+渠道手册、历史注入、LLM 工具循环、steer、最终去重、质检
internal/llm/            OpenAI 兼容 SSE 客户端（聚合 content/reasoning_content/tool_calls）、重试
internal/runtime/        SQLite inbox → 每会话 actor；批处理/ambient/rest/命令/插入
internal/arcade/         游乐场引擎、14 个模块、只读预览与 PNG 渲染门控
internal/store/          SQLite schema：dedup inbox history chats outbox passive backlog kv
internal/memory/         记忆卡、自动抽取、定期整合（Refresh + refresh.md）、更新 flock、MCP stdio
internal/tools/          工具体系：内置工具 + 每 bot 开关 + 外部 MCP 适配
internal/external/       MCP stdio 插件客户端与管理器（热加载/重启/超时/串行）
internal/media/          入站图、缓存、贴纸库、aigengtu、kaomoji、TTS、Bangumi、Dragon、找图
internal/style/          去 AI 味 / DeepSeek 鱼八股 / 二次元模板化检测器：45 条规则、16 类、安全 sanitize、改写 prompt
internal/safefetch/      SSRF 安全下载（固定 IP 拨号、重定向复检、流式上限）
internal/search/         SearXNG 搜索 / 网页正文抓取
internal/config/         默认值、JSON + env/.env、路径解析、校验
internal/logging/        异步日志、轮转、脱敏、截断
internal/app/            装配、生命周期、管理端点、维护任务、flock 单实例锁
skills/lilith-persona/   人设 SKILL 与去鱼味/humanize/二次元语感参考（仅服务器；不进 Git）
docs/                    架构、配置、部署、DSH/MCP、记忆设计、风格调研 STYLE-RESEARCH.md（内部 audit 不在 Git 发布）
skills/                  # 真实人设文件被 .gitignore 排除；仓库只提交 skills/README.md
deploy/                  PM2 配置、示例配置、发布脚本
```

## 运维要点

- 管理端点只绑 loopback：`GET /healthz`、`/readyz`（全部 bot 网关 READY 才 200）、`/metrics`（Prometheus 文本）、`/debug/pprof/`。
- 单实例保护：每 bot `data/bots/<id>/LOCK` 用 `flock`，第二个进程启动会失败退出，避免重复回复。
- 崩溃恢复：启动时把未 ack 的 inbox 行重新投递；同一 trigger 已有 terminal 出站的回合不会重跑；
  网关 resuming 从“已处理”的上一个 seq 继续，因此既不丢也不重复。
- 维护周期：图片/贴纸/缓存清理 + dedup/passive 过期清理每 `images.pruneIntervalMinutes` 分钟一次，启动后 20 秒先跑一次。
- 迁入旧数据：`lilith-bot import-legacy -config config.json -bot lili -legacy /home/<user>/dsh-qq/workspaces/lili`
  （先停 Go bot；拷贝图片/贴纸/tools.json，按旧 history.jsonl 重建 SQLite 与镜像，可重复执行不重复导入）。
- 上线步骤与回滚见 [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md)。
- **游乐场与只读工具**：Go 运行时的 `qq_arcade` / `qq_arcade_image` 服务当前 QQ 定向会话，受 `tools.json`、`commands.enabled`、`mode` 与 `commands.arcadeDisabled` 控制；`#末班车 试跑 [123]` 不写实局，雾港只接受无参数、档案/教学/地图/身份卡/回顾/帮助与 `#继续` 等只读查询，写入指令拒绝代操作，身份卡与地图可经图片工具被动发送。DSH 的 `qq_arcade` 是无存档预演，默认调用 `~/lilith-bot/lilith-bot arcade-preview`，可信 `LILITH_BOT_BIN` 可替换绝对路径。图片在 DSH 附件服务可用时原生展示，不可用时退化为文字说明。详见 [docs/ARCADE.md](docs/ARCADE.md)、[docs/HARBOR.md](docs/HARBOR.md) 与 [docs/DSH.md](docs/DSH.md)。
- **当前部署状态**：LILI 与 GM 都已由本 Go 服务承载；DSH 已升级到 0.4.0-rc.2（Node 24.24.0），仓库根目录的 dsh-qq 插件已适配并保留，但 DSH 的 QQ 配置里两个 bot 均已禁用（避免双网关）。
- **DSH 插件**：本仓库根目录仍包含适配 DSH 0.4 的 dsh-qq（`engines.dsh: ^0.4.0-rc.2`，历史 seed 用 `sessionData.create` + `agents.createFromData`）；升级依据见 docs/design/DSH-UPGRADE.md。
- **DSH 侧边栏控制台**：根目录的 `dsh-lilith-console/`（独立 bundle）提供“莉莉丝控制台”，供不手改文件的人编辑 lilith-bot 日常配置并同步到运行中的 PM2 服务，同时按已选群配置角色卡定时刷新。DSH Host 调用本服务的 `config validate` / `memory-targets` / `memory-refresh`，保存配置时按“候选校验 → 原子替换 → PM2 重启 → `/readyz` 核对 → 失败回滚重启”执行。安装/字段范围/环境变量见 [dsh-lilith-console/README.md](../dsh-lilith-console/README.md)；先例与后续改进见 [docs/design/CARD-SCHEDULING.md](docs/design/CARD-SCHEDULING.md)。
- **去鱼味与二次元气息**：人设 skill 私有升级（不提交 Git）；`internal/style` 扩到 45 条规则（新增 staccato / single-cut / apology / translationese / anime-template 等分类）。默认仍只做低误伤 sanitize，`style.rewrite=true` 时只在 `medium`/`high` 命中触发一次改写，避免低命中导致每条闲聊多一次模型调用。公开调研与可引用来源见 [docs/design/STYLE-RESEARCH.md](docs/design/STYLE-RESEARCH.md)。`reasoning_effort` 的 A/B 顺序与成本提醒见该文档：`none` 才关思考，`low/high/max` 仍开思考；纯闲聊可试 `low`/`none`，工具/查证保持 `high`。
- **辅助脚本**：仓库根的 `dsh-qq` 辅助脚本多数已迁 Python（3.11+ 标准库），DSH 插件入口与少数 Node 强耦合工具保留 JS，详见根目录 README 与 `scripts/README.md`；Go 运行时本身不含 JS。

## 测试

```bash
go vet ./...
go test ./... -count=1
go test -race ./... -count=1
```

测试覆盖：token/网关/REST/入站规范化（46 项）、outbound（被动额度/C2C 4/幂等/重试/MD 回退/图片上传）、
agent 循环（工具先发/最终去重/steer 中断/ambient/质量重试）、runtime（去重/频道/单聊/ambient 防抖/
rest-resume/记忆注入/steer 插入/收件箱 drain）、store（重启持久去重/inbox/outbox）、memory（卡片版本/
预算/作用域/抽取校验/MCP）、tools（每 bot 开关/热加载/路径越权/外部工具/卡片校验）、safefetch（私网/
保留地址/重定向复检/大小/类型）、llm（SSE 聚合/工具调用/重试/401 不重试/中断）、media（SSRF 入站、
图片命名、贴纸升级/字节上限、aigengtu、kaomoji、TTS、Bangumi、Dragon、找图）、style（45 条规则/16 类每类
正例/低误伤/二次元正常台词不误报/sanitize 幂等/改写 prompt 与 testdata 一致）、logging（脱敏/截断/轮转/
异步丢弃计数）、config（默认/env 覆盖/校验/per-bot TTS 非法类型与嵌套指针深拷贝）、external
（MCP 分页工具/超时重启/热加载/环境最小化/24 用例）、app（装配/管理端点/单实例锁/rewrite 仅 medium+）、
legacy（旧工作区幂等导入）、console（`config validate`、`memory-refresh` 的整合提示词/绕过 autoUpdate/锁、
`memory-targets` 的 kind 过滤与不创建 DB、逐群刷新/跳过/失败）、arcade（14 个模块、雾港六程与联动加成、只读拒绝写操作、试跑不落盘、图片重放与回执去重）、runtime（游乐场 `/` 与 `#` 白名单、未知斜杠回退模型）、tools（`qq_arcade` / `qq_arcade_image` 门控、严格参数、被动发图）、cmd（`arcade-preview` 严格 JSON、配置开关、PNG 校验）。根目录 Node 插件另有 `qq_arcade` 单元测试，覆盖路径解析、权限、并发、附件与回退。
