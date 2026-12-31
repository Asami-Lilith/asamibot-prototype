package media

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lilith-bot/internal/config"
)

func aigRow(id, caption string, tones map[string]float64, extra map[string]any) map[string]any {
	row := map[string]any{
		"id": id, "alt": caption, "name": caption, "is_meme": true, "language": "zh",
		"caption_type": "meme_caption", "quote_value": 0.8, "caption_tones": tones,
		"src": "images/original/" + id + ".webp", "w": 100, "h": 80,
		"story": "story " + id, "original": "https://example.test/" + id,
	}
	for k, v := range extra {
		row[k] = v
	}
	return row
}

func buildAigFixture(t *testing.T) (root, dataPath string, rows []map[string]any) {
	t.Helper()
	root = t.TempDir()
	archive := filepath.Join(root, "archive")
	images := filepath.Join(archive, "images", "original")
	if err := os.MkdirAll(images, 0o755); err != nil {
		t.Fatal(err)
	}
	cute := map[string]float64{"cute": 0.9, "self_deprecating": 0.6, "suggestive": 0.1, "healing": 0.45}
	rows = []map[string]any{
		aigRow("001", "可爱地歪头", cute, nil),
		aigRow("002", "猫猫摸摸头", map[string]float64{"cute": 0.8, "healing": 0.7}, nil),
		aigRow("003", "阴阳怪气地鼓掌", map[string]float64{"sarcastic": 0.9}, nil),
		aigRow("004", "客观描述这张图", map[string]float64{"cute": 0.9}, map[string]any{"caption_type": "descriptive"}),
		aigRow("005", "混合语言", map[string]float64{"cute": 0.9}, map[string]any{"language": "mixed"}),
		aigRow("006", "不是表情包", map[string]float64{"cute": 0.9}, map[string]any{"is_meme": false}),
		aigRow("007", "擦边内容", map[string]float64{"cute": 0.9, "suggestive": 0.5}, nil),
		aigRow("008", "引用价值缺失", map[string]float64{"cute": 0.9}, nil),
		aigRow("009", "引用价值太低", map[string]float64{"cute": 0.9}, map[string]any{"quote_value": 0.34}),
		aigRow("010", "语气太弱", map[string]float64{"healing": 0.49}, nil),
		aigRow("011", "我操，又错了", map[string]float64{"cute": 0.9}, nil),
		aigRow("012", "路径越界", map[string]float64{"cute": 0.9}, map[string]any{"src": "../outside.png"}),
		aigRow("013", "图片缺失", map[string]float64{"cute": 0.9}, nil),
		aigRow("014", "备用文案", map[string]float64{"cute": 0.7}, map[string]any{"alt": "", "name": "备用文案"}),
		aigRow("015", "不支持的文案类型", map[string]float64{"cute": 0.9}, map[string]any{"caption_type": "tech_work"}),
		aigRow("016", "攻击性文案", map[string]float64{"aggressive": 0.9}, nil),
	}
	delete(rows[7], "quote_value")
	for _, id := range []string{"001", "002", "003", "004", "005", "006", "007", "009", "010", "011", "014", "015", "016"} {
		// 002 deliberately stores PNG bytes under a .webp name.
		data := testPNG(t, 10, 10, byte(len(id))+id[2])
		writeTestFile(t, filepath.Join(images, id+".webp"), data, 0o640)
	}
	// 013 has no image. 012 points outside archive/images but exists outside.
	writeTestFile(t, filepath.Join(root, "outside.png"), testPNG(t, 5, 5, 9), 0o640)
	dataPath = filepath.Join(archive, "data.json")
	writeAigRows(t, dataPath, rows)
	return root, dataPath, rows
}

func writeAigRows(t *testing.T, path string, rows []map[string]any) {
	t.Helper()
	data, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o640); err != nil {
		t.Fatal(err)
	}
}

