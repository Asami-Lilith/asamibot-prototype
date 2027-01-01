package arcade

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lilith-bot/internal/store"
)

const (
	harborFlowBot  = "harbor-flow-bot"
	harborFlowChat = "harbor-flow-chat"
	harborFlowUser = "harbor-flow-user"
)

var harborFlowBase = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func harborFlowDB(t *testing.T, path string) *store.Store {
	t.Helper()
	db, err := store.Open(path, harborFlowBot, store.OpenOptions{})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	return db
}

func harborFlowCall(t *testing.T, db *store.Store, bot, chat, user, key, text string, n int) Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := Handle(ctx, db, nil, bot, chat, user, key, text,
		harborFlowBase.Add(time.Duration(n)*time.Second))
	if err != nil {
		t.Fatalf("handle %q: %v", text, err)
	}
	return res
}

func harborFlowEnvelope(t *testing.T, db *store.Store, bot, chat string) (arcadeEnvelope, []byte, []byte) {
	t.Helper()
	key := arcadeStateKey("harbor", bot, chat)
	var raw []byte
	ok, err := db.GetKV(context.Background(), key, &raw)
	if err != nil {
		t.Fatalf("get harbor envelope: %v", err)
	}
	if !ok || len(raw) == 0 {
		return arcadeEnvelope{Version: arcadeEnvelopeVersion}, nil, nil
	}
	if len(raw) > arcadeMaxEnvelopeSize {
		t.Fatalf("envelope bytes=%d, max=%d", len(raw), arcadeMaxEnvelopeSize)
	}
	var env arcadeEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("decode harbor envelope: %v", err)
	}
	if env.Version != arcadeEnvelopeVersion {
		t.Fatalf("envelope version=%d", env.Version)
	}
	if len(env.State) > arcadeMaxStateBytes {
		t.Fatalf("state bytes=%d, max=%d", len(env.State), arcadeMaxStateBytes)
	}
	state := append([]byte(nil), env.State...)
	return env, state, append([]byte(nil), raw...)
}

func harborFlowState(t *testing.T, db *store.Store, bot, chat string) harborState {
	t.Helper()
	_, rawState, _ := harborFlowEnvelope(t, db, bot, chat)
	var st harborState
	if len(rawState) > 0 {
		if err := json.Unmarshal(rawState, &st); err != nil {
			t.Fatalf("decode harbor state: %v", err)
		}
	}
	return st
}

func harborFlowMutate(t *testing.T, db *store.Store, bot, chat string, fn func(*harborState)) {
	t.Helper()
	key := arcadeStateKey("harbor", bot, chat)
	var raw []byte
	ok, err := db.GetKV(context.Background(), key, &raw)
	if err != nil || !ok {
		t.Fatalf("load state for mutation: ok=%v err=%v", ok, err)
	}
	var env arcadeEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("decode envelope for mutation: %v", err)
	}
	var st harborState
	if len(env.State) > 0 {
		if err := json.Unmarshal(env.State, &st); err != nil {
			t.Fatalf("decode state for mutation: %v", err)
		}
	}
	if st.Players == nil {
		st.Players = make(map[string]*harborPlayer)
	}
	fn(&st)
	env.State, err = json.Marshal(st)
	if err != nil {
		t.Fatalf("encode mutated state: %v", err)
	}
	if len(env.State) > arcadeMaxStateBytes {
		t.Fatalf("mutated state bytes=%d", len(env.State))
	}
	next, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("encode mutated envelope: %v", err)
	}
	if err := db.SetKV(context.Background(), key, next); err != nil {
		t.Fatalf("save mutated envelope: %v", err)
	}
}

func harborFlowPlayer(t *testing.T, db *store.Store, bot, chat, user string) harborPlayer {
	t.Helper()
	st := harborFlowState(t, db, bot, chat)
	key := harborEntryStorageKey(harborEntryKey(Input{Bot: bot, Chat: chat, User: user}))
	p := st.Players[key]
	if p == nil {
		t.Fatalf("missing harbor player %q in %d-player state", key, len(st.Players))
	}
	return *p
}

func harborFlowHealthy(t *testing.T, res Result, context string) {
	t.Helper()
	if strings.TrimSpace(res.Text) == "" {
		t.Fatalf("%s returned an empty reply", context)
	}
	if len(res.Text) > arcadeMaxOutputBytes {
		t.Fatalf("%s reply bytes=%d, max=%d", context, len(res.Text), arcadeMaxOutputBytes)
	}
	for _, broken := range []string{
		arcadePanicText, arcadeStateBad, arcadeStateLarge, arcadeStoreOff, arcadeSecondText,
	} {
		if res.Text == broken {
			t.Fatalf("%s returned failure reply: %s", context, res.Text)
		}
	}
}

func harborFlowRawState(t *testing.T, db *store.Store, bot, chat string) []byte {
	t.Helper()
	_, rawState, _ := harborFlowEnvelope(t, db, bot, chat)
	return rawState
}

func harborFlowCopyEnvelope(t *testing.T, db *store.Store, bot, srcChat, dstChat string) {
	t.Helper()
	_, _, rawEnvelope := harborFlowEnvelope(t, db, bot, srcChat)
	if len(rawEnvelope) == 0 {
		t.Fatalf("cannot copy empty harbor envelope from %q to %q", srcChat, dstChat)
	}
	key := arcadeStateKey("harbor", bot, dstChat)
	if err := db.SetKV(context.Background(), key, rawEnvelope); err != nil {
		t.Fatalf("copy harbor envelope to %q: %v", dstChat, err)
	}
}

func harborFlowClamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func harborFlowJobs() []string {
	return []string{"灯师", "信使", "潜客"}
}

func TestHarborFlowModuleContract(t *testing.T) {
	mod, ok := arcadeFindCommand("雾港")
	if !ok || mod.ID != "harbor" || mod.Run == nil {
		t.Fatalf("harbor module lookup: ok=%v id=%q run-nil=%v", ok, mod.ID, mod.Run == nil)
	}
	for _, command := range []string{"雾港", "身份卡", "雾港地图", "继续"} {
		if !arcadeModuleCommands(mod, command) {
			t.Fatalf("harbor module missing alias %q", command)
		}
	}
	if !mod.RenderBound {
		t.Fatal("harbor module must be render bound")
	}
}

