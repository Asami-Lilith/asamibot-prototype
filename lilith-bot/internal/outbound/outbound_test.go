package outbound

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"lilith-bot/internal/config"
	"lilith-bot/internal/model"
	"lilith-bot/internal/qq"
	"lilith-bot/internal/store"
)

type fakeQQ struct {
	srv  *httptest.Server
	mu   sync.Mutex
	reqs []fakeReq
	// hook returns (status, body, handled). handled=false uses default success.
	hook func(n int, r fakeReq) (int, string, bool)
}

type fakeReq struct {
	Method string
	Path   string
	Raw    string
	Body   map[string]any
}

func newFakeQQ(t *testing.T) *fakeQQ {
	t.Helper()
	f := &fakeQQ{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/token" || strings.HasSuffix(r.URL.Path, "getAppAccessToken") {
			_, _ = w.Write([]byte(`{"access_token":"test-token","expires_in":7200}`))
			return
		}
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		f.mu.Lock()
		f.reqs = append(f.reqs, fakeReq{Method: r.Method, Path: r.URL.Path, Raw: string(raw), Body: body})
		n := len(f.reqs)
		hook := f.hook
		f.mu.Unlock()
		if hook != nil {
			if status, resp, handled := hook(n, fakeReq{Method: r.Method, Path: r.URL.Path, Raw: string(raw), Body: body}); handled {
				w.WriteHeader(status)
				_, _ = w.Write([]byte(resp))
				return
			}
		}
		if strings.HasSuffix(r.URL.Path, "/files") {
			_, _ = w.Write([]byte(`{"file_uuid":"fu","file_info":"FILEINFO","ttl":300}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"qq-out-` + jsonNumber(n) + `"}`))
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func jsonNumber(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func (f *fakeQQ) requests() []fakeReq {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fakeReq(nil), f.reqs...)
}

func newTestSender(t *testing.T, tweak func(*config.Config)) (*Sender, *fakeQQ, *store.Store, *config.Config) {
	t.Helper()
	cfg := config.Defaults()
	cfg.DataDir = t.TempDir()
	if tweak != nil {
		tweak(&cfg)
	}
	f := newFakeQQ(t)
	cfg.Gateway.APIBase = f.srv.URL
	cfg.Gateway.TokenURL = f.srv.URL + "/token"
	cfg.Gateway.UserAgent = "outbound-test"
	cfg.Gateway.SendTimeoutMs = 3000
	cfg.Gateway.TokenTimeoutMs = 3000
	st, err := store.Open(filepath.Join(cfg.DataDir, "state.db"), "b", store.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	lg := slog.New(slog.NewTextHandler(io.Discard, nil))
	api := qq.NewAPI(cfg.Gateway, "app", "secret", lg)
	s := New(api, st, cfg.Outbound, cfg.Markdown, lg)
	s.SetRetries(2)
	return s, f, st, &cfg
}

func TestSplitTextHardBound(t *testing.T) {
	// Regression: a newline near the end used to produce a chunk > max.
	text := strings.Repeat(strings.Repeat("a", 1999)+"\n", 3)
	chunks, tail := SplitText(text, 3000, 5)
	if tail != "" {
		t.Fatalf("unexpected tail for 6k text: %d", len(tail))
	}
	total := 0
	for i, c := range chunks {
		if n := len([]rune(c)); n > 3000 {
			t.Fatalf("chunk %d is %d runes (limit 3000)", i, n)
		}
		total += len([]rune(c))
	}
	if total == 0 || len(chunks) < 2 || len(chunks) > 5 {
		t.Fatalf("chunks: %d", len(chunks))
	}
	chunks, tail = SplitText(strings.Repeat("字", 4500), 2000, 2)
	if len(chunks) != 2 || len([]rune(chunks[1])) > 2000 || len([]rune(tail)) != 500 {
		t.Fatalf("split: chunks=%d tail=%d", len(chunks), len([]rune(tail)))
	}
}

func TestSendPassiveQuotaAndDedupe(t *testing.T) {
	s, f, st, _ := newTestSender(t, nil)
	ctx := context.Background()
	conv := model.Conversation{BotID: "b", Kind: model.KindGroup, ID: "g1"}
	_ = st.PassiveSeen(ctx, "m1", conv.Key(), time.Now().Add(time.Hour), 5)
	p := Payload{TurnKey: "turn1", TriggerKey: "k1", MsgID: "m1", Final: true, Text: "hello"}
	sum, err := s.Send(ctx, conv, p)
	if err != nil || sum.Sent != 1 {
		t.Fatalf("send: %+v %v", sum, err)
	}
	reqs := f.requests()
	if len(reqs) != 1 || reqs[0].Path != "/v2/groups/g1/messages" {
		t.Fatalf("requests: %+v", reqs)
	}
	b := reqs[0].Body
	if b["content"] != "hello" || b["msg_id"] != "m1" || b["msg_seq"].(float64) != 1 || b["msg_type"].(float64) != 0 {
		t.Fatalf("body: %+v", b)
	}
	// Same turn+content is idempotent: no second HTTP request, no duplicate
	// history row.
	sum2, err := s.Send(ctx, conv, p)
	if err != nil || sum2.Sent != 0 || sum2.Duplicates != 1 || len(f.requests()) != 1 {
		t.Fatalf("duplicate: %+v %v reqs=%d", sum2, err, len(f.requests()))
	}
	hist, _ := st.RecentHistory(ctx, conv.Key(), 10)
	if len(hist) != 1 || !hist[0].Outbound || !strings.Contains(string(hist[0].Meta), `"final":true`) {
		// terminal is a column, meta final is true
		t.Fatalf("history: %+v", hist)
	}
	if ok, _ := st.HasTerminalAnswer(ctx, "k1"); !ok {
		t.Fatal("terminal answer not recorded")
	}
	// Second message consumes seq 2 and is not final.
	sum3, err := s.Send(ctx, conv, Payload{TurnKey: "turn1", TriggerKey: "k1", MsgID: "m1", Final: false, Text: "another"})
	if err != nil || sum3.Sent != 1 {
		t.Fatalf("second: %+v %v", sum3, err)
	}
	reqs = f.requests()
	if len(reqs) != 2 || reqs[1].Body["msg_seq"].(float64) != 2 {
		t.Fatalf("second seq: %+v", reqs)
	}
}

func TestC2CPassiveLimitFourAndActiveFallback(t *testing.T) {
	s, f, st, _ := newTestSender(t, func(c *config.Config) {
		*c.Outbound.ActiveFallback = true
	})
	ctx := context.Background()
	conv := model.Conversation{BotID: "b", Kind: model.KindC2C, ID: "u1"}
	_ = st.PassiveSeen(ctx, "m2", conv.Key(), time.Now().Add(time.Hour), 4)
	for i := 1; i <= 5; i++ {
		_, err := s.Send(ctx, conv, Payload{TurnKey: "t", TriggerKey: "k", MsgID: "m2", Final: false, Text: "msg-" + strconvItoa(i)})
		if err != nil {
			t.Fatalf("send %d: %v", i, err)
		}
	}
	reqs := f.requests()
	if len(reqs) != 5 {
		t.Fatalf("requests: %d", len(reqs))
	}
	for i, r := range reqs {
		if r.Path != "/v2/users/u1/messages" {
			t.Fatalf("path: %s", r.Path)
		}
		if i < 4 {
			if r.Body["msg_id"] != "m2" || r.Body["msg_seq"].(float64) != float64(i+1) {
				t.Fatalf("req %d body: %+v", i, r.Body)
			}
		} else {
			if _, ok := r.Body["msg_id"]; ok {
				t.Fatalf("5th request should be active, got: %+v", r.Body)
			}
			if _, ok := r.Body["msg_seq"]; ok {
				t.Fatalf("active request should not have msg_seq: %+v", r.Body)
			}
		}
	}
}

func TestMarkdownFallbackToText(t *testing.T) {
	s, f, st, _ := newTestSender(t, func(c *config.Config) {
		*c.Markdown.Enabled = true
	})
	f.hook = func(n int, r fakeReq) (int, string, bool) {
		if r.Body["msg_type"].(float64) == 2 {
			return 400, `{"err_code":40034011,"message":"invalid markdown"}`, true
		}
		return 0, "", false
	}
	ctx := context.Background()
	conv := model.Conversation{BotID: "b", Kind: model.KindGroup, ID: "g2"}
	_ = st.PassiveSeen(ctx, "m3", conv.Key(), time.Now().Add(time.Hour), 5)
	sum, err := s.Send(ctx, conv, Payload{TurnKey: "t", TriggerKey: "k", MsgID: "m3", Final: true, Text: "**bold** answer"})
	if err != nil || sum.Sent != 1 {
		t.Fatalf("send: %+v %v", sum, err)
	}
	reqs := f.requests()
	if len(reqs) != 2 || reqs[0].Body["msg_type"].(float64) != 2 || reqs[1].Body["msg_type"].(float64) != 0 {
		t.Fatalf("fallback requests: %+v", reqs)
	}
	if reqs[0].Body["msg_id"] != reqs[1].Body["msg_id"] || reqs[0].Body["msg_seq"] != reqs[1].Body["msg_seq"] {
		t.Fatalf("fallback changed passive seq: %+v %+v", reqs[0].Body, reqs[1].Body)
	}
}

func TestRetryReusesSeqAndDuplicateIsIdempotent(t *testing.T) {
	s, f, st, _ := newTestSender(t, nil)
	ctx := context.Background()
	conv := model.Conversation{BotID: "b", Kind: model.KindGroup, ID: "g3"}
	_ = st.PassiveSeen(ctx, "m4", conv.Key(), time.Now().Add(time.Hour), 5)
	var seen int
	f.hook = func(n int, r fakeReq) (int, string, bool) {
		seen++
		if seen == 1 {
			return 500, `{"message":"temporary"}`, true
		}
		return 0, "", false
	}
	sum, err := s.Send(ctx, conv, Payload{TurnKey: "t", TriggerKey: "k", MsgID: "m4", Final: true, Text: "retry me"})
	if err != nil || sum.Sent != 1 {
		t.Fatalf("retry: %+v %v", sum, err)
	}
	reqs := f.requests()
	if len(reqs) != 2 || reqs[0].Body["msg_seq"] != reqs[1].Body["msg_seq"] || reqs[0].Body["msg_id"] != reqs[1].Body["msg_id"] {
		t.Fatalf("retry changed seq: %+v", reqs)
	}
	// A fresh turn whose send returns the platform duplicate code is treated
	// as already delivered and does not fan out further requests.
	_ = st.PassiveSeen(ctx, "m5", conv.Key(), time.Now().Add(time.Hour), 5)
	f.hook = func(n int, r fakeReq) (int, string, bool) {
		return 400, `{"err_code":40054005,"message":"duplicate"}`, true
	}
	before := len(f.requests())
	sum, err = s.Send(ctx, conv, Payload{TurnKey: "t2", TriggerKey: "k2", MsgID: "m5", Final: true, Text: "already"})
	if err != nil || len(f.requests()) != before+1 {
		t.Fatalf("duplicate handling: %+v %v reqs=%d", sum, err, len(f.requests())-before)
	}
	if sum.Duplicates != 1 {
		t.Fatalf("duplicate not counted: %+v", sum)
	}
}

func TestSendImageUploadPath(t *testing.T) {
	s, f, st, _ := newTestSender(t, nil)
	ctx := context.Background()
	conv := model.Conversation{BotID: "b", Kind: model.KindGroup, ID: "g4"}
	_ = st.PassiveSeen(ctx, "m6", conv.Key(), time.Now().Add(time.Hour), 5)
	// Minimal PNG signature is enough for the fake upload path (no image
	// validation happens in outbound/tools caller).
	img := []byte("\x89PNG\r\n\x1a\nfakepng")
	sum, err := s.Send(ctx, conv, Payload{TurnKey: "t", TriggerKey: "k", MsgID: "m6", Final: true, ImageData: img, ImageName: "x.png", ImageContentType: "image/png", Caption: "look"})
	if err != nil || sum.Sent < 2 {
		t.Fatalf("image send: %+v %v", sum, err)
	}
	reqs := f.requests()
	var files, media, texts int
	for _, r := range reqs {
		switch {
		case strings.HasSuffix(r.Path, "/files"):
			files++
			if r.Body["file_type"].(float64) != 1 || r.Body["file_name"] != "x.png" || r.Body["srv_send_msg"] != false || r.Body["file_data"] == "" {
				t.Fatalf("upload body: %+v", r.Body)
			}
		default:
			if r.Body["msg_type"].(float64) == 7 {
				media++
				mediaBody := r.Body["media"].(map[string]any)
				if mediaBody["file_info"] != "FILEINFO" {
					t.Fatalf("media body: %+v", r.Body)
				}
			} else {
				texts++
			}
		}
	}
	if files != 1 || media != 1 || texts != 1 {
		t.Fatalf("expected caption+upload+media, got files=%d media=%d texts=%d reqs=%+v", files, media, texts, reqs)
	}
}

func TestPassiveExhaustedFallsBackActiveWithoutSeq(t *testing.T) {
	s, f, st, _ := newTestSender(t, nil)
	ctx := context.Background()
	conv := model.Conversation{BotID: "b", Kind: model.KindGroup, ID: "g5"}
	// msg id is valid but has zero quota: sender should fall back to active.
	_ = st.PassiveSeen(ctx, "m7", conv.Key(), time.Now().Add(time.Hour), 0)
	_, err := s.Send(ctx, conv, Payload{TurnKey: "t", TriggerKey: "k", MsgID: "m7", Final: true, Text: "active fallback"})
	if err != nil {
		t.Fatal(err)
	}
	reqs := f.requests()
	if len(reqs) != 1 || reqs[0].Body["msg_id"] != nil {
		t.Fatalf("expected active fallback: %+v", reqs)
	}
}

func strconvItoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	return string(b)
}
