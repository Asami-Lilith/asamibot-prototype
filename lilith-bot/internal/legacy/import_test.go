package legacy

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"lilith-bot/internal/store"
)

func TestImportLegacyWorkspaceIdempotent(t *testing.T) {
	root := t.TempDir()
	old := filepath.Join(root, "old", "lili")
	chat := filepath.Join(old, "groups", "G1")
	if err := os.MkdirAll(filepath.Join(chat, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(chat, "images", "000001-abc.png"), []byte("pngdata"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(chat, "CONTEXT.md"), []byte("# context"), 0o644); err != nil {
		t.Fatal(err)
	}
	lines := strings.Join([]string{
		`{"at":"2026-11-25T02:35:13.736Z","bot":"lili","kind":"group","chatId":"G1","msgId":"GROUP_MESSAGE_CREATE:x","sender":"U1","content":"hello","imageRef":"images/000001-abc.png","images":[{"ref":"images/000001-abc.png","bytes":7,"width":1,"height":1,"contentType":"image/png"}]}`,
		`{"at":"2026-11-25T02:36:00Z","bot":"lili","kind":"group","chatId":"G1","sender":"bot","outbound":true,"content":"reply text","msgId":"ROBOT1.0_a"}`,
		`not-json`,
		`{"at":"2026-11-25T02:37:00Z","bot":"lili","kind":"group","chatId":"G1","msgId":"GROUP_MESSAGE_CREATE:y","sender":"U2","content":"没图的消息"}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(chat, "history.jsonl"), []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(old, "stickers"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(old, "stickers", "index.json"), []byte(`{"version":1,"stickers":{}}`), 0o644)
	_ = os.WriteFile(filepath.Join(old, "stickers", "abc.png"), []byte("x"), 0o644)
	_ = os.WriteFile(filepath.Join(old, "tools.json"), []byte(`{"disabled":["qq_kaomoji"]}`), 0o644)

	newRoot := filepath.Join(root, "new")
	st, err := store.Open(filepath.Join(newRoot, "state.db"), "lili", store.OpenOptions{MirrorJSONL: true, MirrorRoot: newRoot})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	lg := slog.New(slog.NewTextHandler(io.Discard, nil))
	stats, err := Import(ctx, st, "lili", newRoot, old, Options{Stickers: true, Tools: true}, lg)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Chats != 1 || stats.LinesRead != 4 || stats.Imported != 3 || stats.Malformed != 1 || stats.Images != 1 || stats.Stickers != 1 {
		t.Fatalf("stats: %+v", stats)
	}
	hist, err := st.RecentHistory(ctx, "lili|group|G1", 10)
	if err != nil || len(hist) != 3 {
		t.Fatalf("history: %d %v", len(hist), err)
	}
	if hist[0].Role != "user" || hist[0].Sender != "U1" || !strings.Contains(string(hist[0].Meta), "000001-abc.png") {
		t.Fatalf("inbound row: %+v", hist[0])
	}
	if hist[1].Role != "assistant" || !hist[1].Outbound || hist[1].Content != "reply text" {
		t.Fatalf("outbound row: %+v", hist[1])
	}
	// File layout: chat images and context copied; JSONL rebuilt in the new
	// mirror format with exactly the imported rows.
	if _, err := os.Stat(filepath.Join(newRoot, "chats", "groups", "G1", "images", "000001-abc.png")); err != nil {
		t.Fatalf("image not copied: %v", err)
	}
	mirror, err := os.ReadFile(filepath.Join(newRoot, "chats", "groups", "G1", "history.jsonl"))
	if err != nil || len(strings.Split(strings.TrimSpace(string(mirror)), "\n")) != 3 {
		t.Fatalf("mirror: %q %v", mirror, err)
	}
	if b, _ := os.ReadFile(filepath.Join(newRoot, "tools.json")); !strings.Contains(string(b), "qq_kaomoji") {
		t.Fatalf("tools.json not copied: %q", b)
	}
	if _, err := os.Stat(filepath.Join(newRoot, "stickers", "abc.png")); err != nil {
		t.Fatalf("stickers not copied: %v", err)
	}
	// Second run is a no-op for history.
	stats2, err := Import(ctx, st, "lili", newRoot, old, Options{Stickers: true, Tools: true}, lg)
	if err != nil {
		t.Fatal(err)
	}
	if stats2.Imported != 0 || stats2.SkippedDup != 3 {
		t.Fatalf("reimport not idempotent: %+v", stats2)
	}
	if h2, _ := st.RecentHistory(ctx, "lili|group|G1", 10); len(h2) != 3 {
		t.Fatalf("history grew on reimport: %d", len(h2))
	}
}
