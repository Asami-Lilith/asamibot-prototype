package style

import (
	"os"
	"strings"
	"testing"
)

// sampleForRule gives every rule in Rules() at least one input that must hit it.
// TestEveryRuleHasSample asserts that the detector stays wired to real text.
var sampleForRule = map[string]string{
	"opening.first-of-all":          "首先我们需要明确目标。",
	"opening.worth-noting":          "值得一提的是，这很小。",
	"opening.not-hard-to-find":      "不难发现，他在意。",
	"opening.as-we-all-know":        "众所周知，今天下雨。",
	"opening.in-todays-world":       "在当今时代，消息传得很快。",
	"opening.en-it-is-worth-noting": "It is worth noting that the cache is warm.",
	"opening.en-in-todays-world":    "In today's fast-paced world, speed matters.",
	"summary.zh-general":            "综上所述，这件事该这样做。",
	"summary.zh-helpful":            "希望对你有帮助。",
	"summary.zh-discourse":          "由此可见，他并不在意。",
	"summary.zh-thesis":             "说到底，你还是没明白。",
	"summary.narrator.zh":           "她心里清楚，他今晚不会留下。",
	"summary.en-in-conclusion":      "In conclusion, we ship today.",
	"summary.en-i-hope-this-helps":  "I hope this helps.",
	"contrast.not-but":              "这不是巧合，而是安排。",
	"contrast.not-only":             "这不仅省时间，更是省心。",
	"contrast.en-not-only-but":      "This is not only fast but also cheap.",
	"contrast.en-more-than-just":    "It's more than just a tool.",
	"significance.zh-inflation":     "这标志着新的开始。",
	"significance.en-inflation":     "This stands as a milestone.",
	"generic.en-ai-cliches":         "We delve into the tapestry of seamless growth.",
	"triad.zh-sequential":           "首先看需求，其次看实现，最后看测试。",
	"self-marker.zh":                "好，我记下了。",
	"self-comment.zh":               "这句话接得漂亮。",
	"comparative-emotion.zh":        "他的声音比刚才更沉。",
	"comparative-emotion.zh-bare":   "比刚才稳。",
	"comparative-emotion.en":        "Her voice was steadier than before.",
	"meta-ai.zh":                    "作为一个AI语言模型，我无法判断。",
	"meta-ai.zh-persona":            "根据我的设定，我不能离开这里。",
	"meta-tool.zh":                  "已记录。",
	"meta-draft.zh":                 "以下是几个版本：……",
	"meta-ai.en":                    "As an AI language model, I cannot feel.",
	"customer-service.zh":           "如果您还有问题，随时告诉我。",
	"customer-service.zh-ritual":    "感谢您的理解与支持，祝您生活愉快。",
	"customer-service.en":           "Let me know if you have any other questions.",
	"single-cut.zh-standalone":      "好。",
	"staccato.zh-run":               "嗯。好。知道了。",
	"staccato.zh-coda":              "行。那就这样。",
	"apology.zh-officialese":        "你说得对，这一点我认。",
	"apology.formula.zh":            "你说得对，是我理解偏了，以后我会注意。",
	"translationese.zh-formal":      "对于学生而言，这很难理解。",
	"anime-cliche.zh-action":        "空气仿佛凝固，嘴角勾起一抹弧度。",
	"anime-catch.zh-tsundere":       "才不是因为你呢！",
	"punctuation.zh-em-dash":        "她顿了一下——然后开口。",
	"punctuation.en-em-dash":        "This is — at least to me — too much.",
}

