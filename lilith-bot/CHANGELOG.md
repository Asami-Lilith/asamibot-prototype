# CHANGELOG

## 0.2.0 — 2026-12-31

首个 Go 重构版（与旧 dsh-qq Node 插件并行存在的独立服务）。

### 架构
- 从 Node/DSH Host 插件改为独立 Go 服务：`cmd/lilith-bot` + `internal/*`；零 CGO 的
  `modernc.org/sqlite`、`gorilla/websocket` 等为仅有的非标准库直接依赖。
- 每 bot 一个 `state.db`（WAL）承载：dedup、持久 inbox、history、chats、outbox、passive、backlog、kv。
- `internal/app` 负责装配、生命周期、loopback 管理端点（`/healthz` `/readyz` `/metrics` `/debug/pprof/`）、
  维护任务、每 bot `flock` 单实例锁。
- `internal/legacy` + `import-legacy`：从旧 `workspaces/<bot>` 导入 history/images/stickers/tools.json，幂等。

### 修复与增强（对照 docs/audit）
- 入站去重：`bot|msg:<msg_id>:<msg_idx>` 事务性写入 dedup+inbox；重复事件不再重复落库/触发回合；
  resume 只在事件持久化成功后推进；崩溃后未 ack 的 inbox 重放；已 terminal 的回合不重跑。
- 插入而非等待：运行中的回合通过 `Steer` 取走新消息并写入下一步上下文（流式中断重试，最多 3 次），
  无需等上一回合结束；新发言人会追加其记忆卡。
- 工具先发 + 最终去重：`qq_send_message(final=false/true)`、图片/语音/卡片即时出站；最终文本与工具已发内容
  重复时抑制；同 turn+同内容出站有 outbox 幂等。
- 被动回复：SQLite 持久 `msg_id → msg_seq`；群 5 / C2C 4；成功才计幂等；4xx 明确失败回滚，
  408/429/5xx 与网络歧义保持 pending 并用同 seq 重试；过期/额度耗尽按配置降级主动消息；
  Markdown 被拒绝时用同一 `msg_id+msg_seq` 回退纯文本。
- 协议：token 提前刷新（singleflight/过期余量）、`err_code` 优先于 `code`、HTTP 200 业务错误、401 重放一次、
  429/5xx 分类；按 close code 分流重连（4001/4002/4010-4014/4914/4915 永久失败，4006/4007 清会话 IDENTIFY）；
  旧 socket 关闭不影响新连接；支持二进制 zlib 帧；心跳/ACK。
- 频道：新增 `AT_MESSAGE_CREATE` / 全量 `MESSAGE_CREATE` / `DIRECT_MESSAGE_CREATE` 入站与
  `/channels/{id}/messages`、`/users/@me/dms` + `/dms/{guild_id}/messages` 出站；频道文本/Markdown/图片/multipart。
- 协议修正：二进制直传遵守 5MiB 上限并传 `file_name`；素材上传 ≤10MiB；C2C 4 次限制；
  主动消息/频控按平台 error 分类与配置降级。
- 工具零越权：工具不再接受 `botId/target` 等目标覆盖；只用当前会话；本地路径经 realpath 限定在本 bot 根
  （+ 只读表情包归档根），阻断符号链接逃逸；入站/出站 URL 统一 safefetch（DNS 固定 IP 连接、保留地址覆盖、
  每跳重定向复检、流式大小上限、Content-Type 限制）。
- 人设：`skills/lilith-persona` 重写为正向行为锚点 + 少量好例子，删除百科式倾倒/三拍子模板/口癖清单/机械映射，
  统一“短回复可自然配表情包”等与工具规则的冲突；`internal/style` 提供 28 条检测规则、低误伤 sanitize、
  可选 LLM 改写 prompt；默认只 sanitize 不调用改写。
- 记忆卡：新增 chat/user 卡、稳定 ID、版本历史、prompt 注入（预算截断）、工具（search/list/get/update/delete）、
  回合结束异步抽取（JSON 输出、服务端作用域/允许用户校验）、MCP stdio 服务（`memory-mcp`）。
- 日志：slog JSON、异步有界队列+丢弃计数、大小轮转、敏感键脱敏、字段截断、聊天内容默认不落日志；`/metrics`。
- 性能：每会话独立 goroutine、SQLite 单写连接、令牌 singleflight、HTTP 连接复用、
  入站图片流式封顶、LLM 流式聚合与 prefix cache 友好（固定 system/persona/tool 顺序）。
