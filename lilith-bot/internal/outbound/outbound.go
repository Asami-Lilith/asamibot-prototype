// Package outbound turns high-level sends into idempotent QQ deliveries.
// It owns passive msg_seq allocation, outbox claims, chunking, markdown
// fallback, retry semantics and outbound history.
package outbound

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"lilith-bot/internal/config"
	"lilith-bot/internal/metrics"
	"lilith-bot/internal/model"
	"lilith-bot/internal/qq"
	"lilith-bot/internal/store"
)

type Sender struct {
	api     *qq.API
	st      *store.Store
	cfg     config.OutboundConfig
	md      config.MarkdownConfig
	log     *slog.Logger
	retries int
	sent    *metrics.CounterVec
	dur     *metrics.HistogramVec
}

func New(api *qq.API, st *store.Store, cfg config.OutboundConfig, md config.MarkdownConfig, log *slog.Logger) *Sender {
	if log == nil {
		log = slog.Default()
	}
	return &Sender{api: api, st: st, cfg: cfg, md: md, log: log, retries: 3,
		sent: metrics.CounterVecNamed("qq_messages_total", "kind", "outcome"),
		dur:  metrics.HistogramNamed("qq_send_duration_seconds", "kind"),
	}
}

// SetRetries is exposed for tests/embedders.
func (s *Sender) SetRetries(n int) {
	if n >= 0 {
		s.retries = n
	}
}

type Payload struct {
	TurnKey    string
	TriggerKey string
	MsgID      string
	Final      bool
	// PassiveOnly disables active-message fallback for this payload.
	PassiveOnly bool

	Text string
	// PlainText is the optional plain-text fallback used when Text is sent as
	// Markdown and QQ explicitly rejects Markdown formatting.
	PlainText string
	// ForceMarkdown/ForceText override auto-detection when true.
	ForceMarkdown bool
	ForceText     bool

	Card *qq.Card

	ImageData        []byte
	ImageName        string
	ImageContentType string
	ImageURL         string
	Caption          string

	VoiceData []byte
	VoiceName string

	// HistoryKind overrides the recorded kind (image/voice/card); text uses
	// "text"/"markdown".
	HistoryKind string
}

type Receipt struct {
	Kind      string
	Text      string
	Hash      string
	MsgID     string
	MsgSeq    int
	Duplicate bool
	Chunk     int
	Chunks    int
}

type Summary struct {
	Receipts   []Receipt
	Sent       int
	Duplicates int
	Tail       string
}

type element struct {
	text      string
	plain     string
	markdown  bool
	card      *qq.Card
	imageData []byte
	imageName string
	imageType string
	imageURL  string
	voiceData []byte
	voiceName string
	kind      string // text|markdown|image|voice|card|file
	history   string
	meta      map[string]any
}

