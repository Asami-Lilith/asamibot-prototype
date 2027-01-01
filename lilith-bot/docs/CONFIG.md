# 配置参考（lilith-bot）

配置文件是 JSON；`run -config config.json`（默认当前目录的 `config.json`）。未写出的字段取默认值，
示例值见 [deploy/config.example.json](../deploy/config.example.json)。**凭据只放 `envFile`**，不要写进 JSON。

优先级：进程环境变量 > `envFile` 中的同名项（仅用于读取凭据/环境变量，不覆盖任意 JSON 字段）。`envFile`
缺省时若 `$HOME/.dsh/.env` 存在则自动读取。

| 字段 | 默认 | 说明 |
|---|---|---|
| `mode` | `agent` | `agent` / `echo`（directed 原样回显）/ `observe`（只接收落库） |
| `dataDir` | `./data` | 运行时数据根；每 bot 位于 `<dataDir>/bots/<botId>/` |
| `envFile` | `~/.dsh/.env`（若存在） | `KEY=VALUE`；支持引号、`export `、`#` 注释 |
| `skillsDir` | `./skills` | `<skillsDir>/<persona>/SKILL.md`；frontmatter 会被剥离 |
| `bots[]` | 无（若设 `QQ_BOT_APP_ID` 则生成一个默认 bot） | `id`、`name`、`appId`、`secretEnv`、`enabled`、`openIdEnv`（默认 `BOT_OPENID`）、`intents`（覆盖）、`persona`（默认 `persona.default`，如 `lilith-persona` / `zhao-yuxuan`）、**`tts`（per-bot 覆盖，可单独设 mode/voiceDesign/maxChars/singing）**、`model`/`reasoning`/`maxTokens`（per-bot 覆盖）、`tools`（可选允许名单） |
| `agent.provider` | `opencode-go` | 仅信息性 |
| `agent.baseURL` | `https://opencode.ai/zen/go/v1` | OpenAI 兼容 `/chat/completions` 的根；也接受带 `/chat/completions` 的完整地址 |
| `agent.apiKeyEnv` | `OPENCODE_API_KEY` | 密钥变量名；`agent.apiKey` 仅测试/特殊用途 |
| `agent.model` | `deepseek-v4.1-flash` | |
| `agent.maxTokens` | `5000` | 单次生成上限 |
| `agent.timeoutMs` | `240000` | 单回合总预算 |
| `agent.requestTimeoutMs` | `120000` | 单次 LLM 请求预算（大于回合预算时被压到回合预算） |
| `agent.reasoningEffort` | `high` | `off`/`low`/`high`/`max`；去鱼味可 A/B `low`/`off`（见 skills/lilith-persona/references/anti-yubagu.md） |
| `agent.maxSteps` | `8` | 工具循环上限 |
| `agent.maxSteerRestarts` | `3` | 中途打断流重试上限（回合中有新消息时） |
| `agent.maxToolResultChars` | `6000` | 工具结果回填模型的截断长度 |
| `agent.qualityRetry` | `1` | 最终文本明显乱码时重生成一次 |
| `agent.stream` | `true` | 期望 SSE；服务端返回 JSON 也可解析 |
| `agent.userAgent` | `opencode/1.0` | 必须是非默认 UA（OpenCode 的 Cloudflare 会拒绝默认 UA） |
| `agent.sessionHeader` | `x-opencode-session` | 每会话稳定 ID 的路由头（OpenCode Go 需要） |
| `agent.retryMax` | `3` | 429/5xx/网络错误重试次数；401 不重试 |
| `agent.fallbackReply` | 空 | 回合失败且无已发内容时的兜底文本（可选） |
| `agent.injectVision` / `maxVisionImages` / `maxVisionBytes` | `true` / `4` / 5242880 | 入站图片及 `view_image` 以 data URL 注入下一轮的开关与预算 |
| `history.injectMaxChars` | `180000` | 历史注入字符预算（从新到旧，单条超大跳过） |
| `history.maxMessages` | `400` | 注入前读取的最近条数上限 |
| `history.mirrorJsonl` | `true` | 同时追加 `<botRoot>/chats/<kind>/<chat>/history.jsonl`；SQLite 是事实源 |
| `images.maxBytesPerChat` / `maxAgeDays` | 100MiB / 30 | 每会话图片存储上限/过期，定时清理 |
| `images.cacheMaxBytes` / `cacheMaxAgeDays` | 200MiB / 7 | 找图/贴纸缓存 LRU/过期 |
| `images.maxBytes` | 20MiB | 单张入站/下载图片上限（群/单聊直传另有 5MiB 上限） |
| `images.downloadTimeoutMs` | 30000 | |
| `images.pruneIntervalMinutes` | 60 | 维护任务周期 |
| `outbound.textChunkChars` / `markdownChunkChars` / `maxChunks` | 2000 / 3000 / 5 | 按 rune 切分；每片绝不超过上限 |
| `outbound.pendingContinue` | `true` | 超出 maxChunks 的尾段停放，用户回“继续”再取 |
| `outbound.activeFallback` | `true` | 被动回复过期/额度耗尽时降级为主动消息（无 `msg_id`） |
| `ambient.enabled` | `false`（生产示例 `true`） | 群/频道非 @ 消息是否交给模型决定是否插话 |
| `ambient.batchMs` / `minIntervalMs` / `maxPerMinute` | 2500 / 15000 / 4 | 防抖、回合最小间隔、滑动窗口限速 |
| `ambient.maxMessages` | `20` | 一次 ambient 回合最多带多少条给模型（其余仍入 history） |
| `ambient.dropOnLimit` | `false` | 超限时丢弃（旧行为）还是延后到窗口到期（默认，不丢） |
| `ambient.channels` | `true` | 频道全量消息是否也用 ambient |
| `rest.enabled` / `adminOpenIds` / `maxBacklog` | `true` / 空（任何人）/ 50 | `#rest`/`#resume`/`#休眠`/`#唤醒`；rest 期间只存不答并记 backlog |
| `commands.enabled` / `auto` / `arcadeDisabled` | `true` / `true` / `[]` | 命令识别；`auto` 保留兼容。`arcadeDisabled` 按模块 ID（`dive`/`vault`/`reef`/`sky`/`party`/`lantern`/`gazette`/`meet`/`pantry`/`roam`/`street`/`stage`/`train`）停用游乐场玩法，填 `all` 关闭整个游乐场，大小写不敏感；仅在 `commands.enabled=true`、非 `observe` 模式且非 ambient 消息时响应，模型工具 `qq_arcade` / `qq_arcade_image` 共用这些限制。详见 [ARCADE.md](ARCADE.md) 与 [DSH.md](DSH.md) |
| `markdown.enabled` | `true` | 模型最终文本若含明显 Markdown 语法则以 `msg_type=2` 发送；被拒自动纯文本同 seq 回退 |
| `stickers.enabled` / minCount / maxCount / maxBytes / maxAgeDays | true / 2 / 200 / 200MiB / 90 | 群友图片升级为群表情包（同图 ≥2 次或 ≥2 人）；总量在 Prune 生效 |
| `kaomoji.enabled` | `true` | 内嵌 9 组×12 个（FontVibe CC BY 4.0，见 `internal/media/data/THIRD_PARTY_NOTICES.md`） |
| `aigengtu.enabled` / `archiveRoot` | true / 空 | 本地归档根（`archive/data.json` 或 `data.json`）；空/缺文件时不可用但启动不失败 |
| `tts.enabled` / mode / apiKeyEnv / baseUrl / model / refAudioPath / stylePrompt / voiceDesign / voice / maxChars / timeoutMs（可被 `bots[].tts` 局部覆盖，解析见 `Config.BotTTS`） | false / clone / MIMO_API_KEY / `https://api.xiaomimimo.com/v1` / 按 mode / `~/qq_bot/data/voice_ref/lilith_ref.wav` / — / — / — / 800 / 120000 | clone/design/preset；`singing.enabled`/`defaultVoice` 可选；`MIMO_TTS_BASE_URL`/`MIMO_TTS_REF_AUDIO` 环境变量可覆盖；单聊仅申请了 silk，WAV 被拒时降级为 file |
| `bangumi.enabled` / db / mirrors / timeoutMs / imageCacheDays / tagSimilarity / commandCooldownMs | false / `<botRoot>/bangumi.db` / `https://bgmapi.anibt.net` / 35000 / 30 / 0.6 / 4000 | 只读 SQLite；查询全部带 `s.nsfw=0`；DB 缺失自动不可用；`#角色`/`#抽卡` 命令直答 |
| `dragon.enabled` / botId / pythonPath / scriptPath / packageSrc / dataDir / timeoutMs | false / — / python3 / — / — / — / 20000 | 外部 Python 包；只传最小 env；`scriptPath` 为空/外部包缺失时不可用；**启用时 `botId` 必填且必须匹配一个已配置 bot；仅该 bot 会获得 `qq_dragon_image` 工具与生成器（启动校验会拒绝空/不匹配配置）** |
| `search.baseUrl` / timeoutMs / maxResults / maxFetchChars | `http://127.0.0.1:8888` / 15000 / 5 / 12000 | SearXNG；`web_search`/`web_fetch`/`qq_find_images` 依赖它；SearXNG 为运维配置地址，不走模型 URL 的 SSRF 限制，网页抓取走 safefetch |
| `style.enabled` / lint / rewrite / maxRewrite / skipTools | true / true / false / — / true | 检测 45 条、16 类（AI 腔、鱼八股、二次元模板化等；详见 docs/design/STYLE-RESEARCH.md）。`lint`: 最终文本只做保守的句首套话白名单 sanitize；`rewrite` 默认关，开启后**仅当 `style.Check` 的 Level 为 `medium` 或 `high`** 才额外调用一次 LLM 改写（low 命中不触发，避免每条闲聊多一次延迟/成本与过度清洗）；`skipTools` 保留兼容。 |
| `persona.default` / maxChars | `lilith-persona` / 60000 | 每个 bot 的 SKILL 目录名 |
| `memory.enabled` / budgetChars / chatCardChars / userCardChars / autoUpdate / updateEveryTurns / updateRecentMessages / updateTimeoutMs / updateMaxTokens / updateReasoningEffort / updateModel / maxCards / searchLimit | true / 2500 / 1200 / 600 / true / 2 / 24 / 60000 / 4000 / low / 同 bot 模型 / 500 / 8 | 记忆卡注入预算、抽取频率与预算；`updateMaxTokens` 默认 4000（思考模式会占输出配额，1600 在长整合时可能返回空内容/截断 JSON，实测 4000 可完成一次 24 条窗口的 refresh） |
| `plugins.enabled` / dir / watchIntervalMs / callTimeoutMs / startTimeoutMs / maxRestarts | true / `<dataDir>/plugins` / 2500 / 30000 / 15000 / 3 | 外部 MCP stdio 插件；失败隔离、热加载、超时重启 |
| `tools.hotReloadMs` | 1500 | `tools.json` 变更检查间隔 |
| `gateway.apiBase` / `tokenURL` | `https://api.sgroup.qq.com` / `https://bots.qq.com/app/getAppAccessToken` | 可用 `https://api.bot.qq.com/...` 替代（已实测两者都可用） |
| `gateway.guildDM` / `guildAllMessages` / `guildLifecycle` / `interactions` | `false` ×4 | 分别追加 `1<<12`、`1<<9`、`1<<0`、`1<<26`（需要平台权限；无权限时网关会以 4013/4014 永久停止并记录） |
| `gateway.intents` | 0 | 非 0 时完全覆盖上述计算（仍 OR 上各开关位） |
| `gateway.reconnectMinMs` / `reconnectMaxMs` / `maxReconnectAttempts` | 1000 / 30000 / 0（不限） | 指数退避 + 抖动；永久 close code 不重试 |
| `gateway.tokenRefreshMarginSec` / `tokenTimeoutMs` / `sendTimeoutMs` | 60 / 20000 / 30000 | token 提前刷新、请求超时 |
| `gateway.userAgent` | `lilith-bot/1.0` | HTTP 头 |
| `gateway.websocket` | 空 | 仅测试用：直接连指定 WS URL（跳过 `/gateway`） |
| `admin.enabled` / listen / pprof / token / tokenEnv | true / `127.0.0.1:15420` / true / — / — | 当前端点无鉴权，务必只绑 loopback；`token` 字段预留 |
| `logging.level` / dir / file / maxBytes / maxBackups / console / consoleFormat / logContent / maxLineChars / queueSize / async | info / `<dataDir>/logs` / `lilith-bot.log` / 32MiB / 5 / true / json / false / 4000 / 8192 / true | 敏感键（secret/token/authorization/apiKey/...）总是脱敏；`content`/`text`/`message` 在 `logContent=false` 时不落日志；队列满丢弃并计入 `/metrics` 的 `lilith_log_dropped_total` |

