package arcade

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"lilith-bot/internal/store"
)

func arcadeTestStore(t *testing.T) (*store.Store, string) {
	t.Helper()
	path := t.TempDir() + "/state.db"
	db, err := store.Open(path, "test-bot", store.OpenOptions{})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return db, path
}

func arcadeTestState(t *testing.T, raw []byte) (int, bool) {
	t.Helper()
	var value struct {
		N int `json:"n"`
	}
	if len(raw) == 0 {
		return 0, false
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("decode state %q: %v", string(raw), err)
	}
	return value.N, true
}

func TestSeedStableAndUnambiguous(t *testing.T) {
	if seed("a", "bc") != seed("a", "bc") {
		t.Fatal("seed must be deterministic")
	}
	if seed("a", "bc") == seed("ab", "c") || seed("abc") == seed("a", "bc") {
		t.Fatal("part boundaries must be encoded")
	}
	if seed() != seed() {
		t.Fatal("empty seed must be stable")
	}
	got := seed("arcade", "灯阵", "2026-01-01")
	if got == 0 {
		t.Fatal("seed unexpectedly returned zero")
	}
	first := got
	for i := 0; i < 100; i++ {
		if seed("arcade", "灯阵", "2026-01-01") != first {
			t.Fatal("seed changed between calls")
		}
	}
}

func TestAliasStableAnonymousChinese(t *testing.T) {
	users := []string{"", "qq-openid-1234567890", "another-user", "u1"}
	for _, user := range users {
		got := alias(user)
		if got == "" || got != alias(user) {
			t.Fatalf("alias(%q) is unstable or empty: %q", user, got)
		}
		if user != "" && strings.Contains(got, user) {
			t.Fatalf("alias leaked raw user %q: %q", user, got)
		}
		for _, r := range got {
			if !unicode.Is(unicode.Han, r) {
				t.Fatalf("alias is not Chinese: %q", got)
			}
		}
	}
	if alias("qq-openid-1234567890") == alias("another-user") {
		t.Fatal("different users should normally receive different aliases")
	}
}

func TestArcadeParse(t *testing.T) {
	cases := []struct {
		in      string
		command string
		args    string
		ok      bool
	}{
		{"#深潜 下潜 3 ", "深潜", "下潜 3", true},
		{"/破译  0123  提示 ", "破译", "0123  提示", true},
		{" #灯阵\n 3 4 ", "灯阵", "3 4", true},
		{"# 深潜", "", "", false},
		{"深潜", "", "", false},
		{"##深潜", "#深潜", "", true},
	}
	for _, tc := range cases {
		command, args, ok := arcadeParse(tc.in)
		if command != tc.command || args != tc.args || ok != tc.ok {
			t.Fatalf("parse(%q) = (%q,%q,%v), want (%q,%q,%v)",
				tc.in, command, args, ok, tc.command, tc.args, tc.ok)
		}
	}
}

