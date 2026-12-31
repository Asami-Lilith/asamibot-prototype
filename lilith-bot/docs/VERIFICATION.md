# 验收记录（当前 v0.5.0）

日期：2026-12-31 · 环境：本地 macOS arm64（Go 1.27.5 于 /tmp/lilith-tools/go）；服务器 `<user>@<server-host>`
（Linux 6.6 x86_64，1.6 GiB 内存）。

> 说明：§1–§9 保留 v0.2.0 历史验收，§10 为 v0.4.0；当前最新版本（v0.5.0）结果见 §11。

## 1. 自动化测试

| 检查 | 结果 |
|---|---|
| `go vet ./...` | 通过（无输出） |
| `gofmt -l .` | 通过（无输出） |
| `go test ./... -count=1` | 全部包通过（168 个 Test 函数；见下） |
| `go test -race ./... -count=1` | 全部包通过（含 concurrent cache/external/runtime/media 等） |
| 交叉编译 `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build` | 通过；13 MB 静态 ELF |

各包 Test 函数数（共 168）：`agent` 7、`app` 1、`config` 3、`external` 24、`legacy` 1、`llm` 6、`logging` 2、
`media` 35（`-race -count=3` 通过）、`memory` 3、`outbound` 7、`qq` 46、`runtime` 6、`safefetch` 4、`store` 4、
`style` 15（28 条规则样本）、`tools` 4。无测试文件的小包：`cache`、`metrics`、`model`、
`ratelimit`、`search`（由使用方集成路径覆盖：runtime/agent 走真实 httptest 服务、store 用真实 SQLite）。

### 重点覆盖
- 旧审计 01（协议）：token 提前刷新/字符串 expires_in/HTTP200 业务码/单飞/Invalidate；四种会话 SendMessage 的
  URL、msg_type、被动 msg_seq、multipart；错误码分类（err_code 优先/HTTP200）；401 只重放一次；close code 分流；
  resume 使用“已处理 seq”；重复 s 不重放；op9 重新 IDENTIFY；zlib 帧；NormalizeInbound 的六类事件、bot 自身过滤、
  msg_idx 去重、@all、附件。→ `internal/qq/*_test.go`。
- 旧审计 02（运行时/工具）：入站去重（重复事件只产生一次历史+一次回合，且跨重启），同 msg_id 不同 msg_idx 放行；
  频道/单聊/群隔离；ambient 禁用不回复、启用时防抖并一次性带两条进模型（纯文本=沉默，不发送）；工具先发+最终文本
  去重；final=true 工具结束回合不再调用模型；steer 中断流并重试时模型请求含【回合进行中插入的新消息】；
  rest 期间只存不答，#resume 注入 backlog；记忆卡注入（只带当前发言人用户卡，不泄他人卡）；工具零越权 + 路径
  realpath/符号链接；每 bot tools.json 热加载；旧工具行为不存在越权参数（工具不再接受 botId/target）。→
  `internal/agent/loop_test.go`、`internal/runtime/runtime_test.go`、`internal/tools/tools_test.go`。
- 旧审计 03（媒体/扩展）：入站 SSRF 拒绝与允许测试（私有/保留地址、重定向到 localhost 复检、大小上限、
  内容类型）；图片重复同字节命名不覆盖；贴纸升级（count≥2 或 sender≥2）、总量/年龄清理；aigengtu 过滤/NaN/
  路径逃逸；kaomoji 9×12/排除；TTS 三种模式请求体与密钥脱敏；Bangumi fixture schema 全查询带 nsfw=0/命令解析/
  tag 归一/NSFW 错误；Dragon 假脚本最小环境/越界拒绝/超时；找图安全下载。→ `internal/media/*_test.go`。
- 旧审计 04（测试/部署）：部署脚本改为先 vet/test 后上传；新增 `doctor -live`；管理端点健康/指标/单实例锁；
  日志脱敏/截断/轮转/异步；配置 env 覆盖/默认值/校验；旧 workspace 幂等导入（2019 行实测见下）。
- 新能力：记忆卡（chat/user 版本、预算截断、跨会话隔离、软删除、抽取器拒绝非法 scope/未授权 user_id/跨会话删除、
  重复抽取 no-op、MCP initialize/list/call/错误）；外部 MCP 插件（分页工具、热加载/热删除/重载、超时/取消/
  崩溃重启、最大重启次数、同插件串行、env 最小化/敏感键过滤、Close 清理）；style 28 规则低误伤测试、
  sanitize 幂等、RewritePrompt 与参考文件一致。

