// Package agent runs one conversation turn: build persona+history context,
// call the LLM, execute tools, accept mid-turn steering messages and deliver
// the final answer without duplicating tool-sent content.
package agent

import (
	"context"
	"crypto/sha1"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"lilith-bot/internal/config"
	"lilith-bot/internal/llm"
	"lilith-bot/internal/memory"
	"lilith-bot/internal/metrics"
	"lilith-bot/internal/model"
	"lilith-bot/internal/outbound"
	"lilith-bot/internal/store"
	"lilith-bot/internal/tools"
)

//go:embed prompts/system.md
var systemGuide string

// Toolbox is the per-bot tool surface (built-ins + hot-loaded MCP plugins).
type Toolbox interface {
	Specs(botID string) []tools.Spec
	Execute(ctx context.Context, botID string, env *tools.Env, name string, args json.RawMessage) (tools.Result, error)
}

// StyleGuard is optional post-processing of final text (lint/rewrite).
type StyleGuard interface {
	Rewrite(ctx context.Context, text string) (out string, changed bool, err error)
}

type Runner struct {
	DefaultClient *llm.Client
	Clients       map[string]*llm.Client
	Store         *store.Store
	Sender        *outbound.Sender
	Toolbox       Toolbox
	Persona       *PersonaLoader
	PersonaFor    map[string]string
	Agent         config.AgentConfig
	History       config.HistoryConfig
	Log           *slog.Logger
	Style         StyleGuard
	Memory        *memory.Service
	MemoryUpdater *memory.Updater

	memMu    sync.Mutex
	memTicks map[string]int

	turns   *metrics.CounterVec
	steps   *metrics.CounterVec
	dur     *metrics.HistogramVec
	toolDur *metrics.HistogramVec
}

func NewRunner(defaultClient *llm.Client, st *store.Store, sender *outbound.Sender, toolbox Toolbox,
	persona *PersonaLoader, personaFor map[string]string, acfg config.AgentConfig, hcfg config.HistoryConfig, log *slog.Logger) *Runner {
	if log == nil {
		log = slog.Default()
	}
	return &Runner{DefaultClient: defaultClient, Clients: map[string]*llm.Client{}, Store: st, Sender: sender,
		Toolbox: toolbox, Persona: persona, PersonaFor: personaFor, Agent: acfg, History: hcfg, Log: log,
		turns:    metrics.CounterVecNamed("agent_turns_total", "bot", "outcome"),
		steps:    metrics.CounterVecNamed("agent_steps_total", "bot"),
		dur:      metrics.HistogramNamed("agent_turn_duration_seconds", "bot"),
		toolDur:  metrics.HistogramNamed("agent_tool_duration_seconds", "tool"),
		memTicks: map[string]int{},
	}
}

func (r *Runner) clientFor(botID string) *llm.Client {
	if c := r.Clients[botID]; c != nil {
		return c
	}
	return r.DefaultClient
}

func (r *Runner) personaFor(botID string) string {
	if n := r.PersonaFor[botID]; n != "" {
		return n
	}
	return "lilith-persona"
}

// SessionID returns a stable id for the provider's session-routing header.
func SessionID(conv model.Conversation) string {
	h := sha1.Sum([]byte("lilith-bot|" + conv.Key()))
	return "lilith-" + hex.EncodeToString(h[:])[:24]
}

// Turn is one scheduled agent invocation. Current holds the initial batch
// (already persisted to history). Steer/HasPending expose new messages that
// arrive while this turn is running.
type Turn struct {
	BotID      string
	Conv       model.Conversation
	Ambient    bool
	Current    []*model.Inbound
	UserText   string // synthetic prompt (e.g. #resume backlog)
	TriggerKey string
	TurnKey    string
	MsgID      string
	Steer      func() []*model.Inbound
	HasPending func() bool
}

type Result struct {
	FinalSent  bool
	Steps      int
	Interrupts int
	ToolCalls  int
	Usage      llm.Usage
	Final      string
	Summary    outbound.Summary
}