func TestRulesAreWellFormed(t *testing.T) {
	rules := Rules()
	if len(rules) == 0 {
		t.Fatal("no rules registered")
	}
	seen := make(map[string]bool, len(rules))
	for _, rule := range rules {
		if rule.ID == "" || rule.Category == "" || rule.Severity == "" || rule.Description == "" || rule.Regexp == nil {
			t.Errorf("incomplete rule: %+v", rule)
		}
		if seen[rule.ID] {
			t.Errorf("duplicate rule id %q", rule.ID)
		}
		seen[rule.ID] = true
		switch rule.Severity {
		case SeverityLow, SeverityMedium, SeverityHigh:
		default:
			t.Errorf("rule %s has invalid severity %q", rule.ID, rule.Severity)
		}
	}
	// Required categories from the design brief.
	for _, cat := range []string{
		CategoryOpening, CategorySummary, CategoryFalseContrast, CategorySignificance,
		CategoryTriad, CategorySelfMarker, CategoryComparativeEmotion, CategoryMetaAI,
		CategoryCustomerService, CategoryPunctuation, CategoryStaccato,
		CategorySingleCut, CategoryApology, CategoryTranslationese, CategoryAnimeTemplate,
	} {
		if !hasCategory(rules, cat) {
			t.Errorf("no rule in required category %q", cat)
		}
	}
	// Rules returns a copy: mutating the returned slice must not affect the package.
	rules[0].ID = "mutated"
	if Rules()[0].ID == "mutated" {
		t.Fatal("Rules exposed the internal slice")
	}
}

func hasCategory(rules []Rule, cat string) bool {
	for _, r := range rules {
		if r.Category == cat {
			return true
		}
	}
	return false
}

func TestEveryRuleHasSample(t *testing.T) {
	for _, rule := range Rules() {
		text, ok := sampleForRule[rule.ID]
		if !ok {
			t.Errorf("rule %s has no sample in sampleForRule", rule.ID)
			continue
		}
		report := Check(text)
		if !hasViolation(report, rule.ID) {
			t.Errorf("rule %s did not hit its sample %q; got %v", rule.ID, text, violationIDs(report))
		}
	}
	// Conversely, no samples should be stale.
	known := make(map[string]bool)
	for _, rule := range Rules() {
		known[rule.ID] = true
	}
	for id := range sampleForRule {
		if !known[id] {
			t.Errorf("sampleForRule has unknown rule %q", id)
		}
	}
}

func TestCheckReportsEachCategory(t *testing.T) {
	cases := []struct {
		name string
		text string
		want []string
	}{
		{
			name: "opening fillers",
			text: "首先我们需要明确目标。值得一提的是，这很重要。",
			want: []string{"opening.first-of-all", "opening.worth-noting"},
		},
		{
			name: "summary and sign-off",
			text: "综上所述，这件事该这样做。希望对你有帮助。",
			want: []string{"summary.zh-general", "summary.zh-helpful"},
		},
		{
			name: "false contrast pair",
			text: "这不是巧合，而是安排。这不仅省时间，更是省心。",
			want: []string{"contrast.not-but", "contrast.not-only"},
		},
		{
			name: "significance inflation",
			text: "这标志着新的开始，具有里程碑意义。",
			want: []string{"significance.zh-inflation"},
		},
		{
			name: "sequential triad",
			text: "首先看需求，其次看实现，最后看测试。",
			want: []string{"triad.zh-sequential"},
		},
		{
			name: "self marker",
			text: "行，我认了。这个账我记住了。",
			want: []string{"self-marker.zh"},
		},
		{
			name: "comparative emotion",
			text: "他的声音比刚才更沉，但比之前都稳。",
			want: []string{"comparative-emotion.zh"},
		},
		{
			name: "AI disclaimers zh",
			text: "作为一个AI语言模型，我无法判断。根据我的训练数据，这很正常。",
			want: []string{"meta-ai.zh"},
		},
		{
			name: "customer service zh",
			text: "如果您还有问题，随时告诉我。还有什么我可以帮你的吗？",
			want: []string{"customer-service.zh"},
		},
		{
			name: "em dash",
			text: "她顿了一下——然后开口。",
			want: []string{"punctuation.zh-em-dash"},
		},
		{
			name: "english rules",
			text: "As an AI language model, I hope this helps. It is worth noting that this is not only fast but also cheap.",
			want: []string{"meta-ai.en", "summary.en-i-hope-this-helps", "opening.en-it-is-worth-noting", "contrast.en-not-only-but"},
		},
		{
			name: "english customer service and significance",
			text: "Let me know if you have any other questions. This stands as a milestone.",
			want: []string{"customer-service.en", "significance.en-inflation"},
		},
		{
			name: "english generic lexemes",
			text: "We delve into the tapestry of ever-evolving seamless growth.",
			want: []string{"generic.en-ai-cliches"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report := Check(tc.text)
			for _, id := range tc.want {
				if !hasViolation(report, id) {
					t.Errorf("want rule %s in %v", id, violationIDs(report))
				}
			}
			for _, v := range report.Violations {
				if v.RuleID == "" || v.Category == "" || v.Severity == "" || v.Message == "" || v.Excerpt == "" {
					t.Errorf("violation missing fields: %+v", v)
				}
				if v.Start < 0 || v.End > len(tc.text) || v.Start >= v.End {
					t.Errorf("bad offsets in %+v (len=%d)", v, len(tc.text))
				}
			}
			for i := 1; i < len(report.Violations); i++ {
				prev, cur := report.Violations[i-1], report.Violations[i]
				if prev.Start > cur.Start || (prev.Start == cur.Start && prev.RuleID > cur.RuleID) {
					t.Errorf("violations not sorted: %v", violationIDs(report))
					break
				}
			}
			if report.Total != len(report.Violations) {
				t.Errorf("Total=%d, len=%d", report.Total, len(report.Violations))
			}
			if report.ByCategory["opening"]+report.ByCategory["summary"]+report.ByCategory["false-contrast"]+
				report.ByCategory["significance"]+report.ByCategory["triad"]+report.ByCategory["self-marker"]+
				report.ByCategory["comparative-emotion"]+report.ByCategory["meta-ai"]+
				report.ByCategory["customer-service"]+report.ByCategory["punctuation"]+
				report.ByCategory["generic-ai"]+report.ByCategory["staccato"]+
				report.ByCategory["single-cut"]+report.ByCategory["apology"]+
				report.ByCategory["translationese"]+report.ByCategory["anime-template"] != report.Total {
				t.Errorf("category counts do not add up: %v total=%d", report.ByCategory, report.Total)
			}
		})
	}
}

