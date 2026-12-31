package qq

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/md5"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"lilith-bot/internal/model"
)

func TestSendMessageGroupTextRequest(t *testing.T) {
	f := newFakeQQ(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		if r.Method != http.MethodPost || r.URL.Path != "/v2/groups/G1/messages" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if got := r.Header.Get("Authorization"); got != "QQBot TOKEN1" {
			t.Errorf("Authorization = %q", got)
		}
		if got := r.Header.Get("User-Agent"); got != "lilith-test/1.0" {
			t.Errorf("User-Agent = %q", got)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q", got)
		}
		writeJSON(w, http.StatusOK, `{"id":"MSG123","timestamp":"2026-01-01T00:00:00+08:00","ext_info":{"ref_idx":"R"}}`)
	})
	api := f.newAPI()
	res, err := api.SendMessage(context.Background(), Message{
		Kind: model.KindGroup, Target: "G1", Text: "hi", MsgID: "IN1",
	})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if res.MessageID != "MSG123" {
		t.Fatalf("MessageID = %q", res.MessageID)
	}
	if len(res.Raw) == 0 {
		t.Fatal("Raw response is empty")
	}
	reqs := f.apiRequests()
	if len(reqs) != 1 {
		t.Fatalf("api requests = %d", len(reqs))
	}
	body := decodeBodyMap(t, reqs[0].Body)
	if body["msg_type"] != float64(0) {
		t.Fatalf("msg_type = %#v", body["msg_type"])
	}
	if body["content"] != "hi" {
		t.Fatalf("content = %#v", body["content"])
	}
	if body["msg_id"] != "IN1" {
		t.Fatalf("msg_id = %#v", body["msg_id"])
	}
	if body["msg_seq"] != float64(1) {
		t.Fatalf("msg_seq = %#v (default should be 1)", body["msg_seq"])
	}
	if _, ok := body["event_id"]; ok {
		t.Fatalf("unexpected event_id: %#v", body["event_id"])
	}
}

func TestSendMessageGroupAndC2CVariants(t *testing.T) {
	type checkFn func(t *testing.T, body map[string]any)
	cases := []struct {
		name     string
		msg      Message
		wantPath string
		check    checkFn
	}{
		{
			name:     "group markdown with explicit seq",
			msg:      Message{Kind: model.KindGroup, Target: "G1", MsgType: 2, Markdown: "# hi", MsgID: "IN1", MsgSeq: 2},
			wantPath: "/v2/groups/G1/messages",
			check: func(t *testing.T, body map[string]any) {
				if body["msg_type"] != float64(2) {
					t.Fatalf("msg_type = %#v", body["msg_type"])
				}
				md, ok := body["markdown"].(map[string]any)
				if !ok || md["content"] != "# hi" {
					t.Fatalf("markdown = %#v", body["markdown"])
				}
				if _, ok := body["content"]; ok {
					t.Fatal("markdown message must not carry content")
				}
				if body["msg_seq"] != float64(2) {
					t.Fatalf("msg_seq = %#v", body["msg_seq"])
				}
			},
		},
		{
			name:     "c2c active text omits ids",
			msg:      Message{Kind: model.KindC2C, Target: "U1", Text: "hello"},
			wantPath: "/v2/users/U1/messages",
			check: func(t *testing.T, body map[string]any) {
				if body["msg_type"] != float64(0) || body["content"] != "hello" {
					t.Fatalf("body = %#v", body)
				}
				for _, key := range []string{"msg_id", "msg_seq", "event_id"} {
					if _, ok := body[key]; ok {
						t.Fatalf("active message unexpectedly has %s", key)
					}
				}
			},
		},
		{
			name:     "c2c media",
			msg:      Message{Kind: model.KindC2C, Target: "U1", MsgType: 7, MediaFileInfo: "FILEINFO"},
			wantPath: "/v2/users/U1/messages",
			check: func(t *testing.T, body map[string]any) {
				if body["msg_type"] != float64(7) {
					t.Fatalf("msg_type = %#v", body["msg_type"])
				}
				media, ok := body["media"].(map[string]any)
				if !ok || media["file_info"] != "FILEINFO" {
					t.Fatalf("media = %#v", body["media"])
				}
				if _, ok := body["msg_id"]; ok {
					t.Fatal("active media must not carry msg_id")
				}
			},
		},
		{
			name: "group card with event_id",
			msg: Message{Kind: model.KindGroup, Target: "G1", MsgType: 8, EventID: "EV1",
				Card: &Card{Type: "tuwen", Content: CardContent{
					Title: "t", Description: "d", URL: "https://example.com/a", PicURL: "https://example.com/p.png",
				}}},
			wantPath: "/v2/groups/G1/messages",
			check: func(t *testing.T, body map[string]any) {
				if body["msg_type"] != float64(8) {
					t.Fatalf("msg_type = %#v", body["msg_type"])
				}
				card, ok := body["card"].(map[string]any)
				if !ok || card["type"] != "tuwen" {
					t.Fatalf("card = %#v", body["card"])
				}
				content, ok := card["content"].(map[string]any)
				if !ok || content["pic_url"] != "https://example.com/p.png" || content["title"] != "t" {
					t.Fatalf("card content = %#v", card["content"])
				}
				if body["event_id"] != "EV1" {
					t.Fatalf("event_id = %#v", body["event_id"])
				}
				if _, ok := body["msg_id"]; ok {
					t.Fatal("event_id reply must not carry msg_id")
				}
				if _, ok := body["msg_seq"]; ok {
					t.Fatal("event_id reply must not carry msg_seq")
				}
			},
		},
		{
			name:     "c2c markdown inferred from msg_type 0",
			msg:      Message{Kind: model.KindC2C, Target: "U1", Markdown: "**x**"},
			wantPath: "/v2/users/U1/messages",
			check: func(t *testing.T, body map[string]any) {
				if body["msg_type"] != float64(2) {
					t.Fatalf("msg_type = %#v", body["msg_type"])
				}
				md, ok := body["markdown"].(map[string]any)
				if !ok || md["content"] != "**x**" {
					t.Fatalf("markdown = %#v", body["markdown"])
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeQQ(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
				writeJSON(w, http.StatusOK, `{"id":"OK1"}`)
			})
			res, err := f.newAPI().SendMessage(context.Background(), tc.msg)
			if err != nil {
				t.Fatalf("SendMessage: %v", err)
			}
			if res.MessageID != "OK1" {
				t.Fatalf("MessageID = %q", res.MessageID)
			}
			reqs := f.apiRequests()
			if len(reqs) != 1 {
				t.Fatalf("api requests = %d", len(reqs))
			}
			if reqs[0].Path != tc.wantPath {
				t.Fatalf("path = %q, want %q", reqs[0].Path, tc.wantPath)
			}
			tc.check(t, decodeBodyMap(t, reqs[0].Body))
		})
	}
}

