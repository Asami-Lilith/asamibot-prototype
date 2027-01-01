package arcade

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"strings"
	"testing"
	"time"

	"lilith-bot/internal/store"
)

func harborLinkTestStore(t *testing.T) *store.Store {
	t.Helper()
	db, err := store.Open(t.TempDir()+"/harbor-links.db", "harbor-link-test", store.OpenOptions{})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func harborLinkSeed(t *testing.T, db *store.Store, bot, chat, moduleID string, state any) []byte {
	t.Helper()
	ctx := context.Background()
	stateRaw, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("marshal %s state: %v", moduleID, err)
	}
	envRaw, err := json.Marshal(arcadeEnvelope{Version: arcadeEnvelopeVersion, State: stateRaw})
	if err != nil {
		t.Fatalf("marshal %s envelope: %v", moduleID, err)
	}
	key := arcadeStateKey(moduleID, bot, chat)
	if err := db.SetKV(ctx, key, envRaw); err != nil {
		t.Fatalf("seed %s state: %v", moduleID, err)
	}
	return append([]byte(nil), envRaw...)
}

func harborLinkRaw(t *testing.T, db *store.Store, key string) []byte {
	t.Helper()
	var raw []byte
	if _, err := db.GetKV(context.Background(), key, &raw); err != nil {
		t.Fatalf("read %s: %v", key, err)
	}
	return append([]byte(nil), raw...)
}

