package media

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lilith-bot/internal/config"
)

func TestStickerPromotionSearchAndLegacyIndex(t *testing.T) {
	data := testPNG(t, 15, 15, 3)
	hash := StickerHash(data)
	root := t.TempDir()
	lib := NewStickerLibrary(root, config.StickersConfig{
		MinCount: 2, MaxCount: 10, MaxBytes: 1 << 20, MaxAgeDays: 90,
	}, testLogger())
	ctx := context.Background()
	if err := lib.Record(ctx, hash, data, "png", "image/png", "你先别急", "sender-a"); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := lib.Get(hash); ok {
		t.Fatal("sticker promoted before minCount")
	}
	if err := lib.Record(ctx, "ignored-mismatch", data, "png", "image/png", "你先别急", "sender-a"); err != nil {
		t.Fatal(err)
	}
	path, ext, ok := lib.Get(hash)
	if !ok || ext != "png" {
		t.Fatalf("promoted sticker Get = %q, %q, %v", path, ext, ok)
	}
	if got := mustReadFile(t, path); string(got) != string(data) {
		t.Fatal("sticker bytes differ")
	}
	stats := lib.Stats()
	if stats.Count != 1 || stats.Tracked != 1 || stats.Bytes != int64(len(data)) || stats.Dir != filepath.Join(root, "stickers") {
		t.Fatalf("sticker stats = %+v", stats)
	}
	hits, err := lib.Search("你先 别急", 5)
	if err != nil || len(hits) != 1 || hits[0].Hash != hash || hits[0].Count != 2 || len(hits[0].Labels) != 1 {
		t.Fatalf("search = %+v, %v", hits, err)
	}
	if hits, _ := lib.Search("nope", 5); len(hits) != 0 {
		t.Fatalf("unexpected search hit: %+v", hits)
	}
	if hits, _ := lib.Search("", 0); len(hits) != 1 {
		t.Fatalf("empty query should return promoted stickers: %+v", hits)
	}

	// Old index.json shape remains readable (and the hash argument is advisory).
	legacyRoot := t.TempDir()
	legacyHash := StickerHash(testPNG(t, 9, 9, 8))
	legacyData := testPNG(t, 9, 9, 8)
	nowText := time.Now().UTC().Format(time.RFC3339Nano)
	legacyDir := filepath.Join(legacyRoot, "stickers")
	writeTestFile(t, filepath.Join(legacyDir, legacyHash+".png"), legacyData, 0o640)
	legacyIndex := map[string]any{
		"version": 1,
		"stickers": map[string]any{
			legacyHash: map[string]any{
				"hash": legacyHash, "ext": "png", "count": 7,
				"senders": []string{"a", "b"}, "labels": []string{"笑死"},
				"firstSeenAt": nowText, "lastSeenAt": nowText, "promoted": true,
			},
		},
	}
	raw, _ := json.Marshal(legacyIndex)
	writeTestFile(t, filepath.Join(legacyDir, "index.json"), raw, 0o640)
	legacy := NewStickerLibrary(legacyRoot, config.StickersConfig{MinCount: 2, MaxCount: 10, MaxBytes: 1 << 20, MaxAgeDays: 90}, testLogger())
	hits, err = legacy.Search("笑死", 5)
	if err != nil || len(hits) != 1 || hits[0].Count != 7 {
		t.Fatalf("legacy sticker search = %+v, %v", hits, err)
	}
	if err := legacy.Record(ctx, "", legacyData, "png", "image/png", "笑死", "c"); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := legacy.Get(legacyHash); !ok {
		t.Fatal("legacy promoted file disappeared after record")
	}
}

func TestStickerTwoSendersPromote(t *testing.T) {
	data := testPNG(t, 14, 14, 4)
	lib := NewStickerLibrary(t.TempDir(), config.StickersConfig{
		MinCount: 5, MaxCount: 10, MaxBytes: 1 << 20, MaxAgeDays: 90,
	}, testLogger())
	hash := StickerHash(data)
	if err := lib.Record(context.Background(), hash, data, "png", "image/png", "笑死", "a"); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := lib.Get(hash); ok {
		t.Fatal("single observation promoted")
	}
	if err := lib.Record(context.Background(), hash, data, "png", "image/png", "笑死", "b"); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := lib.Get(hash); !ok {
		t.Fatal("two distinct senders should promote")
	}
}