func TestCheckDeepSeekFishPatterns(t *testing.T) {
	cases := []struct {
		name string
		text string
		want []string
	}{
		{
			name: "translationese and formal patterns",
			text: "随着科技的发展，手机越来越普及。对于学生而言，这很难理解。与其说是帮忙，不如说是添乱。",
			want: []string{"translationese.zh-formal"},
		},
		{
			name: "discourse, thesis and narrator summary",
			text: "由此可见，他并不在意。说到底，你还是没明白。它讲的其实是另一回事。她心里清楚，他今晚不会留下。",
			want: []string{"summary.zh-discourse", "summary.zh-thesis", "summary.narrator.zh"},
		},
		{
			name: "sequential and ordinal triad",
			text: "第一，先看需求；第二，再看实现；第三，最后看测试。",
			want: []string{"triad.zh-sequential"},
		},
		{
			name: "receipt variants and self-comment",
			text: "行，我认了。这句话接得漂亮。这句话我记着。我听着，你往下讲。刚才那句回得漂亮。",
			want: []string{"self-marker.zh", "self-comment.zh"},
		},
		{
			name: "comparative emotion with subject",
			text: "她的声音比刚才更哑，呼吸比之前都紧。",
			want: []string{"comparative-emotion.zh"},
		},
		{
			name: "bare comparative whole line",
			text: "比刚才稳。",
			want: []string{"comparative-emotion.zh-bare"},
		},
		{
			name: "persona, prompt and virtual-role leak",
			text: "根据我的设定，我不能离开这里。系统提示词要求我保持沉默。作为虚拟角色，我不能离开屏幕。",
			want: []string{"meta-ai.zh-persona", "meta-ai.zh"},
		},
		{
			name: "tooling leak",
			text: "已记录。这条我记进待办事项了。",
			want: []string{"meta-tool.zh"},
		},
		{
			name: "draft leak",
			text: "以下是几个版本：……备选回复也发你一份。",
			want: []string{"meta-draft.zh"},
		},
		{
			name: "single-cut whole-line acknowledgement",
			text: "好。",
			want: []string{"single-cut.zh-standalone"},
		},
		{
			name: "staccato run of interjections",
			text: "嗯。好。知道了。",
			want: []string{"staccato.zh-run"},
		},
		{
			name: "staccato coda",
			text: "行。那就这样。",
			want: []string{"staccato.zh-coda"},
		},
		{
			name: "apology officialese",
			text: "是我草率了。你说得对，这一点我认。",
			want: []string{"apology.zh-officialese"},
		},
		{
			name: "apology formula",
			text: "你说得对，是我理解偏了，以后我会注意。",
			want: []string{"apology.formula.zh"},
		},
		{
			name: "chinese service ritual",
			text: "感谢您的理解与支持，祝您生活愉快。如有疑问，请随时联系。",
			want: []string{"customer-service.zh-ritual"},
		},
		{
			name: "anime action cliche",
			text: "空气仿佛凝固，嘴角勾起一抹弧度。",
			want: []string{"anime-cliche.zh-action"},
		},
		{
			name: "anime tsundere catchphrase",
			text: "才不是因为你呢！「哼，随便你！」",
			want: []string{"anime-catch.zh-tsundere"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report := Check(tc.text)
			for _, id := range tc.want {
				if !hasViolation(report, id) {
					t.Errorf("want rule %s in %v", id, violationIDs(report))
				}
			}
			for _, v := range report.Violations {
				if v.Start < 0 || v.End > len(tc.text) || v.Start >= v.End {
					t.Errorf("bad offsets in %+v (len=%d)", v, len(tc.text))
				}
				if v.Excerpt == "" {
					t.Errorf("empty excerpt in %+v", v)
				}
			}
		})
	}

	levels := []struct {
		text string
		want Level
	}{
		{"好。", LevelLow},
		{"比刚才稳。", LevelLow},
		{"作为虚拟角色，我不能离开屏幕。", LevelHigh},
		{"以下是几个版本：……", LevelHigh},
		{"已记录。", LevelMedium},
		{"你说得对，是我理解偏了，以后我会注意。", LevelMedium},
	}
	for _, tc := range levels {
		if got := Check(tc.text).Level; got != tc.want {
			t.Errorf("level(%q) = %s, want %s", tc.text, got, tc.want)
		}
	}
}

