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

func TestMarkdownFallbackUsesPlainLayoutWithoutDuplicate(t *testing.T) {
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
	conv := model.Conversation{BotID: "b", Kind: model.KindGroup, ID: "g-plain"}
	_ = st.PassiveSeen(ctx, "m-plain", conv.Key(), time.Now().Add(time.Hour), 5)
	payload := Payload{
		TurnKey: "t-plain", TriggerKey: "k-plain", MsgID: "m-plain", Final: true, PassiveOnly: true,
		Text: "# 标题\n**结果**", PlainText: "标题\n结果", ForceMarkdown: true,
	}
	sum, err := s.Send(ctx, conv, payload)
	if err != nil || sum.Sent != 1 || sum.Duplicates != 0 {
		t.Fatalf("send: %+v %v", sum, err)
	}
	reqs := f.requests()
	if len(reqs) != 2 {
		t.Fatalf("fallback requests: %d %+v", len(reqs), reqs)
	}
	if reqs[0].Body["msg_type"].(float64) != 2 || reqs[1].Body["msg_type"].(float64) != 0 {
		t.Fatalf("fallback types: %+v", reqs)
	}
	md, _ := reqs[0].Body["markdown"].(map[string]any)
	if md["content"] != payload.Text {
		t.Fatalf("markdown body: %#v", reqs[0].Body)
	}
	if reqs[1].Body["content"] != payload.PlainText {
		t.Fatalf("plain fallback body: %#v", reqs[1].Body)
	}
	if reqs[0].Body["msg_id"] != reqs[1].Body["msg_id"] || reqs[0].Body["msg_seq"] != reqs[1].Body["msg_seq"] {
		t.Fatalf("fallback changed passive seq: %+v %+v", reqs[0].Body, reqs[1].Body)
	}
	dup, err := s.Send(ctx, conv, payload)
	if err != nil || dup.Sent != 0 || dup.Duplicates != 1 {
		t.Fatalf("replay: %+v %v", dup, err)
	}
	if len(f.requests()) != 2 {
		t.Fatalf("replay sent duplicate messages: %+v", f.requests())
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

func TestBuildMessageFailureRollsBackFreshPassiveSeq(t *testing.T) {
	s, f, st, _ := newTestSender(t, nil)
	s.SetRetries(1)
	ctx := context.Background()
	conv := model.Conversation{BotID: "b", Kind: model.KindGroup, ID: "g-upload"}
	_ = st.PassiveSeen(ctx, "m-upload", conv.Key(), time.Now().Add(time.Hour), 5)
	img := []byte("\x89PNG\r\n\x1a\nfakepng")
	f.hook = func(n int, r fakeReq) (int, string, bool) {
		if strings.HasSuffix(r.Path, "/files") {
			return 400, `{"err_code":10000,"message":"upload rejected"}`, true
		}
		return 0, "", false
	}
	_, err := s.Send(ctx, conv, Payload{
		TurnKey: "t-upload", TriggerKey: "k-upload", MsgID: "m-upload", PassiveOnly: true,
		ImageData: img, ImageName: "arcade.png", ImageContentType: "image/png",
	})
	if err == nil {
		t.Fatal("upload failure was not returned")
	}
	if n, _ := st.PassiveCount(ctx, "m-upload"); n != 0 {
		t.Fatalf("fresh upload failure leaked passive seq: %d", n)
	}
	row, ok, err := st.OutboxGet(ctx, "t-upload", s.elementHash(conv, element{kind: "image", imageData: img}))
	if err != nil || !ok || row.Status != "failed" || row.MsgSeq != 1 {
		t.Fatalf("image outbox row: ok=%v row=%+v err=%v", ok, row, err)
	}
	sum, err := s.Send(ctx, conv, Payload{
		TurnKey: "t-upload", TriggerKey: "k-upload", MsgID: "m-upload", Final: true,
		PassiveOnly: true, Text: "回退文本", ForceText: true,
	})
	if err != nil || sum.Sent != 1 {
		t.Fatalf("fallback text: sum=%+v err=%v", sum, err)
	}
	reqs := f.requests()
	if len(reqs) != 2 || !strings.HasSuffix(reqs[0].Path, "/files") || !strings.HasSuffix(reqs[1].Path, "/messages") {
		t.Fatalf("requests: %+v", reqs)
	}
	body := reqs[1].Body
	if body["content"] != "回退文本" || body["msg_id"] != "m-upload" || body["msg_seq"].(float64) != 1 {
		t.Fatalf("fallback reused wrong route: %+v", body)
	}
	if n, _ := st.PassiveCount(ctx, "m-upload"); n != 1 {
		t.Fatalf("fallback passive count = %d, want 1", n)
	}
}

func TestPendingRetryBuildFailureDoesNotRollbackSeq(t *testing.T) {
	s, f, st, _ := newTestSender(t, nil)
	s.SetRetries(1)
	ctx := context.Background()
	conv := model.Conversation{BotID: "b", Kind: model.KindGroup, ID: "g-retry-build"}
	_ = st.PassiveSeen(ctx, "m-retry-build", conv.Key(), time.Now().Add(time.Hour), 5)
	img := []byte("\x89PNG\r\n\x1a\nfakepng")
	var files, messages int
	f.hook = func(n int, r fakeReq) (int, string, bool) {
		switch {
		case strings.HasSuffix(r.Path, "/files"):
			files++
			if files > 1 {
				return 400, `{"err_code":10000,"message":"upload rejected on retry"}`, true
			}
			return 0, "", false
		case strings.HasSuffix(r.Path, "/messages"):
			messages++
			if messages == 1 {
				return 500, `{"message":"temporary failure"}`, true
			}
		}
		return 0, "", false
	}
	_, err := s.Send(ctx, conv, Payload{
		TurnKey: "t-retry-build", TriggerKey: "k", MsgID: "m-retry-build", PassiveOnly: true,
		ImageData: img, ImageName: "arcade.png", ImageContentType: "image/png",
	})
	if err == nil {
		t.Fatal("retry upload failure was not returned")
	}
	if n, _ := st.PassiveCount(ctx, "m-retry-build"); n != 1 {
		t.Fatalf("pending image seq rolled back after ambiguous attempt: %d", n)
	}
	row, ok, err := st.OutboxGet(ctx, "t-retry-build", s.elementHash(conv, element{kind: "image", imageData: img}))
	if err != nil || !ok || row.Status != "pending" || row.MsgSeq != 1 {
		t.Fatalf("pending image row: ok=%v row=%+v err=%v", ok, row, err)
	}
	sum, err := s.Send(ctx, conv, Payload{
		TurnKey: "t-retry-text", TriggerKey: "k", MsgID: "m-retry-build", Final: true,
		PassiveOnly: true, Text: "回退文本", ForceText: true,
	})
	if err != nil || sum.Sent != 1 {
		t.Fatalf("fallback text: sum=%+v err=%v", sum, err)
	}
	reqs := f.requests()
	if len(reqs) != 4 || reqs[3].Body["msg_seq"].(float64) != 2 || reqs[3].Body["content"] != "回退文本" {
		t.Fatalf("fallback after pending image: %+v", reqs)
	}
}

func TestAmbiguousThenDefiniteFailureKeepsSeqPending(t *testing.T) {
	s, f, st, _ := newTestSender(t, nil)
	s.SetRetries(1)
	ctx := context.Background()
	conv := model.Conversation{BotID: "b", Kind: model.KindGroup, ID: "g-ambiguous"}
	_ = st.PassiveSeen(ctx, "m-ambiguous", conv.Key(), time.Now().Add(time.Hour), 5)
	attempts := 0
	f.hook = func(n int, r fakeReq) (int, string, bool) {
		if strings.HasSuffix(r.Path, "/messages") {
			attempts++
			if attempts == 1 {
				return 500, `{"message":"temporary failure"}`, true
			}
			if attempts == 2 {
				return 400, `{"err_code":40034011,"message":"bad request"}`, true
			}
		}
		return 0, "", false
	}
	_, err := s.Send(ctx, conv, Payload{
		TurnKey: "t-ambiguous", TriggerKey: "k", MsgID: "m-ambiguous", Final: true,
		PassiveOnly: true, Text: "retry", ForceText: true,
	})
	if err == nil {
		t.Fatal("failure was not returned")
	}
	if n, _ := st.PassiveCount(ctx, "m-ambiguous"); n != 1 {
		t.Fatalf("ambiguous retry rolled back passive seq: %d", n)
	}
	row, ok, err := st.OutboxGet(ctx, "t-ambiguous", s.elementHash(conv, element{kind: "text", text: "retry"}))
	if err != nil || !ok || row.Status != "pending" || row.MsgSeq != 1 {
		t.Fatalf("outbox row: ok=%v row=%+v err=%v", ok, row, err)
	}
	reqs := f.requests()
	if len(reqs) != 2 || reqs[0].Body["msg_seq"].(float64) != 1 || reqs[1].Body["msg_seq"].(float64) != 1 {
		t.Fatalf("retry did not reuse passive seq: %+v", reqs)
	}
	sum, err := s.Send(ctx, conv, Payload{
		TurnKey: "t-ambiguous-fallback", TriggerKey: "k", MsgID: "m-ambiguous", Final: true,
		PassiveOnly: true, Text: "fallback", ForceText: true,
	})
	if err != nil || sum.Sent != 1 {
		t.Fatalf("fallback: %+v %v", sum, err)
	}
	reqs = f.requests()
	if len(reqs) != 3 || reqs[2].Body["msg_seq"].(float64) != 2 {
		t.Fatalf("fallback reused ambiguous seq: %+v", reqs)
	}
}

func TestPassiveOnlyNeverFallsBackActive(t *testing.T) {
	s, f, st, _ := newTestSender(t, func(c *config.Config) {
		*c.Outbound.ActiveFallback = true
	})
	ctx := context.Background()
	conv := model.Conversation{BotID: "b", Kind: model.KindGroup, ID: "g-passive"}
	_ = st.PassiveSeen(ctx, "m-limit", conv.Key(), time.Now().Add(time.Hour), 1)
	_ = st.PassiveSeen(ctx, "m-reject", conv.Key(), time.Now().Add(time.Hour), 5)
	f.hook = func(n int, r fakeReq) (int, string, bool) {
		if strings.HasSuffix(r.Path, "/messages") && r.Body["msg_id"] == "m-reject" {
			return 400, `{"err_code":40034128,"message":"passive exhausted"}`, true
		}
		return 0, "", false
	}

	sum, err := s.Send(ctx, conv, Payload{
		TurnKey: "p1", TriggerKey: "k1", MsgID: "m-limit", Final: true,
		PassiveOnly: true, Text: "one", ForceText: true,
	})
	if err != nil || sum.Sent != 1 {
		t.Fatalf("first passive send: %+v %v", sum, err)
	}
	_, err = s.Send(ctx, conv, Payload{
		TurnKey: "p2", TriggerKey: "k2", MsgID: "m-limit", Final: true,
		PassiveOnly: true, Text: "two", ForceText: true,
	})
	if err == nil {
		t.Fatal("passive-only exceeded quota without error")
	}
	_, err = s.Send(ctx, conv, Payload{
		TurnKey: "p-empty", TriggerKey: "k-empty", PassiveOnly: true, Final: true, Text: "no id", ForceText: true,
	})
	if err == nil {
		t.Fatal("passive-only without msg_id succeeded")
	}
	_, err = s.Send(ctx, conv, Payload{
		TurnKey: "p-reject", TriggerKey: "k-reject", MsgID: "m-reject", Final: true,
		PassiveOnly: true, Text: "rejected", ForceText: true,
	})
	if err == nil {
		t.Fatal("passive-exhausted API error did not fail")
	}
	reqs := f.requests()
	if len(reqs) != 2 {
		t.Fatalf("passive-only sent extra/active requests: %+v", reqs)
	}
	for _, r := range reqs {
		if r.Body["msg_id"] == nil || r.Body["msg_seq"] == nil {
			t.Fatalf("passive-only request missing passive fields: %+v", r.Body)
		}
	}
	if n, _ := st.PassiveCount(ctx, "m-reject"); n != 0 {
		t.Fatalf("definite passive rejection leaked seq: %d", n)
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
