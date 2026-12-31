package media

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"lilith-bot/internal/config"
	"lilith-bot/internal/safefetch"
)

func TestExtractImageCandidatesRules(t *testing.T) {
	page := "https://example.com/post/1"
	html := `
<html><head>
  <meta property="og:image" content="/cover.jpg">
  <meta name="twitter:image" content="https://cdn.example.com/twitter.png">
  <link rel="image_src" href="/src.png">
  <script type="application/ld+json">{"@type":"Article","image":["https://cdn.example.com/ld.png"]}</script>
</head><body>
  <img src="/small-icon.png" width="32" height="32">
  <img data-src="https://cdn.example.com/lazy.jpg" src="placeholder.gif" width="800" height="600">
  <img srcset="https://cdn.example.com/s.jpg 200w, https://cdn.example.com/l.jpg 1200w" width="640" height="480">
</body></html>`
	candidates := ExtractImageCandidates(html, page, 8)
	if len(candidates) == 0 || candidates[0].URL != "https://example.com/cover.jpg" || candidates[0].Source != "og:image" || candidates[0].Score != 100 {
		t.Fatalf("ranking = %+v", candidates)
	}
	found := map[string]ImageCandidate{}
	for _, c := range candidates {
		found[c.URL] = c
	}
	for _, want := range []string{
		"https://cdn.example.com/twitter.png", "https://example.com/src.png",
		"https://cdn.example.com/ld.png", "https://cdn.example.com/lazy.jpg",
		"https://cdn.example.com/l.jpg",
	} {
		if _, ok := found[want]; !ok {
			t.Fatalf("missing %s in %+v", want, candidates)
		}
	}
	for _, unwanted := range []string{"https://example.com/small-icon.png", "https://example.com/placeholder.gif", "https://cdn.example.com/s.jpg"} {
		if _, ok := found[unwanted]; ok {
			t.Fatalf("unwanted candidate %s", unwanted)
		}
	}

	cases := []struct {
		raw, base, want string
		ok              bool
	}{
		{"../a.png", "https://example.com/x/y", "https://example.com/a.png", true},
		{"data:image/png;base64,AAAA", page, "", false},
		{"/icon.svg", page, "", false},
		{"//cdn.example.com/a.jpg", page, "https://cdn.example.com/a.jpg", true},
		{"https://doubleclick.net/a.png", page, "", false},
		{"/1x1.gif", page, "", false},
		{"blob:https://example.com/x", page, "", false},
		{"javascript:alert(1)", page, "", false},
	}
	for _, tc := range cases {
		got, ok := ResolveImageURL(tc.raw, tc.base)
		if ok != tc.ok || (tc.ok && got != tc.want) {
			t.Fatalf("ResolveImageURL(%q, %q) = %q, %v; want %q, %v", tc.raw, tc.base, got, ok, tc.want, tc.ok)
		}
	}

	var manyBuilder strings.Builder
	for i := 0; i < 20; i++ {
		fmt.Fprintf(&manyBuilder, `<img src="/p%d.jpg" width="500" height="400">`, i)
	}
	many := manyBuilder.String()
	if got := ExtractImageCandidates(many, page, 4); len(got) != 4 {
		t.Fatalf("cap = %d, want 4", len(got))
	}
}

