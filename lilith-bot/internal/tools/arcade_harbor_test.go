package tools

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"lilith-bot/internal/arcade"
	"lilith-bot/internal/config"
	"lilith-bot/internal/model"
	"lilith-bot/internal/store"
)

func TestArcadeHarborReadOnlyWhitelistAndAliases(t *testing.T) {
	allowed := []string{
		"#雾港", "#继续", "#雾港 档案", "#雾港 教学", "#雾港 地图",
		"#雾港 身份卡", "#雾港 回顾", "#雾港 帮助", "#身份卡", "#雾港地图",
	}
	for _, query := range allowed {
		if !arcadeHarborQuery(query) || !arcadeHarborReadOnly(query) {
			t.Fatalf("read-only harbor query rejected: %q", query)
		}
	}

	denied := []string{
		"#雾港 入港 灯师", "#雾港 入港 信使", "#雾港 入港 潜客",
		"#雾港 启程", "#雾港 1", "#雾港 2", "#雾港 扎营", "#雾港 返航",
		"#雾港 接力", "#雾港 修灯", "#雾港 设置 夜蓝", "#雾港 设置 简单",
		"#雾港 档案 多余", "#雾港 空", "#继续 额外", "#身份卡 额外", "#雾港地图 额外",
	}
	for _, query := range denied {
		if !arcadeHarborQuery(query) {
			t.Fatalf("harbor command not recognized: %q", query)
		}
		if arcadeHarborReadOnly(query) {
			t.Fatalf("write or malformed harbor query passed read-only whitelist: %q", query)
		}
	}
}

func TestArcadeToolDescriptionsExposeHarborReadOnlyAndImages(t *testing.T) {
	reg, _, _ := testRegistry(t)
	specs := reg.Specs("b")
	var arcadeSpec, imageSpec *Spec
	for i := range specs {
		switch specs[i].Name {
		case "qq_arcade":
			arcadeSpec = &specs[i]
		case "qq_arcade_image":
			imageSpec = &specs[i]
		}
	}
	if arcadeSpec == nil || imageSpec == nil {
		t.Fatal("arcade tools missing from registry")
	}
	for _, want := range []string{"雾港", "原始触发消息", "不代玩家", "#雾港 教学", "#继续", "#身份卡"} {
		if !strings.Contains(arcadeSpec.Description, want) && !strings.Contains(string(arcadeSpec.Parameters), want) {
			t.Fatalf("qq_arcade description missing harbor entry %q", want)
		}
	}
	for _, want := range []string{"#雾港 身份卡", "#雾港地图", "#雾港 地图", "原始触发消息", "不代玩家操作"} {
		if !strings.Contains(imageSpec.Description, want) && !strings.Contains(string(imageSpec.Parameters), want) {
			t.Fatalf("qq_arcade_image description missing harbor entry %q", want)
		}
	}
}

func TestArcadeHarborImageQueriesAreStrict(t *testing.T) {
	good := []string{"#身份卡", "#雾港 身份卡", "#雾港地图", "#雾港 地图"}
	for _, query := range good {
		if got, err := validArcadeImageQuery(query); err != nil || got != query {
			t.Fatalf("valid harbor image query %q rejected: %q %v", query, got, err)
		}
	}
	bad := []string{
		"#雾港", "#继续", "#雾港 回顾", "#雾港 档案", "#雾港 地图 夜蓝",
		"#雾港 身份卡 多余", "#身份卡 多余", "#雾港地图 多余", "#雾港 随机",
	}
	for _, query := range bad {
		if _, err := validArcadeImageQuery(query); err == nil {
			t.Fatalf("non-image harbor query accepted: %q", query)
		}
	}
}

func TestArcadeHarborToolNeverExecutesWrites(t *testing.T) {
	ctx := context.Background()
	env := arcadeTestEnv(config.Defaults(), nil)
	writes := []string{
		"#雾港 入港 灯师", "#雾港 启程", "#雾港 1", "#雾港 2",
		"#雾港 扎营", "#雾港 返航", "#雾港 接力", "#雾港 修灯",
		"#雾港 设置 夜蓝",
	}
	for _, query := range writes {
		res, err := toolArcade(ctx, env, arcadeTestJSON(t, map[string]any{"query": query}))
		if err != nil {
			t.Fatalf("harbor write %q returned tool error: %v", query, err)
		}
		if !strings.Contains(res.Text, "只读查询") || !strings.Contains(res.Text, "不代操作") {
			t.Fatalf("harbor write %q was not rejected as read-only: %s", query, res.Text)
		}
	}
}