## 角色卡刷新与 DSH 侧边栏配置（0.5.0+）

- `memory.autoUpdate` 只控制每 N 轮的自动抽取；DSH 控制台/CLI 的显式 `memory-refresh` 绕过它，但仍要求 `memory.enabled=true`。自动抽取继续用 `prompts/extract.md`；定时/手动刷新用 `prompts/refresh.md` 做“定期整合”（合并重复、纠正/移除过时信息、保留有效信息、按预算压缩）。两者共用写回校验，并用 `memory.db` 旁的 `.update.lock`（flock）串行化“读卡→LLM→写回”；这只覆盖 Updater，不等于人工/工具改卡的 CAS。
- `lilith-bot config validate -config <path>`：以与 `run` 相同的 defaults/path/env/Validate 流程校验候选配置，stdout 只输出 `config ok`，不打印配置值或密钥；DSH 控制台在替换正式 `config.json` 前调用它。
- `lilith-bot memory-refresh -config <path> -bot <id> -conv '<bot>|<kind>|<chat id>' [-limit N]`：从该 bot 现有 `state.db` 只读读取最近 N 条历史（`-limit 0` 使用 `memory.updateRecentMessages`；显式 N 必须在 4–1000），按自动抽取同样规则构造 job，然后同步执行一次整合。stdout 只输出单个 JSON：`{"status":"updated","bot":...,"conv":...,"messages":<有效历史条数>,"users":<去重发言人数>,"cards":<刷新后卡数>}`，或 `{"status":"skipped",...,"reason":"not_enough_recent_messages","messages":0}`。读历史/跳过不创建 `memory.db`；实际整合会打开并写 `memory.db`。没有用户消息或窗口不足 40 runes 会跳过。
- `lilith-bot memory-targets -config <path> [-bot <id>]`：列出所有已配置 bot（或指定 bot）的状态；`available=false` 表示无 `state.db`，不创建目录；`groups` 只含 `group`/`guild_channel`，按最近活跃排序，空为 `[]`。输出只有群 key/kind/title/messages/lastAt 与 bot id/name/enabled/available，不含 appId/secret/env/发送者 openid 列表。
- DSH 侧边栏控制台（仓库根 `dsh-lilith-console/`）用这些 CLI 实现“常规配置保存 → PM2 重启并核对 `/readyz` → 失败回滚”和“按已选群定时整合”。其 schedule 状态不在 `config.json` 内，而在 `$DSH_HOME/lilith-console/state.json`；详见 `dsh-lilith-console/README.md`。请保持 `admin.enabled=true` 且 `admin.listen` 是 loopback（默认 `127.0.0.1:15420`），否则控制台无法确认配置是否生效并会拒绝保存。