var ErrEmptyTurn = errors.New("empty turn")

// Run executes a full turn within one deadline.
func (r *Runner) Run(parent context.Context, t *Turn) (Result, error) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(parent, time.Duration(r.Agent.TimeoutMs)*time.Millisecond)
	defer cancel()
	res := Result{}
	defer func() {
		if r.MemoryUpdater != nil && r.Memory != nil && res.Steps > 0 {
			r.enqueueMemoryUpdate(t)
		}
	}()
	client := r.clientFor(t.BotID)
	if client == nil {
		return res, errors.New("no llm client configured")
	}
	personaName := r.personaFor(t.BotID)
	persona, err := r.Persona.Load(personaName)
	if err != nil {
		r.turns.Inc(t.BotID, "error")
		return res, err
	}
	system := persona + "\n\n" + strings.TrimSpace(systemGuide)

	// Derive trigger/turn ids. Current messages are in history and must be
	// skipped when rebuilding prior context.
	skip := make(map[string]bool)
	for _, m := range t.Current {
		if m != nil && m.DedupKey != "" {
			skip[m.DedupKey] = true
		}
	}
	triggerKey := t.TriggerKey
	msgID := t.MsgID
	var currentPtr *model.Inbound
	if len(t.Current) > 0 {
		last := t.Current[len(t.Current)-1]
		currentPtr = last
		if triggerKey == "" {
			triggerKey = last.DedupKey
		}
		if msgID == "" {
			msgID = last.MessageID
		}
	}
	turnKey := t.TurnKey
	if turnKey == "" {
		turnKey = t.Conv.Key() + "|batch:" + triggerKey
		if triggerKey == "" {
			turnKey = t.Conv.Key() + "|turn:" + start.UTC().Format("20060102T150405")
		}
	}

	// Prior history.
	hist, err := r.Store.RecentHistory(ctx, t.Conv.Key(), r.History.MaxMessages)
	if err != nil {
		r.turns.Inc(t.BotID, "error")
		return res, err
	}
	var prior []model.HistoryRecord
	for _, h := range hist {
		if skip[h.MsgKey] {
			continue
		}
		if h.Role != "user" && h.Role != "assistant" {
			continue
		}
		prior = append(prior, h)
	}
	// Newest-first budget in characters.
	budget := r.History.InjectMaxChars
	var keptRev []model.HistoryRecord
	used := 0
	omitted := 0
	for i := len(prior) - 1; i >= 0; i-- {
		rec := prior[i]
		line := historyLine(rec, t.Conv.Kind)
		n := len([]rune(line)) + 8
		if used+n > budget && used > 0 {
			omitted = i + 1
			break
		}
		used += n
		keptRev = append(keptRev, rec)
	}
	msgs := make([]llm.Message, 0, len(keptRev)+8)
	msgs = append(msgs, llm.TextMessage("system", system))
	if r.Memory != nil {
		refs := userRefsFromInbound(t.Current)
		if memCtx, err := r.Memory.RenderContext(ctx, t.Conv.Key(), refs, 0); err == nil && memCtx != "" {
			msgs = append(msgs, llm.TextMessage("system", memCtx))
		} else if err != nil {
			r.Log.Warn("agent.memory.render_failed", "bot", t.BotID, "conv", t.Conv.Key(), "err", err)
		}
	}
	if omitted > 0 {
		msgs = append(msgs, llm.TextMessage("system", fmt.Sprintf("（更早的 %d 条对话没有放进本轮上下文；需要时用 qq_search_history 回查。）", omitted)))
	}
	for i := len(keptRev) - 1; i >= 0; i-- {
		rec := keptRev[i]
		role := "user"
		if rec.Role == "assistant" {
			role = "assistant"
		}
		msgs = append(msgs, llm.TextMessage(role, historyLine(rec, t.Conv.Kind)))
	}
	// Current batch (or synthetic user prompt).
	if len(t.Current) > 0 {
		content, ok := r.currentUserMessage(t.Current, t.Ambient)
		if ok {
			msgs = append(msgs, llm.Message{Role: "user", Content: content})
		}
	} else if strings.TrimSpace(t.UserText) != "" {
		msgs = append(msgs, llm.TextMessage("user", t.UserText))
	} else {
		r.turns.Inc(t.BotID, "error")
		return res, ErrEmptyTurn
	}

	specs := r.Toolbox.Specs(t.BotID)
	toolDefs := make([]llm.Tool, 0, len(specs))
	for _, s := range specs {
		params := s.Parameters
		if len(params) == 0 {
			params = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		toolDefs = append(toolDefs, llm.Tool{Type: "function", Function: llm.ToolFunction{Name: s.Name, Description: s.Description, Parameters: params}})
	}

	// Drain steered messages (does not increment step count).
	drainSteer := func() bool {
		if t.Steer == nil {
			return false
		}
		add := t.Steer()
		if len(add) == 0 {
			return false
		}
		if content, ok := r.currentUserMessage(add, false); ok {
			if r.Memory != nil {
				if extra, err := r.Memory.RenderUserCards(ctx, t.Conv.Key(), userRefsFromInbound(add), 800); err == nil && extra != "" {
					content = prependText(content, extra)
				}
			}
			content = prependText(content, "【回合进行中插入的新消息（按时间顺序）】请把它们当作正在进行的对话中刚听到的补充，已回复过的部分不要重复。")
			msgs = append(msgs, llm.Message{Role: "user", Content: content})
		}
		for _, m := range add {
			if m == nil {
				continue
			}
			if m.MessageID != "" {
				msgID = m.MessageID
			}
			if m.DedupKey != "" {
				triggerKey = m.DedupKey
			}
			currentPtr = m
		}
		r.Log.Info("agent.steer.inserted", "bot", t.BotID, "conv", t.Conv.Key(), "count", len(add), "msg_id", msgID)
		return true
	}

	maxSteps := r.Agent.MaxSteps
	if maxSteps <= 0 {
		maxSteps = 8
	}
	maxInterrupts := r.Agent.MaxSteerRestarts
	if maxInterrupts < 0 {
		maxInterrupts = 0
	}
	ended := false
	toolSentAny := false
	final := ""
	step := 0

	for step < maxSteps && !ended {
		drainSteer()
		// If we are interrupted during the next stream, retry with the
		// inserted messages. Once the restart budget is spent, finish the
		// current stream and take pending messages at the next step.
		interrupt := func() bool {
			return t.HasPending != nil && t.HasPending() && res.Interrupts < maxInterrupts
		}
		comp, err := client.Chat(ctx, llm.Request{Messages: msgs, Tools: toolDefs}, SessionID(t.Conv), interrupt)
		res.Steps++
		if err != nil {
			if errors.Is(err, llm.ErrInterrupted) && ctx.Err() == nil {
				res.Interrupts++
				r.Log.Info("agent.steer.interrupt", "bot", t.BotID, "conv", t.Conv.Key(), "interrupts", res.Interrupts)
				continue
			}
			r.turns.Inc(t.BotID, "error")
			r.dur.Observe(time.Since(start).Seconds(), t.BotID)
			return res, err
		}
		res.Usage.PromptTokens += comp.Usage.PromptTokens
		res.Usage.CompletionTokens += comp.Usage.CompletionTokens
		res.Usage.TotalTokens += comp.Usage.TotalTokens
		res.Usage.CacheHitTokens += comp.Usage.CacheHitTokens
		res.Usage.CacheMissTokens += comp.Usage.CacheMissTokens
		r.steps.Inc(t.BotID)

		if len(comp.ToolCalls) == 0 {
			final = strings.TrimSpace(comp.Content)
			break
		}
		// Preserve reasoning_content within the same tool-call turn (required
		// by DeepSeek thinking/tool calls) but never persist or deliver it.
		msgs = append(msgs, llm.Message{Role: "assistant", Content: comp.Content, ToolCalls: comp.ToolCalls, ReasoningContent: comp.Reasoning})
		var toolImages []string
		for i, tc := range comp.ToolCalls {
			res.ToolCalls++
			if tc.ID == "" {
				tc.ID = fmt.Sprintf("call_%d_%d", res.Steps, i)
			}
			args := json.RawMessage(strings.TrimSpace(tc.Function.Arguments))
			if len(args) == 0 {
				args = json.RawMessage(`{}`)
			}
			env := &tools.Env{BotID: t.BotID, Conv: t.Conv, Trigger: currentPtr, TurnKey: turnKey, TriggerKey: triggerKey,
				MsgID: msgID, Sender: r.Sender, Store: r.Store, Memory: r.Memory}
			t0 := time.Now()
			out, err := r.Toolbox.Execute(ctx, t.BotID, env, tc.Function.Name, args)
			toolName := tc.Function.Name
			r.toolDur.Observe(time.Since(t0).Seconds(), toolName)
			text := out.Text
			if err != nil {
				r.Log.Warn("agent.tool.error", "bot", t.BotID, "conv", t.Conv.Key(), "tool", toolName, "err", err)
				text = "工具执行失败：" + err.Error()
				if text == "" {
					text = "工具执行失败"
				}
			} else {
				r.Log.Debug("agent.tool.done", "bot", t.BotID, "conv", t.Conv.Key(), "tool", toolName, "ms", time.Since(t0).Milliseconds())
			}
			if out.Sent {
				toolSentAny = true
			}
			if len(out.Images) > 0 {
				toolImages = append(toolImages, out.Images...)
			}
			if strings.TrimSpace(text) == "" {
				text = "（完成）"
			}
			if len(text) > r.Agent.MaxToolResultChars && r.Agent.MaxToolResultChars > 0 {
				rr := []rune(text)
				text = string(rr[:r.Agent.MaxToolResultChars]) + "\n…[tool result truncated]"
			}
			msgs = append(msgs, llm.Message{Role: "tool", ToolCallID: tc.ID, Content: text})
			if out.EndTurn {
				ended = true
				final = ""
				break
			}
		}
		if ended {
			break
		}
		if len(toolImages) > 0 {
			if msg, ok := r.imageMessage(toolImages, "（这是工具返回的图片，请查看。）"); ok {
				msgs = append(msgs, msg)
			}
		}
		step++
	}
	if !ended && step >= maxSteps && final == "" {
		r.Log.Warn("agent.max_steps", "bot", t.BotID, "conv", t.Conv.Key(), "steps", res.Steps)
	}

	// Quality retry for obviously garbled final text.
	if !ended && final != "" && IsGarbled(final) && r.Agent.QualityRetry > 0 {
		retryMsgs := append(append([]llm.Message{}, msgs...), llm.TextMessage("assistant", final),
			llm.TextMessage("user", "刚才那段输出像是乱码。请用中文重新简短回答一次，不要解释刚才发生了什么。"))
		if comp, err := client.Chat(ctx, llm.Request{Messages: retryMsgs}, SessionID(t.Conv), nil); err == nil {
			if retry := strings.TrimSpace(comp.Content); retry != "" && !IsGarbled(retry) {
				final = retry
			}
			res.Usage.TotalTokens += comp.Usage.TotalTokens
		}
	}

	// Ambient turns speak only through tools; a plain final text is silence.
	if t.Ambient {
		res.Final = ""
		res.FinalSent = toolSentAny
		r.turns.Inc(t.BotID, "ok")
		r.dur.Observe(time.Since(start).Seconds(), t.BotID)
		return res, nil
	}

	if ended {
		res.Final = ""
		res.FinalSent = true
		r.turns.Inc(t.BotID, "ok")
		r.dur.Observe(time.Since(start).Seconds(), t.BotID)
		return res, nil
	}

	if final == "" {
		// Some providers put the answer in content alongside the final=true
		// tool call; that path is handled by ended. Empty here means silence.
		if !toolSentAny && r.Agent.FallbackReply != "" {
			final = r.Agent.FallbackReply
		} else {
			res.FinalSent = toolSentAny
			r.turns.Inc(t.BotID, "ok")
			r.dur.Observe(time.Since(start).Seconds(), t.BotID)
			return res, nil
		}
	}
	if IsMetaAck(final) && toolSentAny {
		res.FinalSent = true
		r.turns.Inc(t.BotID, "ok")
		r.dur.Observe(time.Since(start).Seconds(), t.BotID)
		return res, nil
	}
	if sent, err := r.Store.SentTextsForTrigger(ctx, triggerKey); err == nil && RepeatsSent(final, sent) {
		r.Log.Info("agent.final.suppressed_duplicate", "bot", t.BotID, "conv", t.Conv.Key())
		res.FinalSent = true
		r.turns.Inc(t.BotID, "ok")
		r.dur.Observe(time.Since(start).Seconds(), t.BotID)
		return res, nil
	}
	if r.Style != nil {
		if outText, changed, err := r.Style.Rewrite(ctx, final); err == nil && changed && strings.TrimSpace(outText) != "" {
			r.Log.Info("agent.final.style_rewritten", "bot", t.BotID, "conv", t.Conv.Key())
			final = strings.TrimSpace(outText)
		} else if err != nil {
			r.Log.Warn("agent.final.style_error", "bot", t.BotID, "err", err)
		}
	}
	res.Final = final
	sum, err := r.Sender.Send(ctx, t.Conv, outbound.Payload{TurnKey: turnKey, TriggerKey: triggerKey, MsgID: msgID, Final: true, Text: final})
	res.Summary = sum
	if err != nil {
		r.turns.Inc(t.BotID, "error")
		r.dur.Observe(time.Since(start).Seconds(), t.BotID)
		return res, err
	}
	res.FinalSent = true
	r.turns.Inc(t.BotID, "ok")
	r.dur.Observe(time.Since(start).Seconds(), t.BotID)
	return res, nil
}

