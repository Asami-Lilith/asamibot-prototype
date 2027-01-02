# CHANGELOG

## 0.11.1 — 绵雪饰品定位

- 头饰、耳朵与发型跟随头部姿势。猫耳按远近分层，宽檐帽和撑伞戴帽时收起兽耳。
- 帽檐使用曲面投影，角色卡手持物跟随手腕，图层优先级可配置。

## 0.11.0 — 绵雪换装与游戏手册

- 24 发型、24 服装、24 饰品，支持单独饰色与每日搭配。旧外观码继续可用。
- 群内 @ 合照、绑定与隐私设置。帮助页由服务器用 CPU 自动排版，发送失败回退文字。

## 0.10.2 — QQ 面板指令与绵雪摄影棚

- 群面板注册名去掉 #，避免 QQ 拼出双前缀。游戏指令只使用 /捏人 或 #捏人 等单前缀形式。
- 新增 `#捏人 拍照` 单人姿势和双人碰拳，试拍不改存档。

## 0.10.1 — 2027-01-01（棉糖像素衣橱）

### 砂糖星屑角色重绘
- 潮汐衣橱像素立绘整体改为日系二次元 Q 版，统一采用少女漫画与和风棉花玩偶贴纸语汇：淡奶油、小樱粉与薄荷柔色，葡萄可可色线稿，通透玻璃星瞳、团子脸、蓬松刘海、短短的手脚与小蝴蝶结。
- 透明立绘继续使用 96×128 逻辑画布与「后发、身体与道具、前发与头饰」层序；头发与脸放大至约 1.30 倍，身体层压短至约 0.76 倍高度，头顶耳朵完整保留。角色卡与合照仍输出 384×512 PNG。
- 性别、种族、体型、肤色、发型、发色、瞳色、表情、服装、染色、饰品、姿势、道具、场景共 14 项字段与选项、`D1` 外观码、`#捏人` 全指令、草稿/当前装扮/三槽位存档保持兼容，旧外观码可直接导入并还原同一造型。

### 展示与验收
- 新增 `internal/arcade/doll_moe_test.go`：常规测试核对六套展示造型与主视觉的命令解析、外观码往返、旧外观码向量与渲染确定性；设置 `DOLL_MOE=1` 时额外写出 `/tmp/moe-show.png` 3×2 六套造型（每格 192×256）与 `/tmp/moe-main.png` 384×512 樱粉猫耳异瞳双马尾星夹学院裙装手提灯角色卡。
- 二进制版本号更新为 `0.10.1`，[docs/DOLL.md](docs/DOLL.md) 补充砂糖星屑美术规范与展示验收说明。

### 棉糖默认立绘与预设
- `#捏人` 与 `#角色卡` 的默认 PNG 切换为 `cottonCard`：在 48×64 逻辑画布上合成场景与「棉糖」人物，再以 8 倍最近邻输出 384×512 角色卡。雾港身份卡与夜班合照同步改用 `cottonSprite2x`。
- 原 `dollCard` 保留为 `#捏人 星屑` 只读精装视图，不保存或补齐草稿，继续呈现砂糖星屑风格。
- 新增 `#捏人 猫糖` 与 `#捏人 奶樱` 一键预设，仅写入草稿并返回棉糖角色卡。猫糖为樱粉短发猫灵女、海蓝眼、平静、学院装蔷薇、无饰站立空手黎明；奶樱为樱粉人族波波头、星夹、墨黑学院装，其余默认。
- 14 项字段、选项、`D1-XXXXXXX-XXXX` 编码校验与既有草稿、当前装扮、槽位存档不变；新增 `cotton_adapter_test.go` 覆盖默认卡切换、星屑只读、预设、容量边界与棉糖合照。

### 第15维脸型与 D2 外观码
- 新增第 15 维 `Shape` 脸型字段，选项为 `0团子脸`、`1鹅蛋脸`、`2桃心脸`、`3娃娃脸`、`4瓜子脸`；脸型与表情独立，可单独编辑或在随机换装中生成。
- 默认 `0团子脸` 保持原 14 项全部 `D1-XXXXXXX-XXXX` 编码与校验结果不变。非 0 脸型使用 `D2-XXXXXXXX-XXXX`，8 位 36 进制载荷与 4 位校验码；解码兼容导入旧 `D1` 码并补为团子脸。
- 草稿、当前装扮与三槽位联动保留 `D2` 脸型；只修改服装、表情等其他字段不会覆盖脸型。更新 `#捏人` 帮助与 `docs/DOLL.md`，补充 15 字段、编码兼容与槽位用例。

## 0.10.0 — 2027-01-01（潮汐衣橱）

