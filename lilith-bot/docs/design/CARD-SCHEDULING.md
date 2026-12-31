# 角色卡定时刷新调研：公开先例与落地建议

> 日期：2026-12-31 · 只读调研，不改代码；未读取私有 `lilith-bot/skills/lilith-persona`、`skills/zhao-yuxuan` 正文。
> 现状基线（代码优先）：`lilith-bot/internal/memory` 的 SQLite `cards/card_versions` 每个 (bot, conv, scope, subject) 一张卡，存 `content/version/tags/source_msg_ids/updated_at`；Upsert 整卡替换并保留旧 version，Delete 软删；Updater 是单进程队列（缓冲 32，满则丢）+ 单 worker，LLM 输出完整新 content，失败只记日志；现行代码没有 facts/有效期表、持久化抽取游标、运行记录、重试与 expected_version。默认上限 chat 1200 / user 600 / 注入 2500 字符，抽取 prompt 目标 600/300。设计稿 `MEMORY.md` 里的 facts/cursor 方案尚未落地。

## 0. 五个最有价值的发现

1. **成熟范式是“高频抽取 + 低频整合”，定时任务负责合并、压缩、过期与重建。** Letta 用共享 memory blocks 的 sleep-time agent 后台改主 agent 记忆，主 agent 不持有改核心记忆的工具；Letta Code 的 dreaming 在若干 agent steps 或上下文压缩后触发，可让主 agent 复核提案。Mem0 的 Dream 把 supersede/merge 放在 add 路径，把 Synthesis 放到定时后台（至少 20 条、只处理单独 `user_id`、Pro 7 天/Enterprise 每日）。OpenClaw 的 dreaming 默认关闭，cron `0 3 * * *`，可配时区；浅层和 REM 不写 `MEMORY.md`，只有深层按阈值提升。nanobot 每轮 Consolidator 后再由 cron Dream（默认每 2 小时、每批 20 条）读游标后的历史。AIr-Friends 用 `intervalMs` 与 `minMemoryCount` 定期压缩追加式日志。
2. **定时刷新的核心状态是 schedule + run + cursor，`last_refreshed_at` 只做展示。** nanobot 的生产游标与 Dream 游标分开，Dream 未完成就不推进；Quartz 默认把漏掉的多次运行合成一次，并明确无法保证恰好一次，幂等键必须与效果同事务保存；`DisallowConcurrentExecution` 挡不住租约过期后的重入。AIr-Friends 还专门持久化排程状态，重启后按原时间恢复。ChatGPT 的 Dreaming 由后台自动整理，用户侧入口是记忆摘要的查看、纠正、删除；公开文档里的 scheduled tasks 负责提醒和周期任务，与 Memory 分开。
3. **卡片保留为“当前状态视图”，事实层独立维护。** Zep/Graphiti 的事实带 `valid_at/invalid_at/created_at/expired_at` 四个时间，旧事实失效后保留，episode 保存出处；Mem0 Dream 的 supersede/merge 保留旧记录，Synthesis 追加模式记忆并回链来源；Generative Agents 在重要性累计超过 150 时触发 reflection，从最近 100 条生成 3 个问题、检索证据后写入带引用的高阶反思。当前只有一张 content 字符串，定时重写会覆盖人工编辑和每 N 轮抽取的结果，也说不出哪条事实何时失效、依据是什么。LangMem 把 profile（当前状态、便于人工编辑）和 collection（逐条事实、可检索）分开。
4. **时间、时区与补跑按“槽位”设计。** Quartz 区分固定时刻 cron 与间隔表达式：固定 2:30 在春季缺失日于 3:00 跑一次，秋季重复小时只跑第一次；间隔表达式会穿过两个重复小时。时区用 IANA ID 并随 trigger 持久化，未知时区在调度前报错；漏跑默认补一次，`DoNothing` 跳过，`IgnoreMisfires` 才逐次补。K8s CronJob 用 `startingDeadlineSeconds` 限制迟到，超时跳过该槽位。QQ 群可按“每群同时最多一次补跑、合并窗口、超过阈值跳过并记 gap”落地；Asia/Shanghai 当前无 DST，配置面支持其他时区时按这套规则测试。
5. **QQ 群的隔离边界比单人产品更严。** ChatGPT 的临时对话不创建和更新记忆，删除记忆摘要里的信息不删原始聊天，项目内记忆可限制在项目内；Mem0 的 Synthesis 只处理单独 `user_id`，带其他实体的记忆不参与；OpenClaw 在把 transcript 送入 dreaming 前先遮蔽敏感内容。公开先例的共同点是每个 run 只处理一个明确 scope。当前代码有三处需要收紧：`memory.RenderContext` 按传入 `users` 渲染最多 16 张用户卡，“只注入当前发言人”靠调用方约束；`buildUserPrompt` 把本批 allowed users 的卡一起送 LLM；卡 ID 内嵌 `conv_key/openid` 并随提示词输出。

