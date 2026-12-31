package media

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"lilith-bot/internal/config"
	"lilith-bot/internal/safefetch"
)

var bangumiTestSummary = strings.Repeat("长简介", 50)

func newBangumiFixture(t *testing.T) string {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "bangumi.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
CREATE TABLE characters (id INTEGER PRIMARY KEY, name TEXT NOT NULL, cn_name TEXT, aliases TEXT, summary TEXT, collects INTEGER, comments INTEGER, gender TEXT, profile TEXT);
CREATE TABLE character_tags (character_id INTEGER NOT NULL, tag TEXT NOT NULL, PRIMARY KEY(character_id, tag));
CREATE TABLE subjects (id INTEGER PRIMARY KEY, name TEXT NOT NULL, name_cn TEXT, score REAL, rank INTEGER, date TEXT, nsfw INTEGER NOT NULL DEFAULT 0, summary TEXT, tags TEXT, kind TEXT NOT NULL DEFAULT '动漫');
CREATE TABLE links (character_id INTEGER NOT NULL, subject_id INTEGER NOT NULL, type INTEGER NOT NULL, ord INTEGER, PRIMARY KEY(character_id, subject_id));
CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT);
`)
	if err != nil {
		db.Close()
		t.Fatalf("create fixture schema: %v", err)
	}
	characters := []struct {
		id                                          int64
		name, cn, aliases, summary, gender, profile string
		collects, comments                          int
	}{
		{1, "ルルーシュ", "鲁路修", `["L.L."]`, bangumiTestSummary, "男", `{"声优":"福山润","CV":"x"}`, 100, 5},
		{2, "C.C.", "", "", "魔女", "女", `{"CV":"由加里"}`, 80, 3},
		{3, "隐藏角色", "隐藏角色", "", "不该出现", "男", "", 999, 99},
		{4, "无性别角色", "无性别角色", "", "测试", "无", "", 0, 0},
		{5, "游戏角色", "游戏角色", "", "游戏", "男", "", 0, 0},
	}
	for _, c := range characters {
		var aliases any
		if c.aliases != "" {
			aliases = c.aliases
		}
		if _, err := db.Exec(`INSERT INTO characters VALUES (?,?,?,?,?,?,?,?,?)`,
			c.id, c.name, c.cn, aliases, c.summary, c.collects, c.comments, c.gender, c.profile); err != nil {
			t.Fatalf("insert character %d: %v", c.id, err)
		}
	}
	subjects := []struct {
		id                        int64
		name, cn                  string
		score                     float64
		rank                      int
		date, summary, tags, kind string
		nsfw                      int
	}{
		{10, "コードギアス", "反叛的鲁路修", 8.3, 84, "2008-04-06", "简介", `["机战","奇幻"]`, "动漫", 0},
		{11, "R18 作品", "隐藏作品", 7.0, 9999, "2020-01-01", "nsfw", `[]`, "动漫", 1},
		{12, "2020 作品", "2020作品", 9.1, 20, "2020-04-01", "简介2", `[]`, "动漫", 0},
		{13, "某游戏", "某游戏", 8.0, 100, "2015-06-01", "游戏简介", `[]`, "游戏", 0},
	}
	for _, s := range subjects {
		if _, err := db.Exec(`INSERT INTO subjects VALUES (?,?,?,?,?,?,?,?,?,?)`,
			s.id, s.name, s.cn, s.score, s.rank, s.date, s.nsfw, s.summary, s.tags, s.kind); err != nil {
			t.Fatalf("insert subject %d: %v", s.id, err)
		}
	}
	for _, link := range [][4]int64{{1, 10, 1, 0}, {2, 10, 2, 1}, {3, 11, 1, 0}, {4, 10, 3, 2}, {5, 13, 1, 0}, {1, 12, 2, 0}} {
		if _, err := db.Exec(`INSERT INTO links VALUES (?,?,?,?)`, link[0], link[1], link[2], link[3]); err != nil {
			t.Fatalf("insert link: %v", err)
		}
	}
	for _, tag := range [][2]any{{1, "黑发"}, {1, "花泽香菜"}, {2, "银发"}, {3, "不明"}} {
		if _, err := db.Exec(`INSERT OR IGNORE INTO character_tags VALUES (?,?)`, tag[0], tag[1]); err != nil {
			t.Fatalf("insert tag: %v", err)
		}
	}
	if _, err := db.Exec(`INSERT INTO meta VALUES ('nsfw_filtered','true')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return dbPath
}