### 潮汐衣橱
- 新增第 16 个游乐场模块 `doll`（`#捏人`、`#角色卡`）：14 个外观字段、随机换装、字段编辑、草稿/当前装扮、3 个槽位与 15 位带校验 `D1` 外观码。状态按机器人与会话隔离，每人独立保存；单会话满 256 人后拒绝新玩家建档并保留已有存档。
- 采用 96×128 透明逻辑画布与最终单图 384×512 角色卡 PNG，角色随五种港湾场景、服装、种族、表情、饰品、姿势与道具变化。
- 当前装扮在模块启用时同步进入雾港身份卡与夜班合照；`arcade-preview` 只读支持 `#捏人`、`#捏人 选项|帮助` 与 `#角色卡`。

### 指令、面板与文档
- 聊天入口支持 `#捏人`、`#角色卡`、斜杠、无前缀与全角写法；精确 `#角色卡` 优先于旧版 `#角色` 抽卡正则，原 `#角色` 指令保持不变。
- QQ 全群面板加入 `#捏人`、`#角色卡` 后共 17 项，保留全部原有 15 项；单聊 10 项菜单与原有目录保持不变。C2C 回读对管理的游戏按钮仅比较 `type`、`name`、`send_message`，其他项继续严格比较，二次同步不重复 `PUT`。
- Go 系统提示补入潮汐衣橱新手引导、真实示例与 `#角色卡`/旧 `#角色` 抽卡区分。
- 新增 [docs/DOLL.md](docs/DOLL.md)，说明字段、草稿与槽位、外观码、只读演练及面板路由；二进制版本号更新为 `0.10.0`。

## 0.9.0 — 2027-01-01（雾港夜班 · 手机 Markdown · 命令面板）

### 雾港夜班
- 新增第 15 个游乐场模块 `night`（`#跑团`、`#团况`）：每群一桌 2–6 人，可选 `灯师`、`潜客`、`信使`，四幕随机剧情与 8 分制结算。菜单、帮助、`commands.arcadeDisabled`、回执去重和群聊白名单均已接入。
- 成员亲自开团、加入、出发并逐幕选择 `1` 或 `2`；支持角色组合加分、错选风险、非成员助阵、团长提前催场、超时确定性托管、团长离队转交、全员离队解散、提前收团、只读战报，以及收团或闲置 30 分钟后重开。重复加入、投票、助阵、开团与收团均幂等处理，缺席不锁局。
- 出发与四幕自然结束时输出夜班像素合照 PNG；其余结果保持文字。`#团况`、`#跑团 状态`、`#跑团 教学`、`#跑团 帮助`、`#跑团 战报` 为只读入口。
- Go 系统提示与 `qq-harbor` 技能补入夜班 GM 规则：识别新手后读取 `#跑团 教学`，读 `#团况`/战报后只按既有局面复盘与带氛围，提示玩家亲自发令。Go `qq_arcade`、DSH 只读插件与 `arcade-preview` 同步支持夜班只读白名单，写动作由工具拒绝。

### 手机 Markdown 与命令面板
- Go 系统提示与 `qq-harbor` 技能统一所有用户可见文字的排版：短聊天自然，长文字结论前置、空行分段、少量 `**高亮**`，步骤和选项紧凑且最多一层缩进，玩家 `#` 命令独立成行，克制标题、装饰、表格与代码块。
- 游乐场文本输出新增手机 Markdown 布局；`markdown.enabled` 开启时整理标题、状态、选项与“下一步”，关闭或被 QQ 拒绝时自动使用同 `msg_id + msg_seq` 回退纯文本，事实与命令保持不变且不重复调用模型。
- `cmd/lilith-bot` 新增 `panels [-config path] [-scope all|group|c2c] [-apply]`：默认只读审计，`-apply` 后创建/更新 `lilith-bot games` 群面板、合并旧 `dsh-qq commands` 面板并同步 10 项单聊自定义菜单。保留非项目项与 `#rest`/`#resume` 等既有入口，写后回读核验，输出脱敏 JSON 错误码。

### 文档与版本
- 新增 [docs/NIGHT.md](docs/NIGHT.md) 雾港夜班 0.9.0 教程、计分与边界说明，并给出可直接发送的真实两人四幕指令序列。
- 更新 [docs/ARCADE.md](docs/ARCADE.md)、[docs/QQ-COMMANDS.md](docs/QQ-COMMANDS.md) 与 `qq-harbor` 技能，补齐 15 模块总览、夜班参数、无前缀与斜杠路由、手机 Markdown、`lilith-bot panels` 面板同步说明，移除旧的未接入描述。
- 二进制版本号更新为 `0.9.0`。