## 1. 公开先例对照

| 先例与许可 | 机制 | 可借鉴 | 不适合照搬 |
|---|---|---|---|
| Letta memory blocks / sleep-time agents（Apache-2.0） | block 有 label、description、value、limit、read_only；sleep-time agent 共享块并在后台改记忆，频率可配；官方提示整块替换时并发写最后写赢；Letta Code 的 `/init` 可重建记忆，dreaming 在若干步或压缩后运行，可让人复核提案 | 主对话、抽取、整合分离；块长度硬限制；低频任务可用更强模型；高危写先出提案；并发写用 CAS | 模型自主改块、共享块跨成员；整块替换直接用于并发写 |
| LangMem + LangGraph Store（MIT） | hot-path 工具写记忆；background manager 自动抽取、合并、更新；`ReflectionExecutor` 去抖，新消息到来取消旧任务并合并新上下文；namespace 分层；profile 与 collection 两种形态 | 双路径；去抖；namespace 对应 bot/群/用户三层；卡片当 profile、事实当 collection；可选 TTL 清理 | LangGraph/embedding 集成层非必需；单人 namespace 对群聊多发言人不够，需要显式 (conv, speaker) 作用域 |
| Mem0（Apache-2.0；Dream 为平台功能） | OSS 的 add 为 ADD-only，`infer` 抽取，支持 metadata 与 `expiration_date`；平台 Dream 的 supersede/merge 随 add 运行，Synthesis 每 7 天/每日后台运行，至少 20 条，只纳入单独 `user_id` 的记忆，结果回链来源 | 追加写；新旧并存；过期只隐藏；低频只做高阶综合；scope 过滤 | 向量库/embedding 与全量重写不适合当前 SQLite 卡片；Dream 调度在平台侧，非 OSS 现成组件 |
| Zep/Graphiti（Graphiti Apache-2.0；Zep CE 已退役） | 事实在边上，四戳 `valid_at/invalid_at/expired_at/created_at`；新信息使旧事实失效并保留；episode 作 provenance；observations 汇总跨实体模式 | 失效代替删除；证据链；事件/计划类事实可按时间查询；模式层单独放 | 图数据库与多组件依赖；旧事实被读成现状要靠读取层过滤 |
| Generative Agents（代码 Apache-2.0；论文 ACM） | memory stream 逐条带时间戳与最近访问时间；检索按 recency/importance/relevance 组合；reflection 在重要性累计 >150 时触发，用最近 100 条生成问题、检索证据，写带引用的高阶反思，可递归 | 用证据量触发，不只靠墙钟；每条反思带引用；分层摘要；importance 用于压缩排序 | 每条消息 LLM 打 importance、embedding 检索、反思再反思，成本高且会漂移；不能替代显式调度与游标 |
| OpenAI ChatGPT Memory / Dreaming（官方文档，版权保留） | Dreaming 在后台参考聊天历史自动合成记忆状态，2026-06 的 V3 强调新鲜度、连续性、相关性，并把记忆从“七月要去新加坡”更新为“七月去过新加坡”；Memory summary 可纠正/删除；临时对话不创建或更新记忆；项目内记忆可限制在项目内 | 后台自动整理 + 用户可见摘要 + 可纠正/删除；临时范围不写入；项目/租户内 scope | 闭源产品，公开文档没有用户可配的记忆整理时间或算法细节；多用户群聊套不进单人记忆模型 |
| SillyTavern World Info / Character Card V2（ST AGPL-3.0；CCv2 仓库未声明许可） | World Info 是人工编写、关键词/正则触发的 lorebook，字段有 keys、content、insertion order/position、budget、scan depth、sticky/cooldown/delay；后三者按消息条数计。Character Card V2 的 data 含 `system_prompt`、`post_history_instructions`、`character_book`、`creator_notes`、`tags`、`creator`、`character_version`、`extensions`；`creator_notes` 不进入提示词 | 静态人设、世界书、运行记忆三层分开；注入预算、优先级与位置；extensions 放命名空间数据 | 世界书人工维护，没有自动抽取；按消息计时的 timed effects 不适用于墙钟调度；中文短词关键词/整词匹配不可靠，排除随机触发与递归扫描 |
| nanobot（MIT） | Consolidator 每轮按 token 预算归档；Dream 为 cron 作业，默认每 2 小时，读 `history.jsonl` 游标后最多 20 条，改 `MEMORY.md/USER.md/SOUL.md`；两套游标分开，Dream 工具失败不推进；GitStore 保留历史可回滚；工具限制在 memory/skills 目录 | 双游标；失败不推进；每批上限；版本回滚；受限写工具；cron 与 per-turn 分工 | 文件 + Git 存储；QQ 群还需要按 (conv, user) 的卡隔离与隐私规则 |
| OpenClaw dreaming（MIT） | 默认关闭；启用后自动管理扫描，默认 cron `0 3 * * *`，可配 IANA timezone；浅层→REM→深层，只有深层写 `MEMORY.md`；候选过 `minScore/minRecallCount/minUniqueQueries` 等阈值，按 per-snippet token 上限；调度跨工作区去重；敏感内容入库前遮蔽；可预演/回填/回滚 | 显式开关与默认关闭；默认深夜执行，时间可改；先暂存候选再落盘；多条件阈值；日志/预览/回滚；调度去重 | 以 Markdown 文件为事实源、LLM 多重扫描，迁到 Go/SQLite 卡片需重做；把日志当记忆不可取 |
| AIr-Friends（GPL-3.0）、aidevops Matrix bot（MIT）、channel-memory-digest（MIT，小项目） | AIr-Friends 是 Discord/Misskey bot：可选定时 memory maintenance，`enabled/model/intervalMs/minMemoryCount`，interval 最小 1h，≥10 条才整理，压缩追加式日志并保留历史；Matrix bot 在房间闲置 300s 后压缩会话；channel-memory-digest 每 6 小时生成 Discord 滚动 7 天摘要 + 长期归档 | 定时与最小信号门槛结合；低活跃跳过；排程状态持久化；按频道/房间/用户分 scope；摘要 + 归档分层 | GPL 代码只作模式参考；会话摘要与按群/按人角色卡不同；小项目无验证，不引其指标 |