func TestRuleSeverityTiers(t *testing.T) {
	// Low is for patterns that can occur in ordinary dialogue; medium is for
	// clear AI-ish constructions; high is reserved for explicit AI/persona
	// disclosure. This locks the intended risk tiers for the DeepSeek rules.
	want := map[string]Severity{
		"summary.zh-discourse":        SeverityLow,
		"summary.zh-thesis":           SeverityLow,
		"summary.narrator.zh":         SeverityLow,
		"self-marker.zh":              SeverityMedium,
		"self-comment.zh":             SeverityMedium,
		"comparative-emotion.zh":      SeverityMedium,
		"comparative-emotion.zh-bare": SeverityLow,
		"meta-ai.zh":                  SeverityHigh,
		"meta-ai.zh-persona":          SeverityHigh,
		"meta-tool.zh":                SeverityMedium,
		"meta-draft.zh":               SeverityHigh,
		"meta-ai.en":                  SeverityHigh,
		"customer-service.zh-ritual":  SeverityLow,
		"single-cut.zh-standalone":    SeverityLow,
		"staccato.zh-run":             SeverityLow,
		"staccato.zh-coda":            SeverityLow,
		"apology.zh-officialese":      SeverityMedium,
		"apology.formula.zh":          SeverityMedium,
		"translationese.zh-formal":    SeverityLow,
		"anime-cliche.zh-action":      SeverityLow,
		"anime-catch.zh-tsundere":     SeverityLow,
	}
	for _, rule := range Rules() {
		if severity, ok := want[rule.ID]; ok && rule.Severity != severity {
			t.Errorf("rule %s severity = %s, want %s", rule.ID, rule.Severity, severity)
		}
	}
}

