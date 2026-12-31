package qq

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"lilith-bot/internal/cache"
	"lilith-bot/internal/config"
)

// Auth owns one bot's app access token. Tokens are cached in memory, refreshed
// with a safety margin, and concurrent fetches are collapsed with
// singleflight. All state is guarded so the same Auth may be shared by the
// gateway and the REST client (and any callers using API.Do).
type Auth struct {
	cfg    config.GatewayConfig
	appID  string
	secret string
	log    *slog.Logger
	client *http.Client
	ua     string
	now    func() time.Time

	mu        sync.Mutex
	token     string
	expiresAt time.Time
	gen       uint64
	group     cache.Group
}

// NewAuth creates a token manager for one app. cfg.TokenURL, cfg.UserAgent and
// the timeout/refresh fields default when zero.
func NewAuth(cfg config.GatewayConfig, appID, secret string, log *slog.Logger) *Auth {
	if log == nil {
		log = slog.Default()
	}
	return &Auth{
		cfg:    cfg,
		appID:  appID,
		secret: secret,
		log:    log,
		client: newHTTPClient(),
		ua:     userAgent(cfg),
		now:    time.Now,
	}
}

// Token returns a currently valid access token, fetching or refreshing it as
// needed. A failed fetch is not cached.
func (a *Auth) Token(ctx context.Context) (string, error) {
	if t, ok := a.cached(); ok {
		return t, nil
	}
	a.mu.Lock()
	gen := a.gen
	a.mu.Unlock()
	// Include the generation in the singleflight key so an invalidation that
	// happens while an old fetch is in flight does not make waiters join it.
	key := "token:" + strconv.FormatUint(gen, 10)
	return cache.DoContext(&a.group, key, ctx, func() (string, error) {
		a.mu.Lock()
		if a.token != "" && a.fresh(a.now()) {
			t := a.token
			a.mu.Unlock()
			return t, nil
		}
		current := a.gen
		a.mu.Unlock()
		return a.fetch(ctx, current)
	})
}

// Invalidate clears the cache only when token is the cached token. A blank
// token is ignored so callers cannot accidentally wipe a fresh cache.
func (a *Auth) Invalidate(token string) {
	if token == "" {
		return
	}
	a.mu.Lock()
	if a.token == token {
		a.token = ""
		a.expiresAt = time.Time{}
		a.gen++
	}
	a.mu.Unlock()
}

func (a *Auth) cached() (string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.token == "" || !a.fresh(a.now()) {
		return "", false
	}
	return a.token, true
}

func (a *Auth) fresh(now time.Time) bool {
	return now.Before(a.expiresAt.Add(-refreshMargin(a.cfg)))
}

type tokenResponse struct {
	AccessToken string    `json:"access_token"`
	ExpiresIn   flexInt64 `json:"expires_in"`
	Code        *flexInt  `json:"code"`
	ErrCode     *flexInt  `json:"err_code"`
	Message     string    `json:"message"`
	Msg         string    `json:"msg"`
	TraceID     string    `json:"trace_id"`
}

func (a *Auth) fetch(ctx context.Context, gen uint64) (string, error) {
	payload, err := json.Marshal(map[string]string{
		"appId":        a.appID,
		"clientSecret": a.secret,
	})
	if err != nil {
		return "", &APIError{Message: "encode token request", Err: err}
	}
	reqCtx, cancel := context.WithTimeout(ctx, tokenTimeout(a.cfg))
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, tokenEndpoint(a.cfg), bytes.NewReader(payload))
	if err != nil {
		return "", &APIError{Message: "build token request", Err: err}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", a.ua)

	resp, err := a.client.Do(req)
	if err != nil {
		return "", &APIError{Message: "token request failed", Err: err}
	}
	defer resp.Body.Close()
	body, rerr := readLimited(resp.Body, maxResponseBytes)
	if rerr != nil {
		return "", &APIError{HTTPStatus: resp.StatusCode, Message: "read token response failed", Body: string(body), Err: rerr}
	}

	var tr tokenResponse
	if err := json.Unmarshal(body, &tr); err != nil {
		return "", &APIError{
			HTTPStatus: resp.StatusCode,
			Message:    "token response is not JSON",
			TraceID:    headerTrace(resp.Header),
			Body:       string(body),
			Err:        err,
		}
	}
	code := 0
	if tr.ErrCode != nil {
		code = int(*tr.ErrCode)
	} else if tr.Code != nil {
		code = int(*tr.Code)
	}
	msg := tr.Message
	if msg == "" {
		msg = tr.Msg
	}
	trace := tr.TraceID
	if trace == "" {
		trace = headerTrace(resp.Header)
	}
	okStatus := resp.StatusCode >= 200 && resp.StatusCode < 300
	if !okStatus || code != 0 || tr.AccessToken == "" {
		if msg == "" && tr.AccessToken == "" && okStatus {
			msg = "token response missing access_token"
		}
		return "", &APIError{
			HTTPStatus: resp.StatusCode,
			Code:       code,
			Message:    msg,
			TraceID:    trace,
			Body:       string(body),
		}
	}

	expiresIn := int64(tr.ExpiresIn)
	if expiresIn <= 0 {
		expiresIn = 7200
	}
	now := a.now()
	a.mu.Lock()
	if a.gen == gen {
		a.token = tr.AccessToken
		a.expiresAt = now.Add(time.Duration(expiresIn) * time.Second)
	}
	a.mu.Unlock()
	a.log.Debug("qq access token acquired", "app", a.appID, "expires_in", expiresIn)
	return tr.AccessToken, nil
}

// String redacts the secret so Auth can never be printed by accident.
func (a *Auth) String() string {
	return fmt.Sprintf("qq.Auth{appID:%s}", a.appID)
}

// GoString implements fmt.GoStringer with the same redaction.
func (a *Auth) GoString() string { return a.String() }
