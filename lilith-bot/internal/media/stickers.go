package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"lilith-bot/internal/config"
)

const (
	defaultStickerMinCount = 2
	defaultStickerMaxCount = 200
	defaultStickerMaxBytes = 200 * 1024 * 1024
	defaultStickerMaxAge   = 90
	stickerLabelMaxLen     = 80
	stickerLabelsMax       = 5
	stickerSearchDefault   = 5
	stickerSearchMax       = 10
	stickerIndexVersion    = 1
)

// ErrStickerTooLarge is returned when one image exceeds stickers.maxBytes.
var ErrStickerTooLarge = errors.New("sticker exceeds maxBytes")

// StickerHit is one search result. Path is absolute and inside StickerLibrary.Dir().
type StickerHit struct {
	Path       string   `json:"path"`
	Hash       string   `json:"hash"`
	Count      int      `json:"count"`
	Labels     []string `json:"labels"`
	LastSeenAt string   `json:"lastSeenAt"`
}

// StickerStats corresponds to the old {count,bytes,dir} plus tracked entries.
type StickerStats struct {
	Count   int    `json:"count"` // promoted stickers with an existing file
	Tracked int    `json:"tracked"`
	Bytes   int64  `json:"bytes"`
	Dir     string `json:"dir"`
}

type stickerIndex struct {
	Version  int                     `json:"version"`
	Stickers map[string]stickerEntry `json:"stickers"`
}

// stickerEntry keeps the legacy field names. contentType is advisory for new
// consumers; old files remain readable without it.
type stickerEntry struct {
	Hash        string   `json:"hash,omitempty"`
	Ext         string   `json:"ext"`
	Count       int      `json:"count"`
	Senders     []string `json:"senders"`
	Labels      []string `json:"labels"`
	FirstSeenAt string   `json:"firstSeenAt"`
	LastSeenAt  string   `json:"lastSeenAt"`
	Promoted    bool     `json:"promoted"`
	ContentType string   `json:"contentType,omitempty"`
}

// StickerLibrary is the per-bot library of images reused in chat.
type StickerLibrary struct {
	botRoot  string
	dir      string
	log      *slog.Logger
	minCount int
	maxCount int
	maxBytes int64
	maxAge   time.Duration
	now      func() time.Time
	mu       sync.Mutex
	loaded   bool
	index    *stickerIndex
	diskMod  time.Time
	diskSize int64
	initErr  error
}

// NewStickerLibrary creates the library at <botRoot>/stickers. The caller is
// responsible for honouring stickers.enabled.
func NewStickerLibrary(botRoot string, cfg config.StickersConfig, log *slog.Logger) *StickerLibrary {
	l := &StickerLibrary{log: loggerOr(log), now: time.Now}
	abs, err := filepath.Abs(botRoot)
	if err != nil {
		l.initErr = fmt.Errorf("resolve bot root: %w", err)
		abs = botRoot
	}
	if strings.TrimSpace(botRoot) == "" {
		l.initErr = errors.New("empty bot root")
	}
	l.botRoot = abs
	l.dir = filepath.Join(abs, "stickers")
	l.minCount = intOrDefault(cfg.MinCount, defaultStickerMinCount)
	l.maxCount = intOrDefault(cfg.MaxCount, defaultStickerMaxCount)
	l.maxBytes = int64OrDefault(int64(cfg.MaxBytes), defaultStickerMaxBytes)
	l.maxAge = time.Duration(intOrDefault(cfg.MaxAgeDays, defaultStickerMaxAge)) * 24 * time.Hour
	if l.initErr == nil {
		if err := os.MkdirAll(l.dir, 0o755); err != nil {
			l.initErr = fmt.Errorf("create sticker directory: %w", err)
		}
	}
	if l.initErr == nil {
		l.mu.Lock()
		err := l.ensureLoadedLocked()
		l.mu.Unlock()
		if err != nil {
			l.initErr = err
		}
	}
	return l
}

// Dir returns the absolute sticker directory.
func (l *StickerLibrary) Dir() string { return l.dir }

func (l *StickerLibrary) indexPath() string { return filepath.Join(l.dir, imageIndexName) }

// StickerHash is the stable legacy hash: SHA-256 first 20 lowercase hex chars.
func StickerHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])[:20]
}

func allowedStickerExt(ext string) bool {
	switch normalizeExt(ext) {
	case "png", "jpg", "jpeg", "gif", "webp":
		return true
	}
	return false
}