func TestHarborFlowScenePureContract(t *testing.T) {
	for _, job := range harborFlowJobs() {
		for _, seedValue := range []uint64{1, 7, 42, 1<<63 + 9} {
			for _, theme := range []string{"夜蓝", "琥珀", "极简", "详细"} {
				p := harborPlayer{Job: job, Theme: theme, Step: 0, Oil: 8, Seed: seedValue}
				s := harborState{Players: map[string]*harborPlayer{"probe": &p}}
				beforeP, _ := json.Marshal(p)
				beforeS, _ := json.Marshal(s)
				preview, oilDelta, cargoDelta := harborScene(p, s, 0)
				afterP, _ := json.Marshal(p)
				afterS, _ := json.Marshal(s)
				if !bytes.Equal(beforeP, afterP) || !bytes.Equal(beforeS, afterS) {
					t.Fatalf("preview mutated input job=%s seed=%d", job, seedValue)
				}
				if oilDelta != 0 || cargoDelta != 0 {
					t.Fatalf("preview deltas=(%d,%d), want (0,0)", oilDelta, cargoDelta)
				}
				for _, want := range []string{"选项 1", "选项 2", "消耗：", "收益：", "风险："} {
					if !strings.Contains(preview, want) {
						t.Fatalf("preview missing %q for job=%s seed=%d: %s", want, job, seedValue, preview)
					}
				}
				for _, worldMap := range []bool{false, true} {
					beforeP, _ := json.Marshal(p)
					beforeS, _ := json.Marshal(s)
					card := harborCard(p, s, worldMap)
					afterP, _ := json.Marshal(p)
					afterS, _ := json.Marshal(s)
					if !bytes.Equal(beforeP, afterP) || !bytes.Equal(beforeS, afterS) {
						t.Fatalf("card mutated input job=%s seed=%d map=%v", job, seedValue, worldMap)
					}
					if len(card) < 8 || len(card) > arcadeMaxPNGSize ||
						!bytes.HasPrefix(card, []byte("\x89PNG\r\n\x1a\n")) {
						t.Fatalf("invalid card bytes job=%s seed=%d map=%v len=%d",
							job, seedValue, worldMap, len(card))
					}
				}
			}
		}
	}

	for _, job := range harborFlowJobs() {
		for _, seedValue := range []uint64{2, 19, 99} {
			for _, choice := range []int{1, 2} {
				p := harborPlayer{Job: job, Theme: "夜蓝", Step: 0, Oil: 8, Seed: seedValue}
				s := harborState{Players: map[string]*harborPlayer{"probe": &p}}
				for step := 0; step < 6; step++ {
					p.Step = step
					beforeP, _ := json.Marshal(p)
					beforeS, _ := json.Marshal(s)
					text, oilDelta, cargoDelta := harborScene(p, s, choice)
					afterP, _ := json.Marshal(p)
					afterS, _ := json.Marshal(s)
					if !bytes.Equal(beforeP, afterP) || !bytes.Equal(beforeS, afterS) {
						t.Fatalf("scene mutated input job=%s step=%d", job, step)
					}
					if text == "" {
						t.Fatalf("empty scene text job=%s step=%d", job, step)
					}
					if oilDelta < -2 || cargoDelta < -2 {
						t.Fatalf("consumption exceeds 2 job=%s step=%d deltas=(%d,%d)",
							job, step, oilDelta, cargoDelta)
					}
					p.Oil += oilDelta
					p.Cargo += cargoDelta
				}
				p.Step = 6
				text, oilDelta, cargoDelta := harborScene(p, s, choice)
				if text == "" || oilDelta != 0 || cargoDelta != 0 {
					t.Fatalf("finished scene invalid job=%s choice=%d", job, choice)
				}
				if ending := strings.TrimSpace(harborEnding(p, s)); ending == "" {
					t.Fatalf("empty ending job=%s seed=%d", job, seedValue)
				}
			}
		}
	}
}

func TestHarborFlowOpeningLinkedSupplyOnlyOnce(t *testing.T) {
	db := harborFlowDB(t, ":memory:")
	defer db.Close()
	bot, chat, user := harborFlowBot, "opening-links-chat", "opening-links-user"
	harborFlowCall(t, db, bot, chat, user, "", "#雾港 入港 灯师", 1)
	mod, ok := arcadeFindCommand("雾港")
	if !ok || mod.ID != "harbor" {
		t.Fatal("harbor module unavailable for linked opening test")
	}
	in := Input{
		Command: "雾港", Args: "启程", Bot: bot, Chat: chat, User: user,
		Now: harborFlowBase.Add(2 * time.Second), HarborLinks: 1 | 2 | 4,
	}
	res, err := arcadeExecuteModule(context.Background(), db, mod, in)
	if err != nil {
		t.Fatalf("linked start: %v", err)
	}
	harborFlowHealthy(t, res, "linked start")
	p := harborFlowPlayer(t, db, bot, chat, user)
	if p.Step != 0 || p.Oil != 10 || p.Cargo != 1 {
		t.Fatalf("linked opening supply oil=%d cargo=%d, want 10/1", p.Oil, p.Cargo)
	}
	harborFlowCall(t, db, bot, chat, user, "", "#雾港 返航", 3)
	in.Now = harborFlowBase.Add(4 * time.Second)
	res, err = arcadeExecuteModule(context.Background(), db, mod, in)
	if err != nil {
		t.Fatalf("second linked start: %v", err)
	}
	harborFlowHealthy(t, res, "second linked start")
	p = harborFlowPlayer(t, db, bot, chat, user)
	if p.Step != 0 || p.Oil != 8 || p.Cargo != 0 || p.Runs != 0 {
		t.Fatalf("repeat linked supply state=%+v", p)
	}
	harborFlowCall(t, db, bot, chat, user, "", "#雾港 1", 5)
	p = harborFlowPlayer(t, db, bot, chat, user)
	if p.Step != 1 {
		t.Fatalf("choice after second linked start left step=%d", p.Step)
	}
}

func TestHarborFlowReadOnlyCommands(t *testing.T) {
	path := filepath.Join(t.TempDir(), "readonly.db")
	db := harborFlowDB(t, path)
	defer db.Close()
	bot, chat, user := harborFlowBot, "readonly-chat", "readonly-user"
	for i, text := range []string{"#雾港", "#雾港 继续", "#雾港 档案", "#雾港 教学",
		"#雾港 地图", "#雾港 身份卡", "#雾港 回顾", "#雾港 帮助"} {
		harborFlowCall(t, db, bot, chat, user, "", text, i)
		env, _, _ := harborFlowEnvelope(t, db, bot, chat)
		if len(env.State) != 0 {
			t.Fatalf("read-only command %q created state: %s", text, env.State)
		}
	}
}

