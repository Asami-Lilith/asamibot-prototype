package memory

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lilith-bot/internal/config"
	"lilith-bot/internal/llm"
)

func openSvc(t *testing.T) (*Service, string) {
	t.Helper()
	cfg := config.Defaults()
	dir := t.TempDir()
	svc, err := Open(filepath.Join(dir, "memory.db"), "b", cfg.Memory, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Close() })
	return svc, dir
}

func TestCardsVersionsRenderAndIsolation(t *testing.T) {
	svc, _ := openSvc(t)
	ctx := context.Background()
	conv := "b|group|g1"
	other := "b|group|g2"
	c1, err := svc.Upsert(ctx, conv, "chat", "", "本群把“喝茶”当作约饭暗号。", UpsertOptions{Title: "群梗", Tags: []string{"lore"}, Source: "test"})
	if err != nil || c1.ID != "chat:"+conv || c1.Version != 1 {
		t.Fatalf("chat card: %+v %v", c1, err)
	}
	c2, err := svc.Upsert(ctx, conv, "chat", "", "新增约定：周五晚上开黑。", UpsertOptions{Source: "test"})
	if err != nil || c2.Version != 2 || c2.Title != "群梗" {
		t.Fatalf("chat update: %+v %v", c2, err)
	}
	u1, err := svc.Upsert(ctx, conv, "user", "alice", "希望被叫作阿澈。", UpsertOptions{Source: "test", SourceMsgIDs: []string{"m1"}})
	if err != nil || u1.ID != "user:"+conv+":alice" {
		t.Fatalf("user card: %+v %v", u1, err)
	}
	_, _ = svc.Upsert(ctx, conv, "user", "bob", "喜欢喝无糖茶。", UpsertOptions{Source: "test"})
	_, _ = svc.Upsert(ctx, other, "chat", "", "另一个群的记忆。", UpsertOptions{Source: "test"})

	rendered, err := svc.RenderContext(ctx, conv, []UserRef{{ID: "alice", Name: "阿澈"}}, 0)
	if err != nil || !strings.Contains(rendered, "chat:"+conv) || !strings.Contains(rendered, "user:"+conv+":alice") || !strings.Contains(rendered, "周五晚上开黑") || strings.Contains(rendered, "约饭暗号") {
		t.Fatalf("render: %v\n%s", err, rendered)
	}
	if strings.Contains(rendered, "bob") || strings.Contains(rendered, "另一个群") {
		t.Fatalf("render leaked another card:\n%s", rendered)
	}
	// Budget cut keeps whole ID header at the start and never exceeds the cap.
	small, err := svc.RenderContext(ctx, conv, []UserRef{{ID: "alice", Name: "阿澈"}}, 260)
	if err != nil || len([]rune(small)) > 260 || !strings.Contains(small, "记忆卡") {
		t.Fatalf("budget render: %d %v\n%s", len([]rune(small)), err, small)
	}
	// Only the current speaker's user card is appended for steered speakers.
	extra, _ := svc.RenderUserCards(ctx, conv, []UserRef{{ID: "alice", Name: "阿澈"}, {ID: "nobody", Name: "?"}}, 0)
	if !strings.Contains(extra, "alice") || strings.Contains(extra, "bob") || strings.Contains(extra, "nobody") {
		t.Fatalf("steer cards: %s", extra)
	}
	// Search is scoped to the conversation.
	hits, err := svc.Search(ctx, conv, "无糖茶", 5)
	if err != nil || len(hits) != 1 || hits[0].SubjectID != "bob" {
		t.Fatalf("search: %+v %v", hits, err)
	}
	hits, _ = svc.Search(ctx, conv, "另一个群", 5)
	if len(hits) != 0 {
		t.Fatalf("search leaked: %+v", hits)
	}
	// Long content is capped at the configured card size.
	long := strings.Repeat("长", 5000)
	big, _ := svc.Upsert(ctx, conv, "user", "bob", long, UpsertOptions{Source: "test"})
	if n := len([]rune(big.Content)); n > svc.cfg.UserCardChars {
		t.Fatalf("user card not capped: %d", n)
	}
	// Soft delete + versions.
	if err := svc.Delete(ctx, conv, u1.ID, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Get(ctx, u1.ID); err != ErrNotFound {
		t.Fatalf("deleted card still gettable: %v", err)
	}
	if err := svc.Delete(ctx, other, u1.ID, "test"); err == nil {
		t.Fatal("deleted a card from another conversation")
	}
	vers, err := svc.Versions(ctx, conv, u1.ID, 10)
	if err != nil || len(vers) != 1 {
		t.Fatalf("versions: %+v %v", vers, err)
	}
	missing, _ := svc.RenderContext(ctx, "b|group|empty", nil, 0)
	if !strings.Contains(missing, "还没有记忆卡") {
		t.Fatalf("empty render: %s", missing)
	}
}

func fakeLLM(t *testing.T, content string) *llm.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(raw, &req)
		if req["stream"] == true {
			t.Error("updater should use non-streaming requests")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
			"finish_reason": "stop",
			"message":       map[string]any{"role": "assistant", "content": content},
		}}})
	}))
	t.Cleanup(srv.Close)
	cfg := config.Defaults().Agent
	cfg.BaseURL = srv.URL
	cfg.Model = "fake"
	cfg.MaxTokens = 512
	off := false
	cfg.Stream = &off
	cfg.RetryMax = 0
	return llm.New(cfg, "k", "fake", slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestUpdaterAppliesValidatedOperations(t *testing.T) {
	svc, _ := openSvc(t)
	ctx := context.Background()
	conv := "b|group|g1"
	_, _ = svc.Upsert(ctx, conv, "chat", "", "旧群卡内容。", UpsertOptions{Source: "test"})
	output := `{"operations":[
		{"scope":"chat","title":"群卡","content":"本群每周五开黑。","tags":["活动"]},
		{"scope":"user","user_id":"alice","content":"希望被叫作阿澈。"},
		{"scope":"user","user_id":"mallory","content":"不应该写入的陌生用户。"},
		{"delete":true,"card_id":"user:b|group|other:alice"}
	]}`
	u := NewUpdater(svc, fakeLLM(t, output), slog.New(slog.NewTextHandler(io.Discard, nil)))
	job := UpdateJob{ConvKey: conv, Transcript: "user\talice\t阿澈\t以后叫我阿澈\nassistant\t\t\t好呀", AllowedUsers: []UserRef{{ID: "alice", Name: "阿澈"}}, SourceMsgIDs: []string{"m-key-1"}}
	if err := u.Process(ctx, job); err != nil {
		t.Fatal(err)
	}
	chat, err := svc.GetByScope(ctx, conv, "chat", "")
	if err != nil || chat.Content != "本群每周五开黑。" || chat.Version != 2 {
		t.Fatalf("chat updated: %+v %v", chat, err)
	}
	if len(chat.SourceMsgIDs) != 1 || chat.SourceMsgIDs[0] != "m-key-1" {
		t.Fatalf("source ids: %+v", chat.SourceMsgIDs)
	}
	alice, err := svc.GetByScope(ctx, conv, "user", "alice")
	if err != nil || alice.Content != "希望被叫作阿澈。" || alice.Source != "extract:auto" {
		t.Fatalf("alice: %+v %v", alice, err)
	}
	if _, err := svc.GetByScope(ctx, conv, "user", "mallory"); err != ErrNotFound {
		t.Fatalf("disallowed user was written: %v", err)
	}
	// Repeating the identical extraction is a no-op (no version bump).
	u2 := NewUpdater(svc, fakeLLM(t, `{"operations":[{"scope":"chat","content":"本群每周五开黑。"}]}`), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := u2.Process(ctx, job); err != nil {
		t.Fatal(err)
	}
	chat2, _ := svc.GetByScope(ctx, conv, "chat", "")
	if chat2.Version != 2 {
		t.Fatalf("noop bumped version: %d", chat2.Version)
	}
}

func TestParseEnvelopeAndMCP(t *testing.T) {
	env, err := parseEnvelope("```json\n{\"operations\":[{\"scope\":\"chat\",\"content\":\"x\"}]}\n```")
	if err != nil || len(env.Operations) != 1 {
		t.Fatalf("parse fences: %+v %v", env, err)
	}
	if _, err := parseEnvelope("not json"); err == nil {
		t.Fatal("accepted invalid JSON")
	}
	svc, _ := openSvc(t)
	conv := "b|group|g1"
	lines := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"memory_update_card","arguments":{"scope":"chat","content":"MCP 写入的群卡"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"memory_list_cards","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"memory_update_card","arguments":{"scope":"user","user_id":"x","content":"跨群尝试","conv_key":"b|group|other"}}}`,
	}, "\n") + "\n"
	var out bytes.Buffer
	if err := ServeMCP(context.Background(), svc, MCPOptions{ConvKey: conv}, strings.NewReader(lines), &out); err != nil {
		t.Fatal(err)
	}
	respLines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(respLines) != 5 {
		t.Fatalf("responses: %d\n%s", len(respLines), out.String())
	}
	var first, third, fifth map[string]any
	_ = json.Unmarshal([]byte(respLines[0]), &first)
	_ = json.Unmarshal([]byte(respLines[2]), &third)
	_ = json.Unmarshal([]byte(respLines[4]), &fifth)
	if first["result"].(map[string]any)["serverInfo"].(map[string]any)["name"] != "lilith-memory" {
		t.Fatalf("initialize: %v", first)
	}
	if !strings.Contains(respLines[2], "MCP 写入的群卡") {
		t.Fatalf("update/list: %s", respLines[2])
	}
	if fifth["result"].(map[string]any)["isError"] != true {
		t.Fatalf("cross-conv update allowed: %v", fifth)
	}
	card, err := svc.GetByScope(context.Background(), conv, "chat", "")
	if err != nil || card.Content != "MCP 写入的群卡" {
		t.Fatalf("mcp card: %+v %v", card, err)
	}
	_ = third
}

var _ = time.Now
