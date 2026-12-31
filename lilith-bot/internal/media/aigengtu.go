package media

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"lilith-bot/internal/config"
)

// ErrAigengtuUnavailable means the configured archive/data.json was not found.
var ErrAigengtuUnavailable = errors.New("aigengtu archive unavailable")

// Tone is one caption-tone probability retained from the archive.
type Tone struct {
	ID          string  `json:"id"`
	Label       string  `json:"label"`
	Probability float64 `json:"probability"`
}

// Candidate is one archive search result. Ref is the stable identifier used by
// Lookup/Get/Materialize (currently the same value as ID).
type Candidate struct {
	ID        string  `json:"id"`
	Ref       string  `json:"ref"`
	Caption   string  `json:"caption"`
	Type      string  `json:"type"`
	TypeLabel string  `json:"typeLabel"`
	Tone      string  `json:"tone"`
	Tones     []Tone  `json:"tones"`
	Quote     float64 `json:"quote"`
	Story     string  `json:"story,omitempty"`
	Width     int     `json:"width,omitempty"`
	Height    int     `json:"height,omitempty"`
	SourceURL string  `json:"sourceUrl,omitempty"`
	Path      string  `json:"path,omitempty"`
}

// ToneInfo and CaptionTypeInfo expose the old fixed vocabularies.
type ToneInfo struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type CaptionTypeInfo struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// AigengtuStats is the loaded archive size per tone.
type AigengtuStats struct {
	Items  int            `json:"items"`
	ByTone map[string]int `json:"byTone"`
}

var aigToneInfos = []ToneInfo{
	{ID: "cute", Label: "可爱撒娇"},
	{ID: "sarcastic", Label: "阴阳怪气"},
	{ID: "self_deprecating", Label: "自嘲破防"},
	{ID: "healing", Label: "治愈安慰"},
	{ID: "aggressive", Label: "攻击怼人"},
	{ID: "chuuni_abstract", Label: "中二抽象"},
	{ID: "formal", Label: "正经说明"},
	{ID: "meaningless", Label: "无意义占位"},
}

var aigTypeInfos = []CaptionTypeInfo{
	{ID: "meme_caption", Label: "梗吐槽"},
	{ID: "character_line", Label: "角色台词"},
	{ID: "wordplay", Label: "谐音双关"},
	{ID: "rant", Label: "发疯宣泄"},
}

func aigToneLabel(id string) (string, bool) {
	for _, t := range aigToneInfos {
		if t.ID == id {
			return t.Label, true
		}
	}
	return "", false
}

func aigTypeLabel(id string) (string, bool) {
	for _, t := range aigTypeInfos {
		if t.ID == id {
			return t.Label, true
		}
	}
	return "", false
}

// AigengtuToneInfos returns a copy of the eight supported caption tones.
func AigengtuToneInfos() []ToneInfo { return append([]ToneInfo(nil), aigToneInfos...) }

// AigengtuTypeInfos returns a copy of the four supported caption types.
func AigengtuTypeInfos() []CaptionTypeInfo {
	return append([]CaptionTypeInfo(nil), aigTypeInfos...)
}

const (
	aigQuoteThreshold      = 0.35
	aigToneThreshold       = 0.5
	aigSuggestiveThreshold = 0.5
	aigCountDefault        = 10
	aigCountMax            = 20
)

var aigBlockedCaption = regexp.MustCompile(`(?i)我操|操你|妈的|他妈|傻逼|煞笔|婊子|妓女|约炮|上床|裸体|色情|强奸|滚你|死妈|尼玛`)

type aigRawRow struct {
	ID           string             `json:"id"`
	Alt          string             `json:"alt"`
	Name         string             `json:"name"`
	Story        string             `json:"story"`
	IsMeme       bool               `json:"is_meme"`
	Language     string             `json:"language"`
	CaptionType  string             `json:"caption_type"`
	QuoteValue   *float64           `json:"quote_value"`
	CaptionTones map[string]float64 `json:"caption_tones"`
	Src          string             `json:"src"`
	Original     string             `json:"original"`
	Width        int                `json:"w"`
	Height       int                `json:"h"`
}

