# DSH 集成（可选）

lilith-bot 的主运行时是 Go 服务，**不依赖 DSH**。DSH 在这里有两个可选角色：

1. **LLM 对话工具**：Go 直接调用 OpenAI 兼容 chat 接口；DSH 若配置了同一模型，可把 DSH 当作对照/调试入口，
   但它不参与 QQ 管线的决策。
2. **工具调用接口**：DSH 侧 Agent 通过 MCP stdio 访问记忆卡，并通过只读插件 `qq_arcade` 调用 Go 二进制的独立游乐场演练。

## 记忆卡 MCP

`lilith-bot memory-mcp -config <config.json> -bot <botId> [-conv <conv_key>]` 在 stdio 上实现 MCP
（2025-06-18，行分隔 JSON-RPC）：`initialize`、`tools/list`、`tools/call`、`ping`。工具：

| 工具 | 参数 | 作用 |
|---|---|---|
| `memory_search` | `keywords`、`limit?` | 本会话记忆卡关键词搜索（AND、大小写不敏感、作用域内） |
| `memory_list_cards` | — | 列出 chat + user 卡 |
| `memory_get_card` | `card_id` 或 `scope(+user_id)` | 读卡；只允许本会话 ID |
| `memory_update_card` | `scope`、`user_id?`、`title?`、`content`、`tags?`、`source_msg_ids?` | 整卡更新/创建，自动递增版本；超过单卡字符上限会截断 |
| `memory_delete_card` | `card_id` | 软删除，保留版本历史 |

**作用域**：`-conv` 非空时所有调用强制绑定该会话；即使没有 `-conv`，`card_id` 也必须在所给
`conv_key` 的 `chat:<conv_key>` 或 `user:<conv_key>:<user_id>` 前缀内。`conv_key` 形如
`<botId>|<kind>|<chatId>`，例如 `lili|group|<group_openid>`。

DSH 侧配置示例（按你安装版本的 MCP client 配置方式填写；不同版本的键名可能不同）：

```yaml
# 概念示例：stdio MCP server
name: lilith_memory
command: /home/<user>/lilith-bot/lilith-bot
args: ["memory-mcp", "-config", "/home/<user>/lilith-bot/config.json", "-bot", "lili"]
# 按需在 DSH 中限定只能访问某些会话；最严格的方式是为每个群固定一个 -conv。
```

注意：
- `memory-mcp` 的 stdout 只用于 MCP；它不获取 bot LOCK、不连接 QQ，因此可以与运行中的 Go bot 并存（SQLite WAL）。
- 两个写者（Go runtime 的工具/异步抽取、DSH 的 MCP）通过 SQLite 单语句/事务协调；整卡 Upsert 是带版本历史的替换，后写覆盖先写。
- Go runtime 的异步抽取器只信任 `job.AllowedUsers` 中的 user_id 并写回本会话；MCP 调用方需自行避免写入未经本人确认的敏感信息（见 SKILL 与 `internal/memory/prompts/extract.md`）。

## 只读游乐场工具（v0.8.0）

游乐场现在有三条明确分工的入口。

| 入口 | 运行位置 | 能力 | 数据范围 |
|---|---|---|---|
| `qq_arcade` | Go QQ 实际模型 | 只读查菜单、帮助、街报、当前局面、菜谱、`#末班车 试跑` 与雾港只读白名单 | 当前 bot 与当前定向会话的只读查询；试跑使用内存模拟 |
| `qq_arcade_image` | Go QQ 实际模型 | 把 `#街景`、`#鱼缸`、`#星图`、`#像素岛`、雾港身份卡与地图的 PNG 被动发到当前 QQ 会话 | 只出图，不改游戏进度 |
| `qq_arcade` | DSH Agent | 调本地 Go 二进制 `arcade-preview` 返回演练文本和可选图片附件 | 独立排练，不连接 QQ 群聊或真实存档 |

### Go QQ 实际模型

