package app

import (
	"testing"

	"lilith-bot/internal/style"
)

func TestShouldRewriteOnlyOnMediumOrHigh(t *testing.T) {
	cases := []struct {
		level style.Level
		want  bool
	}{
		{style.LevelNone, false},
		{style.LevelLow, false},
		{style.LevelMedium, true},
		{style.LevelHigh, true},
	}
	for _, c := range cases {
		if got := shouldRewrite(style.Report{Level: c.level}); got != c.want {
			t.Errorf("shouldRewrite(level=%s) = %v, want %v", c.level, got, c.want)
		}
	}
}
