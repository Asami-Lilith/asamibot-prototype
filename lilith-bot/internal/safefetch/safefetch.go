// Package safefetch is the single egress path for model-controlled URLs.
//
// It resolves the host once, rejects non-public addresses, then dials the
// validated IP directly (preventing DNS rebinding between check and connect),
// re-validates every redirect hop and caps the response body while streaming.
package safefetch

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var (
	ErrBlockedURL = errors.New("url is not allowed")
	ErrTooLarge   = errors.New("response exceeds size limit")
	ErrHTTP       = errors.New("unexpected http status")
)

type Resolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// Options limits.
type Options struct {
	MaxBytes     int64
	Timeout      time.Duration
	MaxRedirects int
	AllowHTTP    bool
	UserAgent    string
	AllowedTypes []string
}

// Result is a fetched resource kept in memory (bounded by MaxBytes).
type Result struct {
	URL         string
	FinalURL    string
	Status      int
	ContentType string
	Body        []byte
	Header      http.Header
}

type Client struct {
	Resolver Resolver
	UA       string
	// AllowPrivate is only for tests against loopback httptest servers.
	AllowPrivate bool
}

func New(ua string) *Client {
	if ua == "" {
		ua = "lilith-bot/1.0"
	}
	return &Client{Resolver: net.DefaultResolver, UA: ua}
}

func (c *Client) resolver() Resolver {
	if c.Resolver != nil {
		return c.Resolver
	}
	return net.DefaultResolver
}

func (c *Client) ua() string {
	if c.UA != "" {
		return c.UA
	}
	return "lilith-bot/1.0"
}

// ValidateURL performs static + DNS checks without fetching.
func (c *Client) ValidateURL(ctx context.Context, raw string, allowHTTP bool) (*url.URL, []netip.Addr, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || u.User != nil {
		return nil, nil, fmt.Errorf("%w: malformed url", ErrBlockedURL)
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
	case "http":
		if !allowHTTP {
			return nil, nil, fmt.Errorf("%w: http is not allowed", ErrBlockedURL)
		}
	default:
		return nil, nil, fmt.Errorf("%w: scheme %s", ErrBlockedURL, u.Scheme)
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return nil, nil, fmt.Errorf("%w: private host", ErrBlockedURL)
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if !c.AllowPrivate && !IsPublicAddr(ip) {
			return nil, nil, fmt.Errorf("%w: private address", ErrBlockedURL)
		}
		return u, []netip.Addr{ip.Unmap()}, nil
	}
	addrs, err := c.resolver().LookupIPAddr(ctx, host)
	if err != nil || len(addrs) == 0 {
		return nil, nil, fmt.Errorf("%w: resolve %s: %v", ErrBlockedURL, host, err)
	}
	out := make([]netip.Addr, 0, len(addrs))
	for _, a := range addrs {
		ip, ok := netip.AddrFromSlice(a.IP)
		if !ok || !ip.IsValid() {
			continue
		}
		ip = ip.Unmap()
		if !c.AllowPrivate && !IsPublicAddr(ip) {
			return nil, nil, fmt.Errorf("%w: %s resolves to private %s", ErrBlockedURL, host, ip)
		}
		out = append(out, ip)
	}
	if len(out) == 0 {
		return nil, nil, fmt.Errorf("%w: no usable address", ErrBlockedURL)
	}
	return u, out, nil
}

// IsPublicAddr rejects private, loopback, link-local, CGNAT, multicast,
// documentation, benchmarking, IPv4-mapped and transition ranges.
func IsPublicAddr(ip netip.Addr) bool {
	if !ip.IsValid() {
		return false
	}
	ip = ip.Unmap()
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	if ip.Is4() {
		b := ip.As4()
		switch {
		case b[0] == 0:
			return false
		case b[0] == 100 && b[1] >= 64 && b[1] <= 127: // CGNAT
			return false
		case b[0] == 169 && b[1] == 254:
			return false
		case b[0] == 192 && b[1] == 0 && b[2] == 0:
			return false
		case b[0] == 192 && b[1] == 0 && b[2] == 2:
			return false
		case b[0] == 192 && b[1] == 88 && b[2] == 99:
			return false
		case b[0] == 198 && (b[1] == 18 || b[1] == 19):
			return false
		case b[0] == 198 && b[1] == 51 && b[2] == 100:
			return false
		case b[0] == 203 && b[1] == 0 && b[2] == 113:
			return false
		case b[0] >= 224:
			return false
		}
		return true
	}
	// IPv6
	if ip.Is4In6() {
		return IsPublicAddr(ip.Unmap())
	}
	s := ip.As16()
	switch {
	case s[0] == 0x20 && s[1] == 0x01 && s[2] == 0x0d && s[3] == 0xb8: // 2001:db8::/32
		return false
	case s[0] == 0x20 && s[1] == 0x02: // 2002::/16 6to4
		return false
	case s[0] == 0x00 && s[1] == 0x64 && s[2] == 0xff && s[3] == 0x9b: // NAT64
		return false
	case s[0] == 0x01 && s[1] == 0x00 && s[2] == 0 && s[3] == 0 && s[4] == 0 && s[5] == 0 && s[6] == 0 && s[7] == 0: // discard-only
		return false
	}
	return true
}