func (s *Sender) Send(ctx context.Context, conv model.Conversation, p Payload) (Summary, error) {
	turnKey := p.TurnKey
	if turnKey == "" {
		turnKey = p.TriggerKey
	}
	if turnKey == "" {
		turnKey = conv.Key() + "|adhoc"
	}
	var sum Summary
	finalFor := func(last bool) bool { return p.Final && last }

	// Card.
	if p.Card != nil {
		if conv.Kind != model.KindGroup && conv.Kind != model.KindC2C {
			return sum, fmt.Errorf("card messages are only supported in group and C2C chats")
		}
		e := element{card: p.Card, kind: "card", history: "[卡片] " + p.Card.Content.Title, meta: map[string]any{"title": p.Card.Content.Title}}
		r, err := s.attempt(ctx, conv, p, turnKey, e, finalFor(true))
		if err != nil {
			return sum, err
		}
		sum.Receipts = append(sum.Receipts, r)
		countReceipt(&sum, r)
		return sum, nil
	}

	// Voice.
	if len(p.VoiceData) > 0 {
		name := p.VoiceName
		if name == "" {
			name = "voice.wav"
		}
		e := element{voiceData: p.VoiceData, voiceName: name, kind: "voice", history: "[语音] " + truncate(p.Text, 120), meta: map[string]any{}}
		r, err := s.attempt(ctx, conv, p, turnKey, e, finalFor(true))
		if err != nil {
			return sum, err
		}
		sum.Receipts = append(sum.Receipts, r)
		countReceipt(&sum, r)
		return sum, nil
	}

	// Image (+ optional caption).
	if len(p.ImageData) > 0 || p.ImageURL != "" {
		caption := p.Caption
		if caption == "" {
			caption = p.Text
		}
		if conv.Kind == model.KindGroup || conv.Kind == model.KindC2C {
			if len(p.ImageData) == 0 {
				// No bytes: send as a markdown/text link through the text path.
				if s.md.IsEnabled() && !p.ForceText {
					return s.sendText(ctx, conv, p, turnKey, caption, fmt.Sprintf("![图片](%s)", p.ImageURL), true, finalFor, "image", "")
				}
				return s.sendText(ctx, conv, p, turnKey, caption, p.ImageURL, false, finalFor, "image", "")
			}
			if strings.TrimSpace(caption) != "" {
				txtSum, err := s.sendText(ctx, conv, p, turnKey, caption, caption, s.chooseMarkdown(caption, p), func(bool) bool { return false }, "text", "")
				sum.Receipts = append(sum.Receipts, txtSum.Receipts...)
				sum.Sent += txtSum.Sent
				sum.Duplicates += txtSum.Duplicates
				if err != nil {
					return sum, err
				}
			}
			name := p.ImageName
			if name == "" {
				name = "image.png"
			}
			e := element{imageData: p.ImageData, imageName: name, imageType: p.ImageContentType, kind: "image", history: "[图片]", meta: map[string]any{"bytes": len(p.ImageData)}}
			r, err := s.attempt(ctx, conv, p, turnKey, e, finalFor(true))
			if err != nil {
				return sum, err
			}
			sum.Receipts = append(sum.Receipts, r)
			countReceipt(&sum, r)
			return sum, nil
		}
		// Guild channel / guild DM: one JSON/multipart message supports a
		// caption together with the image.
		e := element{text: caption, imageData: p.ImageData, imageName: p.ImageName, imageType: p.ImageContentType, imageURL: p.ImageURL, kind: "image", history: "[图片] " + caption, meta: map[string]any{"bytes": len(p.ImageData), "url": p.ImageURL}}
		r, err := s.attempt(ctx, conv, p, turnKey, e, finalFor(true))
		if err != nil {
			return sum, err
		}
		sum.Receipts = append(sum.Receipts, r)
		countReceipt(&sum, r)
		return sum, nil
	}

	// Plain text / markdown.
	md := s.chooseMarkdown(p.Text, p)
	return s.sendText(ctx, conv, p, turnKey, p.Text, p.Text, md, finalFor, p.HistoryKind, p.PlainText)
}

func countReceipt(sum *Summary, r Receipt) {
	if r.Duplicate {
		sum.Duplicates++
	} else {
		sum.Sent++
	}
}

func (s *Sender) chooseMarkdown(text string, p Payload) bool {
	if p.ForceText || !s.md.IsEnabled() {
		return false
	}
	if p.ForceMarkdown {
		return true
	}
	return ContainsMarkdown(text)
}

// ContainsMarkdown detects common Markdown constructs; plain chatter stays
// plain text (avoids losing punctuation on clients without markdown support).
func ContainsMarkdown(text string) bool {
	if strings.Contains(text, "```") || strings.Contains(text, "**") || strings.Contains(text, "__") ||
		strings.Contains(text, "![") || strings.Contains(text, "](http") {
		return true
	}
	if strings.Contains(text, "`") {
		return true
	}
	if strings.Contains(text, "\n# ") || strings.Contains(text, "\n## ") || strings.HasPrefix(text, "# ") || strings.HasPrefix(text, "## ") {
		return true
	}
	for _, line := range strings.Split(text, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") || strings.HasPrefix(t, "> ") || strings.HasPrefix(t, "1. ") {
			return true
		}
	}
	return false
}

