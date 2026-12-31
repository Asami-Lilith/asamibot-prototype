// Package runtime turns durable inbox rows into per-conversation agent turns.
// One actor goroutine owns one conversation: messages are serialised inside a
// turn, new messages arriving during a turn are steered into that same turn,
// and ambient non-@ messages are debounced/rate-limited.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"lilith-bot/internal/agent"
	"lilith-bot/internal/config"
	"lilith-bot/internal/metrics"
	"lilith-bot/internal/model"
	"lilith-bot/internal/outbound"
	"lilith-bot/internal/qq"
	"lilith-bot/internal/store"
	"lilith-bot/internal/tools"
)

// BotBundle is one bot's wired dependencies.
type BotBundle struct {
	ID         string
	Name       string
	Cfg        config.BotConfig
	Store      *store.Store
	API        *qq.API
	Sender     *outbound.Sender
	Runner     *agent.Runner
	SelfID     string
	SelfOpenID string
}

type Manager struct {
	cfg    *config.Loaded
	log    *slog.Logger
	bots   map[string]*BotBundle
	mu     sync.Mutex
	actors map[string]*actor
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	// IngestImages downloads inbound image attachments into the chat image
	// store and returns local refs. Wired by app from internal/media. Nil
	// disables image ingestion (text still flows).
	IngestImages func(ctx context.Context, botID string, conv model.Conversation, line int64, msgKey string, in *model.Inbound) ([]model.LocalImage, error)
	// RoleCommand handles #角色-style commands (Bangumi). It must send its own
	// reply through env.Sender and return true when handled.
	RoleCommand func(ctx context.Context, b *BotBundle, env *tools.Env, text string) (bool, error)

	received       *metrics.CounterVec
	dedup          *metrics.CounterVec
	turns          *metrics.CounterVec
	ambientDropped *metrics.CounterVec
}

func NewManager(cfg *config.Loaded, log *slog.Logger) *Manager {
	if log == nil {
		log = slog.Default()
	}
	return &Manager{cfg: cfg, log: log, bots: map[string]*BotBundle{}, actors: map[string]*actor{},
		received:       metrics.CounterVecNamed("inbound_events_total", "bot", "outcome"),
		dedup:          metrics.CounterVecNamed("dedup_total", "bot", "outcome"),
		turns:          metrics.CounterVecNamed("runtime_turns_total", "bot", "outcome"),
		ambientDropped: metrics.CounterVecNamed("ambient_dropped_total", "bot"),
	}
}

func (m *Manager) AddBot(b *BotBundle) {
	m.bots[b.ID] = b
}

// Start recovers unfinished inbox rows and launches actors.
func (m *Manager) Start(parent context.Context) error {
	ctx, cancel := context.WithCancel(parent)
	m.ctx, m.cancel = ctx, cancel
	for _, b := range m.bots {
		rows, err := b.Store.PendingInbox(ctx, 5000)
		if err != nil {
			cancel()
			return fmt.Errorf("recover inbox %s: %w", b.ID, err)
		}
		for _, row := range rows {
			var in model.Inbound
			if err := json.Unmarshal(row.Payload, &in); err != nil {
				m.log.Error("runtime.inbox.corrupt", "bot", b.ID, "seq", row.Seq, "err", err)
				_ = b.Store.AckInbox(ctx, row.Seq)
				continue
			}
			in.InboxSeq = row.Seq
			if in.ArrivedAt.IsZero() {
				in.ArrivedAt = row.CreatedAt
			}
			conv := in.Conversation()
			a := m.getActor(b, conv)
			a.enqueue(&item{in: &in, seq: row.Seq, recovered: true})
		}
		if len(rows) > 0 {
			m.log.Info("runtime.inbox.recovered", "bot", b.ID, "rows", len(rows))
		}
	}
	return nil
}

func (m *Manager) Stop(ctx context.Context) error {
	if m.cancel != nil {
		m.cancel()
	}
	done := make(chan struct{})
	go func() { m.wg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *Manager) getActor(b *BotBundle, conv model.Conversation) *actor {
	key := conv.Key()
	m.mu.Lock()
	defer m.mu.Unlock()
	if a, ok := m.actors[key]; ok {
		return a
	}
	a := &actor{m: m, b: b, conv: conv, pending: []*item{}, ctx: m.ctx, notify: make(chan struct{}, 1)}
	m.actors[key] = a
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		a.run()
	}()
	return a
}

