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
| `commands.enabled` / `auto` | `true` / `true` | 命令识别；`auto` 保留兼容 |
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
| `memory.enabled` / budgetChars / chatCardChars / userCardChars / autoUpdate / updateEveryTurns / updateRecentMessages / updateTimeoutMs / updateMaxTokens / updateReasoningEffort / updateModel / maxCards / searchLimit | true / 2500 / 1200 / 600 / true / 2 / 24 / 60000 / 1600 / low / 同 bot 模型 / 500 / 8 | 记忆卡注入预算、抽取频率与预算 |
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

## 每 bot 的 `tools.json`

位置 `<dataDir>/bots/<id>/tools.json`，热加载（间隔 `tools.hotReloadMs`）：

```json
{ "enabled": ["qq_*", "memory_*", "view_image", "web_*"], "disabled": ["qq_kaomoji"] }
```

- `disabled` 永远优先；`enabled` 非空即“只允许这些模式”（支持结尾 `*` 通配）。旧格式 `{"disabled":[...]}` 兼容。
- `enabled` 为空/缺省时：内置工具默认开，**外部 `mcp.*` 工具默认关**（需要在 `enabled` 中显式列出，例如 `"mcp.example-clock.*"` 或 `"*"`）。
- `bots[].tools` 可作为 config 级允许名单（在 `tools.json` 无 `enabled` 时生效）。
- 工具永远只作用于当前 bot + 当前会话；模型不能通过参数指定其它 bot/群/用户。
- 能力按 bot 门控：没有对应扩展的 bot 不会在工具列表中看到 `qq_send_voice`（无 TTS）、`qq_dragon_image`（非 `dragon.botId`）、`qq_sticker`（无贴纸/归档）。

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