func (s *Sender) sendText(ctx context.Context, conv model.Conversation, p Payload, turnKey, histText, body string, markdown bool, finalFor func(bool) bool, histKind, plainBody string) (Summary, error) {
	var sum Summary
	maxChars := s.cfg.TextChunkChars
	if markdown {
		maxChars = s.cfg.MarkdownChunkChars
	}
	maxChunks := s.cfg.MaxChunks
	chunks, tail := SplitText(body, maxChars, maxChunks)
	if len(chunks) == 0 {
		return sum, nil
	}
	pending := s.cfg.IsPendingContinue() && tail != ""
	if pending {
		suffix := "\n\n（内容较长，回复「继续」查看后续）"
		last := []rune(chunks[len(chunks)-1])
		// Move overflow from the last chunk into the tail so the suffix never
		// pushes the chunk past the platform limit.
		for len(last)+utf8.RuneCountInString(suffix) > maxChars {
			tail = string(last[len(last)-1]) + tail
			last = last[:len(last)-1]
		}
		chunks[len(chunks)-1] = string(last) + suffix
		_ = s.st.SetKV(ctx, pendingKey(conv), map[string]any{"text": tail, "at": time.Now().UnixMilli()})
		sum.Tail = tail
	} else if tail != "" {
		suffix := "\n\n（内容过长，已截断）"
		last := []rune(chunks[len(chunks)-1])
		for len(last)+utf8.RuneCountInString(suffix) > maxChars {
			last = last[:len(last)-1]
		}
		chunks[len(chunks)-1] = string(last) + suffix
		// No continuation is kept; tail is intentionally dropped.
	}
	for i, chunk := range chunks {
		isLast := i == len(chunks)-1
		e := element{text: chunk, markdown: markdown, kind: "text", history: chunk, meta: map[string]any{"chunk": i + 1, "chunks": len(chunks), "markdown": markdown}}
		if markdown && len(chunks) == 1 && plainBody != "" {
			e.plain = plainBody
		}
		if markdown {
			e.kind = "markdown"
		}
		if histKind != "" && histKind != "text" {
			e.history = histText
			e.kind = histKind
		}
		r, err := s.attempt(ctx, conv, p, turnKey, e, finalFor(isLast))
		if err != nil {
			return sum, err
		}
		r.Chunk, r.Chunks = i+1, len(chunks)
		sum.Receipts = append(sum.Receipts, r)
		countReceipt(&sum, r)
		if s.cfg.MinSendIntervalMs > 0 && !isLast {
			t := time.NewTimer(time.Duration(s.cfg.MinSendIntervalMs) * time.Millisecond)
			select {
			case <-ctx.Done():
				t.Stop()
				return sum, ctx.Err()
			case <-t.C:
			}
		}
	}
	return sum, nil
}

// SplitText splits by runes and guarantees every chunk is <= maxRunes. It
// prefers a newline near the end, otherwise hard-cuts. Returns at most
// maxChunks chunks and the remainder.
func SplitText(text string, maxRunes, maxChunks int) ([]string, string) {
	if maxRunes <= 0 {
		maxRunes = 2000
	}
	if maxChunks <= 0 {
		maxChunks = 5
	}
	r := []rune(strings.TrimSpace(text))
	if len(r) == 0 {
		return nil, ""
	}
	var chunks []string
	start := 0
	for len(chunks) < maxChunks && start < len(r) {
		if len(r)-start <= maxRunes {
			chunks = append(chunks, string(r[start:]))
			start = len(r)
			break
		}
		cut := start + maxRunes
		// Prefer the last newline in the back half.
		for i := cut - 1; i >= start+maxRunes/2; i-- {
			if r[i] == '\n' {
				cut = i + 1
				break
			}
		}
		chunk := string(r[start:cut])
		chunks = append(chunks, strings.TrimRight(chunk, "\n"))
		start = cut
	}
	if start >= len(r) {
		return chunks, ""
	}
	return chunks, strings.TrimLeft(string(r[start:]), "\n")
}

func hashParts(parts ...[]byte) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write(p)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func hashString(s string) string { return hashParts([]byte(s)) }

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func pendingKey(conv model.Conversation) string { return "pending_reply:" + conv.Key() }

// PeekPending returns the parked continuation without clearing it.
func (s *Sender) PeekPending(ctx context.Context, conv model.Conversation) (string, bool) {
	var v struct {
		Text string `json:"text"`
		At   int64  `json:"at"`
	}
	ok, err := s.st.GetKV(ctx, pendingKey(conv), &v)
	if err != nil || !ok || strings.TrimSpace(v.Text) == "" {
		return "", false
	}
	return v.Text, true
}

