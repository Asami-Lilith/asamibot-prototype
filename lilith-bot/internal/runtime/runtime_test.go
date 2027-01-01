package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"lilith-bot/internal/agent"
	"lilith-bot/internal/config"
	"lilith-bot/internal/llm"
	"lilith-bot/internal/memory"
	"lilith-bot/internal/model"
	"lilith-bot/internal/outbound"
	"lilith-bot/internal/qq"
	"lilith-bot/internal/store"
	"lilith-bot/internal/tools"
)

type gateReq struct {
	Messages []llm.Message `json:"messages"`
	Raw      string
}

type rtHarness struct {
	t       *testing.T
	cfg     *config.Loaded
	manager *Manager
	store   *store.Store
	llmReqs []gateReq
	llmHook func(w http.ResponseWriter, r *http.Request, req gateReq, n int)
	qqReqs  []map[string]any
	qqPaths []string
	qqHook  func(path string, body map[string]any) (status int, response string, handled bool)
	mu      sync.Mutex
	llmSrv  *httptest.Server
	qqSrv   *httptest.Server
	memory  *memory.Service
}

func (h *rtHarness) addLLM(req gateReq) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.llmReqs = append(h.llmReqs, req)
	return len(h.llmReqs)
}

func (h *rtHarness) llmRequests() []gateReq {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]gateReq(nil), h.llmReqs...)
}

func (h *rtHarness) addQQ(body map[string]any) {
	h.addQQPath("", body)
}

func (h *rtHarness) addQQPath(path string, body map[string]any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.qqReqs = append(h.qqReqs, body)
	h.qqPaths = append(h.qqPaths, path)
}

func (h *rtHarness) qqRequests() []map[string]any {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]map[string]any(nil), h.qqReqs...)
}

func (h *rtHarness) qqMessageRequests() []map[string]any {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []map[string]any
	for i, body := range h.qqReqs {
		if i < len(h.qqPaths) && strings.HasSuffix(h.qqPaths[i], "/messages") {
			out = append(out, body)
		}
	}
	return out
}

func qqText(body map[string]any) string {
	if text, _ := body["content"].(string); text != "" {
		return text
	}
	if md, ok := body["markdown"].(map[string]any); ok {
		text, _ := md["content"].(string)
		return text
	}
	return ""
}

func (h *rtHarness) setQQHook(fn func(path string, body map[string]any) (status int, response string, handled bool)) {
	h.mu.Lock()
	h.qqHook = fn
	h.mu.Unlock()
}

func newRtHarness(t *testing.T, mode string, llmHook func(w http.ResponseWriter, r *http.Request, req gateReq, n int)) *rtHarness {
	t.Helper()
	h := &rtHarness{t: t, llmHook: llmHook}
	dir := t.TempDir()
	botRoot := filepath.Join(dir, "bot")
	if err := os.MkdirAll(botRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	h.llmSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var req gateReq
		_ = json.Unmarshal(raw, &req)
		req.Raw = string(raw)
		n := h.addLLM(req)
		if h.llmHook == nil {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
				"finish_reason": "stop", "message": map[string]any{"role": "assistant", "content": "收到。"},
			}}})
			return
		}
		h.llmHook(w, r, req, n)
	}))
	t.Cleanup(h.llmSrv.Close)
	h.qqSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "getAppAccessToken") || r.URL.Path == "/token" {
			_, _ = w.Write([]byte(`{"access_token":"rt-token","expires_in":7200}`))
			return
		}
		if r.URL.Path == "/users/@me" {
			_, _ = w.Write([]byte(`{"id":"self-id","username":"Lilith"}`))
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		h.mu.Lock()
		hook := h.qqHook
		h.mu.Unlock()
		if hook != nil {
			if status, response, handled := hook(r.URL.Path, body); handled {
				if status == 0 {
					status = http.StatusInternalServerError
				}
				if strings.HasSuffix(r.URL.Path, "/files") && status >= 400 {
					w.Header().Set("Content-Type", "application/json")
				}
				w.WriteHeader(status)
				_, _ = w.Write([]byte(response))
				return
			}
		}
		h.addQQPath(r.URL.Path, body)
		if strings.HasSuffix(r.URL.Path, "/files") {
			_, _ = w.Write([]byte(`{"file_info":"FI","ttl":300}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"qq-msg"}`))
	}))
	t.Cleanup(h.qqSrv.Close)

	cfg := config.Defaults()
	cfg.DataDir = dir
	cfg.Mode = mode
	cfg.Agent.BaseURL = h.llmSrv.URL
	cfg.Agent.APIKeyEnv = "TEST_AI_KEY"
	cfg.Agent.Model = "fake-chat"
	cfg.Agent.RetryMax = 0
	cfg.Agent.MaxTokens = 400
	cfg.Gateway.APIBase = h.qqSrv.URL
	cfg.Gateway.TokenURL = h.qqSrv.URL + "/token"
	cfg.Gateway.UserAgent = "runtime-test"
	cfg.Gateway.SendTimeoutMs = 3000
	cfg.Gateway.TokenTimeoutMs = 3000
	cfg.History.MirrorJSONL = nil
	skills := filepath.Join(dir, "skills")
	if err := os.MkdirAll(filepath.Join(skills, "lilith-persona"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skills, "lilith-persona", "SKILL.md"), []byte("---\nname: lilith-persona\n---\n你是莉莉丝。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded := &config.Loaded{Config: cfg, Env: &config.Env{File: map[string]string{"TEST_AI_KEY": "k"}}, BaseDir: dir}
	h.cfg = loaded

	st, err := store.Open(filepath.Join(botRoot, "state.db"), "b", store.OpenOptions{MirrorJSONL: false})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	h.store = st
	var logOut io.Writer = io.Discard
	if os.Getenv("RT_DEBUG") != "" {
		logOut = os.Stderr
	}
	lg := slog.New(slog.NewTextHandler(logOut, &slog.HandlerOptions{Level: slog.LevelDebug}))
	api := qq.NewAPI(cfg.Gateway, "app", "secret", lg)
	sender := outbound.New(api, st, cfg.Outbound, cfg.Markdown, lg)
	sender.SetRetries(1)
	svc := &tools.Services{Config: cfg, BotRoots: map[string]string{"b": botRoot}}
	reg := tools.NewRegistry(svc, lg)
	client := llm.New(cfg.Agent, "k", cfg.Agent.Model, lg)
	persona := agent.NewPersonaLoader(skills, 20000)
	runner := agent.NewRunner(client, st, sender, reg, persona, map[string]string{"b": "lilith-persona"}, cfg.Agent, cfg.History, lg)
	// Optional memory service for memory prompt tests.
	mem, err := memory.Open(filepath.Join(botRoot, "memory.db"), "b", cfg.Memory, lg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { mem.Close() })
	runner.Memory = mem
	runner.MemoryUpdater = nil
	h.memory = mem
	h.manager = NewManager(loaded, lg)
	h.manager.AddBot(&BotBundle{ID: "b", Name: "b", Cfg: config.BotConfig{ID: "b"}, Store: st, API: api, Sender: sender, Runner: runner,
		SelfID: "self-id", SelfOpenID: "self-openid"})
	return h
}

var _ = memory.Open

func (h *rtHarness) start(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if err := h.manager.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		sctx, c := context.WithTimeout(context.Background(), 3*time.Second)
		defer c()
		_ = h.manager.Stop(sctx)
	})
}

