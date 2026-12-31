// Package search talks to the local SearXNG instance and turns fetched pages
// into bounded plain text. SearXNG is operator-configured infrastructure, so
// its loopback URL intentionally bypasses the model-URL SSRF guard.
package search

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"lilith-bot/internal/config"
	"lilith-bot/internal/model"
	"lilith-bot/internal/safefetch"
)

type Result struct {
	Title     string `json:"title"`
	URL       string `json:"url"`
	Content   string `json:"content"`
	Engine    string `json:"engine"`
	ImgSrc    string `json:"img_src"`
	Thumbnail string `json:"thumbnail"`
}

type Client struct {
	baseURL       string
	timeout       time.Duration
	maxResults    int
	maxFetchChars int
	http          *http.Client
	fetch         *safefetch.Client
}

func New(cfg config.SearchConfig, ua string) *Client {
	base := strings.TrimRight(cfg.BaseURL, "/")
	timeout := time.Duration(cfg.TimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	max := cfg.MaxResults
	if max <= 0 {
		max = 5
	}
	mfc := cfg.MaxFetchChars
	if mfc <= 0 {
		mfc = 12000
	}
	if ua == "" {
		ua = "lilith-bot/1.0"
	}
	return &Client{baseURL: base, timeout: timeout, maxResults: max, maxFetchChars: mfc,
		http:  &http.Client{Timeout: timeout, Transport: &http.Transport{MaxIdleConns: 8, MaxIdleConnsPerHost: 4, IdleConnTimeout: 60 * time.Second}},
		fetch: safefetch.New(ua)}
}

func (c *Client) Available() bool { return c.baseURL != "" }

type searxResponse struct {
	Results []Result `json:"results"`
}

func (c *Client) Search(ctx context.Context, query string, n int, categories string) ([]Result, error) {
	if !c.Available() {
		return nil, fmt.Errorf("search is not configured")
	}
	if n <= 0 {
		n = c.maxResults
	}
	if n > 20 {
		n = 20
	}
	u, err := url.Parse(c.baseURL + "/search")
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("q", query)
	q.Set("format", "json")
	if categories != "" {
		q.Set("categories", categories)
	}
	q.Set("language", "zh-CN")
	u.RawQuery = q.Encode()
	hctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(hctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "lilith-bot/1.0")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("searxng returned %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, err
	}
	var sr searxResponse
	if err := json.Unmarshal(body, &sr); err != nil {
		return nil, fmt.Errorf("decode searxng: %w", err)
	}
	if len(sr.Results) > n {
		sr.Results = sr.Results[:n]
	}
	return sr.Results, nil
}

func (c *Client) Images(ctx context.Context, query string, n int) ([]Result, error) {
	return c.Search(ctx, query, n, "images")
}

var (
	reScriptStyle = regexp.MustCompile(`(?is)<(script|style|noscript|svg)[^>]*>.*?</(script|style|noscript|svg)>`)
	reTitle       = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	reTag         = regexp.MustCompile(`(?s)<[^>]+>`)
	reSpaces      = regexp.MustCompile(`[ \t\r\f\v]+`)
	reBlankLines  = regexp.MustCompile(`\n{3,}`)
)

// TextResult is rendered page content for the model.
type TextResult struct {
	URL   string
	Title string
	Text  string
}

func (c *Client) FetchText(ctx context.Context, rawurl string) (*TextResult, error) {
	res, err := c.fetch.Fetch(ctx, rawurl, safefetch.Options{MaxBytes: int64(c.maxFetchChars * 8), Timeout: c.timeout,
		AllowHTTP: true, UserAgent: "lilith-bot/1.0"})
	if err != nil {
		return nil, err
	}
	ct := res.ContentType
	if !strings.HasPrefix(ct, "text/") && !strings.Contains(ct, "xml") && !strings.Contains(ct, "json") && ct != "" {
		return nil, fmt.Errorf("unsupported content type %s", ct)
	}
	raw := string(res.Body)
	title := ""
	if m := reTitle.FindStringSubmatch(raw); len(m) == 2 {
		title = collapse(html.UnescapeString(reTag.ReplaceAllString(m[1], "")))
	}
	text := raw
	if strings.Contains(ct, "html") || strings.Contains(raw, "<html") || strings.Contains(raw, "<body") {
		text = reScriptStyle.ReplaceAllString(text, " ")
		text = strings.ReplaceAll(text, "<br>", "\n")
		text = strings.ReplaceAll(text, "</p>", "\n")
		text = strings.ReplaceAll(text, "</div>", "\n")
		text = strings.ReplaceAll(text, "</li>", "\n")
		text = reTag.ReplaceAllString(text, " ")
		text = html.UnescapeString(text)
		text = reSpaces.ReplaceAllString(text, " ")
		text = strings.ReplaceAll(text, "\u00a0", " ")
		text = reBlankLines.ReplaceAllString(text, "\n\n")
		text = strings.TrimSpace(text)
	}
	text = strings.TrimSpace(text)
	r := []rune(text)
	if len(r) > c.maxFetchChars {
		text = string(r[:c.maxFetchChars]) + "\n…[truncated]"
	}
	return &TextResult{URL: res.FinalURL, Title: title, Text: text}, nil
}

func collapse(s string) string {
	return strings.TrimSpace(reSpaces.ReplaceAllString(strings.ReplaceAll(s, "\n", " "), " "))
}

// RenderSearch formats results for a tool result.
func RenderSearch(query string, results []Result) string {
	if len(results) == 0 {
		return "（没有搜到结果）"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "搜索「%s」的结果：\n", query)
	for i, r := range results {
		fmt.Fprintf(&b, "%d. %s\n   %s\n", i+1, strings.TrimSpace(r.Title), r.URL)
		if s := strings.TrimSpace(r.Content); s != "" {
			if rs := []rune(s); len(rs) > 240 {
				s = string(rs[:240]) + "…"
			}
			fmt.Fprintf(&b, "   %s\n", s)
		}
	}
	return strings.TrimSpace(b.String())
}

var _ = model.KindGroup