func TestSendMessageValidation(t *testing.T) {
	cases := []struct {
		name        string
		msg         Message
		unsupported bool
	}{
		{name: "empty text", msg: Message{Kind: model.KindGroup, Target: "G1"}},
		{name: "empty markdown", msg: Message{Kind: model.KindGroup, Target: "G1", MsgType: 2, Markdown: "  "}},
		{name: "nil card", msg: Message{Kind: model.KindGroup, Target: "G1", MsgType: 8}},
		{name: "bad card type", msg: Message{Kind: model.KindGroup, Target: "G1", MsgType: 8, Card: &Card{Type: "ark"}}, unsupported: true},
		{name: "msg_id and event_id", msg: Message{Kind: model.KindGroup, Target: "G1", Text: "x", MsgID: "A", EventID: "B"}},
		{name: "negative seq", msg: Message{Kind: model.KindGroup, Target: "G1", Text: "x", MsgID: "A", MsgSeq: -1}},
		{name: "group file_image", msg: Message{Kind: model.KindGroup, Target: "G1", FileImage: []byte("x")}, unsupported: true},
		{name: "group image url", msg: Message{Kind: model.KindGroup, Target: "G1", ImageURL: "https://x/y.png"}, unsupported: true},
		{name: "invalid kind", msg: Message{Kind: "weird", Target: "G1", Text: "x"}, unsupported: true},
		{name: "guild catd", msg: Message{Kind: model.KindGuildChannel, Target: "C1", MsgType: 8, Card: &Card{Type: "tuwen"}}, unsupported: true},
		{name: "guild media", msg: Message{Kind: model.KindGuildChannel, Target: "C1", MsgType: 7, MediaFileInfo: "FI"}, unsupported: true},
		{name: "guild empty", msg: Message{Kind: model.KindGuildChannel, Target: "C1"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeQQ(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
				t.Errorf("unexpected HTTP request for invalid message: %s %s", r.Method, r.URL.Path)
			})
			_, err := f.newAPI().SendMessage(context.Background(), tc.msg)
			apiErr := asAPIError(t, err)
			if apiErr.IsUnsupported() != tc.unsupported {
				t.Fatalf("IsUnsupported = %v, want %v (%v)", apiErr.IsUnsupported(), tc.unsupported, apiErr)
			}
			if apiErr.Retryable() {
				t.Fatalf("validation error must not be retryable: %v", apiErr)
			}
			if len(f.apiRequests()) != 0 || f.tokenCallCount() != 0 {
				t.Fatalf("validation happened after HTTP: api=%d token=%d", len(f.apiRequests()), f.tokenCallCount())
			}
		})
	}
}