type groupEvent struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Content string `json:"content"`
	User    string `json:"user"`
	Name    string `json:"name"`
	Group   string `json:"group"`
	Idx     string `json:"idx"`
}

func (h *rtHarness) sendGroup(ev groupEvent) error {
	if ev.Type == "" {
		ev.Type = "GROUP_AT_MESSAGE_CREATE"
	}
	if ev.Group == "" {
		ev.Group = "g1"
	}
	if ev.User == "" {
		ev.User = "u1"
	}
	if ev.Name == "" {
		ev.Name = "Alice"
	}
	if ev.Content == "" {
		ev.Content = "你好"
	}
	if ev.ID == "" {
		ev.ID = fmt.Sprintf("msg-%d", time.Now().UnixNano())
	}
	ext := []string{}
	if ev.Idx != "" {
		ext = []string{"msg_idx=" + ev.Idx}
	}
	data := map[string]any{
		"id": ev.ID, "content": ev.Content,
		"author":       map[string]any{"member_openid": ev.User, "username": ev.Name, "member_nickname": ev.Name},
		"group_openid": ev.Group, "timestamp": time.Now().UTC().Format(time.RFC3339),
		"message_scene": map[string]any{"source": "default", "ext": ext},
	}
	if ev.Type == "GROUP_MESSAGE_CREATE" {
		data["mentions"] = []any{}
	}
	raw, _ := json.Marshal(data)
	return h.manager.HandleGateway(context.Background(), "b", qq.Event{Type: ev.Type, ID: "evt-" + ev.ID, Data: raw})
}

func waitFor(t *testing.T, d time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", what)
}

