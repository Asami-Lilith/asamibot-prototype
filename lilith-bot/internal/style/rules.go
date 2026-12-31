package style

import "regexp"

// rules is the ordered rule set. RE2 only: no lookbehind, lookahead or
// backreferences. Every pattern requires at least one literal, so a match can
// never be empty.
//
// Severity reflects false-positive risk as well as strength: low means the
// pattern is a useful hint but can occur in ordinary speech (or is deliberately
// persona-adjacent, such as anime-template), medium means a clear AI-ish
// construction, high means explicit out-of-character AI/persona/draft
// disclosure. Short words that are also good character lines ("稳", "很平",
// "我不拦", "不催", "我跟", "回去睡", "你自己掂量") are never banned as bare
// words; only whole-line or complete-phrase structures are matched.
var rules = []Rule{
	{
		ID:          "opening.first-of-all",
		Category:    CategoryOpening,
		Severity:    SeverityLow,
		Description: "「首先，我们需要明确」式开场铺垫：删掉铺垫，直接说结论或第一件事。",
		Regexp:      regexp.MustCompile(`首先[，,、]?\s*(?:我们需要明确(?:的是)?|需要明确(?:的是)?|必须明确(?:的是)?|我们要明确(?:的是)?)`),
	},
	{
		ID:          "opening.worth-noting",
		Category:    CategoryOpening,
		Severity:    SeverityLow,
		Description: "「值得一提的是 / 值得注意的是」是强调性拐杖词，删掉，直接说那件事。",
		Regexp:      regexp.MustCompile(`值得(?:一提|注意)的是`),
	},
	{
		ID:          "opening.not-hard-to-find",
		Category:    CategoryOpening,
		Severity:    SeverityLow,
		Description: "「不难发现 / 不难看出」是铺垫句，删掉，直接陈述。",
		Regexp:      regexp.MustCompile(`不难(?:发现|看出)`),
	},
	{
		ID:          "opening.as-we-all-know",
		Category:    CategoryOpening,
		Severity:    SeverityLow,
		Description: "「众所周知」是套话开场，删掉或换成具体范围。",
		Regexp:      regexp.MustCompile(`众所周知`),
	},
	{
		ID:          "opening.in-todays-world",
		Category:    CategoryOpening,
		Severity:    SeverityLow,
		Description: "「在当今时代 / 在当今社会」是空泛开场，直接说现在发生的具体事。",
		Regexp:      regexp.MustCompile(`在当今(?:这个)?(?:时代|社会|世界)`),
	},
	{
		ID:          "opening.en-it-is-worth-noting",
		Category:    CategoryOpening,
		Severity:    SeverityLow,
		Description: "English filler clause (\"it is worth noting that …\"): drop it and state the point.",
		Regexp:      regexp.MustCompile(`(?i)\b(?:it is|it's) (?:worth noting|important to note|worth mentioning)(?: that)?\b`),
	},
	{
		ID:          "opening.en-in-todays-world",
		Category:    CategoryOpening,
		Severity:    SeverityLow,
		Description: "English stock opener (\"in today's fast-paced world\"): replace with the concrete situation.",
		Regexp:      regexp.MustCompile(`(?i)\bin today's (?:fast-paced|digital|modern|ever-changing) world\b`),
	},
	{
		ID:          "summary.zh-general",
		Category:    CategorySummary,
		Severity:    SeverityLow,
		Description: "「综上所述 / 总的来说 / 总而言之 / 归根结底」是总结癖开场，删掉，或换成具体回扣句。",
		Regexp:      regexp.MustCompile(`(?:综上所述|总的来说|总而言之|归根结底|归根到底|总体而言|整体来看|从整体来看|总体来看|概括来说|简而言之|一言以蔽之)[，,、：:]?`),
	},
	{
		ID:          "summary.zh-helpful",
		Category:    CategorySummary,
		Severity:    SeverityLow,
		Description: "「希望对你有帮助」是助手式收尾，角色对话里删掉；要表达就换成具体的下一步。",
		Regexp:      regexp.MustCompile(`希望(?:这|以上|这些|上面的)?[^。！？!?\n]{0,16}(?:对(?:你|您)|能|可以)?(?:有所)?(?:帮助|有用)`),
	},
	{
		ID:          "summary.en-in-conclusion",
		Category:    CategorySummary,
		Severity:    SeverityLow,
		Description: "English summary opener (\"In conclusion / To sum up\"): cut it or use a concrete callback.",
		Regexp:      regexp.MustCompile(`(?i)\b(?:in conclusion|to sum up|to summarize|in summary)\b`),
	},
	{
		ID:          "summary.en-i-hope-this-helps",
		Category:    CategorySummary,
		Severity:    SeverityLow,
		Description: "English assistant sign-off (\"I hope this helps\"): remove it in dialogue.",
		Regexp:      regexp.MustCompile(`(?i)\b(?:i hope (?:this|that) helps|hope (?:this|that) helps)\b[.!]?`),
	},
	{
		ID:          "summary.zh-discourse",
		Category:    CategorySummary,
		Severity:    SeverityLow,
		Description: "议论腔路标（「需要指出的是 / 由此可见 / 不可否认 / 换言之 / 平心而论」）：删掉路标，直接说事实或判断。",
		Regexp:      regexp.MustCompile(`(?:需要(?:指出|强调|说明)的是|必须(?:指出|强调)的是|由此可见|由此可以看出|不可否认(?:的是)?|毋庸置疑(?:的是)?|毫无疑问|不言而喻|显而易见|如前所述|正如我们所知|换句话说|换言之|更进一步(?:说|的是)|客观(?:地)?(?:说|来讲)|平心而论)`),
	},
	{
		ID:          "summary.zh-thesis",
		Category:    CategorySummary,
		Severity:    SeverityLow,
		Description: "总结癖/点题金句（「说到底 / 关键在于 / 真正重要的是 / 讲的其实是 / 这告诉我们」）：闲聊说完就停，不必再点一遍“讲的其实是”。",
		Regexp:      regexp.MustCompile(`(?:说到底|关键(?:就)?在于|真正重要的是|这段话(?:说到底)?(?:是在|讲的是|说的是)|这(?:一)次[^。！？\n]{0,14}(?:让|使)[^。！？\n]{0,14}(?:明白|懂得|意识到)|(?:说|讲|谈)(?:穿了|白了)[，,]?\s*(?:其实)?(?:就)?(?:是|在说)|(?:它|这|那)?(?:讲|说|谈)的其实(?:就)?是|(?:这|那)(?:一切)?(?:其实)?(?:告诉|说明)(?:了)?我们|本质上[，,]?\s*(?:其实)?(?:就是|不过是|只是在))`),
	},
	{
		ID:          "summary.narrator.zh",
		Category:    CategorySummary,
		Severity:    SeverityLow,
		Description: "替角色作心理结论（「她心里清楚 / 他这才明白 / 他终于意识到」）：只 low；“他这才明白你的意思”也会中，当作复核信号，不自动删。",
		Regexp:      regexp.MustCompile(`(?:他|她|对方)[^。！？\n]{0,6}(?:心里(?:清楚|明白|知道)|这才(?:明白|懂得|意识到)|终于(?:明白|懂得|意识到))`),
	},
	{
		ID:          "contrast.not-but",
		Category:    CategoryFalseContrast,
		Severity:    SeverityMedium,
		Description: "「不是……而是……」式假对比：直接说结论，或把两件具体的事并列。",
		Regexp:      regexp.MustCompile(`(?:不是|并非)[^。！？!?\n]{1,28}?而是`),
	},
	{
		ID:          "contrast.not-only",
		Category:    CategoryFalseContrast,
		Severity:    SeverityMedium,
		Description: "「不仅……更是/而且……」式递进排比：直接说结论，别用结构词抬气势。",
		Regexp:      regexp.MustCompile(`(?:不仅仅?|不只)[^。！？!?\n]{1,28}?(?:更是|而且|甚至)`),
	},
	{
		ID:          "contrast.en-not-only-but",
		Category:    CategoryFalseContrast,
		Severity:    SeverityLow,
		Description: "English \"not only … but also\" construction: state the two facts directly.",
		Regexp:      regexp.MustCompile(`(?i)\bnot only\b[^.!?\n]{1,80}?\bbut also\b`),
	},
	{
		ID:          "contrast.en-more-than-just",
		Category:    CategoryFalseContrast,
		Severity:    SeverityLow,
		Description: "English \"more than just / not just a … but\" contrast frame: say what it is.",
		Regexp:      regexp.MustCompile(`(?i)\b(?:more than just|not (?:just|merely) (?:a|an|the)\b[^.!?\n]{1,50}?\bbut)\b`),
	},
	{
		ID:          "significance.zh-inflation",
		Category:    CategorySignificance,
		Severity:    SeverityMedium,
		Description: "「标志着 / 具有里程碑意义 / 注入新动能 / 奠定坚实基础 / 开启新篇章」等意义拔高：改成它实际改变了什么。",
		Regexp:      regexp.MustCompile(`(?:标志着|见证了|具有里程碑意义|里程碑式|注入(?:了)?新(?:的)?动能|奠定(?:了)?坚实基础|书写(?:了|着)?新篇章|彰显了|凸显了|意义重大|意义深远|(?:开启|翻开|谱写|书写)(?:了|着)?新(?:的)?(?:篇章|纪元|一页)|(?:注入|增添)(?:了)?(?:源源不断的?|强劲的?|新(?:的)?)?(?:动能|动力|活力))`),
	},
	{
		ID:          "significance.en-inflation",
		Category:    CategorySignificance,
		Severity:    SeverityMedium,
		Description: "English significance inflation (\"stands as / testament to / paves the way\"): replace with the concrete change.",
		Regexp:      regexp.MustCompile(`(?i)\b(?:stands? as|serves? as a testament|testament to|plays? a (?:crucial|pivotal|vital) role|underscores? the importance|marks? a (?:major )?milestone|paves? the way for|ushers? in a new era)\b`),
	},
	{
		ID:          "generic.en-ai-cliches",
		Category:    CategoryGenericAI,
		Severity:    SeverityLow,
		Description: "English generic AI lexemes (delve into / tapestry / seamless / leverage / showcase / ever-evolving): prefer plain words.",
		Regexp:      regexp.MustCompile(`(?i)\b(?:delve|delves|delving) into\b|\b(?:tapestry|beacon|cornerstone)\b|\b(?:seamless(?:ly)?|leverag(?:e|es|ing)|foster(?:s|ing)?|showcas(?:e|es|ing)|underscor(?:e|es|ing))\b|\bever-(?:evolving|changing)\b`),
	},
	{
		ID:          "triad.zh-sequential",
		Category:    CategoryTriad,
		Severity:    SeverityMedium,
		Description: "「首先……其次……最后……」或「第一，……第二，……第三，……」三段式铺陈：打散顺序，两项通常就够；按时间或因果直接说。",
		Regexp:      regexp.MustCompile(`(?s)首先.{0,300}?其次.{0,300}?最后|第一[，,、：:].{0,200}?第二[，,、：:].{0,200}?第三[，,、：:]`),
	},
	{
		ID:          "self-marker.zh",
		Category:    CategorySelfMarker,
		Severity:    SeverityMedium,
		Description: "自指标记（「我记下了 / 我认了 / 这话我收下了 / 这个账我记住了 / 这句话我记着 / 我听着，你往下讲 / 行，我认」）：是在给“我在听”盖章；保留单独的“我听着”“我记在心里”，这里只认盖章结构；改成直接回应或下一步动作。",
		Regexp:      regexp.MustCompile(`(?:我记下了|我记得了|我记住了|我认了|我认下来|我认这个|(?:这|那)?句?话我收下(?:了)?|(?:这|那)?句?话我留着|(?:这|那)?句?话我接着了|(?:这(?:一)?句(?:话)?|你(?:这|那)句(?:话)?)我(?:记着|收着|接着了|留着了?)|(?:这|那)(?:个)?账我记(?:住|下)了?|(?:这|那)?条我认|(?:这|那)?句我认|我听着[，,]\s*你(?:接着)?(?:往下)?讲|行[，,。：:]\s*我认)(?:[，,。！？!?…\s"」』）)]|$)`),
	},
	{
		ID:          "self-comment.zh",
		Category:    CategorySelfMarker,
		Severity:    SeverityMedium,
		Description: "自指点评/自评（「这句话稳 / 这句话接得漂亮 / 刚才那句接得漂亮 / 这句话我不接 / 没接你那句话」）：对上一句打分或报“接没接住”；句首锚定，不误伤「你这话说得漂亮」；直接回内容，不评价这句话本身。",
		Regexp:      regexp.MustCompile(`(?m)(?:^|[。！？；\n「“"'（(])[ \t]*(?:(?:这句话|这话)(?:很|真|够|挺)?(?:稳|直|平|漂亮|够劲|接得漂亮|接得好|接住了|我不接|我接了)|(?:我)?(?:刚才)?(?:那|这)(?:一)?句(?:话)?[^。！？\n]{0,4}?(?:接得|回得|说得)(?:漂亮|稳|好|有水平|不错)|(?:我)?没接你的?(?:那|这)?句(?:话)?|(?:这|那)?(?:句|条)我不接)(?:[，,。！？!?…\s"」』）)]|$)`),
	},
	{
		ID:          "comparative-emotion.zh",
		Category:    CategoryComparativeEmotion,
		Severity:    SeverityMedium,
		Description: "比较式情绪（「声音比刚才更沉 / 语气比之前都稳 / 没抖但比刚才轻」）：必须有声音/身体主语；改成身体反应或行为变化，别报情绪刻度。",
		Regexp:      regexp.MustCompile(`(?:声音|嗓音|语气|语调|眼神|目光|神色|表情|心跳|呼吸|手指|指尖|肩膀|喉咙)[^。！？!?\n]{0,10}?比(?:刚才|之前(?:的)?都|之前|先前|方才|刚刚|上次|那会儿)[^。！？!?\n]{0,8}?(?:更|都|还要)?\s*(?:沉|稳|轻|重|强|硬|平|直|冷|软|紧|慢|快|亮|哑|颤|缓|松)(?:了|了一点|一些|几分)?`),
	},
	{
		ID:          "comparative-emotion.zh-bare",
		Category:    CategoryComparativeEmotion,
		Severity:    SeverityLow,
		Description: "无主语的整行裸比较（「比刚才稳。」「比之前都沉。」）：只 low、只认整行、只告警；普通「比昨天轻了两斤」「这比昨天冷一点」不进。",
		Regexp:      regexp.MustCompile(`(?m)^[ \t]*比(?:刚才|之前|先前|方才|刚刚|上次|那会儿)[^。！？!?\n]{0,8}?(?:更|都|还要)?(?:沉|稳|轻|重|强|硬|平|直|冷|软|紧|慢|快|亮|哑|颤|缓|松)(?:了|了一点|一些|几分)?[。.!！?？…~～ \t]*$`),
	},
	{
		ID:          "comparative-emotion.en",
		Category:    CategoryComparativeEmotion,
		Severity:    SeverityMedium,
		Description: "English comparative emotion (\"steadier than before\"): write the gesture or behaviour instead.",
		Regexp:      regexp.MustCompile(`(?i)\b(?:steadier|heavier|lighter|calmer|quieter|softer|sharper|firmer|deeper|harder|flatter|tenser|looser|weaker|stronger|brighter|dimmer|colder|warmer|lower) than (?:before|a moment ago|just now|earlier|last time|the last time)\b`),
	},
	{
		ID:          "meta-ai.zh",
		Category:    CategoryMetaAI,
		Severity:    SeverityHigh,
		Description: "AI/虚拟角色自述（「作为 AI / 作为虚拟角色 / 根据我的训练数据 / 我没有真实的情感」）：出戏且破坏角色，删掉或换成角色自己的说法。只认“作为一个……”完整结构，不误伤「作为教师」「我的算法」。",
		Regexp:      regexp.MustCompile(`(?i)作为(?:一个|一名)?\s*(?:AI|人工智能|语言模型|大语言模型)(?:\s*(?:助手|语言模型|模型))?(?:[，,。：:]|$)|作为(?:一个|一名)?\s*(?:机器人|虚拟角色|虚拟人物|数字人|程序)(?:[，,。：:]|$)|根据我的训练数据|我的训练数据(?:显示|表明)|我的训练语料(?:显示|表明)?|我(?:只是|不过是|是)(?:一个|一名|个)?\s*(?:AI|人工智能|语言模型|大语言模型)(?:助手|语言模型|模型)?(?:[，,。！？!?]|$)|我(?:没有|不具备)(?:真实|真正)的?(?:情感|感受|情绪)|我(?:没有|不具备)(?:真实|真正)?的?(?:身体|意识)`),
	},
	{
		ID:          "meta-ai.zh-persona",
		Category:    CategoryMetaAI,
		Severity:    SeverityHigh,
		Description: "人设穿帮（「根据我的设定 / 系统提示词里 / 我的角色设定是 / 系统设定我」）：角色不该知道自己是被设定的；删掉，用角色自己的话回应。不单加「设定 / 程序 / 算法」这些戏内也正常的词。",
		Regexp:      regexp.MustCompile(`(?i)(?:根据|按照|基于|依据)我的(?:角色|人物)?设定|我的(?:角色|人物)?设定(?:里|中|告诉|要求|规定|是|不允许|不能)|(?:我的|根据我的)(?:系统提示|提示词)|(?:系统)?提示词(?:里|中|告诉|要求|规定|是)|提示词(?:告诉|要求)(?:我|了)|我的开发者(?:告诉|要求|设定|让我)|(?:系统|开发者)(?:设定|要求)我|我被(?:设定|规定|要求)(?:成|为)`),
	},
	{
		ID:          "meta-tool.zh",
		Category:    CategoryMetaAI,
		Severity:    SeverityMedium,
		Description: "工具化穿帮（「已记录 / 已加入待办 / 记进待办事项 / 写入记忆库」）：把聊天当后台任务汇报；只认整句“已记录”或明确的待办/记忆库结构，「已记录在笔记本上」不算；绝不 Sanitize，也不把它当成真做了记忆操作。",
		Regexp:      regexp.MustCompile(`(?m)(?:^|[。！？!?…\n])[ \t]*(?:已记录(?:了)?|已记下(?:了)?|已加入待办(?:事项)?|加入待办(?:事项)?|已更新(?:了)?(?:记忆|档案|记录))(?:[。.!！?？…\s"」』）)]|$)|(?:记|写|加|存|归|放)(?:进|入|到)(?:待办事项|待办(?:列表|清单)?|记忆库|数据库|档案库)`),
	},
	{
		ID:          "meta-draft.zh",
		Category:    CategoryMetaAI,
		Severity:    SeverityHigh,
		Description: "草稿/备选穿帮（「以下是几个版本 / 备选回复 / 候选回复 / 回复选项」）：把内部候选一起发给对方；直接发选定后的那一句。「我们有两个版本」不算。",
		Regexp:      regexp.MustCompile(`(?:备选回复|以下是(?:几个|几种)(?:版本|回复|备选)|回复选项|候选回复|以下是我(?:为|给)你(?:准备)?的(?:几|两)个版本)`),
	},
	{
		ID:          "meta-ai.en",
		Category:    CategoryMetaAI,
		Severity:    SeverityHigh,
		Description: "English AI disclaimer (\"As an AI / I am an AI / based on my training data\"): out of character; remove or use the persona's own voice.",
		Regexp:      regexp.MustCompile(`(?i)\bas an AI(?: language model| assistant| model)?[,.!?]|\bI(?:'m| am) an? (?:AI|artificial intelligence)(?: assistant| language model| model)?(?:[,.;!?]|$)|\b(?:according to|based on) my training (?:data|knowledge)\b|\bmy training data (?:shows|suggests|indicates)\b|\bI (?:don't|do not) have (?:real |actual |genuine )(?:feelings|emotions)\b|\bI(?:'m| am) (?:just )?(?:a )?(?:language model|chatbot)(?:[,.;!?]|$)|\bI (?:was|have been) trained on (?:a |the )?(?:dataset|corpus|training data)\b`),
	},
	{
		ID:          "customer-service.zh",
		Category:    CategoryCustomerService,
		Severity:    SeverityLow,
		Description: "客服/助手收尾话术（「有什么可以帮您 / 如果您还有问题随时告诉我」）：换成当前角色自己的说法或删掉。",
		Regexp:      regexp.MustCompile(`(?:有|还有)什么(?:我)?可以帮(?:你|您|到(?:你|您))?(?:的吗|吗|的)?|如果(?:你|您)(?:还)?有(?:任何|其他|别的)?(?:问题|需要)[^。！？!?\n]{0,20}|随时(?:告诉|找|联系|问)(?:我|我一下)|很高兴(?:为|能帮)(?:你|您)|请问还有(?:什么|别的)(?:可以帮|需要)`),
	},
	{
		ID:          "customer-service.zh-ritual",
		Category:    CategoryCustomerService,
		Severity:    SeverityLow,
		Description: "客服/公文式客套（「感谢您的理解与支持 / 感谢您一直以来的支持 / 如有疑问请随时联系 / 祝您生活愉快 / 敬请谅解」）：角色对话里删掉或换成自己的话；不含单独的「感谢你的支持」「我理解你的心情」。",
		Regexp:      regexp.MustCompile(`感谢(?:你|您)的(?:理解与支持|支持与理解|耐心等待|宝贵(?:的)?(?:意见|反馈)|反馈)|感谢(?:你|您)一直以来的(?:支持|理解)|(?:非常|十分|深感)?抱歉(?:给(?:你|您))?带来(?:了)?(?:不便|麻烦|困扰)|(?:敬请|请)(?:你|您)?谅解|给(?:你|您)带来(?:了)?不便(?:敬请)?(?:谅解|原谅)|(?:如有|若有)(?:任何)?(?:疑问|问题|需要)[^。！？!?\n]{0,12}(?:联系|咨询|告知|反馈|拨打)|(?:欢迎|期待)(?:你|您)的(?:反馈|回复|再次(?:光临|咨询))|祝(?:你|您)(?:生活愉快|工作顺利|一切顺利|用餐愉快|有个愉快的一天)|随时(?:为|给)(?:你|您)(?:服务|解答)`),
	},
	{
		ID:          "customer-service.en",
		Category:    CategoryCustomerService,
		Severity:    SeverityLow,
		Description: "English assistant sign-off (\"How can I help / let me know if you have any other questions / feel free to ask\"): cut it.",
		Regexp:      regexp.MustCompile(`(?i)\b(?:how (?:can|may) I (?:help|assist) you|what can I (?:help|do)(?: (?:for )?you)?(?: with)?|is there anything else (?:I can help(?: you)? with|you(?:'d| would) like)|let me know if (?:you have|there(?:'s| is)) (?:any )?(?:other |more )?questions?|feel free to (?:ask|reach out|let me know)|happy to help|I'd be happy to help)\b`),
	},
	{
		ID:          "single-cut.zh-standalone",
		Category:    CategorySingleCut,
		Severity:    SeverityLow,
		Description: "单字整行硬切（整条只回「好。」「行。」「稳。」）：只 low、只认整行，单次只告警、绝不 Sanitize；普通多字短答「好，我知道了」不算。",
		Regexp:      regexp.MustCompile(`(?m)^[ \t]*(?:好|行|嗯|稳|对|是|认|成|可以)[。.!！?？…~～]*[ \t]*$`),
	},
	{
		ID:          "staccato.zh-run",
		Category:    CategoryStaccato,
		Severity:    SeverityLow,
		Description: "单字/短应答硬切成句（「嗯。好。知道了。」）：至少三个一两字的应答各自成句；普通一句「好。」「知道了。」不算。多用在对话里会像机器回车。",
		Regexp:      regexp.MustCompile(`(?:^|[。！？!?…\n])\s*(?:(?:嗯|呃|哦|噢|喔|啊|诶|唉|咳|好|行|对|是|中|成|可以|好吧|行吧|收到|知道了|明白了|懂了|了解|嗯哼)[。！？!?…]\s*){3,}`),
	},
	{
		ID:          "staccato.zh-coda",
		Category:    CategoryStaccato,
		Severity:    SeverityLow,
		Description: "「行。那就这样。」式句号碎句 + 收束台词：一两个短应答后紧跟「那就这样 / 就这样 / 先这样 / 到此为止」；普通「行，那就这样吧。」不算。",
		Regexp:      regexp.MustCompile(`(?:^|[。！？!?…\n])\s*(?:嗯|呃|哦|噢|喔|啊|诶|唉|咳|好|行|对|是|中|成)[。！？!?…](?:\s*(?:嗯|呃|哦|噢|喔|啊|诶|唉|咳|好|行|对|是|中|成)[。！？!?…])?\s*(?:那就这样|就这样|先这样|到此为止)(?:吧)?(?:[。！？!?…]|$)`),
	},
	{
		ID:          "apology.zh-officialese",
		Category:    CategoryApology,
		Severity:    SeverityMedium,
		Description: "认错官腔（「是我草率了 / 我认 / 你说得对，这一点我认 / 我检讨」）：像在走整改流程；改成角色自己的道歉或下一步做法。单独的「你说得对」「是我不好」不算。",
		Regexp:      regexp.MustCompile(`(?:是我(?:太)?(?:草率|武断|鲁莽|轻率|想当然|考虑不周|没考虑清楚|疏忽|狭隘)了|(?:你说得对|你说的是|你批评得对)[，,：:\s]\s*(?:这一点|这点|这)?我认|我认(?:这个错|这一点|这个)|我承认(?:这一点|这点|这个错)|我检讨|是我没(?:说清楚|考虑周到|考虑周全|站稳立场)|我收回(?:刚才)?(?:的话|那句)|(?:^|[。！？!?…，,\s])我认)(?:[，,。！？!?…\s"」』）)]|$)`),
	},
	{
		ID:          "apology.formula.zh",
		Category:    CategoryApology,
		Severity:    SeverityMedium,
		Description: "认错/保证公式（「你说得对，是我理解偏了，以后我会注意」）：至少两个认错/保证线索才算；单独「你说得对」「是我理解错了」「以后我会注意」不算；真诚的严肃道歉要保留，不自动删。",
		Regexp:      regexp.MustCompile(`(?:你说得对|你说得没错|你指出的[^。！？\n]{0,8}(?:对|正确)|是我(?:理解|想)(?:错|偏)了|是我没想周全|我(?:完全)?接受(?:批评|指正|你的意见))[^。！？\n]{0,30}(?:是我(?:理解|想)(?:错|偏)了|是我没想周全|你说得对|(?:以后|下次)(?:我)?(?:会|一定)?(?:注意|改)|我会注意的?|下次不会了|我这就改)`),
	},
	{
		ID:          "translationese.zh-formal",
		Category:    CategoryTranslationese,
		Severity:    SeverityLow,
		Description: "翻译腔/公文腔（「对于……而言 / 在某种意义上 / 随着……的发展 / 予以回应 / 呈现出……的状态 / 被……所笼罩 / 伴随着……的到来 / 与其说……不如说」）：只 low、默认只告警；教师正式解释可能天然书面，不自动改。",
		Regexp:      regexp.MustCompile(`对于[^。！？\n]{1,12}而言|在某种意义上|从某种意义上(?:说|讲)|随着[^。！？\n]{1,20}的(?:发展|推进|深入|普及)|(?:予以|加以|进行)(?:了)?(?:回应|安抚|交谈|说明|整理|思考)|(?:呈现|表现|展现)出[^。！？\n]{1,12}的(?:状态|倾向|姿态)|被[^。！？\n]{1,10}所(?:笼罩|包围|支配)|伴随着[^。！？\n]{1,16}的(?:到来|发展|推进)|与其说[^。！？\n]{1,30}?不如说`),
	},
	{
		ID:          "anime-cliche.zh-action",
		Category:    CategoryAnimeTemplate,
		Severity:    SeverityLow,
		Description: "二次元套路动作（「嘴角勾起一抹弧度 / 空气仿佛凝固 / 倒吸一口凉气 / 意味深长地」）：仅 low，只降密度、保留角色固有动作/口癖；单次可能是刻意的轻小说笔触，不自动删，帽檐/纸页/合上书等角色动作不算。",
		Regexp:      regexp.MustCompile(`(?:嘴角(?:勾起|扬起|上扬)[^。！？\n]{0,6}(?:弧度|笑意)?|眼中(?:闪过|划过)[^。！？\n]{0,6}|眼底(?:闪过|划过)[^。！？\n]{0,4}|瞳孔(?:骤|微)缩|倒吸一口凉气|空气(?:仿佛)?(?:凝固|冻结)|时间(?:仿佛)?静止|气氛(?:瞬间|一下子)?(?:凝固|尴尬|紧张起来)|(?:若有若无|似笑非笑|意味深长)地)`),
	},
	{
		ID:          "anime-catch.zh-tsundere",
		Category:    CategoryAnimeTemplate,
		Severity:    SeverityLow,
		Description: "傲娇套路口癖（「才、才不是 / 哼，随便你 / 笨蛋 / 才不是因为你」）：仅 low，只降密度、保留角色固有口癖；单条合法、不自动删，只作“该换触发/该减量”的信号。",
		Regexp:      regexp.MustCompile(`(?:才[、…]?才(?:不是|没有|不(?:会|是)?(?:为|因为)?(?:你)?)|谁(?:要|会|稀罕)(?:你|他|她)?(?:[，,。！!？?…~～\s]|$)|(?:^|[。！？；\n「“"'（(])[ \t]*哼[，,！!]?\s*(?:随便你|不理你了|才不管|谁要理你)|(?:我|人家)才(?:不是|没有)在意|才不是(?:为了|因为)你|别自作多情|(?:笨蛋|变态|无路赛|讨厌啦)[！!。…~～]*)`),
	},
	{
		ID:          "punctuation.zh-em-dash",
		Category:    CategoryPunctuation,
		Severity:    SeverityLow,
		Description: "破折号补充/转折（——）：角色语气需要时可留；成片出现才改逗号或句号（默认只告警）。",
		Regexp:      regexp.MustCompile(`——`),
	},
	{
		ID:          "punctuation.en-em-dash",
		Category:    CategoryPunctuation,
		Severity:    SeverityLow,
		Description: "Repeated spaced em dashes in English: usually a turn/explanation tic; keep a single one if it is really the voice.",
		Regexp:      regexp.MustCompile(`(?:[ \t]—[ \t][^\n]{0,120}){2,}`),
	},
}

// Rules returns a copy of the active rule set. The Regexp pointers are shared
// and safe for concurrent use.
func Rules() []Rule {
	out := make([]Rule, len(rules))
	copy(out, rules)
	return out
}