- 部署：`deploy/ecosystem.config.cjs`、`deploy/deploy.sh`（先 vet/test/build 再上传、doctor -live、PM2 启动）、
  示例配置；不覆盖远端 `config.json`/`data/`。

### 已知边界
- 全量频道消息（`GUILD_MESSAGES 1<<9`）、频道私信（`1<<12`）、交互（`1<<26`）需要平台权限；
  默认 intents 只含基础 `1<<25|1<<30`。
- 权限/审核/表态/论坛/音频等非消息事件未实现业务；安全忽略并去重。
- 私有频道 API 的 embed/ark 发送、>5MiB 二进制改 URL/分片上传、素材配额管理、语音 silk 转码未实现；
  超 5MiB 的群/单聊图片直接返回错误而不是转码。
- Dragon 需要外部 `qq_agent_extras.dragonfly` 包与数据（保持外部进程桥接）；示例配置默认关闭。
- DSH 只作为可选 LLM/工具接入方：`memory-mcp` 可以被 DSH 以 MCP stdio 使用；旧 dsh-qq 仍可为其他 bot
  （例如 gm）服务，直到单独迁移。

## 0.3.0 — 2026-12-31（GM 迁移 + DSH 升级）

### 多 bot 与 GM
- `bots[]` 新增 per-bot `tts` 覆盖解析（`Config.BotTTS`，对指针字段做深拷贝避免互相污染）；GM 用 design 音色（`mimo-v2.5-tts-voicedesign`、`voiceDesign=二十岁出头的男性…`、`maxChars=200`、`singing` 默认冰糖），LILI 保持 clone 音色（`lilith_ref.wav`、800 字）。
- 工具按 bot 能力门控：`qq_send_voice` 仅对拥有 TTS 扩展的 bot 提供；`qq_dragon_image` 仅对 `dragon.botId` 指定的 bot 提供（配置 `botId=gm`），生成脚本独立部署到 `<target>/scripts/dragon-gen.py`。
- GM 人设 `skills/zhao-yuxuan/SKILL.md`：从旧多文件 skill（SKILL/personality/interaction/memory/conflicts）合并为单文件可移植 prompt（约 4.1k 中文字符），移除旧 DSH 工具、真实聊天原文/verbatim/QQ 号/学校地址等隐私；改为 Go 工具规则与 5 组重写示范。
- 导入 GM 旧数据：296 条历史 / 2 个会话 / 6 张图片；LILI 已有 2033 条（含切换后的真实消息），`inbox=0`。
- `doctor` 增强：逐 bot 打印 persona 文件、TTS 模式/maxChars/available、dragon 指定/脚本/包存在、Bangumi DB；`-live` 仍验证 QQ token、LLM、SearXNG。

### DSH 0.4 升级
- 服务器 Node 24.18.0 → 24.24.0（nvm；旧版本保留），全局 DSH → 0.4.0-rc.2；profile qq 用新 Node 刷新依赖并启动验证；PM2 的 dsh-qq 以新 Node 运行 DSH 0.4 Web 宿主（端口 15419）。
- 插件兼容修复（dsh-qq）：`engines.node=^24.22.3 || >=26.13.1`、`engines.dsh=^0.4.0-rc.2`；`inject` 增加 `sessionData`；非空历史 seed 改用 `sessionData.create` + `agents.createFromData`（空历史走 `agents.create`），避免新版 `AGENT_INVALID_OPTIONS`。
- 新增兼容单测（seed 路径使用 `createFromData`、空历史走 `create`、manifest engines/inject 断言），插件测试 146 项通过（canonical 仓库 155 项，其中 1 项跳过为平台条件）。
- 当前两个 QQ bot 均由 Go 承载，DSH 侧 config 的 lili/gm 均为 `enabled:false`；DSH 升级前已备份 `~/.dsh` 与 dsh-qq 源码。