## 2. 结构化设计对照（当前 → 建议）

| 设计点 | 当前实现 | 建议 |
|---|---|---|
| ID、scope、多租户 | 每 bot 一个 SQLite；id=`chat:<convKey>` / `user:<convKey>:<openid>`；card 有 bot_id/conv_key/scope/subject_id；Updater 按 conv_key + allowed users 校验 | 保留稳定键；对模型/UI/日志改为不透明短 ID（哈希），原始 openid/conv_key 只留服务端；run 显式带 (bot_id, conv_key, scope, subject) 并在 DB 再校验；跨 bot/群请求直接拒绝 |
| 正文与结构 | `content` 是唯一内容，整卡替换，version+1，旧版入 `card_versions`；无 facts | 增加 facts（稳定 fact_id、key、text、tags、status、supersedes_id、source_msg_ids、source_type、confidence、valid_from/valid_to/expires_at）；`content` 由 active facts 编译，保留为注入和人工编辑视图；旧 content 仍可回滚 |
| 时间与过期 | 只有 created_at/updated_at；无有效期 | facts 分 `created_at/learned_at` 与 `valid_from/valid_to/expires_at`；plan/event/promise 必填有效期或复查时间；过期只退出“现状”注入，记录保留并可查历史；低置信或长期未强化事实进入候选复核 |
| 证据与置信度 | source/source_msg_ids 已存；`updater.apply` 接受 `op.SourceMsgIDs`，缺失时回退整批 `job.SourceMsgIDs`，未校验每次引用存在且同会话；无 confidence/source_type | 每条事实的来源 ID 必须属于该 conv 与允许发言人；`source_type` 区分本人自述/第三方转述/推断；置信度由服务端按来源钳制，本人自述 0.9、第三方 0.55、推断 0.5 进 candidate，低置信不注入；模型自报只作参考 |
| 冲突与合并 | Upsert 整卡覆盖就是合并；校验集中在 scope/user_id/卡存在 | 单值槽位（nickname/identity）新证据取代旧事实，旧事实 superseded 并保留；多值槽位去重/归并；第三方低置信不覆盖本人；不可判定时挂起 run，等下一次或人工确认；删除只走用户明确要求或管理员动作 |
| 长度预算 | chat 1200、user 600、注入 2500 chars；prompt 目标 600/300；超长截断 | 定时整合只做压缩、合并、失效，不扩写超预算内容；DB 单卡与注入总预算双限；超限按 pin/锚点→高置信→新近整条丢弃，绝不切标签；同时记录字符和 token |
| 刷新状态与去重 | 无持久化 cursor/run；只有 32 容量队列，满则丢；失败无重试 | 新增 schedule（enabled、local_time、tz、next_run_at）、run（run_id、scheduled_for、window_start/end、base_version、new_version、state、attempt、lease）、cursor（extract 与 refresh 各一，指向 history 单调 id）；`last_refreshed_at` 只读展示；无新消息只更新检查时间，不调用 LLM |
| 原文、锚点与清理 | 正文是摘要式 content；Updater 输入最近 transcript，截到 16000 runes；无 anchor 表 | 原文只留 source_msg_ids 与少量逐字 anchor（如 ≤300 字、来源可核）；长 transcript 不入长期卡；历史被清理后保留来源 ID 与版本快照；锚点在用户删除前保持有效 |
| 用户卡隐私 | `RenderContext` 按传入 users 渲染最多 16 张卡；`buildUserPrompt` 送本批所有 allowed users 的卡；无“忘掉”后不复活保证 | user 卡只注入当前发言人；定时 run 只带窗口内实际发言人的卡，不混其他群/成员；忘掉写 tombstone（事实 ID/来源哈希），后续整合过滤，不从旧消息重新生成；密码/证件/住址/健康/财务等硬拒绝；日志不写正文/openid |
| 并发、幂等、回滚 | 单进程 mutex + 单连接 + 事务；无 expected_version；旧整卡版本可回滚 | 写入带 expected_version CAS；LLM 调用在事务外；提交事务内写 cards/facts/revisions + run 成功 + 双游标；冲突时重读最新 revision 或挂起，不覆盖；run_id 关联本次改动的多张卡版本，支持整次恢复为新 revision；失败/重启按 lease 与幂等键重试 |

