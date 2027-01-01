package arcade

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"lilith-bot/internal/store"
)

func trialRouteTestStore(t *testing.T) *store.Store {
	t.Helper()
	db, err := store.Open(t.TempDir()+"/trial-route.db", "trial-route-bot", store.OpenOptions{})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func trialRouteTestNow() time.Time {
	return time.Date(2026, 7, 8, 12, 0, 0, 0, arcadeShanghai())
}

func trialRouteTestKV(t *testing.T, db *store.Store, bot, chat string) (string, []byte) {
	t.Helper()
	key := arcadeStateKey("train", bot, chat)
	var raw []byte
	ok, err := db.GetKV(context.Background(), key, &raw)
	if err != nil || !ok {
		t.Fatalf("train envelope missing: ok=%v err=%v", ok, err)
	}
	return key, append([]byte(nil), raw...)
}

func trialRouteTestUnchanged(t *testing.T, db *store.Store, key string, before []byte) {
	t.Helper()
	var after []byte
	ok, err := db.GetKV(context.Background(), key, &after)
	if err != nil || !ok || !bytes.Equal(before, after) {
		t.Fatalf("train kv changed: ok=%v err=%v before=%d after=%d", ok, err, len(before), len(after))
	}
}

func TestTrainTrialRouteKeepsLiveGroupProgress(t *testing.T) {
	ctx := context.Background()
	db := trialRouteTestStore(t)
	now := trialRouteTestNow()
	if _, err := Handle(ctx, db, nil, "bot-a", "chat-a", "player", "live-start", "#末班车 每日", now); err != nil {
		t.Fatalf("start live daily: %v", err)
	}
	key, before := trialRouteTestKV(t, db, "bot-a", "chat-a")
	beforeEnv, err := arcadeLoadEnvelope(ctx, db, key)
	if err != nil || len(beforeEnv.State) == 0 {
		t.Fatalf("load live envelope: state=%d err=%v", len(beforeEnv.State), err)
	}
	res, err := Handle(ctx, db, nil, "bot-a", "chat-a", "player", "trial-key", "#末班车 试跑 123123", now)
	if err != nil {
		t.Fatalf("trial handle: %v", err)
	}
	if res.State != nil || len(res.PNG) != 0 ||
		!strings.Contains(res.Text, "排练室·末班车试跑") ||
		!strings.Contains(res.Text, "顺序 123123") ||
		!strings.Contains(res.Text, "不改动实局") {
		t.Fatalf("trial result = %#v", res)
	}
	trialRouteTestUnchanged(t, db, key, before)
	afterEnv, err := arcadeLoadEnvelope(ctx, db, key)
	if err != nil || !bytes.Equal(beforeEnv.State, afterEnv.State) ||
		len(beforeEnv.Receipts) != len(afterEnv.Receipts) {
		t.Fatalf("state or receipts changed: stateEq=%v receipts %d->%d err=%v",
			bytes.Equal(beforeEnv.State, afterEnv.State), len(beforeEnv.Receipts), len(afterEnv.Receipts), err)
	}
	if !Match("#末班车 试跑 123") {
		t.Fatal("Match rejected trial query")
	}
}

func TestTrainTrialRouteDisabledAndBadArgs(t *testing.T) {
	ctx := context.Background()
	db := trialRouteTestStore(t)
	now := trialRouteTestNow()
	if _, err := Handle(ctx, db, nil, "bot-a", "chat-a", "player", "live-start", "#末班车 每日", now); err != nil {
		t.Fatalf("start live daily: %v", err)
	}
	key, before := trialRouteTestKV(t, db, "bot-a", "chat-a")
	for _, tc := range []struct {
		disabled []string
		query    string
		want     string
	}{
		{[]string{"train"}, "#末班车 试跑 123", "暂未开放"},
		{[]string{"all"}, "#末班车 试跑 123", "暂未开放"},
		{nil, "#末班车 试跑 4", "试跑只接受"},
		{nil, "#末班车 试跑 0", "试跑只接受"},
		{nil, "#末班车 试跑 12a", "试跑只接受"},
		{nil, "#末班车 试跑 12345678912", "试跑只接受"},
		{nil, "#末班车 试跑 " + strings.Repeat("1", arcadeMaxArgsBytes+1), "参数太长"},
		{nil, "#末班车 试跑 " + strings.Repeat("1", arcadeMaxInputBytes), "输入太长"},
	} {
		res, err := Handle(ctx, db, tc.disabled, "bot-a", "chat-a", "player", "blocked-key", tc.query, now)
		if err != nil {
			t.Fatalf("handle %q: %v", tc.query, err)
		}
		if res.State != nil || !strings.Contains(res.Text, tc.want) {
			t.Fatalf("disabled/bad trial %q = %#v", tc.query, res)
		}
		trialRouteTestUnchanged(t, db, key, before)
	}
}

func TestTrainTrialRouteSharesPreviewImplementation(t *testing.T) {
	ctx := context.Background()
	db := trialRouteTestStore(t)
	now := trialRouteTestNow()
	if _, err := Handle(ctx, db, nil, "bot-a", "chat-a", "player", "live-start", "#末班车 每日", now); err != nil {
		t.Fatalf("start live daily: %v", err)
	}
	key, before := trialRouteTestKV(t, db, "bot-a", "chat-a")
	query := "#末班车 试跑 13231"
	handled, err := Handle(ctx, db, nil, "bot-a", "chat-a", "player", "trial-key", query, now)
	if err != nil {
		t.Fatalf("trial handle: %v", err)
	}
	previewed, err := Preview(ctx, db, nil, "bot-a", "chat-a", "player", query, now)
	if err != nil {
		t.Fatalf("trial preview: %v", err)
	}
	if handled.State != nil || previewed.State != nil ||
		handled.Text != previewed.Text || !bytes.Equal(handled.PNG, previewed.PNG) {
		t.Fatalf("handle and preview diverged:\nhandle=%#v\npreview=%#v", handled, previewed)
	}
	trialRouteTestUnchanged(t, db, key, before)
}
