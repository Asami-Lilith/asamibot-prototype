// Package llm is a small OpenAI-compatible chat client with streaming,
// tool-call aggregation, retries and cooperative interruption.
package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"

	"lilith-bot/internal/config"
	"lilith-bot/internal/metrics"
)

type ImageURL struct {
	URL string `json:"url"`
}

type ContentPart struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	ImageURL *ImageURL `json:"image_url,omitempty"`
}

type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function FunctionCall `json:"function"`
}

type Message struct {
	Role             string     `json:"role"`
	Content          any        `json:"content,omitempty"`
	ToolCalls        []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID       string     `json:"tool_call_id,omitempty"`
	ReasoningContent string     `json:"reasoning_content,omitempty"`
	Name             string     `json:"name,omitempty"`
}

func TextMessage(role, text string) Message { return Message{Role: role, Content: text} }

type ToolFunction struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

type Tool struct {
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

type Request struct {
	Messages []Message
	Tools    []Tool
}

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
	CacheHitTokens   int `json:"prompt_cache_hit_tokens"`
	CacheMissTokens  int `json:"prompt_cache_miss_tokens"`
}

type Completion struct {
	Content      string
	Reasoning    string
	ToolCalls    []ToolCall
	FinishReason string
	Usage        Usage
}

var ErrInterrupted = errors.New("llm stream interrupted by steering")

// APIError is a safe (no key) description of a failed request.
type APIError struct {
	Status     int
	Code       string
	Body       string
	RetryAfter time.Duration
	Err        error
}

func (e *APIError) Error() string {
	msg := fmt.Sprintf("llm http %d", e.Status)
	if e.Code != "" {
		msg += " (" + e.Code + ")"
	}
	if e.Body != "" {
		b := e.Body
		if len(b) > 400 {
			b = b[:400]
		}
		msg += ": " + b
	} else if e.Err != nil {
		msg += ": " + e.Err.Error()
	}
	return msg
}

func (e *APIError) Unwrap() error { return e.Err }

func (e *APIError) Retryable() bool {
	if e.Err != nil && errors.Is(e.Err, context.Canceled) {
		return false
	}
	return e.Status == http.StatusTooManyRequests || e.Status >= 500 || e.Status == 408 || e.Status == 0
}

type Client struct {
	cfg     config.AgentConfig
	apiKey  string
	model   string
	baseURL string
	stream  bool
	http    *http.Client
	log     *slog.Logger

	reqCounter *metrics.CounterVec
	dur        *metrics.HistogramVec
}

func New(cfg config.AgentConfig, apiKey, model string, log *slog.Logger) *Client {
	if log == nil {
		log = slog.Default()
	}
	base := strings.TrimRight(cfg.BaseURL, "/")
	// Accept a base URL that already ends in /chat/completions.
	if strings.HasSuffix(base, "/chat/completions") {
		base = strings.TrimSuffix(base, "/chat/completions")
	}
	stream := true
	if cfg.Stream != nil {
		stream = *cfg.Stream
	}
	return &Client{
		cfg: cfg, apiKey: apiKey, model: model, baseURL: base, stream: stream, log: log,
		http: &http.Client{Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment, MaxIdleConns: 32, MaxIdleConnsPerHost: 8,
			IdleConnTimeout: 90 * time.Second, TLSHandshakeTimeout: 10 * time.Second,
			ResponseHeaderTimeout: 0, ForceAttemptHTTP2: true,
		}},
		reqCounter: metrics.CounterVecNamed("llm_requests_total", "model", "outcome"),
		dur:        metrics.HistogramNamed("llm_request_duration_seconds", "model", "outcome"),
	}
}

func (c *Client) Model() string { return c.model }

type requestBody struct {
	Model           string         `json:"model"`
	Messages        []Message      `json:"messages"`
	Tools           []Tool         `json:"tools,omitempty"`
	ToolChoice      any            `json:"tool_choice,omitempty"`
	MaxTokens       int            `json:"max_tokens"`
	Stream          bool           `json:"stream"`
	Temperature     *float64       `json:"temperature,omitempty"`
	ReasoningEffort string         `json:"reasoning_effort,omitempty"`
	StreamOptions   *streamOptions `json:"stream_options,omitempty"`
}

type streamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

