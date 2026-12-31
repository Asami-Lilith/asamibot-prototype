# @local/dsh-lilith-console

DSH 0.4 侧边栏插件：给不想手动改文件的人管理 lilith-bot 的日常配置，并在 DSH 里定时刷新已选群的记忆卡（chat/user 角色卡）。它只做控制面；真正回消息、写配置和更新记忆卡的仍是 Go 服务 `lilith-bot`。

## 使用方式

安装为 DSH 当前 profile 的 bundle 后，左侧边栏会出现 **莉莉丝控制台**。页面分两个标签：

### 常规配置

按组展示当前 `config.json` 中可安全编辑的日常字段：模型与思考档、每个 bot 的启停/人设/模型覆盖/语音覆盖、群聊参与与上下文、记忆自动更新、文风、全局 TTS 与分段发送、扩展功能开关和日志级别。凭据、appId、secretEnv、路径、网关/管理端口/日志落点/MCP 路径等基础设施字段不放进表单，以免误改锁死运行环境。

点击“保存并应用”的流程：

1. 浏览器把完整草稿和读取时的 config revision 发给 DSH Host；Host 第二次校验 revision，避免覆盖外部同时做的编辑。
2. Host 按白名单生成候选配置，保留所有未暴露字段和原始文件名/权限，写到 `config.json` 同目录的临时文件。
3. 运行 `lilith-bot config validate -config <候选>`。校验失败不会碰正式配置。
4. 原子替换 `config.json`，把旧内容存为 `config.json.console-backup`（0600），然后 `pm2 restart lilith-bot --update-env`。
5. 轮询 lilith-bot 的 loopback `/readyz`。失败或超时会把旧配置写回、再重启一次，并返回 `apply_failed`；回滚也失败则返回 `apply_rollback_failed`，此时备份文件可用于人工恢复。

成功响应的 state 里包含 bot 当前 `/healthz` 版本、运行秒数和每个 bot 的 ready/history/inbox。保存会让 lilith-bot 短暂重启；会话历史、去重、记忆卡和角色卡都在 SQLite 中，不会因重启丢失。

### 角色卡定时更新

一个定时任务可勾选多个已配置的群（来自 `memory-targets`，包含群聊和频道），并设置：

- 是否启用；
- 本地时间 `HH:MM`、ISO 星期几（1=周一）和 IANA 时区；
- 每个群每次读取最近多少条消息（4–500，默认 80）；
- “立即刷新已选群”和最近一次运行逐群结果。

调度语义：

- 默认**关闭**，初始没有已选群。只有草稿中保存过的群才会被刷新。
- 每次保存（含改时间/星期/时区/启用）都把 `nextRunAt` 重新算为保存时刻之后的第一个匹配槽位，以 UTC ISO 存储，按所选 IANA 时区扫描本地分钟边界计算（因此能正确处理 DST 缺失/重复小时，不假设固定 UTC 偏移）。
- DSH Host 每 15 秒检查一次。到点后先把 `nextRunAt` 推进到下一个未来槽位并写入 `state.json`，再对每个已选群顺序调用 `lilith-bot memory-refresh`。DSH/机器停机期间漏掉的多次运行，在下次启动后**只补一次**；不会把漏掉的每个槽位都重放，也不会用“最近 N 条”伪装成完整增量。
- 同一个 Host 同时只允许一个刷新轮次。单群失败不会中止其余群；轮次结果会按群保存。手动刷新不移动 `nextRunAt`。
- 刷新使用 `internal/memory` 的“定期整合”提示词（`prompts/refresh.md`），与 bot 每 N 轮自动抽取的 `extract.md` 分开：定时任务做合并、去重、纠正/移除过时内容和预算内压缩，自动抽取仍负责记录新信息。刷新不受 `memory.autoUpdate` 开关限制，但必须 `memory.enabled=true`；自动抽取是否开启不影响它。
- 角色卡仍是当前实现的整卡模型：每个会话一张 chat 卡、每个 (会话, 用户) 一张 user 卡，整卡重写并保留版本历史。公开先例中更完整的 facts 层、抽取/刷新双游标、expected-version CAS 与按次回滚尚未实现，原因与可执行建议见 [CARD-SCHEDULING.md](../lilith-bot/docs/design/CARD-SCHEDULING.md)。

定时设置持久化在 `$DSH_HOME/lilith-console/state.json`（0600），包含群 target、`nextRunAt`、schedule revision 与最近运行摘要，不保存消息正文。**DSH Host 必须在运行**才能触发定时任务；Go 服务必须运行才可刷新。

## 前置与路径