func TestExecuteReplayStateAndRestart(t *testing.T) {
	ctx := context.Background()
	db, path := arcadeTestStore(t)
	defer db.Close()

	var calls atomic.Int32
	mod := arcadeModule{
		ID:       "fake",
		Commands: []string{"测试"},
		Run: func(in Input) Result {
			n, _ := arcadeTestState(t, in.State)
			n++
			calls.Add(1)
			return Result{
				Text:  fmt.Sprintf("第%d次\n下一步：继续发送 #测试。", n),
				PNG:   []byte{0x89, 'P', 'N', 'G', 1, 2, 3, 4},
				State: map[string]int{"n": n},
			}
		},
	}
	base := Input{
		Command: "测试", Bot: "bot-a", Chat: "chat-a", User: "secret-user-1234",
		Key: "msg-1", Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}

	first, err := arcadeExecuteModule(ctx, db, mod, base)
	if err != nil {
		t.Fatalf("first execute: %v", err)
	}
	if !strings.Contains(first.Text, "第1次") || len(first.PNG) == 0 {
		t.Fatalf("unexpected first result: %+v", first)
	}
	again, err := arcadeExecuteModule(ctx, db, mod, base)
	if err != nil {
		t.Fatalf("replay execute: %v", err)
	}
	if again.Text != first.Text || again.PNG != nil || again.State != nil {
		t.Fatalf("replay should return text only: %+v", again)
	}
	if calls.Load() != 1 {
		t.Fatalf("duplicate key mutated module: calls=%d", calls.Load())
	}

	key := arcadeStateKey(mod.ID, base.Bot, base.Chat)
	var raw []byte
	ok, err := db.GetKV(ctx, key, &raw)
	if err != nil || !ok {
		t.Fatalf("load raw envelope: ok=%v err=%v", ok, err)
	}
	if strings.Contains(string(raw), string(first.PNG)) || strings.Contains(string(raw), base.User) {
		t.Fatalf("envelope stored PNG or raw user id: %s", string(raw))
	}

	if err := db.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}
	db, err = store.Open(path, "test-bot", store.OpenOptions{})
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	restarted, err := arcadeExecuteModule(ctx, db, mod, base)
	if err != nil {
		t.Fatalf("replay after restart: %v", err)
	}
	if restarted.Text != first.Text || calls.Load() != 1 {
		t.Fatalf("restart replay changed result: %+v calls=%d", restarted, calls.Load())
	}

	second, err := arcadeExecuteModule(ctx, db, mod, Input{
		Command: "测试", Bot: "bot-a", Chat: "chat-a", User: base.User, Key: "msg-2",
	})
	if err != nil {
		t.Fatalf("second execute: %v", err)
	}
	if !strings.Contains(second.Text, "第2次") || calls.Load() != 2 {
		t.Fatalf("state did not advance: %+v calls=%d", second, calls.Load())
	}
}

func TestExecuteNilStateKeepsPrevious(t *testing.T) {
	ctx := context.Background()
	db, _ := arcadeTestStore(t)
	defer db.Close()

	var seen []int
	mod := arcadeModule{
		ID: "keep",
		Run: func(in Input) Result {
			n, ok := arcadeTestState(t, in.State)
			if !ok {
				n = 0
			}
			seen = append(seen, n)
			if n == 0 {
				return Result{Text: "初始化\n下一步：继续。", State: map[string]int{"n": 7}}
			}
			return Result{Text: "保持不变\n下一步：继续。"}
		},
	}
	in := Input{Bot: "b", Chat: "c", Key: "k1"}
	if _, err := arcadeExecuteModule(ctx, db, mod, in); err != nil {
		t.Fatalf("init: %v", err)
	}
	in.Key = "k2"
	if _, err := arcadeExecuteModule(ctx, db, mod, in); err != nil {
		t.Fatalf("keep: %v", err)
	}
	in.Key = "k3"
	if _, err := arcadeExecuteModule(ctx, db, mod, in); err != nil {
		t.Fatalf("read kept: %v", err)
	}
	if len(seen) != 3 || seen[0] != 0 || seen[1] != 7 || seen[2] != 7 {
		t.Fatalf("nil state did not preserve previous state: %v", seen)
	}
}

func TestExecuteBadStateAndLimits(t *testing.T) {
	ctx := context.Background()
	db, _ := arcadeTestStore(t)
	defer db.Close()

	mod := arcadeModule{
		ID: "limits",
		Run: func(in Input) Result {
			if len(in.State) > 0 {
				return Result{Text: "收到旧状态\n下一步：继续。"}
			}
			switch in.Args {
			case "badjson":
				return Result{Text: "坏状态\n下一步：继续。", State: json.RawMessage("{bad")}
			case "huge":
				return Result{Text: "大状态\n下一步：继续。", State: map[string]string{"x": strings.Repeat("a", arcadeMaxStateBytes)}}
			case "long":
				return Result{Text: strings.Repeat("长", arcadeMaxOutputBytes), State: map[string]int{"n": 9}}
			case "png":
				return Result{Text: "图\n下一步：继续。", PNG: make([]byte, arcadeMaxPNGSize+1), State: map[string]int{"n": 9}}
			case "panic":
				panic("boom")
			default:
				return Result{Text: "正常\n下一步：继续。"}
			}
		},
	}
	key := arcadeStateKey(mod.ID, "b", "c")
	if err := db.SetKV(ctx, key, []byte(`{"v":1,"s":`)); err != nil {
		t.Fatalf("seed corrupt envelope: %v", err)
	}
	base := Input{Bot: "b", Chat: "c", Key: "corrupt"}
	res, err := arcadeExecuteModule(ctx, db, mod, base)
	if err != nil || !strings.Contains(res.Text, "收到旧状态") {
		// Corrupt JSON is reset; the module starts clean.
		if err != nil || !strings.Contains(res.Text, "正常") {
			t.Fatalf("bad envelope was not reset: %+v err=%v", res, err)
		}
	}

	for _, tc := range []struct {
		args string
		want string
	}{
		{"badjson", "无法保存"},
		{"huge", "超过上限"},
		{"long", "超过长度"},
		{"png", "超过大小"},
		{"panic", "卡住"},
	} {
		res, err := arcadeExecuteModule(ctx, db, mod, Input{
			Command: "limits", Args: tc.args, Bot: "b", Chat: "c", Key: "key-" + tc.args,
		})
		if err != nil {
			t.Fatalf("%s returned error: %v", tc.args, err)
		}
		if !strings.Contains(res.Text, tc.want) || !strings.Contains(res.Text, "下一步") {
			t.Fatalf("%s result = %q, want %q and next step", tc.args, res.Text, tc.want)
		}
	}
}

