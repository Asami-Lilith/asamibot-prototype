package qq

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"lilith-bot/internal/config"
)

const (
	opDispatch       = 0
	opHeartbeat      = 1
	opIdentify       = 2
	opResume         = 6
	opReconnect      = 7
	opInvalidSession = 9
	opHello          = 10
	opHeartbeatAck   = 11

	defaultHeartbeatInterval = 41250
	maxGatewayFrame          = 16 << 20
	maxGatewayInflated       = 8 << 20
	gatewayHandshakeTimeout  = 15 * time.Second
	gatewayWriteTimeout      = 10 * time.Second
)

// Event is one dispatched gateway event (op 0). ID is the outer event id;
// message events carry the actual message id inside Data.
type Event struct {
	Type string
	ID   string
	Seq  int64
	Data json.RawMessage
}

// Gateway is the per-bot WebSocket state machine. Handler, OnReady and OnError
// are set before Run is called.
type Gateway struct {
	Handler func(ctx context.Context, ev Event) error
	OnReady func(sessionID string)
	OnError func(err error)

	cfg     config.GatewayConfig
	auth    *Auth
	api     *API
	appID   string
	intents int64
	log     *slog.Logger
	ua      string

	ready      atomic.Bool
	lastSeq    atomic.Int64
	reconnects atomic.Int64

	sessionID string // owned by the Run goroutine

	jitter func() time.Duration
}

type rawPacket struct {
	Op int             `json:"op"`
	S  *flexInt64      `json:"s"`
	T  string          `json:"t"`
	ID string          `json:"id"`
	D  json.RawMessage `json:"d"`
}

func (p rawPacket) seq() int64 {
	if p.S == nil {
		return 0
	}
	return int64(*p.S)
}

type connOutcome struct {
	err         error
	permanent   bool
	established bool
}

// NewGateway creates the gateway for one bot. The Auth may be shared with the
// app's API instances. intents is normally assembled by internal/app.
func NewGateway(cfg config.GatewayConfig, auth *Auth, appID string, intents int64, log *slog.Logger) *Gateway {
	if log == nil {
		log = slog.Default()
	}
	if auth == nil {
		auth = NewAuth(cfg, appID, "", log)
	}
	g := &Gateway{
		cfg:     cfg,
		auth:    auth,
		appID:   appID,
		intents: intents,
		log:     log,
		ua:      userAgent(cfg),
	}
	g.api = NewAPIWithAuth(cfg, auth, log)
	g.jitter = func() time.Duration {
		return time.Duration(rand.IntN(500)) * time.Millisecond
	}
	return g
}

// IsReady is true while the current connection is authenticated (READY or
// RESUMED) and has not dropped.
func (g *Gateway) IsReady() bool { return g.ready.Load() }

// LastSeq is the sequence number of the last successfully processed packet.
func (g *Gateway) LastSeq() int64 { return g.lastSeq.Load() }

// Status returns ready, lastSeq and the total number of scheduled reconnects.
func (g *Gateway) Status() (bool, int64, int) {
	return g.ready.Load(), g.lastSeq.Load(), int(g.reconnects.Load())
}

func (g *Gateway) clearSession() {
	g.sessionID = ""
	g.lastSeq.Store(0)
	g.ready.Store(false)
}

func (g *Gateway) advanceSeq(seq int64) {
	if seq <= 0 {
		return
	}
	for {
		cur := g.lastSeq.Load()
		if seq <= cur {
			return
		}
		if g.lastSeq.CompareAndSwap(cur, seq) {
			return
		}
	}
}

// Run blocks until ctx is cancelled (returns nil) or a permanent close error
// occurs (returns that error). A context cancelled before or during backoff
// never starts another connection.
func (g *Gateway) Run(ctx context.Context) error {
	attempt := 0
	for {
		if ctx.Err() != nil {
			g.ready.Store(false)
			return nil
		}
		out := g.runConn(ctx)
		g.ready.Store(false)
		if ctx.Err() != nil {
			return nil
		}
		if out == nil {
			return nil
		}
		if out.permanent {
			g.notifyError(out.err)
			return out.err
		}
		if out.established {
			attempt = 0
		}
		attempt++
		if max := g.cfg.MaxReconnectAttempts; max > 0 && attempt > max {
			err := fmt.Errorf("qq gateway: gave up after %d reconnect attempts: %w", max, out.err)
			g.notifyError(err)
			return err
		}
		g.reconnects.Add(1)
		g.notifyError(out.err)
		backoff := g.backoff(attempt)
		g.log.Warn("qq gateway disconnected; reconnecting",
			"app", g.appID, "attempt", attempt, "backoff", backoff.String(), "error", out.err)
		if !sleepContext(ctx, backoff) {
			return nil
		}
	}
}

