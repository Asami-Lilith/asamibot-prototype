# 服务器部署（web profile + PM2）

目标：在 Linux 服务器上以普通用户常驻 DSH Host，加载 `dsh-qq` 插件，用 QQ 官方网关
收发消息；Web UI 只绑 `127.0.0.1`，不对外开放。

## 前置

- Node.js `^24.22.3 || >=26.13.1`（推荐 24.24.0），已安装 DSH `0.4.0-rc.2`（或让脚本装对应版本）
- 一台能出网、能连 QQ 网关的服务器
- QQ 开放平台机器人的 **AppID + AppSecret**
- 可选：PM2（常驻）、pnpm（DSH 插件安装依赖）

## 一次性安装

在插件 checkout 目录里：

```bash
bash deploy/setup-server.sh
```

脚本会：

1. 检查/安装 `dsh`（可用 `DSH_VERSION=0.4.0-rc.2` 固定版本）；
2. 建 `logs/ workspaces/ state/`；
3. 创建空的 `$DSH_HOME/.env`（权限 600），提醒你填 `QQ_BOT_APP_ID` / `QQ_BOT_SECRET`；
4. 建 `web` 模板的 `qq` profile；
5. 把当前目录作为本地 bundle 装进 profile；
6. 初始化 bot 工作区（`.env` 里已有 AppID 时才执行）；
7. 用 `deploy/ecosystem.config.cjs` 启动/重启 PM2 进程。

填好 `.env` 后跑一次 `npm run doctor` 验证，再重启：

```bash
pm2 restart dsh-qq --update-env
```

## 日常部署（服务器不使用 git）

脚本用 `tar` + `ssh`，目标必须显式指定：

```bash
DSH_QQ_SERVER=user@host \
DSH_QQ_TARGET=/path/to/dsh-qq \
DSH_QQ_NODE_BIN=/home/user/.nvm/versions/node/v24.24.0/bin \
npm run deploy
```

- `DSH_QQ_SERVER`：SSH 目标（必填）
- `DSH_QQ_TARGET`：服务器上的 checkout 路径（必填）
- `DSH_QQ_NODE_BIN`：可选；服务器非登录 shell 找不到 node 时填 nvm 的 bin 目录
- `--dry-run`：只打印会替换/保留哪些目录
- `--no-restart`：只上传并跑测试，不重启 PM2

部署会整体替换 `src test scripts docs deploy dev skills locale`，保留
`node_modules state workspaces logs config.json .env`；本地删掉的文件也会在服务器消失。

## 运行

```bash
pm2 start deploy/ecosystem.config.cjs
pm2 save
```

`ecosystem.config.cjs` 从环境变量取路径：

| 变量 | 默认 |
|---|---|
| `DSH_QQ_ROOT` | 执行 `pm2 start` 时的当前目录 |
| `DSH_HOME` | `$HOME/.dsh` |
| `DSH_QQ_NODE` | 加载配置的 node |
| `DSH_QQ_BIN` | 与 node 同目录的 `dsh` |
| `DSH_QQ_PROFILE` | `qq` |
| `DSH_QQ_PORT` | `15419` |

日志在 `<root>/logs/out.log` 与 `err.log`。

## 配置

零配置只需要 `.env`：

```bash
QQ_BOT_APP_ID=...
QQ_BOT_SECRET=...
```

多 bot、TTS、Bangumi、ambient 等高级选项见 [docs/CONFIG.md](../docs/CONFIG.md)。
配置默认在 `$DSH_HOME/qq/config.json`，不需要就完全不用创建。

## 表情包归档（可选）

`qq_sticker` 的 archive 源需要服务器上有一份本地 aigengtu 归档，默认路径是 checkout 同级的
`aigengtu_deepseek_archive`（可用 `aigengtu.archiveRoot` 或 `DSH_QQ_AIGENGTU_ARCHIVE` 改）。
只需要同步 `archive/data.json` 和 `archive/images/original/` 里被工具索引的 meme 图；
完整归档约 3.2GB，筛过文案分类、安全词和表情包适用性后约 1.5GB / 1563 张，足够检索。
不要上传 `archive/by_*`、`classification/`、`metadata/` 等展示用目录。

```bash
# 本地先生成只含可用 meme 的子集（archive/data.json + images/original），再同步
tar -C /path/to/aigengtu_meme_subset -cf - archive/data.json archive/images/original \
  | ssh user@host 'mkdir -p ~/aigengtu_deepseek_archive && tar -xf - -C ~/aigengtu_deepseek_archive'
```

## 验证

```bash
pm2 logs dsh-qq --lines 30
# 应看到 config environment variables、gateway identifying、ready
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:15419/   # 401 = 正常
```

## 注意

- 同一个 appId 只能有一个网关在线；切换前先停掉其它 Bot 实例。
- `agent` 模式前先确认 DSH 模型路由可用；可以先用 `DSH_QQ_MODE=echo` 验证链路。
- 服务器不需要 git；本地仓库是唯一版本来源。