// HandleGateway is installed as the gateway Handler for a bot.
func (m *Manager) HandleGateway(ctx context.Context, botID string, ev qq.Event) error {
	b := m.bots[botID]
	if b == nil {
		return fmt.Errorf("unknown bot %q", botID)
	}
	if qq.IsMessageEvent(ev.Type) {
		in, ok := qq.NormalizeInbound(botID, b.SelfID, b.SelfOpenID, ev)
		if !ok || in == nil {
			m.received.Inc(botID, "filtered")
			return nil
		}
		in.ArrivedAt = time.Now()
		if in.Timestamp.IsZero() {
			in.Timestamp = in.ArrivedAt
		}
		payload, err := json.Marshal(in)
		if err != nil {
			return err
		}
		conv := in.Conversation()
		accepted, seq, err := b.Store.AcceptEvent(ctx, in.DedupKey, conv.Key(), payload, 72*time.Hour)
		if err != nil {
			m.received.Inc(botID, "error")
			return err
		}
		if !accepted {
			m.dedup.Inc(botID, "duplicate")
			return nil
		}
		m.dedup.Inc(botID, "accepted")
		m.received.Inc(botID, "message")
		in.InboxSeq = seq
		if in.Kind == model.KindGroup || in.Kind == model.KindC2C {
			first := in.Timestamp
			if first.IsZero() {
				first = in.ArrivedAt
			}
			exp := first.Add(in.Kind.Window() - 5*time.Second)
			if err := b.Store.PassiveSeen(ctx, in.MessageID, conv.Key(), exp, in.Kind.PassiveLimit()); err != nil {
				m.log.Warn("runtime.passive.record_failed", "bot", botID, "conv", conv.Key(), "err", err)
			}
		}
		a := m.getActor(b, conv)
		a.enqueue(&item{in: in, seq: seq})
		return nil
	}
	// Non-message events: dedup durably, update only lightweight state, and
	// never create an agent turn.
	key, _ := qq.EventDedupKey(botID, ev)
	if key != "" {
		fresh, err := b.Store.DedupOnly(ctx, key, 72*time.Hour)
		if err != nil {
			return err
		}
		if !fresh {
			return nil
		}
	}
	m.observeLifecycle(ctx, b, ev)
	return nil
}

func (m *Manager) observeLifecycle(ctx context.Context, b *BotBundle, ev qq.Event) {
	switch ev.Type {
	case "C2C_MSG_REJECT", "GROUP_MSG_REJECT":
		// The bot's proactive messages to this conversation are disabled.
		var d struct {
			Author struct {
				UserOpenID   string `json:"user_openid"`
				MemberOpenID string `json:"member_openid"`
			} `json:"author"`
			GroupOpenID string `json:"group_openid"`
		}
		_ = json.Unmarshal(ev.Data, &d)
		key := "msgallow|" + b.ID + "|"
		if ev.Type == "GROUP_MSG_REJECT" {
			key += "group|" + d.GroupOpenID
		} else {
			key += "c2c|" + d.Author.UserOpenID
		}
		_ = b.Store.SetKV(ctx, key, false)
		m.log.Info("runtime.proactive.disabled", "bot", b.ID, "event", ev.Type)
	case "C2C_MSG_RECEIVE", "GROUP_MSG_RECEIVE":
		var d struct {
			Author struct {
				UserOpenID   string `json:"user_openid"`
				MemberOpenID string `json:"member_openid"`
			} `json:"author"`
			GroupOpenID string `json:"group_openid"`
		}
		_ = json.Unmarshal(ev.Data, &d)
		key := "msgallow|" + b.ID + "|"
		if ev.Type == "GROUP_MSG_RECEIVE" {
			key += "group|" + d.GroupOpenID
		} else {
			key += "c2c|" + d.Author.UserOpenID
		}
		_ = b.Store.SetKV(ctx, key, true)
		m.log.Info("runtime.proactive.enabled", "bot", b.ID, "event", ev.Type)
	default:
		m.log.Debug("gateway.event", "bot", b.ID, "type", ev.Type, "event_id", ev.ID, "seq", ev.Seq)
	}
}

// ---------------------------------------------------------------------------
// actor