// ClearPending clears the parked continuation (call after a successful send).
func (s *Sender) ClearPending(ctx context.Context, conv model.Conversation) error {
	return s.st.DeleteKV(ctx, pendingKey(conv))
}

// TakePending returns and clears the parked continuation; prefer PeekPending +
// ClearPending when the send can fail.
func (s *Sender) TakePending(ctx context.Context, conv model.Conversation) (string, bool) {
	text, ok := s.PeekPending(ctx, conv)
	if ok {
		_ = s.ClearPending(ctx, conv)
	}
	return text, ok
}

// attempt sends one protocol element with durable outbox idempotency.
func (s *Sender) attempt(ctx context.Context, conv model.Conversation, p Payload, turnKey string, e element, final bool) (Receipt, error) {
	if p.PassiveOnly && p.MsgID == "" {
		return Receipt{}, &qq.APIError{HTTPStatus: 400, Message: "passive-only send requires msg_id"}
	}
	start := time.Now()
	hash := s.elementHash(conv, e)
	trigger := p.TriggerKey
	if trigger == "" {
		trigger = p.MsgID
	}
	var (
		msgID string
		seq   int
		// Only a new claim that has never entered an ambiguous send may
		// release its passive sequence.
		rollbackSafe   bool
		allocatedMsgID string
		allocatedSeq   int
	)
	existing, found, err := s.st.OutboxGet(ctx, turnKey, hash)
	if err != nil {
		return Receipt{}, err
	}
	if found {
		switch existing.Status {
		case "sent":
			s.recordHistory(ctx, conv, p, turnKey, hash, e, existing.MsgID, existing.MsgSeq, final, true)
			s.sent.Inc(string(conv.Kind), "duplicate")
			return Receipt{Kind: e.kind, Text: e.text, Hash: hash, MsgID: existing.MsgID, MsgSeq: existing.MsgSeq, Duplicate: true}, nil
		case "failed":
			if err := s.st.OutboxDelete(ctx, turnKey, hash); err != nil {
				return Receipt{}, err
			}
			found = false
		default: // pending: an earlier attempt may have reached QQ
			msgID, seq = existing.MsgID, existing.MsgSeq
		}
	}
	if !found {
		if p.MsgID != "" {
			if conv.Kind == model.KindGuildChannel || conv.Kind == model.KindGuildDM {
				msgID = p.MsgID
			} else {
				n, ok, err := s.st.PassiveNext(ctx, p.MsgID)
				if err != nil {
					return Receipt{}, err
				}
				if ok {
					msgID, seq = p.MsgID, n
					allocatedMsgID, allocatedSeq = msgID, seq
					// For guild kinds seq is unused but allocated only for group/C2C.
				} else if p.PassiveOnly || !s.cfg.IsActiveFallback() {
					return Receipt{}, &qq.APIError{HTTPStatus: 400, Message: "passive reply quota exhausted or expired"}
				}
			}
		}
		claimed, ex, err := s.st.OutboxClaim(ctx, store.OutboxRow{TurnKey: turnKey, ContentHash: hash, MsgID: msgID, MsgSeq: seq, Target: conv.Key(), Status: "pending", Content: e.history})
		if err != nil {
			if allocatedSeq > 0 {
				_ = s.st.PassiveRollback(ctx, allocatedMsgID, allocatedSeq)
			}
			return Receipt{}, err
		}
		if !claimed {
			if allocatedSeq > 0 {
				_ = s.st.PassiveRollback(ctx, allocatedMsgID, allocatedSeq)
			}
			if ex.Status == "sent" {
				s.recordHistory(ctx, conv, p, turnKey, hash, e, ex.MsgID, ex.MsgSeq, final, true)
				s.sent.Inc(string(conv.Kind), "duplicate")
				return Receipt{Kind: e.kind, Text: e.text, Hash: hash, MsgID: ex.MsgID, MsgSeq: ex.MsgSeq, Duplicate: true}, nil
			}
			// Another concurrent attempt owns this element.
			msgID, seq = ex.MsgID, ex.MsgSeq
		} else {
			rollbackSafe = true
		}
	}

	markdown := e.markdown
	var lastDefinite *qq.APIError
	activeFallback := false
	for tries := 0; tries <= s.retries; tries++ {
		msg, err := s.buildMessage(ctx, conv, p, e, msgID, seq, markdown)
		if err != nil {
			if rollbackSafe {
				s.failClaim(ctx, turnKey, hash, msgID, seq, true)
			} else {
				_ = s.st.OutboxSet(ctx, turnKey, hash, "pending", msgID, seq)
			}
			return Receipt{}, err
		}
		res, sendErr := s.api.SendMessage(ctx, msg)
		if sendErr == nil {
			_ = s.st.OutboxSet(ctx, turnKey, hash, "sent", res.MessageID, seq)
			s.recordHistory(ctx, conv, p, turnKey, hash, e, res.MessageID, seq, final, false)
			s.sent.Inc(string(conv.Kind), "ok")
			s.dur.Observe(time.Since(start).Seconds(), string(conv.Kind))
			return Receipt{Kind: e.kind, Text: e.text, Hash: hash, MsgID: res.MessageID, MsgSeq: seq}, nil
		}
		var ae *qq.APIError
		isAPI := errors.As(sendErr, &ae)
		if isAPI && ae.IsDuplicate() {
			_ = s.st.OutboxSet(ctx, turnKey, hash, "sent", msgID, seq)
			s.recordHistory(ctx, conv, p, turnKey, hash, e, msgID, seq, final, true)
			s.sent.Inc(string(conv.Kind), "idempotent")
			return Receipt{Kind: e.kind, Text: e.text, Hash: hash, MsgID: msgID, MsgSeq: seq, Duplicate: true}, nil
		}
		if isAPI && ae.IsPassiveExhausted() && msgID != "" && !p.PassiveOnly && s.cfg.IsActiveFallback() && !activeFallback {
			// The passive id is invalid/expired/exhausted; retry once as an
			// active message. Only passive errors are definite pre-send errors.
			oldMsgID, oldSeq := msgID, seq
			msgID, seq = "", 0
			_ = s.st.OutboxSet(ctx, turnKey, hash, "pending", "", 0)
			if rollbackSafe && oldSeq > 0 && oldMsgID == p.MsgID {
				_ = s.st.PassiveRollback(ctx, oldMsgID, oldSeq)
			}
			// Clear the old routing columns explicitly.
			_ = s.st.OutboxClearRouting(ctx, turnKey, hash)
			activeFallback = true
			tries--
			continue
		}
		if isAPI && markdown && !ae.IsPassiveExhausted() && !ae.IsActiveBlocked() && (ae.IsUnsupported() || ae.HTTPStatus == 400) {
			markdown = false
			tries--
			continue
		}
		lastDefinite = ae
		definite := isAPI && ae != nil && ae.HTTPStatus >= 400 && ae.HTTPStatus < 500 &&
			ae.HTTPStatus != 408 && ae.HTTPStatus != 429
		if !definite {
			rollbackSafe = false
		}
		retryable := isAPI && ae.Retryable()
		if !retryable {
			break
		}
		if tries < s.retries {
			wait := ae.RetryAfter
			if wait <= 0 {
				wait = time.Duration(300*(1<<min(tries, 5))) * time.Millisecond
			}
			if wait > 10*time.Second {
				wait = 10 * time.Second
			}
			t := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				t.Stop()
				return Receipt{}, ctx.Err()
			case <-t.C:
			}
		}
	}
	// Definite 4xx on a fresh, never-ambiguous claim may fail and roll back.
	// Pending/ambiguous attempts stay pending so a retry reuses msg_id+seq.
	definite := lastDefinite != nil && lastDefinite.HTTPStatus >= 400 && lastDefinite.HTTPStatus < 500 &&
		lastDefinite.HTTPStatus != 408 && lastDefinite.HTTPStatus != 429
	if definite && rollbackSafe {
		s.failClaim(ctx, turnKey, hash, msgID, seq, seq > 0)
	} else {
		_ = s.st.OutboxSet(ctx, turnKey, hash, "pending", msgID, seq)
	}
	s.sent.Inc(string(conv.Kind), "error")
	if lastDefinite != nil {
		return Receipt{}, lastDefinite
	}
	// Return the original error context for non-API failures.
	return Receipt{}, errors.New("send failed after retries")
}