## 0.8.0 — 2027-01-01（雾港）

### 雾港玩法
- 新增第 14 个游乐场模块 `harbor`（`#雾港`）：三名职业、六程航程、灯油与货舱、选项预览、扎营、提前返航、油尽救援、成长等级、累计港银和航行记录。
- 每群共享塔光与接力补给。`#雾港 修灯` 永久提高塔光；完整走完六程或完成至少一程后主动返航会存入 1 份接力补给，并可在后续航行中消耗一份补油。共享层数与个人等级、日志会改变后续场景与结局。
- 归港或回顾会给出可复现的 `#像素岛` 短语；`#雾港 身份卡` / `#身份卡` 与 `#雾港 地图` / `#雾港地图` 可输出 PNG 卡片和共享地图；`#雾港 设置 夜蓝|琥珀|极简|详细` 调整显示。
- 首次启程会就地检查同一 bot 与群会话已启用的街铺、猫旅、末班车进度：街铺有存档 +1 灯油，猫旅有进度 +1 货舱，末班车有进度 +1 灯油。每份联动只结算一次，停用模块不提供加成；之后航次从标准灯油 8、货舱 0 开始。
- `#街报` 新增雾港简报，汇总旅人数、在途航次、归港次数、塔光与共享接力。

### 指令与工具
- 聊天入口支持 `/雾港`、`/身份卡`、`/雾港地图`、`/继续`、`/游乐场`、`/游戏帮助` 及全部现有游乐场模块的斜杠别名，保留原 `#` 指令和裸 `继续`。完整首词白名单匹配，未知 `/...` 继续交给模型。
- `#雾港` 别名保留：`#继续`、`#身份卡`、`#雾港地图`。只读白名单为无参数、`继续`、`档案`、`教学`、`地图`、`身份卡`、`回顾`、`帮助`。
- Go QQ 模型的 `qq_arcade` 可检查本会话雾港无参数、`档案`、`教学`、`地图`、`身份卡`、`回顾`、`帮助` 或 `#继续`、`#身份卡`、`#雾港地图`，写入指令由工具拒绝；`qq_arcade_image` 支持 `#身份卡`、`#雾港地图`、`#雾港 身份卡`、`#雾港 地图`，只发图不推进游戏。DSH 的 `arcade-preview` 与只读插件同步支持雾港演练。

### 文档与版本
- 新增 `docs/HARBOR.md` 玩家手册与情景教学；更新 `README.md`、`docs/ARCADE.md`、`docs/DSH.md` 与 `docs/QQ-COMMANDS.md`。
- 二进制版本号更新为 `0.8.0`；测试补充雾港斜杠路由、未知斜杠回退、重启与共享状态校验。

## 0.7.0 — 2027-01-01（长街与末班车）

### 游乐场扩展
- 新增生活与协作模块：`#街报`（gazette）、`#凑局`（meet）、`#冰箱`（pantry，24 道菜谱与 1–240 分钟时限，只读且不存输入）。
- 新增连载与创作模块：`#猫旅`/`#旅册`（roam）、`#造街`/`#街景`（street，每群 20 间铺位与全景 PNG）、`#剧场`/`#片单`（stage，四幕接力、6 部片单与匿名演职员）。
- 新增 `#末班车`（train），7 站选路与异能票构筑、每日同图、票夹与图鉴勋章；`#末班车 试跑 [123]` 正式开放玩家与模型双入口，在内存按今日同图模拟 1–10 步，不读取或改动实局。设计记录见 [docs/design/LAST-TRAIN.md](docs/design/LAST-TRAIN.md)。
- `#星图`/`#像素岛` 新增 `随机`、8 位 `@` 世界码、`夜雨`/`金昏`/`雪夜` 固定风格与 `配方1`–`配方6`；随机结果可跨群复现，同世界可在星图与像素岛之间切换。
- `#游乐场` 菜单按生活、连载、创作、游戏分类，`#游戏帮助 模块名` 继续提供单模块速查。

### 只读工具与 DSH 演练
- Go QQ 实际模型新增 `qq_arcade` 与 `qq_arcade_image`。前者只读查询菜单、帮助、街报、当前定向会话局面、菜谱与末班车试跑，写操作返回只读拒绝；后者只接受 `#街景`、`#鱼缸`、`#星图`、`#像素岛`，通过当前 QQ 会话被动发送 PNG，不改游戏进度，也不走主动消息降级。
- 两个工具受 `tools.json`、`commands.enabled`、`mode`、`commands.arcadeDisabled` 约束，只作用于当前 bot 与当前会话，ambient 插话不可调用。
- 新增 Go CLI `arcade-preview`，接受 stdin 单个 `{"query":"#..."}` JSON，输出单行 JSON 文本与可选 base64 PNG；无存档执行只读白名单。
- DSH 插件新增只读 `qq_arcade`，默认调用 `~/lilith-bot/lilith-bot arcade-preview`，可用可信 `LILITH_BOT_BIN` 指定绝对可执行路径。插件用无 shell、最小环境、5 秒超时、并发 2 的方式运行，PNG 经 DSH 附件服务原生展示；附件不可用时返回尺寸与字节数说明并提示使用正式机器人。