func TestStickerTotalBytesAndUnpromotedPrune(t *testing.T) {
	makeData := func(tag string) []byte {
		return []byte(strings.Repeat(tag, 80))
	}
	a, b, c := makeData("a"), makeData("b"), makeData("c")
	cfg := config.StickersConfig{MinCount: 2, MaxCount: 10, MaxBytes: 150, MaxAgeDays: 90}
	lib := NewStickerLibrary(t.TempDir(), cfg, testLogger())
	ctx := context.Background()
	for i, data := range [][]byte{a, b, c} {
		hash := StickerHash(data)
		for n := 0; n < 2; n++ {
			if err := lib.Record(ctx, hash, data, "png", "image/png", string(rune('A'+i)), "sender"); err != nil {
				t.Fatalf("record %d/%d: %v", i, n, err)
			}
		}
		if stats := lib.Stats(); stats.Bytes > 150 {
			t.Fatalf("after record %d, total sticker bytes %d exceed maxBytes 150", i, stats.Bytes)
		}
	}
	// A single image over maxBytes is rejected rather than promoted.
	big := []byte(strings.Repeat("x", 151))
	if err := lib.Record(ctx, "", big, "png", "image/png", "big", "s"); !errors.Is(err, ErrStickerTooLarge) {
		t.Fatalf("oversized sticker error = %v, want ErrStickerTooLarge", err)
	}

	// Unpromoted observations expire after maxAgeDays instead of growing forever.
	clk := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	small := testPNG(t, 8, 8, 2)
	ageLib := NewStickerLibrary(t.TempDir(), config.StickersConfig{
		MinCount: 10, MaxCount: 10, MaxBytes: 1 << 20, MaxAgeDays: 1,
	}, testLogger())
	ageLib.now = func() time.Time { return clk }
	if err := ageLib.Record(ctx, "", small, "png", "image/png", "once", "a"); err != nil {
		t.Fatal(err)
	}
	if stats := ageLib.Stats(); stats.Tracked != 1 || stats.Count != 0 {
		t.Fatalf("before age prune: %+v", stats)
	}
	clk = clk.Add(48 * time.Hour)
	if err := ageLib.Prune(ctx); err != nil {
		t.Fatal(err)
	}
	if stats := ageLib.Stats(); stats.Tracked != 0 || stats.Count != 0 {
		t.Fatalf("unpromoted entry was not cleaned: %+v", stats)
	}
}

func TestStickerCorruptIndexBackupAndRebuild(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "stickers")
	data := testPNG(t, 12, 12, 7)
	hash := StickerHash(data)
	writeTestFile(t, filepath.Join(dir, hash+".png"), data, 0o640)
	writeTestFile(t, filepath.Join(dir, "index.json"), []byte("{broken"), 0o640)
	lib := NewStickerLibrary(root, config.StickersConfig{MinCount: 2, MaxCount: 10, MaxBytes: 1 << 20, MaxAgeDays: 90}, testLogger())
	backups, _ := filepath.Glob(filepath.Join(dir, "index.json.corrupt-*"))
	if len(backups) == 0 {
		t.Fatal("corrupt sticker index was not backed up")
	}
	if _, _, ok := lib.Get(hash); !ok {
		t.Fatal("rebuilt sticker not accessible")
	}
	if stats := lib.Stats(); stats.Count != 1 || stats.Tracked != 1 {
		t.Fatalf("rebuilt sticker stats = %+v", stats)
	}
	hits, err := lib.Search("", 5)
	if err != nil || len(hits) != 1 || hits[0].Hash != hash {
		t.Fatalf("rebuilt sticker search = %+v, %v", hits, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "index.json")); err != nil {
		t.Fatalf("index was not rewritten after rebuild: %v", err)
	}
}
