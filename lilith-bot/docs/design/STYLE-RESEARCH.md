# 莉莉丝：去鱼味与二次元气息·公开实践调研

> 范围：QQ 角色聊天中的 DeepSeek/中文 RP「鱼八股」与通用 AI 腔，以及自然二次元/轻小说角色气息。调研日期 2026-12-31。
> 方法：只读现有 `internal/style/`（28 条 RE2 规则、`Check`/`Sanitize`/`RewritePrompt`）、`internal/agent/prompts/system.md` 与人设 skill 结构；联网检索并核对公开仓库/文档。未改任何代码或人设文件。
> 边界：未复制私有 `skills/lilith-persona` 正文，未记录任何密钥或服务器信息。下文的莉莉丝建议是依据来源做的推导，不是人设原文引用。

## 0. 五个最值得先落地的结论

1. **词表当「照妖镜/正则语料/审稿清单」，不当常驻禁令**：负面清单进 prompt 会被同族变体绕过，还会让模型盯着词表表演；常驻的应是一小段正向标尺，且只放一处（xia-sc、cnmeme、ericenyan）。
2. **先调 `reasoning_effort`，再谈提示词与正则**：官方文档里 `none` 才是关闭思考，`low/high/max` 都仍开启；思考模式下 `temperature` 不生效，`frequency/presence_penalty` 已废弃无效（DeepSeek 官方；xia-sc 的社区实测同向）。
3. **高精度整句才适合进规则**：「我记下了/这句话接得漂亮/比刚才稳/以下是几个版本」等稀有结构误伤低；「稳/很平/我不拦/不催/我跟/回去睡」等短词多义或本身就是好台词，不要硬禁（xia-sc、salttove、ericenyan）。
4. **二次元气息 = 对话为主 + 少量客观动作 + 敬语/关系带来的语域落差**，不是口癖、语气词、括号动作堆叠；教师身份的傲娇尤其不能整搬学妹式「から言いさし」模板（電撃文庫作者指南、西田 2009、NaturalChineseDialogue）。
5. **当前接入有一个放大器**：`internal/app/style.go` 在 `report.Total != 0` 时就会触发一次 LLM 改写；新增任何 Low 规则前，应先把改写门限提到 Medium/High 或高精度 ID 白名单，否则每条闲聊都可能多一次延迟与成本，并过度清洗。

## 1. 鱼八股 / 去 AI 味：公开来源与做法

### 1.1 核心公开来源（12 个；均为社区，官方与论文另列）

