# lilith-bot · Go 重构架构

> 目标：把 dsh-qq（Node/DSH 插件，线上常驻约 500 MB）改造成一个低内存、可交叉编译、覆盖频道/群聊/单聊的独立 Go 机器人服务。
> 旧项目只作为行为参考；不修改、不删除 `dsh-qq`，新服务部署到独立目录，验收通过后再切换进程。

## 1. 旧架构的核心问题（审计见 docs/audit/）

1. **场景不全**：只订阅 `GROUP_AND_C2C_EVENT (1<<25)`，频道 `AT_MESSAGE_CREATE`（`PUBLIC_GUILD_MESSAGES 1<<30`）、频道私信 `DIRECT_MESSAGE_CREATE (1<<12)` 全部没有实现，也没有 `/channels/{id}/messages`、`/dms/{guild_id}/messages`。
2. **重复处理**：入站没有 `msg_id`/`msg_idx` 去重；网关 `seq` 收到即前移、事件 fire-and-forget，崩溃后“丢了的不补、补来的重复”。
3. **不能插入**：回合运行中的新消息只进 `#batches`，等上一回合完全结束才处理；工具先发的部分与最终文本还可能各发一次。
4. **越权**：多数 `qq_*` 工具接受任意 `botId/target`，任何 agent 会话可跨 bot/群发消息、读历史；图片路径只限 workspaceRoot 而非当前 bot。
5. **状态易丢**：被动窗口、`msg_seq`、队列、ambient 定时器都在内存；重启后撞 `msg_seq` 或降级主动消息；被动额度 C2C 错按 5（官方 4）。
6. **协议健壮性**：token 不处理 401、不认 `err_code`、无超时/重试/频控；close code 不区分永久失败；直传 5MB 上限未遵守；媒体上传缺 `file_name`。
7. **依赖重**：Agent 回合、会话、压缩、工具协议全在 DSH 宿主内，Node 进程 500 MB；QQ 边缘不能独立部署。

## 2. 新形态

```
        QQ 网关 (每个 bot 一条 WebSocket，可选多 bot)
                 │  op0 dispatch（文本/二进制 JSON）
                 ▼
  ┌──────────────────────────────────────────────┐
  │ qq.Gateway  (identify / heartbeat / resume)    │  并发：每 bot 1 reader + 1 heartbeat
  └──────────────────────────────────────────────┘
                 │ 同步入站（事务）
                 ▼
  ┌──────────────────────────────────────────────┐
  │ store (SQLite WAL)                             │
  │  dedup(key,expires) ── 入站幂等                │
  │  inbox(seq, conv, payload, status) ── 持久队列 │
  │  history / outbox / passives / kv / backlog    │
  └──────────────────────────────────────────────┘
                 │ 持久化成功后才推进 resume seq
                 ▼
  ┌──────────────────────────────────────────────┐
  │ runtime.Manager（每会话一个 actor）            │
  │  批次合并 / 命令短路 / rest / ambient / 插入    │
  └──────────────────────────────────────────────┘
                 │ 当前回合 TakeSteer() 取走新消息
                 ▼
  ┌──────────────────────────────────────────────┐
  │ agent.Loop（OpenAI 兼容，流式）                │
  │  system(persona+渠道手册)+历史 → LLM → 工具     │
  │  工具调用可在回合中即时发消息；新消息插入下一   │
  │  步，必要时中止尚未执行的 LLM 流并重试         │
  └──────────────────────────────────────────────┘
                 │
        ┌────────┴─────────┐
        ▼                  ▼
  tools.Registry       outbound.Sender（幂等）
  内置工具+每 bot开关    msg_seq / 被动窗口 / 频控 / outbox
  外部 MCP 插件热插拔    → qq.API → QQ OpenAPI
```

## 3. 关键语义