func TestCheckLowFalsePositives(t *testing.T) {
	cases := []string{
		// Ordinary Lilith register: polite speech, ellipsis, kaomoji, stage actions.
		"请、请等一下。……那种距离，我还不太习惯。",
		"（轻轻把贝雷帽扶正）真是的，请稍微有点自觉好吗。",
		"……我明白了。请继续吧。(⁄ ⁄•⁄ω⁄•⁄ ⁄)",
		// Anime/character register: stutters, ellipses, keigo, actions and tics.
		"请、请不要这样……",
		"……真是的。",
		"（扶了扶帽檐）",
		"（合上书）",
		"（理齐纸页）",
		"您今天也辛苦了，请早些休息。",
		"（推了推眼镜）原来如此。",
		"「哼，谁要管你。」",
		"我、我才没有在等你呢！",
		"「……我、我只是在做教师该做的事而已。」",
		"「请、请不要这样……」",
		"（鞠躬）非常感谢您的关照。",
		"啊啦啊啦，真是拿你没办法呢。",
		"诶嘿嘿～",
		"唔姆……",
		"（小声）……谢谢。",
		"您、您请用茶。",
		// Live-human interjections that are not AI tics.
		"其实，我确实有点在意。说真的，这没什么。",
		// Ordinary short answers and acknowledgements must not become staccato.
		"好，我知道了。",
		"知道了。",
		"嗯，好。",
		"好的，知道了。",
		"行，那就这样吧。",
		"嗯。好。",
		"晚安。",
		"谢谢。",
		"（轻轻扶正贝雷帽）……请、请等一下。",
		// Comparisons of weight/time are not comparative emotion.
		"比昨天轻了两斤。",
		"这比昨天轻了两斤。",
		"这比昨天冷一点。",
		"比刚才轻了两斤。",
		"他比刚才轻了两斤。",
		"他的声音比昨天更哑。",
		"这杯水比刚才更热了。",
		// "AI" inside a compound or a role is not an AI disclaimer.
		"作为人工智能专业的学生，我……",
		"作为AI工程师，我……",
		"作为 AI 安全研究者，我不太赞成。",
		"作为一个AI爱好者，我很感兴趣。",
		"作为教师，我不能偏心。",
		"I am an AI researcher, not a model.",
		// Ordinary memory/recognition verbs, not receipts or apology officialese.
		"我记住了你的名字。",
		"我会把这件事记进笔记本。",
		"我认出了他。",
		"这句话稳住了局面。",
		"我记在心里。",
		"我听着。",
		"你这话说得漂亮。",
		"你说得对。",
		"是我理解错了。",
		"以后我会注意。",
		"感谢你的支持。",
		"我理解你的心情。",
		"你的感受我完全理解。",
		"我们有两个版本。",
		"我的算法很准。",
		"这杯水放得很稳。",
		"这个方案很平。",
		"我不拦你。",
		"我不催你。",
		"我跟他一起去。",
		"回去睡吧。",
		"你自己掂量吧。",
		"他稳住了局面。",
		"我这就回去。",
		"我理解你的感受。",
		"他稳稳地接住了那只杯子。",
		"根据我的经验，这很正常。",
		"我的训练强度很大。",
		"我的设定很简单：每天跑步。",
		// Self-marker phrases used as ordinary verbs, not as a receipt.
		"我记住了单词表。",
		"我认了错人。",
		// Not the contrast frame, not the triad, not significance inflation.
		"这不是我的错。",
		"他不仅会说中文。",
		"这是新的开始。",
		// Normal English.
		"She stood by the window and said nothing.",
		"I will remember this.",
	}
	for _, text := range cases {
		report := Check(text)
		if report.Total != 0 {
			t.Errorf("false positive for %q: %v", text, FormatReport(report))
		}
	}
}

