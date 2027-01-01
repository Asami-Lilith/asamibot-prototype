package arcade

import (
	"context"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"lilith-bot/internal/store"
)

func gazetteHandle(t *testing.T, db *store.Store, disabled []string, bot, chat, user, key, text string, now time.Time) Result {
	t.Helper()
	res, err := Handle(context.Background(), db, disabled, bot, chat, user, key, text, now)
	if err != nil {
		t.Fatalf("Handle(%q) error: %v", text, err)
	}
	return res
}

func TestGazetteTextUniquePerGroupAndDay(t *testing.T) {
	now := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	base := gazetteText("bot-a", "group-a", now, arcadeDisabledSet{}, nil)
	if len(base) == 0 || len(base) > arcadeMaxOutputBytes || !utf8.ValidString(base) {
		t.Fatalf("gazette text invalid: bytes=%d valid=%v", len(base), utf8.ValidString(base))
	}
	for _, want := range []string{"【", "】", "2026-02-03", "周二", "云历", "短讯：", "彩蛋：", "今日可玩：", "下一步："} {
		if !strings.Contains(base, want) {
			t.Fatalf("gazette missing %q: %q", want, base)
		}
	}
	if strings.Contains(base, "bot-a") || strings.Contains(base, "group-a") {
		t.Fatalf("gazette leaked raw identity: %q", base)
	}
	same := gazetteText("bot-a", "group-a", now.Add(3*time.Hour), arcadeDisabledSet{}, nil)
	if same != base {
		t.Fatalf("same group/day changed within day:\n%q\n%q", base, same)
	}
	otherGroup := gazetteText("bot-a", "group-b", now, arcadeDisabledSet{}, nil)
	otherBot := gazetteText("bot-b", "group-a", now, arcadeDisabledSet{}, nil)
	nextDay := gazetteText("bot-a", "group-a", now.AddDate(0, 0, 1), arcadeDisabledSet{}, nil)
	for name, got := range map[string]string{
		"group": otherGroup, "bot": otherBot, "day": nextDay,
	} {
		if got == base {
			t.Fatalf("%s isolation missing: gazette identical", name)
		}
	}
}

func TestGazetteRecommendFiltersDisabled(t *testing.T) {
	now := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	day := arcadeNow(now).Format("2006-01-02")
	allOff := arcadeDisabledSet{all: true}
	rec := gazetteRecommend(day, "bot-a", "group-a", allOff)
	if !strings.Contains(rec, "暂无开放玩法") || strings.Contains(rec, "#") {
		t.Fatalf("all-disabled recommendation = %q", rec)
	}

	partial := arcadeDisabledSet{ids: map[string]struct{}{"dive": {}, "reef": {}}}
	rec = gazetteRecommend(day, "bot-a", "group-a", partial)
	for _, hidden := range []string{"#深潜", "#钓鱼", "#鱼缸", "#鱼谱"} {
		if strings.Contains(rec, hidden) {
			t.Fatalf("disabled command %q recommended: %q", hidden, rec)
		}
	}
	if !strings.Contains(rec, "#") {
		t.Fatalf("enabled module missing from recommendation: %q", rec)
	}
}

func TestArcadeTrimTextBytes(t *testing.T) {
	text := strings.Repeat("长夜", 900)
	got := arcadeTrimTextBytes(text, arcadeMaxOutputBytes)
	if len(got) > arcadeMaxOutputBytes || !utf8.ValidString(got) || !strings.HasSuffix(got, "…") {
		t.Fatalf("trim invalid: len=%d valid=%v suffix=%q", len(got), utf8.ValidString(got), got[len(got)-3:])
	}
	if arcadeTrimTextBytes("短报", 32) != "短报" {
		t.Fatal("short text should not be trimmed")
	}
	for _, limit := range []int{1, 2, 3, 4, 7} {
		small := arcadeTrimTextBytes(text, limit)
		if len(small) > limit || !utf8.ValidString(small) {
			t.Fatalf("small limit %d invalid: %q", limit, small)
		}
	}
}

func TestGazetteTextKeepsNextStepWithinOutputLimit(t *testing.T) {
	now := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	progress := []string{strings.Repeat("很长的群进展", 300), "", "   "}
	text := gazetteText("b", "c", now, arcadeDisabledSet{}, progress)
	if len(text) > arcadeMaxOutputBytes || !utf8.ValidString(text) {
		t.Fatalf("gazette over limit: len=%d valid=%v", len(text), utf8.ValidString(text))
	}
	if !strings.Contains(text, "下一步：发送 #游乐场") {
		t.Fatalf("gazette lost next step: %q", text)
	}
}