type item struct {
	in        *model.Inbound
	seq       int64
	recovered bool
	ingested  bool
}

type restState struct {
	Rested bool   `json:"rested"`
	Since  int64  `json:"since"`
	By     string `json:"by"`
}

type actor struct {
	m    *Manager
	b    *BotBundle
	conv model.Conversation
	ctx  context.Context

	mu      sync.Mutex
	pending []*item
	notify  chan struct{}

	rested       bool
	restLoaded   bool
	lastTurnAt   time.Time
	ambientTurns []time.Time
	// steeredAcks are inbox rows consumed by the currently running turn's
	// Steer callback. They are acknowledged when that turn finishes.
	steeredAcks []*item
}

func (a *actor) enqueue(it *item) {
	a.mu.Lock()
	a.pending = append(a.pending, it)
	a.mu.Unlock()
	select {
	case a.notify <- struct{}{}:
	default:
	}
}

func (a *actor) signal() {
	select {
	case a.notify <- struct{}{}:
	default:
	}
}

func (a *actor) peekLocked() *item {
	if len(a.pending) == 0 {
		return nil
	}
	return a.pending[0]
}

func (a *actor) popFirstLocked() *item {
	it := a.pending[0]
	a.pending = a.pending[1:]
	return it
}

func (a *actor) takeNonCommandLocked() []*item {
	var out []*item
	rest := a.pending[:0]
	for _, it := range a.pending {
		if classify(it.in.Content, a.m.cfg.Commands.Enabled, a.m.cfg.Rest.IsEnabled()) != cmdNone {
			rest = append(rest, it)
		} else {
			out = append(out, it)
		}
	}
	a.pending = rest
	return out
}

func (a *actor) run() {
	a.loadRest()
	for {
		if a.ctx.Err() != nil {
			return
		}
		// Special commands and rest-mode backlog are handled one-by-one.
		if a.trySpecial() {
			continue
		}
		batch, wait := a.nextBatch()
		if wait > 0 {
			t := time.NewTimer(wait)
			select {
			case <-a.ctx.Done():
				t.Stop()
				return
			case <-t.C:
			case <-a.notify:
				t.Stop()
			}
			continue
		}
		if len(batch) == 0 {
			select {
			case <-a.ctx.Done():
				return
			case <-a.notify:
			}
			continue
		}
		a.processBatch(batch)
	}
}

func (a *actor) loadRest() {
	a.restLoaded = true
	var st restState
	ok, err := a.b.Store.GetKV(a.ctx, restKey(a.conv), &st)
	if err != nil {
		a.m.log.Warn("runtime.rest.load_failed", "bot", a.b.ID, "conv", a.conv.Key(), "err", err)
		return
	}
	if ok && st.Rested {
		a.rested = true
	}
}

func restKey(conv model.Conversation) string { return "rest:" + conv.Key() }

func (a *actor) saveRest(rested bool, by string) {
	a.rested = rested
	st := restState{Rested: rested, Since: time.Now().UnixMilli(), By: by}
	if !rested {
		_ = a.b.Store.DeleteKV(a.ctx, restKey(a.conv))
		return
	}
	if err := a.b.Store.SetKV(a.ctx, restKey(a.conv), st); err != nil {
		a.m.log.Warn("runtime.rest.save_failed", "bot", a.b.ID, "err", err)
	}
}

func isAmbientAllowed(cfg *config.Loaded, kind model.ChatKind) bool {
	if !cfg.Ambient.IsEnabled() {
		return false
	}
	if kind == model.KindGroup {
		return true
	}
	if kind == model.KindGuildChannel {
		if cfg.Ambient.Channels == nil {
			return true
		}
		return *cfg.Ambient.Channels
	}
	return false
}

