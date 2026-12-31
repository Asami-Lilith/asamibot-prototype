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
	"strconv"
	"strings"
	"sync"
	"time"

	"lilith-bot/internal/config"
	"lilith-bot/internal/model"
	"lilith-bot/internal/safefetch"
)

const (
	defaultImageMaxBytes      = 20 * 1024 * 1024
	defaultImagesPerChat      = 100 * 1024 * 1024
	defaultImageMaxAgeDays    = 30
	defaultImageDownloadLimit = 30 * time.Second
)

const (
	imageIndexName  = "index.json"
	imagePrunedName = "pruned.jsonl"
)

// StoredImage is one inbound image persisted under a chat's images/ directory.
type StoredImage struct {
	Ref         string `json:"ref"`
	Path        string `json:"path"`
	Bytes       int64  `json:"bytes"`
	Width       int    `json:"width,omitempty"`
	Height      int    `json:"height,omitempty"`
	ContentType string `json:"contentType"`
	SHA256      string `json:"sha256"`
	Ext         string `json:"ext"`
	Seq         int64  `json:"seq"`
	MsgKey      string `json:"msgKey,omitempty"`
}

type imageIndex struct {
	Version int          `json:"version"`
	Images  []imageEntry `json:"images"`
}

// imageEntry mirrors the old dsh-qq index fields and adds msgKey/sha256.
type imageEntry struct {
	Ref         string `json:"ref"`
	Bytes       int64  `json:"bytes"`
	At          string `json:"at"`
	Seq         int64  `json:"seq"`
	Width       int    `json:"width,omitempty"`
	Height      int    `json:"height,omitempty"`
	ContentType string `json:"contentType,omitempty"`
	Original    string `json:"original,omitempty"`
	MsgKey      string `json:"msgKey,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	Pruned      bool   `json:"pruned,omitempty"`
	PrunedAt    string `json:"prunedAt,omitempty"`
}

type prunedRecord struct {
	At  string `json:"at"`
	Ref string `json:"ref"`
}

// ImageStore owns inbound images and their per-chat indexes. All paths are
// rooted at one bot; no method accepts another bot id.
type ImageStore struct {
	botRoot         string
	log             *slog.Logger
	sf              *safefetch.Client
	maxBytesPerChat int64
	maxAge          time.Duration
	maxImageBytes   int64
	timeout         time.Duration
	pruneInterval   time.Duration
	initErr         error
	mu              sync.Mutex
}

// NewImageStore builds the inbound image store. Construction never fetches or
// deletes anything; call PruneAll at startup and periodically from runtime.
func NewImageStore(botRoot string, cfg config.ImagesConfig, sf *safefetch.Client, log *slog.Logger) *ImageStore {
	store := &ImageStore{log: loggerOr(log), sf: sf}
	if sf == nil {
		store.sf = safefetch.New("lilith-bot/1.0")
	}
	abs, err := filepath.Abs(botRoot)
	if err != nil {
		store.initErr = fmt.Errorf("resolve bot root: %w", err)
		store.botRoot = botRoot
	} else {
		store.botRoot = abs
	}
	if strings.TrimSpace(botRoot) == "" {
		store.initErr = errors.New("empty bot root")
	}
	store.maxBytesPerChat = int64OrDefault(int64(cfg.MaxBytesPerChat), defaultImagesPerChat)
	days := intOrDefault(cfg.MaxAgeDays, defaultImageMaxAgeDays)
	store.maxAge = time.Duration(days) * 24 * time.Hour
	store.maxImageBytes = int64OrDefault(int64(cfg.MaxBytes), defaultImageMaxBytes)
	timeout := time.Duration(cfg.DownloadTimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = defaultImageDownloadLimit
	}
	store.timeout = timeout
	store.pruneInterval = time.Duration(intOrDefault(cfg.PruneIntervalMinutes, 60)) * time.Minute
	return store
}

// ChatDir returns the per-conversation workspace directory.
func (s *ImageStore) ChatDir(conv model.Conversation) string {
	return filepath.Join(s.botRoot, "chats", conv.Dir())
}

func (s *ImageStore) imagesDir(conv model.Conversation) string {
	return filepath.Join(s.ChatDir(conv), "images")
}

// Ingest downloads one incoming image with SSRF protection and a hard streaming
// cap, identifies it from magic bytes and persists it. Non-image attachments
// return (nil, nil). An image that exceeds the configured limit returns an error
// wrapping safefetch.ErrTooLarge.
func (s *ImageStore) Ingest(ctx context.Context, conv model.Conversation, lineID int64, msgKey string, att model.Attachment) (*StoredImage, error) {
	if s.initErr != nil {
		return nil, s.initErr
	}
	if !conv.Kind.Valid() {
		return nil, fmt.Errorf("ingest image: invalid conversation kind %q", conv.Kind)
	}
	if !att.IsImage() {
		return nil, nil
	}
	if att.URL == "" {
		return nil, errors.New("ingest image: attachment has no url")
	}
	if att.Size > s.maxImageBytes {
		return nil, fmt.Errorf("ingest image: declared size %d exceeds %d bytes: %w", att.Size, s.maxImageBytes, safefetch.ErrTooLarge)
	}
	ctx = ctxOrBackground(ctx)
	// AllowPrivate is a test-only safefetch switch (loopback httptest). In
	// production public QQ attachment URLs must be HTTPS.
	allowHTTP := s.sf.AllowPrivate
	res, err := s.sf.Fetch(ctx, att.URL, safefetch.Options{
		MaxBytes:  s.maxImageBytes,
		Timeout:   s.timeout,
		AllowHTTP: allowHTTP,
	})
	if err != nil {
		return nil, fmt.Errorf("download inbound image: %w", redactError(err))
	}
	if int64(len(res.Body)) > s.maxImageBytes {
		return nil, fmt.Errorf("download inbound image: %w", safefetch.ErrTooLarge)
	}
	meta, ok := DetectImage(res.Body)
	if !ok {
		return nil, fmt.Errorf("unsupported image bytes (png/jpg/gif/webp/bmp expected): declared content-type %q", res.ContentType)
	}
	sum := sha256.Sum256(res.Body)
	fullHash := hex.EncodeToString(sum[:])

	chatDir := s.ChatDir(conv)
	imagesDir := filepath.Join(chatDir, "images")
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, _, err := s.loadIndexLocked(chatDir, false)
	if err != nil {
		return nil, err
	}
	seq := lineID
	if seq <= 0 {
		seq = nextImageSeq(idx)
	}
	name, err := s.chooseNameLocked(imagesDir, idx, seq, fullHash[:8], meta.Ext)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(imagesDir, name)
	if err := os.MkdirAll(imagesDir, 0o755); err != nil {
		return nil, fmt.Errorf("create image directory: %w", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		return nil, fmt.Errorf("write image: %w", err)
	}
	if _, err := f.Write(res.Body); err != nil {
		f.Close()
		_ = os.Remove(path)
		return nil, fmt.Errorf("write image: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return nil, fmt.Errorf("write image: %w", err)
	}
	now := time.Now().UTC()
	ref := "images/" + name
	idx.Images = append(idx.Images, imageEntry{
		Ref: ref, Bytes: int64(len(res.Body)), At: now.Format(time.RFC3339Nano), Seq: seq,
		Width: meta.Width, Height: meta.Height, ContentType: meta.ContentType,
		Original: att.Filename, MsgKey: msgKey, SHA256: fullHash,
	})
	pruned, _ := s.pruneChatLocked(chatDir, idx, ref, now)
	if err := s.saveIndexLocked(chatDir, idx); err != nil {
		_ = os.Remove(path)
		return nil, err
	}
	s.appendPruned(chatDir, pruned, now)
	return &StoredImage{
		Ref: ref, Path: path, Bytes: int64(len(res.Body)), Width: meta.Width, Height: meta.Height,
		ContentType: meta.ContentType, SHA256: fullHash, Ext: meta.Ext, Seq: seq, MsgKey: msgKey,
	}, nil
}

// PruneInterval is the configured background prune period (default 60m).
func (s *ImageStore) PruneInterval() time.Duration {
	if s == nil || s.pruneInterval <= 0 {
		return time.Hour
	}
	return s.pruneInterval
}

// RunPruner calls PruneAll immediately and then on PruneInterval until ctx is
// canceled. Runtime normally runs it in one goroutine per bot. A nil ctx is
// treated as already canceled so an accidental call cannot leak a goroutine.
func (s *ImageStore) RunPruner(ctx context.Context) {
	if s == nil || ctx == nil {
		return
	}
	if err := s.PruneAll(ctx); err != nil {
		s.log.Warn("image prune failed", "err", err)
	}
	ticker := time.NewTicker(s.PruneInterval())
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.PruneAll(ctx); err != nil {
				s.log.Warn("image prune failed", "err", err)
			}
		}
	}
}

func (s *ImageStore) chooseNameLocked(imagesDir string, idx *imageIndex, seq int64, shortHash, ext string) (string, error) {
	prefix := fmt.Sprintf("%06d-%s", seq, shortHash[:8])
	used := make(map[string]bool, len(idx.Images))
	for _, e := range idx.Images {
		used[e.Ref] = true
	}
	for n := 1; n < 1000000; n++ {
		name := prefix + "." + ext
		if n > 1 {
			name = fmt.Sprintf("%s-%d.%s", prefix, n, ext)
		}
		if used["images/"+name] {
			continue
		}
		if _, err := os.Stat(filepath.Join(imagesDir, name)); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return "", fmt.Errorf("stat image target: %w", err)
		}
		return name, nil
	}
	return "", errors.New("cannot allocate unique image name")
}

func nextImageSeq(idx *imageIndex) int64 {
	var max int64
	for _, e := range idx.Images {
		if e.Seq > max {
			max = e.Seq
		}
	}
	return max + 1
}

// ResolveRef resolves an image ref relative to the conversation's images
// directory, enforcing that the real path stays inside that directory. It
// accepts both the canonical "images/<name>" form and a bare file name.
func (s *ImageStore) ResolveRef(conv model.Conversation, ref string) (string, error) {
	if s.initErr != nil {
		return "", s.initErr
	}
	if !conv.Kind.Valid() {
		return "", fmt.Errorf("resolve image ref: invalid conversation kind %q", conv.Kind)
	}
	base, ok := imageRefBase(ref)
	if !ok {
		return "", fmt.Errorf("resolve image ref: invalid ref %q", ref)
	}
	imagesDir := s.imagesDir(conv)
	realDir, err := filepath.EvalSymlinks(imagesDir)
	if err != nil {
		return "", fmt.Errorf("resolve image directory: %w", err)
	}
	if info, err := os.Stat(realDir); err != nil || !info.IsDir() {
		return "", fmt.Errorf("resolve image ref: images directory unavailable")
	}
	realFile, err := resolveInside(realDir, base)
	if err != nil {
		return "", fmt.Errorf("resolve image ref: %w", err)
	}
	return realFile, nil
}

// PublicPath is an alias of ResolveRef for callers that send an image.
func (s *ImageStore) PublicPath(conv model.Conversation, ref string) (string, error) {
	return s.ResolveRef(conv, ref)
}

// Read reads a stored image after realpath containment checks.
func (s *ImageStore) Read(conv model.Conversation, ref string) ([]byte, error) {
	path, err := s.ResolveRef(conv, ref)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

func imageRefBase(ref string) (string, bool) {
	ref = strings.TrimSpace(strings.ReplaceAll(ref, "\\", "/"))
	if strings.HasPrefix(ref, "images/") {
		ref = strings.TrimPrefix(ref, "images/")
	}
	if ref == "" || ref == "." || ref == ".." || strings.ContainsAny(ref, "/\\\x00") {
		return "", false
	}
	if ref == imageIndexName || ref == imagePrunedName || strings.HasPrefix(ref, imageIndexName+".") {
		return "", false
	}
	return ref, true
}

func (s *ImageStore) indexPath(chatDir string) string {
	return filepath.Join(chatDir, "images", imageIndexName)
}

// loadIndexLocked reads the legacy/new index. A missing index with image files,
// a corrupt index, or (when scanOrphans is true) untracked image files cause a
// rebuild so files are never silently dropped. A corrupt file is renamed to
// index.json.corrupt-<timestamp> before rebuilding.
func (s *ImageStore) loadIndexLocked(chatDir string, scanOrphans bool) (*imageIndex, bool, error) {
	path := s.indexPath(chatDir)
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, false, fmt.Errorf("read image index: %w", err)
		}
		rebuilt, rerr := s.rebuildIndexLocked(chatDir)
		if rerr != nil {
			return nil, false, rerr
		}
		changed := len(rebuilt.Images) > 0
		return rebuilt, changed, nil
	}
	idx := &imageIndex{}
	if err := json.Unmarshal(data, idx); err != nil {
		backup, berr := backupCorrupt(path)
		if berr != nil {
			return nil, false, fmt.Errorf("backup corrupt image index: %w", berr)
		}
		s.log.Warn("image index corrupt; rebuilding", "path", path, "backup", backup)
		rebuilt, rerr := s.rebuildIndexLocked(chatDir)
		if rerr != nil {
			return nil, false, rerr
		}
		return rebuilt, true, nil
	}
	if idx.Version == 0 {
		idx.Version = 1
	}
	if idx.Images == nil {
		idx.Images = []imageEntry{}
	}
	dirty := false
	if len(idx.Images) == 0 || scanOrphans {
		added, aerr := s.adoptOrphansLocked(chatDir, idx)
		if aerr != nil {
			return nil, false, aerr
		}
		dirty = added
	}
	return idx, dirty, nil
}

func (s *ImageStore) rebuildIndexLocked(chatDir string) (*imageIndex, error) {
	idx := &imageIndex{Version: 1, Images: []imageEntry{}}
	if _, err := s.adoptOrphansLocked(chatDir, idx); err != nil {
		return nil, err
	}
	return idx, nil
}

func (s *ImageStore) adoptOrphansLocked(chatDir string, idx *imageIndex) (bool, error) {
	imagesDir := filepath.Join(chatDir, "images")
	entries, err := os.ReadDir(imagesDir)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("scan image directory: %w", err)
	}
	known := make(map[string]bool, len(idx.Images))
	for _, e := range idx.Images {
		known[e.Ref] = true
	}
	changed := false
	for _, de := range entries {
		if !de.Type().IsRegular() {
			continue
		}
		name := de.Name()
		if _, ok := imageRefBase(name); !ok {
			continue
		}
		ref := "images/" + name
		if known[ref] {
			continue
		}
		data, err := os.ReadFile(filepath.Join(imagesDir, name))
		if err != nil {
			s.log.Warn("skip unreadable image during index rebuild", "file", name, "err", err)
			continue
		}
		meta, ok := DetectImage(data)
		if !ok {
			continue
		}
		sum := sha256.Sum256(data)
		info, err := de.Info()
		if err != nil {
			continue
		}
		at := info.ModTime().UTC().Format(time.RFC3339Nano)
		idx.Images = append(idx.Images, imageEntry{
			Ref: ref, Bytes: int64(len(data)), At: at, Seq: parseLeadingSeq(name),
			Width: meta.Width, Height: meta.Height, ContentType: meta.ContentType,
			SHA256: hex.EncodeToString(sum[:]),
		})
		known[ref] = true
		changed = true
	}
	sort.SliceStable(idx.Images, func(i, j int) bool {
		ti, oki := parseTimeValue(idx.Images[i].At)
		tj, okj := parseTimeValue(idx.Images[j].At)
		if oki != okj {
			return oki
		}
		return ti.Before(tj)
	})
	return changed, nil
}

func parseLeadingSeq(name string) int64 {
	i := 0
	for i < len(name) && name[i] >= '0' && name[i] <= '9' {
		i++
	}
	if i == 0 {
		return 0
	}
	n, err := strconv.ParseInt(name[:i], 10, 64)
	if err != nil {
		return 0
	}
	return n
}

func (s *ImageStore) saveIndexLocked(chatDir string, idx *imageIndex) error {
	if idx.Images == nil {
		idx.Images = []imageEntry{}
	}
	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return fmt.Errorf("encode image index: %w", err)
	}
	data = append(data, '\n')
	if err := atomicWriteFile(s.indexPath(chatDir), data, 0o640); err != nil {
		return fmt.Errorf("write image index: %w", err)
	}
	return nil
}

// pruneChatLocked enforces age/byte limits and removes index entries whose
// files disappeared. At least the protected ref (the just-ingested image) is
// kept so Ingest never returns a path that was already deleted.
func (s *ImageStore) pruneChatLocked(chatDir string, idx *imageIndex, protectRef string, now time.Time) ([]string, bool) {
	imagesDir := filepath.Join(chatDir, "images")
	type candidate struct {
		index int
		ref   string
		at    time.Time
		okAt  bool
		size  int64
	}
	var candidates []candidate
	var pruned []string
	var total int64
	dirty := false
	for i := range idx.Images {
		e := &idx.Images[i]
		if e.Pruned || e.Ref == protectRef {
			if !e.Pruned && e.Ref == protectRef {
				if info, err := os.Stat(filepath.Join(imagesDir, baseFromStoredRef(e.Ref))); err == nil {
					total += info.Size()
				}
			}
			continue
		}
		base, ok := imageRefBase(e.Ref)
		if !ok {
			continue
		}
		info, err := os.Stat(filepath.Join(imagesDir, base))
		if err != nil || !info.Mode().IsRegular() {
			e.Pruned = true
			e.PrunedAt = now.Format(time.RFC3339Nano)
			pruned = append(pruned, e.Ref)
			dirty = true
			continue
		}
		total += info.Size()
		at, okAt := parseTimeValue(e.At)
		candidates = append(candidates, candidate{index: i, ref: e.Ref, at: at, okAt: okAt, size: info.Size()})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].okAt != candidates[j].okAt {
			return candidates[i].okAt
		}
		return candidates[i].at.Before(candidates[j].at)
	})
	for _, c := range candidates {
		if s.maxBytesPerChat > 0 && total <= s.maxBytesPerChat {
			// Still check age for all entries.
		}
		tooOld := !c.okAt || now.Sub(c.at) > s.maxAge
		tooLarge := s.maxBytesPerChat > 0 && total > s.maxBytesPerChat
		if !tooOld && !tooLarge {
			continue
		}
		base, ok := imageRefBase(c.ref)
		if !ok {
			continue
		}
		e := &idx.Images[c.index]
		basePath := filepath.Join(imagesDir, base)
		if info, err := os.Stat(basePath); err == nil {
			_ = os.Remove(basePath)
			total -= info.Size()
		} else {
			total -= c.size
		}
		e.Pruned = true
		e.PrunedAt = now.Format(time.RFC3339Nano)
		pruned = append(pruned, c.ref)
		dirty = true
	}
	return pruned, dirty
}

func baseFromStoredRef(ref string) string {
	base, _ := imageRefBase(ref)
	return base
}

func (s *ImageStore) appendPruned(chatDir string, refs []string, now time.Time) {
	if len(refs) == 0 {
		return
	}
	dir := filepath.Join(chatDir, "images")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		s.log.Warn("cannot create image directory for prune log", "err", err)
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, imagePrunedName), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
	if err != nil {
		s.log.Warn("cannot append image prune log", "err", err)
		return
	}
	defer f.Close()
	at := now.Format(time.RFC3339Nano)
	for _, ref := range refs {
		line, err := json.Marshal(prunedRecord{At: at, Ref: ref})
		if err != nil {
			continue
		}
		if _, err := f.Write(append(line, '\n')); err != nil {
			s.log.Warn("cannot write image prune log", "err", err)
			return
		}
	}
}

// PruneAll walks every group/user chat under this bot, rebuilds damaged
// indexes and applies the per-chat age/byte policies. Runtime should call it at
// startup and on a ticker (images.pruneIntervalMinutes).
func (s *ImageStore) PruneAll(ctx context.Context) error {
	if s.initErr != nil {
		return s.initErr
	}
	ctx = ctxOrBackground(ctx)
	var errs []error
	chatsRoot := filepath.Join(s.botRoot, "chats")
	for _, sub := range []string{"groups", "users"} {
		dir := filepath.Join(chatsRoot, sub)
		entries, err := os.ReadDir(dir)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			errs = append(errs, fmt.Errorf("scan %s: %w", dir, err))
			continue
		}
		for _, de := range entries {
			if !de.IsDir() {
				continue
			}
			if err := ctx.Err(); err != nil {
				errs = append(errs, err)
				return errors.Join(errs...)
			}
			chatDir := filepath.Join(dir, de.Name())
			imagesDir := filepath.Join(chatDir, "images")
			if info, err := os.Stat(imagesDir); err != nil || !info.IsDir() {
				continue
			}
			s.mu.Lock()
			idx, changed, lerr := s.loadIndexLocked(chatDir, true)
			if lerr != nil {
				s.mu.Unlock()
				errs = append(errs, lerr)
				continue
			}
			now := time.Now().UTC()
			pruned, pdirty := s.pruneChatLocked(chatDir, idx, "", now)
			if changed || pdirty {
				if serr := s.saveIndexLocked(chatDir, idx); serr != nil {
					s.mu.Unlock()
					errs = append(errs, serr)
					continue
				}
			}
			s.mu.Unlock()
			s.appendPruned(chatDir, pruned, now)
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return nil
}