func TestHarborFlowReadOnlyPreservesActiveState(t *testing.T) {
	db := harborFlowDB(t, filepath.Join(t.TempDir(), "readonly-active.db"))
	defer db.Close()
	bot, chat, user := harborFlowBot, "readonly-active-chat", "readonly-active-user"
	harborFlowCall(t, db, bot, chat, user, "", "#雾港 入港 潜客", 1)
	harborFlowCall(t, db, bot, chat, user, "", "#雾港 启程", 2)
	harborFlowCall(t, db, bot, chat, user, "", "#雾港 1", 3)
	before := harborFlowRawState(t, db, bot, chat)
	if len(before) == 0 {
		t.Fatal("active state missing before read-only checks")
	}
	commands := []string{
		"#雾港", "#雾港 继续", "#继续", "#雾港 档案", "#雾港 教学",
		"#雾港 地图", "#雾港地图", "#雾港 身份卡", "#身份卡", "#雾港 回顾", "#雾港 帮助",
	}
	for i, text := range commands {
		res := harborFlowCall(t, db, bot, chat, user, "", text, 10+i)
		harborFlowHealthy(t, res, text)
		after := harborFlowRawState(t, db, bot, chat)
		if !bytes.Equal(before, after) {
			t.Fatalf("read-only %q changed state:\nbefore=%s\nafter=%s", text, before, after)
		}
	}
	p := harborFlowPlayer(t, db, bot, chat, user)
	if p.Step != 1 || p.Oil <= 0 || p.Oil > harborEntryMaxOil {
		t.Fatalf("active state invalid after read-only checks: step=%d oil=%d", p.Step, p.Oil)
	}
}

func TestHarborFlowEntryPersistsThroughStoreReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reopen.db")
	db := harborFlowDB(t, path)
	bot, chat, user := harborFlowBot, "reopen-chat", "reopen-user"
	res := harborFlowCall(t, db, bot, chat, user, "", "#雾港 入港 信使", 1)
	if strings.TrimSpace(res.Text) == "" {
		t.Fatal("empty entry reply")
	}
	beforeEnv, _, _ := harborFlowEnvelope(t, db, bot, chat)
	if len(beforeEnv.State) == 0 {
		t.Fatal("entry did not persist state")
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}
	db = harborFlowDB(t, path)
	defer db.Close()
	p := harborFlowPlayer(t, db, bot, chat, user)
	if p.Job != "信使" {
		t.Fatalf("job after reopen=%q, want 信使", p.Job)
	}
	res = harborFlowCall(t, db, bot, chat, user, "", "#雾港 启程", 2)
	if !strings.Contains(res.Text, "雾港") {
		t.Fatalf("unexpected start reply: %q", res.Text)
	}
	p = harborFlowPlayer(t, db, bot, chat, user)
	if p.Step != 0 || p.Oil != 8 || p.Cargo != 0 {
		t.Fatalf("after start step=%d oil=%d cargo=%d", p.Step, p.Oil, p.Cargo)
	}
}

func TestHarborFlowMidrunStoreReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "midrun-reopen.db")
	db := harborFlowDB(t, path)
	bot, chat, user := harborFlowBot, "midrun-reopen-chat", "midrun-reopen-user"
	harborFlowCall(t, db, bot, chat, user, "", "#雾港 入港 潜客", 1)
	harborFlowMutate(t, db, bot, chat, func(st *harborState) {
		key := harborEntryStorageKey(harborEntryKey(Input{Bot: bot, Chat: chat, User: user}))
		st.Players[key].Seed = 0x123456789abcdef
	})
	harborFlowCall(t, db, bot, chat, user, "", "#雾港 启程", 2)
	harborFlowCall(t, db, bot, chat, user, "", "#雾港 1", 3)
	harborFlowCall(t, db, bot, chat, user, "", "#雾港 2", 4)
	beforeRaw := harborFlowRawState(t, db, bot, chat)
	before := harborFlowPlayer(t, db, bot, chat, user)
	if before.Step != 2 || before.Seed != 0x123456789abcdef || before.Oil <= 0 {
		t.Fatalf("midrun fixture state=%+v", before)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close midrun store: %v", err)
	}
	db = harborFlowDB(t, path)
	defer db.Close()
	afterRaw := harborFlowRawState(t, db, bot, chat)
	after := harborFlowPlayer(t, db, bot, chat, user)
	if !bytes.Equal(beforeRaw, afterRaw) {
		t.Fatalf("midrun reopen mismatch before=%+v after=%+v", before, after)
	}
	harborFlowCall(t, db, bot, chat, user, "", "#雾港 返航", 5)
	settled := harborFlowPlayer(t, db, bot, chat, user)
	if settled.Step != 6 || settled.Cargo != 0 || settled.Runs != 1 || settled.Bank != before.Cargo {
		t.Fatalf("midrun settle after reopen state=%+v", settled)
	}
	harborFlowCall(t, db, bot, chat, user, "", "#雾港 启程", 6)
	restarted := harborFlowPlayer(t, db, bot, chat, user)
	if restarted.Step != 0 || restarted.Oil != 8 || restarted.Cargo != 0 ||
		restarted.Seed != before.Seed || restarted.Runs != 1 || restarted.Job != "潜客" {
		t.Fatalf("midrun restart after reopen state=%+v", restarted)
	}
}

func TestHarborFlowDuplicateKeyAfterReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "duplicate-key.db")
	db := harborFlowDB(t, path)
	bot, chat, user := harborFlowBot, "duplicate-key-chat", "duplicate-key-user"
	harborFlowCall(t, db, bot, chat, user, "", "#雾港 入港 灯师", 1)
	harborFlowCall(t, db, bot, chat, user, "", "#雾港 启程", 2)
	key := "duplicate-action-key"
	first := harborFlowCall(t, db, bot, chat, user, key, "#雾港 1", 3)
	harborFlowHealthy(t, first, "first keyed action")
	firstRaw := harborFlowRawState(t, db, bot, chat)
	firstPlayer := harborFlowPlayer(t, db, bot, chat, user)
	if err := db.Close(); err != nil {
		t.Fatalf("close duplicate-key store: %v", err)
	}
	db = harborFlowDB(t, path)
	defer db.Close()

	replay := harborFlowCall(t, db, bot, chat, user, key, "#雾港 1", 4)
	if replay.Text != first.Text {
		t.Fatalf("duplicate key reply mismatch:\nfirst=%q\nreplay=%q", first.Text, replay.Text)
	}
	if raw := harborFlowRawState(t, db, bot, chat); !bytes.Equal(firstRaw, raw) {
		t.Fatal("duplicate key changed persisted state")
	}
	wrongPayload := harborFlowCall(t, db, bot, chat, user, key, "#雾港 返航", 5)
	if wrongPayload.Text != first.Text {
		t.Fatalf("duplicate key with new payload was not replayed: %q", wrongPayload.Text)
	}
	if raw := harborFlowRawState(t, db, bot, chat); !bytes.Equal(firstRaw, raw) {
		t.Fatal("duplicate key replay with new payload changed state")
	}
	next := harborFlowCall(t, db, bot, chat, user, key+"-next", "#雾港 2", 6)
	harborFlowHealthy(t, next, "fresh keyed action")
	nextPlayer := harborFlowPlayer(t, db, bot, chat, user)
	if nextPlayer.Step != firstPlayer.Step+1 {
		t.Fatalf("fresh key did not execute: before=%d after=%d", firstPlayer.Step, nextPlayer.Step)
	}
}