- **去重先于一切**：`dedup_key = bot|msg:<d.id>:<msg_idx>`；非消息事件 `bot|<type>:<event_id>`。同一事务写入 dedup 与 inbox，重复事件直接丢弃（TTL 默认 72h，重启保留）。`msg_id+msg_seq` 之外按官方要求区分 `msg_idx`，一条消息的不同分片不会被误杀。
- **不丢**：gateway 在 `AcceptEvent` 事务成功后才把该包 `s` 记为已处理；`resume` 从已处理 seq 继续；崩溃后 SQLite 中的 inbox 未完成行会在启动时重放；已处理但未回 ack 的会在下一回合开始时从 inbox 读取并 `ack`。下一回合开始时 `ack` 掉已消费行。
- **插入而非排队**：actor 正在跑 `agent.Loop` 时，新消息 `Enqueue` 追加到同一会话的 `pending`；`Loop` 在**每次**工具调用边界前调用 `TakeSteer()`，并在等待 LLM 流时轮询 pending（有 pending 则取消当前尚未产生副作用的流，带上新消息重试，最多 3 次）。这样是“插入当前回合”，不是“排到下一个回合”。
- **先答一部分**：`qq_send_message` 在工具执行时立即出站，消耗该入站消息的被动 `msg_seq`；最终文本若与已发内容重复则不重发。`qq_send_message(final=true)` 结束回合，避免模型再输出一遍。
- **幂等出站**：`outbox(turn_key, sha256(text))` 持久化认领；同一回合/触发消息的同样文本只发一次。被动发送失败且已明确未送达才重试；网络歧义复用同一 `msg_id+msg_seq`，平台返回重复码视为已成功。
- **每会话串行、跨会话并发**：不同群/私聊互不阻塞；同一会话最多一个 agent 回合，echo/observe/命令不占额度。
- **工具零越权**：工具不接收 `botId/target`，只能作用于当前 bot/当前会话；本地路径必须在允许根内且 realpath 校验；网络下载统一 SSRF 防护（DNS 解析后固定 IP 拨号、每跳重定向复检、流式大小上限）。
- **即插即用**：内置工具由 `tools.Registry` 注册；每个 bot 的 `tools.json`（`enabled`/`disabled`/通配符，mtime 热加载）决定该 bot 可用工具。外部工具是 MCP stdio 插件：`plugins/<name>/plugin.json` 声明 `command/args/env`，热扫描启动/停止，工具以 `mcp.<plugin>.<tool>` 暴露，需在 `tools.json` 显式启用。插件进程崩溃自动重启；工具调用超时/取消。
- **开关**：`mode` = `agent` / `echo` / `observe`；`ambient.enabled` 仅对非 @ 群/频道消息起作用；`rest` 管理员开关；`#角色` Bangumi 命令直答。

## 4. 模块与依赖

| 包 | 职责 | 不依赖 |
|---|---|---|
| `internal/model` | 会话类型、入站事件、附件 | 全部 |
| `internal/config` | JSON + env/.env，默认值，校验 | logging |
| `internal/logging` | slog JSON、异步轮转、脱敏、截断 | config |
| `internal/metrics` | 原子计数/直方图 + Prometheus 文本 | 无 |
| `internal/cache` | 泛型 TTL LRU、singleflight 封装 | 无 |
| `internal/ratelimit` | token bucket / 并发信号量 | 无 |
| `internal/safefetch` | SSRF 安全下载（固定 IP、流式上限） | 无 |
| `internal/store` | SQLite schema（dedup/inbox/history/outbox/passive/kv/backlog） | model |
| `internal/qq` | token 管理、REST 客户端、网关状态机、事件→model、消息体/校验 | model,config |
| `internal/outbound` | 发送编排：seq、被动窗口、文本切分、历史落库、outbox、频控 | qq,store |
| `internal/llm` | OpenAI 兼容流式客户端、tool_calls 聚合、重试 | config |
| `internal/tools` | 内置工具接口/注册表、tools.json、MCP 插件管理器 | qq,outbound,store,media... |
| `internal/agent` | system prompt、历史注入、工具循环、steer、最终文本质量/风格守卫 | llm,tools,store,outbound |
| `internal/runtime` | inbox 恢复、每会话 actor、批处理、ambient、命令、rest、图片入库 | agent,store,qq,outbound |
| `internal/media` | 入站/缓存图片、贴纸、aigengtu、TTS、Bangumi、Dragon、找图 | config,safefetch,store |
| `internal/search` | SearXNG 搜索/web 抓取文本化 | safefetch |
| `internal/style` | 去 AI 味/鱼八股规则、检测、可选 LLM 改写 | 无 |
| `internal/external` | MCP stdio 客户端 + 插件热加载 | 无 |
| `internal/admin` | /healthz /readyz /metrics 管理端点 | metrics |
| `internal/app` | 组装、启动顺序、goroutine 监督、优雅退出 | 全部 |
| `cmd/lilith-bot` | run / doctor / style-check / migrate | app |