## 3. 定时刷新算法（窗口、游标、失败、补跑、重叠、时区）

1. **配置与时钟**：只对 enabled 群生效；每群存 `enabled`、本地 HH:MM、IANA tz、UTC 的 `next_run_at` 与 `last_success_at`。默认关闭；用户改时间或时区后从当前时刻重算下一槽位，不追补历史槽位；保存时校验时区。固定时刻按 cron 语义，不用“每 24 小时”的 interval，避免 DST 后偏移。
2. **到点与补跑**：worker 领取 due 且可见的 schedule，写 lease。启动或重启时按 `next_run_at` 找漏掉的槽位，合并成一次 catch-up run，窗口从上次成功游标到最新 `history_id`；漏掉槽位超过上限（如 24h 内 3 个）或 gap 超出保留窗口，登记 gap 并只做基于已有 facts/card 的有界修复，不扫全历史。`next_run_at` 在每次触发后推进到下一未来槽位，失败交给 run 重试，避免每个 tick 重入。
3. **窗口**：`window=(refresh_cursor, latest_history_id]`，按批上限（如 200 条/4k tokens）分片；一个 tick 最多处理一片，未追平就保留窗口让下一 tick 继续；首个配置的群以当前尾部为基线（最近 L 天/≤N 条），不回溯全群历史；游标落在已清理历史之外时记 gap，不用“最近 N 条”替代完整窗口。
4. **与每 N 轮抽取分工**：高频抽取维护 `extract_cursor`，负责记新事实、纠正、忘掉，写 facts 与 revision；定时整合维护 `refresh_cursor`，读 `learned_at > last_refresh` 的事实与卡变化，做去重、合并、过期、压缩和 content 重编；核对原文只读窗口内少量消息。抽取 backlog 未清（`history > extract_cursor`）时，整合 run 记 skipped/defer，或先用同一抽取器清完 backlog 再下一轮整合；低活跃群要定时补抽取时，定时任务先把窗口交给抽取器推进 `extract_cursor`，整合留到后续 run，两者不各自重抽。
5. **幂等与事务**：`run_id` 与 `(bot_id, conv_key, scheduled_for)` 唯一；LLM 调用前记 running/attempt，失败重试复用同一 run_id（指数退避 + jitter，最多 3 次，区分可重试网络/超时与不可重试的解析/校验错误）。提交事务同时写 facts/cards/revision、`run.state=success`、双游标和 `next_run_at`；失败不推进游标；提交前崩溃按幂等键重试，提交后重复投递直接 no-op；结果带窗口与 base_version 指纹，拒绝拿旧结果覆盖新 revision。
6. **worker 重叠保护**：同一 (bot, conv) 同一时刻只允许一个 run（整合与抽取都算）；领取写 `lease_owner/lease_until` 并心跳续租；提交时校验 lease 仍属于自己且未过期（fencing token），旧 worker 晚到也不能写；`expected_version` CAS 再拦截人工/工具/抽取的并发写；每个 bot DB 只允许一个活跃调度器，多实例用 leader 或 DB lease，不允许两节点写同一 SQLite 文件。
7. **时区/DST**：`next_run_at` 以 UTC 存储，按 schedule 的 IANA tz 计算；春季缺失时刻固定到下一个有效时刻（02:30→03:00 跑一次），秋季重复时刻只跑首次，记录 `slot_planned`；用户界面与日志同时显示本地时间 + tz。测试覆盖 America/New_York 等有 DST 时区。
8. **回滚与观察**：run 记录 `changed_cards=[(card_id,before_ver,after_ver)]`；管理员按 run 把各卡恢复到 before 版本并生成新 revision，游标不回退；要重新整合时手工发起新 run。指标包括到期→开始延迟、窗口覆盖、成功/跳过/失败、每次 token、重试数、gap 数、人工覆盖/冲突数；日志只留哈希 ID、窗口边界与结果，不写 card 正文。