func TestHarborFlowOutOfOrderInput(t *testing.T) {
	db := harborFlowDB(t, filepath.Join(t.TempDir(), "out-of-order.db"))
	defer db.Close()
	bot, chat, user := harborFlowBot, "out-of-order-chat", "out-of-order-user"
	noProfile := []string{
		"#雾港 启程", "#雾港 1", "#雾港 2", "#雾港 扎营", "#雾港 返航",
		"#雾港 接力", "#雾港 修灯", "#雾港 设置 琥珀",
	}
	for i, text := range noProfile {
		res := harborFlowCall(t, db, bot, chat, user, "", text, i)
		harborFlowHealthy(t, res, text)
		if raw := harborFlowRawState(t, db, bot, chat); len(raw) != 0 {
			t.Fatalf("command %q before 入港 created state: %s", text, raw)
		}
	}

	harborFlowCall(t, db, bot, chat, user, "", "#雾港 入港 灯师", 20)
	beforeStart := harborFlowRawState(t, db, bot, chat)
	for i, text := range []string{"#雾港 1", "#雾港 2", "#雾港 扎营", "#雾港 返航", "#雾港 接力"} {
		res := harborFlowCall(t, db, bot, chat, user, "", text, 21+i)
		harborFlowHealthy(t, res, text)
		if raw := harborFlowRawState(t, db, bot, chat); !bytes.Equal(beforeStart, raw) {
			t.Fatalf("command %q before 启程 changed state: before=%s after=%s", text, beforeStart, raw)
		}
	}

	harborFlowCall(t, db, bot, chat, user, "", "#雾港 启程", 30)
	started := harborFlowRawState(t, db, bot, chat)
	for i, text := range []string{"#雾港 启程", "#雾港 1 2", "#雾港 2 1", "#雾港 3", "#雾港 未知指令"} {
		res := harborFlowCall(t, db, bot, chat, user, "", text, 31+i)
		harborFlowHealthy(t, res, text)
		if raw := harborFlowRawState(t, db, bot, chat); !bytes.Equal(started, raw) {
			t.Fatalf("invalid/repeated command %q changed active state", text)
		}
	}
	res := harborFlowCall(t, db, bot, chat, user, "", "#雾港 1", 40)
	harborFlowHealthy(t, res, "valid choice 1")
	p := harborFlowPlayer(t, db, bot, chat, user)
	if p.Step != 1 {
		t.Fatalf("valid choice after out-of-order inputs left step=%d, want 1", p.Step)
	}

	harborFlowCall(t, db, bot, chat, user, "", "#雾港 返航", 41)
	returned := harborFlowRawState(t, db, bot, chat)
	for i, text := range []string{"#雾港 1", "#雾港 2", "#雾港 扎营", "#雾港 接力", "#雾港 返航"} {
		res := harborFlowCall(t, db, bot, chat, user, "", text, 42+i)
		harborFlowHealthy(t, res, text)
		if raw := harborFlowRawState(t, db, bot, chat); !bytes.Equal(returned, raw) {
			t.Fatalf("command %q after return changed settled state", text)
		}
	}
	harborFlowCall(t, db, bot, chat, user, "", "#雾港 启程", 50)
	p = harborFlowPlayer(t, db, bot, chat, user)
	if p.Step != 0 || p.Oil != 8 || p.Cargo != 0 {
		t.Fatalf("restart after out-of-order flow: step=%d oil=%d cargo=%d", p.Step, p.Oil, p.Cargo)
	}
}

func TestHarborFlowCampAndRelaySupply(t *testing.T) {
	db := harborFlowDB(t, filepath.Join(t.TempDir(), "camp-relay.db"))
	defer db.Close()
	bot, chat, user := harborFlowBot, "camp-relay-chat", "camp-relay-user"
	harborFlowCall(t, db, bot, chat, user, "", "#雾港 入港 信使", 1)
	harborFlowCall(t, db, bot, chat, user, "", "#雾港 启程", 2)
	key := harborEntryStorageKey(harborEntryKey(Input{Bot: bot, Chat: chat, User: user}))

	harborFlowMutate(t, db, bot, chat, func(st *harborState) {
		p := st.Players[key]
		p.Oil = 12
		st.Relay = 1
	})
	beforeFullCamp := harborFlowRawState(t, db, bot, chat)
	res := harborFlowCall(t, db, bot, chat, user, "", "#雾港 扎营", 2)
	harborFlowHealthy(t, res, "camp at full oil")
	if raw := harborFlowRawState(t, db, bot, chat); !bytes.Equal(beforeFullCamp, raw) {
		t.Fatal("camp at full oil consumed state or camp allowance")
	}
	beforeRelay := harborFlowRawState(t, db, bot, chat)
	res = harborFlowCall(t, db, bot, chat, user, "", "#雾港 接力", 3)
	harborFlowHealthy(t, res, "relay at full oil")
	if raw := harborFlowRawState(t, db, bot, chat); !bytes.Equal(beforeRelay, raw) {
		t.Fatal("relay consumed supply at full oil")
	}

	harborFlowMutate(t, db, bot, chat, func(st *harborState) {
		st.Players[key].Oil = 6
	})
	res = harborFlowCall(t, db, bot, chat, user, "", "#雾港 接力", 4)
	harborFlowHealthy(t, res, "relay supply")
	st := harborFlowState(t, db, bot, chat)
	if st.Relay != 0 || st.Players[key].Oil != 8 {
		t.Fatalf("relay result relay=%d oil=%d, want 0/8", st.Relay, st.Players[key].Oil)
	}
	afterRelay := harborFlowRawState(t, db, bot, chat)
	res = harborFlowCall(t, db, bot, chat, user, "", "#雾港 接力", 5)
	harborFlowHealthy(t, res, "second relay")
	if raw := harborFlowRawState(t, db, bot, chat); !bytes.Equal(afterRelay, raw) {
		t.Fatal("second relay in one run changed state")
	}

	harborFlowCall(t, db, bot, chat, user, "", "#雾港 1", 6)
	harborFlowCall(t, db, bot, chat, user, "", "#雾港 返航", 7)
	st = harborFlowState(t, db, bot, chat)
	if st.Relay != 1 || st.Players[key].Step != 6 {
		t.Fatalf("safe return did not bank relay: relay=%d step=%d", st.Relay, st.Players[key].Step)
	}
	harborFlowCall(t, db, bot, chat, user, "", "#雾港 启程", 8)
	harborFlowMutate(t, db, bot, chat, func(st *harborState) {
		st.Players[key].Oil = 5
	})
	res = harborFlowCall(t, db, bot, chat, user, "", "#雾港 扎营", 9)
	harborFlowHealthy(t, res, "camp")
	p := harborFlowPlayer(t, db, bot, chat, user)
	if p.Oil != 7 || p.Step != 0 {
		t.Fatalf("camp oil=%d step=%d, want 7/0", p.Oil, p.Step)
	}
	afterCamp := harborFlowRawState(t, db, bot, chat)
	res = harborFlowCall(t, db, bot, chat, user, "", "#雾港 扎营", 10)
	harborFlowHealthy(t, res, "second camp")
	if raw := harborFlowRawState(t, db, bot, chat); !bytes.Equal(afterCamp, raw) {
		t.Fatal("second camp in one run changed state")
	}
}

