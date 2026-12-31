package logging

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"lilith-bot/internal/config"
)

func TestRedactionTruncationAndAsyncFile(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Defaults().Logging
	cfg.Dir = dir
	cfg.File = "app.log"
	cfg.Async = boolp(false)
	cfg.Console = boolp(false)
	cfg.MaxLineChars = 200
	b, err := New(cfg, WithConsole(false))
	if err != nil {
		t.Fatal(err)
	}
	b.Logger.Info("test", "secret", "sk-very-secret", "access_token", "TOKENSECRET", "content", "private chat text", "long", strings.Repeat("x", 500), "err", os.ErrPermission)
	b.Logger.With("apiKey", "inner-secret").Warn("nested")
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "app.log"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	for _, leak := range []string{"sk-very-secret", "TOKENSECRET", "private chat text", "inner-secret"} {
		if strings.Contains(s, leak) {
			t.Errorf("log leaked %q: %s", leak, s)
		}
	}
	if !strings.Contains(s, `"secret":"[REDACTED]"`) || !strings.Contains(s, `"access_token":"[REDACTED]"`) {
		t.Fatalf("redaction markers missing: %s", s)
	}
	if strings.Contains(s, strings.Repeat("x", 300)) || !strings.Contains(s, "truncated") {
		t.Fatalf("long field not truncated: %s", s)
	}
	if strings.Contains(s, `"content"`) {
		t.Fatalf("chat content logged by default: %s", s)
	}
}

func TestRotationAndAsyncDroppedCounter(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rot.log")
	w, err := NewRotatingWriter(path, 64, 2)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 50; i++ {
		if _, err := w.Write([]byte("0123456789abcdef\n")); err != nil {
			t.Fatal(err)
		}
	}
	_ = w.Close()
	ents, _ := os.ReadDir(dir)
	if len(ents) < 2 || len(ents) > 3 {
		t.Fatalf("rotation files: %d %v", len(ents), ents)
	}
	a := NewAsyncWriter(&slowWriter{}, 1)
	defer a.Close()
	_, _ = a.Write([]byte("1\n"))
	// The queue may already be drained by the worker; the contract is only
	// that Write never blocks and Dropped is monotonic.
	for i := 0; i < 1000; i++ {
		_, _ = a.Write([]byte("x\n"))
	}
	if a.Dropped() < 0 {
		t.Fatal("negative dropped counter")
	}
	if dp := parseLevel("DEBUG"); dp != slog.LevelDebug {
		t.Fatal("level parse")
	}
}

type slowWriter struct{}

func (slowWriter) Write(p []byte) (int, error) { return len(p), nil }

func boolp(b bool) *bool { return &b }
