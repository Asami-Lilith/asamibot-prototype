package qq

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"lilith-bot/internal/config"
)

const (
	defaultUserAgent    = "lilith-bot/1.0"
	defaultAPIBase      = "https://api.sgroup.qq.com"
	defaultTokenURL     = "https://bots.qq.com/app/getAppAccessToken"
	defaultTokenTimeout = 20 * time.Second
	defaultSendTimeout  = 30 * time.Second
	defaultRefreshSec   = 60
	defaultBinaryLimit  = 5 << 20
	defaultMaterialMax  = 10 << 20
	maxResponseBytes    = 8 << 20
)

func userAgent(cfg config.GatewayConfig) string {
	if s := strings.TrimSpace(cfg.UserAgent); s != "" {
		return s
	}
	return defaultUserAgent
}

func apiBase(cfg config.GatewayConfig) string {
	b := strings.TrimSpace(cfg.APIBase)
	if b == "" {
		b = defaultAPIBase
	}
	return strings.TrimRight(b, "/")
}

func tokenEndpoint(cfg config.GatewayConfig) string {
	t := strings.TrimSpace(cfg.TokenURL)
	if t == "" {
		t = defaultTokenURL
	}
	return t
}

func tokenTimeout(cfg config.GatewayConfig) time.Duration {
	if cfg.TokenTimeoutMs > 0 {
		return time.Duration(cfg.TokenTimeoutMs) * time.Millisecond
	}
	return defaultTokenTimeout
}

func sendTimeout(cfg config.GatewayConfig) time.Duration {
	if cfg.SendTimeoutMs > 0 {
		return time.Duration(cfg.SendTimeoutMs) * time.Millisecond
	}
	return defaultSendTimeout
}

func refreshMargin(cfg config.GatewayConfig) time.Duration {
	secs := cfg.TokenRefreshMarginSec
	if secs <= 0 {
		secs = defaultRefreshSec
	}
	return time.Duration(secs) * time.Second
}

func newHTTPClient() *http.Client {
	tr, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return &http.Client{}
	}
	return &http.Client{Transport: tr.Clone()}
}

// readLimited reads at most limit bytes and reports an error when the body is
// larger than the limit.
func readLimited(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return b, err
	}
	if int64(len(b)) > limit {
		return b[:limit], &sizeLimitError{limit: limit}
	}
	return b, nil
}

type sizeLimitError struct{ limit int64 }

func (e *sizeLimitError) Error() string {
	return "response body exceeds the safety limit"
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