## 5. 存储（每 bot 一个 SQLite：`<data>/bots/<id>/state.db`）

- `dedup(key PK, expires_at)`
- `inbox(seq PK AUTOINCREMENT, bot_id, conv_key, dedup_key UNIQUE, payload, kind, created_at, attempt)` — 已消费即删；启动重放。
- `history(id PK, conv_key, msg_key, role, sender_id, sender_name, content, kind, at, meta)`
- `outbox(turn_key, content_hash, msg_id, msg_seq, target, status, content, created_at, UNIQUE(turn_key, content_hash))`
- `passive(msg_id PK, conv_key, first_seen, last_seq, limit)`
- `backlog(id PK, conv_key, at, payload)`（rest 期间最多 50 条）
- `kv(key PK, value)`（rest 状态、chat 列表、pending-replies 等）
- `inbound_events` 等可后续加入；`PRAGMA journal_mode=WAL, synchronous=NORMAL, busy_timeout=5000`。
- 镜像：历史同时追加到 `<data>/bots/<id>/chats/<kind>/<chat>/history.jsonl`（人类可读/可导出；源以 SQLite 为准）。旧 history 迁移工具 `migrate-history`。

## 6. LLM 与 Agent

- 供应商：OpenAI 兼容 `POST {baseURL}/chat/completions`，默认 `https://opencode.ai/zen/go/v1`、模型 `deepseek-v4.1-flash`、密钥 `OPENCODE_API_KEY`。必须带正常 `User-Agent` 和每会话稳定的 `x-opencode-session`（OpenCode Go 的 Cloudflare/路由要求；已线上探测确认）。
- 请求：`messages`（system = persona 全文 + 渠道操作手册 + 当前时间/会话）、`tools`、`tool_choice=auto`、`stream=true`、`reasoning_effort`；流式聚合 `content`、`reasoning_content`、`tool_calls`。推理内容不落 QQ、不进历史；仅当前回合工具循环内按需回传。`max_tokens` 可配。
- 历史注入：从 SQLite 取最近记录，按 `history.injectMaxChars` 截断（从新到旧，单条超限跳过），群消息带 `昵称: `；图片带 `[图片：ref]`；系统补一句“更早内容可用 qq_search_history 回查”。不依赖 DSH seed/压缩。
- 循环：最多 `maxSteps`；每步先 `TakeSteer`（把回合中插入的新消息追加为 user 消息，带【回合中插入】标记）；流式中若 pending 出现且未执行任何工具，取消本次流重试，最多 `maxSteerRestarts` 次。工具顺序执行（副作用发送顺序确定）；每个工具结果截断到 `maxToolResultChars`，错误作为 tool 结果回给模型。
- 终止：模型无 tool_calls → final 文本；空/乱码/纯回执质检；`qq_send_message(final=true)` 直接结束；达到步数上限 → 取最后一次非工具文本或报错。
- 超时：单次请求 `requestTimeoutMs`（120s）、单回合 `turnTimeoutMs`（240s）、工具各自超时；失败重试 429/5xx/网络错误 3 次（指数退避+抖动，尊重 Retry-After），401 不重试。
- 最终消息：若本轮已通过工具发送过内容且 final 与最近已发分片相同/包含关系/纯回执，则不重发；否则自动发送（ambient 回合不自动发送，必须由工具发声）。发送前通过 `style` 检测；可选 `style.rewrite` 用一次额外 LLM 改写（默认关闭，只记录指标）。

## 7. 并发与生命周期

- `Manager`：`map[convKey]*actor`；actor 一个 goroutine。`Submit(inbound)`：仅内存唤醒，不阻塞 gateway；持久化在 store。
- actor 状态机：idle → debounce/batch → busy(agent loop) → drain pending；回合结束后：若 pending 里有新消息立即下一回合（或进入 debounce），否则回 idle。
- ambient：非 directed 消息默认只落 history；若 `ambient.enabled`，按 `ambient.batchMs` 聚合、距上回合 `minIntervalMs`、每分钟 `maxPerMinute`；超过限额不丢消息（留在历史，下一窗口再试，或计入 dropped 指标），按旧行为可配置 `dropOnLimit`。
- echo/observe：echo 对 directed 回 `Echo.Prefix+content`（截断），observe 不回；入站照常去重/落库。
- 崩溃恢复：`app.Start` 对每个 bot 打开 store，加载 `inbox` 未完成行（按 seq）重新投递；actor 启动后先处理；`passive` 从 SQLite 恢复；`outbox` 防重。
- 单实例锁：每 bot `data/bots/<id>/LOCK` 文件 `flock`，第二个实例直接报错退出，避免双回。

