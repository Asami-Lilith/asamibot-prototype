package qq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"lilith-bot/internal/config"
)

func tokenConfig(url string) config.GatewayConfig {
	return config.GatewayConfig{
		TokenURL:              url,
		UserAgent:             "lilith-test/1.0",
		TokenTimeoutMs:        2000,
		TokenRefreshMarginSec: 60,
	}
}

func TestAuthTokenSuccessStringExpiresAndUA(t *testing.T) {
	var calls atomic.Int32
	var gotMethod, gotUA, gotAppID, gotSecret string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		gotMethod = r.Method
		gotUA = r.Header.Get("User-Agent")
		var body struct {
			AppID        string `json:"appId"`
			ClientSecret string `json:"clientSecret"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode token request: %v", err)
		}
		gotAppID, gotSecret = body.AppID, body.ClientSecret
		writeJSON(w, http.StatusOK, `{"access_token":"T1","expires_in":"7200"}`)
	}))
	defer srv.Close()

	a := NewAuth(tokenConfig(srv.URL), "app-1", "sec-1", quietLogger())
	tok, err := a.Token(context.Background())
	if err != nil {
		t.Fatalf("Token: %v", err)
	}
	if tok != "T1" {
		t.Fatalf("token = %q, want T1", tok)
	}
	if calls.Load() != 1 {
		t.Fatalf("token calls = %d, want 1", calls.Load())
	}
	if gotMethod != http.MethodPost {
		t.Fatalf("method = %q", gotMethod)
	}
	if gotUA != "lilith-test/1.0" || strings.Contains(gotUA, "Go-http-client") {
		t.Fatalf("unexpected User-Agent %q", gotUA)
	}
	if gotAppID != "app-1" || gotSecret != "sec-1" {
		t.Fatalf("credentials = %q/%q", gotAppID, gotSecret)
	}
}

func TestAuthTokenNumericExpiresAndCache(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		writeJSON(w, http.StatusOK, `{"access_token":"N1","expires_in":7200}`)
	}))
	defer srv.Close()

	a := NewAuth(tokenConfig(srv.URL), "app", "sec", quietLogger())
	for i := 0; i < 3; i++ {
		tok, err := a.Token(context.Background())
		if err != nil || tok != "N1" {
			t.Fatalf("Token #%d = %q, %v", i, tok, err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("cached token fetched again: calls=%d", calls.Load())
	}
}

func TestAuthTokenBusinessErrorYieldsAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, `{"code":100016,"message":"invalid appid or secret"}`)
	}))
	defer srv.Close()

	a := NewAuth(tokenConfig(srv.URL), "app", "bad", quietLogger())
	_, err := a.Token(context.Background())
	if err == nil {
		t.Fatal("expected an error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %T: %v", err, err)
	}
	if apiErr.HTTPStatus != http.StatusOK || apiErr.Code != 100016 {
		t.Fatalf("error = %+v", apiErr)
	}
	if apiErr.IsTokenInvalid() {
		t.Fatal("app-secret error must not be classified as token invalid")
	}
	if strings.Contains(apiErr.Error(), "bad") {
		t.Fatalf("error leaks secret: %v", apiErr)
	}
}

func TestAuthHTTPErrorIsRetryable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusInternalServerError, `{"message":"boom"}`)
	}))
	defer srv.Close()

	a := NewAuth(tokenConfig(srv.URL), "app", "sec", quietLogger())
	_, err := a.Token(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %T: %v", err, err)
	}
	if apiErr.HTTPStatus != http.StatusInternalServerError || !apiErr.Retryable() {
		t.Fatalf("error = %+v, retryable=%v", apiErr, apiErr.Retryable())
	}
}

func TestAuthTokenTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(200 * time.Millisecond):
		case <-r.Context().Done():
			return
		}
		writeJSON(w, http.StatusOK, `{"access_token":"late","expires_in":7200}`)
	}))
	defer srv.Close()

	cfg := tokenConfig(srv.URL)
	cfg.TokenTimeoutMs = 25
	a := NewAuth(cfg, "app", "sec", quietLogger())
	start := time.Now()
	_, err := a.Token(context.Background())
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if time.Since(start) > 150*time.Millisecond {
		t.Fatalf("token timeout took too long: %s", time.Since(start))
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %T: %v", err, err)
	}
	if !apiErr.Retryable() {
		t.Fatalf("timeout should be retryable: %+v", apiErr)
	}
}

func TestAuthRefreshesBeforeExpiryMargin(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		writeJSON(w, http.StatusOK, fmt.Sprintf(`{"access_token":"T%d","expires_in":120}`, n))
	}))
	defer srv.Close()

	now := time.Unix(1_700_000_000, 0)
	var clockMu sync.Mutex
	a := NewAuth(tokenConfig(srv.URL), "app", "sec", quietLogger())
	a.now = func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return now
	}

	tok, err := a.Token(context.Background())
	if err != nil || tok != "T1" {
		t.Fatalf("first token = %q, %v", tok, err)
	}
	// 120s lifetime with a 60s margin: at +59s still cached.
	clockMu.Lock()
	now = now.Add(59 * time.Second)
	clockMu.Unlock()
	tok, err = a.Token(context.Background())
	if err != nil || tok != "T1" {
		t.Fatalf("token inside margin boundary = %q, %v", tok, err)
	}
	if calls.Load() != 1 {
		t.Fatalf("token refreshed too early: calls=%d", calls.Load())
	}
	// At +61s the margin is crossed and a new token must be fetched.
	clockMu.Lock()
	now = now.Add(2 * time.Second)
	clockMu.Unlock()
	tok, err = a.Token(context.Background())
	if err != nil || tok != "T2" {
		t.Fatalf("token after margin = %q, %v", tok, err)
	}
	if calls.Load() != 2 {
		t.Fatalf("token calls = %d, want 2", calls.Load())
	}
}

func TestAuthConcurrentSingleflight(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		time.Sleep(60 * time.Millisecond)
		writeJSON(w, http.StatusOK, `{"access_token":"SF1","expires_in":7200}`)
	}))
	defer srv.Close()

	a := NewAuth(tokenConfig(srv.URL), "app", "sec", quietLogger())
	const n = 12
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tok, err := a.Token(context.Background())
			if err != nil {
				errs <- err
				return
			}
			if tok != "SF1" {
				errs <- fmt.Errorf("token = %q", tok)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("concurrent Token fetched %d times, want 1", calls.Load())
	}
}

func TestAuthInvalidateMatchesOnlyCachedToken(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		writeJSON(w, http.StatusOK, fmt.Sprintf(`{"access_token":"T%d","expires_in":7200}`, n))
	}))
	defer srv.Close()

	a := NewAuth(tokenConfig(srv.URL), "app", "sec", quietLogger())
	tok, _ := a.Token(context.Background())
	if tok != "T1" {
		t.Fatalf("token = %q", tok)
	}
	a.Invalidate("")
	a.Invalidate("other")
	tok, _ = a.Token(context.Background())
	if tok != "T1" || calls.Load() != 1 {
		t.Fatalf("non-matching invalidate cleared cache: token=%q calls=%d", tok, calls.Load())
	}
	a.Invalidate("T1")
	tok, _ = a.Token(context.Background())
	if tok != "T2" || calls.Load() != 2 {
		t.Fatalf("matching invalidate did not refresh: token=%q calls=%d", tok, calls.Load())
	}
}

func TestAuthTokenResponseBadJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "<html>gateway error</html>")
	}))
	defer srv.Close()

	a := NewAuth(tokenConfig(srv.URL), "app", "sec", quietLogger())
	_, err := a.Token(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %T: %v", err, err)
	}
	if apiErr.HTTPStatus != http.StatusOK || apiErr.Message == "" {
		t.Fatalf("unexpected error: %+v", apiErr)
	}
}