func (g *Gateway) notifyError(err error) {
	if err == nil || g.OnError == nil {
		return
	}
	func() {
		defer func() { _ = recover() }()
		g.OnError(err)
	}()
}

func (g *Gateway) backoff(attempt int) time.Duration {
	minMs := g.cfg.ReconnectMinMs
	if minMs <= 0 {
		minMs = 1000
	}
	maxMs := g.cfg.ReconnectMaxMs
	if maxMs <= 0 {
		maxMs = 30000
	}
	if maxMs < minMs {
		maxMs = minMs
	}
	minD := time.Duration(minMs) * time.Millisecond
	maxD := time.Duration(maxMs) * time.Millisecond
	d := minD
	for i := 1; i < attempt; i++ {
		if d >= maxD/2 {
			d = maxD
			break
		}
		d *= 2
	}
	if d > maxD {
		d = maxD
	}
	if g.jitter != nil {
		d += g.jitter()
	}
	if d <= 0 {
		d = time.Millisecond
	}
	return d
}

type identifyData struct {
	Token      string             `json:"token"`
	Intents    int64              `json:"intents"`
	Shard      [2]int             `json:"shard"`
	Properties identifyProperties `json:"properties"`
}

type identifyProperties struct {
	OS      string `json:"$os"`
	Browser string `json:"$browser"`
	Device  string `json:"$device"`
}

type resumeData struct {
	Token     string `json:"token"`
	SessionID string `json:"session_id"`
	Seq       int64  `json:"seq"`
}

type outboundPacket struct {
	Op int `json:"op"`
	D  any `json:"d"`
}

func (g *Gateway) identify(cs *connState, token string) error {
	return cs.writeJSON(outboundPacket{
		Op: opIdentify,
		D: identifyData{
			Token:   "QQBot " + token,
			Intents: g.intents,
			Shard:   [2]int{0, 1},
			Properties: identifyProperties{
				OS:      "linux",
				Browser: "lilith-bot",
				Device:  "lilith-bot",
			},
		},
	})
}

func (g *Gateway) resume(cs *connState, token, sessionID string, seq int64) error {
	return cs.writeJSON(outboundPacket{
		Op: opResume,
		D: resumeData{
			Token:     "QQBot " + token,
			SessionID: sessionID,
			Seq:       seq,
		},
	})
}

func (g *Gateway) gatewayURL(ctx context.Context) (string, error) {
	if u := strings.TrimSpace(g.cfg.WebSocket); u != "" {
		return u, nil
	}
	raw, err := g.api.Do(ctx, http.MethodGet, "/gateway", nil)
	if err != nil {
		return "", err
	}
	var v struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", &APIError{Message: "decode /gateway response", Body: string(raw), Err: err}
	}
	if strings.TrimSpace(v.URL) == "" {
		return "", &APIError{Message: "/gateway response missing url", Body: string(raw)}
	}
	return v.URL, nil
}

