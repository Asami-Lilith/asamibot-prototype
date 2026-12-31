package tools

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lilith-bot/internal/config"
	"lilith-bot/internal/memory"
	"lilith-bot/internal/model"
	"lilith-bot/internal/outbound"
	"lilith-bot/internal/qq"
	"lilith-bot/internal/safefetch"
	"lilith-bot/internal/store"
)

func testRegistry(t *testing.T) (*Registry, string, *config.Config) {
	t.Helper()
	root := t.TempDir()
	cfg := config.Defaults()
	cfg.Tools.HotReloadMs = 1
	svc := &Services{Config: cfg, BotRoots: map[string]string{"b": root, "other": t.TempDir()},
		BotToolPatterns: map[string][]string{}}
	lg := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewRegistry(svc, lg), root, &cfg
}

type fakeExternal struct {
	called string
}

func (f *fakeExternal) Tools() []ExternalTool {
	return []ExternalTool{
		{Name: "mcp.weather.lookup", Description: "lookup", InputSchema: json.RawMessage(`{"type":"object","properties":{"city":{"type":"string"}}}`)},
		{Name: "mcp.weather.forecast", Description: "forecast"},
	}
}
func (f *fakeExternal) Call(ctx context.Context, name string, args json.RawMessage) (ExternalResult, error) {
	f.called = name
	return ExternalResult{Text: "sunny"}, nil
}

func hasSpec(specs []Spec, name string) bool {
	for _, s := range specs {
		if s.Name == name {
			return true
		}
	}
	return false
}