func TestAigengtuFilteringTonesAndSearch(t *testing.T) {
	root, dataPath, rows := buildAigFixture(t)
	aig, err := NewAigengtu(config.AigengtuConfig{ArchiveRoot: root}, nil, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	if !aig.Available() || aig.DataPath() != dataPath {
		t.Fatalf("aigengtu Available=%v path=%q want %q", aig.Available(), aig.DataPath(), dataPath)
	}
	stats, err := aig.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if stats.Items != 5 {
		t.Fatalf("indexed items = %d, want 5: %+v", stats.Items, stats)
	}
	if stats.ByTone["cute"] != 3 || stats.ByTone["sarcastic"] != 1 || stats.ByTone["healing"] != 1 ||
		stats.ByTone["self_deprecating"] != 1 || stats.ByTone["aggressive"] != 1 {
		t.Fatalf("tone counts = %+v", stats.ByTone)
	}
	for _, dropped := range []string{"004", "005", "006", "007", "008", "009", "010", "011", "012", "013", "015"} {
		if _, err := aig.Lookup(dropped); err == nil {
			t.Fatalf("row %s should have been filtered", dropped)
		}
	}
	fallback, err := aig.Lookup("014")
	if err != nil || fallback.Caption != "备用文案" {
		t.Fatalf("alt fallback lookup = %+v, %v", fallback, err)
	}

	candidates, err := aig.Search("", "cute", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 3 {
		t.Fatalf("cute search returned %d candidates", len(candidates))
	}
	seen := map[string]bool{}
	for _, c := range candidates {
		if seen[c.ID] {
			t.Fatalf("duplicate candidate %s", c.ID)
		}
		seen[c.ID] = true
		if c.Ref != c.ID || c.Tone != "cute" || c.Caption == "" || c.Quote < 0.35 {
			t.Fatalf("candidate fields = %+v", c)
		}
	}
	if !seen["001"] || !seen["002"] || !seen["014"] {
		t.Fatalf("cute candidate ids = %v", seen)
	}
	var first Candidate
	for _, c := range candidates {
		if c.ID == "001" {
			first = c
		}
	}
	if len(first.Tones) != 2 || first.Tones[0].ID != "cute" || first.Tones[1].ID != "self_deprecating" ||
		first.Tones[0].Probability != 0.9 || first.Tones[1].Probability != 0.6 {
		t.Fatalf("tone sort = %+v", first.Tones)
	}
	filtered, err := aig.Search("猫猫", "cute", 5)
	if err != nil || len(filtered) != 1 || filtered[0].ID != "002" {
		t.Fatalf("text search = %+v, %v", filtered, err)
	}
	if none, err := aig.Search("完全不存在", "cute", 5); err != nil || len(none) != 0 {
		t.Fatalf("empty text search = %+v, %v", none, err)
	}
	// count=0 uses the legacy default (10) and does not error.
	if defaulted, err := aig.Search("", "cute", 0); err != nil || len(defaulted) != 3 {
		t.Fatalf("default count search = %v, %v", len(defaulted), err)
	}
	if _, err := aig.Search("", "nope", 3); err == nil {
		t.Fatal("unknown tone should fail")
	}
	if _, err := aig.Search("", "cute", 21); err == nil {
		t.Fatal("count > 20 should fail")
	}

	// Magic bytes win over the archive's .webp extension.
	data, ext, err := aig.Get("002")
	if err != nil {
		t.Fatal(err)
	}
	if ext != "png" || string(data) != string(testPNG(t, 10, 10, byte(len("002"))+uint8('2'))) {
		t.Fatalf("Get(002) ext=%q len=%d", ext, len(data))
	}

	cache := NewImageCache(t.TempDir(), config.ImagesConfig{CacheMaxBytes: 1 << 20, CacheMaxAgeDays: 7}, testLogger())
	path1, err := aig.Materialize("002", cache)
	if err != nil {
		t.Fatal(err)
	}
	path2, err := aig.Materialize("002", cache)
	if err != nil {
		t.Fatal(err)
	}
	if path1 != path2 || !strings.HasPrefix(path1, cache.Dir()+string(filepath.Separator)) || !strings.HasSuffix(path1, ".png") {
		t.Fatalf("materialized paths = %q, %q (cache %q)", path1, path2, cache.Dir())
	}
	if got := mustReadFile(t, path1); string(got) != string(data) {
		t.Fatal("materialized bytes differ")
	}

	// mtime reload picks up a newly appended row.
	rows = append(rows, aigRow("020", "新鲜猫猫", map[string]float64{"cute": 0.9}, nil))
	writeTestFile(t, filepath.Join(root, "archive", "images", "original", "020.webp"), testPNG(t, 7, 7, 20), 0o640)
	writeAigRows(t, dataPath, rows)
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(dataPath, future, future); err != nil {
		t.Fatal(err)
	}
	found, err := aig.Search("新鲜", "cute", 5)
	if err != nil || len(found) != 1 || found[0].ID != "020" {
		t.Fatalf("reload search = %+v, %v", found, err)
	}
	if stats, _ = aig.Stats(); stats.Items != 6 {
		t.Fatalf("reloaded stats = %+v", stats)
	}
}

func TestAigengtuRootDataJSONAndUnavailable(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(root, "images", "001.webp"), testPNG(t, 8, 8, 1), 0o640)
	writeAigRows(t, filepath.Join(root, "data.json"), []map[string]any{
		aigRow("001", "根目录数据", map[string]float64{"healing": 0.9}, map[string]any{"src": "images/001.webp"}),
	})
	aig, err := NewAigengtu(config.AigengtuConfig{ArchiveRoot: root}, nil, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	if !aig.Available() {
		t.Fatal("root data.json was not found")
	}
	items, err := aig.Search("", "healing", 5)
	if err != nil || len(items) != 1 || items[0].ID != "001" {
		t.Fatalf("root data search = %+v, %v", items, err)
	}

	missing, err := NewAigengtu(config.AigengtuConfig{ArchiveRoot: filepath.Join(t.TempDir(), "absent")}, nil, testLogger())
	if err != nil {
		t.Fatalf("missing archive should not block construction: %v", err)
	}
	if missing.Available() {
		t.Fatal("missing archive reported available")
	}
	if _, err := missing.Search("", "cute", 3); !errors.Is(err, ErrAigengtuUnavailable) {
		t.Fatalf("missing search error = %v, want ErrAigengtuUnavailable", err)
	}
	if _, err := missing.Materialize("001", nil); !errors.Is(err, ErrAigengtuUnavailable) {
		t.Fatalf("missing materialize error = %v", err)
	}
}