func TestGazetteCrossGroupAndBotIsolationReadOnly(t *testing.T) {
	ctx := context.Background()
	db, _ := arcadeTestStore(t)
	defer db.Close()
	now := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	const bot = "bot-gazette"

	gazetteHandle(t, db, nil, bot, "group-a", "user-a1", "seed-a1", "#造街 书店", now)
	gazetteHandle(t, db, nil, bot, "group-b", "user-b1", "seed-b1", "#造街 书店", now)
	gazetteHandle(t, db, nil, bot, "group-b", "user-b2", "seed-b2", "#造街 茶铺", now)

	keyA := arcadeStateKey("street", bot, "group-a")
	keyB := arcadeStateKey("street", bot, "group-b")
	var beforeA, beforeB []byte
	if ok, err := db.GetKV(ctx, keyA, &beforeA); err != nil || !ok {
		t.Fatalf("load group A state: ok=%v err=%v", ok, err)
	}
	if ok, err := db.GetKV(ctx, keyB, &beforeB); err != nil || !ok {
		t.Fatalf("load group B state: ok=%v err=%v", ok, err)
	}

	pageA := gazetteHandle(t, db, nil, bot, "group-a", "viewer-a", "gazette-a", "#街报", now)
	pageA2 := gazetteHandle(t, db, nil, bot, "group-a", "viewer-a", "gazette-a2", "#街报", now)
	pageB := gazetteHandle(t, db, nil, bot, "group-b", "viewer-b", "gazette-b", "#街报", now)
	otherBot := gazetteHandle(t, db, nil, "bot-other", "group-a", "viewer-a", "gazette-other", "#街报", now)

	if pageA.Text != pageA2.Text {
		t.Fatalf("same group/day gazette changed across dedup keys:\n%q\n%q", pageA.Text, pageA2.Text)
	}
	if !strings.Contains(pageA.Text, "长明街｜1店") || strings.Contains(pageA.Text, "长明街｜2店") {
		t.Fatalf("group A gazette progress leaked: %q", pageA.Text)
	}
	if !strings.Contains(pageB.Text, "长明街｜2店") || strings.Contains(pageB.Text, "长明街｜1店") {
		t.Fatalf("group B gazette progress wrong: %q", pageB.Text)
	}
	if strings.Contains(otherBot.Text, "长明街｜") {
		t.Fatalf("other bot saw group A progress: %q", otherBot.Text)
	}
	if pageA.Text == pageB.Text {
		t.Fatal("different groups received identical gazette")
	}
	for _, secret := range []string{bot, "group-a", "viewer-a", "gazette-a"} {
		if strings.Contains(pageA.Text, secret) {
			t.Fatalf("gazette leaked raw identity %q: %q", secret, pageA.Text)
		}
	}

	var afterA, afterB []byte
	if ok, err := db.GetKV(ctx, keyA, &afterA); err != nil || !ok || string(afterA) != string(beforeA) {
		t.Fatalf("gazette wrote group A street archive: ok=%v err=%v changed=%v", ok, err, string(afterA) != string(beforeA))
	}
	if ok, err := db.GetKV(ctx, keyB, &afterB); err != nil || !ok || string(afterB) != string(beforeB) {
		t.Fatalf("gazette wrote group B street archive: ok=%v err=%v changed=%v", ok, err, string(afterB) != string(beforeB))
	}
	for _, chat := range []string{"group-a", "group-b"} {
		var raw []byte
		if ok, err := db.GetKV(ctx, arcadeStateKey("gazette", bot, chat), &raw); err != nil || ok {
			t.Fatalf("gazette stored own archive for %s: ok=%v err=%v", chat, ok, err)
		}
	}
}