func TestGatewayDedupSingleTurnAndChannelsIso(t *testing.T) {
	h := newRtHarness(t, "agent", nil)
	h.start(t)
	ev := groupEvent{ID: "m1", Content: "在吗", User: "u1", Name: "Alice", Group: "g1"}
	for i := 0; i < 3; i++ {
		if err := h.sendGroup(ev); err != nil {
			t.Fatal(err)
		}
	}
	want := "收到。"
	_ = want
	waitFor(t, 3*time.Second, "final message", func() bool { return len(h.qqRequests()) >= 1 })
	time.Sleep(150 * time.Millisecond)
	if n := len(h.llmRequests()); n != 1 {
		t.Fatalf("duplicate events triggered %d LLM calls", n)
	}
	if q := h.qqRequests(); len(q) != 1 || q[0]["content"] != "收到。" {
		t.Fatalf("QQ sends: %+v", q)
	}
	if hist, _ := h.store.RecentHistory(context.Background(), "b|group|g1", 20); len(hist) != 2 {
		t.Fatalf("history should hold 1 inbound + 1 outbound: %+v", hist)
	}
	// Same msg id but a different msg_idx is a distinct message (parallel
	// reply chunks must not be dropped by dedup).
	if err := h.sendGroup(groupEvent{ID: "m1", Idx: "chunk2", Content: "第二段"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "second llm call", func() bool { return len(h.llmRequests()) == 2 })
	// A different group is an independent conversation.
	if err := h.sendGroup(groupEvent{ID: "m2", Group: "g2", Content: "另一个群"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "third llm call", func() bool { return len(h.llmRequests()) == 3 })
	waitFor(t, 3*time.Second, "three sends", func() bool { return len(h.qqRequests()) >= 3 })
}

func TestAmbientDisabledDoesNotReplyButEnabledDebounces(t *testing.T) {
	// Disabled: non-@ messages are stored but never reach the model.
	h := newRtHarness(t, "agent", nil)
	h.start(t)
	if err := h.sendGroup(groupEvent{ID: "amb1", Type: "GROUP_MESSAGE_CREATE", Content: "随便聊聊"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 2*time.Second, "ambient stored", func() bool {
		hist, _ := h.store.RecentHistory(context.Background(), "b|group|g1", 10)
		return len(hist) == 1
	})
	time.Sleep(150 * time.Millisecond)
	if len(h.llmRequests()) != 0 || len(h.qqRequests()) != 0 {
		t.Fatalf("ambient disabled still replied: llm=%d qq=%d", len(h.llmRequests()), len(h.qqRequests()))
	}
	// Enabled: messages are batched after batchMs and sent to the model as
	// ambient; plain final text is silence, so no QQ send.
	h2 := newRtHarness(t, "agent", nil)
	h2.cfg.Ambient.Enabled = boolPtr(true)
	h2.cfg.Ambient.BatchMs = 120
	h2.cfg.Ambient.MinIntervalMs = 0
	h2.start(t)
	_ = h2.sendGroup(groupEvent{ID: "amb2", Type: "GROUP_MESSAGE_CREATE", Content: "第一条"})
	time.Sleep(40 * time.Millisecond)
	_ = h2.sendGroup(groupEvent{ID: "amb3", Type: "GROUP_MESSAGE_CREATE", Content: "第二条"})
	waitFor(t, 3*time.Second, "ambient llm call", func() bool { return len(h2.llmRequests()) == 1 })
	req := h2.llmRequests()[0]
	found := false
	for _, m := range req.Messages {
		if c, ok := m.Content.(string); ok && m.Role == "user" && strings.Contains(c, "第一条") && strings.Contains(c, "第二条") {
			found = true
		}
	}
	if !found {
		t.Fatalf("ambient batch did not contain both messages: %s", req.Raw)
	}
	time.Sleep(200 * time.Millisecond)
	if len(h2.qqRequests()) != 0 {
		t.Fatalf("ambient plain final text was sent: %+v", h2.qqRequests())
	}
	if hist, _ := h2.store.RecentHistory(context.Background(), "b|group|g1", 10); len(hist) != 2 {
		t.Fatalf("both ambient messages must be stored: %d", len(hist))
	}
}

func TestRuntimeSteerInsertsDuringActiveTurn(t *testing.T) {
	started := make(chan struct{})
	h := newRtHarness(t, "agent", func(w http.ResponseWriter, r *http.Request, req gateReq, n int) {
		if n == 1 {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(200)
			fl, _ := w.(http.Flusher)
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"先等一下\"},\"finish_reason\":null}]}\n\n")
			fl.Flush()
			close(started)
			select {
			case <-r.Context().Done():
			case <-time.After(8 * time.Second):
				t.Errorf("stream was not interrupted by steer")
			}
			return
		}
		has := false
		for _, m := range req.Messages {
			if c, ok := m.Content.(string); ok && strings.Contains(c, "回合进行中插入的新消息") && strings.Contains(c, "新问题") {
				has = true
			}
		}
		if !has {
			t.Errorf("steered message missing from request %d: %s", n, req.Raw)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
			"finish_reason": "stop", "message": map[string]any{"role": "assistant", "content": "两个问题都处理好了。"},
		}}})
	})
	h.start(t)
	// Keep the actor alive across the turn interruption.
	if err := h.sendGroup(groupEvent{ID: "s1", Content: "第一个问题"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("first LLM call did not start")
	}
	if err := h.sendGroup(groupEvent{ID: "s2", Content: "新问题"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "steered final", func() bool { return len(h.qqRequests()) >= 1 })
	reqs := h.llmRequests()
	if len(reqs) != 2 {
		t.Fatalf("expected interrupted stream + retry, got %d", len(reqs))
	}
	if q := h.qqRequests(); q[0]["content"] != "两个问题都处理好了。" {
		t.Fatalf("final after steer: %+v", q)
	}
	// The outbound history row is written just after the QQ send response;
	// wait for it instead of racing the actor goroutine (under -race the
	// observation can otherwise land between the fake QQ request and the
	// history insert).
	waitFor(t, 2*time.Second, "turn history committed", func() bool {
		hist, _ := h.store.RecentHistory(context.Background(), "b|group|g1", 10)
		return len(hist) == 3
	})
	// Both inbound messages are in history and the inbox has been acked.
	hist, _ := h.store.RecentHistory(context.Background(), "b|group|g1", 10)
	if len(hist) != 3 {
		t.Fatalf("history: %d", len(hist))
	}
	waitFor(t, 2*time.Second, "inbox drained", func() bool { n, _ := h.store.InboxCount(context.Background()); return n == 0 })
}

func TestEchoAndObserveModes(t *testing.T) {
	h := newRtHarness(t, "echo", nil)
	h.start(t)
	_ = h.sendGroup(groupEvent{ID: "e1", Content: "回声测试"})
	waitFor(t, 2*time.Second, "echo reply", func() bool { return len(h.qqRequests()) == 1 })
	if q := h.qqRequests()[0]; q["content"] != "【回显】回声测试" {
		t.Fatalf("echo content: %+v", q)
	}
	if len(h.llmRequests()) != 0 {
		t.Fatal("echo mode called LLM")
	}
	// Dedup applies in echo mode as well.
	_ = h.sendGroup(groupEvent{ID: "e1", Content: "回声测试"})
	time.Sleep(100 * time.Millisecond)
	if len(h.qqRequests()) != 1 {
		t.Fatalf("duplicate echo: %d", len(h.qqRequests()))
	}
	h2 := newRtHarness(t, "observe", nil)
	h2.start(t)
	_ = h2.sendGroup(groupEvent{ID: "o1", Content: "只观察"})
	waitFor(t, 2*time.Second, "observe stored", func() bool {
		hist, _ := h2.store.RecentHistory(context.Background(), "b|group|g1", 10)
		return len(hist) == 1
	})
	if len(h2.qqRequests()) != 0 || len(h2.llmRequests()) != 0 {
		t.Fatal("observe mode replied")
	}
}

func TestRestResumeFlow(t *testing.T) {
	h := newRtHarness(t, "agent", func(w http.ResponseWriter, r *http.Request, req gateReq, n int) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
			"finish_reason": "stop", "message": map[string]any{"role": "assistant", "content": "我回来了。"},
		}}})
	})
	h.start(t)
	_ = h.sendGroup(groupEvent{ID: "r1", Content: "#rest"})
	waitFor(t, 2*time.Second, "rest ack", func() bool { return len(h.qqRequests()) == 1 })
	if q := h.qqRequests()[0]; q["content"] != "好，我先休息一会儿。" {
		t.Fatalf("rest ack: %+v", q)
	}
	if len(h.llmRequests()) != 0 {
		t.Fatal("rest command called LLM")
	}
	// Messages while resting go to history + backlog, not the model.
	_ = h.sendGroup(groupEvent{ID: "r2", Content: "休息时的消息"})
	_ = h.sendGroup(groupEvent{ID: "r3", Content: "@bot 再说一句", Name: "Bob"})
	waitFor(t, 2*time.Second, "resting backlog", func() bool {
		hist, _ := h.store.RecentHistory(context.Background(), "b|group|g1", 10)
		return len(hist) >= 3
	})
	time.Sleep(100 * time.Millisecond)
	if len(h.llmRequests()) != 0 {
		t.Fatalf("resting chat called LLM: %d", len(h.llmRequests()))
	}
	_ = h.sendGroup(groupEvent{ID: "r4", Content: "#resume"})
	waitFor(t, 3*time.Second, "resume final", func() bool { return len(h.qqRequests()) >= 2 })
	reqs := h.llmRequests()
	if len(reqs) != 1 {
		t.Fatalf("resume llm calls: %d", len(reqs))
	}
	found := false
	for _, m := range reqs[0].Messages {
		if c, ok := m.Content.(string); ok && strings.Contains(c, "休息时的消息") {
			found = true
		}
	}
	if !found {
		t.Fatalf("backlog not injected on resume: %s", reqs[0].Raw)
	}
	if last := h.qqRequests()[len(h.qqRequests())-1]; last["content"] != "我回来了。" {
		t.Fatalf("resume reply: %+v", last)
	}
}

