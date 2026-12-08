# 配置

## 最简：两个环境变量

把下面两行写进 `$DSH_HOME/.env`（默认 `~/.dsh/.env`），重启 DSH 即可：

```bash
QQ_BOT_APP_ID=你的机器人AppID
QQ_BOT_SECRET=你的机器人AppSecret
```

插件默认以 `agent` 模式运行，自动创建：

```
$DSH_HOME/qq/workspaces/<botId>/     # 每个 bot 一个 DSH 工作区
$DSH_HOME/qq/state/                  # chats.json、命令面板等状态
```

不需要 `config.json`。`QQ_BOT_SECRET` 只存在于 `.env` 或进程环境，插件不会把它写进工作区、
历史或日志。改完后可以跑 `npm run doctor` 检查配置并请求一次 QQ token（只显示 appId 掩码）。

## 常用环境变量

| 变量 | 默认 | 说明 |
|---|---|---|
| `QQ_BOT_APP_ID` | 必填 | QQ 开放平台机器人 AppID；也接受 `DSH_QQ_APP_ID` / `QQ_APP_ID` |
| `QQ_BOT_SECRET` | 必填 | AppSecret；也接受 `DSH_QQ_APP_SECRET` / `QQ_APP_SECRET` |
| `QQ_BOT_ID` | `qq` | 工作区目录名和工具参数里的 botId |
| `QQ_BOT_NAME` | `QQ Bot` | 写进工作区 `AGENTS.md` 的显示名 |
| `DSH_QQ_MODE` | `agent` | `agent` / `echo` / `observe` |
| `DSH_QQ_CONFIG` | `$DSH_HOME/qq/config.json` | 可选 JSON 配置路径 |
| `DSH_QQ_ENV_FILE` | `$DSH_HOME/.env` | 插件启动时读取的 env 文件 |
| `DSH_QQ_WORKSPACE_ROOT` | `$DSH_HOME/qq/workspaces` | 工作区根目录 |
| `DSH_QQ_STATE_DIR` | `$DSH_HOME/qq/state` | 状态目录 |
| `DSH_QQ_PROVIDER` / `DSH_QQ_MODEL` | 空 | 覆盖 agent 模型路由；空表示用 DSH 默认 |
| `DSH_QQ_AIGENGTU_ARCHIVE` | 仓库同级的 `aigengtu_deepseek_archive` | 表情包归档根目录（含 `archive/data.json`） |
| `DSH_QQ_DEBUG` | 未设置 | 设置后输出 debug 日志 |

优先级：**进程环境 > `$DSH_HOME/.env` > JSON 配置 > 内置默认**。
JSON 文件里也可以给单个 bot 写 `"secretEnv": "QQ_BOT_SECRET"`，插件会从环境解析，不直接读明文。

## 可选 JSON 配置

只有多 bot、TTS、Bangumi、ambient 插话等高级功能才需要。复制
[`config.example.json`](../config.example.json) 到 `$DSH_HOME/qq/config.json`，
或设置 `DSH_QQ_CONFIG` 指向它。

多 bot 示例：

```json
{
  "mode": "agent",
  "bots": [
    { "id": "main", "name": "主机器人", "appId": "111111", "secretEnv": "MAIN_SECRET" },
    { "id": "helper", "name": "助手", "appId": "222222", "secretEnv": "HELPER_SECRET", "enabled": false }
  ]
}
```

规则：

- 文件里只有一个 bot 时，缺的 appId/secret 可以用 `QQ_BOT_APP_ID` / `QQ_BOT_SECRET` 补；
- 多个 bot 时每个都要有自己的 `secretEnv` 或明文 `secret`（不推荐明文）；
- `enabled: false` 的 bot 可以不填凭据；
- `bots[].id` 必须唯一，且会作为工作区目录名。

## 工作区

```
$DSH_HOME/qq/workspaces/<botId>/
├── .qq-workspace            # AGENTS.md 项目根标记
├── AGENTS.md                # bot 级系统提示词（可直接改）
├── tools.json               # 工作区级工具开关
├── groups/<group_openid>/   # 群消息 history.jsonl、CONTEXT.md、images/
├── users/<user_openid>/     # 私聊同类记录
└── tmp/images/              # 找图缓存（自动清理）
```

`AGENTS.md` 在第一次启动时生成，之后改文件即生效；`groups/` 随新群自动创建。
完整历史在 `history.jsonl`，会话压缩不会删它。

## 模型

```bash
# .env
DSH_QQ_PROVIDER=opencode-go
DSH_QQ_MODEL=deepseek-v4.1-flash
```

不设置则使用 DSH 当前默认模型。256K 上下文、自动压缩都由 DSH 负责；插件额外提供
`qq_search_history` 检索压缩前的完整历史。

## 可选功能

- **语音**：`tts.enabled: true` + `MIMO_API_KEY`（或 `apiKeyEnv` 指定的变量）+ 参考音频。
- **Bangumi**：`bangumi.enabled: true` + 预先构建的 `bangumi.db`；工具和 `#角色` 只在开启时注册。
- **颜文字**：`kaomoji.enabled: true`（默认开）时注册 `qq_kaomoji`；只把 9 个情绪组告诉模型，
  候选按组随机返回，工具不发送消息。单个工作区也可用 `tools.json` 单独关闭。
- **表情包归档**：`aigengtu.archiveRoot` 指向 aigengtu 归档根目录（含 `archive/data.json`），
  默认找仓库同级的 `aigengtu_deepseek_archive`；归档不存在时 `qq_sticker` 的 archive 源不可用，group 源仍可用。
- **龙图**：`dragon.enabled: true` + Python 环境；`dragon.botId` 指定唯一允许的工作区。
- **ambient**：`ambient.enabled: true` 后才对没 @ 的群消息做批处理判断。


## 日志

日志格式：

```
16:18:49.123 ℹ INFO  message.received  bot=qq kind=group chat=… text="…"
16:18:50.001 ▲ WARN  gateway.close  bot=qq code=4009
         ↳ reason=Session timed out
```

时间、级别符号、级别名、事件名、字段都在同一行；长文本按配置截断。

| 配置 | 默认 | 说明 |
|---|---|---|
| `logging.level` | `info` | `debug` / `info` / `warn` / `error`；也可用 `DSH_QQ_LOG_LEVEL` |
| `logging.maxLineChars` | `2000` | 单行上限，超出加 `…[clipped]` |
| `logging.maxDetailChars` | `160` | 字段值默认上限 |
| `logging.botLimits` | `{}` | 按 bot id 覆盖上限，如 `{"qq": 80}` |
| `logging.groupLimits` | `{}` | 按群/用户 openid 覆盖上限，如 `{"30D9431D…": 40}` |

```json
"logging": {
  "level": "info",
  "maxDetailChars": 160,
  "botLimits": { "qq": 80 },
  "groupLimits": { "30D9431D29862BBD03B4DE1178DF5A7B": 40 }
}
```

secret / token / password / apiKey 字段会被自动打码为 `***`。

查看日志：

```bash
npm run logs                 # 最近 200 行，带颜色和缩进
npm run logs -- --follow     # 持续跟踪
npm run logs -- --bot qq --level warn
npm run logs -- --event message.received --group 30D9431D --lines 50
pm2 logs dsh-qq --raw --lines 100 | node scripts/logs.mjs --stdin
```

## 安全

- `.env`、`config.json` 已在 `.gitignore` 中；
- `config.example.json` 只有占位符；
- 不要把 AppSecret 写进 JSON、README、issue 或截图；
- 泄露后到 QQ 开放平台重置 secret，再更新服务器 `.env`。
