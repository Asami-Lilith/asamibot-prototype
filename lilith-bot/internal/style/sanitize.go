package style

import (
	"regexp"
	"strings"
)

// sentenceStart preserves the sentence boundary (start of text, a newline, or
// the punctuation that ends the previous sentence) while allowing leading
// spaces/tabs after it. Group 1 is the prefix kept by "$1".
const sentenceStart = `(^|[.!?][ \t]+|[。！？!?\n])[ \t]*`

// safeEdit is a deterministic deletion that is safe on its own. Each replacement
// keeps group 1 (the sentence prefix) and drops only the filler text.
type safeEdit struct {
	id   string
	re   *regexp.Regexp
	repl string
}

// safeEdits is deliberately small: it only removes stock document-style
// phrases and assistant sign-offs at a sentence boundary. It does not remove
// persona tics, interjections such as 其实/确实/说真的, em dashes, or complete
// contrast constructions; those are left to the report and the optional LLM
// rewrite. STYLE-RESEARCH §3 recommends not extending this whitelist: new
// detection rules are report-only, and low-severity hits should never trigger
// automatic deletion.
var safeEdits = []safeEdit{
	{
		id:   "opening.first-of-all",
		re:   regexp.MustCompile(sentenceStart + `首先[，,、]?[ \t]*(?:我们需要明确(?:的是)?|需要明确(?:的是)?|必须明确(?:的是)?|我们要明确(?:的是)?)[，,：:]?[ \t]*`),
		repl: "$1",
	},
	{
		id:   "opening.worth-noting",
		re:   regexp.MustCompile(sentenceStart + `值得(?:一提|注意)的是[，,：:]?[ \t]*`),
		repl: "$1",
	},
	{
		id:   "opening.not-hard-to-find",
		re:   regexp.MustCompile(sentenceStart + `不难(?:发现|看出)[，,：:]?[ \t]*`),
		repl: "$1",
	},
	{
		id:   "opening.as-we-all-know",
		re:   regexp.MustCompile(sentenceStart + `众所周知[，,：:]?[ \t]*`),
		repl: "$1",
	},
	{
		id:   "summary.zh-general",
		re:   regexp.MustCompile(sentenceStart + `(?:综上所述|总的来说|总而言之|归根结底|总体而言|整体来看)[，,：:]?[ \t]*`),
		repl: "$1",
	},
	{
		id:   "summary.zh-helpful",
		re:   regexp.MustCompile(sentenceStart + `(?:希望(?:这|以上|这些|上面的)(?:些)?(?:内容|回答|信息|建议)?(?:能|可以)?对(?:你|您)有所?帮助|希望(?:对你|对您)(?:有所|有)?帮助|希望这能帮到你)[。！!]?[ \t]*`),
		repl: "$1",
	},
	{
		id:   "summary.en-i-hope-this-helps",
		re:   regexp.MustCompile(sentenceStart + `(?i:I hope (?:this|that) helps)(?:[.!][ \t]*|$)`),
		repl: "$1",
	},
	{
		id:   "meta-ai.en",
		re:   regexp.MustCompile(sentenceStart + `(?i:As an AI(?: (?:language model|assistant))?),[ \t]*`),
		repl: "$1",
	},
}

// Sanitize removes a conservative whitelist of sentence-start fillers and
// assistant sign-offs and returns the result plus a record of every change.
// It is deterministic, idempotent and never invents text: everything not
// matched is copied byte-for-byte. Offsets in Change refer to the intermediate
// string at the time that change was applied.
func Sanitize(text string) (string, []Change) {
	out := text
	var changes []Change
	for {
		changed := false
		for _, edit := range safeEdits {
			next, applied := applySafeEdit(out, edit)
			if len(applied) == 0 {
				continue
			}
			out = next
			changes = append(changes, applied...)
			changed = true
		}
		if !changed {
			break
		}
	}
	return out, changes
}

func applySafeEdit(s string, edit safeEdit) (string, []Change) {
	matches := edit.re.FindAllStringSubmatchIndex(s, -1)
	if len(matches) == 0 {
		return s, nil
	}
	var b strings.Builder
	changes := make([]Change, 0, len(matches))
	last := 0
	for _, m := range matches {
		start, end := m[0], m[1]
		if start == end {
			continue
		}
		b.WriteString(s[last:start])
		after := string(edit.re.ExpandString(nil, edit.repl, s, m))
		b.WriteString(after)
		changes = append(changes, Change{
			RuleID: edit.id,
			Start:  start,
			End:    end,
			Before: s[start:end],
			After:  after,
		})
		last = end
	}
	b.WriteString(s[last:])
	return b.String(), changes
}
