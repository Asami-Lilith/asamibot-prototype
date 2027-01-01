package arcade

import (
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

func pantryTestInput(args string) Input {
	return Input{
		Command: "冰箱",
		Args:    args,
		Bot:     "bot-a",
		Chat:    "chat-a",
		User:    "user-a",
		Now:     time.Date(2026, 8, 1, 12, 0, 0, 0, arcadeShanghai()),
	}
}

func pantryTestCheckReply(t *testing.T, result Result) {
	t.Helper()
	if result.State != nil {
		t.Fatalf("stateless module returned state: %#v", result.State)
	}
	if len(result.PNG) != 0 {
		t.Fatalf("expected text-only reply, got %d PNG bytes", len(result.PNG))
	}
	if result.Text == "" || !utf8.ValidString(result.Text) {
		t.Fatalf("reply is empty or invalid UTF-8: %q", result.Text)
	}
	if len(result.Text) >= 1600 {
		t.Fatalf("reply is %d bytes, want <1600: %.80s", len(result.Text), result.Text)
	}
	if !strings.Contains(result.Text, "下一步") {
		t.Fatalf("reply lacks an actionable next step: %s", result.Text)
	}
}

func TestPantryCatalogAndDirectNumbers(t *testing.T) {
	recipes := pantryCatalog()
	if len(recipes) != 24 {
		t.Fatalf("got %d recipes, want 24", len(recipes))
	}
	ids := map[int]bool{}
	names := map[string]bool{}
	for i, recipe := range recipes {
		if recipe.pantryID != i+1 || ids[recipe.pantryID] {
			t.Fatalf("recipe index %d has bad or duplicate id %d", i, recipe.pantryID)
		}
		ids[recipe.pantryID] = true
		if recipe.pantryName == "" || names[recipe.pantryName] {
			t.Fatalf("recipe %d has empty or duplicate name %q", recipe.pantryID, recipe.pantryName)
		}
		names[recipe.pantryName] = true
		if recipe.pantryKind == "" || recipe.pantryTools == "" || len(recipe.pantryTags) == 0 {
			t.Fatalf("recipe %d lacks kind, tools or tags", recipe.pantryID)
		}
		if recipe.pantryMinutes < 5 || recipe.pantryMinutes > 60 {
			t.Fatalf("recipe %d has implausible minutes %d", recipe.pantryID, recipe.pantryMinutes)
		}
		if len(recipe.pantryCore) == 0 || len(recipe.pantrySteps) < 2 || len(recipe.pantrySteps) > 4 {
			t.Fatalf("recipe %d has incomplete core or steps", recipe.pantryID)
		}
		for _, ingredient := range append(append([]string{}, recipe.pantryCore...), recipe.pantryOptional...) {
			canonical, ok := pantryCanonical(ingredient)
			if !ok || canonical != ingredient {
				t.Fatalf("recipe %d ingredient %q is not canonical", recipe.pantryID, ingredient)
			}
		}
		for _, step := range recipe.pantrySteps {
			if strings.TrimSpace(step) == "" {
				t.Fatalf("recipe %d has blank step", recipe.pantryID)
			}
		}
		direct := pantry(pantryTestInput(strconv.Itoa(recipe.pantryID)))
		pantryTestCheckReply(t, direct)
		if !strings.Contains(direct.Text, "号"+recipe.pantryName) || !strings.Contains(direct.Text, "缺料：") {
			t.Fatalf("recipe %d direct reply missing name or missing list: %s", recipe.pantryID, direct.Text)
		}
		withCore := pantry(pantryTestInput(strconv.Itoa(recipe.pantryID) + " " + strings.Join(recipe.pantryCore, " ")))
		pantryTestCheckReply(t, withCore)
		if !strings.Contains(withCore.Text, "已齐") || strings.Contains(withCore.Text, "缺料：") {
			t.Fatalf("recipe %d should be complete with its core ingredients: %s", recipe.pantryID, withCore.Text)
		}
	}
}

func TestPantryEmptyInspiration(t *testing.T) {
	in := pantryTestInput("")
	first := pantry(in)
	pantryTestCheckReply(t, first)
	if !strings.Contains(first.Text, "今日灵感") || !strings.Contains(first.Text, alias(in.User)) {
		t.Fatalf("empty reply should show anonymous inspiration: %s", first.Text)
	}
	if !strings.Contains(first.Text, "#冰箱 番茄 鸡蛋") || !strings.Contains(first.Text, "#冰箱 土豆 豆腐 15分钟") {
		t.Fatalf("empty reply should include both examples: %s", first.Text)
	}
	if second := pantry(in); second.Text != first.Text {
		t.Fatal("same user, time and empty input should be deterministic")
	}
}

func TestPantryRecommendations(t *testing.T) {
	cases := []struct {
		args   string
		want   []string
		reject []string
	}{
		{"番茄 鸡蛋", []string{"主推 1 号番茄炒蛋", "约10分钟", "用炒锅", "做法：", "食材：番茄、鸡蛋已齐", "备选："}, nil},
		{"西红柿 土鸡蛋 葱", []string{"主推 1 号番茄炒蛋", "可顺手加：葱"}, nil},
		{"土豆 豆腐 15分钟", []string{"主推 4 号土豆豆腐煲", "约15分钟", "食材：土豆、豆腐已齐", "备选：3号香煎豆腐 10分钟，食材齐"}, []string{"缺料：", "提醒："}},
		{"土豆 豆腐 15 分钟", []string{"主推 4 号土豆豆腐煲"}, nil},
		{"土豆 豆腐 一刻钟", []string{"主推 4 号土豆豆腐煲"}, nil},
		{"１５分钟 土豆 豆腐", []string{"主推 4 号土豆豆腐煲"}, nil},
		{"番茄 鸡蛋 面条 15分钟", []string{"主推 10 号番茄鸡蛋面", "食材：番茄、鸡蛋、面条已齐"}, nil},
		{"土豆 豆腐 10分钟", []string{"主推 3 号香煎豆腐", "约10分钟", "食材：豆腐已齐"}, []string{"超过当前时限"}},
		{"番茄 鸡蛋 5分钟", []string{"主推 1 号番茄炒蛋", "提醒：约需10分钟，超过当前时限5分钟", "把时限放宽到 10 分钟"}, nil},
		{"土豆 不辣", []string{"主推 2 号青椒土豆丝", "约12分钟"}, nil},
		{"素食 土豆", []string{"主推 5 号酸辣土豆丝"}, nil},
		{"番茄 鸡蛋 换一个", []string{"主推 10 号番茄鸡蛋面", "缺料：面条（可换挂面或鲜面"}, nil},
		{"土豆 豆腐 15分钟 换一个", []string{"主推 3 号香煎豆腐", "备选：4号土豆豆腐煲"}, nil},
		{"1 换一个", []string{"主推 2 号青椒土豆丝"}, nil},
		{"24 换一个", []string{"主推 1 号番茄炒蛋"}, nil},
		{"9 番茄 鸡蛋", []string{"主推 9 号蛋炒饭", "缺料：米饭"}, nil},
		{"番茄 鸡蛋 面", []string{"主推 10 号番茄鸡蛋面", "缺料：面条（可换挂面或鲜面"}, nil},
		{"豆腐 煲", []string{"主推 4 号土豆豆腐煲", "缺料：土豆。"}, nil},
		{"煲", []string{"主推 4 号土豆豆腐煲", "缺料：土豆；豆腐（可换豆干，口感更紧实）"}, nil},
		{"12号 香蕉", []string{"主推 12 号牛奶燕麦粥", "可顺手加：香蕉"}, nil},
		{"早餐 鸡蛋", []string{"主推 22 号吐司煎蛋", "缺料：面包（可换馒头片）"}, nil},
		{"番茄 榴莲", []string{"主推 1 号番茄炒蛋", "备注：未收录的食材没有参与匹配"}, []string{"榴莲"}},
	}
	for _, tc := range cases {
		result := pantry(pantryTestInput(tc.args))
		pantryTestCheckReply(t, result)
		for _, want := range tc.want {
			if !strings.Contains(result.Text, want) {
				t.Errorf("args %q: reply missing %q:\n%s", tc.args, want, result.Text)
			}
		}
		for _, reject := range tc.reject {
			if strings.Contains(result.Text, reject) {
				t.Errorf("args %q: reply unexpectedly contains %q:\n%s", tc.args, reject, result.Text)
			}
		}
	}
}

func TestPantryInvalidAndUnknownInputs(t *testing.T) {
	for _, args := range []string{"0分钟", "241分钟", "5小时", "15分钟 20分钟", "-5分钟", "－5分钟", "若干分钟"} {
		result := pantry(pantryTestInput(args))
		pantryTestCheckReply(t, result)
		if !strings.Contains(result.Text, "时限不合适") {
			t.Errorf("args %q should report invalid time, got:\n%s", args, result.Text)
		}
	}
	for _, args := range []string{"0", "25", "9 10", "编号", "abc号"} {
		result := pantry(pantryTestInput(args))
		pantryTestCheckReply(t, result)
		if !strings.Contains(result.Text, "编号只认 1 到 24 号") {
			t.Errorf("args %q should report invalid id, got:\n%s", args, result.Text)
		}
	}
	for _, args := range []string{"榴莲", "巧克力", "盐 油", "换一个", "榴莲 15分钟"} {
		result := pantry(pantryTestInput(args))
		pantryTestCheckReply(t, result)
		if strings.Contains(result.Text, "主推") || strings.Contains(result.Text, "榴莲") || strings.Contains(result.Text, "巧克力") {
			t.Errorf("args %q should not recommend or echo input, got:\n%s", args, result.Text)
		}
	}
	badCommand := pantryTestInput("番茄 鸡蛋")
	badCommand.Command = "披萨"
	result := pantry(badCommand)
	pantryTestCheckReply(t, result)
	if !strings.Contains(result.Text, "冰箱救援这样用") || strings.Contains(result.Text, "主推") {
		t.Fatalf("wrong command should return usage, got:\n%s", result.Text)
	}
}

func TestPantryAliases(t *testing.T) {
	aliases := map[string]string{
		"西红柿": "番茄", "洋柿子": "番茄", "土鸡蛋": "鸡蛋", "蛋": "鸡蛋",
		"马铃薯": "土豆", "洋芋": "土豆", "北豆腐": "豆腐", "嫩豆腐": "豆腐", "内酯豆腐": "豆腐",
		"甜椒": "青椒", "柿子椒": "青椒", "彩椒": "青椒", "尖椒": "青椒",
		"小葱": "葱", "香葱": "葱", "葱花": "葱", "大蒜": "蒜", "蒜末": "蒜", "辣椒": "干辣椒",
		"娃娃菜": "白菜", "大白菜": "白菜", "冬菇": "香菇", "花菇": "香菇",
		"剩米饭": "米饭", "冷饭": "米饭", "隔夜饭": "米饭", "挂面": "面条", "龙须面": "面条", "手擀面": "面条",
		"干紫菜": "紫菜", "免洗紫菜": "紫菜", "虾": "虾仁", "大虾": "虾仁", "基围虾": "虾仁", "冻虾仁": "虾仁",
		"青瓜": "黄瓜", "上海青": "青菜", "小油菜": "青菜", "菜心": "青菜",
		"瘦肉": "猪肉", "猪里脊": "猪肉", "肉丝": "猪肉", "球生菜": "生菜", "罗马生菜": "生菜",
		"鸡腿肉": "鸡腿", "琵琶腿": "鸡腿", "紫茄子": "茄子", "圆茄子": "茄子",
		"吐司": "面包", "全麦吐司": "面包", "全麦面包": "面包", "玉米": "玉米粒", "甜玉米": "玉米粒", "玉米罐头": "玉米粒",
		"纯牛奶": "牛奶", "鲜奶": "牛奶", "燕麦片": "燕麦", "即食燕麦": "燕麦", "红萝卜": "胡萝卜", "香蕉": "香蕉",
	}
	for name, want := range aliases {
		got, ok := pantryCanonical(name)
		if !ok || got != want {
			t.Errorf("alias %q mapped to %q, %v; want %q", name, got, ok, want)
		}
	}
	for _, staple := range []string{"盐", "食用油", "生抽", "醋", "糖", "淀粉", "面粉", "香油", "水"} {
		if got, ok := pantryCanonical(staple); !ok || got != "" {
			t.Errorf("staple %q should be recognized without a catalog match, got %q, %v", staple, got, ok)
		}
	}
	cases := []struct {
		args string
		want []string
	}{
		{"马铃薯 北豆腐 15分钟", []string{"主推 4 号土豆豆腐煲", "食材：土豆、豆腐已齐"}},
		{"青瓜 大蒜", []string{"主推 6 号凉拌黄瓜", "食材：黄瓜已齐", "可顺手加：蒜"}},
		{"鲜虾 青瓜", []string{"主推 14 号黄瓜炒虾仁", "食材：黄瓜、虾仁已齐"}},
		{"圆茄子", []string{"主推 21 号红烧茄子", "食材：茄子已齐"}},
		{"全麦吐司 蛋", []string{"主推 22 号吐司煎蛋", "食材：面包、鸡蛋已齐"}},
		{"纯牛奶 即食燕麦片", []string{"主推 12 号牛奶燕麦粥", "食材：牛奶、燕麦已齐"}},
		{"剩米饭 蛋", []string{"主推 9 号蛋炒饭", "食材：米饭、鸡蛋已齐"}},
		{"编号 7 豆腐", []string{"主推 7 号白菜豆腐汤", "缺料：白菜（可换娃娃菜）"}},
		{"第24号", []string{"主推 24 号清汤阳春面", "缺料：面条（可换挂面或鲜面"}},
	}
	for _, tc := range cases {
		result := pantry(pantryTestInput(tc.args))
		pantryTestCheckReply(t, result)
		for _, want := range tc.want {
			if !strings.Contains(result.Text, want) {
				t.Errorf("args %q: missing %q:\n%s", tc.args, want, result.Text)
			}
		}
	}
}

func TestPantryOutputBoundsAndBrokenState(t *testing.T) {
	recipes := pantryCatalog()
	all := make([]string, 0, 32)
	for _, recipe := range recipes {
		for _, name := range append(append([]string{}, recipe.pantryCore...), recipe.pantryOptional...) {
			if !pantryHas(all, name) {
				all = append(all, name)
			}
		}
	}
	prefs := "清淡 少油 高蛋白 素食 下饭 软嫩 酸甜 甜 酸辣 快手 不辣"
	for _, recipe := range recipes {
		id := strconv.Itoa(recipe.pantryID)
		missing := pantry(pantryTestInput(id + " 1分钟 火龙果"))
		pantryTestCheckReply(t, missing)
		if !strings.Contains(missing.Text, "缺料：") || !strings.Contains(missing.Text, "提醒：") ||
			!strings.Contains(missing.Text, "备注：") || strings.Contains(missing.Text, "已精简显示") {
			t.Errorf("recipe %d missing stress did not render full useful reply:\n%s", recipe.pantryID, missing.Text)
		}
		full := pantry(pantryTestInput(id + " 1分钟 火龙果 " + strings.Join(all, " ") + " " + prefs))
		pantryTestCheckReply(t, full)
		if strings.Contains(full.Text, "缺料：") || strings.Contains(full.Text, "已精简显示") ||
			!strings.Contains(full.Text, "备注：") || !strings.Contains(full.Text, "提醒：") {
			t.Errorf("recipe %d full stress did not render expected branches:\n%s", recipe.pantryID, full.Text)
		}
		if len(recipe.pantryOptional) > 0 && !strings.Contains(full.Text, "可顺手加：") {
			t.Errorf("recipe %d should mention available optional ingredients:\n%s", recipe.pantryID, full.Text)
		}
	}
	base := pantry(pantryTestInput("番茄 鸡蛋"))
	broken := pantryTestInput("番茄 鸡蛋")
	broken.State = append(broken.State, '{', 'b', 'a', 'd')
	if got := pantry(broken); got.Text != base.Text || got.State != nil {
		t.Fatalf("corrupt prior state changed stateless reply or returned new state: %#v", got)
	}
}

func TestPantryMultiUserStateless(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 64; i++ {
		in := pantryTestInput("鸡蛋")
		in.User = "guest-" + strconv.Itoa(i)
		result := pantry(in)
		pantryTestCheckReply(t, result)
		if strings.Contains(result.Text, in.User) {
			t.Fatalf("raw user id leaked into reply:\n%s", result.Text)
		}
		seen[result.Text] = true
	}
	if len(seen) < 2 {
		t.Fatal("deterministic per-user tie breaking should offer different tied mains")
	}
	secret := "Private-Login-9981"
	in := pantryTestInput("")
	in.User = secret
	empty := pantry(in)
	pantryTestCheckReply(t, empty)
	if strings.Contains(empty.Text, secret) || !strings.Contains(empty.Text, alias(secret)) {
		t.Fatalf("empty reply should use alias only:\n%s", empty.Text)
	}
	first := pantryTestInput("番茄 鸡蛋")
	first.User = "stable-player"
	second := first
	second.Bot, second.Chat = "bot-b", "chat-b"
	if pantry(first).Text != pantry(second).Text {
		t.Fatal("same participant should get the same deterministic answer in another bot/chat")
	}
}

func TestPantryConcurrentCallsAreIsolated(t *testing.T) {
	stressArgs := []string{"番茄 鸡蛋", "土豆 豆腐 15分钟", "猕猴桃", "紫菜 鸡蛋 清淡 快手", "9 麻辣烫"}
	baseline := map[string]string{}
	for _, args := range stressArgs {
		for i := 0; i < 7; i++ {
			in := pantryTestInput(args)
			in.User = "guest-" + strconv.Itoa(i)
			key := args + "|" + in.User
			baseline[key] = pantry(in).Text
		}
	}
	failures := make(chan string, 1)
	var wait sync.WaitGroup
	for worker := 0; worker < 24; worker++ {
		wait.Add(1)
		go func(n int) {
			defer wait.Done()
			for round := 0; round < 50; round++ {
				args := stressArgs[(n+round)%len(stressArgs)]
				user := "guest-" + strconv.Itoa((n+round)%7)
				in := pantryTestInput(args)
				in.User = user
				got := pantry(in)
				if got.State != nil || got.PNG != nil || got.Text != baseline[args+"|"+user] {
					select {
					case failures <- "concurrent reply differed from isolated baseline":
					default:
					}
					return
				}
				if len(got.Text) >= 1600 || !utf8.ValidString(got.Text) {
					select {
					case failures <- "concurrent reply violated text bounds":
					default:
					}
					return
				}
			}
		}(worker)
	}
	wait.Wait()
	close(failures)
	for message := range failures {
		t.Fatal(message)
	}
}
