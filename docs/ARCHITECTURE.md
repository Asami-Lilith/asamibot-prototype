# dsh-qq 架构

## 1. 目标与约束

- 用 QQ 官方机器人 OpenAPI（appId + secret）接入一个或多个 bot。
- DSH 进程只给**只读**权限；所有写入由插件（Node 侧）完成。
- 每个 bot 一个 DSH 工作区，群/私聊是工作区下的子目录；工作区级 `AGENTS.md`
  就是该 bot 的系统提示词。
- 会话可能被压缩；工作区里的完整真实对话必须长期保留，并能按关键词回查。
- 图片按群保存，每群 100MB 上限，编号引用，超限或过期清理。
- 零配置可用：只设置 `QQ_BOT_APP_ID` + `QQ_BOT_SECRET` 就能启动。

## 2. 进程与部署形态

推荐 **web profile 常驻，Web UI 只绑 127.0.0.1、不打开**：

```
PM2
└─ dsh-qq        dsh --profile qq --port 15419 --host 127.0.0.1 --no-open
   ├─ Host 插件 dsh-qq
   │  ├─ QQ 网关连接（一个或多个 bot）
   │  ├─ 会话管理 + 上下文注入
   │  ├─ 工具：qq_send_message / qq_list_chats / qq_search_history / …
   │  └─ 图片下载、编号、清理
   └─ Web 服务（loopback，仅用于 Host 启动与会话管理）
```

- `sdk` profile 要等 JSON-RPC 客户端才挂载插件；只含 `dsh-base` 的 profile 不挂载插件；
  `headless` 是一次性任务。`web` profile 能立即挂载插件并常驻。
- 密钥与配置：`$DSH_HOME/.env`（必须，600）与可选的 `$DSH_HOME/qq/config.json`。
- PM2 配置在 `deploy/ecosystem.config.cjs`，`max_memory_restart` 默认 700M。
- 同一个 appId 只能由一个网关消费；切换前停掉其它 Bot 实例。

## 3. 工作区与系统提示词

```
<workspaceRoot>/<botId>/
├── .qq-workspace          # 指令项目根标记（bundle patch 已加入 projectRootMarkers）
├── AGENTS.md              # 该 bot 的系统提示词（工作区级，dsh-agent-instructions 自动加载）
├── tools.json             # 工作区级工具开关
├── groups/<openid>/
│   ├── CONTEXT.md
│   ├── history.jsonl      # 完整真实对话，只追加
│   └── images/            # 编号图片 + index.json
└── users/<openid>/...
```

- 每个 bot 的 `AGENTS.md` 由初始化脚本生成骨架，**只补缺不覆盖**；改人设直接改文件。
- 群级不做额外提示词注入；群差异靠 history/CONTEXT 与检索工具。
- 插件可选的 agent 级 `systemPrompt.section()` 保留作为后续扩展，不默认启用。
- 默认工作区根目录是 `$DSH_HOME/qq/workspaces`，可用 `DSH_QQ_WORKSPACE_ROOT` 覆盖。

## 4. 会话模型

- `state/sessions.json`：`botId:kind:chatId → { sessionId, createdAt, injectedLines, lastMessageAt }`。
- 首次收到某 chat 消息时用 `ctx.agents.create({ sessionId, meta: { cwd: botWorkspace } })`（无历史时）；
  有历史时在 DSH ≥0.4 下先 `ctx.sessionData.create(sessionId, meta, { seed })` 再 `ctx.agents.createFromData(data, ...)`；
  之后 `resume()` 同一个会话，重启后不丢。`inject` 含 `tools`, `agents`, `sessionData`。
- 创建后立刻向会话追加 `sandbox/mode = read-only` 与 `approval/policy = never`，
  保证 agent 侧没有写权限、也不会卡在无人应答的审批上。
- 每个 chat 串行处理消息；同一会话的 followup 不并发，避免输出串线。
- 上一回合还没结束时到达的新消息不会逐条另开回合：它们按时间合并成一个 batch，在上一回合结束后
  一次性 followup。prompt 会标注「积压合并」并提示模型可减少发送工具调用次数；被动回复使用最新
  一条消息的 `msgId`。
- 插件重启：resume 失败（会话丢失/版本不兼容）时新建会话并重新注入一次历史。

## 5. 上下文注入与压缩

- 模型路由由 DSH 当前默认或 `DSH_QQ_PROVIDER` / `DSH_QQ_MODEL` 决定；上下文窗口与
  自动压缩由 DSH 负责。