## 4. 可执行建议（按优先级）

1. **必须做｜定时任务只做低频整合**：与现有每 N 轮抽取共用 facts 作为单一真相源，抽取写事实，整合读 `refresh_cursor` 后的变化并重编 content；抽取 backlog 未清时整合延后。让定时任务再跑一次“整卡抽取”会与每 N 轮任务互相覆盖。
2. **必须做｜持久化 schedule/run/cursor 与幂等提交**：不要依赖现有内存 channel 队列承接定时任务；run 唯一键、失败不推进游标、重试复用 run_id、提交与游标同事务、重启补跑折叠成一次；保留每次 run 的窗口、base/new version、结果与耗时。
3. **必须做｜并发写保护与整次回滚**：所有写（抽取器、定时整合、人工/工具编辑）带 expected_version CAS；同 conv 同一时刻一个 run，lease + fencing；冲突时不覆盖最新 revision，改走重算、挂起或人工确认；run_id 关联多卡版本，管理员可按 run 回滚，游标不回退。
4. **必须做｜补 facts 层并强化来源校验**：新增 fact_id、key、text、tags、status、supersedes_id、source_msg_ids、source_type、confidence、valid_from/valid_to/expires_at；`content` 从 active facts 编译；服务端校验每条来源属于当前 conv 和允许发言人，取消“单个 op 没来源就回退整批来源”的宽松路径；低置信只进 candidate；过期只退出现状，不删历史。
5. **必须做｜收紧 user 卡与忘记语义**：user 卡只在当前发言人发言时注入，定时 run 只取窗口内实际发言人的卡；不跨群合并，不把其他成员卡送进同一个整理 prompt；用户说“忘掉”后写 tombstone，整合与补跑都要过滤，不能从旧窗口或旧 facts 复活；敏感类别硬拒绝；日志脱敏。顺手治理 `RenderContext` 的调用方约束和明文 ID。
6. **建议｜预算与输出上限**：保留 chat 1200 / user 600 / 注入 2500 chars；定时整合只允许压缩，不新增超出预算的内容；每卡 active facts ≤24、anchors ≤6、每批输出 op ≤6，服务端截断/拒绝；按 pin/锚点、置信度、新近整条丢弃，不切标签；字符与 token 双记账。
7. **建议｜调度入口、补跑与 DST 策略写进产品**：每个已配置群独立显示 enabled、时间、时区、下次运行、上次结果与跳过原因；默认关闭，默认时刻可取 03:00（本地时区），时间可由用户修改；重启恢复 `next_run_at`；漏跑按一次合并，超过阈值跳过并记 gap；DST 缺失/重复时刻按上述规则测试；调度多实例用 leader/lease，并做每群去重。
8. **建议｜离线回放与故障注入**：冻结 200–500 轮脱敏群聊，覆盖四季时区/DST、宕机漏跑、提交前后崩溃、租约过期旧 worker、人工编辑并发、抽取 backlog、忘掉后重跑、跨 bot/跨群越权、积压分片、首个基线窗口；验收指标包括旧事实被当现状的错误率、user 卡泄露率 = 0、内容长度 P95 ≤ 现有预算、每次 run token、补跑次数、回滚成功率。
9. **以后｜再考虑衰减、模式记忆与可选检索**：长期低强化事实做候选复核，不静默删除；Mem0/Generative Agents 式高阶 pattern 单独存、默认不进注入；FTS/embedding 作为可选检索增强，SQLite 仍是主存储；跨群 global 画像默认关闭且群聊不注入。