## 2. 真实端点自检（服务器，2026-12-31 15:30 左右）

```
$ ./lilith-bot doctor -config config.json -live
qq token ok: lili
llm ok, reply: ok
searxng ok, results: 1
```
（检查不打印任何密钥。）

## 3. 切换与导入（已执行）

1. 备份旧配置：`/home/<user>/.dsh/qq/config.json.bak-<时间戳>`；把旧 `bots` 中 `lili.enabled=false`，`gm` 保持 true。
2. `pm2 restart dsh-qq --update-env`；旧日志：
   `config ... (mode=agent, bots=2)`、`bot lili disabled; skipping`、`runtime started, bots=1`、
   `gateway.ready bot=gm session=f0cc0215`。确认旧进程只连 gm。
3. `import-legacy -bot lili -legacy /home/<user>/dsh-qq/workspaces/lili`：
   ```json
   {"linesRead":2019,"imported":2019,"skippedDuplicate":0,"malformed":0,"chats":2,"images":159,"stickers":14}
   ```
   导入后：history=2019、chats=2、镜像 JSONL 276 + 1743 行一致、inbox=0。
4. `pm2 start deploy/ecosystem.config.cjs --update-env`；Go 版 Ready：
   ```
   lilith-bot online 21 MB RSS restarts 0
   qq gateway identifying ... intents=1107296256 (1<<25 | 1<<30)
   qq gateway ready ... session=ff66ec42...
   ```
   `/healthz` 与 `/readyz` 均 200；`inbox=0, history=2019, chat=2, last_seq=1, ready=true, log_dropped=0`。
   同时 `dsh-qq online ~341 MB`（仍服务 gm）。

## 4. 服务器 CLI 自检

- `memory-mcp`（stdio）：`initialize` 返回 `lilith-memory 1.0.0`，`tools/list` 返回 5 个 memory_* 工具；
  未给 `-conv` 且参数无 `conv_key` 的 `memory_list_cards` 返回预期错误 `conv_key is required`。
- `style-check`：输入“综上所述，这个问题很重要。希望对你有帮助。”识别 2 条 summary 规则（level low）。
- 数据文件：`tools.json` 从旧 lili 复制（disabled 为空）；`memory.db` 初始 0 卡（等待真实对话触发抽取）。

## 4.1 二次发布（同一天 15:37）

记忆卡工具的 `user_id` 来源修正：群/频道/单聊的当前发言消息现在在提示词里标注 `user_id=<openid>`，用户卡头部也标注
`user_id=...`，模型调用 `memory_update_card` 时可直接使用；相应快照测试已加入 `TestMemoryCardsInjectedInPrompt`。
重建二进制并 `pm2 stop/startOrRestart lilith-bot`（只重启 Go bot，不触碰 dsh-qq）；15:37:39 gateway ready
（session 99022c36-...）；`/healthz`、`/readyz` 200，`history=2019, inbox=0, ready=true`，lilith-bot 约 21 MB，dsh-qq 约 341 MB。

## 4.2 真实工具调用探测（Go 客户端，服务器，15:40 左右）

用与正式 bot 相同的 internal/llm 客户端、配置与请求头（UA opencode/1.0、x-opencode-session=stable）向真实 LLM 路由发起
一次带 `get_weather` 工具定义的请求：

```
LIVE_TOOL_OK finish=tool_calls tool_calls=1 names=[get_weather] args={"city": "北京"} content_chars=0 reasoning_chars=50 total_tokens=353
```

结论：生产路径的 tool calling、SSE 聚合、reasoning_content 与工具参数解析在真实 provider 上正常（不只是 fake 服务器）。

## 5. 尚待人工验收 / 已知限制

- **真实 QQ 消息往返**：切换后到本记录生成为止，网关 READY 但尚未观察到真实入站消息（群里当时无新消息）。
  自动化测试与网关 READY 已验证链路；首次真实 @ / 群聊消息应由使用者在群里各发一条确认实际回复效果。
- 频道 @ / 频道全量 / 频道私信：协议与出站实现已完成并在 fake 网关测试；**真实频道权限未实测**（默认只申请
  基础 intents `1<<25|1<<30`；`guildDM/guildAllMessages` 默认 off，需要平台权限）。
- DSH：为不影响仍服务 gm 的旧 dsh-qq，本次没有升级服务器 DSH（0.2.2-rc.5），也没有改 `profiles/qq`；
  本地 DeepSeek Harness 已是最新 0.4.0-rc.2。`memory-mcp` 供 DSH 通过 MCP stdio 配置使用（docs/DSH.md）。