type aigItem struct {
	id        string
	caption   string
	story     string
	typ       string
	typeLabel string
	tones     []Tone
	quote     float64
	width     int
	height    int
	imagePath string
	sourceURL string
}

// Aigengtu reads one local aigengtu archive. The JSON is parsed lazily and
// reloaded when data.json's mtime or size changes.
type Aigengtu struct {
	root     string
	dataPath string
	dataDir  string
	cache    *ImageCache
	log      *slog.Logger
	mu       sync.Mutex
	loaded   bool
	mtime    time.Time
	size     int64
	items    map[string]*aigItem
	byTone   map[string][]*aigItem
}

// NewAigengtu locates <archiveRoot>/archive/data.json or <archiveRoot>/data.json.
// A missing archive returns an unavailable instance and a nil error, so startup
// is not blocked; an invalid root argument is reported as an error.
func NewAigengtu(cfg config.AigengtuConfig, cache *ImageCache, log *slog.Logger) (*Aigengtu, error) {
	a := &Aigengtu{cache: cache, log: loggerOr(log)}
	root := expandHome(strings.TrimSpace(cfg.ArchiveRoot))
	if root != "" {
		abs, err := filepath.Abs(root)
		if err != nil {
			return nil, fmt.Errorf("resolve aigengtu archive root: %w", err)
		}
		a.root = abs
		for _, candidate := range []string{
			filepath.Join(abs, "archive", "data.json"),
			filepath.Join(abs, "data.json"),
		} {
			if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
				a.dataPath = candidate
				a.dataDir = filepath.Dir(candidate)
				if realDir, rerr := filepath.EvalSymlinks(a.dataDir); rerr == nil {
					a.dataDir = realDir
				}
				break
			}
		}
	}
	return a, nil
}

// Available reports whether a data.json was found. It does not require parsing.
func (a *Aigengtu) Available() bool {
	if a == nil || a.dataPath == "" {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	info, err := os.Stat(a.dataPath)
	return err == nil && info.Mode().IsRegular()
}

// DataPath returns the resolved data.json path (empty when unavailable).
func (a *Aigengtu) DataPath() string {
	if a == nil {
		return ""
	}
	return a.dataPath
}

// Root returns the resolved archive root.
func (a *Aigengtu) Root() string {
	if a == nil {
		return ""
	}
	return a.root
}

func (a *Aigengtu) ensureLoadedLocked() error {
	if a.dataPath == "" {
		return ErrAigengtuUnavailable
	}
	info, err := os.Stat(a.dataPath)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrAigengtuUnavailable, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: data.json is not a regular file", ErrAigengtuUnavailable)
	}
	if a.loaded && info.ModTime().Equal(a.mtime) && info.Size() == a.size {
		return nil
	}
	data, err := os.ReadFile(a.dataPath)
	if err != nil {
		return fmt.Errorf("read aigengtu data.json: %w", err)
	}
	var rows []aigRawRow
	if err := json.Unmarshal(data, &rows); err != nil {
		return fmt.Errorf("parse aigengtu data.json: %w", err)
	}
	if len(rows) == 0 {
		return errors.New("aigengtu data.json is empty")
	}
	items := make(map[string]*aigItem)
	byTone := make(map[string][]*aigItem, len(aigToneInfos))
	for _, t := range aigToneInfos {
		byTone[t.ID] = []*aigItem{}
	}
	for _, row := range rows {
		item, ok := a.normalizeRow(row)
		if !ok {
			continue
		}
		if _, exists := items[item.id]; exists {
			a.log.Warn("aigengtu duplicate id skipped", "id", item.id)
			continue
		}
		items[item.id] = item
		for _, tone := range item.tones {
			byTone[tone.ID] = append(byTone[tone.ID], item)
		}
	}
	a.items = items
	a.byTone = byTone
	a.mtime = info.ModTime()
	a.size = info.Size()
	a.loaded = true
	return nil
}