func TestExecuteConcurrentSameKeyAndSerializedChat(t *testing.T) {
	ctx := context.Background()
	db, _ := arcadeTestStore(t)
	defer db.Close()

	var calls atomic.Int32
	mod := arcadeModule{
		ID: "concurrent",
		Run: func(in Input) Result {
			n, _ := arcadeTestState(t, in.State)
			if len(in.State) == 0 {
				n = 0
			}
			time.Sleep(time.Millisecond)
			n++
			calls.Add(1)
			return Result{
				Text:  fmt.Sprintf("第%d次\n下一步：继续。", n),
				State: map[string]int{"n": n},
			}
		},
	}

	const duplicateWorkers = 16
	results := make([]string, duplicateWorkers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < duplicateWorkers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			res, err := arcadeExecuteModule(ctx, db, mod, Input{Bot: "b", Chat: "same", Key: "dup"})
			if err != nil {
				t.Errorf("duplicate worker: %v", err)
				return
			}
			results[i] = res.Text
		}(i)
	}
	close(start)
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("same key executed %d times", calls.Load())
	}
	for i := 1; i < len(results); i++ {
		if results[i] != results[0] {
			t.Fatalf("duplicate replies differ: %q vs %q", results[0], results[i])
		}
	}

	const uniqueWorkers = 12
	calls.Store(0)
	start = make(chan struct{})
	for i := 0; i < uniqueWorkers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			key := fmt.Sprintf("unique-%d", i)
			if _, err := arcadeExecuteModule(ctx, db, mod, Input{Bot: "b", Chat: "same", Key: key}); err != nil {
				t.Errorf("unique worker: %v", err)
			}
		}(i)
	}
	close(start)
	wg.Wait()
	if calls.Load() != uniqueWorkers {
		t.Fatalf("unique calls = %d, want %d", calls.Load(), uniqueWorkers)
	}
	var raw []byte
	ok, err := db.GetKV(ctx, arcadeStateKey(mod.ID, "b", "same"), &raw)
	if err != nil || !ok {
		t.Fatalf("load final envelope: ok=%v err=%v", ok, err)
	}
	var env arcadeEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	if n, _ := arcadeTestState(t, env.State); n != uniqueWorkers+1 {
		t.Fatalf("lost update: final n=%d, want %d", n, uniqueWorkers+1)
	}
}

func TestExecuteRenderGate(t *testing.T) {
	ctx := context.Background()
	db, _ := arcadeTestStore(t)
	defer db.Close()

	var active, peak atomic.Int32
	mod := arcadeModule{
		ID:          "render",
		RenderBound: true,
		Run: func(in Input) Result {
			n := active.Add(1)
			for {
				old := peak.Load()
				if n <= old || peak.CompareAndSwap(old, n) {
					break
				}
			}
			time.Sleep(15 * time.Millisecond)
			active.Add(-1)
			return Result{Text: "完成\n下一步：继续。"}
		},
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if _, err := arcadeExecuteModule(ctx, db, mod, Input{
				Bot: "b", Chat: fmt.Sprintf("chat-%d", i), Key: fmt.Sprintf("k-%d", i),
			}); err != nil {
				t.Errorf("render worker: %v", err)
			}
		}(i)
	}
	wg.Wait()
	if peak.Load() > arcadeRenderSlots {
		t.Fatalf("render concurrency = %d, limit %d", peak.Load(), arcadeRenderSlots)
	}
}