// runConn owns exactly one WebSocket connection. It returns when the
// connection dies, the server asks for reconnect, the handler fails, or the
// parent context is cancelled.
func (g *Gateway) runConn(ctx context.Context) (out *connOutcome) {
	established := false
	defer func() {
		if out != nil {
			out.established = established
		}
	}()

	connCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	wsURL, err := g.gatewayURL(connCtx)
	if err != nil {
		return &connOutcome{err: fmt.Errorf("qq gateway url: %w", err)}
	}
	token, err := g.auth.Token(connCtx)
	if err != nil {
		return &connOutcome{err: fmt.Errorf("qq gateway token: %w", err)}
	}

	dialer := *websocket.DefaultDialer
	dialer.HandshakeTimeout = gatewayHandshakeTimeout
	header := http.Header{}
	header.Set("User-Agent", g.ua)
	conn, resp, err := dialer.DialContext(connCtx, wsURL, header)
	if err != nil {
		if resp != nil && resp.Body != nil {
			resp.Body.Close()
		}
		return &connOutcome{err: fmt.Errorf("qq gateway dial: %w", err)}
	}
	conn.SetReadLimit(maxGatewayFrame)

	var wg sync.WaitGroup
	hbWait := time.Duration(0)
	if g.cfg.HeartbeatTimeoutMs > 0 {
		hbWait = time.Duration(g.cfg.HeartbeatTimeoutMs) * time.Millisecond
	}
	cs := newConnState(connCtx, conn, &wg, hbWait)
	packets := make(chan rawPacket, 128)
	readErrs := make(chan error, 1)

	wg.Add(1)
	go func() {
		defer wg.Done()
		g.readLoop(connCtx, conn, packets, readErrs)
	}()

	// Cleanup order: cancel context, close socket, then wait for goroutines.
	defer func() {
		cancel()
		_ = conn.Close()
		wg.Wait()
	}()

	sendFail := func(err error) *connOutcome {
		return &connOutcome{err: err}
	}
	opSeq := func() any {
		if seq := g.lastSeq.Load(); seq > 0 {
			return seq
		}
		return nil
	}

	for {
		select {
		case <-ctx.Done():
			cs.closeGraceful(1000, "shutdown")
			return &connOutcome{err: ctx.Err()}

		case err := <-readErrs:
			return g.closeOutcome(err)

		case err := <-cs.failCh:
			return sendFail(err)

		case pkt := <-packets:
			switch pkt.Op {
			case opHello:
				if !cs.startHeartbeat(g.heartbeatInterval(pkt.D), g.LastSeq, g.jitter) {
					continue
				}
				if g.sessionID != "" && g.lastSeq.Load() > 0 {
					if err := g.resume(cs, token, g.sessionID, g.lastSeq.Load()); err != nil {
						return sendFail(fmt.Errorf("qq gateway resume: %w", err))
					}
					g.log.Info("qq gateway resuming session", "app", g.appID, "seq", g.lastSeq.Load())
				} else {
					if g.sessionID != "" {
						g.clearSession()
					}
					if err := g.identify(cs, token); err != nil {
						return sendFail(fmt.Errorf("qq gateway identify: %w", err))
					}
					g.log.Info("qq gateway identifying", "app", g.appID, "intents", g.intents)
				}

			case opHeartbeatAck:
				cs.ack()

			case opHeartbeat:
				if err := cs.writeJSON(outboundPacket{Op: opHeartbeat, D: opSeq()}); err != nil {
					return sendFail(fmt.Errorf("qq gateway heartbeat reply: %w", err))
				}

			case opReconnect:
				return &connOutcome{err: errors.New("qq gateway: server requested reconnect (op7)")}

			case opInvalidSession:
				g.clearSession()
				return &connOutcome{err: errors.New("qq gateway: invalid session (op9); re-identifying")}

			case opDispatch:
				if pkt.T == "" {
					continue
				}
				seq := pkt.seq()
				switch pkt.T {
				case "READY":
					var d struct {
						SessionID string `json:"session_id"`
					}
					_ = json.Unmarshal(pkt.D, &d)
					g.sessionID = d.SessionID
					if seq > 0 {
						g.lastSeq.Store(seq)
					} else {
						g.lastSeq.Store(0)
					}
					g.ready.Store(true)
					established = true
					g.log.Info("qq gateway ready", "app", g.appID, "session", shortID(d.SessionID), "seq", seq)
					if g.OnReady != nil {
						g.OnReady(d.SessionID)
					}

				case "RESUMED":
					if seq > 0 {
						g.advanceSeq(seq)
					}
					g.ready.Store(true)
					established = true
					g.log.Info("qq gateway resumed", "app", g.appID, "seq", g.LastSeq())

				default:
					if seq > 0 && seq <= g.LastSeq() {
						g.log.Debug("qq gateway ignoring duplicate dispatch", "app", g.appID, "type", pkt.T, "seq", seq)
						continue
					}
					ev := Event{Type: pkt.T, ID: pkt.ID, Seq: seq, Data: pkt.D}
					if g.Handler == nil {
						g.log.Warn("qq gateway dispatch without handler", "app", g.appID, "type", pkt.T, "seq", seq)
						g.advanceSeq(seq)
						continue
					}
					if err := g.Handler(connCtx, ev); err != nil {
						return &connOutcome{err: fmt.Errorf("qq gateway handler %s (seq %d): %w", pkt.T, seq, err)}
					}
					// Only a successful handler lets resume skip this packet.
					g.advanceSeq(seq)
				}

			default:
				g.log.Debug("qq gateway ignoring opcode", "app", g.appID, "op", pkt.Op)
			}
		}
	}
}