- 记忆卡异步抽取会在真实对话每 2 个 user 回合后额外调用一次 LLM（默认 low effort）；如要省费用可在
  config.json 设 `memory.autoUpdate=false`（此时仅模型主动调用 memory_update_card 与 MCP 写入生效）。
- 群聊/单聊图片直传 5MiB 平台上限、频道不支持语音/卡片等限制已按规则处理并给出模型错误说明；未实现分片上传/
  语音转 silk。
- 旧 GM bot 未被迁移，仍由旧 dsh-qq 服务（其历史/人设/工具不变）。

## 6. v0.3.0 回归（GM 迁移 + DSH 0.4 升级）

- **Go**：`go vet ./...` 无输出；`gofmt -l .` 无输出；`go test -race ./... -count=1` 全部包通过，共 **172** 个 Test 函数（另新增 per-bot TTS 非法类型校验与嵌套指针深拷贝测试）。
  - 新增 `TestBotTTSOverride`：验证全局 tts 不被 per-bot override 污染（pointer 深拷贝），GM design/200/singing 与继承字段正确。
  - 新增 `TestPerBotTTSAndDragonGating`：双 bot 配置下 persona 映射（lili→lilith-persona、gm→zhao-yuxuan）；GM 有 design TTS 扩展而 LILI 无（全局 off）；`qq_send_voice` 仅 GM 可见；`qq_dragon_image` 仅 GM 可见。
  - 既有 memory/tools/runtime/outbound/media 回归继续通过。
- **dsh-qq（Node）**：`npm run check` 通过；`npm test` 146/146 通过；canonical `asamibot-prototype` 中 155 项（154 pass，1 skipped 平台相关）。新增 `test/agent/dsh-compat.test.mjs`（engines + sessionData 注入）与 agent-channel 的新 API 路径断言（非空 seed via `sessionData.create` + `agents.createFromData`；空历史 via `agents.create`）。
- **DSH 升级**：服务器 Node 24.24.0 + DSH 0.4.0-rc.2；`dsh --profile qq --dump-config` exit 0；启动 smoke 日志为预期 `no enabled QQ bot`（两个 QQ bot 在 DSH 侧已 disabled），无 invalid plugin / incompatible-version / AGENT_INVALID_OPTIONS；PM2 `dsh-qq online`（268 MB，解释器新 Node），15419 监听。
- **GM 迁移**：`import-legacy` 输出 296 行 / 2 会话 / 6 图；配置 `doctor -live` 输出两个 bot：
  - lili: `persona=lilith-persona skillFile=true`、`tts=mode=clone maxChars=800 available=true`、`bangumi db=true`、QQ token ok；
  - gm: `persona=zhao-yuxuan skillFile=true`、`tts=mode=design maxChars=200 available=true`、`dragon=designated script=true package=true`、`bangumi db=true`、QQ token ok；
  - `llm ok, reply: ok`、`searxng ok, results: 1`。
  切换后 `/healthz`：两个 bot 均 `ready:true, inbox:0`，go RSS 约 22 MB（两网关）；旧 dsh-qq（当时）已停。LILI 的真实群消息在 16:18–17:22 之间由 Go 成功处理（日志 runtime.turn：ambient、final_sent=true / 沉默），随后 GM 接入，当前共 2 个 bot 在线。
- **未在真实链路验证项**：DSH 0.4 下的 QQ 会话 seed 创建/回复（无第三个测试 bot；通过 Node 单测模拟 DSH 0.4 API 与宿主加载 smoke 验证）；GM 通过 QQ 消息触发的实时回合（人设/工具门控/配置已通过 doctor、单测与后端 probe；等待真实消息）。
- **后端口径补充**：GM 设计音色 TTS 与龙图生成器在服务器已完成实际调用（见 §7）。
- **DSH 回滚注意**：升级前备份在 `<user>/backups/`；存储域 v3 不向后兼容，回滚需恢复 `.dsh` + 旧插件 + 旧 Node/DSH。

## 7. 上线后后端实测（服务器，17:50 左右，不向 QQ 发送）

用临时 Go probe（已运行后删除）加载生产 `config.json` 并调用与 bot 相同的 media 服务：