func newBangumiTestService(t *testing.T, dbPath string, cache *ImageCache, mirror string) *BangumiService {
	t.Helper()
	cfg := config.BangumiConfig{
		Enabled: boolPtr(true), DB: dbPath, Mirrors: []string{mirror}, TimeoutMs: 2000,
		ImageCacheDays: 30, TagSimilarity: 0.6, CommandCooldownMs: 4000,
	}
	svc, err := NewBangumi(cfg, t.TempDir(), cache, testLogger())
	if err != nil {
		t.Fatalf("new bangumi: %v", err)
	}
	return svc
}

func TestBangumiQueriesNSFWAndTags(t *testing.T) {
	dbPath := newBangumiFixture(t)
	svc := newBangumiTestService(t, dbPath, nil, "https://mirror.invalid")
	defer svc.Close()
	ctx := context.Background()
	if !svc.Available() {
		t.Fatal("fixture DB should be available")
	}

	chars, err := svc.SearchCharacters(ctx, "鲁路修", 5)
	if err != nil || len(chars) != 1 || chars[0].ID != 1 || chars[0].CnName != "鲁路修" ||
		len(chars[0].Aliases) != 1 || chars[0].Aliases[0] != "L.L." || chars[0].Subjects != 2 {
		t.Fatalf("search character 鲁路修 = %+v, %v", chars, err)
	}
	if chars, err := svc.SearchCharacters(ctx, "L.L.", 5); err != nil || len(chars) != 1 || chars[0].ID != 1 {
		t.Fatalf("alias search = %+v, %v", chars, err)
	}
	if chars, err := svc.SearchCharacters(ctx, "隐藏", 5); err != nil || len(chars) != 0 {
		t.Fatalf("nsfw-only character leaked into search: %+v, %v", chars, err)
	}
	if _, err := svc.Character(ctx, 3); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Character(3) error = %v, want ErrNotFound", err)
	}
	// Even an id lookup of the NSFW subject must fail.
	if _, err := svc.Subject(ctx, 11); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Subject(11) error = %v, want ErrNotFound", err)
	}
	subjects, err := svc.SearchSubjects(ctx, "隐藏", 5)
	if err != nil || len(subjects) != 0 {
		t.Fatalf("nsfw subject leaked into search: %+v, %v", subjects, err)
	}
	subjects, err = svc.SearchSubjects(ctx, "鲁路修", 5)
	if err != nil || len(subjects) != 1 || subjects[0].ID != 10 || len(subjects[0].Tags) != 2 ||
		subjects[0].Score != 8.3 || subjects[0].Characters != 3 {
		t.Fatalf("search subject = %+v, %v", subjects, err)
	}
	character, err := svc.Character(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if character.Profile["声优"] != "福山润" || character.Gender != "男" || character.Collects != 100 {
		t.Fatalf("character detail = %+v", character)
	}
	subject, err := svc.Subject(ctx, 10)
	if err != nil || subject.Kind != "动漫" || strings.Join(subject.Tags, ",") != "机战,奇幻" {
		t.Fatalf("subject detail = %+v, %v", subject, err)
	}
	cast, err := svc.CharactersOf(ctx, 10, 10)
	if err != nil || len(cast) != 3 || cast[0].ID != 1 || cast[1].ID != 2 || cast[2].ID != 4 ||
		cast[0].RoleType != 1 || cast[1].RoleType != 2 || cast[2].RoleType != 3 {
		t.Fatalf("cast = %+v, %v", cast, err)
	}
	if cast, err := svc.CharactersOf(ctx, 11, 10); err != nil || len(cast) != 0 {
		t.Fatalf("nsfw subject cast leaked: %+v, %v", cast, err)
	}
	works, err := svc.SubjectsOf(ctx, 1, 5)
	if err != nil || len(works) != 2 || works[0].ID != 10 || works[1].ID != 12 {
		t.Fatalf("subjects of character = %+v, %v", works, err)
	}
	if works, err := svc.SubjectsOf(ctx, 3, 5); err != nil || len(works) != 0 {
		t.Fatalf("nsfw-only character works leaked: %+v, %v", works, err)
	}

	// Every draw path must exclude the NSFW subject and its orphan character.
	for i := 0; i < 40; i++ {
		picked, err := svc.Random(ctx, RandomOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if picked.Subject.ID == 11 || picked.Character.ID == 3 {
			t.Fatalf("random returned NSFW row: %+v", picked)
		}
		if picked.Subject.Kind != "动漫" {
			t.Fatalf("default kind should be 动漫: %+v", picked.Subject)
		}
	}
	for i := 0; i < 10; i++ {
		picked, err := svc.Random(ctx, RandomOptions{Role: "主角", Kind: "动漫"})
		if err != nil || picked.Character.ID != 1 || picked.Subject.ID != 10 || picked.RoleType != 1 {
			t.Fatalf("role filter = %+v, %v", picked, err)
		}
	}
	if picked, err := svc.Random(ctx, RandomOptions{Gender: "女"}); err != nil || picked.Character.ID != 2 {
		t.Fatalf("gender filter = %+v, %v", picked, err)
	}
	if picked, err := svc.Random(ctx, RandomOptions{Gender: "无"}); err != nil || picked.Character.ID != 4 {
		t.Fatalf("gender 无 filter = %+v, %v", picked, err)
	}
	if picked, err := svc.Random(ctx, RandomOptions{Year: 2020}); err != nil || picked.Subject.ID != 12 || picked.Character.ID != 1 {
		t.Fatalf("year filter = %+v, %v", picked, err)
	}
	if picked, err := svc.Random(ctx, RandomOptions{Score: &ScoreFilter{Op: "=", Value: 8.3}}); err != nil || picked.Subject.ID != 10 {
		t.Fatalf("score = filter = %+v, %v", picked, err)
	}
	if picked, err := svc.Random(ctx, RandomOptions{Score: &ScoreFilter{Op: ">", Value: 9}}); err != nil || picked.Subject.ID != 12 {
		t.Fatalf("score > filter = %+v, %v", picked, err)
	}
	if picked, err := svc.Random(ctx, RandomOptions{Kind: "游戏"}); err != nil || picked.Subject.ID != 13 || picked.Character.ID != 5 {
		t.Fatalf("game kind = %+v, %v", picked, err)
	}
	if picked, err := svc.Random(ctx, RandomOptions{Kind: "acgn"}); err != nil || (picked.Subject.Kind != "动漫" && picked.Subject.Kind != "游戏") {
		t.Fatalf("acgn kind = %+v, %v", picked, err)
	}
	for _, tag := range []string{"黑发", "黑髪", "黑头发"} {
		picked, err := svc.Random(ctx, RandomOptions{Tags: []string{tag}})
		if err != nil || picked.Character.ID != 1 {
			t.Fatalf("tag %q = %+v, %v", tag, picked, err)
		}
	}
	miss, err := svc.Random(ctx, RandomOptions{Tags: []string{"完全不存在的标签"}})
	if err != nil || len(miss.MissingTags) != 1 || miss.MissingTags[0] != "完全不存在的标签" {
		t.Fatalf("missing tags = %+v, %v", miss, err)
	}
	matches, missing, err := svc.MatchTags(ctx, []string{"黑头发", "不存在"}, 0, 0)
	if err != nil || len(matches) != 1 || len(matches[0].Tags) == 0 || len(missing) != 1 {
		t.Fatalf("MatchTags = %+v, %v, %v", matches, missing, err)
	}
	// Tags that only exist on an NSFW-only character are not exposed either.
	if matches, missing, err := svc.MatchTags(ctx, []string{"不明"}, 0, 0); err != nil || len(matches) != 0 || len(missing) != 1 {
		t.Fatalf("NSFW-only tag should be missing: matches=%+v missing=%+v err=%v", matches, missing, err)
	}
}

func TestBangumiReopensOnMtimeChange(t *testing.T) {
	dbPath := newBangumiFixture(t)
	svc := newBangumiTestService(t, dbPath, nil, "https://mirror.invalid")
	defer svc.Close()
	ctx := context.Background()
	if chars, err := svc.SearchCharacters(ctx, "新角色", 5); err != nil || len(chars) != 0 {
		t.Fatalf("pre-insert search = %+v, %v", chars, err)
	}
	writer, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Exec(`INSERT INTO characters VALUES (7,'新角色','新角色',NULL,'新添加',0,0,'女',NULL)`); err != nil {
		writer.Close()
		t.Fatal(err)
	}
	if _, err := writer.Exec(`INSERT INTO links VALUES (7,10,1,0)`); err != nil {
		writer.Close()
		t.Fatal(err)
	}
	if _, err := writer.Exec(`INSERT INTO character_tags VALUES (7,'黑发')`); err != nil {
		writer.Close()
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(dbPath, future, future); err != nil {
		t.Fatal(err)
	}
	chars, err := svc.SearchCharacters(ctx, "新角色", 5)
	if err != nil || len(chars) != 1 || chars[0].ID != 7 {
		t.Fatalf("post-insert search (mtime reopen) = %+v, %v", chars, err)
	}
}

func TestBangumiMissingDBAvailableFalse(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "missing.db")
	svc := newBangumiTestService(t, dbPath, nil, "https://mirror.invalid")
	defer svc.Close()
	if svc.Available() {
		t.Fatal("missing DB reported available")
	}
	if _, err := svc.SearchCharacters(context.Background(), "x", 5); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("missing DB query error = %v, want ErrUnavailable", err)
	}
}