func (s *Sender) failClaim(ctx context.Context, turnKey, hash, msgID string, seq int, rollback bool) {
	_ = s.st.OutboxSet(ctx, turnKey, hash, "failed", msgID, seq)
	if rollback && msgID != "" && seq > 0 {
		_ = s.st.PassiveRollback(ctx, msgID, seq)
	}
}

func (s *Sender) buildMessage(ctx context.Context, conv model.Conversation, p Payload, e element, msgID string, seq int, markdown bool) (qq.Message, error) {
	m := qq.Message{Kind: conv.Kind, Target: conv.ID, MsgID: msgID, MsgSeq: seq}
	switch e.kind {
	case "card":
		m.Card = e.card
		m.MsgType = 8
		return m, nil
	case "voice":
		up, err := s.api.UploadMedia(ctx, conv.Kind, conv.ID, 3, e.voiceName, e.voiceData, false)
		if err != nil && conv.Kind != model.KindGuildChannel && conv.Kind != model.KindGuildDM {
			// Old fallback: send as a file attachment when voice upload is
			// rejected (e.g. WAV unsupported by C2C).
			var ae *qq.APIError
			if errors.As(err, &ae) && ae.IsUnsupported() {
				up, err = s.api.UploadMedia(ctx, conv.Kind, conv.ID, 4, e.voiceName, e.voiceData, false)
			}
		}
		if err != nil {
			return m, err
		}
		m.MsgType = 7
		m.MediaFileInfo = up.FileInfo
		return m, nil
	case "image":
		if conv.Kind == model.KindGuildChannel || conv.Kind == model.KindGuildDM {
			m.Text = e.text
			m.ImageURL = e.imageURL
			m.FileImage = e.imageData
			m.FileImageName = e.imageName
			return m, nil
		}
		name := e.imageName
		if name == "" {
			name = "image.png"
		}
		up, err := s.api.UploadMedia(ctx, conv.Kind, conv.ID, 1, name, e.imageData, false)
		if err != nil {
			return m, err
		}
		m.MsgType = 7
		m.MediaFileInfo = up.FileInfo
		return m, nil
	default:
		if markdown {
			m.Markdown = e.text
			m.MsgType = 2
		} else if e.plain != "" {
			m.Text = e.plain
		} else {
			m.Text = e.text
		}
		return m, nil
	}
}