### 配置、边界与文档
- `commands.arcadeDisabled` 支持 `dive`、`vault`、`reef`、`sky`、`party`、`lantern`、`gazette`、`meet`、`pantry`、`roam`、`street`、`stage`、`train` 与 `all`；停用入口后保留存档。
- 新增街报、凑局、冰箱、猫旅、造街、剧场、末班车及星图变体的状态校验、隔离、输入上限、图片渲染门控与回执测试；各模块状态限制 96 KiB，回复上限 2048 字节，图片上限 1 MiB。
- 更新 `README.md`、`docs/ARCADE.md`、`docs/CONFIG.md`、`docs/DSH.md` 与仓库根 `README.md`；二进制版本号更新为 `0.7.0`。
- 验证：`go vet ./...`、`go test ./... -count=1` 通过；DSH `qq_arcade` 11 项测试通过，含真实 Go 二进制 `arcade-preview` 冒烟。

## 0.6.0 — 2027-01-01（游乐场）

### 游玩入口
- 新增 `#游乐场` 菜单与 `#游戏帮助` / `#游戏帮助 模块名` 帮助，菜单只列出当前开放的模块。
- 新增内置群游戏：`#深潜`（dive）、`#破译`（vault）、`#钓鱼`/`#鱼缸`/`#鱼谱`（reef）、`#星图`/`#像素岛`（sky）、`#擂台`/`#碰运气`（party）与 `#灯阵`（lantern）。所有子命令通过参数传入，进度按机器人与会话共享并保存在 `state.db` KV。
- 新增 `commands.arcadeDisabled` 配置，支持按模块 ID 停用或填 `all` 关闭整个游乐场；停用后菜单与帮助自动过滤，已有存档保留。`deploy/config.example.json` 同步加入空数组示例。

### 引擎与边界
- 引擎统一处理指令解析、会话级串行、入站键去重回执、输入输出与状态大小上限、panic 捕获；`reef`、`sky` 等图片模块通过全局 2 槽渲染门控。
- 玩家入门、操作速查、配置开关、数据与性能边界及新增模块步骤见 `docs/ARCADE.md`；`README.md` 与 `docs/CONFIG.md` 同步补充入口。
- 二进制版本号更新为 `0.6.0`。

## 0.5.0 — 2026-12-31（DSH 侧边栏控制台 + 角色卡定时整合）

### DSH 侧边栏控制台（根目录 `dsh-lilith-console/` 独立 bundle）
- 新增 `@local/dsh-lilith-console`：左侧边栏入口 **莉莉丝控制台** + 原生 DSH 风格的 Client 页面，给不想手动编辑文件的人使用。只使用 `--dsw-alias-*` 主题 token、locale 字典（zh/en）与 `sidebar.panellist`/`main` slot，不依赖外部 UI 包。
- **常规配置同步**：Host 提供受 DSH 会话鉴权的 `/api/lilith-console` 路由；白名单表单覆盖模型/思考档、每 bot 启停/人设/模型覆盖/语音覆盖、群聊 participation/上下文、记忆自动更新、文风、全局 TTS/分段发送、扩展开关/日志级别。凭据与基础设施字段不暴露，未暴露字段原样保留。
- 保存链路：revision 冲突检查 → 白名单候选配置 → Go `config validate` 校验 → 原子替换并保留 `config.json.console-backup`（0600）→ `pm2 restart lilith-bot --update-env` → 轮询 loopback `/readyz`；失败自动恢复旧配置并重启，仍失败则返回 `apply_rollback_failed`。`LILITH_CONSOLE_RESTART=none` 仅供开发。
- **角色卡定时更新**：一个可配置任务针对已选群（来自 `memory-targets`，支持群聊/频道）生效；可改启用、时间（HH:MM）、ISO 星期、IANA 时区、每群读取最近消息数（4–500，默认 80）。`nextRunAt` 以 UTC 存、严格晚于保存时刻；停机漏跑只补一次；同一 Host 同时只跑一轮；手动刷新不移动 `nextRunAt`；逐群结果与失败持续保存。默认关闭、默认无已选群；调度状态在 `$DSH_HOME/lilith-console/state.json`（0600），不保存消息正文。
- 每次运行调用 Go `memory-refresh`；不经过 shell，目标群需能在 `memory-targets` 找到或来自旧配置。state 只返回健康计数与群列表（会话 key 必需），不返回 appId/secret/env/原始发送者列表。

