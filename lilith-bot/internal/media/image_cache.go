package media

import (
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
	defaultCacheMaxBytes = 200 * 1024 * 1024
	defaultCacheMaxAge   = 7
)

// CachedImage describes one image in the per-bot search/sticker cache.
type CachedImage struct {
	Path        string `json:"path"`
	Bytes       int64  `json:"bytes"`
	SHA256      string `json:"sha256"`
	Ext         string `json:"ext"`
	ContentType string `json:"contentType"`
	Dedup       bool   `json:"dedup"`
}

// ImageCacheStats is a lightweight snapshot for tool output/logging.
type ImageCacheStats struct {
	Dir   string `json:"dir"`
	Files int    `json:"files"`
	Bytes int64  `json:"bytes"`
}

type imageCacheIndex struct {
	Version int                        `json:"version"`
	Items   map[string]imageCacheEntry `json:"items"`
}

// imageCacheEntry keeps the old field names for compatibility with
// tmp/images/index.json written by dsh-qq.
type imageCacheEntry struct {
	URL         string `json:"url,omitempty"`
	PageURL     string `json:"pageUrl,omitempty"`
	Bytes       int64  `json:"bytes"`
	CreatedAt   string `json:"createdAt"`
	LastUsedAt  string `json:"lastUsedAt"`
	Sent        bool   `json:"sent,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	ContentType string `json:"contentType,omitempty"`
}

// ImageCache is the per-bot tmp/images cache for images found by search and
// materialized stickers. It deduplicates by content hash and evicts by age and
// LRU bytes.
type ImageCache struct {
	botRoot  string
	dir      string
	log      *slog.Logger
	maxBytes int64
	maxAge   time.Duration
	now      func() time.Time
	mu       sync.Mutex
	loaded   bool
	index    *imageCacheIndex
	initErr  error
}

// NewImageCache creates the per-bot cache rooted at <botRoot>/tmp/images.
func NewImageCache(botRoot string, cfg config.ImagesConfig, log *slog.Logger) *ImageCache {
	c := &ImageCache{log: loggerOr(log), now: time.Now}
	abs, err := filepath.Abs(botRoot)
	if err != nil {
		c.initErr = fmt.Errorf("resolve bot root: %w", err)
		abs = botRoot
	}
	if strings.TrimSpace(botRoot) == "" {
		c.initErr = errors.New("empty bot root")
	}
	c.botRoot = abs
	c.dir = filepath.Join(abs, "tmp", "images")
	c.maxBytes = int64OrDefault(int64(cfg.CacheMaxBytes), defaultCacheMaxBytes)
	c.maxAge = time.Duration(intOrDefault(cfg.CacheMaxAgeDays, defaultCacheMaxAge)) * 24 * time.Hour
	if c.initErr == nil {
		if err := os.MkdirAll(c.dir, 0o755); err != nil {
			c.initErr = fmt.Errorf("create image cache: %w", err)
		}
	}
	if c.initErr == nil {
		c.mu.Lock()
		_, err := c.loadIndexLocked(false)
		c.mu.Unlock()
		if err != nil {
			c.initErr = err
		}
	}
	return c
}

// Dir is the absolute cache directory; tools may use it as a path whitelist.
func (c *ImageCache) Dir() string { return c.dir }

func (c *ImageCache) indexPath() string { return filepath.Join(c.dir, imageIndexName) }

func (c *ImageCache) loadIndexLocked(repairOrphans bool) (*imageCacheIndex, error) {
	if c.loaded {
		if repairOrphans {
			changed, err := c.adoptOrphansLocked()
			if err != nil {
				return nil, err
			}
			if changed {
				if err := c.saveIndexLocked(); err != nil {
					return nil, err
				}
			}
		}
		return c.index, nil
	}
	idx := &imageCacheIndex{Version: 1, Items: map[string]imageCacheEntry{}}
	data, err := os.ReadFile(c.indexPath())
	if err == nil {
		parsed := &imageCacheIndex{}
		if uerr := json.Unmarshal(data, parsed); uerr != nil {
			backup, berr := backupCorrupt(c.indexPath())
			if berr != nil {
				return nil, fmt.Errorf("backup corrupt image cache index: %w", berr)
			}
			c.log.Warn("image cache index corrupt; rebuilding", "path", c.indexPath(), "backup", backup)
		} else {
			if parsed.Version == 0 {
				parsed.Version = 1
			}
			if parsed.Items == nil {
				parsed.Items = map[string]imageCacheEntry{}
			}
			idx = parsed
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read image cache index: %w", err)
	}
	if len(idx.Items) == 0 || repairOrphans {
		// Scan files to rebuild/adopt. On the first call after a clean empty
		// index this is cheap because the directory is usually empty.
		rebuilt := &imageCacheIndex{Version: 1, Items: map[string]imageCacheEntry{}}
		for name, entry := range idx.Items {
			rebuilt.Items[name] = entry
		}
		c.loaded = true
		c.index = rebuilt
		changed, aerr := c.adoptOrphansLocked()
		if aerr != nil {
			return nil, aerr
		}
		if changed {
			if err := c.saveIndexLocked(); err != nil {
				return nil, err
			}
		}
		return c.index, nil
	}
	c.loaded = true
	c.index = idx
	return c.index, nil
}

func (c *ImageCache) cacheFilesLocked() ([]os.DirEntry, error) {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return entries, nil
}

func (c *ImageCache) adoptOrphansLocked() (bool, error) {
	entries, err := c.cacheFilesLocked()
	if err != nil {
		return false, fmt.Errorf("scan image cache: %w", err)
	}
	changed := false
	for _, de := range entries {
		if !de.Type().IsRegular() {
			continue
		}
		name := de.Name()
		if name == imageIndexName || strings.HasPrefix(name, imageIndexName+".") {
			continue
		}
		if _, ok := c.index.Items[name]; ok {
			continue
		}
		data, err := os.ReadFile(filepath.Join(c.dir, name))
		if err != nil {
			continue
		}
		meta, ok := DetectImage(data)
		if !ok {
			continue
		}
		info, err := de.Info()
		if err != nil {
			continue
		}
		sum := sha256.Sum256(data)
		at := info.ModTime().UTC().Format(time.RFC3339Nano)
		c.index.Items[name] = imageCacheEntry{
			Bytes: int64(len(data)), CreatedAt: at, LastUsedAt: at,
			SHA256: hex.EncodeToString(sum[:]), ContentType: meta.ContentType,
		}
		changed = true
	}
	return changed, nil
}

func (c *ImageCache) saveIndexLocked() error {
	if c.index == nil {
		c.index = &imageCacheIndex{Version: 1, Items: map[string]imageCacheEntry{}}
	}
	if c.index.Items == nil {
		c.index.Items = map[string]imageCacheEntry{}
	}
	data, err := json.MarshalIndent(c.index, "", "  ")
	if err != nil {
		return fmt.Errorf("encode image cache index: %w", err)
	}
	data = append(data, '\n')
	if err := atomicWriteFile(c.indexPath(), data, 0o640); err != nil {
		return fmt.Errorf("write image cache index: %w", err)
	}
	return nil
}

// Put stores data in the cache, deduplicating identical bytes. The returned
// path is absolute and always inside Dir().
func (c *ImageCache) Put(data []byte, ext, sourceURL, pageURL string) (CachedImage, error) {
	if c.initErr != nil {
		return CachedImage{}, c.initErr
	}
	if len(data) == 0 {
		return CachedImage{}, errors.New("cache image is empty")
	}
	meta, detected := DetectImage(data)
	if detected {
		ext = meta.Ext
	} else {
		ext = normalizeExt(ext)
		if !supportedExt(ext) {
			return CachedImage{}, fmt.Errorf("image cache: unsupported image bytes and extension %q", ext)
		}
		meta.ContentType = mimeForExt(ext)
	}
	sum := sha256.Sum256(data)
	fullHash := hex.EncodeToString(sum[:])
	c.mu.Lock()
	defer c.mu.Unlock()
	idx, err := c.loadIndexLocked(false)
	if err != nil {
		return CachedImage{}, err
	}
	now := c.now().UTC()
	nowText := now.Format(time.RFC3339Nano)
	for name, e := range idx.Items {
		if e.SHA256 != fullHash {
			continue
		}
		path := filepath.Join(c.dir, name)
		if info, serr := os.Stat(path); serr == nil && info.Mode().IsRegular() {
			if created, ok := parseTimeValue(e.CreatedAt); !ok || now.Sub(created) > c.maxAge {
				_ = os.Remove(path)
				delete(idx.Items, name)
				continue
			}
			e.LastUsedAt = nowText
			idx.Items[name] = e
			if err := c.saveIndexLocked(); err != nil {
				return CachedImage{}, err
			}
			return CachedImage{
				Path: path, Bytes: info.Size(), SHA256: fullHash,
				Ext:         normalizeExt(strings.TrimPrefix(filepath.Ext(name), ".")),
				ContentType: mimeForExt(filepath.Ext(name)), Dedup: true,
			}, nil
		}
	}
	name := fmt.Sprintf("img-%s.%s", fullHash[:20], ext)
	path := filepath.Join(c.dir, name)
	created := false
	if info, serr := os.Stat(path); serr == nil && info.Mode().IsRegular() {
		existing, rerr := os.ReadFile(path)
		if rerr == nil {
			existSum := sha256.Sum256(existing)
			if hex.EncodeToString(existSum[:]) != fullHash {
				name = fmt.Sprintf("img-%s-%d.%s", fullHash[:20], now.UnixNano(), ext)
				path = filepath.Join(c.dir, name)
			}
		}
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := os.MkdirAll(c.dir, 0o755); err != nil {
			return CachedImage{}, fmt.Errorf("create image cache: %w", err)
		}
		f, ferr := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
		if ferr != nil {
			if os.IsExist(ferr) {
				// Another writer won the same content-addressed name; treat as dedup.
				f = nil
			} else {
				return CachedImage{}, fmt.Errorf("write cached image: %w", ferr)
			}
		}
		if f != nil {
			if _, werr := f.Write(data); werr != nil {
				f.Close()
				_ = os.Remove(path)
				return CachedImage{}, fmt.Errorf("write cached image: %w", werr)
			}
			if cerr := f.Close(); cerr != nil {
				_ = os.Remove(path)
				return CachedImage{}, fmt.Errorf("write cached image: %w", cerr)
			}
			created = true
		}
	} else if err != nil {
		return CachedImage{}, fmt.Errorf("stat cached image: %w", err)
	}
	idx.Items[name] = imageCacheEntry{
		URL: sourceURL, PageURL: pageURL, Bytes: int64(len(data)),
		CreatedAt: nowText, LastUsedAt: nowText, SHA256: fullHash, ContentType: meta.ContentType,
	}
	if err := c.pruneLocked(now, name); err != nil {
		if created {
			_ = os.Remove(path)
		}
		return CachedImage{}, err
	}
	if err := c.saveIndexLocked(); err != nil {
		if created {
			_ = os.Remove(path)
		}
		return CachedImage{}, err
	}
	return CachedImage{
		Path: path, Bytes: int64(len(data)), SHA256: fullHash, Ext: ext,
		ContentType: meta.ContentType, Dedup: false,
	}, nil
}

func (c *ImageCache) pruneLocked(now time.Time, protect string) error {
	idx := c.index
	if idx == nil {
		return nil
	}
	cutoff := now.Add(-c.maxAge)
	var total int64
	type candidate struct {
		name string
		used time.Time
		size int64
	}
	var candidates []candidate
	for name, e := range idx.Items {
		path := filepath.Join(c.dir, name)
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			delete(idx.Items, name)
			continue
		}
		created, ok := parseTimeValue(e.CreatedAt)
		if !ok || created.Before(cutoff) {
			if name != protect {
				_ = os.Remove(path)
				delete(idx.Items, name)
				continue
			}
		}
		used, ok := parseTimeValue(e.LastUsedAt)
		if !ok {
			used = created
		}
		total += info.Size()
		candidates = append(candidates, candidate{name: name, used: used, size: info.Size()})
	}
	if c.maxBytes > 0 && total > c.maxBytes {
		sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].used.Before(candidates[j].used) })
		for _, cand := range candidates {
			if total <= c.maxBytes {
				break
			}
			if cand.name == protect {
				continue
			}
			path := filepath.Join(c.dir, cand.name)
			if err := os.Remove(path); err == nil || os.IsNotExist(err) {
				delete(idx.Items, cand.name)
				total -= cand.size
			}
		}
	}
	return nil
}

// Prune enforces age and byte budgets, adopts valid orphan files and removes
// index entries/cache files that no longer exist.
func (c *ImageCache) Prune() error {
	if c.initErr != nil {
		return c.initErr
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	idx, err := c.loadIndexLocked(true)
	if err != nil {
		return err
	}
	_ = idx
	before := len(c.index.Items)
	now := c.now().UTC()
	if err := c.pruneLocked(now, ""); err != nil {
		return err
	}
	// Unknown/unreadable files that the index does not know about are garbage
	// only after adopting valid images; keep .tmp and index backup files.
	entries, err := c.cacheFilesLocked()
	if err != nil {
		return err
	}
	dirty := before != len(c.index.Items)
	for _, de := range entries {
		if !de.Type().IsRegular() {
			continue
		}
		name := de.Name()
		if name == imageIndexName || strings.HasPrefix(name, imageIndexName+".") ||
			strings.Contains(name, ".tmp-") {
			continue
		}
		if _, ok := c.index.Items[name]; ok {
			continue
		}
		// Only remove files we can identify as images; leave anything else alone.
		path := filepath.Join(c.dir, name)
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			continue
		}
		if _, ok := DetectImage(data); !ok {
			continue
		}
		_ = os.Remove(path)
		dirty = true
	}
	if dirty {
		return c.saveIndexLocked()
	}
	return nil
}

// Stats returns the current cache size.
func (c *ImageCache) Stats() ImageCacheStats {
	stats := ImageCacheStats{Dir: c.dir}
	if c.initErr != nil {
		return stats
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	idx, err := c.loadIndexLocked(false)
	if err != nil || idx == nil {
		return stats
	}
	for name, e := range idx.Items {
		stats.Files++
		stats.Bytes += e.Bytes
		_ = name
	}
	return stats
}

// FindByURL returns an existing cached image for a source URL, updating its LRU
// timestamp. It lets Bangumi reuse already-downloaded covers without a network
// request when the URL is still known.
func (c *ImageCache) FindByURL(sourceURL string) (CachedImage, bool) {
	if c == nil || c.initErr != nil || strings.TrimSpace(sourceURL) == "" {
		return CachedImage{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	idx, err := c.loadIndexLocked(false)
	if err != nil || idx == nil {
		return CachedImage{}, false
	}
	now := c.now().UTC()
	nowText := now.Format(time.RFC3339Nano)
	for name, e := range idx.Items {
		if e.URL != sourceURL {
			continue
		}
		path := filepath.Join(c.dir, name)
		info, serr := os.Stat(path)
		if serr != nil || !info.Mode().IsRegular() {
			continue
		}
		if created, ok := parseTimeValue(e.CreatedAt); !ok || now.Sub(created) > c.maxAge {
			continue
		}
		e.LastUsedAt = nowText
		idx.Items[name] = e
		if err := c.saveIndexLocked(); err != nil {
			c.log.Warn("cannot persist image cache touch", "err", err)
		}
		ext := normalizeExt(strings.TrimPrefix(filepath.Ext(name), "."))
		contentType := e.ContentType
		if contentType == "" {
			contentType = mimeForExt(ext)
		}
		return CachedImage{
			Path: path, Bytes: info.Size(), SHA256: e.SHA256, Ext: ext,
			ContentType: contentType, Dedup: true,
		}, true
	}
	return CachedImage{}, false
}
