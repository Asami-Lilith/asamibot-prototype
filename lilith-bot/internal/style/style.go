// Package style detects and lightly cleans AI-ish phrasing ("AI 腔") and the
// fixed micro-phrases DeepSeek role-play tends to repeat ("鱼八股") in outgoing
// chat messages. It has no external dependencies and no I/O side effects.
//
// The detector is advisory: a high severity finding means the phrase is clearly
// out of character or unreliable, but Sanitize only applies a conservative
// whitelist of safe deletions and never strips persona markers such as polite
// speech, ellipses, kaomoji or role-specific tics.
package style

import "regexp"

// Severity is how strongly a rule's hit suggests out-of-character / AI-ish text.
type Severity string

const (
	SeverityLow    Severity = "low"
	SeverityMedium Severity = "medium"
	SeverityHigh   Severity = "high"
)

// Level is the overall report verdict. Any high hit is high; any medium hit, or
// four or more low hits, is medium; otherwise low when something was found.
type Level string

const (
	LevelNone   Level = "none"
	LevelLow    Level = "low"
	LevelMedium Level = "medium"
	LevelHigh   Level = "high"
)

// Rule categories. These are stable identifiers for CLI filters and metrics.
const (
	CategoryOpening            = "opening"
	CategorySummary            = "summary"
	CategoryFalseContrast      = "false-contrast"
	CategorySignificance       = "significance"
	CategoryGenericAI          = "generic-ai"
	CategoryTriad              = "triad"
	CategorySelfMarker         = "self-marker"
	CategoryComparativeEmotion = "comparative-emotion"
	CategoryStaccato           = "staccato"
	CategorySingleCut          = "single-cut"
	CategoryApology            = "apology"
	CategoryTranslationese     = "translationese"
	CategoryAnimeTemplate      = "anime-template"
	CategoryMetaAI             = "meta-ai"
	CategoryCustomerService    = "customer-service"
	CategoryPunctuation        = "punctuation"
)

// Rule is one detection rule. Regexp is a Go RE2 expression (no lookbehind,
// lookahead or backreferences) whose matches are reported verbatim.
type Rule struct {
	ID          string         `json:"id"`
	Category    string         `json:"category"`
	Severity    Severity       `json:"severity"`
	Description string         `json:"description"`
	Regexp      *regexp.Regexp `json:"-"`
}

// Violation is one rule hit. Start and End are byte offsets into the scanned
// text, matching Go regexp indices; Excerpt is the matched text trimmed and
// shortened for display.
type Violation struct {
	RuleID   string   `json:"rule_id"`
	Category string   `json:"category"`
	Severity Severity `json:"severity"`
	Start    int      `json:"start"`
	End      int      `json:"end"`
	Excerpt  string   `json:"excerpt"`
	Message  string   `json:"message"`
}

// Report is the result of Check. Counts are by category and severity; Total is
// len(Violations). Violations are sorted by byte offset, then rule id.
type Report struct {
	Violations []Violation    `json:"violations"`
	Total      int            `json:"total"`
	ByCategory map[string]int `json:"by_category"`
	BySeverity map[string]int `json:"by_severity"`
	Level      Level          `json:"level"`
}

// Change is one deterministic replacement made by Sanitize. Start and End are
// byte offsets into the text at the moment that replacement was applied (edits
// are applied in order, so offsets of later edits refer to the already-shortened
// text); Before and After are the exact replaced and inserted substrings.
type Change struct {
	RuleID string `json:"rule_id"`
	Start  int    `json:"start"`
	End    int    `json:"end"`
	Before string `json:"before"`
	After  string `json:"after"`
}