func TestBangumiDrawAndCoverCaches(t *testing.T) {
	dbPath := newBangumiFixture(t)
	cover := testPNG(t, 30, 30, 8)
	var apiCalls atomic.Int64
	var coverHits atomic.Int64
	var server *httptest.Server
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v0/characters/1":
			apiCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"nsfw":false,"images":{"medium":"%s/cover.png","large":""}}`, server.URL)
		case "/v0/characters/2":
			apiCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"nsfw":true,"images":{"medium":"` + server.URL + `/cover.png"}}`))
		case "/cover.png":
			coverHits.Add(1)
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(cover)
		default:
			http.NotFound(w, r)
		}
	})
	server = httptest.NewServer(handler)
	defer server.Close()

	cache := NewImageCache(t.TempDir(), config.ImagesConfig{CacheMaxBytes: 1 << 20, CacheMaxAgeDays: 7}, testLogger())
	svc := newBangumiTestService(t, dbPath, cache, server.URL)
	defer svc.Close()
	svc.SetHTTPClient(server.Client())
	svc.SetSafeFetch(&safefetch.Client{AllowPrivate: true})
	ctx := context.Background()

	cmd, ok := ParseCommand("#角色 主角 黑发")
	if !ok || cmd.Role != "主角" || cmd.Kind != "动漫" || len(cmd.Tags) != 1 {
		t.Fatalf("parse #角色 = %+v, %v", cmd, ok)
	}
	result, err := svc.Draw(ctx, cmd)
	if err != nil {
		t.Fatalf("draw: %v", err)
	}
	if result.Character.ID != 1 || result.Title != "ルルーシュ（鲁路修）" || result.Source != "反叛的鲁路修" ||
		result.Score != 8.3 || result.Rank != 84 || result.Voice != "福山润" {
		t.Fatalf("draw result = %+v", result)
	}
	if len([]rune(result.Summary)) != 120 {
		t.Fatalf("summary length = %d, want 120", len([]rune(result.Summary)))
	}
	if !strings.Contains(result.Text, "【随机角色】ルルーシュ（鲁路修）") ||
		!strings.Contains(result.Text, "出自《反叛的鲁路修》 · 评分 8.3 · 排名 84 · 声优 福山润") {
		t.Fatalf("draw text = %q", result.Text)
	}
	if len(result.Image) == 0 || result.ImageExt != "png" || result.ImageContentType != "image/png" ||
		result.ImageURL != server.URL+"/cover.png" {
		t.Fatalf("draw image fields = len %d ext=%q type=%q url=%q note=%q", len(result.Image), result.ImageExt, result.ImageContentType, result.ImageURL, result.Note)
	}
	if apiCalls.Load() != 1 {
		t.Fatalf("API calls after first draw = %d, want 1", apiCalls.Load())
	}
	if coverHits.Load() != 1 {
		t.Fatalf("cover downloads after first draw = %d, want 1", coverHits.Load())
	}
	image, err := svc.CharacterImage(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if image.Path == "" || image.URL != server.URL+"/cover.png" || len(image.Data) != len(cover) {
		t.Fatalf("second character image = %+v", image)
	}
	if apiCalls.Load() != 1 {
		t.Fatalf("cover URL cache was not reused: API calls=%d", apiCalls.Load())
	}
	if coverHits.Load() != 1 {
		t.Fatalf("already-downloaded cover was fetched again: downloads=%d", coverHits.Load())
	}
	if _, err := svc.CharacterImage(ctx, 2); !errors.Is(err, ErrNSFW) {
		t.Fatalf("NSFW cover error = %v, want ErrNSFW", err)
	}
	if _, err := os.Stat(filepath.Join(svc.botRoot, "bangumi-images.json")); err != nil {
		t.Fatalf("image URL cache was not persisted: %v", err)
	}

	// Offline mirror: text still succeeds and the cover failure becomes a note.
	offline := newBangumiTestService(t, dbPath, nil, "http://127.0.0.1:1")
	defer offline.Close()
	offline.cfg.TimeoutMs = 100
	offline.timeout = 100 * time.Millisecond
	offline.client = &http.Client{Timeout: offline.timeout}
	result, err = offline.Draw(ctx, &Command{Role: "主角", Kind: "动漫", Tags: []string{"黑发"}})
	if err != nil {
		t.Fatalf("offline draw should still return text: %v", err)
	}
	if len(result.Image) != 0 || result.Note != "镜像暂时不可达，先发文字" || !strings.Contains(result.Text, "【随机角色】") {
		t.Fatalf("offline draw result = %+v", result)
	}
}

