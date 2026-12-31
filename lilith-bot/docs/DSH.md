# DSH 集成（可选）

lilith-bot 的主运行时是 Go 服务，**不依赖 DSH**。DSH 在这里有两个可选角色：

1. **LLM 对话工具**：Go 直接调用 OpenAI 兼容 chat 接口；DSH 若配置了同一模型，可把 DSH 当作对照/调试入口，
   但它不参与 QQ 管线的决策。
2. **工具调用接口**：DSH 侧 Agent 通过 MCP stdio 访问记忆卡（和未来以同样方式暴露的 Go 工具）。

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
`<botId>|<kind>|<chatId>`，例如 `lili|group|9DBA98822E64D4A1F3FA525A445529CE`。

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

## DSH 环境现状（2026-12-31 更新）

- 本地 DeepSeek Harness：0.4.0-rc.2（Electron ASAR 内）。
- 服务器：Node 从 24.18.0 升级到 **24.24.0**（nvm，默认别名已切换），全局 DSH 升级到 **0.4.0-rc.2**（旧 Node 24.18 下仍保留旧 0.2.2-rc.5 可回退）。profile `qq` 已用新 Node 刷新依赖并成功启动（端口 15419 Web，PM2 进程名仍为 `dsh-qq`），日志只有预期的 `no enabled QQ bot`。
- dsh-qq 插件已适配 DSH 0.4：`engines.dsh: ^0.4.0-rc.2`、`engines.node: ^24.22.3 || >=26.13.1`，注入 `sessionData`，历史 seed 走 `sessionData.create` + `agents.createFromData`（空历史走 `agents.create`）。详细升级对照见 `docs/design/DSH-UPGRADE.md`。
- **QQ 侧两个 bot（lili、gm）已全部由 Go 的 `lilith-bot` 承载**；`~/.dsh/qq/config.json` 中两者的 `enabled` 均为 `false`，避免与 Go 双网关。若要让 DSH 插件重新承载某个 bot，必须先停 Go 里对应 bot/网关，再启用 DSH 侧该 bot。
- DSH 0.4 的 workspace 存储域升到 v3，回滚 DSH 需要恢复 `~/.dsh` 备份和旧插件/旧 Node（见 docs/DEPLOYMENT.md）；Go 服务与它的 SQLite/数据目录不受影响。
- 记忆卡 MCP（`memory-mcp`）仍可由 DSH 通过 MCP stdio 使用；这是 DSH 与 Go 之间目前唯一推荐的在线集成方式（另有 QQ 插件作为 DSH 原生能力保留）。