// Stats returns the number of indexed items and per-tone counts.
func (a *Aigengtu) Stats() (AigengtuStats, error) {
	if a == nil {
		return AigengtuStats{}, ErrAigengtuUnavailable
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ensureLoadedLocked(); err != nil {
		return AigengtuStats{}, err
	}
	stats := AigengtuStats{Items: len(a.items), ByTone: make(map[string]int, len(a.byTone))}
	for _, t := range aigToneInfos {
		stats.ByTone[t.ID] = len(a.byTone[t.ID])
	}
	return stats, nil
}

func (a *Aigengtu) normalizeRow(row aigRawRow) (*aigItem, bool) {
	id := strings.TrimSpace(row.ID)
	caption := strings.TrimSpace(row.Alt)
	if caption == "" {
		caption = strings.TrimSpace(row.Name)
	}
	if id == "" || caption == "" {
		return nil, false
	}
	if !row.IsMeme || row.Language != "zh" {
		return nil, false
	}
	typeLabel, ok := aigTypeLabel(row.CaptionType)
	if !ok {
		return nil, false
	}
	// Strict quote threshold: missing/NaN rows do not pass (fixes the old JS
	// NaN comparison bug).
	if row.QuoteValue == nil || *row.QuoteValue < aigQuoteThreshold {
		return nil, false
	}
	if row.CaptionTones == nil {
		return nil, false
	}
	if v, ok := row.CaptionTones["suggestive"]; ok && v >= aigSuggestiveThreshold {
		return nil, false
	}
	if aigBlockedCaption.MatchString(caption) {
		return nil, false
	}
	if _, ok := cleanRelativePath(row.Src); !ok {
		return nil, false
	}
	imagePath, err := resolveInside(a.dataDir, row.Src)
	if err != nil {
		return nil, false
	}
	tones := make([]Tone, 0, len(aigToneInfos))
	for _, t := range aigToneInfos {
		prob, ok := row.CaptionTones[t.ID]
		if !ok || prob < aigToneThreshold {
			continue
		}
		tones = append(tones, Tone{ID: t.ID, Label: t.Label, Probability: prob})
	}
	sort.SliceStable(tones, func(i, j int) bool { return tones[i].Probability > tones[j].Probability })
	if len(tones) == 0 {
		return nil, false
	}
	return &aigItem{
		id: id, caption: caption, story: strings.TrimSpace(row.Story),
		typ: row.CaptionType, typeLabel: typeLabel, tones: tones,
		quote: *row.QuoteValue, width: row.Width, height: row.Height,
		imagePath: imagePath, sourceURL: strings.TrimSpace(row.Original),
	}, true
}

// Search picks up to count unique random captions from one tone. text, when
// non-empty, requires every whitespace-separated word to occur in the caption.
// Selection is uniform (old semantics; quote/probability are not weights).
func (a *Aigengtu) Search(text, tone string, count int) ([]Candidate, error) {
	if a == nil {
		return nil, ErrAigengtuUnavailable
	}
	if _, ok := aigToneLabel(tone); !ok {
		return nil, fmt.Errorf("unknown aigengtu tone %q", tone)
	}
	if count == 0 {
		count = aigCountDefault
	}
	if count < 1 || count > aigCountMax {
		return nil, fmt.Errorf("aigengtu count must be 1..%d, got %d", aigCountMax, count)
	}
	words := strings.Fields(strings.ToLower(strings.TrimSpace(text)))
	a.mu.Lock()
	err := a.ensureLoadedLocked()
	if err != nil {
		a.mu.Unlock()
		return nil, err
	}
	pool := a.byTone[tone]
	var candidates []Candidate
	for _, item := range pool {
		if !containsAllWords(item.caption, words) {
			continue
		}
		candidates = append(candidates, candidateFromItem(item, tone))
	}
	a.mu.Unlock()
	if len(candidates) == 0 {
		return []Candidate{}, nil
	}
	// Partial Fisher-Yates shuffle for a uniform sample without replacement.
	limit := count
	if limit > len(candidates) {
		limit = len(candidates)
	}
	for i := 0; i < limit; i++ {
		j := i + rand.IntN(len(candidates)-i)
		candidates[i], candidates[j] = candidates[j], candidates[i]
	}
	return candidates[:limit], nil
}

func containsAllWords(haystack string, words []string) bool {
	if len(words) == 0 {
		return true
	}
	lower := strings.ToLower(haystack)
	for _, w := range words {
		if !strings.Contains(lower, w) {
			return false
		}
	}
	return true
}

func candidateFromItem(item *aigItem, tone string) Candidate {
	tones := make([]Tone, len(item.tones))
	copy(tones, item.tones)
	return Candidate{
		ID: item.id, Ref: item.id, Caption: item.caption,
		Type: item.typ, TypeLabel: item.typeLabel, Tone: tone, Tones: tones,
		Quote: item.quote, Story: item.story, Width: item.width, Height: item.height,
		SourceURL: item.sourceURL,
	}
}

// Lookup returns metadata for one exact id.
func (a *Aigengtu) Lookup(id string) (Candidate, error) {
	if a == nil {
		return Candidate{}, ErrAigengtuUnavailable
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ensureLoadedLocked(); err != nil {
		return Candidate{}, err
	}
	item, ok := a.items[strings.TrimSpace(id)]
	if !ok {
		return Candidate{}, fmt.Errorf("unknown aigengtu id %q", id)
	}
	c := candidateFromItem(item, "")
	if len(c.Tones) > 0 {
		c.Tone = c.Tones[0].ID
	}
	return c, nil
}

func (a *Aigengtu) readItemLocked(item *aigItem) ([]byte, string, error) {
	// Re-check containment at read time in case the archive was modified after
	// loading. item.imagePath was already resolved under dataDir at load time.
	component, relErr := filepath.Rel(a.dataDir, item.imagePath)
	if relErr != nil || strings.HasPrefix(component, "..") {
		component = filepath.Base(item.imagePath)
	}
	path, err := resolveInside(a.dataDir, component)
	if err != nil {
		return nil, "", fmt.Errorf("read aigengtu image: %w", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", fmt.Errorf("read aigengtu image: %w", err)
	}
	meta, ok := DetectImage(data)
	if !ok {
		return nil, "", errors.New("aigengtu image has unsupported bytes")
	}
	return data, meta.Ext, nil
}

// Get returns one exact image and its magic-byte extension.
func (a *Aigengtu) Get(id string) ([]byte, string, error) {
	if a == nil {
		return nil, "", ErrAigengtuUnavailable
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ensureLoadedLocked(); err != nil {
		return nil, "", err
	}
	item, ok := a.items[strings.TrimSpace(id)]
	if !ok {
		return nil, "", fmt.Errorf("unknown aigengtu id %q", id)
	}
	return a.readItemLocked(item)
}

// Materialize copies one exact archive image into the per-bot ImageCache. If
// cache is nil the cache passed to NewAigengtu is used. The returned path is in
// tmp/images.
func (a *Aigengtu) Materialize(id string, cache *ImageCache) (string, error) {
	if a == nil {
		return "", ErrAigengtuUnavailable
	}
	a.mu.Lock()
	if err := a.ensureLoadedLocked(); err != nil {
		a.mu.Unlock()
		return "", err
	}
	item, ok := a.items[strings.TrimSpace(id)]
	if !ok {
		a.mu.Unlock()
		return "", fmt.Errorf("unknown aigengtu id %q", id)
	}
	if cache == nil {
		cache = a.cache
	}
	if cache == nil {
		a.mu.Unlock()
		return "", errors.New("aigengtu materialize: no image cache configured")
	}
	data, ext, err := a.readItemLocked(item)
	source := item.sourceURL
	a.mu.Unlock()
	if err != nil {
		return "", err
	}
	cached, err := cache.Put(data, ext, source, "https://aigengtu.com/")
	if err != nil {
		return "", fmt.Errorf("materialize aigengtu image: %w", err)
	}
	return cached.Path, nil
}

// Reload forces the next Search/Lookup/Get to re-read data.json even if mtime
// and size are unchanged. Tests and a manual admin action can use it.
func (a *Aigengtu) Reload() {
	if a == nil {
		return
	}
	a.mu.Lock()
	a.loaded = false
	a.mu.Unlock()
}