func TestArcadeHarborReadOnlyQueriesReachPreviewAndRenderCards(t *testing.T) {
	ctx := context.Background()
	env := arcadeTestEnv(config.Defaults(), nil)
	reads := []string{
		"#雾港", "#继续", "#雾港 档案", "#雾港 教学", "#雾港 地图",
		"#雾港 身份卡", "#雾港 回顾", "#雾港 帮助", "#身份卡", "#雾港地图",
	}
	for _, query := range reads {
		res, err := toolArcade(ctx, env, arcadeTestJSON(t, map[string]any{"query": query}))
		if err != nil {
			t.Fatalf("harbor read-only query %q: %v", query, err)
		}
		if strings.Contains(res.Text, "写操作不会执行") || strings.Contains(res.Text, "没认出这个指令") {
			t.Fatalf("harbor query %q did not reach read-only preview: %s", query, res.Text)
		}
		if !strings.Contains(res.Text, arcadeReadOnlyNote) {
			t.Fatalf("harbor query %q missing read-only note: %s", query, res.Text)
		}
	}

	st, err := store.Open(filepath.Join(t.TempDir(), "harbor.db"), "b", store.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	chat := arcadeTestConv().Key()
	now := time.Now()
	created, err := arcade.Handle(ctx, st, nil, "b", chat, "u1", "harbor-init", "#雾港 入港 灯师", now)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(created.Text, "没认出") || strings.Contains(created.Text, "未保存") {
		t.Fatalf("harbor profile fixture failed: %s", created.Text)
	}

	pngSig := "\x89PNG\r\n\x1a\n"
	for _, query := range []string{"#身份卡", "#雾港 身份卡", "#雾港地图", "#雾港 地图"} {
		res, err := arcade.PreviewWithKey(ctx, st, nil, "b", chat, "u1", "harbor-card", query, now)
		if err != nil {
			t.Fatalf("harbor image preview %q: %v", query, err)
		}
		if len(res.PNG) < len(pngSig) || string(res.PNG[:len(pngSig)]) != pngSig {
			t.Fatalf("harbor image preview %q did not return PNG", query)
		}
	}
}

func TestArcadeHarborIdentityRejectsOverridesAndUsesRawTrigger(t *testing.T) {
	env := arcadeTestEnv(config.Defaults(), nil)
	for _, field := range []string{"user", "author", "player", "identity", "job"} {
		args := map[string]any{"query": "#身份卡", field: "other-user"}
		if _, err := toolArcade(context.Background(), env, arcadeTestJSON(t, args)); err == nil ||
			!strings.Contains(err.Error(), "不支持的字段") {
			t.Fatalf("qq_arcade accepted identity override %q: %v", field, err)
		}
		if _, err := toolArcadeImage(context.Background(), env, arcadeTestJSON(t, args)); err == nil ||
			!strings.Contains(err.Error(), "不支持的字段") {
			t.Fatalf("qq_arcade_image accepted identity override %q: %v", field, err)
		}
	}

	raw := &model.Inbound{AuthorID: "raw-author", DedupKey: "raw-key", MessageID: "raw-msg"}
	steer := &model.Inbound{AuthorID: "steer-author", DedupKey: "steer-key", MessageID: "steer-msg"}
	bound := arcadeTestEnv(config.Defaults(), nil)
	bound.Trigger = steer
	bound.Arcade = &ArcadeBinding{Trigger: raw, TurnKey: "turn", TriggerKey: "raw-key", MsgID: "raw-msg"}
	target, err := resolveArcadeTarget(bound)
	if err != nil {
		t.Fatal(err)
	}
	if target.Trigger.AuthorID != "raw-author" || target.TriggerKey != "raw-key" || target.MsgID != "raw-msg" {
		t.Fatalf("harbor identity escaped raw trigger: %+v", target)
	}
	bound.Arcade.Ambient = true
	if _, err := resolveArcadeTarget(bound); err == nil {
		t.Fatal("ambient harbor target was accepted")
	}
}

func TestArcadeHarborCoachVoiceAndScope(t *testing.T) {
	cases := []struct {
		query string
		want  string
	}{
		{"#雾港", "灯师"},
		{"#继续", "灯师"},
		{"#雾港 档案", "灯师"},
		{"#雾港 教学", "分步"},
		{"#雾港 地图", "信使"},
		{"#雾港 身份卡", "信使"},
		{"#身份卡", "信使"},
		{"#雾港地图", "信使"},
	}
	for _, tc := range cases {
		note := arcadeCoachNote(tc.query, arcade.Result{Text: "雾港只读结果"})
		if !strings.Contains(note, "内部引导：") || !strings.Contains(note, tc.want) {
			t.Fatalf("query %q missing harbor coach %q: %s", tc.query, tc.want, note)
		}
		if utf8.RuneCountInString(note) > 70 {
			t.Fatalf("query %q coach too long: %q", tc.query, note)
		}
	}
	for _, query := range []string{"#雾港 入港 灯师", "#雾港 启程", "#雾港 1", "#雾港 设置 夜蓝", "#雾港 空"} {
		if note := arcadeCoachNote(query, arcade.Result{Text: "写操作不会执行"}); note != "" {
			t.Fatalf("write query %q got coach: %s", query, note)
		}
	}
}