func TestSendMessageGuildJSON(t *testing.T) {
	cases := []struct {
		name     string
		msg      Message
		wantPath string
		check    func(t *testing.T, body map[string]any)
	}{
		{
			name:     "channel text passive by msg_id",
			msg:      Message{Kind: model.KindGuildChannel, Target: "C1", Text: "hi", MsgID: "M1"},
			wantPath: "/channels/C1/messages",
			check: func(t *testing.T, body map[string]any) {
				if body["content"] != "hi" || body["msg_id"] != "M1" {
					t.Fatalf("body = %#v", body)
				}
				for _, key := range []string{"msg_type", "msg_seq", "event_id"} {
					if _, ok := body[key]; ok {
						t.Fatalf("guild body unexpectedly has %s", key)
					}
				}
			},
		},
		{
			name:     "channel markdown",
			msg:      Message{Kind: model.KindGuildChannel, Target: "C1", Markdown: "## t"},
			wantPath: "/channels/C1/messages",
			check: func(t *testing.T, body map[string]any) {
				md, ok := body["markdown"].(map[string]any)
				if !ok || md["content"] != "## t" {
					t.Fatalf("markdown = %#v", body["markdown"])
				}
				if _, ok := body["content"]; ok {
					t.Fatal("markdown-only message must not carry content")
				}
			},
		},
		{
			name:     "channel image url",
			msg:      Message{Kind: model.KindGuildChannel, Target: "C1", ImageURL: "https://e/x.png"},
			wantPath: "/channels/C1/messages",
			check: func(t *testing.T, body map[string]any) {
				if body["image"] != "https://e/x.png" {
					t.Fatalf("image = %#v", body["image"])
				}
			},
		},
		{
			name:     "guild dm text",
			msg:      Message{Kind: model.KindGuildDM, Target: "GD1", Text: "yo", EventID: "E1"},
			wantPath: "/dms/GD1/messages",
			check: func(t *testing.T, body map[string]any) {
				if body["content"] != "yo" || body["event_id"] != "E1" {
					t.Fatalf("body = %#v", body)
				}
			},
		},
		{
			name:     "guild dm markdown plus content",
			msg:      Message{Kind: model.KindGuildDM, Target: "GD1", Text: "cap", Markdown: "**m**", EventID: "E1"},
			wantPath: "/dms/GD1/messages",
			check: func(t *testing.T, body map[string]any) {
				if body["content"] != "cap" {
					t.Fatalf("content = %#v", body["content"])
				}
				md, ok := body["markdown"].(map[string]any)
				if !ok || md["content"] != "**m**" {
					t.Fatalf("markdown = %#v", body["markdown"])
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeQQ(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
				writeJSON(w, http.StatusOK, `{"id":"G1"}`)
			})
			res, err := f.newAPI().SendMessage(context.Background(), tc.msg)
			if err != nil {
				t.Fatalf("SendMessage: %v", err)
			}
			if res.MessageID != "G1" {
				t.Fatalf("MessageID = %q", res.MessageID)
			}
			reqs := f.apiRequests()
			if len(reqs) != 1 || reqs[0].Path != tc.wantPath {
				t.Fatalf("requests = %+v", reqs)
			}
			tc.check(t, decodeBodyMap(t, reqs[0].Body))
		})
	}
}

func TestSendMessageGuildMultipart(t *testing.T) {
	f := newFakeQQ(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "multipart/form-data" {
			t.Errorf("Content-Type = %q (%v)", r.Header.Get("Content-Type"), err)
			http.Error(w, "bad content type", http.StatusBadRequest)
			return
		}
		mr := multipart.NewReader(bytes.NewReader(body), params["boundary"])
		fields := map[string]string{}
		var fileBytes []byte
		var fileName string
		for {
			part, err := mr.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Errorf("read multipart: %v", err)
				return
			}
			data, _ := io.ReadAll(part)
			if part.FormName() == "file_image" {
				fileName = part.FileName()
				fileBytes = data
			} else {
				fields[part.FormName()] = string(data)
			}
			part.Close()
		}
		if fields["content"] != "cap" {
			t.Errorf("content field = %q", fields["content"])
		}
		if fields["msg_id"] != "M1" {
			t.Errorf("msg_id field = %q", fields["msg_id"])
		}
		if fields["file_image_name"] != "pic.png" || fileName != "pic.png" {
			t.Errorf("file_image_name = %q, filename = %q", fields["file_image_name"], fileName)
		}
		if string(fileBytes) != "PNGDATA" {
			t.Errorf("file_image bytes = %q", string(fileBytes))
		}
		for _, forbidden := range []string{"msg_seq", "msg_type", "event_id"} {
			if _, ok := fields[forbidden]; ok {
				t.Errorf("multipart unexpectedly has %s", forbidden)
			}
		}
		writeJSON(w, http.StatusOK, `{"id":"MULTI1"}`)
	})
	res, err := f.newAPI().SendMessage(context.Background(), Message{
		Kind: model.KindGuildChannel, Target: "C1", Text: "cap",
		FileImage: []byte("PNGDATA"), FileImageName: "pic.png", MsgID: "M1",
	})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if res.MessageID != "MULTI1" {
		t.Fatalf("MessageID = %q", res.MessageID)
	}
	reqs := f.apiRequests()
	if len(reqs) != 1 || reqs[0].Path != "/channels/C1/messages" {
		t.Fatalf("requests = %+v", reqs)
	}
	if !strings.HasPrefix(reqs[0].Header.Get("Content-Type"), "multipart/form-data;") {
		t.Fatalf("Content-Type = %q", reqs[0].Header.Get("Content-Type"))
	}
}