### 修正与其他
- 记忆卡提示词在入站消息与用户卡头标注 `user_id=<openid>`，让 `memory_update_card(scope=user)` 有明确来源；新增快照断言。
- 公开仓库准备：persona 文件（`skills/**` 除 README）与内部审计 `docs/audit/` 不提交 GitHub；文档/示例配置去除真实服务器 IP、用户名、appId；部署配置改用环境变量/相对路径。
- 回归：Go 170 个 Test（全量 `-race` 通过），dsh-qq 146 项；实测 LILI 在切换后处理了多条真实群消息（ambient，成功回复）；服务器 probe 实测 per-bot TTS（lili clone 253 KB WAV、gm design 300 KB WAV）与 GM 龙图生成（23 KB PNG）均成功。
- 回归修复：`TestRuntimeSteerInsertsDuringActiveTurn` 在 `-race` 下偶发读到出站历史尚未落库的竞态改为等待（非产品缺陷）；`-race -count=10` 通过。

## 0.4.0 — 2026-12-31（去鱼味 + 二次元气息 + 辅助脚本迁 Python）

### 风格与去鱼味
- 公开调研报告 [docs/design/STYLE-RESEARCH.md](docs/design/STYLE-RESEARCH.md)：整理 12 个公开去 AI 味/鱼八股来源与 7 个二次元/轻小说角色实践，区分可当诊断词表与不可当常驻禁令的用法，并记录许可/归属注意。
- `internal/style`：规则 28 → **45 条 / 16 类**。新增/强化 staccato、single-cut（仅整行 low）、apology.officialese/apology.formula、translationese、anime-cliche/anime-catch（仅 low，保留角色正常动作/口癖）、meta-tool/meta-draft、summary.thesis/narrator、self-comment、comparative-emotion 主语收窄（声音/身体）与 bare-low、self-marker 变体等；不硬禁“稳/很平/我不拦/不催”等短词；不扩 Sanitize 白名单；RewritePrompt 增强并明确 anime-template 只降密度保留本色。
- `internal/app/style.go`：`style.rewrite` 仅在 Level=medium/high 时触发 LLM 改写，low-only 命中不再触发（默认 rewrite 仍关）；新增 `TestShouldRewriteOnlyOnMediumOrHigh`。
- 人设（私有，仅本地/服务器，不进 Git）：`skills/lilith-persona/SKILL.md` 去鱼味 + 二次元轻小说气息重写（约 4.0k 汉字），`references/anti-yubagu.md` 扩充，新建 `references/anime-voice.md`；保留敬语教师外壳/傲娇/严肃收壳，6 组原创高好感示范，强化事实围栏，移除常驻负面词表。

### 辅助 JS 脚本迁移（根目录 dsh-qq）
- Python 3.11+ 标准库迁移：`check.py`、`kaomoji_check.py`（+qqlib/kaomoji.py）、`doctor.py`（+qqlib/config.py）、`logs.py`、`bangumi_import.py`（zipfile/sqlite3，+qqlib/bangumi_tags.py）、`init_workspaces.py`（+qqlib/workspace.py、bot_agents_template.txt）；`scripts/qqlib/` 公共工具。
- 删除不再被引用的 `check.mjs`、`kaomoji-check.mjs`、`doctor.mjs`；`logs.mjs`、`bangumi-import.mjs`、`init-workspaces.mjs` 保留兼容转发器/必要 helper 导出；`validate-seed.mjs`、`session-dump.mjs`、`dev/echo.mjs` 保留 JS（DSH Session 校验、Node zstd、QQRuntime 强耦合）；DSH 插件入口 `index.js`/`src/**` 与 `deploy/ecosystem.config.cjs` 仍为 JS。
- `package.json` scripts 指向新 Python 入口；`npm test` 桥接运行 Python unittest（16 项）；新增 `scripts/README.md` 迁移对照/保留理由/兼容入口说明。根 README 同步更新运行前置与命令。

### 回归
- Go：177 个 Test 函数，`go test ./...`、`go test -race ./...`、`go vet ./...`、`gofmt` 通过。
- Node：`npm run check` 通过；`npm test` 157 项（156 pass、1 个平台跳过）；Python CLI unittest 16 项通过。
- 服务器验证（Python 3.11.6 + Node 24.24.0 + DSH 0.4.0-rc.2）：16 项 Python CLI 测试、5 项 CLI Node 测试通过；`check.py` 排除 macOS `._*` 资源叉后通过。`deploy/deploy.sh` 实测部署新二进制与私有 persona，`doctor -live` 全部 OK，`/readyz` 200；服务器 `style-check` 命中新规则。人设只上传服务器、不进 Git（`_SKILL.md` 等 AppleDouble 清理后仅剩正式文件）。