// Anime/character voice is allowed to be polite, flustered, ellipsis-heavy and
// punctuated with em dashes. Those may trigger the low-severity punctuation
// advisory, but must never make a message look medium/high AI-ish on their own.
func TestCheckAnimeVoiceNeverMediumOrHigh(t *testing.T) {
	cases := []string{
		"「诶——？」",
		"「呜哇——好厉害！」",
		"呜啊，帽子要掉了——",
		"「才、才不是……才不是那样呢！」",
		"才、才不是那样！",
		"请、请不要这样……",
		"请、请不要再靠近了……",
		"「那个……请问，可以稍微等一会儿吗？」",
		"（轻轻把贝雷帽扶正）……真是的。",
		"（把脸埋进围巾里）……笨蛋。",
		"「……我、我只是在做教师该做的事而已。」",
		"「哼。才、才不是为了你呢！」",
		"「哼，随便你！」",
		"「哼，谁要管你。」",
		"（双手合十）拜托您了。",
		"（歪头）诶嘿嘿～",
		"「……笨蛋。」",
		"呜……笨蛋。",
		"（扶了扶帽檐）",
		"（合上书）",
		"（理齐纸页）",
		"(⁄ ⁄•⁄ω⁄•⁄ ⁄)",
		"您今天也辛苦了，请早些休息。",
		"（鞠躬）非常感谢您的关照。",
		"「诶？你、你说什么？」",
		"（深吸一口气）……好，我准备好了。",
		"啊啦啊啦，真是拿你没办法呢。",
		"唔姆……",
	}
	for _, text := range cases {
		report := Check(text)
		if report.Level == LevelMedium || report.Level == LevelHigh {
			t.Errorf("anime/character line reached %s: %q (%v)", report.Level, text, FormatReport(report))
		}
		for _, v := range report.Violations {
			if v.Severity == SeverityMedium || v.Severity == SeverityHigh {
				t.Errorf("anime/character line hit %s (%s) in %q", v.RuleID, v.Severity, text)
			}
		}
	}
}

func TestCheckSkipsCodeAndURLs(t *testing.T) {
	cases := []string{
		"看这段代码：\n```\n综上所述，我认了。比刚才更沉。首先我们需要明确。\n```\n就这样。",
		"~~~\n作为AI语言模型，我无法判断。\n~~~\n结束。",
		"他说 `综上所述，我认了` 就完了。",
		"双反引号里的 ``我记下了`` 也不算。",
		"链接 https://example.com/综上所述/我认了?q=比刚才更沉 就是了。",
		"![说明](https://example.com/我认了.png) 仅说明文字在链接外。",
	}
	for _, text := range cases {
		report := Check(text)
		if report.Total != 0 {
			t.Errorf("code/URL should be skipped for %q: %v", text, FormatReport(report))
		}
	}
	// Text outside the fenced block still gets flagged.
	text := "综上所述，这是真的。\n```\n综上所述，这是代码。\n```"
	report := Check(text)
	if !hasViolation(report, "summary.zh-general") {
		t.Fatal("rule outside the fence was not reported")
	}
	if len(report.Violations) != 1 {
		t.Errorf("want exactly 1 violation outside the fence, got %v", violationIDs(report))
	}
}

func TestCheckLevels(t *testing.T) {
	cases := []struct {
		text string
		want Level
	}{
		{"晚安。", LevelNone},
		{"众所周知，今天下雨。", LevelLow},
		{"众所周知。值得一提的是，不难发现。综上所述，晚安。", LevelMedium}, // four low hits escalate to medium
		{"这不是巧合，而是安排。", LevelMedium},
		{"作为AI，我无法判断。", LevelHigh},
	}
	for _, tc := range cases {
		report := Check(tc.text)
		if report.Level != tc.want {
			t.Errorf("level(%q)=%q, want %q; report=%v", tc.text, report.Level, tc.want, violationIDs(report))
		}
	}
}

func TestCheckEmpty(t *testing.T) {
	report := Check("")
	if report.Total != 0 || len(report.Violations) != 0 || report.Level != LevelNone {
		t.Fatalf("unexpected empty report: %+v", report)
	}
	if report.Violations == nil || report.ByCategory == nil || report.BySeverity == nil {
		t.Fatalf("report maps/slices should be non-nil for JSON: %+v", report)
	}
}

func TestSanitizeFillerAndIdempotence(t *testing.T) {
	in := "首先我们需要明确目标。值得一提的是，这件事很重要。综上所述，大家意见一致。希望对你有帮助。请、请等一下——我还没说完。其实……确实有点难为情。"
	want := "目标。这件事很重要。大家意见一致。请、请等一下——我还没说完。其实……确实有点难为情。"
	out, changes := Sanitize(in)
	if out != want {
		t.Fatalf("Sanitize:\n got %q\nwant %q", out, want)
	}
	if len(changes) < 4 {
		t.Fatalf("want at least 4 changes, got %d", len(changes))
	}
	for _, c := range changes {
		if c.RuleID == "" || c.Before == "" {
			t.Errorf("bad change record: %+v", c)
		}
		if !strings.Contains(in, c.Before) {
			t.Errorf("change Before %q not in intermediate text", c.Before)
		}
	}
	seen := make(map[string]bool)
	for _, c := range changes {
		seen[c.RuleID] = true
	}
	for _, id := range []string{"opening.first-of-all", "opening.worth-noting", "summary.zh-general", "summary.zh-helpful"} {
		if !seen[id] {
			t.Errorf("expected a change for %s, got %v", id, seen)
		}
	}
	again, changes2 := Sanitize(out)
	if again != out || len(changes2) != 0 {
		t.Fatalf("Sanitize is not idempotent: %q -> %q (%d changes)", out, again, len(changes2))
	}
}