func TestExecuteOutOfOrderReplayAndShanghaiNow(t *testing.T) {
	ctx := context.Background()
	db, _ := arcadeTestStore(t)
	defer db.Close()

	var sawOffset int
	var sawZone string
	var calls atomic.Int32
	mod := arcadeModule{
		ID: "clock",
		Run: func(in Input) Result {
			calls.Add(1)
			_, sawOffset = in.Now.Zone()
			sawZone = in.Now.Location().String()
			return Result{Text: fmt.Sprintf("第%d次\n下一步：继续。", calls.Load())}
		},
	}
	inputNow := time.Date(2026, 6, 7, 8, 9, 10, 0, time.UTC)
	first, err := arcadeExecuteModule(ctx, db, mod, Input{Bot: "b", Chat: "c", Key: "first", Now: inputNow})
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	if sawOffset != 8*60*60 || sawZone != "Asia/Shanghai" {
		t.Fatalf("now not in Shanghai: offset=%d zone=%q", sawOffset, sawZone)
	}
	for i := 0; i < 12; i++ {
		if _, err := arcadeExecuteModule(ctx, db, mod, Input{
			Bot: "b", Chat: "c", Key: fmt.Sprintf("later-%d", i), Now: inputNow.Add(time.Duration(i) * time.Minute),
		}); err != nil {
			t.Fatalf("later: %v", err)
		}
	}
	before := calls.Load()
	replay, err := arcadeExecuteModule(ctx, db, mod, Input{
		Bot: "b", Chat: "c", Key: "first", Now: inputNow.Add(-time.Hour),
	})
	if err != nil {
		t.Fatalf("out-of-order replay: %v", err)
	}
	if replay.Text != first.Text || calls.Load() != before {
		t.Fatalf("out-of-order replay changed result: %q want %q calls=%d/%d",
			replay.Text, first.Text, calls.Load(), before)
	}
}