// Chat performs one model call. interrupt is polled while streaming; if it
// returns true the request is cancelled and ErrInterrupted is returned. The
// caller may safely retry with a larger message list because no tool has run.
func (c *Client) Chat(ctx context.Context, req Request, sessionID string, interrupt func() bool) (Completion, error) {
	body := requestBody{
		Model: c.model, Messages: req.Messages, Tools: req.Tools, MaxTokens: c.cfg.MaxTokens,
		Stream: c.stream, Temperature: c.cfg.Temperature,
	}
	if len(req.Tools) > 0 {
		body.ToolChoice = "auto"
	}
	effort := strings.ToLower(strings.TrimSpace(c.cfg.ReasoningEffort))
	if effort == "off" || effort == "none" {
		effort = "none"
	}
	if effort != "" {
		body.ReasoningEffort = effort
	}
	if c.stream {
		body.StreamOptions = &streamOptions{IncludeUsage: true}
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return Completion{}, err
	}
	retries := c.cfg.RetryMax
	if retries < 0 {
		retries = 0
	}
	var lastErr error
	for attempt := 0; attempt <= retries; attempt++ {
		if ctx.Err() != nil {
			return Completion{}, ctx.Err()
		}
		start := time.Now()
		comp, err := c.do(ctx, payload, sessionID, interrupt)
		outcome := "ok"
		if err != nil {
			outcome = "error"
			if errors.Is(err, ErrInterrupted) {
				outcome = "interrupted"
			}
		}
		if comp.Usage.TotalTokens > 0 {
			metrics.Observe("llm_request_duration_seconds", []string{"model", "outcome"}, []string{c.model, outcome}, time.Since(start).Seconds())
		}
		c.reqCounter.Inc(c.model, outcome)
		if err == nil {
			return comp, nil
		}
		lastErr = err
		if errors.Is(err, ErrInterrupted) || ctx.Err() != nil {
			return Completion{}, err
		}
		var ae *APIError
		if errors.As(err, &ae) {
			if !ae.Retryable() {
				return Completion{}, err
			}
			wait := ae.RetryAfter
			if wait <= 0 {
				wait = time.Duration(400*(1<<attempt))*time.Millisecond + time.Duration(rand.IntN(250))*time.Millisecond
			}
			if wait > 15*time.Second {
				wait = 15 * time.Second
			}
			if attempt < retries {
				if err := sleepCtx(ctx, wait); err != nil {
					return Completion{}, err
				}
				continue
			}
		} else if attempt < retries {
			wait := time.Duration(400*(1<<attempt))*time.Millisecond + time.Duration(rand.IntN(200))*time.Millisecond
			if err := sleepCtx(ctx, wait); err != nil {
				return Completion{}, err
			}
			continue
		}
		return Completion{}, err
	}
	return Completion{}, lastErr
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (c *Client) do(parent context.Context, payload []byte, sessionID string, interrupt func() bool) (Completion, error) {
	ctx, cancel := context.WithTimeout(parent, time.Duration(c.cfg.RequestTimeoutMs)*time.Millisecond)
	defer cancel()
	// Child context allows interruption without losing the parent's deadline.
	reqCtx, cancelReq := context.WithCancel(ctx)
	defer cancelReq()
	if interrupt != nil && c.stream {
		go func() {
			t := time.NewTicker(60 * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-reqCtx.Done():
					return
				case <-t.C:
					if interrupt() {
						cancelReq()
						return
					}
				}
			}
		}()
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return Completion{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream, application/json")
	if c.cfg.UserAgent != "" {
		req.Header.Set("User-Agent", c.cfg.UserAgent)
	} else {
		req.Header.Set("User-Agent", "lilith-bot/1.0")
	}
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	if c.cfg.SessionHeader != "" && sessionID != "" {
		req.Header.Set(c.cfg.SessionHeader, sessionID)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if reqCtx.Err() == context.Canceled && parent.Err() == nil {
			return Completion{}, ErrInterrupted
		}
		return Completion{}, &APIError{Status: 0, Err: err}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
		ae := &APIError{Status: resp.StatusCode, Body: strings.TrimSpace(string(body))}
		var errResp struct {
			Error struct {
				Type    string `json:"type"`
				Code    any    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
			Code    any    `json:"code"`
			Message string `json:"message"`
		}
		if json.Unmarshal(body, &errResp) == nil {
			if errResp.Error.Message != "" {
				ae.Body = errResp.Error.Message
			} else if errResp.Message != "" {
				ae.Body = errResp.Message
			}
			if errResp.Error.Code != nil {
				ae.Code = fmt.Sprint(errResp.Error.Code)
			} else if errResp.Code != nil {
				ae.Code = fmt.Sprint(errResp.Code)
			} else if errResp.Error.Type != "" {
				ae.Code = errResp.Error.Type
			}
		}
		if ra := resp.Header.Get("Retry-After"); ra != "" {
			if sec, err := strconv.Atoi(ra); err == nil {
				ae.RetryAfter = time.Duration(sec) * time.Second
			}
		}
		return Completion{}, ae
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if c.stream && strings.HasPrefix(ct, "text/event-stream") {
		return c.readStream(resp.Body, parent, interrupt)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32*1024*1024))
	if err != nil {
		return Completion{}, &APIError{Status: 0, Err: err}
	}
	if c.stream && !strings.HasPrefix(ct, "application/json") {
		// Some proxies forget the event-stream content type; handle data: lines if present.
		if bytes.HasPrefix(bytes.TrimSpace(body), []byte("data:")) {
			return c.readStream(bytes.NewReader(body), parent, interrupt)
		}
	}
	return parseCompletion(body)
}

type wireResponse struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content          string     `json:"content"`
			ReasoningContent string     `json:"reasoning_content"`
			ToolCalls        []ToolCall `json:"tool_calls"`
		} `json:"message"`
	} `json:"choices"`
	Usage Usage `json:"usage"`
}