func TestSanitizePreservesPersonaAndFacts(t *testing.T) {
	cases := []string{
		"（轻轻扶正贝雷帽）……请、请等一下。",
		"其实，我确实有点在意。说真的，这没什么。",
		"比昨天轻了两斤。",
		"好，我认了。这个账我记住了。",
		"她顿了一下——然后开口。",
		"（⁄ ⁄•⁄ω⁄•⁄ ⁄）",
		"看 https://example.com/综上所述 和 `综上所述，我认了`。",
		"我记住了单词表。",
		"As an AI researcher, I disagree.",
		"I hope this helps you.",
		// Character voice and ordinary filler words are never sanitized.
		"才、才不是那样！",
		"请、请不要这样……",
		"诶——？",
		"……真是的。",
		"（扶了扶帽檐）",
		"（把脸埋进围巾里）……笨蛋。",
		"嗯。好。知道了。",
		"我理解了，请不要在意。其实我确实有点高兴。说真的！",
		// The conservative whitelist leaves meta/tooling lines and ambiguous
		// idioms to the report and the optional rewrite.
		"根据我的设定，我不能离开这里。",
		"这条我记进待办事项了。",
		"归根到底他还是走了。",
		"简而言之是我的口头禅。",
		"看 `需要指出的是，例子` 和 https://example.com/需要指出的是 就行。",
	}
	for _, text := range cases {
		out, changes := Sanitize(text)
		if out != text || len(changes) != 0 {
			t.Errorf("Sanitize changed protected text %q -> %q (%d changes)", text, out, len(changes))
		}
	}
}

func TestSanitizeKeepsNewRulePhrases(t *testing.T) {
	// STYLE-RESEARCH §3: the new DeepSeek-fish rules are report-only;
	// Sanitize's whitelist is intentionally not expanded. In particular, Low
	// hits such as single-word lines or anime catchphrases never auto-delete.
	cases := []string{
		"在当今时代，消息传得很快。",
		"需要指出的是，他在意。不可否认的是，这很难。",
		"显而易见，这不是我的错。",
		"作为AI语言模型，我无法判断。",
		"简而言之，这事该这样做。",
		"比刚才稳。",
		"好。",
		"嗯。好。知道了。",
		"行。那就这样。",
		"已记录。",
		"以下是几个版本：……",
		"才、才不是那样！",
		"空气仿佛凝固，嘴角勾起一抹弧度。",
		"对于学生而言，这很难理解。",
	}
	for _, text := range cases {
		out, changes := Sanitize(text)
		if out != text || len(changes) != 0 {
			t.Errorf("Sanitize changed report-only text %q -> %q (%d changes)", text, out, len(changes))
		}
	}
}

func TestSanitizeEnglishSignOffs(t *testing.T) {
	in := "As an AI language model, I cannot feel that. I hope this helps. Thanks."
	want := "I cannot feel that. Thanks."
	out, changes := Sanitize(in)
	if out != want {
		t.Fatalf("Sanitize:\n got %q\nwant %q", out, want)
	}
	if len(changes) != 2 {
		t.Fatalf("want 2 changes, got %d: %+v", len(changes), changes)
	}
	if again, more := Sanitize(out); again != out || len(more) != 0 {
		t.Fatalf("not idempotent: %q -> %q", out, again)
	}
}