func (a *actor) ambientDue(now time.Time, batch []*item) (due time.Time, drop bool) {
	cfg := a.m.cfg.Ambient
	batchMs := time.Duration(cfg.BatchMs) * time.Millisecond
	minInt := time.Duration(cfg.MinIntervalMs) * time.Millisecond
	// Debounce is anchored to the newest message arrival, not to "now": if it
	// were recomputed from now on every check, the timer would slide forward
	// forever and ambient would never flush.
	latest := time.Time{}
	for _, it := range batch {
		if !it.in.ArrivedAt.IsZero() && it.in.ArrivedAt.After(latest) {
			latest = it.in.ArrivedAt
		}
	}
	if latest.IsZero() {
		latest = now
	}
	due = latest.Add(batchMs)
	if minInt > 0 && !a.lastTurnAt.IsZero() {
		if t := a.lastTurnAt.Add(minInt); t.After(due) {
			due = t
		}
	}
	maxPer := cfg.MaxPerMinute
	if maxPer <= 0 {
		maxPer = 4
	}
	// Sliding window of ambient turns.
	cutoff := now.Add(-time.Minute)
	kept := a.ambientTurns[:0]
	for _, t := range a.ambientTurns {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	a.ambientTurns = kept
	if len(a.ambientTurns) >= maxPer {
		if cfg.IsDropOnLimit() {
			return now, true
		}
		if len(a.ambientTurns) > 0 {
			if t := a.ambientTurns[0].Add(time.Minute); t.After(due) {
				due = t
			}
		}
	}
	return due, false
}

// nextBatch returns the next turn batch, or a wait duration. History-only
// ambient messages are ingested here and acknowledged without a turn.
func (a *actor) nextBatch() ([]*item, time.Duration) {
	a.mu.Lock()
	if len(a.pending) == 0 {
		a.mu.Unlock()
		return nil, 0
	}
	// If every pending item is ambient, apply debounce+rate; otherwise take
	// all non-command messages immediately. Commands are left for trySpecial.
	allAmbient := true
	for _, it := range a.pending {
		if !it.in.Ambient {
			allAmbient = false
			break
		}
	}
	if allAmbient && !isAmbientAllowed(a.m.cfg, a.conv.Kind) {
		batch := a.pending
		a.pending = nil
		a.mu.Unlock()
		for _, it := range batch {
			a.ingest(it)
			a.ack(it)
		}
		a.m.turns.Inc(a.b.ID, "ambient_disabled")
		return nil, 0
	}
	if allAmbient {
		now := time.Now()
		due, drop := a.ambientDue(now, a.pending)
		if now.Before(due) {
			a.mu.Unlock()
			return nil, time.Until(due)
		}
		batch := a.pending
		a.pending = nil
		a.mu.Unlock()
		if drop {
			for _, it := range batch {
				a.ingest(it)
				a.ack(it)
			}
			a.m.ambientDropped.With(a.b.ID).Add(int64(len(batch)))
			a.m.log.Info("runtime.ambient.rate_dropped", "bot", a.b.ID, "conv", a.conv.Key(), "count", len(batch))
			return nil, 0
		}
		// Bound the model context but keep every message in history.
		maxMsg := a.m.cfg.Ambient.MaxMessages
		if maxMsg > 0 && len(batch) > maxMsg {
			overflow := batch[:len(batch)-maxMsg]
			batch = batch[len(batch)-maxMsg:]
			for _, it := range overflow {
				a.ingest(it)
				a.ack(it)
			}
		}
		a.recordAmbientTurn(time.Now())
		return batch, 0
	}
	batch := a.takeNonCommandLocked()
	a.mu.Unlock()
	if len(batch) == 0 {
		// Only commands remain; trySpecial at the top of the loop handles them.
		return nil, 0
	}
	return batch, 0
}

func (a *actor) recordAmbientTurn(t time.Time) {
	a.lastTurnAt = t
	a.ambientTurns = append(a.ambientTurns, t)
}

func (a *actor) ack(it *item) {
	if it.seq != 0 {
		if err := a.b.Store.AckInbox(a.ctx, it.seq); err != nil {
			a.m.log.Warn("runtime.inbox.ack_failed", "bot", a.b.ID, "seq", it.seq, "err", err)
		}
	}
}

func (a *actor) ingest(it *item) {
	if it.ingested {
		return
	}
	it.ingested = true
	in := it.in
	if len(in.Attachments) > 0 && a.m.IngestImages != nil && len(in.LocalImages) == 0 {
		line := in.InboxSeq
		if line == 0 {
			line = it.seq
		}
		imgs, err := a.m.IngestImages(a.ctx, a.b.ID, a.conv, line, in.DedupKey, in)
		if err != nil {
			a.m.log.Warn("runtime.images.ingest_failed", "bot", a.b.ID, "conv", a.conv.Key(), "err", err)
		} else {
			in.LocalImages = imgs
		}
	}
	type imgMeta struct {
		Ref string `json:"ref"`
	}
	metaImgs := make([]imgMeta, 0, len(in.LocalImages))
	for _, im := range in.LocalImages {
		metaImgs = append(metaImgs, imgMeta{Ref: im.Ref})
	}
	meta, _ := json.Marshal(map[string]any{
		"msg_id": in.MessageID, "event_id": in.EventID, "msg_idx": in.MsgIdx,
		"message_type": in.MessageType, "images": metaImgs, "ambient": in.Ambient,
	})
	at := in.Timestamp
	if at.IsZero() {
		at = in.ArrivedAt
	}
	content := in.Content
	if strings.TrimSpace(content) == "" && len(in.Attachments) > 0 {
		nImg, nVoice := 0, 0
		var asr []string
		for _, att := range in.Attachments {
			if att.IsImage() {
				nImg++
			}
			if strings.EqualFold(att.ContentType, "voice") || att.VoiceWAVURL != "" {
				nVoice++
				if att.ASRReferText != "" {
					asr = append(asr, att.ASRReferText)
				}
			}
		}
		if len(asr) > 0 {
			content = strings.Join(asr, " ")
		} else if nImg > 0 {
			content = fmt.Sprintf("[图片×%d]", nImg)
		} else if nVoice > 0 {
			content = "[语音]"
		}
	}
	if content == "" {
		content = "（空消息）"
	}
	_, _, err := a.b.Store.AppendHistory(a.ctx, store.Message{
		ConvKey: a.conv.Key(), MsgKey: in.DedupKey, Role: "user", SenderID: in.AuthorID,
		Sender: in.DisplaySender(), Content: content, Kind: "text", At: at, Meta: meta, Outbound: false,
	})
	if err != nil {
		a.m.log.Warn("runtime.history.append_failed", "bot", a.b.ID, "conv", a.conv.Key(), "err", err)
	}
}

// steer pops non-command pending messages during an active turn, records them
// in history, and returns them for insertion at the next LLM step.
func (a *actor) steer() []*model.Inbound {
	a.mu.Lock()
	batch := a.takeNonCommandLocked()
	a.mu.Unlock()
	if len(batch) == 0 {
		return nil
	}
	out := make([]*model.Inbound, 0, len(batch))
	for _, it := range batch {
		a.ingest(it)
		out = append(out, it.in)
	}
	a.steeredAcks = append(a.steeredAcks, batch...)
	a.m.turns.Inc(a.b.ID, "steered")
	a.m.log.Info("runtime.steer", "bot", a.b.ID, "conv", a.conv.Key(), "count", len(out))
	return out
}

func (a *actor) ackSteered() {
	for _, it := range a.steeredAcks {
		a.ack(it)
	}
	a.steeredAcks = nil
}

func (a *actor) hasPendingNonCommand() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, it := range a.pending {
		if classify(it.in.Content, a.m.cfg.Commands.Enabled, a.m.cfg.Rest.IsEnabled()) == cmdNone {
			return true
		}
	}
	return false
}

