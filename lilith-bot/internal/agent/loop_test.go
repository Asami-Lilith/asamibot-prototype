package agent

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

	"lilith-bot/internal/config"
	"lilith-bot/internal/llm"
	"lilith-bot/internal/model"
	"lilith-bot/internal/outbound"
	"lilith-bot/internal/qq"
	"lilith-bot/internal/store"
	"lilith-bot/internal/tools"
)

type fakeLLMReq struct {
	Messages []llm.Message `json:"messages"`
	Stream   bool          `json:"stream"`
	Raw      string
}

type fakeLLM struct {
	srv     *httptest.Server
	mu      sync.Mutex
	reqs    []fakeLLMReq
	handler func(w http.ResponseWriter, r *http.Request, req fakeLLMReq, n int)
}

func newFakeLLM(t *testing.T, h func(w http.ResponseWriter, r *http.Request, req fakeLLMReq, n int)) *fakeLLM {
	f := &fakeLLM{handler: h}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var req fakeLLMReq
		_ = json.Unmarshal(raw, &req)
		req.Raw = string(raw)
		f.mu.Lock()
		f.reqs = append(f.reqs, req)
		n := len(f.reqs)
		f.mu.Unlock()
		f.handler(w, r, req, n)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeLLM) requests() []fakeLLMReq {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fakeLLMReq(nil), f.reqs...)
}

func writeJSON(w http.ResponseWriter, content string, toolCalls []llm.ToolCall) {
	w.Header().Set("Content-Type", "application/json")
	msg := map[string]any{"role": "assistant", "content": content}
	if len(toolCalls) > 0 {
		msg["tool_calls"] = toolCalls
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
		"finish_reason": "stop", "message": msg,
	}}, "usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15}})
}

func toolCall(id, name, args string) llm.ToolCall {
	return llm.ToolCall{ID: id, Type: "function", Function: llm.FunctionCall{Name: name, Arguments: args}}
}

type fakeQQ struct {
	srv  *httptest.Server
	mu   sync.Mutex
	reqs []map[string]any
}

func newFakeQQ(t *testing.T) *fakeQQ {
	f := &fakeQQ{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "getAppAccessToken") || r.URL.Path == "/token" {
			_, _ = w.Write([]byte(`{"access_token":"test-token","expires_in":7200}`))
			return
		}
		if r.URL.Path == "/users/@me" {
			_, _ = w.Write([]byte(`{"id":"self-id","username":"Lilith"}`))
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		if r.URL.Path == "/v2/groups/g1/messages" || r.URL.Path == "/v2/users/u1/messages" || strings.Contains(r.URL.Path, "/messages") || strings.HasSuffix(r.URL.Path, "/files") {
			f.mu.Lock()
			f.reqs = append(f.reqs, body)
			f.mu.Unlock()
		}
		if strings.HasSuffix(r.URL.Path, "/files") {
			_, _ = w.Write([]byte(`{"file_info":"FI","ttl":300}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"qq-msg-out"}`))
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeQQ) requests() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any(nil), f.reqs...)
}

type harness struct {
	t       *testing.T
	cfg     config.Config
	llm     *fakeLLM
	qq      *fakeQQ
	store   *store.Store
	sender  *outbound.Sender
	runner  *Runner
	botRoot string
}