## 游乐场只读工具与 DSH 演练（0.7.0+）

- Go QQ 实际模型的 `qq_arcade` 只读查询菜单、帮助、街报、当前定向会话局面、菜谱与 `#末班车 试跑 [123]`。写入指令会被拒绝，`#末班车 试跑` 使用今日同图在内存模拟，不读取或改动实局。
- `qq_arcade_image` 只接受 `#街景`、`#鱼缸`、`#星图 [参数]`、`#像素岛 [参数]`，仅在玩家明确要看程序图时由模型调用，PNG 走当前 QQ 会话的被动发送，不修改游戏进度，也不降级为主动消息。
- 两个工具均只作用于当前 bot 与当前会话，受 `tools.json`、`commands.enabled`、`mode` 和 `commands.arcadeDisabled` 控制；`observe` 模式、关闭命令或 ambient 插话不可调用。`enabled` 白名单、`disabled` 黑名单按普通内置工具规则匹配。
- DSH 的 `qq_arcade` 插件只运行本地二进制固定子命令 `arcade-preview`，默认路径 `~/lilith-bot/lilith-bot`，可用可信环境变量 `LILITH_BOT_BIN` 指向绝对可执行路径。相对路径被忽略，缺失或不可执行时工具不注册。
- `arcade-preview` 读取工作目录下的 `config.json`，仅采用 `commands.enabled` 与 `commands.arcadeDisabled`，以空存档执行只读白名单，输出单行 JSON 文本与可选 PNG。DSH 插件使用最小环境、无 shell，超时 5 秒、并发 2、stdout 上限 1.5 MiB。
- DSH 侧图片交给附件服务原生展示，附件不可用时退化为尺寸与字节数说明。完整权限边界、适用会话、自然语言示例与回退方式见 [DSH.md](DSH.md)。