func validStickerHash(hash string) bool {
	if hash == "" || len(hash) > 128 || hash == "." || hash == ".." {
		return false
	}
	for _, r := range hash {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

func (l *StickerLibrary) ensureLoadedLocked() error {
	if l.initErr != nil {
		return l.initErr
	}
	info, statErr := os.Stat(l.indexPath())
	if l.loaded && statErr == nil && info.ModTime().Equal(l.diskMod) && info.Size() == l.diskSize {
		return nil
	}
	if l.loaded && os.IsNotExist(statErr) {
		return nil // an operator removed the mirror; keep the in-memory view until next save
	}
	if statErr != nil && !os.IsNotExist(statErr) {
		return fmt.Errorf("stat sticker index: %w", statErr)
	}
	idx := &stickerIndex{Version: stickerIndexVersion, Stickers: map[string]stickerEntry{}}
	haveIndex := false
	data, err := os.ReadFile(l.indexPath())
	if err == nil {
		haveIndex = true
		parsed := &stickerIndex{}
		if uerr := json.Unmarshal(data, parsed); uerr != nil {
			backup, berr := backupCorrupt(l.indexPath())
			if berr != nil {
				return fmt.Errorf("backup corrupt sticker index: %w", berr)
			}
			l.log.Warn("sticker index corrupt; rebuilding", "path", l.indexPath(), "backup", backup)
		} else {
			if parsed.Version == 0 {
				parsed.Version = stickerIndexVersion
			}
			if parsed.Stickers == nil {
				parsed.Stickers = map[string]stickerEntry{}
			}
			for hash, e := range parsed.Stickers {
				if e.Hash == "" {
					e.Hash = hash
				}
				idx.Stickers[hash] = e
			}
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("read sticker index: %w", err)
	}
	if !haveIndex || len(idx.Stickers) == 0 {
		rebuild, rerr := l.rebuildFromFilesLocked()
		if rerr != nil {
			return rerr
		}
		if len(idx.Stickers) == 0 || !haveIndex {
			idx = rebuild
		}
	}
	// Adopt any promoted-looking files not represented in the index.
	if err := l.adoptOrphansLocked(idx); err != nil {
		return err
	}
	l.index = idx
	l.loaded = true
	l.recordDiskStatLocked()
	if err := l.saveIndexLocked(); err != nil {
		return err
	}
	return nil
}

func (l *StickerLibrary) recordDiskStatLocked() {
	if info, err := os.Stat(l.indexPath()); err == nil {
		l.diskMod = info.ModTime()
		l.diskSize = info.Size()
	} else {
		l.diskMod = time.Time{}
		l.diskSize = 0
	}
}

func (l *StickerLibrary) rebuildFromFilesLocked() (*stickerIndex, error) {
	idx := &stickerIndex{Version: stickerIndexVersion, Stickers: map[string]stickerEntry{}}
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return idx, nil
		}
		return nil, fmt.Errorf("scan sticker directory: %w", err)
	}
	for _, de := range entries {
		if !de.Type().IsRegular() {
			continue
		}
		hash, ext, ok := splitStickerFile(de.Name())
		if !ok {
			continue
		}
		info, err := de.Info()
		if err != nil {
			continue
		}
		at := info.ModTime().UTC().Format(time.RFC3339Nano)
		idx.Stickers[hash] = stickerEntry{
			Hash: hash, Ext: ext, Count: 1, Senders: []string{}, Labels: []string{},
			FirstSeenAt: at, LastSeenAt: at, Promoted: true,
			ContentType: mimeForExt(ext),
		}
	}
	return idx, nil
}

func (l *StickerLibrary) adoptOrphansLocked(idx *stickerIndex) error {
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("scan sticker directory: %w", err)
	}
	for _, de := range entries {
		if !de.Type().IsRegular() {
			continue
		}
		hash, ext, ok := splitStickerFile(de.Name())
		if !ok {
			continue
		}
		if _, exists := idx.Stickers[hash]; exists {
			continue
		}
		info, err := de.Info()
		if err != nil {
			continue
		}
		at := info.ModTime().UTC().Format(time.RFC3339Nano)
		idx.Stickers[hash] = stickerEntry{
			Hash: hash, Ext: ext, Count: 1, Senders: []string{}, Labels: []string{},
			FirstSeenAt: at, LastSeenAt: at, Promoted: true,
			ContentType: mimeForExt(ext),
		}
	}
	return nil
}

func splitStickerFile(name string) (hash, ext string, ok bool) {
	if name == imageIndexName || strings.HasPrefix(name, imageIndexName+".") {
		return "", "", false
	}
	dot := strings.LastIndex(name, ".")
	if dot <= 0 || dot == len(name)-1 {
		return "", "", false
	}
	hash = name[:dot]
	ext = normalizeExt(name[dot+1:])
	if !allowedStickerExt(ext) || !validStickerHash(hash) {
		return "", "", false
	}
	return hash, ext, true
}

