package arcade

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"lilith-bot/internal/store"
)

func TestNightRegistrationMenuHelpAndDisable(t *testing.T) {
	mod, ok := arcadeFindModule("night")
	if !ok || mod.ID != "night" || mod.Label != "雾港夜班" || mod.Category != "游戏" ||
		mod.Run == nil || !mod.RenderBound {
		t.Fatalf("night module = %+v, found=%v", mod, ok)
	}
	if strings.Join(mod.Commands, ",") != "跑团,团况" {
		t.Fatalf("night commands = %v", mod.Commands)
	}
	for _, command := range mod.Commands {
		if !Match("#"+command) || !Match("/"+command) {
			t.Fatalf("night command %q not matched", command)
		}
		found, ok := arcadeFindCommand(command)
		if !ok || found.ID != "night" {
			t.Fatalf("find command %q = %+v, found=%v", command, found, ok)
		}
	}
	if byLabel, ok := arcadeFindModule("雾港夜班"); !ok || byLabel.ID != "night" {
		t.Fatalf("find night by label = %+v, found=%v", byLabel, ok)
	}
	if !Match(mod.Example) {
		t.Fatalf("night menu example %q not matched", mod.Example)
	}

	ctx := context.Background()
	now := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	menu, err := Handle(ctx, nil, nil, "b", "c", "u", "menu", "#游乐场", now)
	if err != nil {
		t.Fatalf("menu: %v", err)
	}
	if len(menu.Text) > arcadeMaxOutputBytes || utf8.RuneCountInString(menu.Text) > 520 {
		t.Fatalf("menu too large: bytes=%d runes=%d", len(menu.Text), utf8.RuneCountInString(menu.Text))
	}
	for _, want := range []string{"#跑团", "#团况", mod.Example} {
		if !strings.Contains(menu.Text, want) {
			t.Fatalf("menu missing %q: %q", want, menu.Text)
		}
	}
	previewMenu, err := Preview(ctx, nil, nil, "b", "c", "u", "#游乐场", now)
	if err != nil {
		t.Fatalf("preview menu: %v", err)
	}
	if len(previewMenu.Text) > previewMaxTextBytes || !strings.Contains(previewMenu.Text, mod.Example) {
		t.Fatalf("preview menu truncated night: bytes=%d text=%q", len(previewMenu.Text), previewMenu.Text)
	}

	detail, err := Handle(ctx, nil, nil, "b", "c", "u", "help", "#游戏帮助 night", now)
	if err != nil || len(detail.Text) > arcadeMaxOutputBytes || !strings.Contains(detail.Text, "【雾港夜班】") {
		t.Fatalf("night help = %+v err=%v", detail, err)
	}
	for _, want := range []string{
		"开团", "加入", "灯师", "潜客", "信使", "出发", "1", "2", "助阵",
		"催场", "离队", "收团", "战报", "教学", "帮助", "状态", "#团况",
	} {
		if !strings.Contains(detail.Text, want) {
			t.Fatalf("night help missing %q: %q", want, detail.Text)
		}
	}

	disabled, err := Handle(ctx, nil, []string{"night"}, "b", "c", "u", "off", "#跑团 开团 灯师", now)
	if err != nil || !strings.Contains(disabled.Text, "雾港夜班暂未开放") {
		t.Fatalf("disabled night call = %+v err=%v", disabled, err)
	}
	noNight, err := Handle(ctx, nil, []string{"night"}, "b", "c", "u", "off-menu", "#游乐场", now)
	if err != nil || strings.Contains(noNight.Text, "#跑团") || strings.Contains(noNight.Text, "#团况") {
		t.Fatalf("disabled night still in menu = %+v err=%v", noNight, err)
	}
}

func TestNightPreviewReadOnlyAndNoStateMutation(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(filepath.Join(t.TempDir(), "night.db"), "preview-bot", store.OpenOptions{})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	const bot, chat, user = "bot-night", "group-night", "host-night"
	now := time.Date(2026, 4, 6, 21, 0, 0, 0, time.UTC)
	opened, err := Handle(ctx, db, nil, bot, chat, user, "open-night", "#跑团 开团 灯师", now)
	if err != nil || !strings.Contains(opened.Text, "开桌") {
		t.Fatalf("open night table = %+v err=%v", opened, err)
	}
	stateKey := arcadeStateKey("night", bot, chat)
	var before []byte
	ok, err := db.GetKV(ctx, stateKey, &before)
	if err != nil || !ok || len(before) == 0 {
		t.Fatalf("night state missing: ok=%v err=%v raw=%q", ok, err, before)
	}

	readQueries := []string{
		"#团况", "#跑团", "#跑团 状态", "#跑团 教学", "#跑团 帮助", "#跑团 战报",
	}
	for _, query := range readQueries {
		res, err := Preview(ctx, db, nil, bot, chat, user, query, now.Add(time.Minute))
		if err != nil {
			t.Fatalf("Preview(%q): %v", query, err)
		}
		if res.State != nil || len(res.Text) > previewMaxTextBytes {
			t.Fatalf("Preview(%q) = %+v", query, res)
		}
		if strings.Contains(res.Text, "预览只读") ||
			strings.Contains(res.Text, "只读查询仅支持") {
			t.Fatalf("read-only query %q denied: %q", query, res.Text)
		}
		var after []byte
		if ok, err := db.GetKV(ctx, stateKey, &after); err != nil || !ok || !bytes.Equal(before, after) {
			t.Fatalf("Preview(%q) mutated state: ok=%v err=%v", query, ok, err)
		}
	}

	writeQueries := []string{
		"#跑团 开团 灯师", "#跑团 加入 潜客", "#跑团 出发", "#跑团 1", "#跑团 2",
		"#跑团 助阵", "#跑团 催场", "#跑团 离队", "#跑团 收团", "#团况 多余参数",
		"#跑团 帮助 多余参数",
	}
	for _, query := range writeQueries {
		res, err := Preview(ctx, db, nil, bot, chat, user, query, now.Add(time.Minute))
		if err != nil {
			t.Fatalf("Preview(%q): %v", query, err)
		}
		if !strings.Contains(res.Text, "预览只读") {
			t.Fatalf("write query %q was not denied: %q", query, res.Text)
		}
		var after []byte
		if ok, err := db.GetKV(ctx, stateKey, &after); err != nil || !ok || !bytes.Equal(before, after) {
			t.Fatalf("Preview(%q) mutated state: ok=%v err=%v", query, ok, err)
		}
	}
}
