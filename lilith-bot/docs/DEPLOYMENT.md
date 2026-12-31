# 部署与切换（lilith-bot Go + DSH 0.4）

目标主机：`<user>@<server-host>`，目录 `/home/<user>/lilith-bot/`。
**当前形态：LILI（莉莉丝）与 GM 两个 QQ bot 均由 Go 服务 `lilith-bot` 承载；旧 dsh-qq 插件已适配 DSH 0.4.0-rc.2 并保留在仓库，服务器 DSH 已升级到 0.4.0-rc.2（Node 24.24.0），其 QQ 配置里两个 bot 都设为 `enabled:false`，仅作为 DSH Web 宿主/可选插件存在。**

> 一个 QQ appId 同一时间只能有一个网关消费者。**不要在 DSH 侧重新启用 lili/gm**，除非先停掉 Go 服务里对应的 bot（或改配置停用）。

## 1. 本地构建与测试

```bash
cd lilith-bot
go vet ./...
go test ./... -count=1
go test -race ./... -count=1
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/lilith-bot-linux-amd64 ./cmd/lilith-bot
```

`deploy/deploy.sh` 依次做 vet/test/build、上传 release、远端 `doctor -live`、PM2 启动；它不写远端 `config.json`/`data/`，也不触碰 DSH 侧进程。运行前需设置：

```bash
SERVER=<user>@<server-host> TARGET=/home/<user>/lilith-bot \
PM2_HOME=/home/<user>/.pm2 NODE_BIN_DIR=/home/<user>/.nvm/versions/node/v24.24.0/bin \
GO=/path/to/go deploy/deploy.sh
```

**人设文件不进 Git 仓库**（`skills/**` 被忽略；只提交 `skills/README.md`）。部署时需要本地工作区存在 `skills/lilith-persona/`、`skills/zhao-yuxuan/`，由发布脚本/手工 `scp` 上传到服务器 `skills/`。从 GitHub clone 后需另行放置人设。

## 2. 服务器前置

```bash
ssh <user>@<server-host> '
  ls -la ~/.dsh/.env ~/dsh-qq/workspaces ~/aigengtu_deepseek_archive/archive/data.json \
        ~/bangumi/bangumi.db ~/qq_bot/data/voice_ref/lilith_ref.wav
  node -v; dsh --version
  PM2_HOME=$HOME/.pm2 pm2 list
  ss -ltn | grep -E "15419|15420" || true
'
```

配置里的 `envFile` 需要 `QQ_LILI_SECRET`、`QQ_GM_SECRET`、`OPENCODE_API_KEY`、`MIMO_API_KEY`、`BOT_OPENID` 等（**secret 只在 envFile，不写 JSON**）。
Go 的 `config.json` 不进仓库；用 `deploy/config.example.json` 按服务器路径生成。

## 3. 首次部署 / 迁移（两台 bot）

1. 建目录：`mkdir -p /home/<user>/lilith-bot/{skills,plugins,data,logs,scripts}`。
2. 上传二进制、`skills/`（**只上传服务器，不提交**）、`plugins/`、`scripts/dragon-gen.py`（从 `internal/media/data/dragon-gen.py`）与 `docs/`。
3. 写 `config.json`：`bots` 包含 `lili` 与 `gm`：
   - `lili`：`secretEnv=QQ_LILI_SECRET`，`persona` 缺省走 `persona.default=lilith-persona`；TTS 用全局 `tts`（clone、参考音频 `qq_bot/data/voice_ref/lilith_ref.wav`）。
   - `gm`：`secretEnv=QQ_GM_SECRET`、`persona="zhao-yuxuan"`、`openIdEnv="GM_OPENID"`（缺省为空也可，mention 判定用 `mentions.is_you`），并带 per-bot `tts` 覆盖：
     `{"enabled":true,"mode":"design","model":"mimo-v2.5-tts-voicedesign","apiKeyEnv":"MIMO_API_KEY","voiceDesign":"二十岁出头的男性，声音干净偏沉，语气随和","maxChars":200,"timeoutMs":120000,"singing":{"enabled":true,"defaultVoice":"冰糖"}}`。
   - `dragon`：`enabled=true, botId="gm", pythonPath=<gm venv python>, scriptPath=/home/<user>/lilith-bot/scripts/dragon-gen.py, packageSrc=<gm qq_agent_extras/src>, timeoutMs=20000`；registry 只会把 `qq_dragon_image` 给 `gm`。
   - `ambient`、`stickers`、`bangumi`、`tts` 全局、`images` 等沿用旧 dsh-qq 的配置值。
