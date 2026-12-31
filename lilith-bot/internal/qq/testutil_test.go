package qq

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"lilith-bot/internal/config"
)

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
}

type fakeRequest struct {
	Method string
	Path   string
	Header http.Header
	Body   []byte
}

type fakeAPIHandler func(w http.ResponseWriter, r *http.Request, body []byte)

// fakeQQ is a local httptest server that serves both the token endpoint and
// the OpenAPI routes a test installs. It records every request.
type fakeQQ struct {
	t   *testing.T
	srv *httptest.Server

	mu         sync.Mutex
	reqs       []fakeRequest
	tokens     []string
	tokenCalls int
	api        fakeAPIHandler
}

func newFakeQQ(t *testing.T, api fakeAPIHandler, tokens ...string) *fakeQQ {
	t.Helper()
	if len(tokens) == 0 {
		tokens = []string{"TOKEN1"}
	}
	f := &fakeQQ{t: t, tokens: tokens, api: api}
	f.srv = httptest.NewServer(f)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeQQ) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 32<<20))
	_ = r.Body.Close()

	f.mu.Lock()
	f.reqs = append(f.reqs, fakeRequest{
		Method: r.Method,
		Path:   r.URL.Path,
		Header: r.Header.Clone(),
		Body:   body,
	})
	f.mu.Unlock()

	if r.URL.Path == "/app/getAppAccessToken" {
		f.serveToken(w, r)
		return
	}
	if f.api == nil {
		http.NotFound(w, r)
		return
	}
	f.api(w, r, body)
}

func (f *fakeQQ) serveToken(w http.ResponseWriter, _ *http.Request) {
	f.mu.Lock()
	idx := f.tokenCalls
	f.tokenCalls++
	tok := f.tokens[len(f.tokens)-1]
	if idx < len(f.tokens) {
		tok = f.tokens[idx]
	}
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"access_token":%q,"expires_in":"7200"}`, tok)
}

func (f *fakeQQ) cfg() config.GatewayConfig {
	return config.GatewayConfig{
		APIBase:        f.srv.URL,
		TokenURL:       f.srv.URL + "/app/getAppAccessToken",
		UserAgent:      "lilith-test/1.0",
		SendTimeoutMs:  2000,
		TokenTimeoutMs: 2000,
	}
}

func (f *fakeQQ) newAPI() *API {
	return NewAPI(f.cfg(), "app1", "secret1", quietLogger())
}

func (f *fakeQQ) tokenCallCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tokenCalls
}

func (f *fakeQQ) apiRequests() []fakeRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]fakeRequest, 0, len(f.reqs))
	for _, r := range f.reqs {
		if r.Path != "/app/getAppAccessToken" {
			out = append(out, r)
		}
	}
	return out
}

func writeJSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func decodeJSON(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("decode JSON body %q: %v", string(body), err)
	}
	return m
}

func decodeBodyMap(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var m map[string]any
	dec := json.NewDecoder(strings.NewReader(string(body)))
	if err := dec.Decode(&m); err != nil {
		t.Fatalf("decode JSON body %q: %v", string(body), err)
	}
	return m
}

func headerHasToken(r fakeRequest) bool {
	return strings.HasPrefix(r.Header.Get("Authorization"), "QQBot ")
}

func asAPIError(t *testing.T, err error) *APIError {
	t.Helper()
	if err == nil {
		t.Fatalf("expected an error, got nil")
	}
	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("expected *APIError, got %T: %v", err, err)
	}
	return apiErr
}
