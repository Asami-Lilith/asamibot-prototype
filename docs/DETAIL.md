# dsh-qq 详情

## 这个插件做什么

`dsh-qq` 把 QQ 官方机器人接进 DeepSeek Harness：

- 每个配置的机器人（appId + secret）建立一条 QQ OpenAPI WebSocket 网关连接；
- 接收群内 @ 消息、群内普通消息（可选 ambient）与私聊（C2C）消息；
- 把消息按「每 bot 一个工作区、每群一个子目录」落盘：`history.jsonl` + `CONTEXT.md`；
- `echo` 模式立即把收到的内容发回，用于验证 token、网关和发送链路；
- `agent` 模式为每个群/用户维护一个持久 DSH 会话：首次创建时用逐轮 seed 事件注入磁盘
  历史，会话只读、无审批，收到消息后把最终回复用被动消息发回；
- 提供 `qq_*` 工具：发消息、列会话、搜历史、发图/语音/卡片、找图、表情包、Bangumi。

## 配置

零配置只需要 `$DSH_HOME/.env`：

```bash
QQ_BOT_APP_ID=...
QQ_BOT_SECRET=...
```

可选 JSON 配置默认读 `$DSH_HOME/qq/config.json`，可用 `DSH_QQ_CONFIG` 或插件行的
`configPath` 覆盖。多 bot、TTS、Bangumi、ambient 等高级选项见
[CONFIG.md](CONFIG.md)。

密钥不写进配置文件：`secretEnv` 指定环境变量名，变量从 DSH 进程环境读取。
插件启动时也会读取 `$DSH_HOME/.env`（已有进程变量优先）。

## 工作区布局

```
<workspaceRoot>/<botId>/
├── AGENTS.md
├── tools.json
├── groups/<group_openid>/{CONTEXT.md,history.jsonl,images/}
└── users/<user_openid>/{CONTEXT.md,history.jsonl,images/}
```

初始化脚本 `scripts/init-workspaces.mjs` 是幂等的：只补缺，不删除、不覆盖；新群出现时
再跑一次即可。插件收到首批消息时也会自动补建对应目录。

## 系统提示词

- **工作区级**：每个 bot 工作区的 `AGENTS.md` 由 `dsh-agent-instructions` 自动加载，
  按会话 `cwd` 生效；bundle patch 把 `.qq-workspace` 加入
  `agent-instructions.projectRootMarkers`，把发现范围限制在 bot 工作区内。
- **agent 级（真正的 system prompt）**：插件通过 `agent.ctx.systemPrompt.section()`
  注册的段只作用于该会话，同名段遮蔽全局段；`complete: true` 可替换整个系统提示词。
  `systemPrompt.context()` 提供每步刷新的动态上下文。
- 当前实现用工作区级 `AGENTS.md` 承载 bot 人设；群级动态内容留给 agent 模式。

## 已知限制

- 被动回复窗口以 QQ 文档为准；一条收到的消息最多回 5 条（`msg_seq` 1–5）。
- 主动消息（没有 `msg_id`）受 QQ 平台条数限制，请优先被动回复。
- 群里没 @ 的消息默认不插话；需要时在配置里显式开启 `ambient.enabled`。
- 首次注入历史受 `history.injectMaxChars` 预算限制，超出预算的旧消息不进入会话，
  需要时用 `qq_search_history` 回查。
- 同一 appId 不能同时被两个网关重复消费：接入 DSH 前需要停掉其它 Bot 实例。
- QQ 表情包 / face 只有 `faceType`/`faceId`，没有图片字节，模型读不到内容。
- 龙图 / Bangumi / TTS 都是可选功能，未配置时对应工具不注册或不可用。