```
TTS_OK bot=lili mode=clone maxChars=800 bytes=253484 contentType=audio/wav available=true
TTS_OK bot=gm mode=design maxChars=200 bytes=299564 contentType=audio/wav available=true
DRAGON_OK bot=gm bytes=23351 file=<generated>.png
```

- per-bot TTS：LILI 克隆参考音色、GM 设计音色均真实合成成功（MIMO API、WAV 有效）；200/800 字预算按 bot 生效。
- GM 龙图：通过 `dragon.botId=gm`、`scripts/dragon-gen.py`、外部 `qq_agent_extras` 包与 venv 真实生成了 PNG（写入 GM 的 `tmp/dragon/`）。LILI 因不是 `dragon.botId` 不会获得该工具。
- LILI 真实群消息：02:18–17:22 日志中处理了多条 ambient 消息（最终回复/主动沉默均有，final_sent 正确），证明 Go 网关→去重→会话→LLM→工具→QQ 出站链路已实际工作。

## 8. 公开仓库推送与干净克隆验收

- 仓库：`https://github.com/Asami-Lilith/asamibot-prototype`（public，`main`）。所有提交作者：`Asami-Lilith <asami_lilith@outlook.com>`。
- **人设不进 Git 历史**：推送前用 `git filter-branch` 对全部历史移除旧 `skills/lilith-persona/SKILL.md`，清理 `refs/original`、reflog 并 `git gc --prune=now` 后以 `--force-with-lease` 推送；验证 `git rev-list --objects --all | grep -i 'skills/lilith-persona\|zhao-yuxuan'` 为空，`git log -S '浅見リリス' --all` 为空。当前 `git ls-files` 只含 `lilith-bot/skills/README.md`。人设正文只存在于本地工作区与服务器 `skills/`。
- 分类提交约 30 个：Go 核心按模块分别提交（config/logging、qq、store、outbound、llm、agent、runtime、tools、media、external、memory、style、legacy、app/CLI、docs、deploy），随后是 dsh-qq 插件 / 仓库卫生 / QA 修复的独立提交（详见 `git log`）。
- 敏感信息：推送候选与历史对象扫描无真实服务器 IP、用户名、appId、真实群 openid、私有密钥；公开文档与 `deploy/config.example.json` 使用占位符。
- **干净克隆验收**：从 GitHub clone 到临时目录（depth 1）后：只含 `lilith-bot/skills/README.md`；`go vet ./...`、`go test ./... -count=1` 全部 Go 包通过；根目录 `npm test` 154 pass / 1 skipped / 0 fail。
- 服务器最终状态（补记）：`lilith-bot online ~20 MB`（lili+gm 均 ready，inbox=0）；`dsh-qq online ~196–268 MB`（DSH 0.4.0-rc.2，Node 24.24.0，两 bot 在 DSH 配置中 disabled）；`searxng online ~39 MB`。

## 9. 部署脚本实测（`deploy/deploy.sh`）

- 初次实测发现脚本在本地 `go test` 前就导出了 `GOOS=linux GOARCH=amd64`，导致测试二进制在本机无法执行；已把交叉编译环境变量限制到 build 阶段（`fix(deploy): run local tests on the host platform before cross-compiling`）。
- 修复后在服务器端完整执行：本地 vet/test → linux/amd64 构建 → 上传 release → 远端原子替换二进制/scripts/plugins/docs/skills → `doctor -live`（两 bot persona/TTS/dragon/Bangumi + QQ token + LLM + SearXNG 全部 OK）→ `export LILITH_BOT_TARGET` + `cd $TARGET` → `pm2 startOrRestart` → `/readyz` 200（lili、gm 均 ready，inbox=0）。PM2 显示 `lilith-bot online ~21 MB`、`dsh-qq online ~196 MB`（DSH 0.4.0-rc.2）、`searxng online ~40 MB`；部署没有触碰远端 `config.json`/`data/` 与 DSH 网关配置。

## 10. v0.4.0 回归（去鱼味/二次元气息 + 辅助脚本迁 Python）

