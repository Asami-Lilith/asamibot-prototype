package media

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lilith-bot/internal/config"
)

func TestImageCacheDedupByContent(t *testing.T) {
	data := testPNG(t, 14, 14, 5)
	cache := NewImageCache(t.TempDir(), config.ImagesConfig{CacheMaxBytes: 1 << 20, CacheMaxAgeDays: 7}, testLogger())
	first, err := cache.Put(data, "png", "https://example.test/a.png", "https://example.test/page")
	if err != nil {
		t.Fatal(err)
	}
	if first.Dedup {
		t.Fatal("first put should not be a dedup hit")
	}
	if got := mustReadFile(t, first.Path); string(got) != string(data) {
		t.Fatal("cached bytes differ")
	}
	if !strings.HasPrefix(first.Path, cache.Dir()+string(filepath.Separator)) {
		t.Fatalf("cache path %q is outside %q", first.Path, cache.Dir())
	}
	if byURL, ok := cache.FindByURL("https://example.test/a.png"); !ok || byURL.Path != first.Path {
		t.Fatalf("FindByURL = %+v, %v", byURL, ok)
	}
	second, err := cache.Put(data, "jpg", "https://example.test/other.png", "https://example.test/page2")
	if err != nil {
		t.Fatal(err)
	}
	if !second.Dedup || second.Path != first.Path {
		t.Fatalf("identical bytes were not deduplicated: first=%+v second=%+v", first, second)
	}
	stats := cache.Stats()
	if stats.Files != 1 || stats.Bytes != int64(len(data)) || stats.Dir != cache.Dir() {
		t.Fatalf("stats = %+v", stats)
	}
}

func TestImageCacheLRUAndAge(t *testing.T) {
	clk := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	root := t.TempDir()
	a := testPNG(t, 18, 18, 1)
	b := testPNG(t, 16, 16, 2)
	c := testPNG(t, 10, 10, 3)
	if len(c) > len(b) || len(a)+len(c) > len(a)+len(b) {
		t.Fatalf("test data sizes not ordered: a=%d b=%d c=%d", len(a), len(b), len(c))
	}
	cache := NewImageCache(root, config.ImagesConfig{CacheMaxBytes: len(a) + len(b), CacheMaxAgeDays: 7}, testLogger())
	cache.now = func() time.Time { return clk }
	putA, err := cache.Put(a, "png", "a", "")
	if err != nil {
		t.Fatal(err)
	}
	clk = clk.Add(time.Hour)
	putB, err := cache.Put(b, "png", "b", "")
	if err != nil {
		t.Fatal(err)
	}
	clk = clk.Add(time.Hour)
	touched, err := cache.Put(a, "png", "a", "")
	if err != nil || !touched.Dedup {
		t.Fatalf("touch a: %+v, %v", touched, err)
	}
	clk = clk.Add(time.Hour)
	putC, err := cache.Put(c, "png", "c", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(putB.Path); !os.IsNotExist(err) {
		t.Fatalf("least-recently-used b should be evicted, stat=%v", err)
	}
	for _, path := range []string{putA.Path, putC.Path} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("recent file %s missing: %v", path, err)
		}
	}
	if stats := cache.Stats(); stats.Bytes > int64(len(a)+len(b)) {
		t.Fatalf("cache bytes %d exceed max %d", stats.Bytes, len(a)+len(b))
	}

	// Age is based on createdAt, not lastUsedAt.
	clk = clk.Add(8 * 24 * time.Hour)
	fresh := testPNG(t, 8, 8, 4)
	if _, err := cache.Put(fresh, "png", "fresh", ""); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{putA.Path, putC.Path} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("aged file %s should be removed, stat=%v", path, err)
		}
	}
}

func TestImageCacheCorruptIndexBackupAndRebuild(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "tmp", "images")
	first := testPNG(t, 11, 11, 5)
	second := testPNG(t, 13, 13, 6)
	writeTestFile(t, filepath.Join(dir, "legacy-a.png"), first, 0o640)
	writeTestFile(t, filepath.Join(dir, "legacy-b.png"), second, 0o640)
	writeTestFile(t, filepath.Join(dir, "index.json"), []byte("{broken"), 0o640)
	cache := NewImageCache(root, config.ImagesConfig{CacheMaxBytes: 1 << 20, CacheMaxAgeDays: 7}, testLogger())
	backups, _ := filepath.Glob(filepath.Join(dir, "index.json.corrupt-*"))
	if len(backups) == 0 {
		t.Fatal("corrupt cache index was not backed up")
	}
	stats := cache.Stats()
	if stats.Files != 2 || stats.Bytes != int64(len(first)+len(second)) {
		t.Fatalf("rebuilt stats = %+v", stats)
	}
	// Rebuilt entries retain hashes, so a later put is a content hit.
	hit, err := cache.Put(first, "png", "again", "")
	if err != nil {
		t.Fatal(err)
	}
	if !hit.Dedup {
		t.Fatal("rebuilt legacy file was not deduplicated")
	}
	// The rebuilt index is valid JSON.
	var parsed imageCacheIndex
	if err := json.Unmarshal(mustReadFile(t, filepath.Join(dir, "index.json")), &parsed); err != nil {
		t.Fatalf("rebuilt index invalid: %v", err)
	}
	if len(parsed.Items) != 2 {
		t.Fatalf("rebuilt index items = %d", len(parsed.Items))
	}
}