## 每 bot 的 `tools.json`

位置 `<dataDir>/bots/<id>/tools.json`，热加载（间隔 `tools.hotReloadMs`）：

```json
{ "enabled": ["qq_*", "memory_*", "view_image", "web_*"], "disabled": ["qq_kaomoji"] }
```

- `disabled` 永远优先；`enabled` 非空即“只允许这些模式”（支持结尾 `*` 通配）。旧格式 `{"disabled":[...]}` 兼容。
- `enabled` 为空/缺省时：内置工具默认开，**外部 `mcp.*` 工具默认关**（需要在 `enabled` 中显式列出，例如 `"mcp.example-clock.*"` 或 `"*"`）。
- `bots[].tools` 可作为 config 级允许名单（在 `tools.json` 无 `enabled` 时生效）。
- 工具永远只作用于当前 bot + 当前会话；模型不能通过参数指定其它 bot/群/用户。
- 能力按 bot 与配置门控：没有对应扩展的 bot 不会在工具列表中看到 `qq_send_voice`（无 TTS）、`qq_dragon_image`（非 `dragon.botId`）、`qq_sticker`（无贴纸/归档）；`qq_arcade` 与 `qq_arcade_image` 在命令关闭或 `observe` 模式下隐藏。

## 运行时数据布局

```
<dataDir>/bots/<id>/
  LOCK                         # flock 单实例
  state.db (+ -wal/-shm)       # dedup inbox history chats outbox passive backlog kv
  memory.db (+ -wal/-shm)      # cards card_versions
  tools.json
  chats/<groups|users>/<chat>/history.jsonl, images/, CONTEXT.md ...
  stickers/index.json + <hash>.<ext>
  tmp/images/                  # 搜索/贴纸缓存
  tmp/dragon/
  bangumi.db（如配置指向它）
```
