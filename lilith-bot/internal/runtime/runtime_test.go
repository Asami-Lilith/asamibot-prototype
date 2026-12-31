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
	h.mu.Lock()
	defer h.mu.Unlock()
	h.qqReqs = append(h.qqReqs, body)
}

func (h *rtHarness) qqRequests() []map[string]any {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]map[string]any(nil), h.qqReqs...)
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
		h.addQQ(body)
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

func boolPtr(b bool) *bool { return &b }
