package agent

import (
	"strings"
	"unicode"
)

// IsMetaAck detects acknowledgement-only final text that would duplicate a
// tool-sent message or add noise.
func IsMetaAck(text string) bool {
	t := strings.TrimSpace(text)
	t = strings.Trim(t, "（）()[]【】。.!！?？~～ ")
	switch t {
	case "已发送", "已回复", "发送成功", "回复成功", "已完成", "结束回合", "已结束", "沉默", "保持沉默", "不回复", "略", "……", "…", "...":
		return true
	}
	if strings.HasPrefix(t, "（已") && strings.HasSuffix(t, "）") && len([]rune(t)) <= 10 {
		return true
	}
	return false
}

// IsGarbled flags obviously corrupted output (replacement chars, control
// characters, or the same line repeated many times).
func IsGarbled(text string) bool {
	t := strings.TrimSpace(text)
	if t == "" {
		return false
	}
	r := []rune(t)
	bad := 0
	for _, c := range r {
		if c == unicode.ReplacementChar || (c < 0x20 && c != '\n' && c != '\r' && c != '\t') || (c >= 0x7f && c < 0xa0) {
			bad++
		}
	}
	if len(r) >= 12 && float64(bad)/float64(len(r)) > 0.08 {
		return true
	}
	lines := strings.Split(t, "\n")
	if len(lines) >= 6 {
		counts := map[string]int{}
		for _, l := range lines {
			l = strings.TrimSpace(l)
			if l != "" {
				counts[l]++
			}
		}
		for _, n := range counts {
			if n >= 5 {
				return true
			}
		}
	}
	return false
}

func normalizeText(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// RepeatsSent reports whether final repeats content already sent in this turn.
func RepeatsSent(final string, sent []string) bool {
	nf := normalizeText(final)
	if nf == "" {
		return false
	}
	for _, s := range sent {
		ns := normalizeText(s)
		if ns == "" || len([]rune(ns)) < 4 {
			continue
		}
		if nf == ns {
			return true
		}
		// A short closing acknowledgement that is entirely part of a sent
		// message should not be sent again.
		if len([]rune(nf)) >= 6 && strings.Contains(ns, nf) {
			return true
		}
	}
	return false
}