func TestFindImagesDownloadsAndDeduplicates(t *testing.T) {
	imgA := testPNG(t, 18, 18, 1)
	imgB := testPNG(t, 16, 16, 2)
	imgC := testPNG(t, 14, 14, 3)
	var server *httptest.Server
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/page":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = fmt.Fprintf(w, `<html><head>
<meta property="og:image" content="%s/img/a.png">
<meta name="twitter:image" content="%s/img/b.png">
<link rel="image_src" href="%s/img/c.png">
</head><body><img src="%s/img/c.png" width="300" height="300"></body></html>`, server.URL, server.URL, server.URL, server.URL)
		case "/img/a.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(imgA)
		case "/img/b.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(imgB)
		case "/img/c.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(imgC)
		default:
			http.NotFound(w, r)
		}
	})
	server = httptest.NewServer(handler)
	defer server.Close()
	cache := NewImageCache(t.TempDir(), config.ImagesConfig{CacheMaxBytes: 1 << 20, CacheMaxAgeDays: 7}, testLogger())
	finder := NewImageFinder(&safefetch.Client{AllowPrivate: true}, cache, testLogger())
	pageURL := server.URL + "/page"
	images, err := finder.FindImages(context.Background(), []string{pageURL}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(images) != 2 {
		t.Fatalf("downloaded %d images, want 2", len(images))
	}
	gotURLs := map[string]bool{}
	for _, img := range images {
		gotURLs[img.ImageURL] = true
		if img.PageURL != pageURL || img.SHA256 == "" || img.ContentType != "image/png" || img.Ext != "png" {
			t.Fatalf("found image = %+v", img)
		}
		if !strings.HasPrefix(img.Path, cache.Dir()+string(filepath.Separator)) {
			t.Fatalf("image path %q outside cache %q", img.Path, cache.Dir())
		}
		if int64(len(mustReadFile(t, img.Path))) != img.Bytes {
			t.Fatal("reported bytes differ from cached file")
		}
	}
	if !gotURLs[server.URL+"/img/a.png"] || !gotURLs[server.URL+"/img/b.png"] {
		t.Fatalf("download order/targets = %v", gotURLs)
	}

	direct, err := finder.DownloadToCache(context.Background(), server.URL+"/img/a.png", cache)
	if err != nil {
		t.Fatal(err)
	}
	if !direct.Dedup {
		t.Fatalf("re-download was not deduplicated: %+v", direct)
	}
	// An explicit cache argument is used by DownloadToCache.
	other := NewImageCache(t.TempDir(), config.ImagesConfig{CacheMaxBytes: 1 << 20, CacheMaxAgeDays: 7}, testLogger())
	otherHit, err := finder.DownloadToCache(context.Background(), server.URL+"/img/c.png", other)
	if err != nil || otherHit.Dedup || !strings.HasPrefix(otherHit.Path, other.Dir()+string(filepath.Separator)) {
		t.Fatalf("explicit cache result = %+v, %v", otherHit, err)
	}
}

func TestFindImagesSSRFSafetyAndPageLimit(t *testing.T) {
	var hits atomic.Int64
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><body><img src="/a.png" width="100" height="100"></body></html>`))
	})
	tlsServer := httptest.NewTLSServer(handler)
	defer tlsServer.Close()
	cache := NewImageCache(t.TempDir(), config.ImagesConfig{CacheMaxBytes: 1 << 20, CacheMaxAgeDays: 7}, testLogger())
	// Default safefetch client: private/loopback addresses must be rejected.
	finder := NewImageFinder(safefetch.New("test"), cache, testLogger())
	_, err := finder.FindImages(context.Background(), []string{tlsServer.URL + "/page"}, 1)
	if !errors.Is(err, safefetch.ErrBlockedURL) {
		t.Fatalf("private page error = %v, want ErrBlockedURL", err)
	}
	if _, err := finder.DownloadToCache(context.Background(), tlsServer.URL+"/a.png", nil); !errors.Is(err, safefetch.ErrBlockedURL) {
		t.Fatalf("private image error = %v, want ErrBlockedURL", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("private server was dialed %d times", hits.Load())
	}

	// Page bodies are capped at 2 MiB.
	bigServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(strings.Repeat("a", findPageMaxBytes+1)))
	}))
	defer bigServer.Close()
	allow := NewImageFinder(&safefetch.Client{AllowPrivate: true}, cache, testLogger())
	if _, err := allow.FindImages(context.Background(), []string{bigServer.URL + "/page"}, 1); !errors.Is(err, safefetch.ErrTooLarge) {
		t.Fatalf("oversize page error = %v, want ErrTooLarge", err)
	}
	// A non-HTML response is rejected by the page fetch.
	wrongType := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write([]byte("not html"))
	}))
	defer wrongType.Close()
	if _, err := allow.FindImages(context.Background(), []string{wrongType.URL + "/page"}, 1); err == nil || !strings.Contains(err.Error(), "not an html page") {
		t.Fatalf("wrong content-type error = %v", err)
	}
}