func (s *Sender) elementHash(conv model.Conversation, e element) string {
	kind := e.kind
	body := []byte(e.text)
	switch e.kind {
	case "image":
		kind = "image"
		body = e.imageData
		if len(body) == 0 {
			body = []byte(e.imageURL)
		}
	case "voice":
		body = e.voiceData
	case "card":
		b, _ := json.Marshal(e.card)
		body = b
	}
	return hashParts([]byte(string(conv.Kind)+"|"+conv.ID+"|"+kind+"|"), body)
}

func (s *Sender) recordHistory(ctx context.Context, conv model.Conversation, p Payload, turnKey, hash string, e element, msgID string, seq int, final bool, duplicate bool) {
	trigger := p.TriggerKey
	kind := e.kind
	content := e.history
	if content == "" {
		content = e.text
	}
	meta, _ := json.Marshal(map[string]any{
		"msg_id": msgID, "msg_seq": seq, "hash": hash, "duplicate": duplicate, "final": final, "meta": e.meta,
	})
	_, _, err := s.st.AppendHistory(ctx, store.Message{
		ConvKey: conv.Key(), MsgKey: "out:" + turnKey + ":" + hash, Role: "assistant", Sender: "bot",
		Content: content, Kind: kind, At: time.Now(), Meta: meta, Outbound: true, Terminal: final, TriggerKey: trigger,
	})
	if err != nil {
		s.log.Warn("append outbound history failed", "conv", conv.Key(), "err", err)
	}
}

// SplitHead is a helper for tests: validates a chunk against a rune limit.
func SplitHead(text string, maxRunes int) []string {
	chunks, _ := SplitText(text, maxRunes, 1<<20)
	return chunks
}