func TestMemoryCardsInjectedInPrompt(t *testing.T) {
	h := newRtHarness(t, "agent", nil)
	h.start(t)
	ctx := context.Background()
	conv := model.Conversation{BotID: "b", Kind: model.KindGroup, ID: "g1"}
	lg := slog.New(slog.NewTextHandler(io.Discard, nil))
	ms, err := memory.Open(filepath.Join(t.TempDir(), "m.db"), "b", h.cfg.Memory, lg)
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()
	if _, err := ms.Upsert(ctx, conv.Key(), "chat", "", "本群把喝茶当约饭暗号。", memory.UpsertOptions{Source: "test"}); err != nil {
		t.Fatal(err)
	}
	if _, err := ms.Upsert(ctx, conv.Key(), "user", "u1", "希望被叫作阿澈。", memory.UpsertOptions{Source: "test"}); err != nil {
		t.Fatal(err)
	}
	if _, err := ms.Upsert(ctx, conv.Key(), "user", "u2", "别人的私密偏好不该出现。", memory.UpsertOptions{Source: "test"}); err != nil {
		t.Fatal(err)
	}
	h.manager.bots["b"].Runner.Memory = ms
	if err := h.sendGroup(groupEvent{ID: "mem1", Content: "叫我什么来着"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "memory llm call", func() bool { return len(h.llmRequests()) == 1 })
	req := h.llmRequests()[0]
	var sys strings.Builder
	for _, m := range req.Messages {
		if m.Role == "system" {
			if c, ok := m.Content.(string); ok {
				sys.WriteString(c)
				sys.WriteString("\n")
			}
		}
	}
	s := sys.String()
	if !strings.Contains(s, "chat:b|group|g1") || !strings.Contains(s, "user:b|group|g1:u1") || !strings.Contains(s, "喝茶当约饭暗号") || !strings.Contains(s, "希望被叫作阿澈") {
		t.Fatalf("memory cards not injected:\n%s", s)
	}
	if !strings.Contains(s, "user_id=u1") {
		t.Fatalf("speaker user_id not annotated in prompt:\n%s", s)
	}
	// The current user message must carry the speaker's openid so the model
	// can create/update that speaker's user card via memory_update_card.
	userMarked := false
	for _, m := range req.Messages {
		if c, ok := m.Content.(string); ok && m.Role == "user" && strings.Contains(c, "user_id=u1") && strings.Contains(c, "叫我什么来着") {
			userMarked = true
		}
	}
	if !userMarked {
		t.Fatalf("inbound group message lacks user_id annotation: %s", req.Raw)
	}
	if strings.Contains(s, "别人的私密偏好") {
		t.Fatalf("another user's card leaked into prompt:\n%s", s)
	}
}

func TestArcadeMenuDedupAndPassiveFields(t *testing.T) {
	h := newRtHarness(t, "agent", nil)
	h.start(t)
	ev := groupEvent{
		ID: "arc-menu", Content: "#游乐场", User: "SECRET-MENU-USER", Name: "Alice", Group: "g-menu",
	}
	if err := h.sendGroup(ev); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "arcade menu reply", func() bool { return len(h.qqMessageRequests()) >= 1 })
	reqs := h.qqMessageRequests()
	if len(reqs) != 1 {
		t.Fatalf("menu replies: %+v", reqs)
	}
	content := qqText(reqs[0])
	if !strings.HasPrefix(content, "**游乐场**\n") || !strings.Contains(content, "灯阵") || !strings.Contains(content, "下一步") {
		t.Fatalf("menu content: %q", content)
	}
	if strings.Contains(content, "SECRET-MENU-USER") {
		t.Fatalf("menu leaked raw user id: %q", content)
	}
	if reqs[0]["msg_id"] != "arc-menu" || reqs[0]["msg_seq"].(float64) != 1 || reqs[0]["msg_type"].(float64) != 2 {
		t.Fatalf("menu passive routing: %+v", reqs[0])
	}
	if n := len(h.llmRequests()); n != 0 {
		t.Fatalf("menu called LLM %d times", n)
	}
	// Gateway-level dedup must not run the command twice.
	if err := h.sendGroup(ev); err != nil {
		t.Fatal(err)
	}
	time.Sleep(120 * time.Millisecond)
	if len(h.qqMessageRequests()) != 1 || len(h.llmRequests()) != 0 {
		t.Fatalf("duplicate menu ran again: qq=%d llm=%d", len(h.qqMessageRequests()), len(h.llmRequests()))
	}
	// Another conversation gets its own passive reply and no model call.
	if err := h.sendGroup(groupEvent{
		ID: "arc-help-g2", Content: "#游戏帮助", User: "SECRET-HELP-USER", Group: "g-help",
	}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "arcade help reply", func() bool { return len(h.qqMessageRequests()) >= 2 })
	reqs = h.qqMessageRequests()
	help := qqText(reqs[1])
	if !strings.HasPrefix(help, "**游戏帮助**\n") || !strings.Contains(help, "下一步") {
		t.Fatalf("help content: %q", help)
	}
	if reqs[1]["msg_id"] != "arc-help-g2" || reqs[1]["msg_seq"].(float64) != 1 {
		t.Fatalf("help passive routing: %+v", reqs[1])
	}
	if n := len(h.llmRequests()); n != 0 {
		t.Fatalf("help called LLM %d times", n)
	}
	waitFor(t, 2*time.Second, "arcade menu inbox drained", func() bool {
		n, _ := h.store.InboxCount(context.Background())
		return n == 0
	})
}