| # | 来源（作者/仓库） | 类型 | 做法要点（词表/正则/原则/流程/检测/参数） |
|---|---|---|---|
| 1 | [Aampidy/dsh-showshowwei](https://github.com/Aampidy/dsh-showshowwei) | 社区·DSH 插件 | 扣下最终回答→一次性润色子 agent（只告诉它技能名，子 agent 自加载）→替换原文后再落库；<60 字或 >24000 字符跳过；失败/超时放行原文；推荐搭配 lieflat、Humanizer-zh；「完整执行」会真跑技能脚本，须只装可信技能。 |
| 2 | [authureye/chinese-prose-standard](https://github.com/authureye/chinese-prose-standard) | 社区·规范+词表 | 语序/标点/口语规范 + 约 200 条四档黑名单（字面盖章句、结构性自我表演、通用 AI 套话、霸总腔）；引用/小说/用户指定例外；无检测脚本；总原则是「像中文母语成年人说话，出声读一遍」。 |
| 3 | [ZJU-REAL/Easel 的 zh-ai-markers.md](https://github.com/ZJU-REAL/Easel/blob/9671349b6f7008ec04752cc9e240ef74f3ce4a03/skills/builtin/text-polisher/references/zh-ai-markers.md) | 社区·参考规则 | 五原则（删填充留事实、破公式结构、变节奏、信任读者、删金句）+ 禁用词/标点/句式/助手口吻 + 快速清单与 50 分自评；「注入活人感」用体感、第一手细节、承认不确定；偏通用写作，其「破折号/冒号一律处理、短语优先」对 RP 要收敛。 |
| 4 | [xia-sc/dsh-cc-studio 的 deepseek-yubagu-tuning.md](https://raw.githubusercontent.com/xia-sc/dsh-cc-studio/576d6e6a7accba32be801da6fc09efae70af1029/docs/deepseek-yubagu-tuning.md) | 社区·实测综述 | 清单当诊断词表/正则语料有效、当常驻禁令基本无效；50 条压成 12 条母模式（自指标记/自指点评/比较级/祈使套话/收束/追认称呼）；短词多义者只整行匹配且默认关；强调先量化 20 轮再迭代，不编命中率；参数部分已与官方文档核对，其 V4 内置 RP 指令等属未验证社区说法。 |
| 5 | [ericenyan/dsh-yubagu](https://github.com/ericenyan/dsh-yubagu) | 社区·DSH 插件 | 「开口之前」撞词表：hard 稀有硬短语、soft 短词疑似、shape 六形状（打分/比较/在场宣告/接没接/自竖靶子/讨签字）；命中整句退回重说，**不换同义词**；提醒句固定不动；对不经过正文的发信工具仅在 pre-execute 留痕，不拦不发。 |
| 6 | [salttove/-remove-rigid-express-of-QQ-ai-chatbot](https://github.com/salttove/-remove-rigid-express-of-QQ-ai-chatbot) | 社区·AstrBot 过滤器 | 生成前 system 末尾加禁忌 + 生成后清 Plain 文本；[lexicon.json](https://raw.githubusercontent.com/salttove/-remove-rigid-express-of-QQ-ai-chatbot/main/lexicon.json) 分 hard/soft/short_cut/opener_replace/transition_prefix/filler/era_prefix/let_us/not_but（默认关）/fiction（默认关，嘴角弧度、倒吸凉气等）；短词只「整句等于」；句首「好/行吧」+逗号只删前缀、保留后半；代码/URL 保护；兜底「嗯，我在听。」本身也是模板。 |
| 7 | [fengxingxuerong/quaiwei](https://github.com/fengxingxuerong/quaiwei) | 社区·skill+确定性引擎 | 有仓库则跑 `humanize-cli --intensity --style`，无则按规则人工改；优先级：不改事实/数字/专名 > 不改立场 > 只改有问题句；保留代码/URL/front matter；不展示工作量、不为了改而改；明确「不承诺通过任何检测器」。 |
| 8 | [Asami-Lilith/humanize-chinese](https://github.com/Asami-Lilith/humanize-chinese)（fork；上游 [voidborne-d/humanize-chinese](https://github.com/voidborne-d/humanize-chinese)） | 社区·本地 CLI | 零 LLM：规则词表 + 统计层（句长 burstiness、困惑度、GLTR rank、DivEye 等）+ 场景校准；`detect/rewrite` 0–100 分、三档强度、可选同义词林；README 的改写样例出现「成效不小/颇有看点」这类机械替换新腔，不适合直接用于敬语和角色台词；自报准确率/降幅未独立复现。 |
| 9 | [larashero3-dotcom/lieflat-less-ai-tone](https://github.com/larashero3-dotcom/lieflat-less-ai-tone) | 社区·研究型 skill | 两轮语料（约 1169 篇/520 万汉字）筛选指标；`detect.py` 脚本 + 语义层模型判断 + 人审；A/B/C/H/X/F 分级；先出报告→用户确认→改写→复测；最小改动、信息守恒、不制造参差、结构不动；配对复测显示黑名单词、首先/其次/总之不显著，破折号方向因模型而异。 |
| 10 | [op7418/Humanizer-zh](https://github.com/op7418/Humanizer-zh) | 社区·编辑 skill | 31 检查点 A–F（铺垫、公式节奏、拔高借权威、排版、聊天残留、中文补充）；「模式命中不能覆盖信息与作者声音」；三项列表/破折号/连接词按作用判断不机械删；可用作者样本借鉴但不能搬经历；18 个案例与结构检查脚本；不是检测器。 |
| 11 | [chengzhi-c/natural-talk](https://github.com/chengzhi-c/natural-talk) | 社区·规则 | 首句直给、翻案句式（无人主张 A 时不写「不是 A 而是 B」）、叙述破折号、删动作前多余副词（微微点头→点头）、禁陈旧比喻与兽化比喻、不追加「但这并不代表……」；句内局部改；含 `references/fiction.md` 小说/RP 模块；自检脚本只查文档链接/编号，不测内容。 |
| 12 | [zenstory-ai/oh-story 的 anti-ai-writing.md](https://github.com/zenstory-ai/oh-story/blob/363e9941fc71675364b8d92a1da933378e178e27/skills/story-long-write/references/anti-ai-writing.md) | 社区·网文 skill 参考 | 10 类 AI 写作模式 + Show don't tell + 三遍法（去泛化/去书面化/回自然感）+ 冲突对话例；特别指出「二修伪自然」（油腻倒装、监控动作清单、对话指标化、强制换行/错字）；「微微/淡淡/缓缓/轻轻每千字>3」等只是复核信号；`check-ai-patterns.js` 为本地 lint，advisory 不作完成门槛。 |

补充：社区词条 [梗Wiki·鱼八股](https://cnmeme.wiki/entry/%E9%B1%BC%E5%85%AB%E8%82%A1) 是六类套路的出处，提醒「当照妖镜，不当宝典；一条条反着做会变成另一种腔调」；[NaturalChineseDialogue](https://github.com/lilianaarellano/NaturalChineseDialogue) 专讲对话去 AI 味，放到第 2 节。AutoSkill 的 [SkillBank](https://github.com/ECNU-ICALK/AutoSkill) 里有动漫角色扮演技能示例，亦只有限参考（见许可）。

### 1.2 官方/论文依据（用于参数与边界，不计入上面 12 个）

- **[官] [DeepSeek Chat Completions API](https://api-docs.deepseek.com/zh-cn/api/create-chat-completion/)**：`reasoning_effort` 取值 `none/low/high/max`；`none` 关闭思考，`low/high/max` 开启且默认 `high`；显式 `thinking:{type:"disabled"}` 可关；思考模式下 `temperature` 不生效；`frequency_penalty`/`presence_penalty` 已废弃无效；部分模型/模式的 `top_p` 被固定或忽略。[官方 Temperature 设置](https://api-docs.deepseek.com/zh-cn/quick_start/parameter_settings/) 只给「通用对话 1.3、创意写作 1.5」的起点，不是去鱼味保证。
- **[官/平台文档] [火山方舟·角色扮演场景提示词指南](https://console.volcengine.com/ark/region:cn-beijing/docs/roleplay-prompt-guide)** 与 **[SillyTavern Character Design](https://docs.sillytavern.app/usage/characters/characterdesign.md)**、**[電撃文庫·鎌池和馬「一〇年分の構造」第11回](https://dengekibunko.jp/author/kamachikazuma/trial/structure/11/)**：具体用法见第 2 节。
- **[论文] [HC3（Guo et al., 2023, arXiv:2301.07597）](https://arxiv.org/abs/2301.07597)、[Fast-DetectGPT（Bao et al., ICLR 2024, arXiv:2310.05130）](https://arxiv.org/abs/2310.05130)**：统计检测依赖较长文本与分布信号，识别不了哪句是鱼八股；不能拿它们的分数当 10–80 字 QQ 角色对话的验收指标。[西田隆政 2009](https://konan-wu.repo.nii.ac.jp/records/883) 是傲娇表达的语言学分析（见 2.1）。

### 1.3 共同规律（落地时照这几条取舍）

- **词表是筛子，不是课程**：常驻上下文只留 3–5 条正向标尺、放一处；完整词表留给测试、人工审稿、可选改写提示，不进主 system、不进历史、不每轮发。
- **先正向再清理**：写具体的人/物/动作/眼下这句话；一句一意；两项优于三项；说完就停；删掉解释动机、自评、总结意义、金句收尾这几类句子。
- **检测分层**：整句硬短语（hard）可报告/改写；短词（soft）只整行/整句匹配或仅记录；语境可能合法的（「稳/很平/我不拦/不催/我跟/睡吧我守着/回去睡」）不进正则，或只作最低级告警。宁漏不误伤。
- **声音优先于规则**：事实、数字、确定程度、关系与称呼、敬语、口吃/改口、省略号、动作括号、颜文字、角色口癖是「人设资产」；命中模式不能覆盖它们（Humanizer-zh、quaiwei、lieflat）；拿不准就原样保留。
- **改写做减法且只做一轮**：只做最小局部改动，不新增信息/口癖/俏皮/新比喻；一次改写后最多复测一次，不循环；同义替换硬躲是换一种盖章（ericenyan、lieflat、showshowwei）。
- **用回放验证，不做分数崇拜**：固定角色/场景 20–40 轮，一次改一个变量，比较分类命中与盲读；别追「0% AI」「降 X 分」（lieflat、quaiwei、oh-story）。目前没有公开的鱼八股专项命中率，别把任何百分比当事实。

### 1.4 无效或有副作用的「禁令词表」

- 把「赋能/闭环/抓手」「首先/其次/总之」当主目标：lieflat 的配对复测里这些与 AI 味不显著；在 RP 闲聊里更稀少，最多做低优先级词，不值得占常驻提示。
- 一刀切禁破折号/分号/冒号：模型间方向相反（lieflat）；角色停顿可能需要破折号；沿用现有「只告警、成片才提示」，不 Sanitize。
- 全禁「微微/轻轻/淡淡/缓缓」、所有比喻、所有短句：会逼出「二修伪自然」、电报体或解释腔更重（oh-story）；只在密度成簇时提示。
- 硬禁「稳/很平/直/我不拦/我不催/我跟/睡吧，我守着/你自己掂量」：多义词或好台词，会把角色写成单字硬切/哑巴；xia-sc 与 salttove 都把这类列为 C/D 类或 soft。
- 用「加语气词/俏皮话/口吃/错字/强制换行/每句一个动作」装人味：立刻变成另一种模板（cnmeme「别反向演人味」；oh-story 模式 10；NaturalChineseDialogue「不表演鲜活」）。
- 把检测报告、词表、自检要求放回 system/每轮提醒：破坏前缀缓存，诱导模型显性自检（「我这样是不是太 AI」），也更容易盯着词表说话。检测留在输出侧 Go，改写用独立一次性请求。
- 固定兜底句（如 salttove 的「嗯，我在听。」）本身是新八股/单字硬切；「以下是几个版本」等固定占位更是穿帮；删空时宁可原样保留或不发。也不建议像 salttove 的 `short_cut` 那样整句删「好/行/行吧/你定/我不嫌」。

## 2. 二次元气息：公开实践与莉莉丝的做法

### 2.1 公开来源（7 个，含 1 篇论文；均不含真实人物/隐私）

| # | 来源 | 类型 | 可借鉴之处 |
|---|---|---|---|
| 1 | [電撃文庫・鎌池和馬「一〇年分の構造」第11回](https://dengekibunko.jp/author/kamachikazuma/trial/structure/11/) | 官方·出版社作者创作指南 | 轻小说以「」台词为主，地の文只补台词表达不了的部分；台词和说明的接法不要重复同一型；「言った」之外可用身体动作、表情、停顿；动作/说明要有平衡，不必每句都夹。 |
| 2 | [火山方舟·角色扮演场景提示词指南](https://console.volcengine.com/ark/region:cn-beijing/docs/roleplay-prompt-guide) | 官方·平台文档 | 人设写身份/性格/语言特点/关系/经历；可把动作、神情、语气、场景置入（）；回应量跟随对方输入长短；区分「虚拟角色」（有旁白/括号）与「虚拟真人风格」（无旁白、短句）。注意其「170 字/多括号/心理活动」是剧情向模板，不适配 QQ 日常。 |
| 3 | [SillyTavern Character Design](https://docs.sillytavern.app/usage/characters/characterdesign.md) | 开源项目官方文档 | First Message 最影响模型的风格与长度；示例对话（`<START>`、`{{char}}:`/`{{user}}:`）用来示范「她怎么说话」；Character's Note 可按 depth 注入强化。示例宁少勿滥、只放想要的风格。 |
| 4 | [shiro-0x/hersona](https://pypi.org/project/hersona/) | 开源角色属性库（代码 MIT、模板 CC0） | 346 个属性（性格/语体/原型/视觉/爱好）；tsundere、keigo 等各自声明 core_traits、catchphrases、tone 与兼容/冲突矩阵；强度 mild/moderate/strong 可调，混合时会警告冲突；也诚实说明「单一固定人设手写即可」。自报 benchmark 只是一模型一场景，不能当定律。 |
| 5 | [lilianaarellano/NaturalChineseDialogue](https://github.com/lilianaarellano/NaturalChineseDialogue) | 社区·MIT，对话专用 | 四层模型（动机→关系→行为→语言）；三条铁律（情绪不直说、不圆满、不表演鲜活）；19 条对话痕迹；中文口语开关（语气词有功能、应答是光谱、句子允许缺成分、标点另一套、承前省略）；关系决定语域；角色卡重点写知识边界/类比域/口癖的**触发条件**；括号动作对剧本/RP 适用，但对「真实 IM 聊天拟稿」不适用。 |
| 6 | [LiarMTTT/TavernWeave 的 model-checklists.md](https://github.com/LiarMTTT/TavernWeave/blob/f1e630e9c0346e74ecfa335b8577926de70eb3ec/skills/rewrite-natural-prose/references/model-checklists.md) | 社区·PolyForm Noncommercial | 按执笔模型去八股：先否后肯、欧化翻译腔/公文动词、凑数三连/分号排人头、心理咨询汇报腔、客服缓冲词；要求不替代既有文风、不误删角色卡硬设定数值。可当 DeepSeek 专属清单的灵感，不能照抄。 |
| 7 | [西田隆政「ツンデレ表現の待遇性」](https://konan-wu.repo.nii.ac.jp/records/883)，甲南女子大学研究紀要 45（2009），pp.15–23 | 论文·日语语用学 | ツンデレ表达常用句首打结（発話頭のつっかえ）、终助词、接続助詞「カラ」的言いさし（说到一半收住）等标记心慌并请对方猜真心；其中「から言いさし」受上下关系制约，上位者对下位者通常不可用。 |

### 2.2 对莉莉丝的正向建议（具体、可写成 prompt，不改文件）

- **先接眼前的事，一句一意**：先回应对方刚说/刚做的具体东西，1–3 句说完停在动作、事实或下一步，不替这段关系总结、不升华。
- **把情绪长在敬语完整度、停顿和行动上**：平时礼貌简练；被戳到时句子反而更完整/更书面，停顿、改口、话到一半收住；被夸先推回职责；在意通过替他做一件具体事、提醒一个具体安排露出来，不报「比刚才更沉」。
- **傲娇要「口是心非 + 成本」**：先划界/否认（且给具体理由或职责依据），随后仍把话题带回讲义、补考、作业这类实事；嘴上不让、行动先操心。不要「哼+笨蛋」完就没了。
- **轻小说感来自调度，不来自贴纸**：对话为主；需要时 1 个看得见的动作（扶帽檐、合上书、理齐纸页）做节拍；不写全知旁白、不解释动机、不堆比喻。中文台词不塞「呐/呜/诶嘿嘿/～的说」这类日译装饰；日式称呼/设定词只用她本来就有的。
- **称呼与关系**：称呼/主语放句首，不写「……吧，你」这类事后追认；按对象切换「你/您/老师」等语域；群聊里不把私聊的亲昵称呼带给所有人。
- **口癖按触发条件写，不按清单写**：写 2–4 个触发（被道谢→职责挡回；被开带颜色的玩笑→先划界；被试探在意→否认后转具体事；谈到过去/底线→短、静、无颜文字），不写「常用口癖：……」的台词库。
- **生成前做一次「删」的判断（内化，不常驻 system）**：这句是在回眼前的人，还是在解释自己、评价自己、索取认可？删掉后信息没少，就不说。

### 2.3 人设示例的类型与数量（少量、形态多样）

- 常驻 3–4 条就够（SillyTavern：first message/示例强烈定风格与长度）；每条只承担一种触发：被道谢、被开黄腔、被试探在意、严肃/过去话题。
- 形态要打散：现有示范都是「第一句台词 + 第二句以（动作）起头的补充」，容易被学成每轮都要补一条动作；至少两条改为纯台词结尾或无动作，一条把动作放在句首/句中，一条用纯语言拒绝，别让示例自己变成公式。
- 只放正向好例，不放「错误→正确」对照（xia-sc：模型会连错误示范的语气一起学）；不新增固定口癖，不搬动漫/小说原句或真实人物。
- 长度贴近 QQ：每条 1–3 句；群聊示例可以只有一句。不要照搬剧情向指南的 170 字或大段描写。

### 2.4 禁忌与过度做法（负面清单留给人审，不放常驻 prompt）

- 口癖堆叠：每条「哼/才不是/笨蛋/～/！」= 新模板；一条消息最多一个情绪标记，同一口癖不要连续回合复用（可在调用方做最近 3 条短指纹去重）。
- 中二/油腻：不写「女人/小东西/你引起了我的注意」；不堆「命运的齿轮/深渊/魔王」咒语；教师不是霸总，不用身体逼近或性暗示台词。
- 不把傲娇演成「雌小鬼/杂鱼/无路赛」式骂街；慌乱时也不丢敬语、不改说粗口。
- 不写翻译腔：不逐句「～呢/～的说/呐」、不滥用「那个……那个……」，不学日译中的假深沉与假礼貌。
- 不每轮括号动作、监控式动作清单或括号心理播报；现有 system.md「不要括号播报心理活动」与「动作可见」应同时成立：每条最多 1 个客观动作，心理不写进括号。
- 不自指点评（「我刚才那句接得漂亮/我这样回是不是太……」）、不自称 AI/角色/设定；不解释自己在扮演。
- 不拿颜文字/表情包给每句话盖章；事实/工具/严肃场景禁用；不搬其他作品的角色台词。

## 3. 可落地到 Go style 引擎的规则建议（只建议，未改代码）

现状 28 条、11 个类别，`Check` 对单条文本扫描；`Sanitize` 只删句首套话与助手收尾。建议新增类别 `single-cut`、`apology`、`translationese`、`anime-template`，其余复用现有类别。以下正则均按 RE2 书写（无 lookaround/backref），命中的是「完整小句/整行/有主语锚」的母模式，不是宽泛关键词。

- **`single-cut.zh-standalone`**（low，新类 `single-cut`）｜`(?m)^[ \t]*(?:好|行|嗯|稳|对|是|认|成|可以)[。.!！?？…~～]*[ \t]*$`｜例：整条只回「好。」｜低误伤：只整行，单次只告警、绝不 Sanitize；「好，我知道了」不中；≥2 次或连续回合复现才升级。
- **`self-marker.zh-variants`**（medium，扩展现有 `self-marker.zh`）｜`(?:^|[。！？；\n])[ \t]*(?:这(?:一)?句(?:话)?|你(?:这|那)句(?:话)?)我(?:记着|收着|接着了|留着了?)|我听着[，,]\s*你(?:接着)?(?:往下)?讲`｜例：「这句话我接着了。」｜低误伤：保留单独「我听着」与「我记在心里」；只认「给听见盖章」的完整结构。
- **`self-comment.zh`**（medium，新规则，归 `self-marker`）｜`(?:^|[。！？；\n])[ \t]*(?:我)?(?:这(?:一)?句(?:话)?|刚才(?:那|这)(?:一)?句(?:话)?)[^。！？\n]{0,4}?(?:接得|回得|说得)(?:漂亮|稳|好|有水平|不错)|(?:^|[。！？；\n])[ \t]*这(?:一)?句(?:话)?接住了`｜例：「刚才那句接得漂亮。」｜低误伤：句首锚定，不误伤「你这话说得漂亮」；「我这样回是不是太……」另做低优先锚点，不混进本规则。
- **`comparative-emotion.zh`**（调整现有；medium）｜给现有规则加声音/身体主语：`(?:声音|嗓音|语气|语调|眼神|目光|神色|表情|心跳|呼吸|手指|指尖|肩膀|喉咙)[^。！？\n]{0,10}?比(?:刚才|之前|先前|方才|刚刚|上次|那会儿)[^。！？\n]{0,8}?(?:更|都|还要)?(?:沉|稳|轻|重|强|硬|平|直|冷|软|紧|慢|快|亮)`｜例：「声音没抖，但比刚才稳。」｜低误伤：无声音/身体主语的客观比较不进（「比昨天轻了两斤」不中）；原裸比较降为 `comparative-emotion.zh-bare`（low，只匹配整行、以「比刚才/之前/方才/上次」开头且以情绪形容词收尾的短句）。
- **`apology.formula.zh`**（medium，新类 `apology`）｜`(?:你说得对|你说得没错|你指出的[^。！？\n]{0,8}(?:对|正确)|是我(?:理解|想)(?:错|偏)了|是我没想周全|我(?:完全)?接受(?:批评|指正|你的意见))[^。！？\n]{0,30}(?:是我(?:理解|想)(?:错|偏)了|是我没想周全|你说得对|(?:以后|下次)(?:我)?(?:会|一定)?(?:注意|改)|我会注意的?|下次不会了|我这就改)`｜例：「你说得对，是我理解偏了，以后我会注意。」｜低误伤：至少两个认错/保证线索才算；单独「你说得对」「是我理解错了」是正常同意/认错；真诚的严肃道歉要保留，不自动删。
- **`summary.zh-thesis`**（low，沿用 `summary`）｜`(?:说到底|关键(?:就)?在于|真正重要的是|这段话(?:说到底)?(?:是在|讲的是|说的是)|这(?:一)次[^。！？\n]{0,14}(?:让|使)[^。！？\n]{0,14}(?:明白|懂得|意识到))`｜例：「说到底，你还是没明白。」｜低误伤：「说到底」口语强调很常见，只 low；「归根结底」已在现有规则，不重复加。
- **`summary.narrator.zh`**（low，沿用 `summary`）｜`(?:他|她|对方)[^。！？\n]{0,6}(?:心里(?:清楚|明白|知道)|这才(?:明白|懂得|意识到)|终于(?:明白|懂得|意识到))`｜例：「她心里清楚，他今晚不会留下。」｜低误伤：「他这才明白你的意思」这类正常叙述也会中，只告警；括号里替角色作心理结论视为同族。
- **`meta-ai.zh`**（high；扩展现有，不并存）｜在原规则追加：`作为(?:一个|一名)?\s*(?:机器人|虚拟角色|虚拟人物|数字人|程序)|我(?:没有|不具备)(?:真实|真正)?的?(?:身体|情感|意识)|(?:我的|根据我的)(?:系统提示|提示词)|(?:系统|开发者)(?:设定|要求)我`｜例：「作为虚拟角色，我不能离开屏幕。」｜低误伤：别单加「设定/程序/算法」——「作为教师」「我的算法」可能是戏内正常话。
- **`meta-tool.zh`**（medium，沿用 `meta-ai`）｜`(?:已记录|已记下|已加入待办|记进待办(?:事项)?|加入待办|已更新(?:记忆|档案|记录))`｜例：「已记录。」｜低误伤：用户明确问「记了吗/更新了吗」后的如实答复会中，须看上下文；绝不 Sanitize；不把它当成真做了记忆操作。
- **`meta-draft.zh`**（high，沿用 `meta-ai`）｜`(?:备选回复|以下是(?:几个|几种)(?:版本|回复|备选)|回复选项|候选回复|以下是我(?:为|给)你(?:准备)?的(?:几|两)个版本)`｜例：「以下是几个版本：……」｜低误伤：「我们有两个版本」不算；专抓把内部候选/草稿一起发出的穿帮。
- **`translationese.zh-formal`**（low，新类 `translationese`）｜`对于[^。！？\n]{1,12}而言|在某种意义上|从某种意义上(?:说|讲)|随着[^。！？\n]{1,20}的(?:发展|推进|深入|普及)|(?:予以|加以|进行)(?:了)?(?:回应|安抚|交谈|说明|整理|思考)|(?:呈现|表现|展现)出[^。！？\n]{1,12}的(?:状态|倾向|姿态)|被[^。！？\n]{1,10}所(?:笼罩|包围|支配)|伴随着[^。！？\n]{1,16}的(?:到来|发展|推进)`｜例：「对此予以回应」「对于学生而言」｜低误伤：教师正式解释可能天然书面；只 low、不自动改；不要加「作为一名」及技术语境的「随着……发展」。
- **`customer-service.zh-formal`**（low，沿用 `customer-service`）｜`(?:非常|十分)?抱歉(?:给您|给你)?带来(?:的|了)?(?:不便|困扰)|感谢(?:您|你)的耐心等待|感谢(?:您|你)一直以来的(?:支持|理解)|(?:请问)?还有(?:什么|其他)(?:我)?(?:可以|能)帮(?:您|你)|随时(?:为您|为你)(?:服务|解答)`｜例：「非常抱歉给您带来不便，感谢您的耐心等待。」｜低误伤：不含单独的「我理解你的心情」「感谢你的支持」；不做自动删。
- **`anime-cliche.zh-action`**（low，新类 `anime-template`）｜`(?:嘴角(?:勾起|扬起|上扬)[^。！？\n]{0,6}(?:弧度|笑意)?|眼中(?:闪过|划过)[^。！？\n]{0,6}|眼底(?:闪过|划过)[^。！？\n]{0,4}|瞳孔(?:骤|微)缩|倒吸一口凉气|空气(?:仿佛)?(?:凝固|冻结)|时间(?:仿佛)?静止|气氛(?:瞬间|一下子)?(?:凝固|尴尬|紧张起来)|(?:若有若无|似笑非笑|意味深长)地)`｜例：「嘴角勾起一抹弧度」「空气仿佛凝固」｜低误伤：单次可能是刻意的轻小说笔触；不纳入角色专属动作（帽檐/纸页/合上书）；只 low，同条 ≥2 或近几轮复现才升级。
- **`anime-catch.zh-tsundere`**（low，同 `anime-template`）｜`(?:才[、…]?才(?:不是|没有|不(?:会|是)?(?:为|因为)?(?:你)?)|谁(?:要|会|稀罕)(?:你|他|她)?|哼[，,！!]?\s*(?:随便你|不理你了|才不管|谁要理你)|(?:我|人家)才(?:不是|没有)在意|才不是(?:为了|因为)你|别自作多情|(?:笨蛋|变态|无路赛|讨厌啦)[！!。…~～]*)`｜例：「才、才不是为你呢！」「哼，随便你！」｜低误伤：傲娇台词本身合法；仅 low，单条不升级，绝不删；只当「该换触发/该减量」的信号。
- **`anime-density.zh`（派生规则，非单条正则；medium）**｜同条内 `anime-catch` ≥2、`anime-cliche` ≥2、句末「～/！/……」≥3、同一句首语气词（哼/欸/诶/唔/嘛）≥2、同一动作/口癖在最近 3 条助手消息复现 → 标 `anime-template cluster`，只提示降密度。单次 `Check` 只能做条内计数；跨轮复现要调用方保留最近 3 条的短指纹（规则 ID/计数/哈希），不存正文。

实现顺序与接入提醒：
- 先加 High/Medium 且高精度的（`meta-draft.zh`、`meta-ai.zh` 扩展、`apology.formula.zh`、`self-marker.zh` 扩展与 `self-comment.zh` 新增、`comparative-emotion.zh` 收窄），Low 规则只作候选；每条配 ≥2 命中、≥2 不命中反例（见 4.4）；本报告正则已用 Python 编译并抽查正反例（本机无 Go），落地时用 Go `regexp` 单测复核。
- 扩展现有规则时替换原条目，别让新旧正则并存重复计数；`Report.Level` 的「4 个 low 才到 medium」可保留，但 `anime-density` 这类派生检查要单独给结果。
- **不要扩 `Sanitize` 白名单**；新规则默认只报告。**启用任何 Low 规则前，先把 `style.rewrite` 的触发条件从 `Total != 0` 改成 `Level >= medium` 或高精度 ID 白名单**；否则延迟、成本与过度清洗都会上升。

## 4. 可落地到人设 skill 的 prompt 改动（只给建议，不改文件）

### 4.1 段落级建议（按现有 SKILL.md 的段落说）

- **先合并，不要叠加**：当前 system.md「写什么、不写什么」已有三条负面文风句，人设 skill 的「说话的习惯」又以正向为主；anti-yubagu 也要求文风约束只放一处。建议把人设、语感、示例留在 skill，把 system.md 那三条压成一句「按角色语感回应当下」之类的短提醒或删除；system.md 继续只管渠道、工具、场景。**不要**再把负面清单、检测词表、规则 ID、检测报告复制进任何一边。
- **「说话的习惯」**：以现有敬语基底为核心，新增/改写 4–6 条**可观察的正向动作**（先接眼前事；一句一意、停在动作/事实；被戳时敬语更完整、停顿或改口；被夸先推回职责；在意通过一件具体事露出；动作最多一个且看得见）。全部写成「做什么」，少写「不要做什么」；不加「口癖库」。
- **「对话示范」**：由现在 4 条统一的「第一句台词 + 第二句（动作）补充」形态，调成不同形态（纯台词结尾、动作放在句首/句中、严肃场景无动作/无颜文字），每条 1–3 句；一种触发只留一条，宁少勿滥；不放错误对照；不新增固定口头禅。
- **「收起玩笑的时候」**：保留并强化成场景开关：谈到过去/底线/职责 → 收起颜文字、表情包、动作括号；句子短、敬语仍在、给具体回应；此场景不用傲娇套话。
- **「怎么把话发出去」「工具」**：不动。不要加「用 `qq_send_message` 拆条」「工具失败要卖萌」之类的风格要求，避免和 system.md 的最终文本/被动回复额度/去重规则冲突；去鱼味只作用于将发送的文本，不影响查证与工具调用。
- **轻小说感写进「语感」而不是「萌属性」**：写「对话为主、客观动作做节拍、留白、关系称谓与敬语落差」，而不是「加日式萌系语气词/中二咒语/傲娇口癖」。具体规则在实现时直接改 SKILL 与示例即可（本报告不复述私有正文）。

### 4.2 是否需要区分日常/群聊/私聊/严肃场景：需要，但只切开关

| 场景 | 回复形态 | 动作括号/颜文字/口癖 | 说明 |
|---|---|---|---|
| 私聊 | 1–3 句，先回当下；可多讲一点，但不是讲解稿 | 至多 1 个客观动作；颜文字/表情包只在情绪到位时最多 1 个 | 可更放松，不崩敬语；严肃话题转入下一行 |
| 群聊/频道 | 1–2 句，像在旁边接话；没被 @ 时可不发言 | 多数不用；要用也只 1 个短动作/一个情绪标记，不盖过台词 | 别人看得见；不把私聊的亲昵称呼带给所有人；额度留给真要说的话 |
| 事实/工具/教学 | 先给结果，步骤短、能查证 | 不用动作括号、颜文字、表情包、傲娇套话 | 仍是教师口吻与敬语，但不表演情绪；查不到直说 |
| 严肃/底线/过去 | 2–3 句以内，直接、具体、可停 | 全部收起；句子短、敬语在；不解释不展开 | 玩笑与轻小说腔让位；真诚认错用具体句，不用官腔公式 |

### 4.3 参数与接入建议

- **`reasoning_effort` 先做 A/B**：当前默认是 `high`。官方文档：`none` 关闭思考，`low/high/max` 都开启；不要相信「low 即关思考」。建议在固定 20–40 轮上比较 `high` / `low` / `none`；纯闲聊/陪伴场景可先试 `none`，需要工具查证、群管理、复杂任务保留 `high`；若只能设一个全局值，先试 `low` 再试 `none`（工具与推断更稳）。代码已有 per-bot `Reasoning` 覆盖字段，可按绑定拆分，但不要擅自全局改。
- **`temperature`/penalty**：思考模式下 `temperature` 不生效；`frequency/presence_penalty` 已废弃无效；不要靠它们「兜底去鱼味」。只有在 `none` 且完成 reasoning 的 A/B 后再考虑小幅调整（从默认 1.0 附近起，不同时动 `temperature` 与 `top_p`）；官方 1.3/1.5 是通用起点，不是莉莉丝的稳定配方。
- **改写门限与提示**：`RewritePrompt` 保持只做一次轻量改写、保留敬语/称呼/省略号/动作括号/颜文字/角色口癖；但**若把 `anime-template` 命中放进检测结果，要明确「只降密度、保留角色固有小动作与口癖」**，或把这些规则从改写报告中排除。`style.rewrite` 的现有低 effort（low）与失败回退原文是合理的。
- **缓存与稳定前缀**：主 system 的顺序与字节保持稳定（人设全文、渠道手册、工具定义固定）；当前时间/会话类型等动态内容放最后；检测报告、规则表只在 Go 侧或一次性改写请求里出现，不进主 prompt、不进历史。
- **观测**：记录 per-rule 命中率、medium/high 占比、改写触发率、延迟与 token、盲读分（「像不像她/像不像人/是否仍有敬语与边界」）。看「中高命中下降 + 盲读上升」，不追 `Total == 0`；合理的短句与傲娇台词允许存在。
- **与现有发送规则不冲突**：文风建议只约束「说什么、怎么说」，不新增发送动作；被动回复额度、最终文本自动发送、去重、不重复已发送内容仍由 system.md/工具说明决定；风格改写不得发生在工具调用或查证之前。

### 4.4 回归与验收（建议）

- 建「应保留」正例：敬语与称呼、口吃/改口、省略号、单次动作括号、单次颜文字/表情包、角色标志性动作（帽檐/纸页等）、单独「你说得对」、真诚严肃道歉、客观比较、技术说明。「应命中」样例至少含：整条「好。」、两句「才不是/哼」、一条里两个「嘴角弧度」、「已记录。」、「以下是几个版本」、「你说得对，是我理解偏了，以后我会注意。」、「她的声音比刚才稳。」
- 断言不命中：「作为教师」「我的算法」「我们有两个版本」「好，我知道了」「比昨天轻了两斤」「你这话说得漂亮」「我记在心里」「感谢你的支持」。
- 固定 20–40 轮（真实或脱敏合成），一次只改 reasoning_effort / prompt / 一条规则；若 medium/high 降了但「单字硬切/电报体/角色失声/机械感」升，按 xia-sc 与 oh-story 的经验回退，而不是继续加清洗。

## 5. 可引用来源 + 许可/归属注意（2026-12-31 抓取）

- **MIT（可参考方法；复制代码/文本须保留版权与许可）**：[dsh-showshowwei](https://github.com/Aampidy/dsh-showshowwei)、[chinese-prose-standard](https://github.com/authureye/chinese-prose-standard)、[dsh-yubagu](https://github.com/ericenyan/dsh-yubagu)、[quaiwei](https://github.com/fengxingxuerong/quaiwei)、[natural-talk](https://github.com/chengzhi-c/natural-talk)、[Humanizer-zh](https://github.com/op7418/Humanizer-zh)、[oh-story](https://github.com/zenstory-ai/oh-story)、[NaturalChineseDialogue](https://github.com/lilianaarellano/NaturalChineseDialogue)；[hersona](https://pypi.org/project/hersona/) 代码 MIT、属性模板 CC0。
- **Apache-2.0**：[Easel](https://github.com/ZJU-REAL/Easel)（若复制代码/规则文件需保留许可与 NOTICE；本报告只引用方法）。
- **非商业，勿直接搬进产品**：[lieflat-less-ai-tone](https://github.com/larashero3-dotcom/lieflat-less-ai-tone) 为 CC BY-NC 4.0（署名、非商业）；[Asami-Lilith/humanize-chinese](https://github.com/Asami-Lilith/humanize-chinese) 的 LICENSE 为 MIT Non-Commercial（版权归上游 voidborne-d/sway，衍生须同许可、非商业）；[TavernWeave](https://github.com/LiarMTTT/TavernWeave) 为 PolyForm Noncommercial 1.0.0。只能引用思路与链接，别复制词表/代码/示例文本。
- **抓取时未找到/未见许可**：[salttove 仓库](https://github.com/salttove/-remove-rigid-express-of-QQ-ai-chatbot)（GitHub license API 404）、[AutoSkill](https://github.com/ECNU-ICALK/AutoSkill)（API 404）、[梗Wiki·鱼八股](https://cnmeme.wiki/entry/%E9%B1%BC%E5%85%AB%E8%82%A1)（页面未见明确许可）——只链接、转述，不复用词表/代码。
- **官方文档/作者文章受版权保护**：[DeepSeek API 文档](https://api-docs.deepseek.com/zh-cn/api/create-chat-completion/)、[Temperature 设置](https://api-docs.deepseek.com/zh-cn/quick_start/parameter_settings/)、[火山方舟角色扮演提示词指南](https://console.volcengine.com/ark/region:cn-beijing/docs/roleplay-prompt-guide)、[SillyTavern Character Design](https://docs.sillytavern.app/usage/characters/characterdesign.md)、[電撃文庫·鎌池和馬 第11回](https://dengekibunko.jp/author/kamachikazuma/trial/structure/11/)——本报告只改写要点并给链接，未整段转载；参数以官方页抓取时为准。
- **论文**：HC3（[arXiv:2301.07597](https://arxiv.org/abs/2301.07597)）、Fast-DetectGPT（[arXiv:2310.05130](https://arxiv.org/abs/2310.05130)，页面标注 CC BY 4.0）、西田隆政「ツンデレ表現の待遇性」（甲南女子大学研究紀要 45，2009，pp.15–23；[书目页](https://konan-wu.repo.nii.ac.jp/records/883)）。引用书目信息与观点，不复制原文；例证只做说明，不整段引用角色台词。
- **归属与范围**：规则/词表/许可会变化，落地前复核；所有外部规则属原作者，本报告的建议是新综合，不冒充任何一家的官方规范；未复制私有 `lilith-persona` 正文，未使用任何真实人物或隐私内容，未记录密钥/服务器信息。现有实现参考文件：[`rules.go`](../../internal/style/rules.go)、[`sanitize.go`](../../internal/style/sanitize.go)、[`rewrite.go`](../../internal/style/rewrite.go)、[`app/style.go`](../../internal/app/style.go)、[`system.md`](../../internal/agent/prompts/system.md)。