func newHarness(t *testing.T, h func(w http.ResponseWriter, r *http.Request, req fakeLLMReq, n int)) *harness {
	t.Helper()
	hx := &harness{t: t}
	dir := t.TempDir()
	hx.botRoot = filepath.Join(dir, "bot")
	if err := os.MkdirAll(hx.botRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	hx.llm = newFakeLLM(t, h)
	hx.qq = newFakeQQ(t)
	cfg := config.Defaults()
	cfg.DataDir = dir
	cfg.Agent.BaseURL = hx.llm.srv.URL
	cfg.Agent.APIKeyEnv = "TEST_AI_KEY"
	cfg.Agent.Model = "fake-chat"
	cfg.Agent.MaxTokens = 512
	cfg.Agent.RetryMax = 0
	cfg.Agent.RequestTimeoutMs = 15000
	cfg.Agent.TimeoutMs = 25000
	cfg.Gateway.APIBase = hx.qq.srv.URL
	cfg.Gateway.TokenURL = hx.qq.srv.URL + "/token"
	cfg.Gateway.UserAgent = "agent-test"
	cfg.Gateway.SendTimeoutMs = 3000
	cfg.Gateway.TokenTimeoutMs = 3000
	hx.cfg = cfg

	// Persona fixture.
	skills := filepath.Join(dir, "skills")
	if err := os.MkdirAll(filepath.Join(skills, "lilith-persona"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skills, "lilith-persona", "SKILL.md"), []byte("---\nname: lilith-persona\n---\n你是莉莉丝。用敬语，说话简洁。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(dir, "state.db"), "b", store.OpenOptions{MirrorJSONL: true, MirrorRoot: hx.botRoot})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	hx.store = st
	lg := slog.New(slog.NewTextHandler(io.Discard, nil))
	api := qq.NewAPI(cfg.Gateway, "app", "secret", lg)
	hx.sender = outbound.New(api, st, cfg.Outbound, cfg.Markdown, lg)
	hx.sender.SetRetries(1)
	svc := &tools.Services{Config: cfg, BotRoots: map[string]string{"b": hx.botRoot}}
	reg := tools.NewRegistry(svc, lg)
	client := llm.New(cfg.Agent, "test-key", cfg.Agent.Model, lg)
	persona := NewPersonaLoader(skills, 10000)
	hx.runner = NewRunner(client, st, hx.sender, reg, persona, map[string]string{"b": "lilith-persona"}, cfg.Agent, cfg.History, lg)
	return hx
}

func (h *harness) seedInbound(conv model.Conversation, msgID, content string) *model.Inbound {
	in := &model.Inbound{BotID: "b", Kind: conv.Kind, ChatID: conv.ID, MessageID: msgID, DedupKey: "b|msg:" + msgID + ":", AuthorID: "u1",
		AuthorName: "Alice", Content: content, Mentioned: true, Timestamp: time.Now(), ArrivedAt: time.Now()}
	h.seedHistory(in)
	if conv.Kind == model.KindGroup || conv.Kind == model.KindC2C {
		_ = h.store.PassiveSeen(context.Background(), msgID, conv.Key(), time.Now().Add(time.Hour), conv.Kind.PassiveLimit())
	}
	return in
}

func (h *harness) seedHistory(in *model.Inbound) {
	_, _, err := h.store.AppendHistory(context.Background(), store.Message{ConvKey: in.Conversation().Key(), MsgKey: in.DedupKey, Role: "user",
		SenderID: in.AuthorID, Sender: in.AuthorName, Content: in.Content, Kind: "text", At: in.Timestamp})
	if err != nil {
		h.t.Fatal(err)
	}
}

func conversation(kind model.ChatKind, id string) model.Conversation {
	return model.Conversation{BotID: "b", Kind: kind, ID: id}
}

func TestToolCallThenFinalText(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request, req fakeLLMReq, n int) {
		if n == 1 {
			// The model simply outputs text in the same message as the tool
			// call; only the final step's text is delivered.
			writeJSON(w, "我先看一眼。", []llm.ToolCall{toolCall("call_1", "qq_send_message", `{"content":"我先查一下，稍等。","final":false}`)})
			return
		}
		// Verify tool result was fed back to the model.
		found := false
		for _, m := range req.Messages {
			if m.Role == "tool" && m.ToolCallID == "call_1" {
				found = true
			}
		}
		if !found {
			t.Errorf("tool result not sent back to model")
		}
		writeJSON(w, "查到了，答案是 42。", nil)
	})
	ctx := context.Background()
	conv := conversation(model.KindGroup, "g1")
	in := h.seedInbound(conv, "m1", "帮我查一下答案")
	res, err := h.runner.Run(ctx, &Turn{BotID: "b", Conv: conv, Current: []*model.Inbound{in}, TriggerKey: in.DedupKey, MsgID: in.MessageID, TurnKey: "conv|batch:1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Steps != 2 || res.ToolCalls != 1 || !res.FinalSent {
		t.Fatalf("result: %+v", res)
	}
	reqs := h.qq.requests()
	if len(reqs) != 2 {
		t.Fatalf("expected tool send + final send, got %d: %+v", len(reqs), reqs)
	}
	if reqs[0]["content"] != "我先查一下，稍等。" || reqs[1]["content"] != "查到了，答案是 42。" {
		t.Fatalf("bodies: %+v", reqs)
	}
	if reqs[0]["msg_seq"].(float64) == reqs[1]["msg_seq"].(float64) {
		t.Fatalf("msg_seq should increment: %+v", reqs)
	}
	// The model's intermediate "我先看一眼。" (in the same assistant message as
	// the tool call) must not be sent.
	for _, q := range reqs {
		if c, _ := q["content"].(string); strings.Contains(c, "我先看一眼") {
			t.Fatalf("intermediate assistant text leaked: %+v", q)
		}
	}
	// System prompt carries persona + guide, and not the raw frontmatter.
	first := h.llm.requests()[0]
	sys, _ := first.Messages[0].Content.(string)
	if !strings.Contains(sys, "你是莉莉丝") || !strings.Contains(sys, "渠道操作手册") || strings.Contains(sys, "name: lilith-persona") {
		t.Fatalf("system prompt: %s", sys)
	}
}

func TestFinalToolEndsTurnAndSuppressesDuplicateFinal(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request, req fakeLLMReq, n int) {
		if n == 1 {
			writeJSON(w, "好了。", []llm.ToolCall{toolCall("c1", "qq_send_message", `{"content":"答案是 42。","final":true}`)})
			return
		}
		t.Errorf("model called again after final tool call")
		writeJSON(w, "答案也是 42。", nil)
	})
	ctx := context.Background()
	conv := conversation(model.KindC2C, "u1")
	in := h.seedInbound(conv, "m2", "是多少")
	res, err := h.runner.Run(ctx, &Turn{BotID: "b", Conv: conv, Current: []*model.Inbound{in}, TriggerKey: in.DedupKey, MsgID: in.MessageID, TurnKey: "t2"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Steps != 1 || !res.FinalSent {
		t.Fatalf("result: %+v", res)
	}
	if n := len(h.llm.requests()); n != 1 {
		t.Fatalf("llm requests after final tool: %d", n)
	}
	if reqs := h.qq.requests(); len(reqs) != 1 || reqs[0]["content"] != "答案是 42。" {
		t.Fatalf("qqu requests: %+v", reqs)
	}
}

func TestFinalTextRepeatingSentContentIsSuppressed(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request, req fakeLLMReq, n int) {
		if n == 1 {
			writeJSON(w, "", []llm.ToolCall{toolCall("c1", "qq_send_message", `{"content":"已经处理好了。","final":false}`)})
			return
		}
		writeJSON(w, "已经处理好了！", nil)
	})
	ctx := context.Background()
	conv := conversation(model.KindGroup, "g1")
	in := h.seedInbound(conv, "m3", "修一下")
	res, err := h.runner.Run(ctx, &Turn{BotID: "b", Conv: conv, Current: []*model.Inbound{in}, TriggerKey: in.DedupKey, MsgID: in.MessageID, TurnKey: "t3"})
	if err != nil {
		t.Fatal(err)
	}
	if reqs := h.qq.requests(); len(reqs) != 1 {
		t.Fatalf("duplicate final was sent: %+v", reqs)
	}
	if !res.FinalSent {
		t.Fatalf("expected final considered handled: %+v", res)
	}
}