func TestSendMessageResponseDataID(t *testing.T) {
	f := newFakeQQ(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		writeJSON(w, http.StatusOK, `{"data":{"id":"D1"}}`)
	})
	res, err := f.newAPI().SendMessage(context.Background(), Message{
		Kind: model.KindC2C, Target: "U1", Text: "hi",
	})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if res.MessageID != "D1" {
		t.Fatalf("MessageID = %q, want D1", res.MessageID)
	}
}

func TestAPIErrorClassification(t *testing.T) {
	type caseSpec struct {
		name        string
		status      int
		headers     map[string]string
		body        string
		wantCode    int
		wantMsg     string
		wantTrace   string
		wantRetry   time.Duration
		retryable   bool
		duplicate   bool
		passive     bool
		active      bool
		unsupported bool
	}
	cases := []caseSpec{
		{
			name: "rate limit", status: http.StatusTooManyRequests,
			headers: map[string]string{"Retry-After": "2"}, body: `{"err_code":40034100,"message":"rate limited"}`,
			wantCode: 40034100, wantMsg: "rate limited", wantRetry: 2 * time.Second, retryable: true,
		},
		{
			name: "duplicate send", status: http.StatusBadRequest,
			body:     `{"err_code":40054005,"message":"duplicate","trace_id":"tr-1"}`,
			wantCode: 40054005, wantMsg: "duplicate", wantTrace: "tr-1", duplicate: true,
		},
		{
			name: "http 200 passive exhausted", status: http.StatusOK,
			body:     `{"err_code":40034128,"message":"passive limit"}`,
			wantCode: 40034128, wantMsg: "passive limit", passive: true,
		},
		{
			name: "expired passive id", status: http.StatusBadRequest,
			body:     `{"err_code":40034005,"message":"expired"}`,
			wantCode: 40034005, wantMsg: "expired", passive: true,
		},
		{
			name: "active blocked", status: http.StatusBadRequest,
			body:     `{"err_code":40054013,"message":"rejected"}`,
			wantCode: 40054013, wantMsg: "rejected", active: true,
		},
		{
			name: "unsupported type", status: http.StatusBadRequest,
			body:     `{"err_code":340069,"message":"bad type"}`,
			wantCode: 340069, wantMsg: "bad type", unsupported: true,
		},
		{
			name: "unsupported voice format", status: http.StatusBadRequest,
			body:     `{"err_code":850019,"message":"unsupported file format"}`,
			wantCode: 850019, wantMsg: "unsupported file format", unsupported: true,
		},
		{
			name: "5xx with trace header", status: http.StatusServiceUnavailable,
			headers: map[string]string{"X-Tps-trace-ID": "tr-hdr"}, body: `{"message":"unavailable"}`,
			wantMsg: "unavailable", wantTrace: "tr-hdr", retryable: true,
		},
		{
			name: "legacy code field", status: http.StatusBadRequest,
			body:     `{"code":40034105,"message":"no active permission"}`,
			wantCode: 40034105, wantMsg: "no active permission", active: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeQQ(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
				for k, v := range tc.headers {
					w.Header().Set(k, v)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			})
			_, err := f.newAPI().Do(context.Background(), http.MethodPost, "/v2/probe", map[string]any{"x": 1})
			apiErr := asAPIError(t, err)
			if apiErr.HTTPStatus != tc.status || apiErr.Code != tc.wantCode {
				t.Fatalf("status/code = %d/%d, want %d/%d", apiErr.HTTPStatus, apiErr.Code, tc.status, tc.wantCode)
			}
			if apiErr.Message != tc.wantMsg {
				t.Fatalf("message = %q, want %q", apiErr.Message, tc.wantMsg)
			}
			if apiErr.TraceID != tc.wantTrace {
				t.Fatalf("trace = %q, want %q", apiErr.TraceID, tc.wantTrace)
			}
			if apiErr.RetryAfter != tc.wantRetry {
				t.Fatalf("retry-after = %s, want %s", apiErr.RetryAfter, tc.wantRetry)
			}
			if apiErr.Retryable() != tc.retryable {
				t.Fatalf("Retryable = %v, want %v", apiErr.Retryable(), tc.retryable)
			}
			if apiErr.IsDuplicate() != tc.duplicate {
				t.Fatalf("IsDuplicate = %v", apiErr.IsDuplicate())
			}
			if apiErr.IsPassiveExhausted() != tc.passive {
				t.Fatalf("IsPassiveExhausted = %v", apiErr.IsPassiveExhausted())
			}
			if apiErr.IsActiveBlocked() != tc.active {
				t.Fatalf("IsActiveBlocked = %v", apiErr.IsActiveBlocked())
			}
			if apiErr.IsUnsupported() != tc.unsupported {
				t.Fatalf("IsUnsupported = %v", apiErr.IsUnsupported())
			}
			if apiErr.IsTokenInvalid() {
				t.Fatalf("unexpected IsTokenInvalid: %+v", apiErr)
			}
		})
	}
}