- 公开调研：[docs/design/STYLE-RESEARCH.md](design/STYLE-RESEARCH.md)（12 个去 AI 味公开来源 + 7 个二次元/轻小说实践 + 许可注意）。
- 人设私有升级（**不进 Git**）：`skills/lilith-persona/SKILL.md` 正文约 4.0k 汉字，新增 `references/anime-voice.md`、扩充 `references/anti-yubagu.md`；6 组原创示范，工具名与 system.md 一致。
- `internal/style`：规则 28→**45 条 / 16 类**；新增 5 个分类常量（staccato/single-cut/apology/translationese/anime-template）；`testdata/rewrite-prompt.md` 同步。`go test -race ./internal/style` 19 个 Test 全通过；每条规则有正例，新增低误伤/二次元正常台词测试。
- `internal/app/style.go`：LLM rewrite 只在 report.Level medium/high 触发；新增 `TestShouldRewriteOnlyOnMediumOrHigh`。
- 根仓库辅助脚本：Python 3.11+ 标准库迁 6 个 CLI（check/kaomoji-check/doctor/logs/bangumi-import/init-workspaces）；保留 JS：`validate-seed.mjs`、`session-dump.mjs`、`dev/echo.mjs`、DSH 插件入口 `index.js`/`src/**`、PM2 `ecosystem.config.cjs`；旧 `.mjs` 兼容入口保留 logs/bangumi-import/init-workspaces。
- 回归结果（本地）：Go `gofmt -l` 空、`go vet ./...` 通过、`go test ./...` 与 `go test -race ./...` 全通过（**177 个 Test 函数**）；根 Node `npm run check` 通过、`npm test` **157 项（156 pass / 1 个既有平台跳过）**；Python unittest **16 项通过**；`python3 -B -m unittest discover -s test/scripts` 通过。
- 服务器 Python 3.11.6 验证：新 `scripts/`、`test/scripts/`、`package.json` 同步到 `~/dsh-qq` 后，`python3 -B -m unittest discover -s test/scripts` 16 项通过；`node --test test/scripts/cli.test.mjs` 5 项通过；`python3 scripts/check.py`、`scripts/kaomoji_check.py`、`scripts/doctor.py`（无启用 bot 的预期输出）通过。顺带发现服务器 `src/` 有 423 个 macOS AppleDouble 文件 `._*` 干扰语法检查，已清理并在 `check.py` 中排除 `._*.js`（附测试）。
- 服务器 Go 部署（`deploy/deploy.sh` 真实执行）：本地全量测试/vet→交叉编译→上传→远端 `doctor -live` 两 bot persona/TTS/dragon/Bangumi/QQ token/LLM/SearXNG 全部 OK→PM2 重启→`/readyz` 200（lili 2047 条/ gm 296 条历史，inbox=0）。服务器 `./lilith-bot style-check` 用新规则示例输出 medium（self-marker/comparative-emotion 命中）；`skills/lilith-persona/SKILL.md`（15946 字节）与新增 `references/anime-voice.md` 已只上传到服务器；私有人设未进入 Git。`lilith-bot` 约 21.6 MB、DSH `dsh-qq` 约 198 MB、searxng 约 40 MB。

> 当前服务二进制版本：`0.5.0`（与 CHANGELOG 0.5.0 对齐；此前各版本的验收记录保留为历史）。

## 11. v0.5.0 回归（DSH 侧边栏控制台 + 角色卡定时整合）

### 本地自动化

- Go：`gofmt -l .` 空、`go vet ./...` 通过、`go test ./... -count=1` 与 `go test -race ./... -count=1` 全通过，当前 **192 个 Test 函数**。新增覆盖：`config validate`、`memory-refresh`（提示词/绕过 autoUpdate/JSON 失败零 stdout/limit 4–1000/conv 归属）、`memory-targets`（kind 过滤/空 groups `[]`/不创建缺失 DB/凭据不泄漏）、`BuildUpdateJob` 规则、`Refresh` 专用 `prompts/refresh.md` 与 `Process` 抽取提示词分离、跨进程 flock 的 ctx 等待/超时，以及上述路径的 CLI 集成测试。
- DSH 控制台：`node --check client.js`、`node --check index.js` 通过；`node --test test/*.test.js` **28 项全通过**（Host 21 + Client 静态契约 7）。覆盖凭据/基础设施字段隔离、TTS 继承/空值删除与隐藏字段保留、周期/时区/星期/DST 计算、保存 revision 冲突、校验失败不写 config 不重启、就绪失败回滚并二次重启、调度保存/补跑/逐群失败/手动刷新、HTTP Content-Type/错误码/路由，以及客户端字典完整性与主题 token。
- 根仓库：`npm run check` 通过（dsh-qq Python 语法检查 + 控制台 Host/Client 语法）；`npm test` **185 项（184 pass / 1 个既有平台跳过）**，其中自动包含控制台 28 项；`python3 -B -m unittest discover -s test/scripts` 16 项通过。

### 服务器真实部署与联调（DSH 0.4.0-rc.2 / Node 24.24.0）