func (l *StickerLibrary) saveIndexLocked() error {
	if l.index == nil {
		l.index = &stickerIndex{Version: stickerIndexVersion, Stickers: map[string]stickerEntry{}}
	}
	l.index.Version = stickerIndexVersion
	if l.index.Stickers == nil {
		l.index.Stickers = map[string]stickerEntry{}
	}
	for hash, e := range l.index.Stickers {
		e.Hash = hash
		if e.Senders == nil {
			e.Senders = []string{}
		}
		if e.Labels == nil {
			e.Labels = []string{}
		}
		l.index.Stickers[hash] = e
	}
	data, err := json.MarshalIndent(l.index, "", "  ")
	if err != nil {
		return fmt.Errorf("encode sticker index: %w", err)
	}
	data = append(data, '\n')
	if err := atomicWriteFile(l.indexPath(), data, 0o640); err != nil {
		return fmt.Errorf("write sticker index: %w", err)
	}
	l.recordDiskStatLocked()
	return nil
}

// Record observes one inbound image. The hash parameter is accepted for
// compatibility but the content hash is always recomputed from data so the
// sha256[:20] rule cannot be bypassed. When count >= minCount or at least two
// distinct senders have been seen, the bytes are written to <hash>.<ext>.
func (l *StickerLibrary) Record(ctx context.Context, hash string, data []byte, ext, contentType, label, sender string) error {
	if l.initErr != nil {
		return l.initErr
	}
	if err := ctxOrBackground(ctx).Err(); err != nil {
		return err
	}
	if len(data) == 0 {
		return errors.New("sticker record: empty data")
	}
	if l.maxBytes > 0 && int64(len(data)) > l.maxBytes {
		return fmt.Errorf("sticker record: %d bytes: %w", len(data), ErrStickerTooLarge)
	}
	ext = normalizeExt(ext)
	if !allowedStickerExt(ext) {
		if meta, ok := DetectImage(data); ok && allowedStickerExt(meta.Ext) {
			ext = meta.Ext
		} else {
			return fmt.Errorf("sticker record: unsupported extension %q", ext)
		}
	}
	if contentType == "" {
		contentType = mimeForExt(ext)
	}
	computed := StickerHash(data)
	if hash != "" && hash != computed {
		l.log.Debug("sticker record hash mismatch; using content hash", "provided", hash, "computed", computed)
	}
	hash = computed
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.ensureLoadedLocked(); err != nil {
		return err
	}
	now := l.now().UTC()
	nowText := now.Format(time.RFC3339Nano)
	entry, exists := l.index.Stickers[hash]
	if !exists {
		entry = stickerEntry{
			Hash: hash, Ext: ext, Count: 0, Senders: []string{}, Labels: []string{},
			FirstSeenAt: nowText, LastSeenAt: nowText,
		}
	}
	if entry.FirstSeenAt == "" {
		entry.FirstSeenAt = nowText
	}
	entry.Count++
	entry.LastSeenAt = nowText
	if sender != "" && !containsString(entry.Senders, sender) {
		entry.Senders = append(entry.Senders, sender)
	}
	text := trimAndClip(label, stickerLabelMaxLen)
	if text != "" && !containsString(entry.Labels, text) && len(entry.Labels) < stickerLabelsMax {
		entry.Labels = append(entry.Labels, text)
	}
	if entry.Ext == "" {
		entry.Ext = ext
	}
	shouldPromote := entry.Count >= l.minCount || len(entry.Senders) >= 2
	if shouldPromote && !entry.Promoted {
		// Use the observed extension for the newly written file.
		entry.Ext = ext
		entry.ContentType = contentType
		if err := atomicWriteFile(filepath.Join(l.dir, hash+"."+ext), data, 0o640); err != nil {
			l.index.Stickers[hash] = entry
			_ = l.saveIndexLocked()
			return fmt.Errorf("promote sticker: %w", err)
		}
		entry.Promoted = true
	}
	l.index.Stickers[hash] = entry
	l.pruneLocked(now)
	if err := l.saveIndexLocked(); err != nil {
		return err
	}
	return nil
}

