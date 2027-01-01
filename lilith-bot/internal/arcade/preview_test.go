package arcade

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"lilith-bot/internal/store"
)

func previewTestNow() time.Time {
	return time.Date(2026, 5, 6, 14, 30, 0, 0, arcadeShanghai())
}

func previewTestStore(t *testing.T) *store.Store {
	t.Helper()
	db, err := store.Open(t.TempDir()+"/preview.db", "preview-test-bot", store.OpenOptions{})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func previewTestReadKV(t *testing.T, db *store.Store, key string) ([]byte, bool) {
	t.Helper()
	var raw []byte
	ok, err := db.GetKV(context.Background(), key, &raw)
	if err != nil {
		t.Fatalf("get kv %q: %v", key, err)
	}
	return append([]byte(nil), raw...), ok
}

func previewTestSeed(t *testing.T, db *store.Store, bot, chat, modID string, state any) (string, []byte, bool) {
	t.Helper()
	stateRaw, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	key := arcadeStateKey(modID, bot, chat)
	env := arcadeEnvelope{
		Version: arcadeEnvelopeVersion,
		State:   stateRaw,
		Receipts: []arcadeReceipt{
			{Key: arcadeReceiptID("preview-existing-receipt"), Text: "已有回执"},
		},
	}
	if err := arcadeSaveEnvelope(context.Background(), db, key, env); err != nil {
		t.Fatalf("save seed envelope: %v", err)
	}
	raw, ok := previewTestReadKV(t, db, key)
	return key, raw, ok
}

func previewTestUnchanged(t *testing.T, db *store.Store, key string, before []byte, beforeOK bool) {
	t.Helper()
	after, afterOK := previewTestReadKV(t, db, key)
	if beforeOK != afterOK || !bytes.Equal(before, after) {
		t.Fatalf("kv %q changed: before(ok=%v,len=%d) after(ok=%v,len=%d)", key, beforeOK, len(before), afterOK, len(after))
	}
}

func previewTestCheck(t *testing.T, res Result, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("preview error: %v", err)
	}
	if res.State != nil {
		t.Fatalf("preview returned state: %#v", res.State)
	}
	if res.Text == "" || len(res.Text) >= 1600 {
		t.Fatalf("preview text bytes=%d: %q", len(res.Text), res.Text)
	}
	if len(res.PNG) > arcadeMaxPNGSize {
		t.Fatalf("preview png bytes=%d", len(res.PNG))
	}
}

func TestPreviewRejectsWritesAndKeepsKVUntouched(t *testing.T) {
	ctx := context.Background()
	db := previewTestStore(t)
	now := previewTestNow()
	trainKey, trainBefore, trainOK := previewTestSeed(t, db, "bot-a", "chat-a", "train", trainState{
		Version: trainStateVersion,
		Profile: trainProfile{Runs: 7, Best: 137, Clears: 2, SeenTickets: 5},
	})
	roamKey, roamBefore, roamOK := previewTestSeed(t, db, "bot-a", "chat-a", "roam", roamState{
		Version: roamVersion, Active: true, Owner: roamActor("甲"), Start: now.Unix(),
		Route: 0, Pack: 0, Dest: 0,
	})
	writes := []string{
		"#深潜 开始", "#深潜 下潜", "#破译 0123", "#破译 提示", "#破译 再来",
		"#钓鱼 浅滩", "#擂台 发起", "#擂台 1", "#碰运气 开始", "#碰运气 再掷",
		"#灯阵 11", "#灯阵 提示", "#凑局 发起 桌游", "#凑局 选 1", "#凑局 敲定",
		"#猫旅 出发 沿河 纸伞", "#猫旅 接回", "#造街 书店", "#造街 退店",
		"#剧场 开拍", "#剧场 1", "#末班车 发车", "#末班车 每日", "#末班车 1",
		"#末班车 下车", "#末班车 确认", "#街报 参数", "#街景 参数", "#鱼缸 参数", "#片单 7",
	}
	for _, query := range writes {
		res, err := Preview(ctx, db, nil, "bot-a", "chat-a", "secret-user", query, now)
		previewTestCheck(t, res, err)
		if !strings.Contains(res.Text, "只读") {
			t.Fatalf("write query %q was not rejected: %q", query, res.Text)
		}
	}
	res, err := Preview(ctx, db, nil, "bot-a", "chat-a", "secret-user", "/游乐场", now)
	previewTestCheck(t, res, err)
	if !strings.Contains(res.Text, "只接受 #") {
		t.Fatalf("slash query not rejected: %q", res.Text)
	}
	previewTestUnchanged(t, db, trainKey, trainBefore, trainOK)
	previewTestUnchanged(t, db, roamKey, roamBefore, roamOK)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := Preview(canceled, db, nil, "bot-a", "chat-a", "u", "#游乐场", now); err != context.Canceled {
		t.Fatalf("canceled preview err=%v", err)
	}
}