func TestExecuteCancelledAndNilStore(t *testing.T) {
	db, _ := arcadeTestStore(t)
	defer db.Close()

	called := false
	mod := arcadeModule{
		ID: "ctx",
		Run: func(in Input) Result {
			called = true
			return Result{Text: "完成\n下一步：继续。"}
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := arcadeExecuteModule(ctx, db, mod, Input{Bot: "b", Chat: "c", Key: "k"}); err == nil {
		t.Fatal("cancelled context should return error")
	}
	if called {
		t.Fatal("cancelled context invoked module")
	}

	res, err := arcadeExecuteModule(context.Background(), nil, mod, Input{Bot: "b", Chat: "c", Key: "k"})
	if err != nil || !strings.Contains(res.Text, "下一步") {
		t.Fatalf("nil store response = %+v err=%v", res, err)
	}
}

func TestArcadeTrimReceiptsBounds(t *testing.T) {
	list := make([]arcadeReceipt, 0, arcadeMaxReceipts+10)
	for i := 0; i < arcadeMaxReceipts+10; i++ {
		list = append(list, arcadeReceipt{Key: uint64(i + 1), Text: strings.Repeat("字", 100)})
	}
	got := arcadeTrimReceipts(list)
	total := 0
	for _, r := range got {
		total += len(r.Text)
	}
	if len(got) > arcadeMaxReceipts || total > arcadeMaxReceiptBytes {
		t.Fatalf("receipts unbounded: len=%d bytes=%d", len(got), total)
	}
	if len(got) == 0 || got[len(got)-1].Key != uint64(arcadeMaxReceipts+10) {
		t.Fatalf("trim did not keep newest receipt: %+v", got)
	}
}

func TestMatchOnlyExplicitCompleteCommands(t *testing.T) {
	valid := []string{
		"#游乐场", "/游戏帮助", "#游戏帮助 灯阵", "#深潜", "/深潜 开始",
		"#破译 0123", "/钓鱼 浅滩", "#鱼缸", "/鱼谱", "#星图 夜航",
		"#像素岛", "#擂台 发起", "/碰运气 开始", "#灯阵 11",
		"#街报", "/街报", "#凑局 发起 桌游", "/猫旅 出发", "#旅册",
		"#造街 书店", "/街景", "#剧场 开拍", "#片单", "#冰箱 番茄 鸡蛋",
		"#末班车 发车",
	}
	for _, text := range valid {
		if !Match(text) {
			t.Fatalf("Match(%q) = false, want true", text)
		}
	}
	invalid := []string{
		"", "游乐场", "# 游乐场", "##游乐场", "#游乐场abc", "#深潜abc",
		"#灯阵岛", "#游戏帮", "#未知", "/", "#", "#破译0123",
		"#街报abc", "#凑局abc", "#猫旅abc", "#旅册abc", "#造街abc",
		"#街景abc", "#剧场abc", "#片单abc", "#冰箱abc", "#末班车abc",
	}
	for _, text := range invalid {
		if Match(text) {
			t.Fatalf("Match(%q) = true, want false", text)
		}
	}
}

func TestHandleMenuHelpAndDisabled(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)

	menu, err := Handle(ctx, nil, nil, "b", "c", "u", "k", "#游乐场", now)
	if err != nil || len(menu.Text) > arcadeMaxOutputBytes || utf8.RuneCountInString(menu.Text) > 520 {
		t.Fatalf("menu response too large or errored: bytes=%d runes=%d err=%v",
			len(menu.Text), utf8.RuneCountInString(menu.Text), err)
	}
	for _, want := range []string{
		"【游乐场】", "生活", "连载", "创作", "游戏",
		"#街报", "#凑局", "#猫旅", "#旅册", "#造街", "#街景", "#剧场", "#片单",
		"#冰箱", "#末班车", "#深潜", "#破译", "#钓鱼", "#鱼缸", "#鱼谱",
		"#星图", "#像素岛", "#擂台", "#碰运气", "#灯阵",
		"#街报", "#凑局 发起 桌游", "#猫旅 出发", "#造街 书店", "#剧场 开拍",
		"#冰箱 番茄 鸡蛋", "#末班车 发车", "#深潜 开始", "#破译 0123",
		"#钓鱼 浅滩", "#星图", "#擂台 发起", "#灯阵 11", "下一步：",
	} {
		if !strings.Contains(menu.Text, want) {
			t.Fatalf("menu missing aligned example %q: %q", want, menu.Text)
		}
	}

	partialMenu, err := Handle(ctx, nil, []string{"reef", " DIVE ", "unknown"}, "b", "c", "u", "k", "/游乐场", now)
	if err != nil {
		t.Fatalf("partial menu: %v", err)
	}
	if strings.Contains(partialMenu.Text, "钓鱼") || strings.Contains(partialMenu.Text, "深潜") {
		t.Fatalf("disabled modules still in menu: %q", partialMenu.Text)
	}
	if !strings.Contains(partialMenu.Text, "#灯阵 11") {
		t.Fatalf("enabled module missing from menu: %q", partialMenu.Text)
	}
	filteredMenu, err := Handle(ctx, nil, []string{"gazette", " STREET ", "train"}, "b", "c", "u", "k", "#游乐场", now)
	if err != nil {
		t.Fatalf("filtered menu: %v", err)
	}
	for _, hidden := range []string{"#街报", "#造街", "#街景", "#末班车"} {
		if strings.Contains(filteredMenu.Text, hidden) {
			t.Fatalf("disabled command %q still in menu: %q", hidden, filteredMenu.Text)
		}
	}
	if !strings.Contains(filteredMenu.Text, "#冰箱") || !strings.Contains(filteredMenu.Text, "#猫旅") {
		t.Fatalf("enabled new modules missing from filtered menu: %q", filteredMenu.Text)
	}

	help, err := Handle(ctx, nil, nil, "b", "c", "u", "k", "#游戏帮助", now)
	if err != nil || len(help.Text) > arcadeMaxOutputBytes {
		t.Fatalf("help overview missing lantern: %+v err=%v", help, err)
	}
	for _, want := range []string{
		"【游戏帮助】", "#街报｜", "#凑局｜", "#猫旅 / #旅册｜", "#造街 / #街景｜",
		"#剧场 / #片单｜", "#冰箱｜", "#末班车｜", "#灯阵｜", "下一步：",
	} {
		if !strings.Contains(help.Text, want) {
			t.Fatalf("help overview missing %q: %q", want, help.Text)
		}
	}
	detail, err := Handle(ctx, nil, nil, "b", "c", "u", "k", "#游戏帮助 lantern", now)
	if err != nil {
		t.Fatalf("help detail: %v", err)
	}
	for _, want := range []string{"【灯阵】", "指令：#灯阵 11", "示例：#灯阵 11", "下一步：发送 #灯阵 11"} {
		if !strings.Contains(detail.Text, want) {
			t.Fatalf("lantern help misaligned, missing %q: %q", want, detail.Text)
		}
	}
	reefHelp, err := Handle(ctx, nil, nil, "b", "c", "u", "k", "#游戏帮助 钓鱼", now)
	if err != nil || !strings.Contains(reefHelp.Text, "【钓鱼】") || !strings.Contains(reefHelp.Text, "#钓鱼 浅滩") {
		t.Fatalf("command alias help failed: %+v err=%v", reefHelp, err)
	}
	for _, tc := range []struct{ name, want string }{
		{"街报", "【街报】"},
		{"street", "【造街】"},
		{"猫旅", "【猫旅】"},
		{"stage", "【剧场】"},
		{"凑局", "【凑局】"},
		{"pantry", "【冰箱】"},
		{"train", "【末班车】"},
	} {
		res, err := Handle(ctx, nil, nil, "b", "c", "u", "k", "#游戏帮助 "+tc.name, now)
		if err != nil || !strings.Contains(res.Text, tc.want) || !strings.Contains(res.Text, "下一步") {
			t.Fatalf("help %q = %+v err=%v, want %q", tc.name, res, err, tc.want)
		}
	}

	disabledHelp, err := Handle(ctx, nil, []string{"lantern"}, "b", "c", "u", "k", "#游戏帮助 灯阵", now)
	if err != nil || !strings.Contains(disabledHelp.Text, "灯阵暂未开放") || !strings.Contains(disabledHelp.Text, "下一步") {
		t.Fatalf("disabled help feedback wrong: %+v err=%v", disabledHelp, err)
	}
	disabledCall, err := Handle(ctx, nil, []string{"lantern"}, "b", "c", "u", "k", "#灯阵 11", now)
	if err != nil || !strings.Contains(disabledCall.Text, "灯阵暂未开放") || !strings.Contains(disabledCall.Text, "下一步") {
		t.Fatalf("disabled module feedback wrong: %+v err=%v", disabledCall, err)
	}
	disabledGazette, err := Handle(ctx, nil, []string{"gazette"}, "b", "c", "u", "k", "#街报", now)
	if err != nil || !strings.Contains(disabledGazette.Text, "街报暂未开放") ||
		!strings.Contains(disabledGazette.Text, "下一步") || strings.Contains(disabledGazette.Text, "短讯") {
		t.Fatalf("disabled gazette feedback wrong: %+v err=%v", disabledGazette, err)
	}
	disabledGazetteHelp, err := Handle(ctx, nil, []string{"gazette"}, "b", "c", "u", "k", "#游戏帮助 街报", now)
	if err != nil || !strings.Contains(disabledGazetteHelp.Text, "街报暂未开放") {
		t.Fatalf("disabled gazette help wrong: %+v err=%v", disabledGazetteHelp, err)
	}
	paused, err := Handle(ctx, nil, []string{"all"}, "b", "c", "u", "k", "#游乐场", now)
	if err != nil || !strings.Contains(paused.Text, "暂停开放") || !strings.Contains(paused.Text, "下一步") {
		t.Fatalf("all-disabled feedback wrong: %+v err=%v", paused, err)
	}
	allGazette, err := Handle(ctx, nil, []string{"all"}, "b", "c", "u", "k", "#街报", now)
	if err != nil || !strings.Contains(allGazette.Text, "暂未开放") ||
		!strings.Contains(allGazette.Text, "下一步") || strings.Contains(allGazette.Text, "短讯") {
		t.Fatalf("all-disabled gazette feedback wrong: %+v err=%v", allGazette, err)
	}
}

func TestHandleValidationAndNoInputEcho(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	cases := []struct {
		text   string
		secret string
		want   string
	}{
		{"#游乐场 SECRET_MENU_VALUE", "SECRET_MENU_VALUE", "菜单不带参数"},
		{"#游戏帮助 SECRET_HELP_VALUE", "SECRET_HELP_VALUE", "没找到这个玩法"},
		{"#未知 SECRET_CMD_VALUE", "SECRET_CMD_VALUE", "没认出这个指令"},
		{"plain SECRET_PLAIN_VALUE", "SECRET_PLAIN_VALUE", "没认出这个指令"},
		{"#灯阵 " + strings.Repeat("9", arcadeMaxArgsBytes+1), "", "参数太长"},
		{"#灯阵 " + strings.Repeat("字", arcadeMaxInputBytes), "", "输入太长"},
	}
	for _, tc := range cases {
		res, err := Handle(ctx, nil, nil, "b", "c", "u", "k", tc.text, now)
		if err != nil {
			t.Fatalf("Handle(%q) error: %v", tc.want, err)
		}
		if !strings.Contains(res.Text, tc.want) || !strings.Contains(res.Text, "下一步") {
			t.Fatalf("Handle(%q) = %q, want %q and next step", tc.want, res.Text, tc.want)
		}
		if tc.secret != "" && strings.Contains(res.Text, tc.secret) {
			t.Fatalf("reply echoed arbitrary user content: %q", res.Text)
		}
	}
}

func TestHandleLanternStoreReplayAndPrivacy(t *testing.T) {
	ctx := context.Background()
	db, _ := arcadeTestStore(t)
	defer db.Close()
	now := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	user := "raw-internal-user-9988"
	key := "raw-inbound-key-7766"

	first, err := Handle(ctx, db, nil, "bot-a", "chat-a", user, key, "#灯阵", now)
	if err != nil || first.State == nil || !strings.Contains(first.Text, "下一步") {
		t.Fatalf("initial lantern response wrong: %+v err=%v", first, err)
	}
	if strings.Contains(first.Text, user) {
		t.Fatalf("raw user leaked: %q", first.Text)
	}
	replay, err := Handle(ctx, db, nil, "bot-a", "chat-a", user, key, "#灯阵", now)
	if err != nil || replay.Text != first.Text || replay.PNG != nil {
		t.Fatalf("same-key replay wrong: %+v err=%v", replay, err)
	}
	hint, err := Handle(ctx, db, nil, "bot-a", "chat-a", "second-user", "key-2", "#灯阵 提示", now)
	if err != nil || !strings.Contains(hint.Text, "提示：") || !strings.Contains(hint.Text, "#灯阵") {
		t.Fatalf("lantern hint route wrong: %+v err=%v", hint, err)
	}
	var raw []byte
	ok, err := db.GetKV(ctx, arcadeStateKey("lantern", "bot-a", "chat-a"), &raw)
	if err != nil || !ok {
		t.Fatalf("lantern envelope missing: ok=%v err=%v", ok, err)
	}
	if strings.Contains(string(raw), user) || strings.Contains(string(raw), key) {
		t.Fatalf("envelope stored raw user or inbound key: %s", string(raw))
	}
}

func TestArcadeRunDiveAdapter(t *testing.T) {
	help := dive(Input{Command: "深潜", User: "u"})
	if !strings.Contains(help.Text, "【深潜】") || !strings.Contains(help.Text, "#深潜 开始") {
		t.Fatalf("dive empty args did not show help: %q", help.Text)
	}
	start := dive(Input{
		Command: "深潜", Args: "开始", User: "secret-dive-user",
		Key: "dive-key", Now: time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC),
	})
	if !strings.Contains(start.Text, "新潜次已开始") || strings.Contains(start.Text, "secret-dive-user") {
		t.Fatalf("dive start adapter wrong: %+v", start)
	}
	if start.State == nil {
		t.Fatal("dive start did not return state")
	}
}

