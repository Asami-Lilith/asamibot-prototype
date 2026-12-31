package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"lilith-bot/internal/config"
)

func newTestClient(t *testing.T, h http.HandlerFunc) (*Client, *[]map[string]any) {
	t.Helper()
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		bodies = append(bodies, m)
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	cfg := config.Defaults().Agent
	cfg.BaseURL = srv.URL
	cfg.Model = "fake"
	cfg.RetryMax = 0
	cfg.RequestTimeoutMs = 5000
	cfg.MaxTokens = 256
	cfg.UserAgent = "openai-test/1.0"
	cfg.SessionHeader = "x-opencode-session"
	off := false
	cfg.Stream = &off
	c := New(cfg, "sk-secret", "fake", slog.New(slog.NewTextHandler(io.Discard, nil)))
	return c, &bodies
}

func TestNonStreamParseAndHeaders(t *testing.T) {
	c, bodies := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-secret" {
			t.Errorf("authorization header: %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("User-Agent") != "openai-test/1.0" {
			t.Errorf("user-agent: %q", r.Header.Get("User-Agent"))
		}
		if r.Header.Get("x-opencode-session") != "sess-1" {
			t.Errorf("session header: %q", r.Header.Get("x-opencode-session"))
		}
		if r.URL.Path != "/chat/completions" {
			t.Errorf("path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"finish_reason":"tool_calls","message":{"content":"","reasoning_content":"think","tool_calls":[{"id":"c1","type":"function","function":{"name":"qq_send_message","arguments":"{\"content\":\"hi\"}"}}]}}],"usage":{"prompt_tokens":3,"completion_tokens":4,"total_tokens":7}}`))
	})
	comp, err := c.Chat(context.Background(), Request{Messages: []Message{TextMessage("user", "hi")}, Tools: []Tool{{Type: "function", Function: ToolFunction{Name: "qq_send_message", Parameters: json.RawMessage(`{"type":"object"}`)}}}}, "sess-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(comp.ToolCalls) != 1 || comp.ToolCalls[0].Function.Name != "qq_send_message" || comp.ToolCalls[0].Function.Arguments != `{"content":"hi"}` {
		t.Fatalf("tool calls: %+v", comp.ToolCalls)
	}
	if comp.Reasoning != "think" || comp.Usage.TotalTokens != 7 || comp.FinishReason != "tool_calls" {
		t.Fatalf("completion: %+v", comp)
	}
	body := (*bodies)[0]
	if body["model"] != "fake" || body["max_tokens"].(float64) != 256 || body["tool_choice"] != "auto" || body["stream"] != false {
		t.Fatalf("request body: %+v", body)
	}
}

func TestStreamingAggregatesToolCallsAndUsage(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		chunks := []string{
			`{"choices":[{"delta":{"role":"assistant","reasoning_content":"想"}}]}`,
			`{"choices":[{"delta":{"content":"先查"}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_a","type":"function","function":{"name":"qq_send_message","arguments":"{\"content\""}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":":\"先发\"}"}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":1,"id":"call_b","type":"function","function":{"name":"web_search","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`,
			`{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":20,"total_tokens":30,"prompt_cache_hit_tokens":4}}`,
		}
		for _, ch := range chunks {
			fmt.Fprintf(w, "data: %s\n\n", ch)
			fl.Flush()
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
		fl.Flush()
	})
	on := true
	c.stream = true
	c.cfg.Stream = &on
	comp, err := c.Chat(context.Background(), Request{Messages: []Message{TextMessage("user", "x")}}, "s", nil)
	if err != nil {
		t.Fatal(err)
	}
	if comp.Content != "先查" || comp.Reasoning != "想" {
		t.Fatalf("content/reasoning: %+v", comp)
	}
	if len(comp.ToolCalls) != 2 {
		t.Fatalf("tool calls: %+v", comp.ToolCalls)
	}
	if comp.ToolCalls[0].ID != "call_a" || comp.ToolCalls[0].Function.Arguments != `{"content":"先发"}` || comp.ToolCalls[0].Function.Name != "qq_send_message" {
		t.Fatalf("call0: %+v", comp.ToolCalls[0])
	}
	if comp.ToolCalls[1].Function.Name != "web_search" || comp.ToolCalls[1].Function.Arguments != "{}" {
		t.Fatalf("call1: %+v", comp.ToolCalls[1])
	}
	if comp.Usage.TotalTokens != 30 || comp.Usage.CacheHitTokens != 4 || comp.FinishReason != "tool_calls" {
		t.Fatalf("usage/finish: %+v", comp)
	}
}

func TestRetryOn5xxAndNoRetryOn401(t *testing.T) {
	var calls atomic.Int32
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if n == 1 {
			w.WriteHeader(503)
			_, _ = w.Write([]byte(`{"error":{"message":"busy"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"finish_reason":"stop","message":{"content":"ok"}}]}`))
	})
	c.cfg.RetryMax = 2
	comp, err := c.Chat(context.Background(), Request{Messages: []Message{TextMessage("user", "x")}}, "s", nil)
	if err != nil || strings.TrimSpace(comp.Content) != "ok" || calls.Load() != 2 {
		t.Fatalf("retry: %+v %v calls=%d", comp, err, calls.Load())
	}
}

func Test401IsNotRetried(t *testing.T) {
	var calls atomic.Int32
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(401)
		_, _ = w.Write([]byte(`{"error":{"message":"bad key","type":"authentication_error"}}`))
	})
	c.cfg.RetryMax = 3
	_, err := c.Chat(context.Background(), Request{Messages: []Message{TextMessage("user", "x")}}, "s", nil)
	if err == nil || calls.Load() != 1 {
		t.Fatalf("401 should not retry: err=%v calls=%d", err, calls.Load())
	}
	var ae *APIError
	if !errors.As(err, &ae) || ae.Status != 401 || ae.Code != "authentication_error" || ae.Retryable() {
		t.Fatalf("api error classification: %#v", ae)
	}
	if strings.Contains(err.Error(), "sk-secret") {
		t.Fatalf("error leaked the key: %v", err)
	}
}

func TestInterruptStopsStream(t *testing.T) {
	started := make(chan struct{})
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"部分\"}}]}\n\n")
		fl.Flush()
		close(started)
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
	})
	c.stream = true
	on := true
	c.cfg.Stream = &on
	var stop atomic.Bool
	go func() { <-started; stop.Store(true) }()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	_, err := c.Chat(ctx, Request{Messages: []Message{TextMessage("user", "x")}}, "s", stop.Load)
	if !errors.Is(err, ErrInterrupted) {
		t.Fatalf("expected ErrInterrupted, got %v", err)
	}
}

func TestStreamErrorEventAndEmptyStream(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"error\":{\"message\":\"upstream exploded\",\"type\":\"server_error\"}}\n\n"))
	})
	on := true
	c.cfg.Stream = &on
	c.stream = true
	_, err := c.Chat(context.Background(), Request{Messages: []Message{TextMessage("user", "x")}}, "s", nil)
	if err == nil || !strings.Contains(err.Error(), "upstream exploded") {
		t.Fatalf("stream error not surfaced: %v", err)
	}
	c2, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	})
	c2.cfg.Stream = &on
	c2.stream = true
	_, err = c2.Chat(context.Background(), Request{Messages: []Message{TextMessage("user", "x")}}, "s", nil)
	if err == nil {
		t.Fatal("empty stream accepted")
	}
}