## 5. 不适合照搬 QQ 群 bot 的做法

- **把全部原始上下文存为长期卡**：SillyTavern lorebook 和 Generative Agents memory stream 的定位是设定/事件库；QQ 长期卡只放 source_msg_ids、有限 anchor 与提炼事实，长 transcript 进卡会带来隐私、成本和过期控制问题。
- **用向量库或图数据库替换现有 SQLite**：Mem0/Graphiti 的检索与图结构依赖 embedding、图 DB 和额外组件；当前卡少、按 ID 整卡注入，SQLite + FTS/LIKE 足够，向量索引只作可选层。
- **让 user 卡收敏感隐私**：单人产品里用户可自行管理；QQ 群中 user 卡只对当前发言人注入，服务端仍要拒绝密码/证件/住址/健康/财务等，第三方传闻只作低置信转述或 NOOP。
- **让模型自主整卡改写或静默合并**：Letta 的 agent-managed、Mem0 的自动更新是单人/平台模式；QQ 群用服务端校验、CAS、审计与回滚兜底，模型输出只是提案。
- **反思再反思、生成模式记忆当主记忆**：Generative Agents 式递归反思成本高且可能漂移；QQ 场景以事实与锚点为主，pattern 记忆只做管理员启用的补充层。
- **用 SillyTavern 的 timed effects 或随机触发做定时**：sticky/cooldown/delay 按消息条数计，随机概率触发、递归扫描与“整词匹配”中文规则都不适合墙钟调度与可控召回。
- **多节点各自跑调度并写同一 SQLite**：WAL 不提供跨网络文件锁；同一 bot DB 只允许一个活动调度器，多实例用 leader/lease，并禁止两个节点同时写。