func parseCompletion(body []byte) (Completion, error) {
	var w wireResponse
	if err := json.Unmarshal(body, &w); err != nil {
		return Completion{}, &APIError{Status: 200, Err: fmt.Errorf("decode completion: %w", err)}
	}
	if len(w.Choices) == 0 {
		return Completion{}, &APIError{Status: 200, Code: "empty_choices", Body: string(body[:min(len(body), 300)])}
	}
	ch := w.Choices[0]
	return Completion{Content: ch.Message.Content, Reasoning: ch.Message.ReasoningContent, ToolCalls: ch.Message.ToolCalls, FinishReason: ch.FinishReason, Usage: w.Usage}, nil
}

type wireChunk struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Delta        struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
			ToolCalls        []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Type     string `json:"type"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
	} `json:"choices"`
	Usage *Usage `json:"usage"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
}

func (c *Client) readStream(r io.Reader, parent context.Context, interrupt func() bool) (Completion, error) {
	out := Completion{}
	type partial struct {
		id, typ, name string
		args          strings.Builder
	}
	parts := map[int]*partial{}
	maxIdx := -1
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	done := false
	for sc.Scan() {
		if interrupt != nil && interrupt() {
			return Completion{}, ErrInterrupted
		}
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		if strings.HasPrefix(line, "event:") {
			continue
		}
		data := strings.TrimPrefix(line, "data:")
		data = strings.TrimSpace(data)
		if data == "" {
			continue
		}
		if data == "[DONE]" {
			done = true
			break
		}
		var w wireChunk
		if err := json.Unmarshal([]byte(data), &w); err != nil {
			// Ignore keep-alives but surface malformed JSON if it looks like an error.
			c.log.Debug("llm stream ignored malformed chunk", "len", len(data))
			continue
		}
		if w.Error != nil {
			return Completion{}, &APIError{Status: 200, Code: w.Error.Type, Body: w.Error.Message}
		}
		if w.Usage != nil {
			out.Usage = *w.Usage
		}
		if len(w.Choices) == 0 {
			continue
		}
		ch := w.Choices[0]
		if ch.FinishReason != "" {
			out.FinishReason = ch.FinishReason
		}
		out.Content += ch.Delta.Content
		out.Reasoning += ch.Delta.ReasoningContent
		for _, tc := range ch.Delta.ToolCalls {
			p := parts[tc.Index]
			if p == nil {
				p = &partial{}
				parts[tc.Index] = p
			}
			if tc.ID != "" {
				p.id = tc.ID
			}
			if tc.Type != "" {
				p.typ = tc.Type
			}
			if tc.Function.Name != "" {
				p.name = tc.Function.Name
			}
			p.args.WriteString(tc.Function.Arguments)
			if tc.Index > maxIdx {
				maxIdx = tc.Index
			}
		}
	}
	if err := sc.Err(); err != nil {
		if parent.Err() == nil && interrupt != nil && interrupt() {
			return Completion{}, ErrInterrupted
		}
		return Completion{}, &APIError{Status: 0, Err: err}
	}
	if !done && out.FinishReason == "" && out.Content == "" && len(parts) == 0 {
		return Completion{}, &APIError{Status: 200, Code: "stream_incomplete", Body: "stream ended before any content"}
	}
	if done && out.FinishReason == "" && out.Content == "" && out.Reasoning == "" && len(parts) == 0 {
		return Completion{}, &APIError{Status: 200, Code: "stream_empty", Body: "stream finished without content, reasoning or tool calls"}
	}
	for i := 0; i <= maxIdx; i++ {
		p := parts[i]
		if p == nil {
			continue
		}
		typ := p.typ
		if typ == "" {
			typ = "function"
		}
		out.ToolCalls = append(out.ToolCalls, ToolCall{ID: p.id, Type: typ, Function: FunctionCall{Name: p.name, Arguments: p.args.String()}})
	}
	return out, nil
}

// KeyLESS: avoid accidentally rendering the API key in debug logs.
func (c *Client) String() string {
	return fmt.Sprintf("llm.Client{model:%s base:%s}", c.model, c.baseURL)
}