4. 导入旧数据（Go 未启动对应 bot 时；`import-legacy` 自己会检查该 bot 的 LOCK）：
   ```bash
   cd /home/<user>/lilith-bot
   ./lilith-bot import-legacy -config config.json -bot lili -legacy /home/<user>/dsh-qq/workspaces/lili
   ./lilith-bot import-legacy -config config.json -bot gm   -legacy /home/<user>/dsh-qq/workspaces/gm
   ```
   幂等；拷贝图片/贴纸/`tools.json`，按旧 `history.jsonl` 重建新镜像与 SQLite（LILI：2019 行/159 图/14 贴纸；GM：296 行/6 图）。
5. 校验：`./lilith-bot doctor -config config.json -live` 应列出两个 bot 的 persona 文件、per-bot TTS（lili=clone/800、gm=design/200）、GM 的 dragon 路径、Bangumi、QQ token、LLM、SearXNG 均 OK。
6. 旧 dsh-qq 侧：在 `~/.dsh/qq/config.json` 里把 lili/gm 的 `enabled` 置 `false`（先备份）；然后停掉旧的 dsh-qq 网关进程，避免同一 appId 双连接。服务器现状是旧 dsh-qq PM2 进程已由升级后的 DSH 0.4 PM2 进程接替（两 bot disabled）。
7. 启动 Go：
   ```bash
   cd /home/<user>/lilith-bot
   PM2_HOME=/home/<user>/.pm2 pm2 startOrRestart deploy/ecosystem.config.cjs --update-env
   ```
   `/healthz`、`/readyz` 应 200 且两个 bot `ready:true`；首次真实群消息/私聊由使用者各发一条确认。
8. 后续发布：`deploy/deploy.sh` 原子替换二进制与 docs、跑 `doctor -live`、`pm2 startOrRestart`；不动 `config.json`/`data/`，不动 DSH。

## 4. DSH 升级（已在此服务器完成）

升级依据：`lilith-bot/docs/design/DSH-UPGRADE.md`（DSH 0.2.2-rc.5 → 0.4.0-rc.2 的逐版本指南核对）。

- Node：服务器原有 24.18.0 低于 DSH 0.4 要求的 `^24.22.3 || >=26.13.1`。已通过 nvm 安装 **Node 24.24.0**，并把 nvm 默认别名指向它；原 24.18.0 保留可回退。PM2 的 DSH 进程解释器已指向 `~/.nvm/versions/node/v24.24.0/bin/node`。
- DSH：在新 Node 下 `npm install -g @deepseek-ai/dsh@0.4.0-rc.2`；`dsh --version` → `0.4.0-rc.2`（旧 Node 下仍保留 0.2.2-rc.5 全局包）。
- dsh-qq 插件：`package.json` 的 `engines` 更新为 `node: ^24.22.3 || >=26.13.1`、`dsh: ^0.4.0-rc.2`；`index.js` 注入 `sessionData`；`src/agent/channel.js` 把非空历史 seed 改为 `sessionData.create(...)` + `ctx.agents.createFromData(...)`（空历史仍用 `ctx.agents.create`）。旧接口 `agents.create({seed})` 在 DSH 0.4 会抛 `AGENT_INVALID_OPTIONS`。
- profile：`~/.dsh/profiles/qq` 在升级时保持 3 个 bundle（base/web-app/@local/dsh-qq）与 `link:/home/<user>/dsh-qq`；已用新 Node 环境执行 `dsh plugin --profile qq install` 刷新依赖（link 不变）；`dsh --profile qq --dump-config` 正常；启动 smoke 无 `invalid plugin`/`incompatible-version`/`AGENT_INVALID_OPTIONS`，只输出预期的 `no enabled QQ bot`（两 bot 已禁用）。v0.5.0 追加第 4 个 bundle `@local/dsh-lilith-console`，见 §6。
- PM2：旧 `dsh-qq` 进程（旧解释器）已删除并由 `deploy/ecosystem.config.cjs`（`DSH_QQ_NODE` 指新 Node）重建；当前 `dsh-qq online` 实为 **DSH 0.4.0-rc.2 Web 宿主**（端口 15419），无 QQ bot 网关连接。
- 备份（升级前）：`~/backups/dsh-home-before-040-<时间>.tgz`、`~/backups/dsh-qq-src-before-040-<时间>.tgz`。DSH 0.4 的 workspace 存储域 v3 **不向后兼容**：回滚 DSH 必须同时恢复 `~/.dsh` 备份、旧 dsh-qq 源码与旧 Node/旧 DSH；Go 服务不受影响。

### 测试插件兼容性