// processBatch runs echo/observe/agent for a normal (non-command) batch.
func (a *actor) processBatch(batch []*item) {
	for _, it := range batch {
		a.ingest(it)
	}
	mode := a.m.cfg.Mode
	start := time.Now()
	switch mode {
	case "echo":
		for _, it := range batch {
			in := it.in
			if in.Ambient {
				a.ack(it)
				continue
			}
			text := a.m.cfg.Echo.Prefix + truncateRunes(in.Content, a.m.cfg.Echo.MaxChars)
			_, err := a.b.Sender.Send(a.ctx, a.conv, outbound.Payload{
				TurnKey: a.conv.Key() + "|echo:" + in.DedupKey, TriggerKey: in.DedupKey, MsgID: in.MessageID, Final: true,
				Text: text, ForceText: true,
			})
			if err != nil {
				a.m.log.Warn("runtime.echo.send_failed", "bot", a.b.ID, "conv", a.conv.Key(), "err", err)
			}
			a.ack(it)
		}
		a.m.turns.Inc(a.b.ID, "ok")
		return
	case "observe":
		for _, it := range batch {
			a.ack(it)
		}
		a.m.turns.Inc(a.b.ID, "observe")
		return
	}
	if a.b.Runner == nil {
		a.m.log.Error("runtime.agent.missing", "bot", a.b.ID)
		for _, it := range batch {
			a.ack(it)
		}
		return
	}
	// Crash after the final send but before acking the inbox leaves rows that
	// would otherwise re-run the turn. A terminal history record for the same
	// trigger proves the answer was delivered.
	if len(batch) > 0 {
		last := batch[len(batch)-1].in
		if done, err := a.b.Store.HasTerminalAnswer(a.ctx, last.DedupKey); err == nil && done {
			a.m.log.Info("runtime.turn.recovered_done", "bot", a.b.ID, "conv", a.conv.Key(), "trigger", last.DedupKey)
			for _, it := range batch {
				a.ack(it)
			}
			a.m.turns.Inc(a.b.ID, "recovered_done")
			return
		}
	}
	ambient := true
	for _, it := range batch {
		if !it.in.Ambient {
			ambient = false
			break
		}
	}
	cur := make([]*model.Inbound, 0, len(batch))
	for _, it := range batch {
		cur = append(cur, it.in)
	}
	last := cur[len(cur)-1]
	turnKey := fmt.Sprintf("%s|batch:%d", a.conv.Key(), batch[0].seq)
	if batch[0].seq == 0 {
		turnKey = a.conv.Key() + "|batch:" + last.DedupKey
	}
	t := &agent.Turn{BotID: a.b.ID, Conv: a.conv, Ambient: ambient, Current: cur, TriggerKey: last.DedupKey, TurnKey: turnKey,
		MsgID: last.MessageID, Steer: a.steer, HasPending: a.hasPendingNonCommand}
	a.steeredAcks = nil
	res, err := a.b.Runner.Run(a.ctx, t)
	if err != nil {
		a.m.log.Warn("runtime.agent.turn_failed", "bot", a.b.ID, "conv", a.conv.Key(), "err", err)
		a.m.turns.Inc(a.b.ID, "error")
		if !ambient {
			a.sendFallback(last)
		}
	}
	for _, it := range batch {
		a.ack(it)
	}
	a.ackSteered()
	a.m.log.Info("runtime.turn", "bot", a.b.ID, "conv", a.conv.Key(), "ambient", ambient, "messages", len(batch),
		"steps", res.Steps, "interrupts", res.Interrupts, "tool_calls", res.ToolCalls, "final_sent", res.FinalSent,
		"ms", time.Since(start).Milliseconds())
}