func TestPreviewNilStoreAndDisabledModules(t *testing.T) {
	ctx := context.Background()
	now := previewTestNow()
	for _, query := range []string{
		"#游乐场", "#游戏帮助 末班车", "#街报", "#末班车 状态", "#末班车 试跑 123",
		"#星图 随机", "#街景", "#冰箱 番茄 鸡蛋", "#猫旅 查看", "#鱼缸",
		"#剧场", "#破译",
	} {
		res, err := Preview(ctx, nil, nil, "bot-a", "chat-a", "u1", query, now)
		previewTestCheck(t, res, err)
		isolated := strings.Contains(res.Text, "排练室") &&
			(strings.Contains(res.Text, "未连接真实存档") || strings.Contains(res.Text, "不读取"))
		if !isolated {
			t.Fatalf("nil-store rehearsal marker missing for %q: %q", query, res.Text)
		}
		if strings.Contains(query, "星图") || query == "#街景" {
			if len(res.PNG) == 0 {
				t.Fatalf("image query %q returned no PNG", query)
			}
		}
	}
	res, err := Preview(ctx, nil, []string{"train"}, "bot-a", "chat-a", "u1", "#末班车 试跑 123", now)
	previewTestCheck(t, res, err)
	if !strings.Contains(res.Text, "末班车暂未开放") {
		t.Fatalf("disabled trial not blocked: %q", res.Text)
	}
	menu, err := Preview(ctx, nil, []string{"train"}, "bot-a", "chat-a", "u1", "#游乐场", now)
	previewTestCheck(t, menu, err)
	if strings.Contains(menu.Text, "#末班车") || !strings.Contains(menu.Text, "#冰箱") {
		t.Fatalf("disabled menu filtering wrong: %q", menu.Text)
	}
	all, err := Preview(ctx, nil, []string{"all"}, "bot-a", "chat-a", "u1", "#游乐场", now)
	previewTestCheck(t, all, err)
	if !strings.Contains(all.Text, "暂停开放") {
		t.Fatalf("all-disabled menu = %q", all.Text)
	}
	db := previewTestStore(t)
	vaultKey, vaultRaw, vaultOK := previewTestSeed(t, db, "bot-a", "chat-a", "vault", map[string]any{
		"secret": "9753", "answer": "9753",
	})
	rule, err := Preview(ctx, db, nil, "bot-a", "chat-a", "u1", "#破译 规则", now)
	previewTestCheck(t, rule, err)
	if strings.Contains(rule.Text, "9753") {
		t.Fatalf("vault answer leaked: %q", rule.Text)
	}
	previewTestUnchanged(t, db, vaultKey, vaultRaw, vaultOK)
}