func TestClassifyInboundArcadeSlashAliasesAndWhitelist(t *testing.T) {
	cfg := &config.Loaded{Config: config.Defaults()}
	a := &actor{m: &Manager{cfg: cfg}}

	commands := []string{
		"游乐场", "游戏帮助",
		"深潜", "破译", "钓鱼", "鱼缸", "鱼谱",
		"星图", "像素岛", "擂台", "碰运气", "灯阵", "街报",
		"凑局", "冰箱", "猫旅", "旅册", "造街", "街景",
		"剧场", "片单", "末班车",
		"雾港", "身份卡", "雾港地图", "继续",
	}
	for _, name := range commands {
		for _, prefix := range []string{"#", "/"} {
			in := &model.Inbound{Content: prefix + name}
			if got := a.classifyInbound(in); got != cmdArcade {
				t.Fatalf("classify %q = %v, want cmdArcade", in.Content, got)
			}
		}
	}

	cases := []struct {
		name    string
		content string
		ambient bool
		want    command
	}{
		{name: "plain continue stays global", content: "继续", want: cmdContinue},
		{name: "punctuated continue stays global", content: "继续发！", want: cmdContinue},
		{name: "unknown slash goes to normal chat", content: "/雾港外传", want: cmdNone},
		{name: "unknown hash goes to normal chat", content: "#不存在的玩法", want: cmdNone},
		{name: "longer first word is not prefix match", content: "/游乐场外传", want: cmdNone},
		{name: "ambient mention is rejected", content: "/游乐场", ambient: true, want: cmdNone},
		{name: "empty message is rejected", content: "   ", want: cmdNone},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := &model.Inbound{Content: tc.content, Ambient: tc.ambient}
			if got := a.classifyInbound(in); got != tc.want {
				t.Fatalf("classify %q = %v, want %v", tc.content, got, tc.want)
			}
		})
	}

	cfg.Mode = "observe"
	if got := a.classifyInbound(&model.Inbound{Content: "/游乐场"}); got != cmdNone {
		t.Fatalf("observe mode classified arcade as %v", got)
	}
	cfg.Mode = "agent"
	cfg.Commands.Enabled = false
	if got := a.classifyInbound(&model.Inbound{Content: "/游乐场"}); got != cmdNone {
		t.Fatalf("disabled commands classified arcade as %v", got)
	}
}

