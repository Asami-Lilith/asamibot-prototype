package arcade_test

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"strings"
	"testing"
	"time"

	"lilith-bot/internal/arcade"
	"lilith-bot/internal/store"
)

var acceptanceNow = time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)

var acceptanceSink arcade.Result

func acceptanceOpen(tb testing.TB, path string) *store.Store {
	tb.Helper()
	db, err := store.Open(path, "acceptance-bot", store.OpenOptions{})
	if err != nil {
		tb.Fatalf("open store: %v", err)
	}
	return db
}

func acceptanceHandle(tb testing.TB, db *store.Store, bot, chat, user, key, text string) arcade.Result {
	return acceptanceHandleAt(tb, db, bot, chat, user, key, text, acceptanceNow)
}

func acceptanceHandleAt(tb testing.TB, db *store.Store, bot, chat, user, key, text string, now time.Time) arcade.Result {
	tb.Helper()
	res, err := arcade.Handle(context.Background(), db, nil, bot, chat, user, key, text, now)
	if err != nil {
		tb.Fatalf("Handle(%q): %v", text, err)
	}
	if strings.TrimSpace(res.Text) == "" {
		tb.Fatalf("Handle(%q) returned empty text", text)
	}
	return res
}

func acceptancePNG(tb testing.TB, data []byte) (int, int) {
	tb.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		tb.Fatalf("decode PNG: %v", err)
	}
	bounds := img.Bounds()
	if bounds.Dx() == 0 || bounds.Dy() == 0 {
		tb.Fatalf("decoded PNG is empty: %v", bounds)
	}
	return bounds.Dx(), bounds.Dy()
}

func acceptanceMenuExamples(tb testing.TB, menu string) []string {
	tb.Helper()
	var examples []string
	for _, line := range strings.Split(menu, "\n") {
		line = strings.TrimSpace(line)
		if _, rest, ok := strings.Cut(line, "例："); ok {
			if example, _, ok := strings.Cut(rest, "｜"); ok {
				rest = example
			}
			examples = append(examples, strings.TrimSpace(rest))
		}
	}
	return examples
}