func TestAmbientSpeaksOnlyThroughTools(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request, req fakeLLMReq, n int) {
		if n%2 == 1 { // first call: plain text = silence
			writeJSON(w, "我就在旁边看着。", nil)
			return
		}
		writeJSON(w, "", []llm.ToolCall{toolCall("c1", "qq_send_message", `{"content":"你们在聊什么？"}`)})
	})
	ctx := context.Background()
	conv := conversation(model.KindGroup, "g2")
	ambient := func(id, c string) *model.Inbound {
		in := &model.Inbound{BotID: "b", Kind: conv.Kind, ChatID: conv.ID, MessageID: id, DedupKey: "b|msg:" + id + ":", AuthorID: "u2", AuthorName: "Bob",
			Content: c, Ambient: true, Timestamp: time.Now(), ArrivedAt: time.Now()}
		h.seedHistory(in)
		return in
	}
	in := ambient("m4", "今天吃啥")
	res, err := h.runner.Run(ctx, &Turn{BotID: "b", Conv: conv, Ambient: true, Current: []*model.Inbound{in}, TriggerKey: in.DedupKey, MsgID: in.MessageID, TurnKey: "t4"})
	if err != nil {
		t.Fatal(err)
	}
	if res.FinalSent || len(h.qq.requests()) != 0 {
		t.Fatalf("ambient text leaked: %+v", res)
	}
	in2 := ambient("m5", "有人吗")
	res, err = h.runner.Run(ctx, &Turn{BotID: "b", Conv: conv, Ambient: true, Current: []*model.Inbound{in2}, TriggerKey: in2.DedupKey, MsgID: in2.MessageID, TurnKey: "t5"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.FinalSent || len(h.qq.requests()) != 1 || h.qq.requests()[0]["content"] != "你们在聊什么？" {
		t.Fatalf("ambient tool send failed: %+v / %+v", res, h.qq.requests())
	}
}

func TestSteerInterruptsStreamAndInjectsMessage(t *testing.T) {
	started := make(chan struct{})
	var pendingMu sync.Mutex
	var pending []*model.Inbound
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request, req fakeLLMReq, n int) {
		// Has the inserted message reached the request?
		hasInsert := false
		for _, m := range req.Messages {
			if b, _ := m.Content.(string); strings.Contains(b, "回合进行中插入的新消息") && strings.Contains(b, "顺便问下天气") {
				hasInsert = true
			}
		}
		if n == 1 {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(200)
			fl, _ := w.(http.Flusher)
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"让我想想\"},\"finish_reason\":null}]}\n\n")
			fl.Flush()
			close(started)
			// Hold the stream open until the client cancels it on interrupt.
			select {
			case <-r.Context().Done():
			case <-time.After(8 * time.Second):
				t.Error("stream was not interrupted")
			}
			return
		}
		if !hasInsert {
			t.Errorf("retry request did not contain the inserted message: %s", req.Raw)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		fl, _ := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"刚才的问题我想好了，\"}}]}\n\n")
		fl.Flush()
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"天气也一起看过了。\"},\"finish_reason\":\"stop\"}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
		fl.Flush()
	})
	ctx := context.Background()
	conv := conversation(model.KindGroup, "g3")
	in := h.seedInbound(conv, "m6", "第一件事")
	conv2 := conversation(model.KindGroup, "g3")
	inserted := &model.Inbound{BotID: "b", Kind: conv2.Kind, ChatID: conv2.ID, MessageID: "m7", DedupKey: "b|msg:m7:", AuthorID: "u3", AuthorName: "Carol",
		Content: "顺便问下天气", Mentioned: true, Timestamp: time.Now(), ArrivedAt: time.Now()}
	h.seedHistory(inserted)
	go func() {
		<-started
		pendingMu.Lock()
		pending = append(pending, inserted)
		pendingMu.Unlock()
	}()
	var delivered bool
	turn := &Turn{BotID: "b", Conv: conv, Current: []*model.Inbound{in}, TriggerKey: in.DedupKey, MsgID: in.MessageID, TurnKey: "t6",
		Steer: func() []*model.Inbound {
			pendingMu.Lock()
			defer pendingMu.Unlock()
			out := pending
			pending = nil
			return out
		},
		HasPending: func() bool {
			pendingMu.Lock()
			defer pendingMu.Unlock()
			return len(pending) > 0
		}}
	res, err := h.runner.Run(ctx, turn)
	if err != nil {
		t.Fatal(err)
	}
	_ = delivered
	if res.Interrupts != 1 {
		t.Fatalf("expected exactly one interrupt, got %+v", res)
	}
	reqs := h.llm.requests()
	if len(reqs) != 2 {
		t.Fatalf("expected first (cancelled) + retry request, got %d", len(reqs))
	}
	q := h.qq.requests()
	if len(q) != 1 || q[0]["content"] != "刚才的问题我想好了，天气也一起看过了。" {
		t.Fatalf("final after steer: %+v", q)
	}
}