func TestPreviewStateQueriesAreReadOnly(t *testing.T) {
	ctx := context.Background()
	db := previewTestStore(t)
	now := previewTestNow()
	trainKey, trainRaw, trainOK := previewTestSeed(t, db, "bot-a", "chat-a", "train", trainState{
		Version: trainStateVersion,
		Profile: trainProfile{Runs: 7, Best: 137, Clears: 2, SeenTickets: 5},
	})
	roamKey, roamRaw, roamOK := previewTestSeed(t, db, "bot-a", "chat-a", "roam", roamState{
		Version: roamVersion, Active: true, Owner: roamActor("甲"),
		Start: now.Add(-2 * time.Minute).Unix(), Route: 0, Pack: 0, Dest: 0,
	})
	status, err := Preview(ctx, db, nil, "bot-a", "chat-a", "u1", "#末班车 状态", now)
	previewTestCheck(t, status, err)
	if !strings.Contains(status.Text, "历史最佳137件") {
		t.Fatalf("train status missed live data: %q", status.Text)
	}
	trip, err := Preview(ctx, db, nil, "bot-a", "chat-a", "u2", "#猫旅 查看", now)
	previewTestCheck(t, trip, err)
	if !strings.Contains(trip.Text, "云鲸观测站") || !strings.Contains(trip.Text, "已行2分") {
		t.Fatalf("roam view missed live data: %q", trip.Text)
	}
	for _, query := range []string{
		"#末班车 票夹", "#末班车 图鉴", "#末班车 帮助", "#旅册 翻收藏",
		"#鱼缸", "#鱼谱", "#片单", "#造街 状态", "#深潜 状态", "#擂台 状态",
		"#碰运气 状态", "#灯阵", "#碰运气 榜", "#凑局 统计",
	} {
		res, err := Preview(ctx, db, nil, "bot-a", "chat-a", "u1", query, now)
		previewTestCheck(t, res, err)
	}
	previewTestUnchanged(t, db, trainKey, trainRaw, trainOK)
	previewTestUnchanged(t, db, roamKey, roamRaw, roamOK)
}

func TestPreviewStageAndVaultBareQueriesStayReadOnly(t *testing.T) {
	ctx := context.Background()
	db := previewTestStore(t)
	now := previewTestNow()

	freshStageKey := arcadeStateKey("stage", "bot-a", "chat-a")
	freshVaultKey := arcadeStateKey("vault", "bot-a", "chat-a")
	for _, query := range []string{"#剧场", "#破译"} {
		res, err := Preview(ctx, db, nil, "bot-a", "chat-a", "u1", query, now)
		previewTestCheck(t, res, err)
		if strings.Contains(res.Text, "内部引导：") {
			t.Fatalf("user-visible preview got model guidance for %q: %q", query, res.Text)
		}
	}
	for _, key := range []string{freshStageKey, freshVaultKey} {
		if _, ok := previewTestReadKV(t, db, key); ok {
			t.Fatalf("bare query wrote state to %q", key)
		}
	}

	stageKey, stageBefore, stageOK := previewTestSeed(t, db, "bot-a", "chat-a", "stage", map[string]any{
		"v":      1,
		"a":      map[string]any{"p": 0, "a": 0, "d": now.Add(10 * time.Minute).Unix()},
		"answer": "绝密结局",
	})
	stage, err := Preview(ctx, db, nil, "bot-a", "chat-a", "u1", "#剧场", now)
	previewTestCheck(t, stage, err)
	if !strings.Contains(stage.Text, "怀表") || !strings.Contains(stage.Text, "1. ") ||
		strings.Contains(stage.Text, "结局") || strings.Contains(stage.Text, "绝密结局") {
		t.Fatalf("stage bare query leaked ending or missed current scene: %q", stage.Text)
	}
	previewTestUnchanged(t, db, stageKey, stageBefore, stageOK)

	vaultKey, vaultBefore, vaultOK := previewTestSeed(t, db, "bot-a", "chat-a", "vault", vaultState{
		Date: "2026-05-06", Mode: vaultDailyMode, Secret: "9753", Guesses: []string{"0124"},
	})
	vault, err := Preview(ctx, db, nil, "bot-a", "chat-a", "u1", "#破译", now)
	previewTestCheck(t, vault, err)
	if !strings.Contains(vault.Text, "当前还剩") || !strings.Contains(vault.Text, "种候选") ||
		strings.Contains(vault.Text, "9753") || strings.Contains(vault.Text, "0124") {
		t.Fatalf("vault bare query leaked secret or guess: %q", vault.Text)
	}
	previewTestUnchanged(t, db, vaultKey, vaultBefore, vaultOK)
}