func (a *actor) sendFallback(last *model.Inbound) {
	if a.b.Runner == nil || a.m.cfg.Mode != "agent" {
		return
	}
	text := a.m.cfg.Agent.FallbackReply
	if text == "" {
		return
	}
	_, err := a.b.Sender.Send(a.ctx, a.conv, outbound.Payload{
		TurnKey: a.conv.Key() + "|fallback:" + last.DedupKey, TriggerKey: last.DedupKey, MsgID: last.MessageID, Final: true, Text: text,
	})
	if err != nil {
		a.m.log.Warn("runtime.fallback.send_failed", "err", err)
	}
}

// ---------------------------------------------------------------------------
// commands / rest

type command int

const (
	cmdNone command = iota
	cmdRest
	cmdResume
	cmdRole
	cmdContinue
)

var (
	reRest     = regexp.MustCompile(`(?i)^\s*[/#]+\s*(rest|resume|休眠|唤醒)(?:\s|$)`)
	reRole     = regexp.MustCompile(`^\s*[/#]+\s*(抽卡|角色|抽角色|随机角色|bangumi|random)(?:\s|$|[^\x00-\x7F])`)
	reContinue = regexp.MustCompile(`^\s*继续[发下看]?[。！!]?\s*$`)
)

func classify(text string, commandsEnabled, restEnabled bool) command {
	if !commandsEnabled {
		return cmdNone
	}
	if restEnabled {
		if m := reRest.FindStringSubmatch(text); m != nil {
			w := strings.ToLower(m[1])
			if w == "rest" || w == "休眠" {
				return cmdRest
			}
			return cmdResume
		}
	}
	if reRole.MatchString(text) {
		return cmdRole
	}
	if reContinue.MatchString(text) {
		return cmdContinue
	}
	return cmdNone
}

