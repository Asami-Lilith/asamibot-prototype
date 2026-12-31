package safefetch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestIsPublicAddr(t *testing.T) {
	cases := []struct {
		ip   string
		want bool
	}{
		{"8.8.8.8", true}, {"1.1.1.1", true}, {"2606:4700:4700::1111", true},
		{"127.0.0.1", false}, {"10.0.0.1", false}, {"172.16.0.1", false}, {"172.31.255.255", false},
		{"192.168.1.1", false}, {"169.254.169.254", false}, {"100.64.0.1", false}, {"0.0.0.0", false},
		{"192.0.0.8", false}, {"192.0.2.1", false}, {"198.18.0.1", false}, {"198.51.100.1", false},
		{"203.0.113.1", false}, {"224.0.0.1", false}, {"240.0.0.1", false}, {"255.255.255.255", false},
		{"::1", false}, {"fc00::1", false}, {"fe80::1", false}, {"2001:db8::1", false}, {"::ffff:127.0.0.1", false},
		{"::ffff:8.8.8.8", true}, {"::", false}, {"ff02::1", false},
		// 172.32 is public; ensure the private range is exact.
		{"172.32.0.1", true},
	}
	for _, c := range cases {
		ip, err := netip.ParseAddr(c.ip)
		if err != nil {
			t.Fatalf("parse %s: %v", c.ip, err)
		}
		if got := IsPublicAddr(ip); got != c.want {
			t.Errorf("IsPublicAddr(%s) = %v, want %v", c.ip, got, c.want)
		}
	}
}

func TestValidateURLStaticAndResolution(t *testing.T) {
	c := New("test")
	ctx := context.Background()
	bad := []string{
		"http://example.com/x", // no https in strict mode
		"file:///etc/passwd",
		"ftp://example.com/x",
		"https://user:pass@example.com/x",
		"https://localhost/x",
		"https://foo.localhost/x",
		"https://printer.local/x",
		"https://service.internal/x",
		"https://127.0.0.1/x",
		"https://[::1]/x",
		"https://[::ffff:127.0.0.1]/x",
		"https://169.254.169.254/latest/meta-data",
		"https://100.64.0.1/x",
		"https://10.1.2.3/x",
		"not a url",
		"",
	}
	for _, raw := range bad {
		if _, _, err := c.ValidateURL(ctx, raw, false); err == nil {
			t.Errorf("ValidateURL(%q) accepted", raw)
		}
	}
	// A syntactically valid public URL needs DNS; avoid asserting on network
	// availability, but show that http is allowed only when requested.
	if _, _, err := c.ValidateURL(ctx, "http://example.com/x", true); err != nil {
		// DNS failure is fine in offline environments; a block error is not.
		if errors.Is(err, ErrBlockedURL) && !strings.Contains(err.Error(), "resolve") {
			t.Errorf("public http URL rejected: %v", err)
		}
	}
}

func TestFetchStreamLimitRedirectAndContentType(t *testing.T) {
	c := New("test")
	c.AllowPrivate = true
	big := strings.Repeat("A", 4096)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("PNGDATA"))
		case "/big":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte(big))
		case "/redir":
			http.Redirect(w, r, "/ok", http.StatusFound)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		case "/to-localhost":
			http.Redirect(w, r, "http://localhost:1/x", http.StatusFound)
		case "/html":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html></html>"))
		case "/500":
			w.WriteHeader(500)
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	res, err := c.Fetch(ctx, srv.URL+"/redir", Options{MaxBytes: 1024, Timeout: 3 * time.Second, AllowHTTP: true})
	if err != nil || string(res.Body) != "PNGDATA" || res.FinalURL != srv.URL+"/ok" {
		t.Fatalf("redirect fetch: %+v %v", res, err)
	}
	if _, err := c.Fetch(ctx, srv.URL+"/big", Options{MaxBytes: 1024, Timeout: 3 * time.Second, AllowHTTP: true}); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("size limit not enforced: %v", err)
	}
	if _, err := c.Fetch(ctx, srv.URL+"/loop", Options{MaxRedirects: 2, Timeout: 3 * time.Second, AllowHTTP: true}); err == nil {
		t.Fatal("redirect loop accepted")
	}
	if _, err := c.Fetch(ctx, srv.URL+"/to-localhost", Options{AllowHTTP: true, Timeout: 3 * time.Second}); err == nil {
		t.Fatal("redirect to localhost accepted")
	}
	if _, err := c.Fetch(ctx, srv.URL+"/html", Options{AllowHTTP: true, Timeout: 3 * time.Second, AllowedTypes: []string{"image/"}}); err == nil {
		t.Fatal("disallowed content type accepted")
	}
	if _, err := c.Fetch(ctx, srv.URL+"/500", Options{AllowHTTP: true, Timeout: 3 * time.Second}); err == nil {
		t.Fatal("500 accepted as success")
	}
	if _, _, err := c.ValidateURL(ctx, "http://localhost:8888/secret", true); !errors.Is(err, ErrBlockedURL) {
		t.Fatalf("localhost not blocked for model URLs: %v", err)
	}
}

func TestEnforceSchemeWhenAllowHTTP(t *testing.T) {
	// AllowHTTP allows http but still blocks file/javascript gopher schemes.
	c := New("test")
	for _, raw := range []string{"file:///etc/passwd", "javascript:alert(1)", "gopher://example.com/", "data:image/png;base64,xx"} {
		if _, _, err := c.ValidateURL(context.Background(), raw, true); err == nil {
			t.Errorf("%q accepted", raw)
		}
	}
}