// historyLine renders one persisted message for the model context.
func historyLine(rec model.HistoryRecord, kind model.ChatKind) string {
	content := rec.Content
	if len(rec.Meta) > 0 {
		var meta struct {
			Images []struct {
				Ref string `json:"ref"`
			} `json:"images"`
			ImageRef string `json:"imageRef"`
		}
		if json.Unmarshal(rec.Meta, &meta) == nil {
			for _, im := range meta.Images {
				if im.Ref != "" {
					content += "\n[图片：" + im.Ref + "]"
				}
			}
			if meta.ImageRef != "" && len(meta.Images) == 0 {
				content += "\n[图片：" + meta.ImageRef + "]"
			}
		}
	}
	if rec.Role == "assistant" {
		return content
	}
	sender := rec.Sender
	if sender == "" {
		sender = rec.SenderID
	}
	if kind == model.KindGroup || kind == model.KindGuildChannel {
		if sender != "" && sender != "bot" {
			return "[" + sender + "] " + content
		}
	}
	return content
}

const (
	imageNote = "（图片按顺序附在下面）"
)

// currentUserMessage builds the user message for a batch of inbound messages,
// including vision parts. It returns ok=false when there is nothing to send.
func (r *Runner) currentUserMessage(batch []*model.Inbound, ambient bool) (any, bool) {
	var b strings.Builder
	if ambient {
		b.WriteString("【当前会话】这是一条没有被 @ 的消息。你可以判断是否自然接话；只有调用发送工具才会真的出站。\n")
	} else if len(batch) > 1 {
		b.WriteString("【上一回合尚未结束时到达的新消息，按时间顺序】\n")
	}
	first := batch[0]
	var imgs []model.LocalImage
	hasAny := false
	for _, m := range batch {
		if m == nil {
			continue
		}
		hasAny = true
		text := strings.TrimSpace(m.Content)
		if text == "" && len(m.Attachments) > 0 {
			nImg, nVoice := 0, 0
			for _, a := range m.Attachments {
				if a.IsImage() {
					nImg++
				}
				if strings.EqualFold(a.ContentType, "voice") || a.VoiceWAVURL != "" {
					nVoice++
				}
			}
			parts := []string{}
			if nImg > 0 {
				parts = append(parts, fmt.Sprintf("[图片×%d]", nImg))
			}
			if nVoice > 0 {
				parts = append(parts, "[语音]")
			}
			text = strings.Join(parts, " ")
		}
		if text == "" {
			text = "（空消息）"
		}
		sender := m.DisplaySender()
		switch first.Kind {
		case model.KindGroup, model.KindGuildChannel:
			if len(batch) == 1 {
				if m.AuthorID != "" {
					fmt.Fprintf(&b, "%s（user_id=%s）：%s", sender, m.AuthorID, text)
				} else {
					fmt.Fprintf(&b, "%s：%s", sender, text)
				}
			} else {
				if m.AuthorID != "" {
					fmt.Fprintf(&b, "- %s（user_id=%s）：%s\n", sender, m.AuthorID, text)
				} else {
					fmt.Fprintf(&b, "- %s：%s\n", sender, text)
				}
			}
		default:
			if len(batch) == 1 {
				if m.AuthorID != "" {
					fmt.Fprintf(&b, "（user_id=%s）%s", m.AuthorID, text)
				} else {
					b.WriteString(text)
				}
			} else {
				if m.AuthorID != "" {
					fmt.Fprintf(&b, "- （user_id=%s）%s\n", m.AuthorID, text)
				} else {
					fmt.Fprintf(&b, "- %s\n", text)
				}
			}
		}
		if len(batch) > 1 && !strings.HasSuffix(b.String(), "\n") {
			b.WriteString("\n")
		}
		imgs = append(imgs, m.LocalImages...)
	}
	if !hasAny {
		return nil, false
	}
	text := strings.TrimSpace(b.String())
	parts := []llm.ContentPart{{Type: "text", Text: text}}
	maxImgs, maxBytes := 0, 0
	if r.Agent.InjectVision != nil && *r.Agent.InjectVision {
		maxImgs, maxBytes = r.Agent.MaxVisionImages, r.Agent.MaxVisionBytes
	}
	// Image base64 expansion is ~4/3; keep raw byte budget below maxBytes.
	usedRaw := 0
	for _, im := range imgs {
		if maxImgs <= 0 {
			break
		}
		data, err := os.ReadFile(im.Path)
		if err != nil || len(data) == 0 || int64(len(data)) > int64(maxBytes) || usedRaw+len(data) > maxBytes {
			continue
		}
		mime := im.ContentType
		if mime == "" || !strings.HasPrefix(strings.ToLower(mime), "image/") {
			mime = sniffImageMime(data)
		}
		if mime == "" {
			continue
		}
		usedRaw += len(data)
		maxImgs--
		parts = append(parts, llm.ContentPart{Type: "image_url", ImageURL: &llm.ImageURL{URL: "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)}})
	}
	if len(parts) == 1 {
		return text, true
	}
	return parts, true
}

func (r *Runner) imageMessage(paths []string, note string) (llm.Message, bool) {
	maxImgs, maxBytes := 0, 0
	if r.Agent.InjectVision != nil && *r.Agent.InjectVision {
		maxImgs, maxBytes = r.Agent.MaxVisionImages, r.Agent.MaxVisionBytes
	}
	if maxImgs <= 0 {
		return llm.Message{}, false
	}
	parts := []llm.ContentPart{{Type: "text", Text: note}}
	used := 0
	for _, p := range paths {
		if maxImgs <= 0 {
			break
		}
		data, err := os.ReadFile(p)
		if err != nil || len(data) == 0 || used+len(data) > maxBytes {
			continue
		}
		mime := sniffImageMime(data)
		if mime == "" {
			continue
		}
		used += len(data)
		maxImgs--
		parts = append(parts, llm.ContentPart{Type: "image_url", ImageURL: &llm.ImageURL{URL: "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)}})
	}
	if len(parts) == 1 {
		return llm.Message{}, false
	}
	return llm.Message{Role: "user", Content: parts}, true
}

func sniffImageMime(data []byte) string {
	switch {
	case len(data) >= 8 && string(data[:8]) == "\x89PNG\r\n\x1a\n":
		return "image/png"
	case len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff:
		return "image/jpeg"
	case len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a"):
		return "image/gif"
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "image/webp"
	case len(data) >= 2 && string(data[:2]) == "BM":
		return "image/bmp"
	}
	return ""
}

func userRefsFromInbound(msgs []*model.Inbound) []memory.UserRef {
	seen := map[string]bool{}
	var refs []memory.UserRef
	for _, m := range msgs {
		if m == nil || m.AuthorID == "" || seen[m.AuthorID] {
			continue
		}
		seen[m.AuthorID] = true
		refs = append(refs, memory.UserRef{ID: m.AuthorID, Name: m.DisplaySender()})
	}
	return refs
}

func prependText(content any, extra string) any {
	switch v := content.(type) {
	case string:
		return extra + "\n\n" + v
	case []llm.ContentPart:
		out := append([]llm.ContentPart(nil), v...)
		if len(out) > 0 && out[0].Type == "text" {
			out[0].Text = extra + "\n\n" + out[0].Text
			return out
		}
		return append([]llm.ContentPart{{Type: "text", Text: extra}}, out...)
	default:
		return content
	}
}

// enqueueMemoryUpdate hands a bounded recent transcript to the async memory
// updater every N turns. It never blocks or fails the user-facing turn.
func (r *Runner) enqueueMemoryUpdate(t *Turn) {
	if r.MemoryUpdater == nil || r.Memory == nil {
		return
	}
	cfg := r.Memory.Config()
	key := t.Conv.Key()
	r.memMu.Lock()
	r.memTicks[key]++
	tick := r.memTicks[key]
	r.memMu.Unlock()
	n := cfg.UpdateEveryTurns
	if n <= 0 {
		n = 1
	}
	if tick%n != 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	limit := cfg.UpdateRecentMessages
	if limit <= 0 {
		limit = 24
	}
	recent, err := r.Store.RecentHistory(ctx, key, limit)
	if err != nil {
		r.Log.Warn("agent.memory.read_failed", "conv", key, "err", err)
		return
	}
	var b strings.Builder
	refs := map[string]bool{}
	var users []memory.UserRef
	var srcIDs []string
	userMsgs := 0
	for _, rec := range recent {
		if rec.Role != "user" && rec.Role != "assistant" {
			continue
		}
		name := rec.Sender
		if name == "" {
			name = rec.SenderID
		}
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\n", rec.Role, rec.SenderID, name, strings.ReplaceAll(rec.Content, "\n", " "))
		srcIDs = append(srcIDs, rec.MsgKey)
		if rec.Role == "user" && rec.SenderID != "" && !refs[rec.SenderID] {
			refs[rec.SenderID] = true
			users = append(users, memory.UserRef{ID: rec.SenderID, Name: name})
			userMsgs++
		}
	}
	if userMsgs == 0 || utf8.RuneCountInString(b.String()) < 40 {
		return
	}
	// Cap users to the 12 most recently seen.
	if len(users) > 12 {
		users = users[len(users)-12:]
	}
	r.MemoryUpdater.Enqueue(memory.UpdateJob{ConvKey: key, Transcript: b.String(), AllowedUsers: users, SourceMsgIDs: srcIDs})
}