`qq_arcade` 和 `qq_arcade_image` 位于 Go 运行时 `internal/tools`，适用于当前机器人的群 @、单聊 C2C、频道 @ 与频道私信等定向会话。它们要求 `commands.enabled=true`、`mode` 非 `observe`、当前触发消息不是 ambient 插话，并在该 bot 的 `tools.json` 中允许对应工具。

`qq_arcade` 的参数只有 `query`，查询必须以 `#` 开头，最长 2048 字节，不能带换行或额外目标字段。菜单、帮助、街报、状态类查询读取当前会话已有存档；`#末班车 试跑 [123]` 按今日种子在内存模拟，不读取也不改动实局。雾港只允许 `#雾港` 无参数、`#雾港 档案|教学|地图|身份卡|回顾|帮助`，以及 `#继续`、`#身份卡`、`#雾港地图`；`#雾港 继续` 在正式聊天只读可用，但不在该模型工具白名单内。入港、启程、选路、扎营、返航、接力、修灯和设置等写指令会返回只读拒绝。发车、选路、下单、造街、开局等写指令同样只返回提示，由玩家在正式聊天中确认操作。

`qq_arcade_image` 仅在玩家明确想看程序图时使用。支持 `#街景`、`#鱼缸`、`#星图 [参数]`、`#像素岛 [参数]`，以及雾港的 `#身份卡`、`#雾港地图`、`#雾港 身份卡`、`#雾港 地图`。星图与像素岛参数可写短语、`随机`、`@8位世界码`、`夜雨`、`金昏`、`雪夜`、`配方1` 到 `配方6`。工具以被动消息把 PNG 发到当前 QQ 会话，`#街景` 与 `#鱼缸` 不能带参数，雾港身份卡和地图也无参数。发送失败会直接报错；被动通道不可用时不改走主动消息，模型改用简短文字说明，并让玩家稍后重试或直接发送对应 `#` 指令。

自然语言示例：

- 「先看今天街报，再告诉我哪些玩法开着」对应 `#街报`、`#游乐场`。
- 「把今日末班车按 123 的顺序试跑一下，别动实局」对应 `#末班车 试跑 123`。
- 「看看我们群末班车现在到哪一站」对应 `#末班车 状态`。
- 「冰箱只有番茄和鸡蛋，十分钟能做什么」对应 `#冰箱 番茄 鸡蛋 10分钟`。
- 「给我看看今天星图长什么样」对应 `qq_arcade_image` 的 `#星图`。
- 「看看雾港当前进度和下一步，但别替我选」对应 `qq_arcade` 的 `#雾港` 或 `#继续`。
- 「把雾港身份卡或共享地图发到群里」对应 `qq_arcade_image` 的 `#身份卡`、`#雾港地图`、`#雾港 身份卡` 或 `#雾港 地图`。

### DSH 只读插件

DSH 插件注册同名 `qq_arcade`，参数也只接受一个 `query` 字符串。插件调用固定子命令 `arcade-preview`，以 `shell: false` 启动进程，经 stdin 提交 `{"query":"#..."}`，从 stdout 读取单行 JSON 结果。进程工作目录为二进制所在目录，环境变量仅保留最小 `PATH`、`LANG`、`LC_ALL`；插件只读取该目录 `config.json` 的 `commands.enabled` 与 `commands.arcadeDisabled`，不加载 QQ 凭据。

二进制路径解析规则：

- 默认使用 `~/lilith-bot/lilith-bot`。
- 可通过可信环境变量 `LILITH_BOT_BIN` 指定可执行文件的绝对路径。
- 相对路径会被忽略并回退默认路径。路径缺失、不是文件或不可执行时，`qq_arcade` 不注册并记录警告。

DSH 插件适用于已加载本插件并允许 `qq_arcade` 的 DSH Agent 会话。工作区存在 bot 目录时，仍会检查对应 `tools.json` 是否禁用该工具；禁用后不会启动子进程。查询最长 2048 字节，仅接受 `#` 开头的普通玩家指令并拒绝控制字符。插件并发上限为 2，单次超时 5 秒，stdout 上限 1.5 MiB，PNG 上限 1 MiB。