func TestHarborLinksMaskDisableAndNoWrites(t *testing.T) {
	ctx := context.Background()
	db := harborLinkTestStore(t)
	const bot, chat, user = "link-bot", "link-chat", "link-user"
	now := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	in := Input{Bot: bot, Chat: chat, User: user, Now: now}

	if got := harborLinks(ctx, db, arcadeDisabledSet{}, in); got != 0 {
		t.Fatalf("empty links = %d, want 0", got)
	}

	raws := map[string][]byte{
		"street": harborLinkSeed(t, db, bot, chat, "street", streetState{
			Version: streetStateVersion,
			Shops:   []streetShop{{Owner: streetOwner(Input{User: user}), Kind: 0}},
		}),
		"roam": harborLinkSeed(t, db, bot, chat, "roam", roamState{
			Version: roamVersion, Last: 1, Stamps: []roamStamp{{Place: 0, Count: 1}},
		}),
		"train": harborLinkSeed(t, db, bot, chat, "train", trainState{
			Version: trainStateVersion,
			Profile: trainProfile{Runs: 1, Finished: 1, Clears: 1, Best: 12},
		}),
	}
	if got := harborLinks(ctx, db, arcadeDisabledSet{}, in); got != 7 {
		t.Fatalf("all links = %d, want 7", got)
	}
	for moduleID, before := range raws {
		key := arcadeStateKey(moduleID, bot, chat)
		if after := harborLinkRaw(t, db, key); !bytes.Equal(after, before) {
			t.Fatalf("harborLinks wrote %s state", moduleID)
		}
	}

	blocked := arcadeParseDisabled([]string{"street"})
	if got := harborLinks(ctx, db, blocked, in); got != 6 {
		t.Fatalf("street-disabled links = %d, want 6", got)
	}
	if got := harborLinks(ctx, db, arcadeParseDisabled([]string{"all"}), in); got != 0 {
		t.Fatalf("all-disabled links = %d, want 0", got)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if got := harborLinks(canceled, db, arcadeDisabledSet{}, in); got != 0 {
		t.Fatalf("canceled links = %d, want 0", got)
	}
}

func TestHarborStartAppliesLinksOnceThroughHandle(t *testing.T) {
	ctx := context.Background()
	db := harborLinkTestStore(t)
	const bot, user = "pipe-bot", "pipe-user"
	now := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	chat := "pipe-chat"
	streetKey := arcadeStateKey("street", bot, chat)
	harborLinkSeed(t, db, bot, chat, "street", streetState{
		Version: streetStateVersion,
		Shops:   []streetShop{{Owner: streetOwner(Input{User: "shop-owner"}), Kind: 0}},
	})
	beforeStreet := harborLinkRaw(t, db, streetKey)

	if res, err := Handle(ctx, db, nil, bot, chat, user, "enter", "#雾港 入港 灯师", now); err != nil || res.Text == "" {
		t.Fatalf("enter harbor: res=%+v err=%v", res, err)
	}
	if res, err := Handle(ctx, db, nil, bot, chat, user, "start", "#雾港 启程", now.Add(time.Second)); err != nil ||
		!strings.Contains(res.Text, "街铺 +1油") {
		t.Fatalf("start harbor with street link: res=%+v err=%v", res, err)
	}
	if after := harborLinkRaw(t, db, streetKey); !bytes.Equal(after, beforeStreet) {
		t.Fatal("harbor start wrote street state")
	}
	env, err := arcadeLoadEnvelope(ctx, db, arcadeStateKey("harbor", bot, chat))
	if err != nil {
		t.Fatalf("load harbor envelope: %v", err)
	}
	var st harborState
	if err := json.Unmarshal(env.State, &st); err != nil {
		t.Fatalf("decode harbor state: %v", err)
	}
	p := st.Players[harborEntryKey(Input{User: user})]
	if p == nil || p.Oil != 9 || p.Cargo != 0 {
		t.Fatalf("linked start player = %+v, want oil=9 cargo=0", p)
	}

	disabledChat := "pipe-disabled-chat"
	harborLinkSeed(t, db, bot, disabledChat, "street", streetState{
		Version: streetStateVersion,
		Shops:   []streetShop{{Owner: streetOwner(Input{User: "shop-owner"}), Kind: 0}},
	})
	if _, err := Handle(ctx, db, []string{"street"}, bot, disabledChat, user, "enter-disabled", "#雾港 入港 灯师", now); err != nil {
		t.Fatalf("enter disabled harbor: %v", err)
	}
	if _, err := Handle(ctx, db, []string{"street"}, bot, disabledChat, user, "start-disabled", "#雾港 启程", now); err != nil {
		t.Fatalf("start disabled harbor: %v", err)
	}
	env, err = arcadeLoadEnvelope(ctx, db, arcadeStateKey("harbor", bot, disabledChat))
	if err != nil {
		t.Fatalf("load disabled harbor envelope: %v", err)
	}
	if err := json.Unmarshal(env.State, &st); err != nil {
		t.Fatalf("decode disabled harbor state: %v", err)
	}
	p = st.Players[harborEntryKey(Input{User: user})]
	if p == nil || p.Oil != 8 || p.Cargo != 0 {
		t.Fatalf("disabled link player = %+v, want oil=8 cargo=0", p)
	}
}

func TestHarborPreviewWhitelistAndDemoMap(t *testing.T) {
	ctx := context.Background()
	db := harborLinkTestStore(t)
	now := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	const bot, chat, user = "preview-bot", "preview-chat", "preview-user"

	allowed := []string{
		"#雾港", "#雾港 继续", "#雾港 档案", "#雾港 教学", "#雾港 地图",
		"#雾港 身份卡", "#雾港 回顾", "#雾港 帮助", "#身份卡", "#雾港地图", "#继续",
	}
	for _, query := range allowed {
		res, err := Preview(ctx, db, nil, bot, chat, user, query, now)
		if err != nil {
			t.Fatalf("preview %q: %v", query, err)
		}
		if strings.Contains(res.Text, previewDeniedText) {
			t.Fatalf("preview %q was denied: %q", query, res.Text)
		}
		if query == "#雾港 地图" || query == "#雾港地图" {
			if len(res.PNG) == 0 {
				t.Fatalf("preview %q missing demo map", query)
			}
			if _, err := png.Decode(bytes.NewReader(res.PNG)); err != nil {
				t.Fatalf("decode preview %q map: %v", query, err)
			}
		}
	}
	if raw := harborLinkRaw(t, db, arcadeStateKey("harbor", bot, chat)); len(raw) != 0 {
		t.Fatal("read-only harbor preview wrote archive")
	}

	for _, query := range []string{
		"#雾港 入港 灯师", "#雾港 启程", "#雾港 1", "#雾港 2", "#雾港 扎营",
		"#雾港 返航", "#雾港 接力", "#雾港 修灯", "#雾港 设置 夜蓝",
	} {
		res, err := Preview(ctx, db, nil, bot, chat, user, query, now)
		if err != nil || !strings.Contains(res.Text, "预览只读") {
			t.Fatalf("write preview %q = %+v err=%v", query, res, err)
		}
	}
}

func TestGazetteIncludesHarborProgressAndHonorsDisable(t *testing.T) {
	ctx := context.Background()
	db := harborLinkTestStore(t)
	now := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	const bot, chat, user = "gazette-bot", "gazette-chat", "gazette-user"
	if _, err := Handle(ctx, db, nil, bot, chat, user, "g-enter", "#雾港 入港 灯师", now); err != nil {
		t.Fatalf("seed harbor: %v", err)
	}
	page, err := Handle(ctx, db, nil, bot, chat, user, "g-page", "#街报", now)
	if err != nil || !strings.Contains(page.Text, "雾港：1位旅人") {
		t.Fatalf("gazette harbor progress missing: %q err=%v", page.Text, err)
	}
	disabled, err := Handle(ctx, db, []string{"harbor"}, bot, chat, user, "g-off", "#街报", now)
	if err != nil || strings.Contains(disabled.Text, "雾港：1位旅人") {
		t.Fatalf("disabled harbor leaked into gazette: %q err=%v", disabled.Text, err)
	}
}