func TestToolsJSONPerBotHotReload(t *testing.T) {
	reg, root, _ := testRegistry(t)
	reg.SetExternal(&fakeExternal{})
	// Defaults: all built-ins enabled; MCP tools require explicit opt-in.
	specs := reg.Specs("b")
	if !hasSpec(specs, "qq_send_message") || !hasSpec(specs, "memory_update_card") {
		t.Fatalf("built-ins missing: %d tools", len(specs))
	}
	if hasSpec(specs, "mcp.weather.lookup") {
		t.Fatal("external tool enabled by default")
	}
	path := filepath.Join(root, "tools.json")
	if err := os.WriteFile(path, []byte(`{"disabled":["qq_kaomoji","web_*"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if hasSpec(reg.Specs("b"), "qq_kaomoji") {
		t.Fatal("disabled tool still offered")
	}
	if !hasSpec(reg.Specs("b"), "qq_send_message") {
		t.Fatal("unrelated tool removed")
	}
	// Per-bot isolation: another bot has no tools.json and keeps its tools.
	if !hasSpec(reg.Specs("other"), "qq_kaomoji") {
		t.Fatal("tools.json leaked to another bot")
	}
	// Enable allow-list including an MCP pattern.
	if err := os.WriteFile(path, []byte(`{"enabled":["qq_send_message","mcp.weather.*"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	specs = reg.Specs("b")
	if !hasSpec(specs, "qq_send_message") || !hasSpec(specs, "mcp.weather.lookup") || !hasSpec(specs, "mcp.weather.forecast") || hasSpec(specs, "qq_search_history") {
		t.Fatalf("allow-list not applied: %d tools", len(specs))
	}
	if _, err := reg.Execute(context.Background(), "b", &Env{BotID: "b", Conv: model.Conversation{BotID: "b", Kind: model.KindGroup, ID: "g"}}, "qq_search_history", json.RawMessage(`{}`)); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("disabled tool executed: %v", err)
	}
	ext := &fakeExternal{}
	reg.SetExternal(ext)
	res, err := reg.Execute(context.Background(), "b", &Env{BotID: "b", Conv: model.Conversation{BotID: "b", Kind: model.KindGroup, ID: "g"}}, "mcp.weather.lookup", json.RawMessage(`{"city":"BJ"}`))
	if err != nil || res.Text != "sunny" || ext.called != "mcp.weather.lookup" {
		t.Fatalf("external execute: %+v %v called=%q", res, err, ext.called)
	}
	// Removing the allow-list restores built-in defaults and disables MCP.
	_ = os.Remove(path)
	time.Sleep(5 * time.Millisecond)
	if !hasSpec(reg.Specs("b"), "qq_search_history") || hasSpec(reg.Specs("b"), "mcp.weather.lookup") {
		t.Fatal("tools.json removal did not restore defaults")
	}
}

func TestPathScopeAndSymlinkEscape(t *testing.T) {
	reg, root, _ := testRegistry(t)
	other := reg.services.BotRoots["other"]
	if err := os.WriteFile(filepath.Join(root, "ok.png"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "secret.png"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.services.resolveAllowed("b", "ok.png"); err != nil {
		t.Fatalf("own file rejected: %v", err)
	}
	if _, err := reg.services.resolveAllowed("b", filepath.Join(other, "secret.png")); err == nil {
		t.Fatal("other bot's file allowed")
	}
	if _, err := reg.services.resolveAllowed("b", "../"+filepath.Base(other)+"/secret.png"); err == nil {
		t.Fatal("path traversal allowed")
	}
	if err := os.Symlink(filepath.Join(other, "secret.png"), filepath.Join(root, "link.png")); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.services.resolveAllowed("b", "link.png"); err == nil {
		t.Fatal("symlink escape allowed")
	}
	// Tools must not accept bot/chat override arguments. view_image only
	// resolves in the current bot's scope.
	env := &Env{BotID: "b", Conv: model.Conversation{BotID: "b", Kind: model.KindGroup, ID: "g"}, Services: reg.services}
	if _, err := reg.Execute(context.Background(), "b", env, "view_image", json.RawMessage(`{"path":"`+filepath.Join(other, "secret.png")+`"}`)); err == nil {
		t.Fatal("view_image crossed bot boundary")
	}
}

func TestMemoryToolsUseCurrentConversation(t *testing.T) {
	reg, _, cfg := testRegistry(t)
	ctx := context.Background()
	lg := slog.New(slog.NewTextHandler(io.Discard, nil))
	ms, err := memory.Open(filepath.Join(t.TempDir(), "memory.db"), "b", cfg.Memory, lg)
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()
	conv := model.Conversation{BotID: "b", Kind: model.KindGroup, ID: "g1"}
	env := &Env{BotID: "b", Conv: conv, Memory: ms, TurnKey: "t", TriggerKey: "k", MsgID: "m"}
	_, err = reg.Execute(ctx, "b", env, "memory_update_card", json.RawMessage(`{"scope":"user","user_id":"u1","content":"喜欢无糖茶。","tags":["偏好"]}`))
	if err != nil {
		t.Fatal(err)
	}
	// A malicious model-supplied conv_key/user_id must not escape scope.
	res, err := reg.Execute(ctx, "b", env, "memory_update_card", json.RawMessage(`{"scope":"chat","conv_key":"b|group|other","content":"更新当前群卡"}`))
	if err != nil {
		t.Fatal(err) // extra fields are ignored by the tool struct
	}
	_ = res
	if _, err := ms.GetByScope(ctx, "b|group|other", "chat", ""); err != memory.ErrNotFound {
		t.Fatalf("cross-conversation write happened: %v", err)
	}
	got, err := reg.Execute(ctx, "b", env, "memory_get_card", json.RawMessage(`{"scope":"user","user_id":"u1"}`))
	if err != nil || !strings.Contains(got.Text, "喜欢无糖茶") {
		t.Fatalf("memory_get_card: %s %v", got.Text, err)
	}
	res, err = reg.Execute(ctx, "b", env, "memory_search", json.RawMessage(`{"query":"无糖茶"}`))
	if err != nil || !strings.Contains(res.Text, "喜欢无糖茶") || strings.Contains(res.Text, "跨群") {
		t.Fatalf("memory_search: %s %v", res.Text, err)
	}
	if _, err := reg.Execute(ctx, "b", env, "memory_delete_card", json.RawMessage(`{"card_id":"chat:b|group|other"}`)); err == nil {
		t.Fatal("deleted another conversation's card")
	}
	if _, err := reg.Execute(ctx, "b", env, "memory_delete_card", json.RawMessage(`{"card_id":"user:`+conv.Key()+`:u1"}`)); err != nil {
		t.Fatal(err)
	}
}

func TestSendMessageToolAndCardValidation(t *testing.T) {
	var qqReqs []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "getAppAccessToken") || r.URL.Path == "/token" {
			_, _ = w.Write([]byte(`{"access_token":"t","expires_in":7200}`))
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var b map[string]any
		_ = json.Unmarshal(raw, &b)
		qqReqs = append(qqReqs, b)
		_, _ = w.Write([]byte(`{"id":"out"}`))
	}))
	defer srv.Close()
	cfg := config.Defaults()
	cfg.Gateway.APIBase = srv.URL
	cfg.Gateway.TokenURL = srv.URL + "/token"
	cfg.Gateway.UserAgent = "tools-test"
	cfg.Gateway.SendTimeoutMs = 3000
	cfg.Gateway.TokenTimeoutMs = 3000
	root := t.TempDir()
	svc := &Services{Config: cfg, BotRoots: map[string]string{"b": root}, Fetcher: safefetch.New("tools-test")}
	reg := NewRegistry(svc, slog.New(slog.NewTextHandler(io.Discard, nil)))
	st, err := store.Open(filepath.Join(root, "state.db"), "b", store.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	lg := slog.New(slog.NewTextHandler(io.Discard, nil))
	api := qq.NewAPI(cfg.Gateway, "app", "sec", lg)
	sender := outbound.New(api, st, cfg.Outbound, cfg.Markdown, lg)
	conv := model.Conversation{BotID: "b", Kind: model.KindGroup, ID: "g1"}
	_ = st.PassiveSeen(context.Background(), "m1", conv.Key(), timeHour(), 5)
	env := &Env{BotID: "b", Conv: conv, TurnKey: "t1", TriggerKey: "k1", MsgID: "m1", Sender: sender, Store: st, Services: svc}
	res, err := reg.Execute(context.Background(), "b", env, "qq_send_message", json.RawMessage(`{"content":"你好","final":false}`))
	if err != nil || !res.Sent || res.EndTurn {
		t.Fatalf("send_message: %+v %v", res, err)
	}
	if len(qqReqs) != 1 || qqReqs[0]["content"] != "你好" || qqReqs[0]["msg_id"] != "m1" {
		t.Fatalf("qq request: %+v", qqReqs)
	}
	// Invalid card URL (http, not https) is rejected before any send.
	before := len(qqReqs)
	if _, err := reg.Execute(context.Background(), "b", env, "qq_send_card", json.RawMessage(`{"title":"t","url":"http://x.test/a","picUrl":"https://x.test/b.png"}`)); err == nil {
		t.Fatal("http card url accepted")
	}
	if len(qqReqs) != before {
		t.Fatal("invalid card was sent")
	}
	// Cards are unsupported in guild channels.
	gunEnv := *env
	gunEnv.Conv = model.Conversation{BotID: "b", Kind: model.KindGuildChannel, ID: "c1"}
	if _, err := reg.Execute(context.Background(), "b", &gunEnv, "qq_send_card", json.RawMessage(`{"title":"t","url":"https://x.test/a","picUrl":"https://x.test/b.png"}`)); err == nil || !strings.Contains(err.Error(), "不支持") {
		t.Fatalf("guild card not rejected cleanly: %v", err)
	}
	if _, err := reg.Execute(context.Background(), "b", env, "qq_send_message", json.RawMessage(`{"content":"   "}`)); err == nil {
		t.Fatal("empty message accepted")
	}
}

// timeHour avoids an extra import in the test body.
func timeHour() time.Time { return time.Now().Add(time.Hour) }
