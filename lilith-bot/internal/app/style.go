package app

import (
	"context"
	"log/slog"
	"strings"

	"lilith-bot/internal/config"
	"lilith-bot/internal/llm"
	"lilith-bot/internal/style"
)

// styleGuard applies the deterministic sanitizer and, when configured, one
// LLM rewrite pass. It is only attached when style.enabled is true.
type styleGuard struct {
	cfg    config.StyleConfig
	log    *slog.Logger
	client *llm.Client
}

func (g *styleGuard) Rewrite(ctx context.Context, text string) (string, bool, error) {
	original := text
	if g.cfg.IsLint() {
		if cleaned, changes := style.Sanitize(text); len(changes) > 0 && strings.TrimSpace(cleaned) != "" {
			text = cleaned
			g.log.Debug("style.sanitized", "changes", len(changes))
		}
	}
	if !g.cfg.IsRewrite() || g.client == nil {
		return text, text != original, nil
	}
	report := style.Check(text)
	// Low-severity hits are common and harmless; only spend an extra LLM
	// rewrite on medium/high findings. Otherwise every casual message with a
	// single low hit would pay a second model call and risk over-cleaning.
	if !shouldRewrite(report) {
		return text, text != original, nil
	}
	system, user := style.RewritePrompt(text, report)
	comp, err := g.client.Chat(ctx, llm.Request{Messages: []llm.Message{
		llm.TextMessage("system", system),
		llm.TextMessage("user", user),
	}}, "lilith-style-rewrite", nil)
	if err != nil {
		return text, text != original, nil
	}
	out := strings.TrimSpace(comp.Content)
	if out == "" || out == text {
		return text, text != original, nil
	}
	// One safe cleanup pass after the rewrite, never a loop.
	if cleaned, _ := style.Sanitize(out); strings.TrimSpace(cleaned) != "" {
		out = cleaned
	}
	g.log.Info("style.rewrite", "violations_before", report.Total, "violations_after", style.Check(out).Total)
	return out, true, nil
}

func shouldRewrite(report style.Report) bool {
	return report.Level == style.LevelMedium || report.Level == style.LevelHigh
}