func TestArcadeSlashAfterAtMentionAndUnknownSlashFallsThrough(t *testing.T) {
	h := newRtHarness(t, "agent", nil)
	h.start(t)

	if err := h.sendGroup(groupEvent{
		ID: "arc-slash-menu", Content: "<@!self-openid> /游乐场",
		User: "u-slash", Group: "g-slash",
	}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "slash arcade menu reply", func() bool {
		return len(h.qqMessageRequests()) >= 1
	})
	reqs := h.qqMessageRequests()
	content := qqText(reqs[0])
	if !strings.HasPrefix(content, "**游乐场**\n") || !strings.Contains(content, "下一步") {
		t.Fatalf("slash menu content: %q", content)
	}
	if n := len(h.llmRequests()); n != 0 {
		t.Fatalf("slash arcade command called LLM %d times", n)
	}

	for _, text := range []string{"/雾港", "/身份卡", "/雾港地图", "/继续"} {
		before := len(h.qqMessageRequests())
		if err := h.sendGroup(groupEvent{
			ID: "arc-slash-" + strings.TrimPrefix(text, "/"), Content: "<@!self-openid> " + text,
			User: "u-slash", Group: "g-slash",
		}); err != nil {
			t.Fatal(err)
		}
		waitFor(t, 3*time.Second, "slash harbor reply "+text, func() bool {
			return len(h.qqMessageRequests()) > before
		})
		if n := len(h.llmRequests()); n != 0 {
			t.Fatalf("slash command %q called LLM %d times", text, n)
		}
	}

	beforeNormal := len(h.qqMessageRequests())
	if err := h.sendGroup(groupEvent{
		ID: "slash-normal", Content: "/这不是游乐场指令",
		User: "u-normal", Group: "g-normal",
	}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "unknown slash normal reply", func() bool {
		return len(h.qqMessageRequests()) > beforeNormal && len(h.llmRequests()) >= 1
	})
	if n := len(h.llmRequests()); n != 1 {
		t.Fatalf("unknown slash called LLM %d times", n)
	}
}

func TestArcadeImageSuccessUsesPassiveSequenceAndFinal(t *testing.T) {
	h := newRtHarness(t, "agent", nil)
	h.start(t)
	ev := groupEvent{
		ID: "arc-img-ok", Content: "#像素岛 潮声测试", User: "SECRET-IMG-USER", Group: "g-img-ok",
	}
	if err := h.sendGroup(ev); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "arcade image and caption", func() bool {
		return len(h.qqMessageRequests()) >= 2
	})
	reqs := h.qqMessageRequests()
	if len(reqs) != 2 {
		t.Fatalf("image result messages: %+v", reqs)
	}
	media, caption := reqs[0], reqs[1]
	if media["msg_id"] != "arc-img-ok" || media["msg_seq"].(float64) != 1 || media["msg_type"].(float64) != 7 {
		t.Fatalf("image payload: %+v", media)
	}
	mediaInfo, _ := media["media"].(map[string]any)
	if mediaInfo["file_info"] != "FI" {
		t.Fatalf("media file_info: %+v", media)
	}
	text := qqText(caption)
	if caption["msg_id"] != "arc-img-ok" || caption["msg_seq"].(float64) != 2 ||
		caption["msg_type"].(float64) != 2 || !strings.Contains(text, "下一步") {
		t.Fatalf("caption payload: %+v", caption)
	}
	if strings.Contains(text, "SECRET-IMG-USER") {
		t.Fatalf("image caption leaked raw user id: %q", text)
	}
	if n, _ := h.store.PassiveCount(context.Background(), "arc-img-ok"); n != 2 {
		t.Fatalf("passive count after image result = %d, want 2", n)
	}
	trigger := model.DedupKeyForMessage("b", "arc-img-ok", "")
	waitFor(t, 2*time.Second, "image terminal history", func() bool {
		ok, _ := h.store.HasTerminalAnswer(context.Background(), trigger)
		return ok
	})
	if n := len(h.llmRequests()); n != 0 {
		t.Fatalf("image command called LLM %d times", n)
	}
	if err := h.sendGroup(ev); err != nil {
		t.Fatal(err)
	}
	time.Sleep(120 * time.Millisecond)
	if len(h.qqMessageRequests()) != 2 || len(h.llmRequests()) != 0 {
		t.Fatalf("duplicate image command ran again: qq=%d llm=%d", len(h.qqMessageRequests()), len(h.llmRequests()))
	}
}

