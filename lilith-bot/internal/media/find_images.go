package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"lilith-bot/internal/safefetch"
)

const (
	findPageMaxBytes        = 2 * 1024 * 1024
	findPageTimeout         = 15 * time.Second
	findImageMaxBytes       = 20 * 1024 * 1024
	findImageTimeout        = 15 * time.Second
	findCandidateLimit      = 8
	findMaxPages            = 5
	findMaxDownloadAttempts = 8
)

// ImageCandidate is one ranked image URL extracted from a page.
type ImageCandidate struct {
	URL     string `json:"url"`
	Score   int    `json:"score"`
	Source  string `json:"source"`
	Width   int    `json:"width,omitempty"`
	Height  int    `json:"height,omitempty"`
	PageURL string `json:"pageUrl,omitempty"`
}

// FoundImage is one downloaded search result in the ImageCache.
type FoundImage struct {
	Path        string `json:"path"`
	Bytes       int64  `json:"bytes"`
	ContentType string `json:"contentType"`
	ImageURL    string `json:"imageUrl"`
	PageURL     string `json:"pageUrl,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	Ext         string `json:"ext,omitempty"`
}

// ImageFinder performs web-page image discovery and caches up to 8 downloads.
type ImageFinder struct {
	sf    *safefetch.Client
	cache *ImageCache
	log   *slog.Logger
}

// NewImageFinder builds the finder. sf/cache may be nil; methods report errors
// when a cache is required.
func NewImageFinder(sf *safefetch.Client, cache *ImageCache, log *slog.Logger) *ImageFinder {
	if sf == nil {
		sf = safefetch.New("lilith-bot/1.0")
	}
	return &ImageFinder{sf: sf, cache: cache, log: loggerOr(log)}
}

var (
	imageMetaRe  = regexp.MustCompile(`(?is)<meta\b[^>]*>`)
	imageLinkRe  = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	imageImgRe   = regexp.MustCompile(`(?is)<img\b[^>]*>`)
	imageLDRe    = regexp.MustCompile(`(?is)<script\b[^>]*type\s*=\s*["']application/ld\+json["'][^>]*>(.*?)</script>`)
	imageSVGRe   = regexp.MustCompile(`(?i)\.svg($|\?)`)
	imageTinyRe  = regexp.MustCompile(`(?i)(^|/)(1x1|pixel|spacer|blank)\.(gif|png)`)
	imageDataURI = regexp.MustCompile(`(?i)^(data|blob|javascript):`)
	imageAttrRe  = map[string]*regexp.Regexp{}
)

var imageAttrNames = []string{
	"property", "name", "content", "rel", "href", "src", "data-src", "data-original",
	"srcset", "width", "height",
}

func init() {
	for _, name := range imageAttrNames {
		imageAttrRe[name] = regexp.MustCompile(`(?i)(?:^|\s)` + regexp.QuoteMeta(name) + `\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	}
}

func imageAttr(tag, name string) string {
	pattern := imageAttrRe[name]
	if pattern == nil {
		pattern = regexp.MustCompile(`(?i)(?:^|\s)` + regexp.QuoteMeta(name) + `\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	}
	match := pattern.FindStringSubmatch(tag)
	if match == nil {
		return ""
	}
	for _, value := range match[1:] {
		if value != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// ResolveImageURL resolves a page reference into a public-looking http(s) URL
// and drops data/blob/javascript, svg, placeholder and tracker references.
func ResolveImageURL(raw, baseURL string) (string, bool) {
	value := strings.TrimSpace(raw)
	if value == "" || imageDataURI.MatchString(value) {
		return "", false
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return "", false
	}
	ref, err := url.Parse(value)
	if err != nil {
		return "", false
	}
	u := base.ResolveReference(ref)
	if scheme := strings.ToLower(u.Scheme); scheme != "http" && scheme != "https" {
		return "", false
	}
	if u.User != nil {
		return "", false
	}
	href := u.String()
	lower := strings.ToLower(href)
	if strings.ContainsAny(href, "<> \t\r\n") || strings.Contains(lower, "&lt;") || strings.Contains(lower, "&gt;") {
		return "", false
	}
	if imageSVGRe.MatchString(lower) {
		return "", false
	}
	if imageTinyRe.MatchString(lower) {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	for _, tracker := range []string{"doubleclick.", "google-analytics.", "googletagmanager.", "scorecardresearch."} {
		if strings.Contains(host, tracker) {
			return "", false
		}
	}
	return href, true
}

func parseLeadingFloat(s string) float64 {
	s = strings.TrimSpace(s)
	end := 0
	dot := false
	for end < len(s) {
		c := s[end]
		if c >= '0' && c <= '9' {
			end++
			continue
		}
		if c == '.' && !dot {
			dot = true
			end++
			continue
		}
		break
	}
	if end == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(s[:end], 64)
	return v
}

func parseLeadingInt(s string) int {
	s = strings.TrimSpace(s)
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if end == 0 {
		return 0
	}
	v, _ := strconv.Atoi(s[:end])
	return v
}

func pickFromSrcset(srcset string) string {
	type entry struct {
		url    string
		weight float64
	}
	var entries []entry
	for _, part := range strings.Split(srcset, ",") {
		fields := strings.Fields(part)
		if len(fields) == 0 {
			continue
		}
		weight := 0.0
		if len(fields) > 1 {
			weight = parseLeadingFloat(fields[1])
		}
		entries = append(entries, entry{url: fields[0], weight: weight})
	}
	if len(entries) == 0 {
		return ""
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].weight > entries[j].weight })
	return entries[0].url
}

func jsonLDImages(html string) []string {
	var found []string
	for _, match := range imageLDRe.FindAllStringSubmatch(html, -1) {
		var data any
		if err := json.Unmarshal([]byte(match[1]), &data); err != nil {
			continue
		}
		walkJSONLD(data, &found)
	}
	return found
}

func walkJSONLD(node any, found *[]string) {
	switch value := node.(type) {
	case []any:
		for _, item := range value {
			walkJSONLD(item, found)
		}
	case map[string]any:
		if image, ok := value["image"]; ok {
			switch iv := image.(type) {
			case string:
				*found = append(*found, iv)
			case []any:
				for _, item := range iv {
					if s, ok := item.(string); ok {
						*found = append(*found, s)
					}
				}
			case map[string]any:
				if s, ok := iv["url"].(string); ok {
					*found = append(*found, s)
				}
			}
		}
		for _, child := range value {
			switch child.(type) {
			case []any, map[string]any:
				walkJSONLD(child, found)
			}
		}
	}
}

// ExtractImageCandidates ranks Open Graph/Twitter/image_src/JSON-LD/<img>
// candidates using the legacy scores and filters.
func ExtractImageCandidates(html, baseURL string, limit int) []ImageCandidate {
	if limit <= 0 {
		limit = findCandidateLimit
	}
	type scored struct {
		ImageCandidate
	}
	byURL := map[string]int{}
	list := make([]scored, 0)
	add := func(raw string, score int, source string, width, height int) {
		href, ok := ResolveImageURL(raw, baseURL)
		if !ok {
			return
		}
		candidate := ImageCandidate{
			URL: href, Score: score, Source: source,
			Width: width, Height: height,
		}
		if index, exists := byURL[href]; exists {
			if list[index].Score >= score {
				return
			}
			list[index] = scored{ImageCandidate: candidate}
			return
		}
		byURL[href] = len(list)
		list = append(list, scored{ImageCandidate: candidate})
	}
	metaScores := map[string]int{
		"og:image": 100, "og:image:url": 100, "og:image:secure_url": 100,
		"twitter:image": 90, "twitter:image:src": 90,
	}
	for _, tag := range imageMetaRe.FindAllString(html, -1) {
		key := imageAttr(tag, "property")
		if key == "" {
			key = imageAttr(tag, "name")
		}
		key = strings.ToLower(key)
		score, ok := metaScores[key]
		if !ok {
			continue
		}
		add(imageAttr(tag, "content"), score, key, 0, 0)
	}
	for _, tag := range imageLinkRe.FindAllString(html, -1) {
		if strings.ToLower(imageAttr(tag, "rel")) != "image_src" {
			continue
		}
		add(imageAttr(tag, "href"), 80, "image_src", 0, 0)
	}
	for _, raw := range jsonLDImages(html) {
		add(raw, 70, "json-ld", 0, 0)
	}
	for _, tag := range imageImgRe.FindAllString(html, -1) {
		width := parseLeadingInt(imageAttr(tag, "width"))
		height := parseLeadingInt(imageAttr(tag, "height"))
		areaScore := 0
		if width > 0 && height > 0 {
			areaScore = int(math.Floor(float64(width*height)/5000 + 0.5))
			if areaScore > 60 {
				areaScore = 60
			}
		}
		if width > 0 && width < 64 {
			continue
		}
		if height > 0 && height < 64 {
			continue
		}
		source := imageAttr(tag, "data-src")
		if source == "" {
			source = imageAttr(tag, "data-original")
		}
		if source == "" {
			source = pickFromSrcset(imageAttr(tag, "srcset"))
		}
		if source == "" {
			source = imageAttr(tag, "src")
		}
		add(source, 40+areaScore, "img", width, height)
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Score > list[j].Score })
	if len(list) > limit {
		list = list[:limit]
	}
	out := make([]ImageCandidate, 0, len(list))
	for _, item := range list {
		out = append(out, item.ImageCandidate)
	}
	return out
}

func (f *ImageFinder) fetchPage(ctx context.Context, rawURL string) (string, string, error) {
	ctx = ctxOrBackground(ctx)
	res, err := f.sf.Fetch(ctx, rawURL, safefetch.Options{
		MaxBytes: findPageMaxBytes, Timeout: findPageTimeout, AllowHTTP: f.sf.AllowPrivate,
	})
	if err != nil {
		return "", "", fmt.Errorf("fetch image page: %w", redactError(err))
	}
	typ := strings.ToLower(res.ContentType)
	if typ != "" && !strings.Contains(typ, "html") && !strings.HasPrefix(typ, "text/") {
		return "", "", fmt.Errorf("not an html page: %s", res.ContentType)
	}
	finalURL := res.FinalURL
	if finalURL == "" {
		finalURL = rawURL
	}
	return string(res.Body), finalURL, nil
}

// DownloadToCache downloads one public image through safefetch and stores it in
// cache (or the finder's default cache when cache is nil).
func (f *ImageFinder) DownloadToCache(ctx context.Context, rawURL string, cache *ImageCache) (CachedImage, error) {
	if cache == nil {
		cache = f.cache
	}
	if cache == nil {
		return CachedImage{}, errors.New("image finder has no cache")
	}
	return f.downloadToCache(ctxOrBackground(ctx), rawURL, rawURL, cache)
}

func (f *ImageFinder) downloadToCache(ctx context.Context, rawURL, pageURL string, cache *ImageCache) (CachedImage, error) {
	res, err := f.sf.Fetch(ctx, rawURL, safefetch.Options{
		MaxBytes: findImageMaxBytes, Timeout: findImageTimeout, AllowHTTP: f.sf.AllowPrivate,
	})
	if err != nil {
		return CachedImage{}, fmt.Errorf("download image: %w", redactError(err))
	}
	meta, ok := DetectImage(res.Body)
	if !ok {
		return CachedImage{}, errors.New("downloaded bytes are not a supported image")
	}
	cached, err := cache.Put(res.Body, meta.Ext, rawURL, pageURL)
	if err != nil {
		return CachedImage{}, fmt.Errorf("cache image: %w", err)
	}
	return cached, nil
}

// FindImages fetches up to five pages, extracts ranked image candidates and
// downloads at most eight attempts/limit images into the finder's cache. Pages
// are supplied by the caller (usually internal/search SearXNG results).
func (f *ImageFinder) FindImages(ctx context.Context, pages []string, limit int) ([]FoundImage, error) {
	if f == nil {
		return nil, errors.New("image finder is nil")
	}
	if f.cache == nil {
		return nil, errors.New("image finder has no cache")
	}
	if limit <= 0 {
		limit = 3
	}
	if limit > 8 {
		limit = 8
	}
	ctx = ctxOrBackground(ctx)
	type candidate struct {
		ImageCandidate
		PageURL string
	}
	seen := map[string]bool{}
	var candidates []candidate
	var pageErrs []error
	for pageIndex, page := range pages {
		if pageIndex >= findMaxPages {
			break
		}
		html, finalURL, err := f.fetchPage(ctx, page)
		if err != nil {
			pageErrs = append(pageErrs, fmt.Errorf("%s: %w", redactURLQueries(page), err))
			f.log.Debug("find-images page skipped", "page", page, "err", err)
			continue
		}
		for _, found := range ExtractImageCandidates(html, finalURL, findCandidateLimit) {
			if seen[found.URL] {
				continue
			}
			seen[found.URL] = true
			candidates = append(candidates, candidate{ImageCandidate: found, PageURL: finalURL})
		}
		if len(candidates) >= limit*4 {
			break
		}
	}
	if len(candidates) == 0 {
		if len(pageErrs) > 0 {
			return nil, errors.Join(pageErrs...)
		}
		return []FoundImage{}, nil
	}
	if len(candidates) > limit*3 {
		candidates = candidates[:limit*3]
	}
	images := make([]FoundImage, 0, limit)
	var downloadErrs []error
	attempts := 0
	for _, cand := range candidates {
		if len(images) >= limit || attempts >= findMaxDownloadAttempts {
			break
		}
		attempts++
		cached, err := f.downloadToCache(ctx, cand.URL, cand.PageURL, f.cache)
		if err != nil {
			downloadErrs = append(downloadErrs, fmt.Errorf("%s: %w", redactURLQueries(cand.URL), err))
			f.log.Debug("find-images download skipped", "url", cand.URL, "err", err)
			continue
		}
		images = append(images, FoundImage{
			Path: cached.Path, Bytes: cached.Bytes, ContentType: cached.ContentType,
			ImageURL: cand.URL, PageURL: cand.PageURL, SHA256: cached.SHA256, Ext: cached.Ext,
		})
	}
	if len(images) == 0 && len(downloadErrs) > 0 {
		return nil, errors.Join(downloadErrs...)
	}
	return images, nil
}