func TestPreviewTrainTrialIsolationAndReproducibility(t *testing.T) {
	ctx := context.Background()
	db := previewTestStore(t)
	now := previewTestNow()
	key, before, beforeOK := previewTestSeed(t, db, "bot-a", "chat-a", "train", trainState{
		Version: trainStateVersion,
		Profile: trainProfile{Runs: 9, Best: 137, Clears: 4, SeenTickets: 7},
	})
	query := "#末班车 试跑 123123"
	first, err := Preview(ctx, db, nil, "bot-a", "chat-a", "real-user-a", query, now)
	previewTestCheck(t, first, err)
	if !strings.Contains(first.Text, "排练室·末班车试跑") ||
		!strings.Contains(first.Text, "顺序 123123") ||
		!strings.Contains(first.Text, "不改动实局") {
		t.Fatalf("trial label missing: %q", first.Text)
	}
	second, err := Preview(ctx, db, nil, "bot-b", "chat-b", "real-user-b", query, now)
	previewTestCheck(t, second, err)
	if first.Text != second.Text || !bytes.Equal(first.PNG, second.PNG) {
		t.Fatalf("trial depends on real player or store: first=%q second=%q", first.Text, second.Text)
	}
	status, err := Preview(ctx, db, nil, "bot-a", "chat-a", "real-user-a", "#末班车 状态", now)
	previewTestCheck(t, status, err)
	if !strings.Contains(status.Text, "历史最佳137件") {
		t.Fatalf("live train state changed by trial: %q", status.Text)
	}
	defaulted, err := Preview(ctx, db, nil, "bot-a", "chat-a", "u", "#末班车 试跑", now)
	previewTestCheck(t, defaulted, err)
	if !strings.Contains(defaulted.Text, "顺序 123") {
		t.Fatalf("default trial sequence missing: %q", defaulted.Text)
	}
	for _, bad := range []string{
		"#末班车 试跑 4", "#末班车 试跑 012", "#末班车 试跑 12345678912",
		"#末班车 试跑 1 2", "#末班车 试跑 <script>",
	} {
		res, err := Preview(ctx, db, nil, "bot-a", "chat-a", "secret-user", bad, now)
		previewTestCheck(t, res, err)
		if !strings.Contains(res.Text, "试跑只接受") || strings.Contains(res.Text, "script") ||
			strings.Contains(res.Text, "secret-user") {
			t.Fatalf("bad trial %q = %q", bad, res.Text)
		}
	}
	previewTestUnchanged(t, db, key, before, beforeOK)
}

func previewTestShareCode(text string) string {
	for i := 0; i < len(text); i++ {
		if text[i] != '@' {
			continue
		}
		end := i + 1 + skyShareCodeLen
		if end > len(text) {
			continue
		}
		candidate := text[i:end]
		if _, _, ok := skyDecodeShareCode(candidate); ok {
			return candidate
		}
	}
	return ""
}

