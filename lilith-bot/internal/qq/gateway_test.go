package qq

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"lilith-bot/internal/config"
)

type wsServer struct {
	t       *testing.T
	srv     *httptest.Server
	conns   atomic.Int32
	wg      sync.WaitGroup
	handler func(conn *websocket.Conn, n int)
}

func newWSServer(t *testing.T, handler func(conn *websocket.Conn, n int)) *wsServer {
	t.Helper()
	s := &wsServer{t: t, handler: handler}
	up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.wg.Add(1)
		defer s.wg.Done()
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade websocket: %v", err)
			return
		}
		defer conn.Close()
		s.handler(conn, int(s.conns.Add(1)))
	}))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *wsServer) URL() string {
	return "ws" + strings.TrimPrefix(s.srv.URL, "http")
}

func (s *wsServer) Count() int { return int(s.conns.Load()) }

func (s *wsServer) wait(t *testing.T) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("websocket server handlers did not finish")
	}
}

func readWSPacket(conn *websocket.Conn) (map[string]any, error) {
	_, data, err := conn.ReadMessage()
	if err != nil {
		return nil, err
	}
	var pkt map[string]any
	if err := json.Unmarshal(data, &pkt); err != nil {
		return nil, err
	}
	return pkt, nil
}

func mustReadWS(t *testing.T, conn *websocket.Conn) map[string]any {
	t.Helper()
	pkt, err := readWSPacket(conn)
	if err != nil {
		t.Errorf("server read: %v", err)
		return nil
	}
	return pkt
}

func writeWS(t *testing.T, conn *websocket.Conn, v any) bool {
	t.Helper()
	if err := conn.WriteJSON(v); err != nil {
		t.Errorf("server write: %v", err)
		return false
	}
	return true
}

func writeWSClose(t *testing.T, conn *websocket.Conn, code int, reason string) {
	t.Helper()
	_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, reason), time.Now().Add(time.Second))
}

// drainUntilClosed keeps a fake server connection alive until the client
// closes it. It records the client's close code if one arrives.
func drainUntilClosed(conn *websocket.Conn, codes chan<- int) {
	for {
		_, _, err := conn.ReadMessage()
		if err != nil {
			var ce *websocket.CloseError
			if errors.As(err, &ce) && codes != nil {
				select {
				case codes <- ce.Code:
				default:
				}
			}
			return
		}
	}
}

func makeTestGateway(t *testing.T, wsURL string, mutate func(*config.GatewayConfig)) (*Gateway, *fakeQQ) {
	t.Helper()
	tokenSrv := newFakeQQ(t, nil, "TOKEN1")
	cfg := tokenSrv.cfg()
	cfg.WebSocket = wsURL
	cfg.ReconnectMinMs = 2
	cfg.ReconnectMaxMs = 5
	if mutate != nil {
		mutate(&cfg)
	}
	auth := NewAuth(cfg, "app", "secret", quietLogger())
	g := NewGateway(cfg, auth, "app", 12345, quietLogger())
	g.jitter = func() time.Duration { return 0 }
	return g, tokenSrv
}

func startGatewayRun(t *testing.T, g *Gateway) (context.CancelFunc, <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- g.Run(ctx) }()
	t.Cleanup(cancel)
	return cancel, done
}

func waitRunDone(t *testing.T, done <-chan error, timeout time.Duration) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(timeout):
		t.Fatal("gateway Run did not return")
		return nil
	}
}

func waitValue[T any](t *testing.T, ch <-chan T, timeout time.Duration, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(timeout):
		var zero T
		t.Fatalf("timed out waiting for %s", what)
		return zero
	}
}