- 新会话创建时用**逐轮 seed 事件**注入历史：每轮 `turn/start` + `step/start`
  + `user/message` + `assistant/message` + `step/end` + `turn/end`，连续同角色消息合并，
  只注文本、不注思考过程。这样压缩可以按轮切分，而不是卡在一条超大消息上。
- 注入预算 `history.injectMaxChars`（默认 180000 字符）；从最新往前取，
  单条超预算的消息跳过而不是阻塞更早内容。
- 压缩后会话里只剩摘要，但 `history.jsonl` 保留原文；`qq_search_history` 负责回查。
- 注入只在会话首次创建时发生一次（`sessionData.create` 的 seed 会落盘）；`state/sessions.json` 记录会话映射；
  DSH 重启后 resume，不重复注入。

## 6. 历史检索

`qq_search_history({ botId, kind, target, keywords, limit, context })`：

- 直接扫描该群/私聊的 `history.jsonl`，与 DSH 会话是否被压缩无关；
- 所有关键词都命中才返回（大小写不敏感）；
- 返回命中行号、时间和前后 N 条真实消息，附带图片引用。

## 7. 图片

- 入站消息 `attachments` 中的图片全部下载到 `<chat>/images/<序号>-<哈希>.<ext>`，
  序号与 history 行号对应；history 记录写 `imageRef`，不存二进制。
- 下载后同时用 DSH `attachments.saveImage` 交给模型：@ 消息直接附在当轮，群里没 @ 的
  ambient 批次也会附上（最多 4 张）。
- QQ 表情包 / face 元素只有 `faceType`/`faceId`，没有附件，读不到内容。
- `images/index.json` 记录每个文件的字节数、尺寸、下载时间、是否已清理。
- 每群上限 100MB；超限时按最旧优先清理，并把清理记录追加到 `images/pruned.jsonl`；
  过期策略 30 天。
- `AGENTS.md` 中写明：图片可能已被清理，历史中的引用可能失效；需要时先检索再判断。

## 8. 工具

| 工具 | 状态 | 说明 |
|---|---|---|
| `qq_send_message` | 已实现 | 文本发送，支持 passive reply |
| `qq_list_chats` | 已实现 | 已知群/私聊索引 |
| `qq_search_history` | 已实现 | 关键词回查真实历史 |
| `qq_send_voice` | 已实现 | MIMO TTS 合成 + `file_type=3` 上传 + `msg_type=7` |
| `qq_send_image` | 已实现 | 工作区内本地图片，`file_type=1` + `msg_type=7` |
| `qq_image_url` | 已实现 | 图片转存为 Markdown 素材，返回可复用的 `qqbot-media://` 外链 |
| `qq_send_card` | 已实现 | 图文卡片 `msg_type=8`（`card.type=tuwen`） |
| `qq_kaomoji` | 已实现 | 按 9 个情绪组随机返回颜文字候选，模型自选；不发送消息 |
| `qq_sticker` | 已实现 | 统一表情包：archive 按文案语气检索；group 检索群友复用图；返回路径，模型读后发送 |
| `qq_bangumi_random` | 可选 | 本地 Archive 索引随机抽 ACGN 角色（NSFW 三层过滤） |
| `qq_bangumi_search` | 可选 | 按名字查角色/作品 |
| `qq_bangumi_subject` / `qq_bangumi_character` | 可选 | 作品 / 角色详情 |
| 工作区 `tools.json` | 已实现 | 每个 bot 工作区的工具开关，插件按 mtime 读取 |
| `#角色` | 可选 | 命令面板唯一指令，直接查库回图，不走模型 |
| `#rest` / `#resume` | 已实现 | 休眠期只存不答，唤醒注入 backlog |

## 9. 配置与安全

- 单 bot：`QQ_BOT_APP_ID` + `QQ_BOT_SECRET` 即可，无 JSON。
- 多 bot / TTS / Bangumi / ambient 才需要 `config.json`；详见 [CONFIG.md](CONFIG.md)。
- 凭据只放 `.env` 或进程环境；`.gitignore` 排除 `.env`、`config.json`、工作区、
  历史、日志和数据库。
- 工具参数里的路径来自模型时，下载/发送都限制在 bot 工作区内，并做 SSRF 检查。

## 10. 里程碑

- P1：网关 + echo + 工作区/AGENTS.md + 检索工具 + seed 构造器。
- P1.5：agent 会话、只读、seed 注入、最终回复回传、图片存储/清理。
- P2：出站图片、语音、卡片、表情包、Bangumi、`#角色`。
- P3：env-only 零配置、直接部署脚本、多 bot 支持。
