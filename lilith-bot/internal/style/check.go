package style

import (
	"regexp"
	"sort"
	"strings"
)

// maxExcerptRunes caps Violation.Excerpt so a report line stays readable even
// when a rule (such as the triad pattern) matches several sentences.
const maxExcerptRunes = 60

var urlPattern = regexp.MustCompile(`https?://[^\s<>"'）)\]]+`)

// Check scans text with every rule and returns an advisory report. Markdown
// code blocks, inline code and raw URLs are excluded so that quoted rules or
// code are never mistaken for the assistant's own phrasing. Chinese and English
// rules share the same pass; all offsets are byte offsets.
func Check(text string) Report {
	report := Report{
		Violations: make([]Violation, 0),
		ByCategory: make(map[string]int),
		BySeverity: make(map[string]int),
	}
	if text == "" {
		report.Level = LevelNone
		return report
	}

	skip := excludedRanges(text)
	for _, rule := range rules {
		for _, loc := range rule.Regexp.FindAllStringIndex(text, -1) {
			start, end := loc[0], loc[1]
			if start >= end || overlaps(skip, start, end) {
				continue
			}
			report.Violations = append(report.Violations, Violation{
				RuleID:   rule.ID,
				Category: rule.Category,
				Severity: rule.Severity,
				Start:    start,
				End:      end,
				Excerpt:  excerpt(text[start:end], maxExcerptRunes),
				Message:  rule.Description,
			})
		}
	}

	sort.SliceStable(report.Violations, func(i, j int) bool {
		a, b := report.Violations[i], report.Violations[j]
		if a.Start != b.Start {
			return a.Start < b.Start
		}
		if a.End != b.End {
			return a.End < b.End
		}
		return a.RuleID < b.RuleID
	})
	report.Total = len(report.Violations)
	for _, v := range report.Violations {
		report.ByCategory[v.Category]++
		report.BySeverity[string(v.Severity)]++
	}
	report.Level = levelFor(report.Violations)
	return report
}

func levelFor(violations []Violation) Level {
	high, medium, low := 0, 0, 0
	for _, v := range violations {
		switch v.Severity {
		case SeverityHigh:
			high++
		case SeverityMedium:
			medium++
		case SeverityLow:
			low++
		}
	}
	switch {
	case high > 0:
		return LevelHigh
	case medium > 0 || low >= 4:
		return LevelMedium
	case low > 0:
		return LevelLow
	default:
		return LevelNone
	}
}

// excludedRanges returns byte ranges that must not be reported: fenced code
// blocks, inline code spans and URLs.
func excludedRanges(text string) [][2]int {
	ranges := codeFenceRanges(text)
	for _, loc := range urlPattern.FindAllStringIndex(text, -1) {
		ranges = append(ranges, [2]int{loc[0], loc[1]})
	}
	inline := inlineCodeRanges(text, ranges)
	ranges = append(ranges, inline...)
	return ranges
}

func codeFenceRanges(text string) [][2]int {
	var ranges [][2]int
	offset := 0
	fence := ""
	fenceStart := 0
	for offset < len(text) {
		lineEnd := strings.IndexByte(text[offset:], '\n')
		next := len(text)
		if lineEnd >= 0 {
			next = offset + lineEnd + 1
		}
		line := text[offset:next]
		trimmed := strings.TrimLeft(line, " \t")
		marker := ""
		switch {
		case strings.HasPrefix(trimmed, "```"):
			marker = "```"
		case strings.HasPrefix(trimmed, "~~~"):
			marker = "~~~"
		}
		if fence == "" {
			if marker != "" {
				fence = marker
				fenceStart = offset
			}
		} else if marker == fence {
			ranges = append(ranges, [2]int{fenceStart, next})
			fence = ""
		}
		offset = next
	}
	if fence != "" {
		ranges = append(ranges, [2]int{fenceStart, len(text)})
	}
	return ranges
}

// inlineCodeRanges pairs runs of backticks of equal length, outside the ranges
// already excluded (fences, URLs). Unmatched backticks are ignored.
func inlineCodeRanges(text string, skip [][2]int) [][2]int {
	var out [][2]int
	for i := 0; i < len(text); {
		if text[i] != '`' || inRanges(skip, i) {
			i++
			continue
		}
		n := 0
		for i+n < len(text) && text[i+n] == '`' {
			n++
		}
		closeAt := -1
		for j := i + n; j < len(text); {
			if text[j] != '`' {
				j++
				continue
			}
			m := 0
			for j+m < len(text) && text[j+m] == '`' {
				m++
			}
			if m == n {
				closeAt = j
				break
			}
			j += m
		}
		if closeAt < 0 {
			i += n
			continue
		}
		out = append(out, [2]int{i, closeAt + n})
		i = closeAt + n
	}
	return out
}

func inRanges(ranges [][2]int, pos int) bool {
	for _, r := range ranges {
		if pos >= r[0] && pos < r[1] {
			return true
		}
	}
	return false
}

func overlaps(ranges [][2]int, start, end int) bool {
	for _, r := range ranges {
		if start < r[1] && end > r[0] {
			return true
		}
	}
	return false
}

func excerpt(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "…"
}