func waitUntil(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(3 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func mapField(t *testing.T, m map[string]any, key string) map[string]any {
	t.Helper()
	v, ok := m[key].(map[string]any)
	if !ok {
		t.Fatalf("%s is not an object: %#v", key, m[key])
	}
	return v
}

func TestGatewayIdentifyHeartbeatDispatchAndDuplicate(t *testing.T) {
	var heartbeatCount atomic.Int32
	identifyCh := make(chan map[string]any, 1)
	heartbeats := make(chan any, 16)
	closeCodes := make(chan int, 2)

	srv := newWSServer(t, func(conn *websocket.Conn, n int) {
		if !writeWS(t, conn, map[string]any{"op": 10, "d": map[string]any{"heartbeat_interval": 30}}) {
			return
		}
		identifyCh <- mustReadWS(t, conn)
		writeWS(t, conn, map[string]any{
			"op": 0, "s": 1, "t": "READY",
			"d": map[string]any{"session_id": "S1", "user": map[string]any{"id": "U"}},
		})
		dispatch := map[string]any{
			"op": 0, "id": "EV2", "s": 2, "t": "GROUP_AT_MESSAGE_CREATE",
			"d": map[string]any{"id": "M2", "group_openid": "G1", "content": "hi"},
		}
		writeWS(t, conn, dispatch)
		writeWS(t, conn, dispatch)                // duplicate s: must be ignored
		writeWS(t, conn, map[string]any{"op": 1}) // server-initiated heartbeat
		for {
			pkt, err := readWSPacket(conn)
			if err != nil {
				var ce *websocket.CloseError
				if errors.As(err, &ce) {
					closeCodes <- ce.Code
				}
				return
			}
			if pkt["op"] == float64(1) {
				heartbeatCount.Add(1)
				select {
				case heartbeats <- pkt["d"]:
				default:
				}
				writeWS(t, conn, map[string]any{"op": 11})
			}
		}
	})

	g, _ := makeTestGateway(t, srv.URL(), nil)
	events := make(chan Event, 8)
	g.Handler = func(ctx context.Context, ev Event) error {
		events <- ev
		return nil
	}
	readyCh := make(chan string, 2)
	g.OnReady = func(sessionID string) { readyCh <- sessionID }

	cancel, done := startGatewayRun(t, g)

	identify := waitValue(t, identifyCh, 2*time.Second, "IDENTIFY")
	if identify["op"] != float64(2) {
		t.Fatalf("identify op = %#v", identify["op"])
	}
	d := mapField(t, identify, "d")
	if d["token"] != "QQBot TOKEN1" || d["intents"] != float64(12345) {
		t.Fatalf("identify d = %#v", d)
	}
	shard, ok := d["shard"].([]any)
	if !ok || len(shard) != 2 || shard[0] != float64(0) || shard[1] != float64(1) {
		t.Fatalf("shard = %#v", d["shard"])
	}
	props := mapField(t, d, "properties")
	if props["$os"] != "linux" || props["$browser"] != "lilith-bot" || props["$device"] != "lilith-bot" {
		t.Fatalf("properties = %#v", props)
	}

	if session := waitValue(t, readyCh, 2*time.Second, "READY callback"); session != "S1" {
		t.Fatalf("ready session = %q", session)
	}
	ev := waitValue(t, events, 2*time.Second, "dispatch event")
	if ev.Type != "GROUP_AT_MESSAGE_CREATE" || ev.ID != "EV2" || ev.Seq != 2 {
		t.Fatalf("event = %+v", ev)
	}
	waitUntil(t, 2*time.Second, "seq advance", func() bool { return g.LastSeq() == 2 })
	waitUntil(t, time.Second, "gateway ready", func() bool { return g.IsReady() })

	// First heartbeat: the READY/dispatch sequence must already be reflected.
	hb := waitValue(t, heartbeats, 2*time.Second, "client heartbeat")
	if hb != float64(2) {
		t.Fatalf("heartbeat d = %#v, want 2", hb)
	}
	waitUntil(t, 2*time.Second, "second heartbeat", func() bool { return heartbeatCount.Load() >= 2 })

	// The duplicate dispatch with the same s must never reach the handler.
	time.Sleep(60 * time.Millisecond)
	select {
	case extra := <-events:
		t.Fatalf("duplicate dispatch reached handler: %+v", extra)
	default:
	}

	cancel()
	if err := waitRunDone(t, done, 2*time.Second); err != nil {
		t.Fatalf("Run after cancel = %v", err)
	}
	if g.IsReady() {
		t.Fatal("gateway still ready after shutdown")
	}
	select {
	case code := <-closeCodes:
		if code != 1000 {
			t.Fatalf("client close code = %d, want 1000", code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("server did not observe a close frame")
	}
	srv.wait(t)
}

func TestGatewayFirstHeartbeatUsesNullWhenNoSeq(t *testing.T) {
	identifyCh := make(chan map[string]any, 1)
	heartbeats := make(chan any, 4)
	srv := newWSServer(t, func(conn *websocket.Conn, n int) {
		writeWS(t, conn, map[string]any{"op": 10, "d": map[string]any{"heartbeat_interval": 25}})
		identifyCh <- mustReadWS(t, conn)
		for {
			pkt, err := readWSPacket(conn)
			if err != nil {
				return
			}
			if pkt["op"] == float64(1) {
				select {
				case heartbeats <- pkt["d"]:
				default:
				}
				writeWS(t, conn, map[string]any{"op": 11})
			}
		}
	})
	g, _ := makeTestGateway(t, srv.URL(), nil)
	cancel, done := startGatewayRun(t, g)
	waitValue(t, identifyCh, 2*time.Second, "IDENTIFY")
	hb := waitValue(t, heartbeats, 2*time.Second, "first heartbeat")
	if hb != nil {
		t.Fatalf("first heartbeat d = %#v, want null before READY", hb)
	}
	cancel()
	if err := waitRunDone(t, done, 2*time.Second); err != nil {
		t.Fatalf("Run = %v", err)
	}
	srv.wait(t)
}

func TestGatewayHandlerErrorReconnectsAndResumesFromProcessedSeq(t *testing.T) {
	resumeCh := make(chan map[string]any, 1)
	srv := newWSServer(t, func(conn *websocket.Conn, n int) {
		switch n {
		case 1:
			writeWS(t, conn, map[string]any{"op": 10, "d": map[string]any{"heartbeat_interval": 60000}})
			if pkt := mustReadWS(t, conn); pkt != nil && pkt["op"] != float64(2) {
				t.Errorf("connection 1 expected IDENTIFY, got %#v", pkt["op"])
			}
			writeWS(t, conn, map[string]any{"op": 0, "s": 1, "t": "READY", "d": map[string]any{"session_id": "S1"}})
			writeWS(t, conn, map[string]any{
				"op": 0, "id": "EV2", "s": 2, "t": "X",
				"d": map[string]any{"id": "M2"},
			})
			// Handler fails for this dispatch; the client must drop the socket.
			// Give the handler time to run, then close normally.
			time.Sleep(50 * time.Millisecond)
			writeWSClose(t, conn, 4000, "handler failed")
			drainUntilClosed(conn, nil)
		case 2:
			writeWS(t, conn, map[string]any{"op": 10, "d": map[string]any{"heartbeat_interval": 60000}})
			pkt := mustReadWS(t, conn)
			resumeCh <- pkt
			writeWS(t, conn, map[string]any{"op": 0, "s": 1, "t": "RESUMED", "d": ""})
			// Replay the failed dispatch; it must be delivered again.
			writeWS(t, conn, map[string]any{
				"op": 0, "id": "EV2", "s": 2, "t": "X",
				"d": map[string]any{"id": "M2"},
			})
			drainUntilClosed(conn, nil)
		default:
			t.Errorf("unexpected connection %d", n)
		}
	})

	g, _ := makeTestGateway(t, srv.URL(), nil)
	var calls atomic.Int32
	events := make(chan Event, 4)
	g.Handler = func(ctx context.Context, ev Event) error {
		if calls.Add(1) == 1 {
			return errors.New("handler failure")
		}
		events <- ev
		return nil
	}
	cancel, done := startGatewayRun(t, g)

	resume := waitValue(t, resumeCh, 2*time.Second, "RESUME")
	if resume["op"] != float64(6) {
		t.Fatalf("second connection op = %#v, want 6 (RESUME)", resume["op"])
	}
	rd := mapField(t, resume, "d")
	if rd["token"] != "QQBot TOKEN1" || rd["session_id"] != "S1" || rd["seq"] != float64(1) {
		t.Fatalf("RESUME d = %#v; seq must be READY's 1, not the failed dispatch's 2", rd)
	}
	ev := waitValue(t, events, 2*time.Second, "replayed event")
	if ev.Seq != 2 {
		t.Fatalf("replayed seq = %d", ev.Seq)
	}
	waitUntil(t, time.Second, "seq 2 after successful handler", func() bool { return g.LastSeq() == 2 })
	if calls.Load() != 2 {
		t.Fatalf("handler calls = %d, want 2", calls.Load())
	}

	cancel()
	if err := waitRunDone(t, done, 2*time.Second); err != nil {
		t.Fatalf("Run = %v", err)
	}
	srv.wait(t)
}

func TestGatewayInvalidSessionClearsStateAndReidentifies(t *testing.T) {
	secondIdentify := make(chan map[string]any, 1)
	events := make(chan Event, 4)

	srv := newWSServer(t, func(conn *websocket.Conn, n int) {
		switch n {
		case 1:
			writeWS(t, conn, map[string]any{"op": 10, "d": map[string]any{"heartbeat_interval": 60000}})
			mustReadWS(t, conn)
			writeWS(t, conn, map[string]any{"op": 0, "s": 1, "t": "READY", "d": map[string]any{"session_id": "S1"}})
			writeWS(t, conn, map[string]any{"op": 0, "id": "E2", "s": 2, "t": "X", "d": map[string]any{}})
			// Let the test observe lastSeq=2 before the invalid-session reset.
			time.Sleep(100 * time.Millisecond)
			writeWS(t, conn, map[string]any{"op": 9, "d": false})
			drainUntilClosed(conn, nil)
		case 2:
			writeWS(t, conn, map[string]any{"op": 10, "d": map[string]any{"heartbeat_interval": 60000}})
			secondIdentify <- mustReadWS(t, conn)
			drainUntilClosed(conn, nil)
		default:
			t.Errorf("unexpected connection %d", n)
		}
	})

	g, _ := makeTestGateway(t, srv.URL(), nil)
	g.Handler = func(ctx context.Context, ev Event) error {
		events <- ev
		return nil
	}
	g.OnReady = func(string) {}
	cancel, done := startGatewayRun(t, g)

	waitValue(t, events, 2*time.Second, "first dispatch")
	waitUntil(t, time.Second, "seq 2 before op9", func() bool { return g.LastSeq() == 2 })
	ident := waitValue(t, secondIdentify, 2*time.Second, "second connection IDENTIFY")
	if ident["op"] != float64(2) {
		t.Fatalf("second connection op = %#v, want IDENTIFY (2) after op9", ident["op"])
	}
	if g.LastSeq() != 0 {
		t.Fatalf("lastSeq = %d after op9, want 0", g.LastSeq())
	}
	if g.IsReady() {
		t.Fatal("gateway should not be ready after op9")
	}

	cancel()
	if err := waitRunDone(t, done, 2*time.Second); err != nil {
		t.Fatalf("Run = %v", err)
	}
	srv.wait(t)
}

func TestGatewayCloseCodeHandling(t *testing.T) {
	t.Run("4006 and 4007 clear session and identify", func(t *testing.T) {
		for _, code := range []int{4006, 4007} {
			code := code
			t.Run(strconv.Itoa(code), func(t *testing.T) {
				second := make(chan map[string]any, 1)
				srv := newWSServer(t, func(conn *websocket.Conn, n int) {
					switch n {
					case 1:
						writeWS(t, conn, map[string]any{"op": 10, "d": map[string]any{"heartbeat_interval": 60000}})
						mustReadWS(t, conn)
						writeWS(t, conn, map[string]any{"op": 0, "s": 1, "t": "READY", "d": map[string]any{"session_id": "S1"}})
						writeWSClose(t, conn, code, "bad session")
						drainUntilClosed(conn, nil)
					case 2:
						writeWS(t, conn, map[string]any{"op": 10, "d": map[string]any{"heartbeat_interval": 60000}})
						second <- mustReadWS(t, conn)
						drainUntilClosed(conn, nil)
					}
				})
				g, _ := makeTestGateway(t, srv.URL(), nil)
				cancel, done := startGatewayRun(t, g)
				ident := waitValue(t, second, 2*time.Second, "IDENTIFY after close")
				if ident["op"] != float64(2) {
					t.Fatalf("op after close %d = %#v, want IDENTIFY (2)", code, ident["op"])
				}
				if g.LastSeq() != 0 {
					t.Fatalf("lastSeq after close %d = %d, want 0", code, g.LastSeq())
				}
				cancel()
				if err := waitRunDone(t, done, 2*time.Second); err != nil {
					t.Fatalf("Run = %v", err)
				}
				srv.wait(t)
			})
		}
	})

	t.Run("4008 4009 4900 resume the existing session", func(t *testing.T) {
		for _, code := range []int{4008, 4009, 4900} {
			code := code
			t.Run(strconv.Itoa(code), func(t *testing.T) {
				resumeCh := make(chan map[string]any, 1)
				srv := newWSServer(t, func(conn *websocket.Conn, n int) {
					switch n {
					case 1:
						writeWS(t, conn, map[string]any{"op": 10, "d": map[string]any{"heartbeat_interval": 60000}})
						mustReadWS(t, conn)
						writeWS(t, conn, map[string]any{"op": 0, "s": 1, "t": "READY", "d": map[string]any{"session_id": "S1"}})
						writeWSClose(t, conn, code, "reconnect")
						drainUntilClosed(conn, nil)
					case 2:
						writeWS(t, conn, map[string]any{"op": 10, "d": map[string]any{"heartbeat_interval": 60000}})
						resumeCh <- mustReadWS(t, conn)
						drainUntilClosed(conn, nil)
					}
				})
				g, _ := makeTestGateway(t, srv.URL(), nil)
				cancel, done := startGatewayRun(t, g)
				resume := waitValue(t, resumeCh, 2*time.Second, "RESUME after close")
				if resume["op"] != float64(6) {
					t.Fatalf("op after close %d = %#v, want RESUME (6)", code, resume["op"])
				}
				rd := mapField(t, resume, "d")
				if rd["session_id"] != "S1" || rd["seq"] != float64(1) {
					t.Fatalf("RESUME d after %d = %#v", code, rd)
				}
				cancel()
				if err := waitRunDone(t, done, 2*time.Second); err != nil {
					t.Fatalf("Run = %v", err)
				}
				srv.wait(t)
			})
		}
	})

	t.Run("permanent close codes stop with an error", func(t *testing.T) {
		cases := []struct {
			code   int
			intent bool
		}{
			{4001, false}, {4002, false}, {4010, false}, {4011, false}, {4012, false},
			{4013, true}, {4014, true}, {4914, false}, {4915, false},
		}
		for _, tc := range cases {
			tc := tc
			t.Run(strconv.Itoa(tc.code), func(t *testing.T) {
				srv := newWSServer(t, func(conn *websocket.Conn, n int) {
					writeWSClose(t, conn, tc.code, "fatal")
					drainUntilClosed(conn, nil)
				})
				g, _ := makeTestGateway(t, srv.URL(), nil)
				cancel, done := startGatewayRun(t, g)
				err := waitRunDone(t, done, 2*time.Second)
				cancel()
				if err == nil {
					t.Fatalf("Run returned nil for permanent close %d", tc.code)
				}
				if !strings.Contains(err.Error(), strconv.Itoa(tc.code)) {
					t.Fatalf("error %q does not mention close code %d", err, tc.code)
				}
				if tc.intent && !strings.Contains(err.Error(), "intent") {
					t.Fatalf("4013/4014 error should explain intent permission: %q", err)
				}
				time.Sleep(20 * time.Millisecond)
				if srv.Count() != 1 {
					t.Fatalf("permanent close %d was retried: connections=%d", tc.code, srv.Count())
				}
				srv.wait(t)
			})
		}
	})
}

func TestGatewayHeartbeatAckTimeoutReconnects(t *testing.T) {
	resumeCh := make(chan map[string]any, 1)
	srv := newWSServer(t, func(conn *websocket.Conn, n int) {
		switch n {
		case 1:
			writeWS(t, conn, map[string]any{"op": 10, "d": map[string]any{"heartbeat_interval": 20}})
			mustReadWS(t, conn)
			writeWS(t, conn, map[string]any{"op": 0, "s": 1, "t": "READY", "d": map[string]any{"session_id": "S1"}})
			// Read heartbeats but never acknowledge them.
			for {
				if _, err := readWSPacket(conn); err != nil {
					return
				}
			}
		case 2:
			writeWS(t, conn, map[string]any{"op": 10, "d": map[string]any{"heartbeat_interval": 60000}})
			resumeCh <- mustReadWS(t, conn)
			drainUntilClosed(conn, nil)
		}
	})
	g, _ := makeTestGateway(t, srv.URL(), func(cfg *config.GatewayConfig) {
		cfg.HeartbeatTimeoutMs = 15
	})
	cancel, done := startGatewayRun(t, g)
	resume := waitValue(t, resumeCh, 2*time.Second, "RESUME after missing heartbeat ACK")
	if resume["op"] != float64(6) {
		t.Fatalf("op = %#v, want RESUME", resume["op"])
	}
	rd := mapField(t, resume, "d")
	if rd["session_id"] != "S1" || rd["seq"] != float64(1) {
		t.Fatalf("RESUME d = %#v", rd)
	}
	cancel()
	if err := waitRunDone(t, done, 2*time.Second); err != nil {
		t.Fatalf("Run = %v", err)
	}
	srv.wait(t)
}

func TestGatewayHandlesZlibAndInvalidBinaryFrames(t *testing.T) {
	srv := newWSServer(t, func(conn *websocket.Conn, n int) {
		writeWS(t, conn, map[string]any{"op": 10, "d": map[string]any{"heartbeat_interval": 60000}})
		mustReadWS(t, conn)
		writeWS(t, conn, map[string]any{"op": 0, "s": 1, "t": "READY", "d": map[string]any{"session_id": "S1"}})

		packet := func(seq int, typ string) []byte {
			b, _ := json.Marshal(map[string]any{
				"op": 0, "id": "E" + strconv.Itoa(seq), "s": seq, "t": typ,
				"d": map[string]any{"hello": "world", "n": seq},
			})
			return b
		}

		var buf bytes.Buffer
		zw := zlib.NewWriter(&buf)
		_, _ = zw.Write(packet(2, "ZLIB_EVENT"))
		_ = zw.Close()
		_ = conn.WriteMessage(websocket.BinaryMessage, buf.Bytes())

		_ = conn.WriteMessage(websocket.BinaryMessage, []byte("not json and not zlib"))
		_ = conn.WriteMessage(websocket.BinaryMessage, packet(3, "BINARY_JSON"))
		_ = conn.WriteMessage(websocket.TextMessage, packet(4, "TEXT_EVENT"))
		drainUntilClosed(conn, nil)
	})

	g, _ := makeTestGateway(t, srv.URL(), nil)
	events := make(chan Event, 8)
	g.Handler = func(ctx context.Context, ev Event) error {
		events <- ev
		return nil
	}
	cancel, done := startGatewayRun(t, g)

	first := waitValue(t, events, 2*time.Second, "zlib event")
	second := waitValue(t, events, 2*time.Second, "binary JSON event")
	third := waitValue(t, events, 2*time.Second, "text event")
	if first.Type != "ZLIB_EVENT" || first.Seq != 2 || second.Type != "BINARY_JSON" || second.Seq != 3 || third.Type != "TEXT_EVENT" || third.Seq != 4 {
		t.Fatalf("events = %+v / %+v / %+v", first, second, third)
	}
	if !strings.Contains(string(first.Data), `"hello":"world"`) {
		t.Fatalf("first event data = %s", first.Data)
	}
	waitUntil(t, time.Second, "seq 4", func() bool { return g.LastSeq() == 4 })

	cancel()
	if err := waitRunDone(t, done, 2*time.Second); err != nil {
		t.Fatalf("Run = %v", err)
	}
	srv.wait(t)
}

func TestGatewayContextCancellationDoesNotReconnect(t *testing.T) {
	t.Run("pre-cancelled context never dials", func(t *testing.T) {
		srv := newWSServer(t, func(conn *websocket.Conn, n int) {
			t.Errorf("connection %d should not be attempted with a cancelled context", n)
		})
		g, _ := makeTestGateway(t, srv.URL(), nil)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := g.Run(ctx); err != nil {
			t.Fatalf("Run with cancelled ctx = %v", err)
		}
		if srv.Count() != 0 {
			t.Fatalf("connections = %d, want 0", srv.Count())
		}
		srv.wait(t)
	})

	t.Run("cancel during backoff stops reconnect", func(t *testing.T) {
		connCh := make(chan struct{}, 4)
		srv := newWSServer(t, func(conn *websocket.Conn, n int) {
			select {
			case connCh <- struct{}{}:
			default:
			}
			_ = conn.Close()
		})
		g, _ := makeTestGateway(t, srv.URL(), func(cfg *config.GatewayConfig) {
			cfg.ReconnectMinMs = 250
			cfg.ReconnectMaxMs = 250
		})
		cancel, done := startGatewayRun(t, g)
		waitValue(t, connCh, 2*time.Second, "first connection")
		cancel()
		if err := waitRunDone(t, done, time.Second); err != nil {
			t.Fatalf("Run = %v", err)
		}
		time.Sleep(320 * time.Millisecond)
		if srv.Count() != 1 {
			t.Fatalf("connections after backoff cancellation = %d, want 1", srv.Count())
		}
		srv.wait(t)
	})

	t.Run("max reconnect attempts is enforced", func(t *testing.T) {
		srv := newWSServer(t, func(conn *websocket.Conn, n int) {
			_ = conn.Close()
		})
		g, _ := makeTestGateway(t, srv.URL(), func(cfg *config.GatewayConfig) {
			cfg.ReconnectMinMs = 2
			cfg.ReconnectMaxMs = 3
			cfg.MaxReconnectAttempts = 2
		})
		cancel, done := startGatewayRun(t, g)
		err := waitRunDone(t, done, 2*time.Second)
		cancel()
		if err == nil {
			t.Fatal("Run should fail after max reconnect attempts")
		}
		if !strings.Contains(err.Error(), "gave up") {
			t.Fatalf("error = %v", err)
		}
		if srv.Count() != 3 {
			t.Fatalf("connections = %d, want 3 (initial + 2 retries)", srv.Count())
		}
		srv.wait(t)
	})
}

func TestGatewayStatus(t *testing.T) {
	readyCh := make(chan struct{}, 1)
	release := make(chan struct{})
	srv := newWSServer(t, func(conn *websocket.Conn, n int) {
		writeWS(t, conn, map[string]any{"op": 10, "d": map[string]any{"heartbeat_interval": 60000}})
		mustReadWS(t, conn)
		writeWS(t, conn, map[string]any{"op": 0, "s": 7, "t": "READY", "d": map[string]any{"session_id": "S"}})
		select {
		case readyCh <- struct{}{}:
		default:
		}
		<-release
		drainUntilClosed(conn, nil)
	})
	g, _ := makeTestGateway(t, srv.URL(), nil)
	// OnReady runs before the READY packet's s is visible? It is stored first.
	g.OnReady = func(string) { close(release) }
	cancel, done := startGatewayRun(t, g)
	waitValue(t, readyCh, 2*time.Second, "READY")
	waitUntil(t, time.Second, "status ready", func() bool { ready, _, _ := g.Status(); return ready })
	ready, lastSeq, reconnects := g.Status()
	if !ready || lastSeq != 7 || reconnects != 0 {
		t.Fatalf("Status = %v/%d/%d", ready, lastSeq, reconnects)
	}
	cancel()
	if err := waitRunDone(t, done, 2*time.Second); err != nil {
		t.Fatalf("Run = %v", err)
	}
	srv.wait(t)
}