func TestGarbledFinalRetriedOnce(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request, req fakeLLMReq, n int) {
		if n == 1 {
			writeJSON(w, "\ufffd\ufffd\ufffd\ufffd\ufffd\ufffd\ufffd\ufffd\ufffd\ufffd\ufffd\ufffd\ufffd\ufffd", nil)
			return
		}
		writeJSON(w, "抱歉，刚才卡了一下。你想问什么？", nil)
	})
	ctx := context.Background()
	conv := conversation(model.KindC2C, "u2")
	in := h.seedInbound(conv, "m8", "在吗")
	res, err := h.runner.Run(ctx, &Turn{BotID: "b", Conv: conv, Current: []*model.Inbound{in}, TriggerKey: in.DedupKey, MsgID: in.MessageID, TurnKey: "t8"})
	if err != nil {
		t.Fatal(err)
	}
	if len(h.llm.requests()) != 2 {
		t.Fatalf("expected quality retry, llm requests=%d", len(h.llm.requests()))
	}
	if q := h.qq.requests(); len(q) != 1 || q[0]["content"] != "抱歉，刚才卡了一下。你想问什么？" {
		t.Fatalf("retry final: %+v", q)
	}
	if res.Steps < 1 {
		t.Fatalf("steps: %+v", res)
	}
}

func TestIsMetaAckAndQualityHelpers(t *testing.T) {
	for _, s := range []string{"已发送", "（已回复）", "结束回合", "沉默"} {
		if !IsMetaAck(s) {
			t.Errorf("%q should be meta ack", s)
		}
	}
	for _, s := range []string{"已发送给你了，记得查收", "好的"} {
		if IsMetaAck(s) {
			t.Errorf("%q should not be meta ack", s)
		}
	}
	if !IsGarbled(strings.Repeat("\ufffd", 20)) {
		t.Error("replacement runes should be garbled")
	}
	if IsGarbled("正常的回答，带一点标点。") {
		t.Error("normal text flagged")
	}
	if !RepeatsSent("已经处理好了！", []string{"已经处理好了。"}) {
		t.Error("duplicate final not detected")
	}
	if RepeatsSent("还有别的问题吗？", []string{"已经处理好了。"}) {
		t.Error("refusal suffix correctly not duplicate")
	}
}