func TestAcceptancePlayerJourney(t *testing.T) {
	path := t.TempDir() + "/arcade.db"
	db := acceptanceOpen(t, path)
	t.Cleanup(func() { _ = db.Close() })

	const bot, chat, user = "bot-a", "group-a", "player-secret-123"
	menu := acceptanceHandle(t, db, bot, chat, user, "menu-open", "#游乐场")
	for _, command := range []string{
		"#街报", "#凑局", "#冰箱", "#猫旅", "#旅册", "#造街", "#街景",
		"#剧场", "#片单", "#捏人", "#角色卡", "#末班车", "#深潜", "#破译", "#钓鱼",
		"#星图", "#擂台", "#灯阵", "#雾港", "#跑团", "#团况",
	} {
		if !strings.Contains(menu.Text, command) {
			t.Fatalf("menu missing %q: %q", command, menu.Text)
		}
	}
	examples := acceptanceMenuExamples(t, menu.Text)
	want := []string{
		"#街报", "#凑局 发起 桌游", "#冰箱 番茄 鸡蛋", "#猫旅 出发",
		"#造街 书店", "#剧场 开拍", "#捏人", "#末班车 发车", "#深潜 开始",
		"#破译 0123", "#钓鱼 浅滩", "#星图", "#擂台 发起", "#灯阵 11",
		"#雾港 入港 灯师", "#跑团 开团 灯师",
	}
	if len(examples) != len(want) {
		t.Fatalf("menu examples = %v, want %v", examples, want)
	}
	seen := make(map[string]bool, len(examples))
	for _, example := range examples {
		seen[example] = true
	}
	for _, example := range want {
		if !seen[example] {
			t.Fatalf("menu missing example %q: %v", example, examples)
		}
	}

	var sky arcade.Result
	skyKey := ""
	lanternKey := ""
	for i, example := range examples {
		key := fmt.Sprintf("menu-example-%d", i)
		res := acceptanceHandle(t, db, bot, chat, user, key, example)
		if !strings.Contains(res.Text, "下一步") && !strings.Contains(res.Text, "#") {
			t.Fatalf("menu example %q is not playable: %q", example, res.Text)
		}
		if strings.Contains(res.Text, "没认出") || strings.Contains(res.Text, "暂未开放") ||
			strings.Contains(res.Text, "暂时无法") {
			t.Fatalf("menu example %q rejected: %q", example, res.Text)
		}
		if example == "#星图" {
			sky, skyKey = res, key
			if w, h := acceptancePNG(t, res.PNG); w < 64 || h < 64 {
				t.Fatalf("star map too small: %dx%d", w, h)
			}
		} else if example == "#捏人" {
			if w, h := acceptancePNG(t, res.PNG); w < 64 || h < 64 {
				t.Fatalf("doll card too small: %dx%d", w, h)
			}
		} else if len(res.PNG) != 0 {
			t.Fatalf("unexpected image from %q: %d bytes", example, len(res.PNG))
		}
		if example == "#灯阵 11" {
			lanternKey = key
		}
		if strings.Contains(res.Text, user) || strings.Contains(res.Text, key) {
			t.Fatalf("reply leaked internal identity for %q: %q", example, res.Text)
		}
	}

	lanternBefore := acceptanceHandle(t, db, bot, chat, user, "status-lantern-before", "#灯阵")
	if !strings.Contains(lanternBefore.Text, " 1 步") {
		t.Fatalf("lantern example did not persist progress: %q", lanternBefore.Text)
	}
	vaultBefore := acceptanceHandle(t, db, bot, chat, user, "status-vault-before", "#破译")
	if strings.Contains(vaultBefore.Text, "还剩 5040 种候选") {
		t.Fatalf("vault example did not record a guess: %q", vaultBefore.Text)
	}

	if err := db.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}
	db = acceptanceOpen(t, path)

	replay := acceptanceHandleAt(t, db, bot, chat, user, skyKey, "#星图", acceptanceNow.Add(48*time.Hour))
	if replay.Text != sky.Text || !bytes.Equal(replay.PNG, sky.PNG) || replay.State != nil {
		t.Fatalf("image replay after restart across days = %+v, want image and text %q", replay, sky.Text)
	}
	lanternAfter := acceptanceHandle(t, db, bot, chat, user, "status-lantern-after", "#灯阵")
	if lanternAfter.Text != lanternBefore.Text {
		t.Fatalf("lantern state changed across restart: %q -> %q", lanternBefore.Text, lanternAfter.Text)
	}
	vaultAfter := acceptanceHandle(t, db, bot, chat, user, "status-vault-after", "#破译")
	if vaultAfter.Text != vaultBefore.Text {
		t.Fatalf("vault state changed across restart: %q -> %q", vaultBefore.Text, vaultAfter.Text)
	}

	otherGroup := acceptanceHandle(t, db, bot, "group-b", user, lanternKey, "#灯阵")
	otherBot := acceptanceHandle(t, db, "bot-b", chat, user, lanternKey, "#灯阵")
	for name, res := range map[string]arcade.Result{"group": otherGroup, "bot": otherBot} {
		if !strings.Contains(res.Text, " 0 步") {
			t.Fatalf("%s isolation broken, expected fresh lantern: %q", name, res.Text)
		}
	}
}

func BenchmarkAcceptancePracticeCommand(b *testing.B) {
	db := acceptanceOpen(b, b.TempDir()+"/practice.db")
	b.Cleanup(func() { _ = db.Close() })
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := arcade.Handle(context.Background(), db, nil, "bench-bot", "bench-chat",
			"bench-user", fmt.Sprintf("practice-%d", i), "#破译 0123", acceptanceNow)
		if err != nil {
			b.Fatal(err)
		}
		acceptanceSink = res
	}
}

func BenchmarkAcceptanceImageCommand(b *testing.B) {
	db := acceptanceOpen(b, b.TempDir()+"/image.db")
	b.Cleanup(func() { _ = db.Close() })
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := arcade.Handle(context.Background(), db, nil, "bench-bot", "bench-chat",
			"bench-user", fmt.Sprintf("image-%d", i), "#星图", acceptanceNow)
		if err != nil {
			b.Fatal(err)
		}
		if len(res.PNG) == 0 {
			b.Fatal("image command returned no PNG")
		}
		acceptanceSink = res
	}
}