### 角色卡定期整合与 Go CLI
- CLI 新增：`config validate`（只加载/校验，stdout 仅 `config ok`，不输出配置/密钥）、`memory-refresh`（stdout 单 JSON：`updated`/`skipped`；先校验 bot/conv/limit/memory.enabled，读取最近消息构造 job，跳过不足 40 runes 或无用户消息的窗口）、`memory-targets`（只读 `state.db`，不创建缺失 DB；只列 group/guild_channel，空 groups 为 `[]`）。
- `internal/memory`：导出 `BuildUpdateJob` 并让自动 updater 复用；新增 `Refresh` 同步入口，**绕过 `memory.autoUpdate`、仍受 `memory.enabled` 约束**，用于定时/手动刷新；新增原创 `prompts/refresh.md`（定期整合：合并重复、纠正/移除过时信息、保留有效信息、按预算压缩、不编造、不写隐私），自动抽取继续用 `extract.md`；`Process` 语义不变。
- 跨进程 `flock`（`memory.db` 同目录 `.update.lock`）包住 updater 的“读卡 → LLM → 写回”，使 bot 自动抽取与 CLI 定时刷新串行，等待受 context 截止/取消控制；agent/MCP 直接改卡不在锁内，仍沿用原有校验/版本机制。
- `memory.updateMaxTokens` 默认 1600 → **4000**，`deploy/config.example.json` 与 DSH 表单默认值同步。真实 24 条窗口 refresh 在 1600 下实测返回空内容（“unexpected end of JSON input”，与历史 `memory.update.failed` 同类），4000 下成功；线上配置已通过 DSH 控制台从 1600 同步为 4000。
- 调研先行：[docs/design/CARD-SCHEDULING.md](docs/design/CARD-SCHEDULING.md) 对照 Letta、LangMem、Mem0、Zep/Graphiti、Generative Agents、ChatGPT Memory、SillyTavern、nanobot、OpenClaw、AIr-Friends 等先例；本版采用“高频抽取 + 低频整合提示词/串行锁/显式 cron 状态/一次补跑/逐群结果”。整卡模型仍是单一 content + 版本历史；facts 层、抽取/刷新双游标、expected-version CAS、按 run 整次回滚是已记录的后续工作，不在本版声称完成。

### 测试与边界
- Go：192 个 Test 函数，`gofmt`、`go vet ./...`、`go test ./...` 与 `go test -race ./...` 全通过；新增 `cmd/lilith-bot` console 集成测试和 memory prompt/flock 测试。
- 控制台 bundle：28 项 `node:test`，其中 Host/配置/调度/HTTP 21 项（配置白名单/隐藏字段、TTS 继承合并、周期/DST、保存冲突/校验失败不写入/就绪失败回滚、调度补跑与逐群失败、HTTP 路由/媒体类型/错误码），Client 静态契约 7 项（schema 全部 section/字段/help/option 文案、主题 token、仅 `require('react')`、fetch/注册契约、guild_channel 文案）。无浏览器权限时不伪造视觉验收；真实 API/CLI/调度验收见 docs/VERIFICATION.md。
- 根仓库：`npm run check` 通过（dsh-qq Python 语法检查 + 控制台 Host/Client `node --check`）；`npm test` 自动发现两个包共 **185 项（184 pass / 1 个既有平台跳过）**，其中控制台 28 项；Python unittest 16 项通过。
- 服务器真实验收（DSH 0.4.0-rc.2 / Node 24.24.0 / Go 0.5.0）：控制台 bundle 安装进 qq profile 后 boot payload 列出并实际返回 `@local/dsh-lilith-console/client.js`；`GET /api/lilith-console/state` 200，health 两 bot ready。通过 POST `/config` 将线上 `memory.updateMaxTokens` 1600→4000 并完成候选校验、PM2 重启、`/readyz` 成功与旧配置备份；一次真实定时触发（21:24，单群）和一次 4 群×80 条手动刷新全部 `updated`，无 Go WARN/error。最终日程为每日 04:00 Asia/Shanghai、4 个群、lookback 80，`nextRunAt` 为下一个 04:00。真实浏览器视觉/交互验收因本机 CUA 授权超时未完成，详见 docs/VERIFICATION.md §11。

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