## 8. 工具与扩展

内置工具（默认全部启用，可用 `tools.json` 关闭）：
`qq_send_message`、`qq_send_image`、`qq_send_voice`、`qq_send_card`、`qq_send_markdown`（可选）、`qq_list_chats`、`qq_search_history`、`qq_kaomoji`、`qq_sticker`、`qq_find_images`、`qq_bangumi_random/search/subject/character`、`qq_dragon_image`、`web_search`、`web_fetch`、`view_image`（查看工作区图片）。

- `tools.json` 也兼容旧格式 `{"disabled":[...]}`；新格式 `{"enabled":[...],"disabled":[...]}`，支持 `*` 通配符；每 bot 独立；mtime 热加载。
- 外部 MCP 插件：`plugins/<name>/plugin.json` → `{"command":"...", "args":["..."], "env":{}, "cwd":"...", "tools":[...]}`；服务按 MCP stdio JSON-RPC `initialize`、`tools/list`、`tools/call`；热扫描目录；生命周期/重启/超时/取消；工具名 `mcp.<name>.<tool>`。工具权限由 `tools.json` 控制。
- 失败安全：插件异常不影响核心；工具有独立超时；未知工具名忽略。 

## 9. 人设与去鱼味

- `skills/lilith-persona/SKILL.md`：重写为“正向行为锚点 + 场景示例（只给好例子）+ 工具/平台规则”，去除百科式开场、必演三拍子、口癖清单、机械颜文字/表情映射、命令堆叠和自相矛盾。
- `references/anti-yubagu.md`：诊断表（自指标记、比较式情绪、总结癖、认错官腔、单字硬切、固定句式）+ 正向改写原则；**不把负面词表塞进 system prompt**。
- `references/rewrite-prompt.md`：可选的一次性改写任务提示；`scripts/style_check.py` 或 Go `style-check` 用于离线检测。
- 运行时 `internal/style` 实现检测器（JSON/文本报告、分级）与可选改写；检测项覆盖通用 AI 腔 + DeepSeek 鱼八股；默认只告警不强制改写，避免过度清洗。
- 参考：[去AI味规则](https://github.com/ZJU-REAL/Easel/blob/9671349b6f7008ec04752cc9e240ef74f3ce4a03/skills/builtin/text-polisher/references/zh-ai-markers.md)、[chinese-prose-standard](https://github.com/authureye/chinese-prose-standard)、[DeepSeek 鱼八股专项设置](https://raw.githubusercontent.com/xia-sc/dsh-cc-studio/576d6e6a7accba32be801da6fc09efae70af1029/docs/deepseek-yubagu-tuning.md)、[dsh-showshowwei](https://github.com/Aampidy/dsh-showshowwei)。

## 10. 性能设计点

- 一进程多 bot；每 bot 仅 1 WS + 1 心跳 timer + actor goroutines；事件处理 ts 级路径不触发 LLM。
- SQLite WAL + 单写连接，写入合并；dedup 在内存 LRU（可选）+ 持久表；历史分页查询走 `conv_key,id` 索引。
- Token 缓存提前刷新 + singleflight；HTTP Transport 连接池复用、压缩；所有外部请求 context 超时；TTS/图片下载可控并发。
- 流式 LLM 聚合避免二次请求；prompt 前缀稳定（persona/工具定义顺序固定）利于 DeepSeek prefix cache；工具结果截断；历史按预算注入。
- 日志异步非阻塞（满队列丢弃并计数）、JSON 结构化、字段脱敏/截断、轮转；热路径不做字符串格式化（slog 属性）。
- 指标：网关事件/去重命中/入站延迟/回合时长/LLM tokens/工具耗时/发送结果/队列深度；`/metrics` Prometheus 文本；`/healthz` `/readyz` 仅 loopback。
- 图片：下载流式封顶，不整包进内存；缓存内容哈希去重；索引原子写。
- `CHAT` 级并发、不同会话无全局锁；同一会话只在 actor 内串行。

## 11. 验收

- `go test -race ./...` 全绿；`go vet ./...`；Linux amd64 交叉编译。
- E2E（进程内真实 goroutine + 假 QQ 网关/假 QQ REST/假 LLM/假 SearXNG）：
  - 群 @、群非 @ ambient、C2C、频道 @、频道非 @、频道私信 六条路径都能入站/出站；
  - 同一 `msg_id` 重复 3 次只产生一次历史与一次 LLM 回合，重启后仍然只一次；
  - 回合中插入：第一轮 LLM 流未结束时投递第二条，验证第二条在下一步/重试中被模型看到；工具先发部分回复，最终文本不重复；
  - 被动 seq 消耗、C2C 上限 4、窗口过期降级、发送失败重试不重复；
  - 命令/rest/ambient/echo/observe；
  - 插件热加载/卸载、每 bot 工具开关热更新；
  - 崩溃恢复：未 ack 的 inbox 重放且 dedup 不重复。
- 部署：交叉编译二进制上传到 `<user>@<server-host>` 新目录 `/home/<user>/lilith-bot/`，systemd/PM2 常驻；先 dry-run/双开检测，确认后停旧 `dsh-qq` 再启动新服务；`/healthz` 与真实消息验收。保留回滚路径（旧目录/PM2）。

## 12. 实现落地（v0.2.0，2026-12-31）

- 上文第 2–9 节的模块已按 `internal/*` 落地，实际包名/职责以 README 的目录表为准；DSH 不是运行时依赖，
  仅通过 `memory-mcp`（MCP stdio）成为可选的记忆工具接入方（见 docs/DSH.md）。
- 出站幂等实际实现：`outbox(turn_key, content_hash)` 状态 `pending|sent|failed`；`pending` 沿用已分配的
  `msg_id+msg_seq` 重试（平台返回 40054005 视为已送达），明确 4xx 才回滚并删除 claim；Markdown 被拒时在
  同一事务内先用同一 `msg_id+msg_seq` 回退纯文本。被动额度群 5 / C2C 4 持久化在 `passive` 表。
- 去重键：消息 `bot|msg:<msg_id>:<msg_idx>`，非消息 `bot|evt:<type>:<event_id>`；dedup 与 inbox 同一事务写入，
  handler 成功（历史已落库、内存已入队）后才推进网关 resume seq；inbox ack 在回合发送完成后进行，
  启动恢复会把未 ack 行重新入队，并用 `history.terminal` 防止已送达回合重跑。
- 回合中插入：actor 的 `Steer()/HasPending`；Agent 在每次 LLM 调用前 drain 插入消息并加
  【回合进行中插入的新消息】标记，流式阶段轮询 pending 并取消重试（默认最多 3 次），新发言人追加其用户记忆卡。
- Ambient：`ambientDue` 以防抖锚点 = 最后一条消息 `ArrivedAt`（不能每次用 now 重算，否则永远不会 flush）；
  超过 `maxPerMinute` 时默认延后到窗口释放而非丢弃（`dropOnLimit=true` 可恢复旧行为）；超过 maxMessages 的
  较早消息仍入 history 但不进本次上下文。
- 记忆卡：`internal/memory`，schema/注入格式与 docs/design/MEMORY.md 的推荐一致但做了简化——
  单表 `cards`（content 整卡）+ `card_versions` 快照（含软删除 tombstone）；无 facts/anchors 表与向量检索；
  ID 为 `chat:<conv_key>` / `user:<conv_key>:<user_id>`（便于服务端强制作用域，模型/MCP 不透明 token 方案是后续增强）。
  异步抽取每 `updateEveryTurns` 个用户回合入队，校验 scope/允许的 user_id/同会话卡，JSON 不合法整批丢弃不重试。
- 协议层：`internal/qq` 含 46 项测试；频道图片用 multipart（`file_image`）支持 caption；语音/卡片在频道被明确拒绝并给模型
  错误说明；群/单聊直传 >5MiB 拒绝。401/err_code/close-code/resume seq 行为按审计修复。
- 扩展：`internal/media` 35 项测试、`internal/external` 24 项测试、`internal/style` 28 条规则、`internal/legacy`
  导入旧 workspace。部署以 LILI 单 bot 切换，旧 dsh-qq 继续服务 gm（见 docs/DEPLOYMENT.md）。
