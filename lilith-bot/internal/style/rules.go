package style

import "regexp"

// rules is the ordered rule set. RE2 only: no lookbehind, lookahead or
// backreferences. Every pattern requires at least one literal, so a match can
// never be empty.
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
		Regexp:      regexp.MustCompile(`(?:综上所述|总的来说|总而言之|归根结底|总体而言|整体来看)[，,、：:]?`),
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
		Description: "「标志着 / 具有里程碑意义 / 注入新动能 / 奠定坚实基础」等意义拔高：改成它实际改变了什么。",
		Regexp:      regexp.MustCompile(`(?:标志着|见证了|具有里程碑意义|里程碑式|注入(?:了)?新(?:的)?动能|奠定(?:了)?坚实基础|书写(?:了|着)?新篇章|彰显了|凸显了|意义重大|意义深远)`),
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
		Description: "「首先……其次……最后……」三段式铺陈：打散顺序，两项通常就够；按时间或因果直接说。",
		Regexp:      regexp.MustCompile(`(?s)首先.{0,300}?其次.{0,300}?最后`),
	},
	{
		ID:          "self-marker.zh",
		Category:    CategorySelfMarker,
		Severity:    SeverityMedium,
		Description: "自指标记（「我记下了 / 我认了 / 这话我收下了 / 这个账我记住了」）：是在给“我在听”盖章；改成直接回应或下一步动作。",
		Regexp:      regexp.MustCompile(`(?:我记下了|我记住了|我认了|我认下来|我认这个|(?:这|那)话我收下(?:了)?|(?:这|那)话我留着|(?:这|那)(?:个)?账我记(?:住|下)了?|这条我认|这句我认|(?:这|那)条我不接|(?:这|那)句我不接|没接你(?:那|这)句|行[，,]\s*我认)(?:[，,。！？!?…\s]|$)`),
	},
	{
		ID:          "comparative-emotion.zh",
		Category:    CategoryComparativeEmotion,
		Severity:    SeverityMedium,
		Description: "比较式情绪（「比刚才更沉 / 比之前都稳」）：像在报告情绪刻度；改成身体反应或行为变化。",
		Regexp:      regexp.MustCompile(`比(?:刚才|之前|上次|先前)[^。！？!?\n]{0,6}?(?:更|都|还要)?\s*(?:沉|稳|轻|重|强|硬|平|直)`),
	},
	{
		ID:          "comparative-emotion.en",
		Category:    CategoryComparativeEmotion,
		Severity:    SeverityMedium,
		Description: "English comparative emotion (\"steadier than before\"): write the gesture or behaviour instead.",
		Regexp:      regexp.MustCompile(`(?i)\b(?:steadier|heavier|lighter|calmer|quieter|softer|sharper|firmer) than (?:before|a moment ago|just now|earlier)\b`),
	},
	{
		ID:          "meta-ai.zh",
		Category:    CategoryMetaAI,
		Severity:    SeverityHigh,
		Description: "AI 身份自述（「作为 AI / 根据我的训练数据 / 我没有真实的情感」）：出戏且破坏角色，删掉或换成角色自己的说法。",
		Regexp:      regexp.MustCompile(`作为(?:一个|一名)?\s*(?:AI|人工智能|语言模型|大语言模型)(?:\s*(?:助手|语言模型|模型))?(?:[，,。：:]|$)|根据我的训练数据|我的训练数据(?:显示|表明)|我(?:只是|不过是|是)(?:一个|一名|个)?\s*(?:AI|人工智能|语言模型|大语言模型)(?:助手|语言模型|模型)?(?:[，,。！？!?]|$)|我(?:没有|不具备)(?:真实|真正)?的?(?:情感|感受)`),
	},
	{
		ID:          "meta-ai.en",
		Category:    CategoryMetaAI,
		Severity:    SeverityHigh,
		Description: "English AI disclaimer (\"As an AI / I am an AI / based on my training data\"): out of character; remove or use the persona's own voice.",
		Regexp:      regexp.MustCompile(`(?i)\bas an AI(?: language model| assistant)?[,.!?]|\bI(?:'m| am) an? (?:AI|artificial intelligence)(?: assistant| language model| model)?(?:[,.;!?]|$)|\b(?:according to|based on) my training (?:data|knowledge)\b|\bmy training data (?:shows|suggests|indicates)\b`),
	},
	{
		ID:          "customer-service.zh",
		Category:    CategoryCustomerService,
		Severity:    SeverityLow,
		Description: "客服/助手收尾话术（「有什么可以帮您 / 如果您还有问题随时告诉我」）：换成当前角色自己的说法或删掉。",
		Regexp:      regexp.MustCompile(`(?:有|还有)什么(?:我)?可以帮(?:你|您|到(?:你|您))?(?:的吗|吗|的)?|如果(?:你|您)(?:还)?有(?:任何|其他|别的)?(?:问题|需要)[^。！？!?\n]{0,20}|随时(?:告诉|找|联系|问)(?:我|我一下)|很高兴(?:为|能帮)(?:你|您)|请问还有(?:什么|别的)(?:可以帮|需要)`),
	},
	{
		ID:          "customer-service.en",
		Category:    CategoryCustomerService,
		Severity:    SeverityLow,
		Description: "English assistant sign-off (\"How can I help / let me know if you have any other questions / feel free to ask\"): cut it.",
		Regexp:      regexp.MustCompile(`(?i)\b(?:how (?:can|may) I (?:help|assist) you|what can I (?:help|do)(?: (?:for )?you)?(?: with)?|is there anything else (?:I can help(?: you)? with|you(?:'d| would) like)|let me know if (?:you have|there(?:'s| is)) (?:any )?(?:other |more )?questions?|feel free to (?:ask|reach out|let me know)|happy to help|I'd be happy to help)\b`),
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