func TestTokenInvalidReplayOnce(t *testing.T) {
	cases := []struct {
		name      string
		firstCode int
		firstHTTP int
	}{
		{name: "http 401 then success", firstHTTP: http.StatusUnauthorized, firstCode: 0},
		{name: "http 200 err_code 11241 then success", firstHTTP: http.StatusOK, firstCode: 11241},
		{name: "http 200 err_code 11243 then success", firstHTTP: http.StatusOK, firstCode: 11243},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeQQ(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
				switch r.Header.Get("Authorization") {
				case "QQBot T1":
					if tc.firstCode != 0 {
						writeJSON(w, tc.firstHTTP, fmt.Sprintf(`{"err_code":%d,"message":"token invalid"}`, tc.firstCode))
					} else {
						writeJSON(w, tc.firstHTTP, `{"err_code":11243,"message":"token invalid"}`)
					}
				case "QQBot T2":
					writeJSON(w, http.StatusOK, `{"id":"REPLAYED"}`)
				default:
					t.Errorf("unexpected Authorization %q", r.Header.Get("Authorization"))
					writeJSON(w, http.StatusBadRequest, `{"err_code":1,"message":"unexpected token"}`)
				}
			}, "T1", "T2")
			res, err := f.newAPI().SendMessage(context.Background(), Message{
				Kind: model.KindGroup, Target: "G1", Text: "hi",
			})
			if err != nil {
				t.Fatalf("SendMessage after token replay: %v", err)
			}
			if res.MessageID != "REPLAYED" {
				t.Fatalf("MessageID = %q", res.MessageID)
			}
			if f.tokenCallCount() != 2 {
				t.Fatalf("token calls = %d, want 2", f.tokenCallCount())
			}
			reqs := f.apiRequests()
			if len(reqs) != 2 {
				t.Fatalf("api requests = %d, want 2", len(reqs))
			}
			if reqs[0].Header.Get("Authorization") != "QQBot T1" || reqs[1].Header.Get("Authorization") != "QQBot T2" {
				t.Fatalf("authorization sequence = %q, %q", reqs[0].Header.Get("Authorization"), reqs[1].Header.Get("Authorization"))
			}
		})
	}
}

func TestTokenInvalidReplayExhausted(t *testing.T) {
	f := newFakeQQ(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		writeJSON(w, http.StatusUnauthorized, `{"err_code":11243,"message":"token not pass"}`)
	}, "SECRET_TOKEN_1", "SECRET_TOKEN_2", "SECRET_TOKEN_3")
	_, err := f.newAPI().SendMessage(context.Background(), Message{
		Kind: model.KindGroup, Target: "G1", Text: "hi",
	})
	apiErr := asAPIError(t, err)
	if !apiErr.IsTokenInvalid() {
		t.Fatalf("IsTokenInvalid = false: %+v", apiErr)
	}
	if f.tokenCallCount() != 2 {
		t.Fatalf("token calls = %d, want 2 (one replay only)", f.tokenCallCount())
	}
	if len(f.apiRequests()) != 2 {
		t.Fatalf("api requests = %d, want 2", len(f.apiRequests()))
	}
	text := err.Error()
	for _, secret := range []string{"SECRET_TOKEN_1", "SECRET_TOKEN_2", "SECRET_TOKEN_3", "QQBot"} {
		if strings.Contains(text, secret) {
			t.Fatalf("error leaks %q: %s", secret, text)
		}
	}
}

func TestAPIRequestTimeoutRetryable(t *testing.T) {
	f := newFakeQQ(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(500 * time.Millisecond):
		}
		writeJSON(w, http.StatusOK, `{"ok":true}`)
	})
	cfg := f.cfg()
	cfg.SendTimeoutMs = 25
	api := NewAPI(cfg, "app1", "secret1", quietLogger())
	start := time.Now()
	_, err := api.Do(context.Background(), http.MethodGet, "/slow", nil)
	apiErr := asAPIError(t, err)
	if time.Since(start) > 300*time.Millisecond {
		t.Fatalf("request timeout took too long: %s", time.Since(start))
	}
	if apiErr.HTTPStatus != 0 || !apiErr.Retryable() {
		t.Fatalf("timeout error = %+v retryable=%v", apiErr, apiErr.Retryable())
	}
}