- DSH `0.4.0-rc.2`（Web 宿主；`dsh.client` bundle）与 Node `^24.22.3 || >=26.13.1`。
- lilith-bot `>=0.5.0`，二进制须包含 `config validate`、`memory-targets`、`memory-refresh` 三个 CLI 子命令（见 [lilith-bot README](../lilith-bot/README.md)）。
- Host 能执行 `pm2`（含 PATH 和 `PM2_HOME`），能读写 lilith-bot 配置与数据目录所在文件系统，并能在与 Go 服务同一台主机上访问 `admin.listen` 的 loopback 地址。
- 路径/进程默认值：

| 环境变量 | 默认 |
|---|---|
| `LILITH_BOT_DIR` | `~/lilith-bot` |
| `LILITH_CONSOLE_BIN` | `<botDir>/lilith-bot` |
| `LILITH_CONSOLE_CONFIG` | `<botDir>/config.json` |
| `DSH_HOME` | `~/.dsh` |
| `LILITH_CONSOLE_STATE` | `$DSH_HOME/lilith-console/state.json` |
| `LILITH_CONSOLE_PM2_BIN` | `pm2` |
| `LILITH_CONSOLE_PM2_APP` | `lilith-bot` |
| `PM2_HOME` | `~/.pm2` |
| `LILITH_CONSOLE_TIMEZONE` | 系统 IANA 时区 |
| `LILITH_CONSOLE_TICK_MS` / `START_DELAY_MS` | 15000 / 1500 |
| `LILITH_CONSOLE_READY_TIMEOUT_MS` / `READY_INTERVAL_MS` | 30000 / 350 |
| `LILITH_CONSOLE_RESTART_TIMEOUT_MS` | 30000 |
| `LILITH_CONSOLE_COMMAND_TIMEOUT_MS` | 60000 |
| `LILITH_CONSOLE_REFRESH_TIMEOUT_MS` | 600000（每个群一次） |

开发时可设 `LILITH_CONSOLE_RESTART=none` 跳过重启和就绪校验，仅写作配置；这不会同步到运行中的服务，**不要在生产使用**。

## 安装

将包目录作为本地 bundle 安装进 DSH 的 `qq` profile，并在 Plugins 页确认 `Lilith console` 已启用：

```bash
export PATH="$HOME/.nvm/versions/node/v24.24.0/bin:$PATH"
export DSH_HOME="$HOME/.dsh"
dsh plugin --profile qq add "$HOME/dsh-lilith-console"
# 如 CLI 提示需要重启，或页面还没出现，重启 dsh-qq PM2 进程后再打开侧边栏。
```

保存配置所需的 `lilith-bot config validate` 也通过 `config.Load` 检查 `envFile` 中的凭据；DSH Host 进程的环境（`HOME`、`PATH`）和 `config.json` 的 `envFile` 必须能解析到实际密钥。`.env` 仍由运维管理，插件不会读取、展示或写入密钥值。管理端点若被关闭或配置成非 loopback 地址，草稿不能验证是否应用，Host 会拒绝并回滚；这是有意避免“保存成功但不知道是否生效”。

卸载/关闭插件会移除侧边栏页面、`/api/lilith-console` 路由和定时器；`state.json` 与 `config.json.console-backup` 保留。

## 安全

- HTTP 路由注册在 DSH WebServer 的 `/api/lilith-console` 前缀，默认 `auth: required`，继承 DSH 的会话 cookie/Host/Origin 策略。POST 要求 `application/json`；没有启用 CORS。
- state 只包含白名单字段、bot 名称/ID、群标题/会话 key（按群配置必须）与健康计数；不返回 appId、secret/env 值、文件路径或原始发送者 ID 列表。文件/子进程错误可能带服务器路径，但不会带密钥值。
- 子进程使用 `execFile` 参数数组，不经过 shell；目标群必须能在 `memory-targets` 找到，或已是旧配置中的组。
- 文件替换与状态写入使用同目录临时文件 + `rename`；备份与 `state.json` 为 0600。Host 不会读取/重写 DSH 的 profile patch，也不使用任意 shell 重启命令。

## 开发与测试

```bash
npm run check
npm test
```

测试覆盖字段白名单/凭据隔离、TTS 覆盖合并与隐藏字段保留、schedule 时区/星期/DST 计算、保存与冲突、校验失败不写配置、重启后 `/readyz` 失败的回滚、调度补跑与逐群失败、手动刷新与调度禁用时的运行。真实浏览器 UI、与正在运行的 Go/PM2/DSH 的联调属于部署验收，不在这些纯 Node 测试中伪造。