// Search returns promoted stickers matching all whitespace-separated words in
// their labels or hash, sorted by usage and recency.
func (l *StickerLibrary) Search(query string, limit int) ([]StickerHit, error) {
	if l.initErr != nil {
		return nil, l.initErr
	}
	if limit <= 0 {
		limit = stickerSearchDefault
	}
	if limit > stickerSearchMax {
		limit = stickerSearchMax
	}
	words := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.ensureLoadedLocked(); err != nil {
		return nil, err
	}
	type match struct {
		hash string
		e    stickerEntry
	}
	var matched []match
	for hash, e := range l.index.Stickers {
		if !e.Promoted {
			continue
		}
		haystack := strings.ToLower(strings.Join(e.Labels, " ") + " " + hash)
		ok := true
		for _, word := range words {
			if !strings.Contains(haystack, word) {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		path := l.stickerPath(hash, e.Ext)
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			continue
		}
		matched = append(matched, match{hash: hash, e: e})
	}
	sort.SliceStable(matched, func(i, j int) bool {
		if matched[i].e.Count != matched[j].e.Count {
			return matched[i].e.Count > matched[j].e.Count
		}
		return matched[i].e.LastSeenAt > matched[j].e.LastSeenAt
	})
	if len(matched) > limit {
		matched = matched[:limit]
	}
	hits := make([]StickerHit, 0, len(matched))
	for _, m := range matched {
		hits = append(hits, StickerHit{
			Path: l.stickerPath(m.hash, m.e.Ext), Hash: m.hash, Count: m.e.Count,
			Labels: append([]string(nil), m.e.Labels...), LastSeenAt: m.e.LastSeenAt,
		})
	}
	return hits, nil
}

func (l *StickerLibrary) stickerPath(hash, ext string) string {
	return filepath.Join(l.dir, hash+"."+normalizeExt(ext))
}

// Get returns the promoted file for hash.
func (l *StickerLibrary) Get(hash string) (path, ext string, ok bool) {
	if l.initErr != nil || !validStickerHash(hash) {
		return "", "", false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.ensureLoadedLocked(); err != nil {
		return "", "", false
	}
	e, exists := l.index.Stickers[hash]
	if !exists || !e.Promoted {
		return "", "", false
	}
	ext = normalizeExt(e.Ext)
	if !allowedStickerExt(ext) {
		return "", "", false
	}
	path = l.stickerPath(hash, ext)
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return "", "", false
	}
	return path, ext, true
}

// Stats reports current promoted files and tracked (also unpromoted) entries.
func (l *StickerLibrary) Stats() StickerStats {
	stats := StickerStats{Dir: l.dir}
	if l.initErr != nil {
		return stats
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.ensureLoadedLocked(); err != nil {
		return stats
	}
	stats.Tracked = len(l.index.Stickers)
	for hash, e := range l.index.Stickers {
		if !e.Promoted {
			continue
		}
		info, err := os.Stat(l.stickerPath(hash, e.Ext))
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		stats.Count++
		stats.Bytes += info.Size()
	}
	return stats
}

// Prune enforces age/count/byte limits and removes old unpromoted entries and
// their orphan files.
func (l *StickerLibrary) Prune(ctx context.Context) error {
	if l.initErr != nil {
		return l.initErr
	}
	if err := ctxOrBackground(ctx).Err(); err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.ensureLoadedLocked(); err != nil {
		return err
	}
	dirty := l.pruneLocked(l.now().UTC())
	if dirty {
		return l.saveIndexLocked()
	}
	return nil
}

func (l *StickerLibrary) pruneLocked(now time.Time) bool {
	dirty := false
	cutoff := now.Add(-l.maxAge)
	type candidate struct {
		hash string
		e    stickerEntry
		size int64
	}
	var candidates []candidate
	for hash, e := range l.index.Stickers {
		last, ok := parseTimeValue(e.LastSeenAt)
		if !e.Promoted {
			// Files are only valid for promoted entries. A stray file for a
			// demoted/unpromoted entry is removed immediately; the observation
			// row itself is kept until the age cutoff so repeat sightings can
			// still reach minCount.
			_ = os.Remove(l.stickerPath(hash, e.Ext))
			// Unpromoted observations are bounded by the same age window so a
			// long-lived bot does not accumulate every image ever seen.
			if !ok || last.Before(cutoff) {
				delete(l.index.Stickers, hash)
				dirty = true
			}
			continue
		}
		if !ok || last.Before(cutoff) {
			e.Promoted = false
			l.index.Stickers[hash] = e
			_ = os.Remove(l.stickerPath(hash, e.Ext))
			dirty = true
			continue
		}
		info, err := os.Stat(l.stickerPath(hash, e.Ext))
		if err != nil || !info.Mode().IsRegular() {
			e.Promoted = false
			l.index.Stickers[hash] = e
			dirty = true
			continue
		}
		candidates = append(candidates, candidate{hash: hash, e: e, size: info.Size()})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].e.Count != candidates[j].e.Count {
			return candidates[i].e.Count > candidates[j].e.Count
		}
		return candidates[i].e.LastSeenAt > candidates[j].e.LastSeenAt
	})
	keep := make(map[string]bool, len(candidates))
	var total int64
	kept := 0
	for _, c := range candidates {
		if kept >= l.maxCount {
			continue
		}
		if l.maxBytes > 0 && total+c.size > l.maxBytes {
			continue
		}
		keep[c.hash] = true
		total += c.size
		kept++
	}
	for _, c := range candidates {
		if keep[c.hash] {
			continue
		}
		e := l.index.Stickers[c.hash]
		e.Promoted = false
		l.index.Stickers[c.hash] = e
		_ = os.Remove(l.stickerPath(c.hash, e.Ext))
		dirty = true
	}
	return dirty
}

func containsString(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}