func (g *Gateway) heartbeatInterval(d json.RawMessage) time.Duration {
	interval := defaultHeartbeatInterval
	var hello struct {
		HeartbeatInterval flexInt64 `json:"heartbeat_interval"`
	}
	if len(d) > 0 && json.Unmarshal(d, &hello) == nil && hello.HeartbeatInterval > 0 {
		interval = int(hello.HeartbeatInterval)
	}
	return time.Duration(interval) * time.Millisecond
}

func (g *Gateway) closeOutcome(err error) *connOutcome {
	var ce *websocket.CloseError
	if errors.As(err, &ce) {
		switch ce.Code {
		case 4001, 4002, 4010, 4011, 4012, 4013, 4014, 4914, 4915:
			msg := fmt.Sprintf("qq gateway: closed with code %d", ce.Code)
			if ce.Text != "" {
				msg += ": " + ce.Text
			}
			if ce.Code == 4013 || ce.Code == 4014 {
				msg += " (invalid intent or intent not permitted: check the bot's event subscription)"
			}
			return &connOutcome{err: errors.New(msg), permanent: true}
		case 4006, 4007:
			// Invalid session / bad seq: a new IDENTIFY is required.
			g.clearSession()
		}
	}
	return &connOutcome{err: fmt.Errorf("qq gateway read: %w", err)}
}

func (g *Gateway) readLoop(ctx context.Context, conn *websocket.Conn, packets chan<- rawPacket, errs chan<- error) {
	for {
		mt, data, err := conn.ReadMessage()
		if err != nil {
			select {
			case errs <- err:
			default:
			}
			return
		}
		pkt, derr := decodeGatewayFrame(mt, data)
		if derr != nil {
			g.log.Warn("qq gateway dropping malformed frame", "app", g.appID, "bytes", len(data), "error", derr)
			continue
		}
		select {
		case packets <- pkt:
		case <-ctx.Done():
			return
		}
	}
}

