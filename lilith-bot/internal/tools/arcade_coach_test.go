package tools

import (
	"context"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"lilith-bot/internal/arcade"
	"lilith-bot/internal/config"
)

func TestArcadeCoachOnlyOnMatchingToolScenes(t *testing.T) {
	ctx := context.Background()
	env := arcadeTestEnv(config.Defaults(), nil)
	matched := []struct {
		query string
		want  string
	}{
		{"#末班车 状态", "检票员"},
		{"#末班车 试跑 123", "检票员"},
		{"#剧场", "制片人"},
		{"#猫旅 查看", "邮差"},
		{"#破译", "排除法"},
		{"#造街 状态", "导览"},
		{"#星图 随机", "观景"},
		{"#像素岛 随机", "观景"},
		{"#凑局 统计", "时段交集"},
		{"#冰箱 番茄 鸡蛋", "实用短答"},
	}
	for _, tc := range matched {
		res, err := toolArcade(ctx, env, arcadeTestJSON(t, map[string]any{"query": tc.query}))
		if err != nil {
			t.Fatalf("query %q: %v", tc.query, err)
		}
		if !strings.Contains(res.Text, "内部引导：") || !strings.Contains(res.Text, tc.want) {
			t.Fatalf("query %q missing %q coach: %s", tc.query, tc.want, res.Text)
		}
		if !strings.Contains(res.Text, arcadeReadOnlyNote) {
			t.Fatalf("query %q lost read-only note: %s", tc.query, res.Text)
		}
		for _, line := range strings.Split(res.Text, "\n") {
			if strings.HasPrefix(line, "内部引导：") && utf8.RuneCountInString(line) > 60 {
				t.Fatalf("query %q coach is too long: %q", tc.query, line)
			}
		}
	}

	unmatched := []string{
		"#游乐场", "#游戏帮助 末班车", "#街报", "#深潜 状态", "#末班车 票夹",
		"#末班车 发车", "#末班车 试跑 4", "#剧场 开拍", "#破译 0123",
		"#猫旅 出发", "#造街 书店", "#凑局 发起 桌游", "#星图 @BAD",
	}
	for _, query := range unmatched {
		res, err := toolArcade(ctx, env, arcadeTestJSON(t, map[string]any{"query": query}))
		if err != nil {
			t.Fatalf("query %q: %v", query, err)
		}
		if strings.Contains(res.Text, "内部引导：") {
			t.Fatalf("unrelated or rejected query %q got coach: %s", query, res.Text)
		}
	}

	for _, query := range []string{"#剧场", "#破译"} {
		res, err := arcade.Preview(ctx, nil, nil, "b", arcadeTestConv().Key(), "u1", query, time.Now())
		if err != nil {
			t.Fatalf("preview %q: %v", query, err)
		}
		if strings.Contains(res.Text, "内部引导：") {
			t.Fatalf("preview %q got model-only coach: %s", query, res.Text)
		}
	}
}