func TestPreviewSkyKeyAndShareCode(t *testing.T) {
	ctx := context.Background()
	now := previewTestNow()
	cases := []struct{ query, key string }{
		{"#星图 随机", "qq-event-key-1"},
		{"#星图 夜雨 随机", "qq-event-key-2"},
		{"#星图 随机 雪夜", "qq-event-key-3"},
		{"#像素岛 随机", "qq-event-key-4"},
	}
	for _, tc := range cases {
		first, err := PreviewWithKey(ctx, nil, nil, "bot", "chat", "user", tc.key, tc.query, now)
		previewTestCheck(t, first, err)
		if len(first.PNG) == 0 {
			t.Fatalf("%q returned no image", tc.query)
		}
		code := previewTestShareCode(first.Text)
		if code == "" {
			t.Fatalf("%q missing share code: %q", tc.query, first.Text)
		}
		again, err := PreviewWithKey(ctx, nil, nil, "bot", "chat", "user", tc.key, tc.query, now)
		previewTestCheck(t, again, err)
		if again.Text != first.Text || !bytes.Equal(again.PNG, first.PNG) ||
			previewTestShareCode(again.Text) != code {
			t.Fatalf("same key not stable for %q", tc.query)
		}
		other, err := PreviewWithKey(ctx, nil, nil, "bot", "chat", "user", tc.key+"-other", tc.query, now)
		previewTestCheck(t, other, err)
		if previewTestShareCode(other.Text) == code || bytes.Equal(other.PNG, first.PNG) {
			t.Fatalf("different key repeated %q: %q", tc.query, other.Text)
		}
		command := strings.Fields(tc.query)[0]
		restored, err := Preview(ctx, nil, nil, "other-bot", "other-chat", "other-user", command+" "+code, now.Add(24*time.Hour))
		previewTestCheck(t, restored, err)
		if !bytes.Equal(restored.PNG, first.PNG) || previewTestShareCode(restored.Text) != code {
			t.Fatalf("share code %q did not restore %q", code, tc.query)
		}
	}
	emptyA, err := Preview(ctx, nil, nil, "bot", "chat", "user", "#星图 随机", now)
	previewTestCheck(t, emptyA, err)
	emptyB, err := Preview(ctx, nil, nil, "bot", "chat", "user", "#星图 随机", now)
	previewTestCheck(t, emptyB, err)
	codeA, codeB := previewTestShareCode(emptyA.Text), previewTestShareCode(emptyB.Text)
	if codeA == "" || codeB == "" || codeA == codeB || bytes.Equal(emptyA.PNG, emptyB.PNG) {
		t.Fatalf("empty key did not create fresh random worlds: %q / %q", emptyA.Text, emptyB.Text)
	}
	phraseA, err := Preview(ctx, nil, nil, "bot", "chat", "user", "#星图 夜雨 春日", now)
	previewTestCheck(t, phraseA, err)
	phraseB, err := Preview(ctx, nil, nil, "bot", "chat", "user", "#星图 夜雨 春日", now)
	previewTestCheck(t, phraseB, err)
	if !bytes.Equal(phraseA.PNG, phraseB.PNG) || previewTestShareCode(phraseA.Text) != "" {
		t.Fatalf("explicit phrase not reproducible: %q / %q", phraseA.Text, phraseB.Text)
	}
	badCode, err := PreviewWithKey(ctx, nil, nil, "bot", "chat", "user", "event", "#星图 @BAD", now)
	previewTestCheck(t, badCode, err)
	if len(badCode.PNG) != 0 || !strings.Contains(badCode.Text, "世界码无效") {
		t.Fatalf("bad share code accepted: %q png=%d", badCode.Text, len(badCode.PNG))
	}
}

func TestPreviewRegistryHelpAndSingleScreenMenu(t *testing.T) {
	skyMod, ok := arcadeFindModule("sky")
	if !ok || skyMod.Category != "创作" {
		t.Fatalf("sky module = %+v found=%v", skyMod, ok)
	}
	skyHelp := arcadeHelpDetail(skyMod)
	for _, want := range []string{"随机", "夜雨/雪夜/金昏", "配方1~6", "@世界码"} {
		if !strings.Contains(skyHelp, want) {
			t.Fatalf("sky help missing %q: %q", want, skyHelp)
		}
	}
	trainMod, _ := arcadeFindModule("train")
	trainHelp := arcadeHelpDetail(trainMod)
	for _, want := range []string{"试跑", "最多10位", "只读模拟"} {
		if !strings.Contains(trainHelp, want) {
			t.Fatalf("train help missing %q: %q", want, trainHelp)
		}
	}
	pantryMod, _ := arcadeFindModule("pantry")
	pantryHelp := arcadeHelpDetail(pantryMod)
	for _, want := range []string{"1-240分钟", "换一个", "1-24", "不辣|清淡|少油|素食|高蛋白|快手"} {
		if !strings.Contains(pantryHelp, want) {
			t.Fatalf("pantry help missing %q: %q", want, pantryHelp)
		}
	}
	menu := arcadeMenuText(arcadeModules)
	if utf8.RuneCountInString(menu) > 520 || len(menu) >= 1600 {
		t.Fatalf("menu is not single-screen: bytes=%d runes=%d", len(menu), utf8.RuneCountInString(menu))
	}
	createAt := strings.Index(menu, "创作")
	skyAt := strings.Index(menu, "#星图")
	gameAt := strings.Index(menu, "游戏")
	if createAt < 0 || skyAt <= createAt || gameAt <= skyAt {
		t.Fatalf("sky category ordering wrong: %q", menu)
	}
}