func decodeGatewayFrame(messageType int, data []byte) (rawPacket, error) {
	var pkt rawPacket
	switch messageType {
	case websocket.TextMessage:
		if err := json.Unmarshal(data, &pkt); err != nil {
			return pkt, fmt.Errorf("text frame is not JSON: %w", err)
		}
		return pkt, nil

	case websocket.BinaryMessage:
		if json.Valid(data) {
			if err := json.Unmarshal(data, &pkt); err == nil {
				return pkt, nil
			}
		}
		zr, err := zlib.NewReader(bytes.NewReader(data))
		if err != nil {
			return pkt, fmt.Errorf("binary frame is neither JSON nor zlib: %w", err)
		}
		defer zr.Close()
		out, err := io.ReadAll(io.LimitReader(zr, maxGatewayInflated+1))
		if err != nil {
			return pkt, fmt.Errorf("zlib inflate failed: %w", err)
		}
		if len(out) > maxGatewayInflated {
			return pkt, fmt.Errorf("zlib frame inflates beyond %d bytes", maxGatewayInflated)
		}
		if err := json.Unmarshal(out, &pkt); err != nil {
			return pkt, fmt.Errorf("inflated frame is not JSON: %w", err)
		}
		return pkt, nil

	default:
		return pkt, fmt.Errorf("unexpected websocket message type %d", messageType)
	}
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// connState is the per-connection heartbeat/write state. Nothing here is
// shared between connections, so a late close from an old socket can never
// clear the new connection's timers.
type connState struct {
	ctx      context.Context
	conn     *websocket.Conn
	wg       *sync.WaitGroup
	failCh   chan error
	writeMu  sync.Mutex
	ackMu    sync.Mutex
	acked    bool
	ackTimer *time.Timer
	ackWait  time.Duration

	hbOnce   sync.Once
	interval time.Duration
	jitter   func() time.Duration
	getSeq   func() int64
}

func newConnState(ctx context.Context, conn *websocket.Conn, wg *sync.WaitGroup, ackWait time.Duration) *connState {
	return &connState{
		ctx:     ctx,
		conn:    conn,
		wg:      wg,
		failCh:  make(chan error, 1),
		acked:   true,
		ackWait: ackWait,
	}
}

func (cs *connState) writeJSON(v any) error {
	cs.writeMu.Lock()
	defer cs.writeMu.Unlock()
	_ = cs.conn.SetWriteDeadline(time.Now().Add(gatewayWriteTimeout))
	return cs.conn.WriteJSON(v)
}

func (cs *connState) closeGraceful(code int, reason string) {
	cs.writeMu.Lock()
	defer cs.writeMu.Unlock()
	_ = cs.conn.SetWriteDeadline(time.Now().Add(time.Second))
	_ = cs.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, reason), time.Now().Add(time.Second))
}

func (cs *connState) fail(err error) {
	select {
	case cs.failCh <- err:
	default:
	}
}

func (cs *connState) ack() {
	cs.ackMu.Lock()
	cs.acked = true
	if cs.ackTimer != nil {
		cs.ackTimer.Stop()
		cs.ackTimer = nil
	}
	cs.ackMu.Unlock()
}

// startHeartbeat starts the heartbeat loop once for this connection. It returns
// false on a duplicate HELLO.
func (cs *connState) startHeartbeat(interval time.Duration, getSeq func() int64, jitter func() time.Duration) bool {
	started := false
	cs.hbOnce.Do(func() {
		started = true
		if interval <= 0 {
			interval = time.Duration(defaultHeartbeatInterval) * time.Millisecond
		}
		cs.interval = interval
		cs.getSeq = getSeq
		cs.jitter = jitter
		cs.wg.Add(1)
		go cs.heartbeatLoop()
	})
	return started
}

func (cs *connState) heartbeatLoop() {
	defer cs.wg.Done()
	defer func() {
		cs.ackMu.Lock()
		if cs.ackTimer != nil {
			cs.ackTimer.Stop()
			cs.ackTimer = nil
		}
		cs.ackMu.Unlock()
	}()

	timer := time.NewTimer(cs.interval)
	defer timer.Stop()
	first := true
	for {
		select {
		case <-cs.ctx.Done():
			return
		case <-timer.C:
		}

		cs.ackMu.Lock()
		acked := cs.acked
		ackWait := cs.ackWait
		cs.ackMu.Unlock()
		if !acked {
			cs.fail(errors.New("qq gateway: heartbeat ACK timeout"))
			return
		}

		cs.ackMu.Lock()
		cs.acked = false
		cs.ackMu.Unlock()

		var d any
		if seq := cs.getSeq(); seq > 0 {
			d = seq
		}
		if err := cs.writeJSON(outboundPacket{Op: opHeartbeat, D: d}); err != nil {
			cs.fail(fmt.Errorf("qq gateway: heartbeat write: %w", err))
			return
		}

		if ackWait > 0 {
			cs.ackMu.Lock()
			if cs.ackTimer != nil {
				cs.ackTimer.Stop()
			}
			cs.ackTimer = time.AfterFunc(ackWait, func() {
				cs.ackMu.Lock()
				acked := cs.acked
				cs.ackMu.Unlock()
				if !acked {
					cs.fail(fmt.Errorf("qq gateway: heartbeat ACK timeout after %s", ackWait))
				}
			})
			cs.ackMu.Unlock()
		}

		wait := cs.interval
		if !first && cs.jitter != nil {
			wait += cs.jitter()
		}
		first = false
		timer.Reset(wait)
	}
}