func TestGazetteDisabledModulesFilteredWithoutWrites(t *testing.T) {
	ctx := context.Background()
	db, _ := arcadeTestStore(t)
	defer db.Close()
	now := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	const bot, chat = "bot-disabled", "group-disabled"

	seeds := []struct{ user, key, text string }{
		{"u-street", "seed-street", "#造街 书店"},
		{"u-roam", "seed-roam", "#猫旅 出发"},
		{"u-stage", "seed-stage", "#剧场 开拍"},
		{"u-meet", "seed-meet", "#凑局 发起 桌游"},
		{"u-train", "seed-train", "#末班车 发车"},
		{"u-pantry", "seed-pantry", "#冰箱 番茄 鸡蛋"},
	}
	for _, seed := range seeds {
		res := gazetteHandle(t, db, nil, bot, chat, seed.user, seed.key, seed.text, now)
		if res.Text == "" || strings.Contains(res.Text, "没认出") || strings.Contains(res.Text, "暂未开放") {
			t.Fatalf("seed command %q failed: %q", seed.text, res.Text)
		}
	}

	moduleIDs := []string{"street", "roam", "stage", "meet", "train", "pantry"}
	before := make(map[string][]byte, len(moduleIDs))
	for _, id := range moduleIDs {
		var raw []byte
		ok, err := db.GetKV(ctx, arcadeStateKey(id, bot, chat), &raw)
		if err != nil {
			t.Fatalf("snapshot %s: %v", id, err)
		}
		if ok {
			before[id] = raw
		}
	}

	disabled := []string{"train", " STREET ", "meet"}
	page := gazetteHandle(t, db, disabled, bot, chat, "reader", "news-disabled", "#街报", now)
	if len(page.Text) > arcadeMaxOutputBytes || !utf8.ValidString(page.Text) {
		t.Fatalf("gazette over limit or invalid: bytes=%d", len(page.Text))
	}
	for _, hidden := range []string{"#末班车", "末班车第", "#造街", "#街景", "长明街", "#凑局", "桌游局"} {
		if strings.Contains(page.Text, hidden) {
			t.Fatalf("disabled content %q leaked into gazette: %q", hidden, page.Text)
		}
	}
	for _, want := range []string{"猫旅：", "午夜制片厂：", "今日可玩：", "下一步："} {
		if !strings.Contains(page.Text, want) {
			t.Fatalf("enabled gazette content missing %q: %q", want, page.Text)
		}
	}

	after := make(map[string][]byte, len(moduleIDs))
	for _, id := range moduleIDs {
		var raw []byte
		ok, err := db.GetKV(ctx, arcadeStateKey(id, bot, chat), &raw)
		if err != nil {
			t.Fatalf("snapshot after %s: %v", id, err)
		}
		if ok {
			after[id] = raw
		}
		if string(after[id]) != string(before[id]) {
			t.Fatalf("gazette modified %s archive", id)
		}
	}
	var gazetteRaw []byte
	if ok, err := db.GetKV(ctx, arcadeStateKey("gazette", bot, chat), &gazetteRaw); err != nil || ok {
		t.Fatalf("gazette wrote own archive: ok=%v err=%v", ok, err)
	}

	offPage := gazetteHandle(t, db, []string{"gazette"}, bot, chat, "reader", "news-off", "#街报", now)
	if !strings.Contains(offPage.Text, "街报暂未开放") || !strings.Contains(offPage.Text, "下一步") ||
		strings.Contains(offPage.Text, "短讯") {
		t.Fatalf("gazette-disabled reply wrong: %q", offPage.Text)
	}
	allPage := gazetteHandle(t, db, []string{"all"}, bot, chat, "reader", "news-all", "#街报", now)
	if !strings.Contains(allPage.Text, "暂未开放") && !strings.Contains(allPage.Text, "暂停开放") {
		t.Fatalf("all-disabled gazette reply wrong: %q", allPage.Text)
	}
	if strings.Contains(allPage.Text, "短讯") || strings.Contains(allPage.Text, "今日可玩") {
		t.Fatalf("all-disabled gazette rendered content: %q", allPage.Text)
	}

	filtered := []string{"gazette", "train", "pantry"}
	menu := gazetteHandle(t, db, filtered, bot, chat, "reader", "menu-filtered", "#游乐场", now)
	for _, hidden := range []string{"#街报", "#末班车", "#冰箱"} {
		if strings.Contains(menu.Text, hidden) {
			t.Fatalf("disabled %q still in menu: %q", hidden, menu.Text)
		}
	}
	for _, want := range []string{"#猫旅", "#造街", "#剧场", "#灯阵"} {
		if !strings.Contains(menu.Text, want) {
			t.Fatalf("enabled %q missing from filtered menu: %q", want, menu.Text)
		}
	}
	help := gazetteHandle(t, db, filtered, bot, chat, "reader", "help-filtered", "#游戏帮助", now)
	for _, hidden := range []string{"街报｜", "末班车｜", "冰箱｜"} {
		if strings.Contains(help.Text, hidden) {
			t.Fatalf("disabled %q still in help overview: %q", hidden, help.Text)
		}
	}
	if !strings.Contains(help.Text, "#猫旅 / #旅册｜") {
		t.Fatalf("enabled roam missing from filtered help: %q", help.Text)
	}
	menuAll := gazetteHandle(t, db, []string{"all"}, bot, chat, "reader", "menu-all", "#游乐场", now)
	if !strings.Contains(menuAll.Text, "暂停开放") || strings.Contains(menuAll.Text, "#街报") {
		t.Fatalf("all-disabled menu wrong: %q", menuAll.Text)
	}
}