type safeDialer struct {
	c    *Client
	ips  []netip.Addr
	port string
}

func (d *safeDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	// addr should be host:port from the URL; we ignore the host and dial the
	// pre-validated address for the original port.
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		port = d.port
	}
	nd := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	var lastErr error
	for _, ip := range d.ips {
		conn, err := nd.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("no address")
	}
	return nil, lastErr
}

func (c *Client) newHTTPClient(ips []netip.Addr, port string) *http.Client {
	d := &safeDialer{c: c, ips: ips, port: port}
	tr := &http.Transport{
		Proxy:           nil, // never route through env proxies: bypasses SSRF checks
		DialContext:     d.DialContext,
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		MaxIdleConns:    16, MaxIdleConnsPerHost: 4, IdleConnTimeout: 30 * time.Second,
		ForceAttemptHTTP2:  true,
		DisableCompression: false,
	}
	return &http.Client{
		Transport:     tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// Fetch performs a GET with the safety rules. Only 2xx responses succeed.
func (c *Client) Fetch(ctx context.Context, raw string, opt Options) (*Result, error) {
	if opt.MaxBytes <= 0 {
		opt.MaxBytes = 20 * 1024 * 1024
	}
	if opt.MaxRedirects <= 0 {
		opt.MaxRedirects = 3
	}
	if opt.Timeout <= 0 {
		opt.Timeout = 20 * time.Second
	}
	cur := raw
	ua := opt.UserAgent
	if ua == "" {
		ua = c.ua()
	}
	for hop := 0; hop <= opt.MaxRedirects; hop++ {
		u, ips, err := c.ValidateURL(ctx, cur, opt.AllowHTTP)
		if err != nil {
			return nil, err
		}
		hctx, cancel := context.WithTimeout(ctx, opt.Timeout)
		req, err := http.NewRequestWithContext(hctx, http.MethodGet, u.String(), nil)
		if err != nil {
			cancel()
			return nil, err
		}
		req.Header.Set("User-Agent", ua)
		req.Header.Set("Accept", "*/*")
		client := c.newHTTPClient(ips, u.Port())
		resp, err := client.Do(req)
		if err != nil {
			cancel()
			return nil, err
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			loc := resp.Header.Get("Location")
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			resp.Body.Close()
			client.CloseIdleConnections()
			cancel()
			if loc == "" {
				return nil, fmt.Errorf("%w: redirect without location", ErrHTTP)
			}
			next, err := u.Parse(loc)
			if err != nil {
				return nil, fmt.Errorf("%w: bad redirect", ErrBlockedURL)
			}
			cur = next.String()
			continue
		}
		ctype := strings.ToLower(resp.Header.Get("Content-Type"))
		if len(opt.AllowedTypes) > 0 && !typeAllowed(ctype, opt.AllowedTypes) {
			resp.Body.Close()
			client.CloseIdleConnections()
			cancel()
			return nil, fmt.Errorf("%w: content-type %s", ErrBlockedURL, ctype)
		}
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			resp.Body.Close()
			client.CloseIdleConnections()
			cancel()
			return nil, fmt.Errorf("%w: %d", ErrHTTP, resp.StatusCode)
		}
		if resp.ContentLength > opt.MaxBytes {
			resp.Body.Close()
			client.CloseIdleConnections()
			cancel()
			return nil, ErrTooLarge
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, opt.MaxBytes+1))
		resp.Body.Close()
		client.CloseIdleConnections()
		cancel()
		if err != nil {
			return nil, err
		}
		if int64(len(body)) > opt.MaxBytes {
			return nil, ErrTooLarge
		}
		return &Result{URL: raw, FinalURL: u.String(), Status: resp.StatusCode, ContentType: ctype, Body: body, Header: resp.Header.Clone()}, nil
	}
	return nil, fmt.Errorf("%w: too many redirects", ErrBlockedURL)
}

func typeAllowed(ctype string, allowed []string) bool {
	for _, a := range allowed {
		if a == "*" || strings.HasPrefix(ctype, strings.ToLower(a)) {
			return true
		}
	}
	return false
}

// Validate https URL without fetching (used by card validation).
func ValidatePublicHTTPS(ctx context.Context, c *Client, raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("%w: https url required", ErrBlockedURL)
	}
	if len(raw) > 1024 {
		return fmt.Errorf("%w: url too long", ErrBlockedURL)
	}
	if _, _, err := c.ValidateURL(ctx, raw, false); err != nil {
		return err
	}
	return nil
}

// HostPort helper used by tests.
func HostPort(u *url.URL) string {
	p := u.Port()
	if p == "" {
		if u.Scheme == "https" {
			p = "443"
		} else {
			p = "80"
		}
	}
	return net.JoinHostPort(u.Hostname(), p)
}

var _ = strconv.Itoa