func TestHarborFlowOilExhaustionAndRescue(t *testing.T) {
	db := harborFlowDB(t, filepath.Join(t.TempDir(), "oil-rescue.db"))
	defer db.Close()
	bot, chat, user := harborFlowBot, "oil-rescue-chat", "oil-rescue-user"
	key := harborEntryStorageKey(harborEntryKey(Input{Bot: bot, Chat: chat, User: user}))

	harborFlowCall(t, db, bot, chat, user, "", "#雾港 入港 灯师", 1)
	harborFlowCall(t, db, bot, chat, user, "", "#雾港 启程", 2)
	harborFlowMutate(t, db, bot, chat, func(st *harborState) {
		st.Relay = 2
	})

	var (
		job    string
		seedV  uint64
		step   int
		choice int
		cost   int
		gain   int
	)
	found := false
	for _, candidateJob := range harborFlowJobs() {
		for _, candidateSeed := range []uint64{3, 29, 101, 777} {
			for candidateStep := 1; candidateStep < 6 && !found; candidateStep++ {
				harborFlowMutate(t, db, bot, chat, func(st *harborState) {
					p := st.Players[key]
					p.Job, p.Seed, p.Step, p.Oil, p.Cargo = candidateJob, candidateSeed, candidateStep, 1, 3
				})
				st := harborFlowState(t, db, bot, chat)
				for candidateChoice := 1; candidateChoice <= 2; candidateChoice++ {
					_, oilDelta, cargoDelta := harborScene(*st.Players[key], st, candidateChoice)
					if oilDelta < 0 {
						job, seedV, step, choice, found = candidateJob, candidateSeed, candidateStep, candidateChoice, true
						cost, gain = oilDelta, cargoDelta
						break
					}
				}
			}
			if found {
				break
			}
		}
		if found {
			break
		}
	}
	if !found {
		t.Fatal("no negative-oil scene choice found")
	}

	harborFlowMutate(t, db, bot, chat, func(st *harborState) {
		p := st.Players[key]
		p.Job, p.Seed, p.Step, p.Oil, p.Cargo = job, seedV, step, 1, 3
	})
	res := harborFlowCall(t, db, bot, chat, user, "", fmt.Sprintf("#雾港 %d", choice), 3)
	harborFlowHealthy(t, res, "oil exhaustion")
	st := harborFlowState(t, db, bot, chat)
	p := st.Players[key]
	expectedBank := (3 + gain) / 2
	if cost >= 0 || expectedBank <= 0 {
		t.Fatalf("invalid rescue probe deltas=(%d,%d)", cost, gain)
	}
	if p.Step != 6 || p.Oil != 0 || p.Cargo != 0 || p.Runs != 1 || p.Bank != expectedBank {
		t.Fatalf("rescue state step=%d oil=%d cargo=%d runs=%d bank=%d",
			p.Step, p.Oil, p.Cargo, p.Runs, p.Bank)
	}
	if st.Relay != 2 {
		t.Fatalf("rescue changed relay to %d, want 2", st.Relay)
	}
	harborFlowCall(t, db, bot, chat, user, "", "#雾港 启程", 4)
	restarted := harborFlowPlayer(t, db, bot, chat, user)
	if restarted.Step != 0 || restarted.Oil != 8 || restarted.Cargo != 0 || restarted.Runs != 1 {
		t.Fatalf("restart after rescue step=%d oil=%d cargo=%d runs=%d",
			restarted.Step, restarted.Oil, restarted.Cargo, restarted.Runs)
	}

	harborFlowMutate(t, db, bot, chat, func(st *harborState) {
		q := st.Players[key]
		q.Step, q.Oil, q.Cargo = 2, 0, 5
	})
	res = harborFlowCall(t, db, bot, chat, user, "", "#雾港 启程", 5)
	harborFlowHealthy(t, res, "start with empty oil")
	st = harborFlowState(t, db, bot, chat)
	p = st.Players[key]
	if p.Step != 6 || p.Oil != 0 || p.Cargo != 0 || p.Runs != 2 || p.Bank != expectedBank+2 {
		t.Fatalf("zero-oil settlement step=%d oil=%d cargo=%d runs=%d bank=%d",
			p.Step, p.Oil, p.Cargo, p.Runs, p.Bank)
	}
	if st.Relay != 2 {
		t.Fatalf("zero-oil rescue changed relay to %d", st.Relay)
	}
	harborFlowCall(t, db, bot, chat, user, "", "#雾港 启程", 6)
	harborFlowMutate(t, db, bot, chat, func(st *harborState) {
		q := st.Players[key]
		q.Step, q.Oil, q.Cargo = 3, 0, 4
	})
	res = harborFlowCall(t, db, bot, chat, user, "", "#雾港 返航", 7)
	harborFlowHealthy(t, res, "return with empty oil")
	st = harborFlowState(t, db, bot, chat)
	p = st.Players[key]
	if p.Step != 6 || p.Oil != 0 || p.Cargo != 0 || p.Runs != 3 || p.Bank != expectedBank+4 {
		t.Fatalf("empty-oil return state step=%d oil=%d cargo=%d runs=%d bank=%d",
			p.Step, p.Oil, p.Cargo, p.Runs, p.Bank)
	}
	if st.Relay != 2 {
		t.Fatalf("empty-oil return changed relay to %d", st.Relay)
	}
	harborFlowCall(t, db, bot, chat, user, "", "#雾港 启程", 8)
	restarted = harborFlowPlayer(t, db, bot, chat, user)
	if restarted.Step != 0 || restarted.Oil != 8 || restarted.Runs != 3 {
		t.Fatalf("restart after empty-oil return state=%+v", restarted)
	}
}