## 6. 最小验收用例

- **DST 与时区**：America/New_York 春季 02:30 缺失日与秋季 01:30 重复小时各只触发一次；用户改时区后 `next_run_at` 正确；未知时区在保存时被拒。
- **故障与幂等**：LLM 超时、解析失败、提交前崩溃、提交后重复投递、租约过期旧 worker 晚到写回；最终 card、facts、revision 与双游标一致，同槽位不重复计费/不重复写。
- **并发与冲突**：抽取器、定时整合、人工/工具编辑同时写同一卡；旧 base_version 被 CAS 拒绝；冲突路径为挂起、重算或人工确认；没有任何最新 revision 被覆盖。
- **作用域与忘记**：跨 bot/跨群 run 被拒；忘掉后定时 run 不再把事实写回；日志/导出无原始 openid 与正文；user 卡只对当前发言人注入。
- **补跑与窗口**：错过多个槽位只补一次；积压超过批上限分多轮追平；首个配置群只取基线尾部；无新消息不调用 LLM；游标越出历史保留范围时记 gap。

## 7. 来源与许可（抓取日期 2026-12-31）

**官方、论文与文档（引用观点与数据，不复制原文）**
- Letta：[Memory blocks](https://docs.letta.com/v1-sdk/memory/memory-blocks) · [Memory & dreaming](https://docs.letta.com/configuration/memory) · [Sleep-time Compute 博客](https://www.letta.com/blog/sleep-time-compute) · [arXiv:2504.13171](https://arxiv.org/abs/2504.13171) · [仓库](https://github.com/letta-ai/letta)（Apache-2.0）。
- LangMem / LangGraph Store：[背景记忆](https://langchain-ai.github.io/langmem/background_quickstart/) · [延后处理](https://langchain-ai.github.io/langmem/guides/delayed_processing/) · [概念指南](https://langchain-ai.github.io/langmem/concepts/conceptual_guide/) · [Stores](https://docs.langchain.com/oss/python/langgraph/stores) · [TTL 配置](https://reference.langchain.com/python/langgraph-cli/schemas/TTLConfig) · [仓库](https://github.com/langchain-ai/langmem)（MIT）。
- Mem0：[Add Memory](https://docs.mem0.ai/core-concepts/memory-operations/add) · [Dream](https://docs.mem0.ai/platform/features/dream) · [仓库](https://github.com/mem0ai/mem0)（Apache-2.0）。
- Zep / Graphiti：[Facts](https://help.getzep.com/facts) · [Zep 社区版停止维护公告](https://www.getzep.com/blog/announcing-a-new-direction-for-zeps-open-source-strategy/) · [Graphiti](https://github.com/getzep/graphiti)（Apache-2.0）。
- Generative Agents：[论文 arXiv:2304.03442](https://arxiv.org/abs/2304.03442)（ACM 版权；代码仓库 Apache-2.0）· [仓库](https://github.com/joonspk-research/generative_agents)。
- OpenAI：[Dreaming 博客](https://openai.com/index/chatgpt-memory-dreaming/) · [Memory in ChatGPT](https://help.openai.com/en/articles/8590148-memory-in-chatgpt) · [ChatGPT release notes](https://help.openai.com/en/articles/6825453-chatgpt-release-notes)（官方文档与文章，版权保留）。
- SillyTavern / Character Card V2：[World Info](https://docs.sillytavern.app/usage/core-concepts/worldinfo/) · [SillyTavern 仓库](https://github.com/SillyTavern/SillyTavern)（AGPL-3.0）· [Character Card V2 规范](https://github.com/malfoyslastname/character-card-spec-v2/blob/main/spec_v2.md)（仓库未声明许可证）。
- Quartz.NET：[时区与 DST](https://www.quartz-scheduler.net/docs/4.x/triggers/time-zones/) · [Misfires](https://www.quartz-scheduler.net/docs/4.x/triggers/misfires/) · [恢复与重复运行](https://www.quartz-scheduler.net/docs/4.x/jobs/idempotency/)（Apache-2.0）。
- Kubernetes：[CronJob](https://kubernetes.io/docs/concepts/workloads/controllers/cron-jobs/)（文档 CC BY 4.0）。

**开源项目与社区（模式参考）**
- nanobot：[仓库](https://github.com/HKUDS/nanobot)（MIT）· [两阶段记忆与 Dream，PR #2717](https://github.com/HKUDS/nanobot/pull/2717) · [第三方代码分析](https://github.com/neoneye/agent-memory-atlas/blob/main/content/systems/nanobot.md)。
- OpenClaw：[Dreaming 文档](https://docs.openclaw.ai/zh-TW/concepts/dreaming.md) · [仓库](https://github.com/openclaw/openclaw)（MIT）。
- AIr-Friends：[仓库](https://github.com/jim60105/AIr-Friends)（GPL-3.0）· [定期记忆维护 PR #104](https://github.com/jim60105/AIr-Friends/pull/104) · [排程状态持久化 issue #193](https://github.com/jim60105/AIr-Friends/issues/193)。
- Matrix bot 闲置压缩：[aidevops PR #1273](https://github.com/marcusquinn/aidevops/pull/1273)（仓库 MIT）· Discord 滚动摘要：[channel-memory-digest](https://github.com/oh-ashen-one/channel-memory-digest)（MIT；0 星小项目，自述，仅作模式参考）。

**许可与归属注意**
- **AGPL-3.0：SillyTavern；GPL-3.0：AIr-Friends**。复制代码会触发 copyleft 的开源义务，本产品只参考其机制，不复制代码或文本。
- **Character Card V2 仓库未声明 license**；只使用字段名与链接，不复制规范正文或示例。
- **MIT：LangMem、nanobot、OpenClaw、aidevops、channel-memory-digest**；**Apache-2.0：Letta、Mem0、Graphiti、Generative Agents 代码、Quartz.NET**。若复制代码或大段文本，需保留版权/许可/NOTICE 并遵守相应条款；本报告未复制任何代码或长段原文。
- **官方博客、产品帮助页、文档与论文正文受版权保护**：OpenAI、Letta、Mem0、Zep、SillyTavern、Quartz、Kubernetes 等只做要点转述并附链接；论文引用书目信息与结论，不整段转载。
- **状态与范围**：资料截至 2026-12-31；Letta sleep-time agent 官方文档标注 experimental；OpenClaw 的 dreaming 默认关闭；Mem0 Dream 的 Synthesis 是平台功能；以上均可能随版本变化，落地前复核对应版本。