func (a *actor) isAdmin(id string) bool {
	admins := a.m.cfg.Rest.AdminOpenIDs
	if len(admins) == 0 {
		return true
	}
	for _, x := range admins {
		if x == id {
			return true
		}
	}
	return false
}

// trySpecial handles the first pending item if it is a command, or any item
// while the chat is resting. Returns true if something was consumed.
func (a *actor) trySpecial() bool {
	a.mu.Lock()
	idx := -1
	if a.rested {
		if len(a.pending) > 0 {
			idx = 0
		}
	} else {
		for i, it := range a.pending {
			if classify(it.in.Content, a.m.cfg.Commands.Enabled, a.m.cfg.Rest.IsEnabled()) != cmdNone {
				idx = i
				break
			}
		}
	}
	if idx < 0 {
		a.mu.Unlock()
		return false
	}
	it := a.pending[idx]
	a.pending = append(a.pending[:idx], a.pending[idx+1:]...)
	a.mu.Unlock()
	cmd := classify(it.in.Content, a.m.cfg.Commands.Enabled, a.m.cfg.Rest.IsEnabled())

	in := it.in
	switch {
	case cmd == cmdRest:
		a.ingest(it)
		if a.m.cfg.Rest.IsEnabled() && a.isAdmin(in.AuthorID) {
			a.saveRest(true, in.AuthorID)
			_, err := a.b.Sender.Send(a.ctx, a.conv, outbound.Payload{
				TurnKey: a.conv.Key() + "|rest:" + in.DedupKey, TriggerKey: in.DedupKey, MsgID: in.MessageID, Final: true,
				Text: "好，我先休息一会儿。", ForceText: true,
			})
			if err != nil {
				a.m.log.Warn("runtime.rest.ack_failed", "err", err)
			}
		}
		a.ack(it)
		return true
	case cmd == cmdResume:
		a.ingest(it)
		if a.m.cfg.Rest.IsEnabled() && a.isAdmin(in.AuthorID) {
			a.handleResume(it)
		} else {
			// Non-admin: act like a normal message rather than toggling rest.
			if a.rested {
				a.ack(it)
				return true
			}
			a.runSingleTurn(it)
		}
		return true
	case cmd == cmdRole:
		a.ingest(it)
		if a.m.RoleCommand != nil {
			env := a.env(in, a.conv.Key()+"|role:"+in.DedupKey, in.DedupKey)
			handled, err := a.m.RoleCommand(a.ctx, a.b, env, in.Content)
			if err != nil {
				a.m.log.Warn("runtime.role.failed", "err", err)
			}
			if handled {
				a.ack(it)
				return true
			}
		}
		if a.rested {
			a.addBacklog(it)
			a.ack(it)
			return true
		}
		a.runSingleTurn(it)
		return true
	case a.rested:
		a.ingest(it)
		a.addBacklog(it)
		a.ack(it)
		return true
	case cmd == cmdContinue:
		a.ingest(it)
		text, ok := a.b.Sender.PeekPending(a.ctx, a.conv)
		if ok {
			_, err := a.b.Sender.Send(a.ctx, a.conv, outbound.Payload{
				TurnKey: a.conv.Key() + "|continue:" + in.DedupKey, TriggerKey: in.DedupKey, MsgID: in.MessageID, Final: true, Text: text,
			})
			if err == nil {
				_ = a.b.Sender.ClearPending(a.ctx, a.conv)
			} else {
				a.m.log.Warn("runtime.continue.send_failed", "err", err)
			}
			a.ack(it)
			return true
		}
		a.runSingleTurn(it)
		return true
	default:
		a.ingest(it)
		a.ack(it)
		return true
	}
}

func (a *actor) env(in *model.Inbound, turnKey, triggerKey string) *tools.Env {
	return &tools.Env{BotID: a.b.ID, Conv: a.conv, Trigger: in, TurnKey: turnKey, TriggerKey: triggerKey, MsgID: in.MessageID,
		Sender: a.b.Sender, Store: a.b.Store}
}

func (a *actor) addBacklog(it *item) {
	payload, err := json.Marshal(it.in)
	if err != nil {
		return
	}
	if err := a.b.Store.AddBacklog(a.ctx, a.conv.Key(), payload, a.m.cfg.Rest.MaxBacklog); err != nil {
		a.m.log.Warn("runtime.backlog.add_failed", "err", err)
	}
}