func TestArcadeImageFailureFallsBackToSinglePassiveText(t *testing.T) {
	h := newRtHarness(t, "agent", nil)
	var uploads atomic.Int32
	h.setQQHook(func(path string, body map[string]any) (int, string, bool) {
		if strings.HasSuffix(path, "/files") {
			uploads.Add(1)
			return http.StatusBadRequest, `{"err_code":10000,"message":"upload rejected"}`, true
		}
		return 0, "", false
	})
	h.start(t)
	ev := groupEvent{
		ID: "arc-img-fail", Content: "#星图 潮声失败", User: "SECRET-FAIL-USER", Group: "g-img-fail",
	}
	if err := h.sendGroup(ev); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "arcade image fallback", func() bool {
		return len(h.qqMessageRequests()) >= 1
	})
	reqs := h.qqMessageRequests()
	if len(reqs) != 1 {
		t.Fatalf("fallback should send exactly one message: %+v", reqs)
	}
	text := qqText(reqs[0])
	if text == "" || !strings.Contains(text, "下一步") || strings.Contains(text, "SECRET-FAIL-USER") {
		t.Fatalf("fallback text: %q", text)
	}
	if reqs[0]["msg_id"] != "arc-img-fail" || reqs[0]["msg_seq"].(float64) != 1 || reqs[0]["msg_type"].(float64) != 2 {
		t.Fatalf("fallback routing: %+v", reqs[0])
	}
	if uploads.Load() != 1 {
		t.Fatalf("expected one failed upload attempt, got %d", uploads.Load())
	}
	if n, _ := h.store.PassiveCount(context.Background(), "arc-img-fail"); n != 1 {
		t.Fatalf("failed upload consumed passive replies: %d", n)
	}
	trigger := model.DedupKeyForMessage("b", "arc-img-fail", "")
	waitFor(t, 2*time.Second, "fallback terminal history", func() bool {
		ok, _ := h.store.HasTerminalAnswer(context.Background(), trigger)
		return ok
	})
	if n := len(h.llmRequests()); n != 0 {
		t.Fatalf("failed image command called LLM %d times", n)
	}
	time.Sleep(120 * time.Millisecond)
	if len(h.qqMessageRequests()) != 1 {
		t.Fatalf("fallback duplicated: %+v", h.qqMessageRequests())
	}
}