DSH 入口始终是独立演练。`arcade-preview` 以空存档执行只读白名单，文本带「排练室」或「演练」标记，不包含真实群进度，也不写文件或发送 QQ 消息。雾港允许无参数、`继续`、`档案`、`教学`、`地图`、`身份卡`、`回顾`、`帮助` 与三个别名，`#雾港 入港`、`启程`、`1`、`2`、`设置` 等写入被拒绝。`#末班车 试跑 [123]` 使用今日同图模拟 1–10 步；`#末班车 发车`、`#造街 书店`、`#剧场 开拍` 等写操作返回只读拒绝。自然语言示例：

- 「在排练室里试跑一下今日末班车，顺序 123」对应 `#末班车 试跑 123`。
- 「模拟看看冰箱只有番茄鸡蛋能做什么」对应 `#冰箱 番茄 鸡蛋`。
- 「预览今天星图，注意这里不碰群存档」对应 `#星图`。
- 「在排练室教我雾港怎么入港和启程」对应 `#雾港 教学` 或 `#雾港 帮助`。
- 「看看演练里的雾港地图和身份卡」对应 `#雾港 地图`、`#雾港 身份卡`、`#身份卡` 或 `#雾港地图`。

### 图像附件与受限回退

DSH 的 `qq_arcade` 收到 PNG 后先交给 DSH 附件服务 `attachments.saveImage`。服务可用时，工具结果为原生图片块，只携带附件引用，不把 base64 塞回文本。附件服务不可用时，插件回退为文字说明，包含 PNG 尺寸与字节数，并提示在附件服务可用时重试，或把对应 `#` 指令交给正式机器人。该回退只影响 DSH 会话内展示，不发送 QQ 消息。

插件注册后若二进制消失、运行超时、退出异常、结果超出上限、JSON/PNG 校验失败或缺少 `arcade-preview` 子命令，会返回简短错误提示。模型据此说明演练暂不可用，建议稍后重试或由玩家在正式 QQ 会话发送原指令。

## DSH 环境现状（2027-01-01 更新）

- 本地 DeepSeek Harness：0.4.0-rc.2（Electron ASAR 内）。
- 服务器：Node 从 24.18.0 升级到 **24.24.0**（nvm，默认别名已切换），全局 DSH 升级到 **0.4.0-rc.2**（旧 Node 24.18 下仍保留旧 0.2.2-rc.5 可回退）。profile `qq` 已用新 Node 刷新依赖并成功启动（端口 15419 Web，PM2 进程名仍为 `dsh-qq`），日志只有预期的 `no enabled QQ bot`。
- dsh-qq 插件已适配 DSH 0.4：`engines.dsh: ^0.4.0-rc.2`、`engines.node: ^24.22.3 || >=26.13.1`，注入 `sessionData`，历史 seed 走 `sessionData.create` + `agents.createFromData`（空历史走 `agents.create`）。详细升级对照见 `docs/design/DSH-UPGRADE.md`。
- **QQ 侧两个 bot（lili、gm）已全部由 Go 的 `lilith-bot` 承载**；`~/.dsh/qq/config.json` 中两者的 `enabled` 均为 `false`，避免与 Go 双网关。若要让 DSH 插件重新承载某个 bot，必须先停 Go 里对应 bot/网关，再启用 DSH 侧该 bot。
- DSH 0.4 的 workspace 存储域升到 v3，回滚 DSH 需要恢复 `~/.dsh` 备份和旧插件/旧 Node（见 docs/DEPLOYMENT.md）；Go 服务与它的 SQLite/数据目录不受影响。
- 记忆卡 MCP（`memory-mcp`）仍可由 DSH 通过 MCP stdio 使用；这是 DSH 与 Go 之间目前唯一推荐的在线集成方式（另有 QQ 插件作为 DSH 原生能力保留）。