func TestSanitizeOnlyDeletesFiller(t *testing.T) {
	// Sanitize never rewrites contrast, self-markers or em dashes; that is left
	// to the report and the optional rewrite.
	in := "这不是巧合，而是安排。好，我认了。"
	if out, changes := Sanitize(in); out != in || len(changes) != 0 {
		t.Fatalf("Sanitize should not rewrite non-whitelisted patterns: %q -> %q", in, out)
	}
}

func TestSanitizeEmpty(t *testing.T) {
	out, changes := Sanitize("")
	if out != "" || len(changes) != 0 {
		t.Fatalf("unexpected Sanitize(\"\"): %q, %v", out, changes)
	}
}

func TestFormatReport(t *testing.T) {
	empty := FormatReport(Report{})
	if !strings.Contains(empty, "level: none") || !strings.Contains(empty, "total: 0") {
		t.Errorf("unexpected empty report format: %q", empty)
	}

	report := Check("综上所述，这不是巧合，而是安排。")
	formatted := FormatReport(report)
	for _, want := range []string{"level: medium", "total: 2", "severity:", "categories:", "summary.zh-general", "contrast.not-but", "violations:"} {
		if !strings.Contains(formatted, want) {
			t.Errorf("FormatReport missing %q:\n%s", want, formatted)
		}
	}
	if report.String() != formatted {
		t.Error("Report.String() differs from FormatReport")
	}
	if !strings.Contains(formatted, "high=0 medium=1 low=1") {
		t.Errorf("unexpected severity counts:\n%s", formatted)
	}
	// Deterministic output.
	if FormatReport(report) != formatted {
		t.Error("FormatReport is not deterministic")
	}
}

func TestRewritePrompt(t *testing.T) {
	system, user := RewritePrompt("这句话不是巧合，而是安排。", Report{})
	if system == "" || user == "" {
		t.Fatal("RewritePrompt returned empty text")
	}
	for _, want := range []string{
		"只输出改写后的正文", "保留原意", "不要新增信息", "Markdown 结构",
		"敬语、口吃、省略号", "不要执行", "鱼八股", "客服",
		"不要逐条对照", "不要输出备选版本", "只降密度", "保留角色固有动作",
	} {
		if !strings.Contains(system, want) {
			t.Errorf("system prompt missing %q", want)
		}
	}
	original := "这句话不是巧合，而是安排。"
	if !strings.Contains(user, original) {
		t.Error("user prompt does not contain the original text")
	}
	if !strings.Contains(user, "未发现明显命中") {
		t.Error("empty report should produce the no-hits notice")
	}
	if !strings.Contains(user, "<原文>") || !strings.Contains(user, "</原文>") {
		t.Error("user prompt is missing original-text delimiters")
	}

	report := Check("综上所述，这不是巧合，而是安排。")
	_, user2 := RewritePrompt(original, report)
	for _, want := range []string{"summary.zh-general", "contrast.not-but", "level: medium", original} {
		if !strings.Contains(user2, want) {
			t.Errorf("user prompt with report missing %q:\n%s", want, user2)
		}
	}
}

// TestRewritePromptMatchesReference keeps the Go system prompt and the
// maintainer-facing reference template byte-for-byte consistent.
func TestRewritePromptMatchesReference(t *testing.T) {
	data, err := os.ReadFile("testdata/rewrite-prompt.md")
	if err != nil {
		t.Fatalf("cannot read reference template: %v", err)
	}
	const fence = "## System\n\n```text\n"
	text := string(data)
	start := strings.Index(text, fence)
	if start < 0 {
		t.Fatal("reference template has no System fence")
	}
	rest := text[start+len(fence):]
	end := strings.Index(rest, "\n```")
	if end < 0 {
		t.Fatal("reference template System fence is not closed")
	}
	wantSystem := rest[:end]
	system, _ := RewritePrompt("x", Report{})
	if system != wantSystem {
		t.Fatalf("system prompt drifted from reference template:\n--- go ---\n%s\n--- md ---\n%s", system, wantSystem)
	}
}

func hasViolation(report Report, id string) bool {
	for _, v := range report.Violations {
		if v.RuleID == id {
			return true
		}
	}
	return false
}

func violationIDs(report Report) []string {
	ids := make([]string, 0, len(report.Violations))
	for _, v := range report.Violations {
		ids = append(ids, v.RuleID)
	}
	return ids
}