func TestGzipResponseIsTransparent(t *testing.T) {
	f := newFakeQQ(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Encoding", "gzip")
		gz := gzip.NewWriter(w)
		_, _ = gz.Write([]byte(`{"id":"GZ1"}`))
		_ = gz.Close()
	})
	res, err := f.newAPI().SendMessage(context.Background(), Message{
		Kind: model.KindC2C, Target: "U1", Text: "hi",
	})
	if err != nil {
		t.Fatalf("SendMessage with gzip response: %v", err)
	}
	if res.MessageID != "GZ1" {
		t.Fatalf("MessageID = %q", res.MessageID)
	}
}

func TestUploadMedia(t *testing.T) {
	data := []byte("hello media")
	t.Run("group string file_info", func(t *testing.T) {
		f := newFakeQQ(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
			if r.Method != http.MethodPost || r.URL.Path != "/v2/groups/G1/files" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			m := decodeBodyMap(t, body)
			if m["file_type"] != float64(1) {
				t.Errorf("file_type = %#v", m["file_type"])
			}
			if m["file_data"] != base64.StdEncoding.EncodeToString(data) {
				t.Errorf("file_data is not base64 of the payload")
			}
			if m["file_name"] != "a.png" {
				t.Errorf("file_name = %#v", m["file_name"])
			}
			if m["srv_send_msg"] != false {
				t.Errorf("srv_send_msg = %#v", m["srv_send_msg"])
			}
			writeJSON(w, http.StatusOK, `{"file_uuid":"u1","file_info":"FI1","ttl":300}`)
		})
		got, err := f.newAPI().UploadMedia(context.Background(), model.KindGroup, "G1", 1, "a.png", data, false)
		if err != nil {
			t.Fatalf("UploadMedia: %v", err)
		}
		if got.FileInfo != "FI1" || got.TTL != 300 || got.FileUUID != "u1" || len(got.Raw) == 0 {
			t.Fatalf("MediaUpload = %+v", got)
		}
	})
	t.Run("c2c object file_info and srv_send_msg true", func(t *testing.T) {
		f := newFakeQQ(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
			if r.URL.Path != "/v2/users/U1/files" {
				t.Errorf("path = %s", r.URL.Path)
			}
			m := decodeBodyMap(t, body)
			if m["srv_send_msg"] != true {
				t.Errorf("srv_send_msg = %#v", m["srv_send_msg"])
			}
			writeJSON(w, http.StatusOK, `{"file_info":{"file_info":"FI2","ttl":5,"file_uuid":"u2"}}`)
		})
		got, err := f.newAPI().UploadMedia(context.Background(), model.KindC2C, "U1", 3, "voice.wav", data, true)
		if err != nil {
			t.Fatalf("UploadMedia: %v", err)
		}
		if got.FileInfo != "FI2" || got.TTL != 5 || got.FileUUID != "u2" {
			t.Fatalf("MediaUpload = %+v", got)
		}
	})
	t.Run("over 5 MiB is rejected locally", func(t *testing.T) {
		f := newFakeQQ(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
			t.Error("HTTP should not be called for an oversized upload")
		})
		_, err := f.newAPI().UploadMedia(context.Background(), model.KindGroup, "G1", 1, "big.png", make([]byte, (5<<20)+1), false)
		apiErr := asAPIError(t, err)
		if !strings.Contains(apiErr.Message, "5 MiB") {
			t.Fatalf("message = %q", apiErr.Message)
		}
		if apiErr.IsUnsupported() || apiErr.Retryable() {
			t.Fatalf("oversize classification wrong: %+v", apiErr)
		}
		if len(f.apiRequests()) != 0 || f.tokenCallCount() != 0 {
			t.Fatalf("oversize upload hit HTTP: api=%d token=%d", len(f.apiRequests()), f.tokenCallCount())
		}
	})
	t.Run("guild is unsupported", func(t *testing.T) {
		f := newFakeQQ(t, nil)
		_, err := f.newAPI().UploadMedia(context.Background(), model.KindGuildChannel, "C1", 1, "a.png", data, false)
		apiErr := asAPIError(t, err)
		if !apiErr.IsUnsupported() {
			t.Fatalf("IsUnsupported = false: %+v", apiErr)
		}
		if len(f.apiRequests()) != 0 {
			t.Fatalf("unsupported upload hit HTTP")
		}
	})
	t.Run("file_name is required", func(t *testing.T) {
		f := newFakeQQ(t, nil)
		_, err := f.newAPI().UploadMedia(context.Background(), model.KindGroup, "G1", 1, "", data, false)
		apiErr := asAPIError(t, err)
		if !strings.Contains(apiErr.Message, "file_name") {
			t.Fatalf("message = %q", apiErr.Message)
		}
	})
}