func TestHarborFlowAllJobsAllPathsMultipleSeeds(t *testing.T) {
	db := harborFlowDB(t, ":memory:")
	defer db.Close()
	bot := harborFlowBot
	seeds := []uint64{1, 42, 0x9e3779b97f4a7c15}
	paths := 0

	for jobIndex, job := range harborFlowJobs() {
		covered := make([]int, 6)
		for mask := 0; mask < 1<<6; mask++ {
			for seedIndex, seedValue := range seeds {
				paths++
				chat := fmt.Sprintf("all-%d-%02d-%d", jobIndex, mask, seedIndex)
				probeChat := chat + "-probe"
				user := fmt.Sprintf("all-user-%d-%02d-%d", jobIndex, mask, seedIndex)
				text := "#雾港 入港 " + job
				harborFlowHealthy(t, harborFlowCall(t, db, bot, chat, user, "", text, paths), text)
				key := harborEntryStorageKey(harborEntryKey(Input{Bot: bot, Chat: chat, User: user}))
				harborFlowMutate(t, db, bot, chat, func(st *harborState) {
					st.Players[key].Seed = seedValue
				})
				res := harborFlowCall(t, db, bot, chat, user, "", "#雾港 启程", paths+1)
				harborFlowHealthy(t, res, "启程")
				started := harborFlowPlayer(t, db, bot, chat, user)
				if started.Job != job || started.Seed != seedValue ||
					started.Step != 0 || started.Oil != 8 || started.Cargo != 0 {
					t.Fatalf("path start job=%s seed=%d mask=%d state=%+v",
						job, seedValue, mask, started)
				}

				harborFlowCopyEnvelope(t, db, bot, chat, probeChat)
				res = harborFlowCall(t, db, bot, probeChat, user, "", "#雾港 返航", paths+100)
				harborFlowHealthy(t, res, "probe step-0 返航")
				zeroReturned := harborFlowState(t, db, bot, probeChat)
				zeroPlayer := zeroReturned.Players[key]
				if zeroPlayer == nil || zeroPlayer.Step != 6 || zeroPlayer.Cargo != 0 ||
					zeroPlayer.Runs != 0 || zeroPlayer.Bank != 0 || zeroReturned.Relay != 0 {
					t.Fatalf("step-0 return mismatch job=%s mask=%02x seed=%d state=%+v relay=%d",
						job, mask, seedValue, zeroPlayer, zeroReturned.Relay)
				}
				res = harborFlowCall(t, db, bot, probeChat, user, "", "#雾港 启程", paths+101)
				harborFlowHealthy(t, res, "probe step-0 启程")
				zeroRestart := harborFlowPlayer(t, db, bot, probeChat, user)
				if zeroRestart.Step != 0 || zeroRestart.Oil != 8 || zeroRestart.Cargo != 0 ||
					zeroRestart.Runs != 0 || zeroRestart.Seed != seedValue || zeroRestart.Job != job {
					t.Fatalf("step-0 restart mismatch job=%s mask=%02x seed=%d state=%+v",
						job, mask, seedValue, zeroRestart)
				}
				covered[0]++

				for step := 0; step < 6; step++ {
					beforeEnv, _, _ := harborFlowEnvelope(t, db, bot, chat)
					stBefore := harborEntryDecode(beforeEnv.State, key)
					pBefore := stBefore.Players[key]
					if pBefore == nil {
						t.Fatalf("path job=%s mask=%02x seed=%d missing player at step %d",
							job, mask, seedValue, step)
					}
					choice := 1 + ((mask >> step) & 1)
					_, oilDelta, cargoDelta := harborScene(*pBefore, stBefore, choice)
					if oilDelta < -2 || cargoDelta < -2 {
						t.Fatalf("path job=%s mask=%02x seed=%d step=%d delta=(%d,%d)",
							job, mask, seedValue, step, oilDelta, cargoDelta)
					}
					text = fmt.Sprintf("#雾港 %d", choice)
					res = harborFlowCall(t, db, bot, chat, user, "", text, paths+step+2)
					harborFlowHealthy(t, res, text)
					afterEnv, _, _ := harborFlowEnvelope(t, db, bot, chat)
					stAfter := harborEntryDecode(afterEnv.State, key)
					pAfter := stAfter.Players[key]
					if pAfter == nil {
						t.Fatalf("path job=%s mask=%02x seed=%d lost player after step %d",
							job, mask, seedValue, step)
					}

					expectedOil := harborFlowClamp(pBefore.Oil+oilDelta, 0, harborEntryMaxOil)
					expectedCargo := harborFlowClamp(pBefore.Cargo+cargoDelta, 0, harborEntryMaxCargo)
					if expectedOil <= 0 {
						expectedBank := pBefore.Bank + expectedCargo/2
						if pAfter.Step != 6 || pAfter.Oil != 0 || pAfter.Cargo != 0 ||
							pAfter.Runs != pBefore.Runs+1 || pAfter.Bank != expectedBank ||
							stAfter.Relay != stBefore.Relay {
							t.Fatalf("rescue mismatch job=%s mask=%02x seed=%d step=%d before=%+v after=%+v relay=%d/%d",
								job, mask, seedValue, step, *pBefore, *pAfter, stBefore.Relay, stAfter.Relay)
						}
						break
					}

					nextStep := pBefore.Step + 1
					if nextStep == 6 {
						expectedBank := pBefore.Bank + expectedCargo
						if pAfter.Step != 6 || pAfter.Oil != expectedOil || pAfter.Cargo != 0 ||
							pAfter.Runs != pBefore.Runs+1 || pAfter.Bank != expectedBank ||
							stAfter.Relay != harborFlowClamp(stBefore.Relay+1, 0, harborEntryMaxRelay) {
							t.Fatalf("completion mismatch job=%s mask=%02x seed=%d before=%+v after=%+v",
								job, mask, seedValue, *pBefore, *pAfter)
						}
						break
					}

					if pAfter.Step != nextStep || pAfter.Oil != expectedOil ||
						pAfter.Cargo != expectedCargo || pAfter.Runs != pBefore.Runs ||
						pAfter.Bank != pBefore.Bank || stAfter.Relay != stBefore.Relay {
						t.Fatalf("step mismatch job=%s mask=%02x seed=%d step=%d before=%+v after=%+v",
							job, mask, seedValue, step, *pBefore, *pAfter)
					}

					harborFlowCopyEnvelope(t, db, bot, chat, probeChat)
					res = harborFlowCall(t, db, bot, probeChat, user, "", "#雾港 返航", paths+step+10)
					harborFlowHealthy(t, res, "probe 返航")
					probeAfterReturn := harborFlowState(t, db, bot, probeChat)
					returned := probeAfterReturn.Players[key]
					if returned == nil {
						t.Fatal("probe return lost player")
					}
					expectedBank := pAfter.Bank + pAfter.Cargo
					if returned.Step != 6 || returned.Cargo != 0 ||
						returned.Bank != expectedBank || returned.Runs != pAfter.Runs+1 ||
						probeAfterReturn.Relay != harborFlowClamp(stAfter.Relay+1, 0, harborEntryMaxRelay) {
						t.Fatalf("probe return mismatch job=%s mask=%02x seed=%d step=%d state=%+v relay=%d",
							job, mask, seedValue, pAfter.Step, *returned, probeAfterReturn.Relay)
					}
					res = harborFlowCall(t, db, bot, probeChat, user, "", "#雾港 启程", paths+step+20)
					harborFlowHealthy(t, res, "probe 启程")
					restarted := harborFlowPlayer(t, db, bot, probeChat, user)
					if restarted.Step != 0 || restarted.Oil != 8 || restarted.Cargo != 0 ||
						restarted.Bank != expectedBank || restarted.Runs != returned.Runs ||
						restarted.Seed != seedValue || restarted.Job != job {
						t.Fatalf("probe restart mismatch job=%s mask=%02x seed=%d state=%+v",
							job, mask, seedValue, restarted)
					}
					covered[pAfter.Step]++
				}

				settled := harborFlowPlayer(t, db, bot, chat, user)
				if settled.Step != 6 || settled.Cargo != 0 {
					t.Fatalf("path did not settle job=%s mask=%02x seed=%d state=%+v",
						job, mask, seedValue, settled)
				}
				settledRaw := harborFlowRawState(t, db, bot, chat)
				res = harborFlowCall(t, db, bot, chat, user, "", "#雾港 返航", paths+30)
				harborFlowHealthy(t, res, "settled 返航")
				if raw := harborFlowRawState(t, db, bot, chat); !bytes.Equal(settledRaw, raw) {
					t.Fatalf("返航 after settlement changed state job=%s mask=%02x seed=%d",
						job, mask, seedValue)
				}
				res = harborFlowCall(t, db, bot, chat, user, "", "#雾港 启程", paths+31)
				harborFlowHealthy(t, res, "path 启程")
				res = harborFlowCall(t, db, bot, chat, user, "", "#雾港 1", paths+32)
				harborFlowHealthy(t, res, "post-restart choice")
				replayed := harborFlowPlayer(t, db, bot, chat, user)
				if replayed.Step != 1 || replayed.Oil <= 0 {
					t.Fatalf("post-restart action did not advance job=%s mask=%02x seed=%d state=%+v",
						job, mask, seedValue, replayed)
				}
			}
		}
		for step := 0; step <= 5; step++ {
			if covered[step] == 0 {
				t.Fatalf("job=%s had no reachable midstate Step=%d", job, step)
			}
		}
	}
	if paths != 3*64*len(seeds) {
		t.Fatalf("paths=%d, want %d", paths, 3*64*len(seeds))
	}
}

func TestHarborFlowCapacityStateBoundAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "capacity-bound.db")
	db := harborFlowDB(t, path)
	bot, chat := harborFlowBot, "capacity-chat"
	jobs := harborFlowJobs()
	users := make([]string, harborEntryCapacity+4)
	for i := range users {
		users[i] = fmt.Sprintf("capacity-user-%02d-%s", i, strings.Repeat("x", 48))
	}
	for i, user := range users {
		job := jobs[i%len(jobs)]
		text := "#雾港 入港 " + job
		res := harborFlowCall(t, db, bot, chat, user, "", text, i+1)
		harborFlowHealthy(t, res, text)
		st := harborFlowState(t, db, bot, chat)
		want := i + 1
		if want > harborEntryCapacity {
			want = harborEntryCapacity
		}
		if len(st.Players) != want {
			t.Fatalf("entry %d player count=%d, want %d", i, len(st.Players), want)
		}
		key := harborEntryStorageKey(harborEntryKey(Input{Bot: bot, Chat: chat, User: user}))
		p := st.Players[key]
		if i < harborEntryCapacity {
			if p == nil || p.Job != job {
				t.Fatalf("entry %d player=%+v, want job %s", i, p, job)
			}
		} else if p != nil {
			t.Fatalf("overflow user %d was added past capacity", i)
		}
	}

	beforeOverwrite := harborFlowRawState(t, db, bot, chat)
	res := harborFlowCall(t, db, bot, chat, users[0], "", "#雾港 入港 潜客", 100)
	harborFlowHealthy(t, res, "existing entry repeat")
	if raw := harborFlowRawState(t, db, bot, chat); !bytes.Equal(beforeOverwrite, raw) {
		t.Fatal("repeated 入港 overwrote an existing profile")
	}
	first := harborFlowPlayer(t, db, bot, chat, users[0])
	if first.Job != jobs[0] {
		t.Fatalf("existing job overwritten: %q", first.Job)
	}

	seq := 200
	for i := 0; i < harborEntryCapacity; i++ {
		user := users[i]
		seq++
		harborFlowCall(t, db, bot, chat, user, "", "#雾港 启程", seq)
		for step := 0; step < 6; step++ {
			seq++
			res = harborFlowCall(t, db, bot, chat, user, "", "#雾港 1", seq)
			harborFlowHealthy(t, res, "capacity stress run 1")
		}
		seq++
		harborFlowCall(t, db, bot, chat, user, "", "#雾港 返航", seq)
		seq++
		harborFlowCall(t, db, bot, chat, user, "", "#雾港 启程", seq)
		for step := 0; step < 6; step++ {
			seq++
			res = harborFlowCall(t, db, bot, chat, user, "", "#雾港 2", seq)
			harborFlowHealthy(t, res, "capacity stress run 2")
		}
		seq++
		harborFlowCall(t, db, bot, chat, user, "", "#雾港 返航", seq)
	}

	harborFlowMutate(t, db, bot, chat, func(st *harborState) {
		for _, p := range st.Players {
			p.Log = make([]string, harborEntryLogLimit)
			for i := range p.Log {
				p.Log[i] = strings.Repeat("x", 220)
			}
		}
	})
	beforeShrink := len(harborFlowRawState(t, db, bot, chat))
	res = harborFlowCall(t, db, bot, chat, users[0], "", "#雾港 修灯", seq+1)
	harborFlowHealthy(t, res, "修灯 after oversized logs")
	afterShrink := len(harborFlowRawState(t, db, bot, chat))
	if afterShrink >= beforeShrink || afterShrink > arcadeMaxStateBytes {
		t.Fatalf("state did not shrink within bound: before=%d after=%d max=%d",
			beforeShrink, afterShrink, arcadeMaxStateBytes)
	}
	st := harborFlowState(t, db, bot, chat)
	if len(st.Players) != harborEntryCapacity || st.Light != 1 {
		t.Fatalf("capacity state players=%d light=%d", len(st.Players), st.Light)
	}
	for key, p := range st.Players {
		if p == nil || len(p.Log) > harborEntryLogLimit || p.Oil < 0 ||
			p.Oil > harborEntryMaxOil || p.Cargo < 0 || p.Cargo > harborEntryMaxCargo {
			t.Fatalf("invalid player %q after stress: %+v", key, p)
		}
		for _, line := range p.Log {
			if len(line) > harborEntryLogBytes {
				t.Fatalf("player %q log line bytes=%d, max=%d", key, len(line), harborEntryLogBytes)
			}
		}
	}

	if err := db.Close(); err != nil {
		t.Fatalf("close capacity store: %v", err)
	}
	db = harborFlowDB(t, path)
	defer db.Close()
	st = harborFlowState(t, db, bot, chat)
	if len(st.Players) != harborEntryCapacity || st.Light != 1 {
		t.Fatalf("reopen capacity state players=%d light=%d", len(st.Players), st.Light)
	}
	for i := 0; i < harborEntryCapacity; i++ {
		p := harborFlowPlayer(t, db, bot, chat, users[i])
		if p.Job != jobs[i%len(jobs)] {
			t.Fatalf("reopen job %d=%q, want %q", i, p.Job, jobs[i%len(jobs)])
		}
	}
}