- `deploy/deploy.sh` 从规范编译、本地 vet/test、交叉编译、上传、原子替换、`doctor -live`、PM2 重启至 `/readyz` 全部通过；服务输出 `lilith-bot 0.5.0`，lili/gm 均 ready、inbox=0。部署保留了服务器 `config.json`、`data/` 与私有 `skills/`。
- 控制台 bundle 复制为独立包后通过 `dsh plugin --profile qq add <dir>` 安装；profile 依赖记录为 `link:`，`dsh.profile.bundles` 自动追加 `@local/dsh-lilith-console`。DSH 刷新后 boot payload 列出该客户端模块，合并 client bundle 路由实际返回 200 且含插件代码。
- `GET /api/lilith-console/state` 200：health 版本 0.5.0，lili/gm ready；state 有 64 个全局可编辑字段、2 个 bot、2 个已安装人设、4 个群目标（lili 2 / gm 2）、schedule 默认关闭；与真实 config 对照确认 appId/secretEnv/API key 等未出现在 state（由 Host 单测与真实只读夹具共同覆盖）。
- 通过 DSH 的真实 `POST /api/lilith-console/config` 保存一次配置：候选先由 Go `config validate` 接受，`config.json` 从 revision `cba390a02ddf6138` → `40e8d5ef220f3766`，`config.json.console-backup`（0600）保留旧内容；PM2 重启后 `/readyz` HTTP 200，lili/gm 仍 ready，服务日志 21:00 后无 WARN/ERROR。
- 发现并处理真实问题：`memory.updateMaxTokens=1600` 时，24 条窗口的真实 `memory-refresh` 返回空内容，CLI 报 `unexpected end of JSON input`（与历史 `memory.update.failed` 同类）；临时配置改为 4000 后成功（24 条/2 用户/3 卡）。因此把代码默认值与示例/DSH 表单默认值改为 4000，再通过控制台 API 将线上值 1600 → 4000，并同步生效。
- 真实定时触发：用 API 保存“单群、24 条窗口、3 分钟后”的临时日程（schedule revision 2，`nextRunAt 2026-12-31T13:24:00Z`）。DSH Host 在 21:24 自动触发一次，`lastRun.trigger=scheduled`、`ok=true`，逐群 `updated`（messages=24, users=2, cards=3），`nextRunAt` 自动推进到次日同一槽位；随后改为最终日程。
- 最终日程（revision 3）：启用、每日 `04:00`、周一至周日、`Asia/Shanghai`、lookback 80、4 个群；`nextRunAt 2026-12-31T20:00:00Z`（即 2027-01-01 04:00 CST）。随即通过 API 发起真实手动刷新：4 个群全部 `updated`，分别处理 80 条消息（users 2/2/2/1，cards 3/2/1/1），耗时约 11.0/14.2/8.3/6.6 秒；`nextRunAt` 未被手动运行改动，`running=null`，health 仍 ok。
- 运行后只读检查：lili `memory.db` 有 5 张 live 卡/19 条版本，gm 2 张 live 卡；`memory.db` 旁 `.update.lock` 权限 0600。PM2：lilith-bot 约 21 MB、dsh-qq 约 206 MB、searxng 约 41 MB；`/readyz` 返回 0.5.0，lili 2104 条/gm 296 条历史，inbox=0。DSH err.log 21:00 后 0 条新错误。

### 未验证与边界

- **真实浏览器视觉/交互未验收**：本机 CUA 对 Chrome 的授权请求等待超时，无法读取/截图页面；遵循 DSH 验证规范没有伪造预览或用替代渲染器冒充视觉验收。已确认的是：DSH boot payload 列出客户端、合并 bundle 实际可下载、Host API 有真实请求成功、Client 语法与 28 项契约测试通过。需要人在已连接的 DSH 页面刷新一次后确认侧边栏“莉莉丝控制台”的浅/深色外观、键盘交互与表单行为。
- 角色卡仍是 `internal/memory` 的整卡（content + 版本历史）模型；本版接入“定期整合”提示词、独立刷新入口、跨进程串行锁与持久化 schedule/一次补跑，没有实现 `CARD-SCHEDULING.md` 中列出的 facts 层、抽取/刷新双游标、expected-version CAS、按 run 回滚等后续项。
- 控制台只编辑白名单内的日常配置；凭据、bot 增删、网关/管理端口/路径、日志落点、外部 MCP 配置仍由 `config.json` 运维管理。