func TestNewModulesRegisteredWithAlignedExamples(t *testing.T) {
	wants := map[string]struct {
		label    string
		commands []string
		example  string
		render   bool
	}{
		"street":  {"造街", []string{"造街", "街景"}, "#造街 书店", true},
		"roam":    {"猫旅", []string{"猫旅", "旅册"}, "#猫旅 出发", false},
		"stage":   {"剧场", []string{"剧场", "片单"}, "#剧场 开拍", false},
		"meet":    {"凑局", []string{"凑局"}, "#凑局 发起 桌游", false},
		"pantry":  {"冰箱", []string{"冰箱"}, "#冰箱 番茄 鸡蛋", false},
		"train":   {"末班车", []string{"末班车"}, "#末班车 发车", false},
		"gazette": {"街报", []string{"街报"}, "#街报", false},
	}
	seen := make(map[string]string)
	for _, mod := range arcadeModules {
		for _, command := range mod.Commands {
			if prev, duplicate := seen[command]; duplicate {
				t.Fatalf("command %q registered by both %s and %s", command, prev, mod.ID)
			}
			seen[command] = mod.ID
		}
	}
	for id, want := range wants {
		var got arcadeModule
		found := false
		for _, mod := range arcadeModules {
			if mod.ID == id {
				got, found = mod, true
				break
			}
		}
		if !found {
			t.Fatalf("module %q is not registered", id)
		}
		if got.Label != want.label || got.Run == nil || got.RenderBound != want.render || got.Example != want.example {
			t.Fatalf("module %q = %+v, want label=%q example=%q render=%v nonnil run",
				id, got, want.label, want.example, want.render)
		}
		if len(got.Commands) != len(want.commands) {
			t.Fatalf("module %q commands = %v, want %v", id, got.Commands, want.commands)
		}
		for _, command := range want.commands {
			if !Match("#" + command) {
				t.Fatalf("Match(#%s) = false for module %s", command, id)
			}
			foundCmd, ok := arcadeFindCommand(command)
			if !ok || foundCmd.ID != id {
				t.Fatalf("find command %q = %+v ok=%v, want %s", command, foundCmd, ok, id)
			}
		}
		if !Match(want.example) {
			t.Fatalf("example %q for %s does not match", want.example, id)
		}
		if byID, ok := arcadeFindModule(id); !ok || byID.ID != id {
			t.Fatalf("find module by ID %q = %+v ok=%v", id, byID, ok)
		}
		if byLabel, ok := arcadeFindModule(want.label); !ok || byLabel.ID != id {
			t.Fatalf("find module by label %q = %+v ok=%v", want.label, byLabel, ok)
		}
		blocked := arcadeDisabledSet{ids: map[string]struct{}{id: {}}}
		for _, mod := range arcadeEnabledModules(blocked) {
			if mod.ID == id {
				t.Fatalf("module %q still enabled when disabled", id)
			}
		}
	}
	if len(arcadeEnabledModules(arcadeDisabledSet{all: true})) != 0 {
		t.Fatal("all-disabled arcade still exposes modules")
	}
}