```bash
# Node 24.24.0；在仓库根目录（dsh-qq 插件所在目录）
npm run check
npm test          # 新 API 路径：sessionData.create + createFromData；空历史 create
# DSH 0.4 宿主 smoke（需确保 profile 的 QQ bot 都已禁用，避免抢网关）
PATH=~/.nvm/versions/node/v24.24.0/bin:$PATH DSH_HOME=~/.dsh \
  dsh --profile qq --port 15419 --host 127.0.0.1 --no-open
```

- DSH 侧两个 bot 禁用期间无法做真实 QQ 消息往返；插件 API 的正确性由 Node 单测（fake DSH 0.4 ctx）与宿主加载 smoke 覆盖。若要用 DSH 承载某个 bot：先停 Go 对应 bot，再把该 bot 在 `~/.dsh/qq/config.json` 里 `enabled:true`，重启 DSH；**同一 appId 不可双开**。

## 5. 回滚

Go 服务（不影响 DSH）：

```bash
cd /home/<user>/lilith-bot
PM2_HOME=/home/<user>/.pm2 pm2 stop lilith-bot
# 恢复上一份二进制 / config.json.bak-<时间>，或回退到上一次 release
PM2_HOME=/home/<user>/.pm2 pm2 startOrRestart deploy/ecosystem.config.cjs --update-env
```

回退旧 dsh-qq 承载 QQ（仅当恢复旧 DSH 环境时）：

```bash
# 停 Go；恢复 ~/.dsh（含 profile、config、sessions、storages、credentials）、
# 恢复 ~/backups/dsh-qq-src-before-040-*.tgz 到 ~/dsh-qq；
# 用旧 Node 24.18.0 + 旧 DSH 0.2.2-rc.5 重建旧 dsh-qq PM2（命令见备份）；恢复旧 config 并启用 bot。
```

（当前服务器上的 Go 两个 bot 与其 data/ 是独立事实源；回滚 DSH 不影响 Go。）

## 6. DSH 侧边栏控制台与定时角色卡刷新（v0.5.0）

- 先部署 Go 0.5.0：`deploy/deploy.sh` 会带上 `config validate`、`memory-refresh`、`memory-targets` 与新的 `prompts/refresh.md`。控制台依赖这些 CLI；`admin.enabled=true` 且 `admin.listen` 保持 loopback（默认 `127.0.0.1:15420`），保存配置后用它确认 `/readyz`。
- 把仓库根的 `dsh-lilith-console/` 复制到服务器（如 `~/dsh-lilith-console`），在 Node 24 路径下安装为当前 profile bundle：

```bash
export PATH="$HOME/.nvm/versions/node/v24.24.0/bin:$PATH" DSH_HOME="$HOME/.dsh"
dsh plugin --profile qq add "$HOME/dsh-lilith-console"
cat "$HOME/.dsh/profiles/qq/package.json"     # 依赖应为 link:，bundles 应包含 @local/dsh-lilith-console
```

- 安装前备份 `~/.dsh/profiles/qq`（本次为 `~/backups/qq-profile-before-lilith-console-*.tgz`）。DSH Web 进程读取到新 profile 后，新页面会出现侧边栏 **莉莉丝控制台**；如页面未刷新，刷新浏览器一次或重启 `dsh-qq` PM2 进程。
- 控制台 Host 默认按 `$HOME/lilith-bot`、其 `config.json`、`lilith-bot` 二进制和 PM2 app `lilith-bot` 工作；可用 [dsh-lilith-console/README.md](../../dsh-lilith-console/README.md) 中的 `LILITH_*`/`PM2_HOME` 环境变量覆盖。DSH Host 进程的 `HOME`/`PATH`/`PM2_HOME` 必须能执行 `pm2`，并允许读取配置与数据目录。
- 常规配置保存链路：候选 `config.json` → Go `config validate` → 原子替换（旧值写 `config.json.console-backup`，0600）→ `pm2 restart lilith-bot --update-env` → `/readyz` 核对；失败自动写回旧配置并重启。不要在生产设置 `LILITH_CONSOLE_RESTART=none`。
- 定时设置保存在 `$DSH_HOME/lilith-console/state.json`（0600）。默认关闭、未选群；保存时由界面选群（来自 `memory-targets`），可改时间/星期/时区/lookback。漏跑只补一次；同一 Host 同时只跑一轮；手动刷新不改下一槽位；DSH Host 停机期间不触发。
- v0.5.0 真实部署与验收记录见 [VERIFICATION.md](VERIFICATION.md) §11：线上已安装该 bundle，日程为每日 `04:00 Asia/Shanghai` 对已选的 4 个群生效，`memory.updateMaxTokens` 已同步为 4000。控制台回滚只需停用/移除 bundle 并恢复 profile 备份；Go 服务与 `state.json` 不受影响。
