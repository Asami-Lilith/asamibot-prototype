package tools

import (
	"context"
	"strings"
	"testing"

	"lilith-bot/internal/arcade"
	"lilith-bot/internal/config"
)

func TestArcadeNightReadOnlyWhitelist(t *testing.T) {
	allowed := []string{"#跑团", "#团况", "#跑团 状态", "#跑团 教学", "#跑团 帮助", "#跑团 战报"}
	for _, query := range allowed {
		if !arcadeNightQuery(query) || !arcadeNightReadOnly(query) {
			t.Fatalf("read-only night query rejected: %q", query)
		}
	}
	denied := []string{
		"#跑团 开团", "#跑团 开团 灯师", "#跑团 开团 潜客", "#跑团 开团 信使",
		"#跑团 加入 灯师", "#跑团 加入 潜客", "#跑团 加入 信使",
		"#跑团 出发", "#跑团 1", "#跑团 2", "#跑团 助阵", "#跑团 催场",
		"#跑团 离队", "#跑团 收团", "#团况 多余", "#团况 状态", "#跑团 状态 多余",
		"#跑团 教学 多余", "#跑团 未知",
	}
	for _, query := range denied {
		if !arcadeNightQuery(query) {
			t.Fatalf("night command not recognized: %q", query)
		}
		if arcadeNightReadOnly(query) {
			t.Fatalf("write or malformed night query passed read-only whitelist: %q", query)
		}
	}
}

func TestArcadeNightToolDescriptionsAndDenials(t *testing.T) {
	reg, _, _ := testRegistry(t)
	specs := reg.Specs("b")
	var spec *Spec
	for i := range specs {
		if specs[i].Name == "qq_arcade" {
			spec = &specs[i]
			break
		}
	}
	if spec == nil {
		t.Fatal("qq_arcade missing from registry")
	}
	exposed := spec.Description + string(spec.Parameters)
	for _, want := range []string{"雾港夜班", "night", "#团况", "#跑团 教学", "#跑团 战报", "不代玩家操作"} {
		if !strings.Contains(exposed, want) {
			t.Fatalf("qq_arcade description missing night entry %q", want)
		}
	}

	ctx := context.Background()
	env := arcadeTestEnv(config.Defaults(), nil)
	writes := []string{
		"#跑团 开团", "#跑团 开团 灯师", "#跑团 加入 灯师", "#跑团 出发", "#跑团 1", "#跑团 2",
		"#跑团 助阵", "#跑团 催场", "#跑团 离队", "#跑团 收团",
	}
	for _, query := range writes {
		res, err := toolArcade(ctx, env, arcadeTestJSON(t, map[string]any{"query": query}))
		if err != nil {
			t.Fatalf("night write %q returned tool error: %v", query, err)
		}
		if !strings.Contains(res.Text, "雾港夜班只读查询") || !strings.Contains(res.Text, "不代操作") {
			t.Fatalf("night write %q was not rejected as read-only: %s", query, res.Text)
		}
	}
}

func TestArcadeNightCoachTeachesRealCommands(t *testing.T) {
	cases := []struct {
		query string
		want  []string
	}{
		{"#团况", []string{"GM", "禁止代操作"}},
		{"#跑团", []string{"GM", "#跑团 教学", "亲自发送"}},
		{"#跑团 状态", []string{"GM", "亲自发令"}},
		{"#跑团 教学", []string{"真实指令", "#跑团 开团 灯师|潜客|信使", "#跑团 加入 灯师|潜客|信使", "#跑团 出发", "#跑团 1或2", "#跑团 助阵", "#跑团 催场", "#跑团 收团"}},
		{"#跑团 帮助", []string{"#跑团 教学", "#跑团 战报", "亲自发送"}},
		{"#跑团 战报", []string{"只读复盘", "不虚构"}},
	}
	for _, tc := range cases {
		note := arcadeCoachNote(tc.query, arcade.Result{Text: "雾港夜班只读结果"})
		for _, want := range tc.want {
			if !strings.Contains(note, want) {
				t.Fatalf("query %q missing night coach %q: %s", tc.query, want, note)
			}
		}
	}
	for _, query := range []string{"#跑团 开团", "#跑团 开团 灯师", "#跑团 出发", "#跑团 1", "#跑团 助阵", "#跑团 催场", "#跑团 收团", "#团况 多余"} {
		if note := arcadeCoachNote(query, arcade.Result{Text: "雾港夜班只读结果"}); note != "" {
			t.Fatalf("write or malformed query %q received coach: %s", query, note)
		}
	}
}

func TestArcadeNightReadOnlyQueriesReachPreview(t *testing.T) {
	ctx := context.Background()
	env := arcadeTestEnv(config.Defaults(), nil)
	reads := []string{"#跑团", "#团况", "#跑团 状态", "#跑团 教学", "#跑团 帮助", "#跑团 战报"}
	for _, query := range reads {
		res, err := toolArcade(ctx, env, arcadeTestJSON(t, map[string]any{"query": query}))
		if err != nil {
			t.Fatalf("night read-only query %q: %v", query, err)
		}
		if strings.Contains(res.Text, "写操作不会执行") || strings.Contains(res.Text, "没认出这个指令") {
			t.Fatalf("night read-only query %q did not reach preview: %s", query, res.Text)
		}
		if !strings.Contains(res.Text, arcadeReadOnlyNote) || !strings.Contains(res.Text, "内部引导：") {
			t.Fatalf("night read-only query %q missing note or GM coach: %s", query, res.Text)
		}
	}
}