func TestUploadMarkdownImage(t *testing.T) {
	data := []byte("fake png bytes")
	md5sum := md5.Sum(data)
	sha1sum := sha1.Sum(data)
	md5hex := hex.EncodeToString(md5sum[:])
	sha1hex := hex.EncodeToString(sha1sum[:])

	var f *fakeQQ
	f = newFakeQQ(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		switch r.URL.Path {
		case "/v2/media-images/prepare":
			if r.Method != http.MethodPost {
				t.Errorf("prepare method = %s", r.Method)
			}
			m := decodeBodyMap(t, body)
			if m["file_name"] != "x.png" || m["content_type"] != "image/png" {
				t.Errorf("prepare body = %#v", m)
			}
			if m["file_size"] != float64(len(data)) {
				t.Errorf("file_size = %#v", m["file_size"])
			}
			if m["md5"] != md5hex || m["sha1"] != sha1hex {
				t.Errorf("hashes = %#v / %#v", m["md5"], m["sha1"])
			}
			writeJSON(w, http.StatusOK, fmt.Sprintf(`{"upload_id":"up1","presigned_url":"%s/cos/upload?token=abc","expires_in":3600}`, f.srv.URL))
		case "/cos/upload":
			if r.Method != http.MethodPut || r.URL.Query().Get("token") != "abc" {
				t.Errorf("presigned PUT = %s %s", r.Method, r.URL.String())
			}
			if r.Header.Get("Content-Type") != "image/png" {
				t.Errorf("PUT Content-Type = %q", r.Header.Get("Content-Type"))
			}
			if r.Header.Get("Authorization") != "" {
				t.Errorf("presigned PUT must not carry QQ Authorization: %q", r.Header.Get("Authorization"))
			}
			if !bytes.Equal(body, data) {
				t.Errorf("PUT body mismatch")
			}
			w.Header().Set("ETag", `"etag-1"`)
			w.WriteHeader(http.StatusOK)
		case "/v2/media-images/complete":
			m := decodeBodyMap(t, body)
			if m["upload_id"] != "up1" || m["md5"] != "etag-1" {
				t.Errorf("complete body = %#v", m)
			}
			writeJSON(w, http.StatusOK, `{"url":"qqbot-media://image/v1/tok","image_id":"img1","ttl":7776000}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	})
	url, id, err := f.newAPI().UploadMarkdownImage(context.Background(), "x.png", "image/png", data)
	if err != nil {
		t.Fatalf("UploadMarkdownImage: %v", err)
	}
	if url != "qqbot-media://image/v1/tok" || id != "img1" {
		t.Fatalf("url/imageID = %q/%q", url, id)
	}
	if len(f.apiRequests()) != 3 {
		t.Fatalf("requests = %d, want prepare+PUT+complete", len(f.apiRequests()))
	}
}

func TestUploadMarkdownImageFallsBackToComputedMD5(t *testing.T) {
	data := []byte("no etag bytes")
	md5sum := md5.Sum(data)
	md5hex := hex.EncodeToString(md5sum[:])

	var f *fakeQQ
	f = newFakeQQ(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		switch r.URL.Path {
		case "/v2/media-images/prepare":
			writeJSON(w, http.StatusOK, fmt.Sprintf(`{"upload_id":"up2","presigned_url":"%s/cos/upload2","expires_in":3600}`, f.srv.URL))
		case "/cos/upload2":
			w.WriteHeader(http.StatusOK)
		case "/v2/media-images/complete":
			m := decodeBodyMap(t, body)
			if m["md5"] != md5hex {
				t.Errorf("complete md5 = %#v, want %q", m["md5"], md5hex)
			}
			writeJSON(w, http.StatusOK, `{"url":"qqbot-media://image/v1/tok2","image_id":"img2"}`)
		default:
			http.NotFound(w, r)
		}
	})
	url, id, err := f.newAPI().UploadMarkdownImage(context.Background(), "y.png", "image/png", data)
	if err != nil {
		t.Fatalf("UploadMarkdownImage: %v", err)
	}
	if url != "qqbot-media://image/v1/tok2" || id != "img2" {
		t.Fatalf("url/imageID = %q/%q", url, id)
	}
}

func TestUploadMarkdownImageLimits(t *testing.T) {
	f := newFakeQQ(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		t.Error("HTTP should not be called for oversized markdown material")
	})
	_, _, err := f.newAPI().UploadMarkdownImage(context.Background(), "big.png", "image/png", make([]byte, (10<<20)+1))
	apiErr := asAPIError(t, err)
	if !strings.Contains(apiErr.Message, "10 MiB") {
		t.Fatalf("message = %q", apiErr.Message)
	}
	if len(f.apiRequests()) != 0 {
		t.Fatalf("oversized material hit HTTP")
	}
}

func TestGetSelfCachedAndFailureNotCached(t *testing.T) {
	t.Run("success is cached", func(t *testing.T) {
		var calls atomic.Int32
		f := newFakeQQ(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
			calls.Add(1)
			if r.URL.Path != "/users/@me" || r.Method != http.MethodGet {
				t.Errorf("request = %s %s", r.Method, r.URL.Path)
			}
			if r.Header.Get("Authorization") != "QQBot TOKEN1" {
				t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
			}
			writeJSON(w, http.StatusOK, `{"id":"5777414462219517083","username":"bot","avatar":"https://a/avatar"}`)
		})
		api := f.newAPI()
		first, err := api.GetSelf(context.Background())
		if err != nil {
			t.Fatalf("GetSelf #1: %v", err)
		}
		second, err := api.GetSelf(context.Background())
		if err != nil {
			t.Fatalf("GetSelf #2: %v", err)
		}
		if first.ID != "5777414462219517083" || first.Username != "bot" || first.Avatar != "https://a/avatar" {
			t.Fatalf("Self = %+v", first)
		}
		if first != second {
			t.Fatalf("cached Self differs: %+v vs %+v", first, second)
		}
		if calls.Load() != 1 || len(f.apiRequests()) != 1 {
			t.Fatalf("calls=%d api=%d, want 1", calls.Load(), len(f.apiRequests()))
		}
	})
	t.Run("failure is not cached", func(t *testing.T) {
		var calls atomic.Int32
		f := newFakeQQ(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
			n := calls.Add(1)
			if n == 1 {
				writeJSON(w, http.StatusInternalServerError, `{"message":"temporary"}`)
				return
			}
			writeJSON(w, http.StatusOK, `{"id":"42","username":"bot"}`)
		})
		api := f.newAPI()
		if _, err := api.GetSelf(context.Background()); err == nil {
			t.Fatal("first GetSelf should fail")
		}
		self, err := api.GetSelf(context.Background())
		if err != nil {
			t.Fatalf("second GetSelf: %v", err)
		}
		if self.ID != "42" || calls.Load() != 2 {
			t.Fatalf("self=%+v calls=%d", self, calls.Load())
		}
	})
}

func TestAckInteraction(t *testing.T) {
	f := newFakeQQ(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		if r.Method != http.MethodPut || r.URL.Path != "/interactions/inter-1" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		m := decodeBodyMap(t, body)
		if m["code"] != float64(0) {
			t.Errorf("body = %#v", m)
		}
		writeJSON(w, http.StatusOK, `{}`)
	})
	api := f.newAPI()
	if err := api.AckInteraction(context.Background(), "inter-1"); err != nil {
		t.Fatalf("AckInteraction: %v", err)
	}
	if len(f.apiRequests()) != 1 {
		t.Fatalf("api requests = %d", len(f.apiRequests()))
	}
	before := len(f.apiRequests())
	if err := api.AckInteraction(context.Background(), " "); err == nil {
		t.Fatal("blank interaction id should fail")
	}
	if len(f.apiRequests()) != before {
		t.Fatal("blank interaction id should not hit HTTP")
	}
}

func TestDoExported(t *testing.T) {
	f := newFakeQQ(t, func(w http.ResponseWriter, r *http.Request, body []byte) {
		if r.Method != http.MethodGet || r.URL.Path != "/v2/custom" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "QQBot TOKEN1" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		writeJSON(w, http.StatusOK, `{"ok":true,"items":[1,2]}`)
	})
	raw, err := f.newAPI().Do(context.Background(), http.MethodGet, "/v2/custom", nil)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	var decoded struct {
		OK    bool  `json:"ok"`
		Items []int `json:"items"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil || !decoded.OK || len(decoded.Items) != 2 {
		t.Fatalf("decoded = %+v, err=%v", decoded, err)
	}
}

func TestAPIErrorZeroValueStillUsable(t *testing.T) {
	// Outbound constructs this shape directly.
	err := &APIError{HTTPStatus: 400, Message: "bad passive id"}
	if err.Error() == "" {
		t.Fatal("Error() is empty")
	}
	if err.Retryable() || err.IsDuplicate() || err.IsPassiveExhausted() || err.IsTokenInvalid() || err.IsUnsupported() {
		t.Fatalf("zero Code APIError classified unexpectedly: %+v", err)
	}
	var target *APIError
	if !errors.As(fmt.Errorf("wrapped: %w", err), &target) {
		t.Fatal("APIError is not unwrappable")
	}
}