func TestNewModuleExamplesReplaySameKey(t *testing.T) {
	ctx := context.Background()
	db, _ := arcadeTestStore(t)
	defer db.Close()
	now := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	const bot, chat, user = "bot-replay-new", "group-replay-new", "user-replay-new"
	examples := []struct{ id, text string }{
		{"street", "#造街 书店"},
		{"roam", "#猫旅 出发"},
		{"stage", "#剧场 开拍"},
		{"meet", "#凑局 发起 桌游"},
		{"pantry", "#冰箱 番茄 鸡蛋"},
		{"train", "#末班车 发车"},
	}
	for i, tc := range examples {
		key := fmt.Sprintf("new-replay-%d", i)
		first, err := Handle(ctx, db, nil, bot, chat, user, key, tc.text, now)
		if err != nil {
			t.Fatalf("first %s: %v", tc.text, err)
		}
		if strings.Contains(first.Text, "没认出") || strings.Contains(first.Text, "暂未开放") ||
			strings.Contains(first.Text, "暂时无法") {
			t.Fatalf("example %q rejected: %q", tc.text, first.Text)
		}
		stateKey := arcadeStateKey(tc.id, bot, chat)
		var before []byte
		okBefore, err := db.GetKV(ctx, stateKey, &before)
		if err != nil {
			t.Fatalf("load %s before replay: %v", tc.id, err)
		}
		again, err := Handle(ctx, db, nil, bot, chat, user, key, tc.text, now.Add(24*time.Hour))
		if err != nil {
			t.Fatalf("replay %s: %v", tc.text, err)
		}
		if again.Text != first.Text || len(again.PNG) != 0 {
			t.Fatalf("replay %s changed response: first=%+v again=%+v", tc.text, first, again)
		}
		var after []byte
		okAfter, err := db.GetKV(ctx, stateKey, &after)
		if err != nil {
			t.Fatalf("load %s after replay: %v", tc.id, err)
		}
		if okBefore != okAfter || string(before) != string(after) {
			t.Fatalf("replay %s mutated archive", tc.id)
		}
	}
}