func TestBangumiParseCommand(t *testing.T) {
	base := []string{"#角色", "/#角色", "#抽卡", "/抽卡", "#抽角色", "#随机角色", "#bangumi", "#random"}
	for _, text := range base {
		cmd, ok := ParseCommand(text)
		if !ok || cmd.Role != "any" || cmd.Kind != "动漫" || len(cmd.Tags) != 0 || cmd.Raw != text {
			t.Fatalf("parse %q = %+v, %v", text, cmd, ok)
		}
	}
	if cmd, ok := ParseCommand("#角色 主角"); !ok || cmd.Role != "主角" {
		t.Fatalf("role 主角 = %+v, %v", cmd, ok)
	}
	if cmd, ok := ParseCommand("#角色 main"); !ok || cmd.Role != "主角" {
		t.Fatalf("role main = %+v, %v", cmd, ok)
	}
	if cmd, ok := ParseCommand("#抽卡 配角"); !ok || cmd.Role != "配角" {
		t.Fatalf("role 配角 = %+v, %v", cmd, ok)
	}
	if cmd, ok := ParseCommand("#角色，主角"); !ok || cmd.Role != "主角" {
		t.Fatalf("comma boundary = %+v, %v", cmd, ok)
	}
	if cmd, ok := ParseCommand("#角色：配角"); !ok || cmd.Role != "配角" {
		t.Fatalf("colon boundary = %+v, %v", cmd, ok)
	}
	if cmd, ok := ParseCommand("#角色主角"); !ok || cmd.Role != "主角" {
		t.Fatalf("glued role = %+v, %v", cmd, ok)
	}
	cmd, ok := ParseCommand("#角色 主角 女 2018 8.5 长发 花泽香菜")
	if !ok || cmd.Role != "主角" || cmd.Gender != "女" || cmd.Year != 2018 || cmd.Score == nil ||
		cmd.Score.Op != ">=" || cmd.Score.Value != 8.5 || len(cmd.Tags) != 2 ||
		cmd.Tags[0] != "长发" || cmd.Tags[1] != "花泽香菜" {
		t.Fatalf("full command = %+v, %v", cmd, ok)
	}
	if cmd, _ := ParseCommand("#角色 =8"); cmd.Score == nil || cmd.Score.Op != "=" || cmd.Score.Value != 8 {
		t.Fatalf("=8 = %+v", cmd)
	}
	if cmd, _ := ParseCommand("#角色 >7"); cmd.Score == nil || cmd.Score.Op != ">" || cmd.Score.Value != 7 {
		t.Fatalf(">7 = %+v", cmd)
	}
	if cmd, _ := ParseCommand("#角色 <=6.5"); cmd.Score == nil || cmd.Score.Op != "<=" || cmd.Score.Value != 6.5 {
		t.Fatalf("<=6.5 = %+v", cmd)
	}
	if cmd, _ := ParseCommand("#角色 无性别"); cmd.Gender != "无" {
		t.Fatalf("无性别 = %+v", cmd)
	}
	if cmd, _ := ParseCommand("#角色 12"); len(cmd.Tags) != 1 || cmd.Tags[0] != "12" {
		t.Fatalf("12 should be a tag = %+v", cmd)
	}
	if cmd, _ := ParseCommand("#角色 游戏"); cmd.Kind != "游戏" {
		t.Fatalf("游戏 = %+v", cmd)
	}
	if cmd, _ := ParseCommand("#角色 漫畫 女"); cmd.Kind != "漫画" || cmd.Gender != "女" {
		t.Fatalf("漫畫 = %+v", cmd)
	}
	if cmd, _ := ParseCommand("#角色 acgn"); cmd.Kind != "acgn" {
		t.Fatalf("acgn = %+v", cmd)
	}
	for _, text := range []string{"角色", "#角色们", "#rest", "今天抽卡吗", "#角色主角 女", "#角色 随便"} {
		if text == "#角色 随便" {
			if cmd, ok := ParseCommand(text); !ok || len(cmd.Tags) != 1 || cmd.Tags[0] != "随便" {
				t.Fatalf("rank unknown word %q = %+v, %v", text, cmd, ok)
			}
			continue
		}
		if cmd, ok := ParseCommand(text); ok {
			t.Fatalf("%q should not parse: %+v", text, cmd)
		}
	}
	if got := TagSimilarity("长发", "长头发"); got < 0.66 || got > 0.67 {
		t.Fatalf("TagSimilarity(长发,长头发) = %v", got)
	}
	if got := TagSimilarity("银发", "金发"); got != 0.5 {
		t.Fatalf("TagSimilarity(银发,金发) = %v", got)
	}
	if CanonicalTag("金髪") != "金发" || CanonicalTag("棕髮") != "棕发" || CanonicalTag("长头发") != "长发" ||
		CanonicalHairColor("黑色") != "黑发" || CanonicalHairColor("金色") != "金发" || CanonicalEyeColor("绿色") != "绿瞳" {
		t.Fatal("canonical tag mappings changed")
	}
}