func TestArcadeSwitchesAndDisabledModules(t *testing.T) {
	// The legacy commands.enabled switch still gates arcade commands.
	off := newRtHarness(t, "agent", nil)
	off.cfg.Commands.Enabled = false
	off.start(t)
	if err := off.sendGroup(groupEvent{ID: "arc-off", Content: "#游乐场", Group: "g-off"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "normal LLM reply when commands disabled", func() bool {
		return len(off.llmRequests()) == 1 && len(off.qqMessageRequests()) == 1
	})
	if got, _ := off.qqMessageRequests()[0]["content"].(string); got != "收到。" {
		t.Fatalf("commands disabled should use normal turn, got %q", got)
	}

	// A disabled module is handled by arcade and excluded from the menu.
	part := newRtHarness(t, "agent", nil)
	part.cfg.Commands.ArcadeDisabled = []string{"lantern"}
	part.start(t)
	if err := part.sendGroup(groupEvent{ID: "arc-lantern-off", Content: "#灯阵", Group: "g-part"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "disabled lantern reply", func() bool {
		return len(part.qqMessageRequests()) >= 1
	})
	disabledText := qqText(part.qqMessageRequests()[0])
	if !strings.Contains(disabledText, "暂未开放") || !strings.Contains(disabledText, "下一步") {
		t.Fatalf("disabled lantern text: %q", disabledText)
	}
	if err := part.sendGroup(groupEvent{ID: "arc-menu-filtered", Content: "#游乐场", Group: "g-part"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "filtered menu reply", func() bool {
		return len(part.qqMessageRequests()) >= 2
	})
	menu := qqText(part.qqMessageRequests()[1])
	if !strings.Contains(menu, "破译") || strings.Contains(menu, "灯阵") {
		t.Fatalf("menu ignored disabled lantern: %q", menu)
	}
	if n := len(part.llmRequests()); n != 0 {
		t.Fatalf("disabled module called LLM %d times", n)
	}

	// "all" pauses the arcade without falling through to the model.
	all := newRtHarness(t, "agent", nil)
	all.cfg.Commands.ArcadeDisabled = []string{"all"}
	all.start(t)
	_ = all.sendGroup(groupEvent{ID: "arc-all-menu", Content: "#游乐场", Group: "g-all"})
	_ = all.sendGroup(groupEvent{ID: "arc-all-vault", Content: "#破译 0123", Group: "g-all"})
	waitFor(t, 3*time.Second, "all disabled replies", func() bool {
		return len(all.qqMessageRequests()) >= 2
	})
	reqs := all.qqMessageRequests()
	first := qqText(reqs[0])
	second := qqText(reqs[1])
	if !strings.Contains(first, "暂停开放") || !strings.Contains(second, "暂未开放") {
		t.Fatalf("all-disabled replies: %q | %q", first, second)
	}
	if n := len(all.llmRequests()); n != 0 {
		t.Fatalf("all-disabled called LLM %d times", n)
	}
}

func TestArcadeChatStateIsolation(t *testing.T) {
	h := newRtHarness(t, "agent", nil)
	h.start(t)
	user := "SECRET-SHARED-USER"
	_ = h.sendGroup(groupEvent{ID: "iso-g1-move", Content: "#灯阵 11", User: user, Group: "g-iso-a"})
	waitFor(t, 3*time.Second, "first group lantern move", func() bool { return len(h.qqMessageRequests()) >= 1 })
	_ = h.sendGroup(groupEvent{ID: "iso-g1-status", Content: "#灯阵", User: user, Group: "g-iso-a"})
	waitFor(t, 3*time.Second, "first group lantern status", func() bool { return len(h.qqMessageRequests()) >= 2 })
	_ = h.sendGroup(groupEvent{ID: "iso-g2-status", Content: "#灯阵", User: user, Group: "g-iso-b"})
	waitFor(t, 3*time.Second, "other group lantern status", func() bool { return len(h.qqMessageRequests()) >= 3 })
	reqs := h.qqMessageRequests()
	progress := qqText(reqs[1])
	other := qqText(reqs[2])
	if !strings.Contains(progress, "1 步") || strings.Contains(progress, "0 步") {
		t.Fatalf("same chat did not retain progress: %q", progress)
	}
	if !strings.Contains(other, "0 步") || !strings.Contains(other, "下一步") {
		t.Fatalf("other chat inherited shared state: %q", other)
	}
	for _, req := range reqs {
		if content := qqText(req); strings.Contains(content, user) {
			t.Fatalf("reply leaked raw user id: %q", content)
		}
	}
	if n := len(h.llmRequests()); n != 0 {
		t.Fatalf("arcade state test called LLM %d times", n)
	}
}

func TestArcadeObserveAmbientAndRestDoNotTrigger(t *testing.T) {
	// Observe stores the command but never replies or calls the model.
	obs := newRtHarness(t, "observe", nil)
	obs.start(t)
	_ = obs.sendGroup(groupEvent{ID: "obs-arc", Content: "#游乐场", Group: "g-obs"})
	waitFor(t, 2*time.Second, "observe arcade stored", func() bool {
		hist, _ := obs.store.RecentHistory(context.Background(), "b|group|g-obs", 10)
		return len(hist) == 1
	})
	time.Sleep(100 * time.Millisecond)
	if len(obs.qqMessageRequests()) != 0 || len(obs.llmRequests()) != 0 {
		t.Fatalf("observe replied to arcade: qq=%d llm=%d", len(obs.qqMessageRequests()), len(obs.llmRequests()))
	}
	if n, _ := obs.store.InboxCount(context.Background()); n != 0 {
		t.Fatalf("observe arcade left inbox rows: %d", n)
	}

	// Non-@ group chatter cannot invoke arcade or wake the model.
	amb := newRtHarness(t, "agent", nil)
	amb.start(t)
	_ = amb.sendGroup(groupEvent{
		ID: "amb-arc", Type: "GROUP_MESSAGE_CREATE", Content: "#游乐场", Group: "g-amb",
	})
	waitFor(t, 2*time.Second, "ambient arcade stored", func() bool {
		hist, _ := amb.store.RecentHistory(context.Background(), "b|group|g-amb", 10)
		return len(hist) == 1
	})
	time.Sleep(120 * time.Millisecond)
	if len(amb.qqMessageRequests()) != 0 || len(amb.llmRequests()) != 0 {
		t.Fatalf("ambient arcade triggered: qq=%d llm=%d", len(amb.qqMessageRequests()), len(amb.llmRequests()))
	}

	// While resting, the command is backlogged rather than executed.
	rest := newRtHarness(t, "agent", nil)
	rest.start(t)
	_ = rest.sendGroup(groupEvent{ID: "rest-open", Content: "#rest", Group: "g-rest-arc"})
	waitFor(t, 2*time.Second, "rest acknowledgement", func() bool {
		return len(rest.qqMessageRequests()) == 1
	})
	_ = rest.sendGroup(groupEvent{ID: "rest-arc", Content: "#游乐场", Group: "g-rest-arc"})
	waitFor(t, 2*time.Second, "rest arcade backlogged", func() bool {
		hist, _ := rest.store.RecentHistory(context.Background(), "b|group|g-rest-arc", 10)
		return len(hist) >= 3
	})
	time.Sleep(120 * time.Millisecond)
	if len(rest.qqMessageRequests()) != 1 || len(rest.llmRequests()) != 0 {
		t.Fatalf("rest executed arcade: qq=%d llm=%d", len(rest.qqMessageRequests()), len(rest.llmRequests()))
	}
}

func TestArcadeCommandInsertedDuringTurnIsNotSteered(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	h := newRtHarness(t, "agent", func(w http.ResponseWriter, r *http.Request, req gateReq, n int) {
		if n == 1 {
			once.Do(func() { close(started) })
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
			"finish_reason": "stop", "message": map[string]any{"role": "assistant", "content": "普通回复。"},
		}}})
	})
	h.start(t)
	if err := h.sendGroup(groupEvent{ID: "turn-normal", Content: "聊一句", Group: "g-turn"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("normal turn did not start")
	}
	if err := h.sendGroup(groupEvent{ID: "turn-arc", Content: "#游乐场", Group: "g-turn"}); err != nil {
		t.Fatal(err)
	}
	close(release)
	waitFor(t, 5*time.Second, "normal reply and deferred arcade reply", func() bool {
		return len(h.qqMessageRequests()) >= 2
	})
	reqs := h.qqMessageRequests()
	if got, _ := reqs[0]["content"].(string); got != "普通回复。" {
		t.Fatalf("normal reply: %+v", reqs[0])
	}
	if menu := qqText(reqs[1]); !strings.HasPrefix(menu, "**游乐场**\n") {
		t.Fatalf("deferred arcade reply: %+v", reqs[1])
	}
	if n := len(h.llmRequests()); n != 1 {
		t.Fatalf("inserted arcade command caused %d LLM calls", n)
	}
	waitFor(t, 2*time.Second, "inserted arcade inbox drained", func() bool {
		n, _ := h.store.InboxCount(context.Background())
		return n == 0
	})
}

func boolPtr(b bool) *bool { return &b }