func TestHarborFlowTwoPlayerInterleavingAndConcurrency(t *testing.T) {
	db := harborFlowDB(t, ":memory:")
	defer db.Close()
	bot, chat := harborFlowBot, "two-player-chat"
	userA, userB := "two-player-a", "two-player-b"
	harborFlowCall(t, db, bot, chat, userA, "", "#雾港 入港 灯师", 1)
	harborFlowCall(t, db, bot, chat, userB, "", "#雾港 入港 潜客", 2)
	harborFlowCall(t, db, bot, chat, userA, "", "#雾港 启程", 3)
	harborFlowCall(t, db, bot, chat, userB, "", "#雾港 启程", 4)
	keyA := harborEntryStorageKey(harborEntryKey(Input{Bot: bot, Chat: chat, User: userA}))
	keyB := harborEntryStorageKey(harborEntryKey(Input{Bot: bot, Chat: chat, User: userB}))

	harborFlowCall(t, db, bot, chat, userA, "", "#雾港 1", 5)
	harborFlowCall(t, db, bot, chat, userB, "", "#雾港 2", 6)
	st := harborFlowState(t, db, bot, chat)
	pA, pB := st.Players[keyA], st.Players[keyB]
	if pA == nil || pB == nil || pA.Step != 1 || pB.Step != 1 ||
		pA.Job != "灯师" || pB.Job != "潜客" {
		t.Fatalf("interleaved first actions state A=%+v B=%+v", pA, pB)
	}
	aCargo := pA.Cargo
	bOil, bCargo := pB.Oil, pB.Cargo

	res := harborFlowCall(t, db, bot, chat, userA, "", "#雾港 返航", 7)
	harborFlowHealthy(t, res, "A return")
	st = harborFlowState(t, db, bot, chat)
	pA, pB = st.Players[keyA], st.Players[keyB]
	if pA.Step != 6 || pA.Cargo != 0 || pA.Runs != 1 || pA.Bank != aCargo {
		t.Fatalf("A return state=%+v", pA)
	}
	if st.Relay != 1 || pB.Step != 1 || pB.Oil != bOil || pB.Cargo != bCargo {
		t.Fatalf("A return affected shared/B state relay=%d B=%+v", st.Relay, pB)
	}
	aAfterReturn := *pA

	harborFlowMutate(t, db, bot, chat, func(st *harborState) {
		st.Players[keyB].Oil = 5
	})
	bOil = 5
	res = harborFlowCall(t, db, bot, chat, userB, "", "#雾港 接力", 8)
	harborFlowHealthy(t, res, "B relay")
	st = harborFlowState(t, db, bot, chat)
	if st.Relay != 0 || st.Players[keyB].Oil != 7 ||
		st.Players[keyA].Step != aAfterReturn.Step || st.Players[keyA].Bank != aAfterReturn.Bank {
		t.Fatalf("B relay state relay=%d A=%+v B=%+v", st.Relay, st.Players[keyA], st.Players[keyB])
	}
	bCargo = st.Players[keyB].Cargo
	harborFlowCall(t, db, bot, chat, userB, "", "#雾港 返航", 9)
	st = harborFlowState(t, db, bot, chat)
	pA, pB = st.Players[keyA], st.Players[keyB]
	if pB.Step != 6 || pB.Cargo != 0 || pB.Runs != 1 || pB.Bank != bCargo ||
		st.Relay != 1 || pA.Bank != aAfterReturn.Bank {
		t.Fatalf("B return state relay=%d A=%+v B=%+v", st.Relay, pA, pB)
	}

	harborFlowCall(t, db, bot, chat, userA, "", "#雾港 启程", 10)
	harborFlowCall(t, db, bot, chat, userB, "", "#雾港 启程", 11)
	st = harborFlowState(t, db, bot, chat)
	pA, pB = st.Players[keyA], st.Players[keyB]
	if pA.Step != 0 || pA.Oil != 8 || pA.Cargo != 0 || pA.Runs != 1 ||
		pB.Step != 0 || pB.Oil != 8 || pB.Cargo != 0 || pB.Runs != 1 || st.Relay != 1 {
		t.Fatalf("interleaved restart A=%+v B=%+v relay=%d", pA, pB, st.Relay)
	}

	commands := []string{
		"#雾港 1", "#雾港 2", "#雾港 1", "#雾港 2",
		"#雾港 扎营", "#雾港 接力", "#雾港 返航", "#雾港 启程",
		"#雾港 2", "#雾港 1",
	}
	done := make(chan error, 2)
	for _, user := range []string{userA, userB} {
		go func(user string) {
			for i, text := range commands {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				res, err := Handle(ctx, db, nil, bot, chat, user, "", text,
					harborFlowBase.Add(time.Duration(200+i)*time.Second))
				cancel()
				if err != nil {
					done <- fmt.Errorf("%s %q: %w", user, text, err)
					return
				}
				if res.Text == arcadePanicText || res.Text == arcadeStateBad ||
					res.Text == arcadeStateLarge || res.Text == arcadeStoreOff ||
					res.Text == arcadeSecondText {
					done <- fmt.Errorf("%s %q failed: %s", user, text, res.Text)
					return
				}
			}
			done <- nil
		}(user)
	}
	timer := time.NewTimer(12 * time.Second)
	defer timer.Stop()
	for i := 0; i < 2; i++ {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-timer.C:
			t.Fatal("concurrent two-player harbor commands deadlocked")
		}
	}

	for i, user := range []string{userA, userB} {
		res = harborFlowCall(t, db, bot, chat, user, "", "#雾港 返航", 300+i*2)
		harborFlowHealthy(t, res, "concurrent recovery return")
		res = harborFlowCall(t, db, bot, chat, user, "", "#雾港 启程", 301+i*2)
		harborFlowHealthy(t, res, "concurrent recovery start")
	}
	st = harborFlowState(t, db, bot, chat)
	pA, pB = st.Players[keyA], st.Players[keyB]
	if len(st.Players) != 2 || pA == nil || pB == nil ||
		pA.Step != 0 || pB.Step != 0 || pA.Oil != 8 || pB.Oil != 8 {
		t.Fatalf("concurrent recovery state A=%+v B=%+v count=%d", pA, pB, len(st.Players))
	}
}