func (a *actor) handleResume(cmd *item) {
	if !a.rested {
		_, err := a.b.Sender.Send(a.ctx, a.conv, outbound.Payload{
			TurnKey: a.conv.Key() + "|resume:" + cmd.in.DedupKey, TriggerKey: cmd.in.DedupKey, MsgID: cmd.in.MessageID, Final: true,
			Text: "我醒着呢。", ForceText: true,
		})
		if err != nil {
			a.m.log.Warn("runtime.resume.ack_failed", "err", err)
		}
		a.ack(cmd)
		return
	}
	a.saveRest(false, cmd.in.AuthorID)
	rows, err := a.b.Store.Backlog(a.ctx, a.conv.Key())
	if err != nil {
		a.m.log.Warn("runtime.backlog.load_failed", "err", err)
	}
	var cur []*model.Inbound
	for _, row := range rows {
		var in model.Inbound
		if json.Unmarshal(row.Payload, &in) == nil {
			cp := in
			cur = append(cur, &cp)
		}
	}
	a.m.log.Info("runtime.resume", "bot", a.b.ID, "conv", a.conv.Key(), "backlog", len(cur))
	if a.m.cfg.Mode != "agent" || a.b.Runner == nil {
		a.ack(cmd)
		return
	}
	triggerKey := cmd.in.DedupKey
	msgID := cmd.in.MessageID
	if len(cur) > 0 {
		triggerKey = cur[len(cur)-1].DedupKey
		msgID = cur[len(cur)-1].MessageID
	}
	userText := ""
	if len(cur) == 0 {
		userText = "管理员刚刚让你恢复工作了。监视期间没有积压的消息。请自然回应一句，说明你已经回来了。"
	} else {
		userText = "管理员刚刚让你恢复工作了。下面是休息期间群里的消息（按时间顺序）；请看过之后继续正常参与，不必逐条回复。"
	}
	t := &agent.Turn{BotID: a.b.ID, Conv: a.conv, Current: cur, UserText: userText, TriggerKey: triggerKey,
		TurnKey: a.conv.Key() + "|resume:" + cmd.in.DedupKey, MsgID: msgID, Steer: a.steer, HasPending: a.hasPendingNonCommand}
	if done, err := a.b.Store.HasTerminalAnswer(a.ctx, triggerKey); err == nil && done {
		a.m.log.Info("runtime.resume.recovered_done", "bot", a.b.ID, "conv", a.conv.Key())
		a.ack(cmd)
		return
	}
	a.steeredAcks = nil
	res, err := a.b.Runner.Run(a.ctx, t)
	if err != nil {
		a.m.log.Warn("runtime.resume.turn_failed", "err", err)
		a.sendFallback(cmd.in)
	}
	a.m.log.Info("runtime.resume.done", "steps", res.Steps, "final_sent", res.FinalSent)
	a.ack(cmd)
	a.ackSteered()
}

func (a *actor) runSingleTurn(it *item) {
	cur := []*model.Inbound{it.in}
	if done, err := a.b.Store.HasTerminalAnswer(a.ctx, it.in.DedupKey); err == nil && done {
		a.m.log.Info("runtime.single.recovered_done", "bot", a.b.ID, "conv", a.conv.Key())
		a.ack(it)
		return
	}
	t := &agent.Turn{BotID: a.b.ID, Conv: a.conv, Current: cur, TriggerKey: it.in.DedupKey,
		TurnKey: fmt.Sprintf("%s|batch:%d", a.conv.Key(), it.seq), MsgID: it.in.MessageID,
		Steer: a.steer, HasPending: a.hasPendingNonCommand}
	if it.seq == 0 {
		t.TurnKey = a.conv.Key() + "|batch:" + it.in.DedupKey
	}
	a.steeredAcks = nil
	res, err := a.b.Runner.Run(a.ctx, t)
	if err != nil {
		a.m.log.Warn("runtime.single.turn_failed", "err", err)
		a.sendFallback(it.in)
	}
	a.m.log.Info("runtime.turn", "bot", a.b.ID, "conv", a.conv.Key(), "ambient", false, "messages", 1, "steps", res.Steps,
		"interrupts", res.Interrupts, "tool_calls", res.ToolCalls, "final_sent", res.FinalSent)
	a.ack(it)
	a.ackSteered()
}

func truncateRunes(s string, n int) string {
	if n <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
