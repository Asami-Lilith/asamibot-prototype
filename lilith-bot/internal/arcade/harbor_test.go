package arcade

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
)

func harborEntryTestState(t *testing.T, st harborState) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	return raw
}

func harborEntryTestDecode(t *testing.T, res Result) harborState {
	t.Helper()
	if res.State == nil {
		t.Fatal("result did not persist state")
	}
	raw, err := json.Marshal(res.State)
	if err != nil {
		t.Fatalf("marshal result state: %v", err)
	}
	var st harborState
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatalf("unmarshal result state: %v", err)
	}
	return st
}

func harborEntryTestCall(t *testing.T, st harborState, user, args string, links int) (Result, harborState) {
	t.Helper()
	res := harbor(Input{
		Command: "雾港", Args: args, Bot: "bot", Chat: "chat", User: user,
		State: harborEntryTestState(t, st), HarborLinks: links,
	})
	if res.State == nil {
		return res, st
	}
	return res, harborEntryTestDecode(t, res)
}

func harborEntryTestJoin(t *testing.T, user string, links int) harborState {
	t.Helper()
	res, st := harborEntryTestCall(t, harborState{}, user, "入港 灯师", links)
	if res.State == nil {
		t.Fatalf("入港 did not persist: %s", res.Text)
	}
	return st
}

func harborEntryTestProfile(t *testing.T, st harborState, user string) *harborPlayer {
	t.Helper()
	p, ok := st.Players[user]
	if !ok || p == nil {
		t.Fatalf("missing player %q", user)
	}
	return p
}

func TestHarborEntryReadOnlyWhitelistAndAliases(t *testing.T) {
	fresh := harbor(Input{Command: "雾港", User: "reader"})
	if fresh.State != nil || !strings.Contains(fresh.Text, "入港") {
		t.Fatalf("fresh 雾港 must be read-only onboarding, got %#v", fresh)
	}
	st := harborEntryTestJoin(t, "reader", 0)
	raw := harborEntryTestState(t, st)

	readOnly := []Input{
		{Command: "雾港", User: "reader"},
		{Command: "雾港", Args: "继续", User: "reader"},
		{Command: "继续", User: "reader"},
		{Command: "雾港", Args: "档案", User: "reader"},
		{Command: "雾港", Args: "教学", User: "reader"},
		{Command: "雾港", Args: "地图", User: "reader"},
		{Command: "雾港", Args: "身份卡", User: "reader"},
		{Command: "雾港", Args: "回顾", User: "reader"},
		{Command: "雾港", Args: "帮助", User: "reader"},
		{Command: "身份卡", User: "reader"},
		{Command: "雾港地图", User: "reader"},
	}
	for _, in := range readOnly {
		in.Bot, in.Chat, in.State = "bot", "chat", raw
		res := harbor(in)
		if res.State != nil {
			t.Fatalf("read-only %#v returned state", in)
		}
		if strings.TrimSpace(res.Text) == "" {
			t.Fatalf("read-only %#v returned empty text", in)
		}
	}
	mapRes := harbor(Input{Command: "雾港地图", Bot: "bot", Chat: "chat", User: "reader", State: raw})
	if len(mapRes.PNG) == 0 {
		t.Fatal("雾港地图 alias did not render map")
	}
}

func TestHarborEntryOpeningBonusOnceAndZeroStepReturnNoProfit(t *testing.T) {
	st := harborEntryTestJoin(t, "zero", 7)
	res, st := harborEntryTestCall(t, st, "zero", "启程", 7)
	p := harborEntryTestProfile(t, st, "zero")
	if p.Oil != 10 || p.Cargo != 1 || p.Step != 0 || !p.Started || !p.Opening {
		t.Fatalf("unexpected opening state: %+v", p)
	}
	for _, source := range []string{"街铺", "猫旅", "末班车车站"} {
		if !strings.Contains(res.Text, source) {
			t.Fatalf("opening text missing source %q: %s", source, res.Text)
		}
	}
	// Repeating 启程 while active must not grant links again.
	res, same := harborEntryTestCall(t, st, "zero", "启程", 7)
	if res.State != nil || harborEntryTestProfile(t, same, "zero").Oil != 10 {
		t.Fatalf("active 启程 changed or re-awarded state: %#v", res)
	}
	// Camping does not turn a zero-step return into profit.
	_, st = harborEntryTestCall(t, st, "zero", "扎营", 7)
	res, st = harborEntryTestCall(t, st, "zero", "返航", 7)
	p = harborEntryTestProfile(t, st, "zero")
	if p.Bank != 0 || p.Runs != 0 || p.Rank != 0 || p.Cargo != 0 || st.Relay != 0 {
		t.Fatalf("zero-step return granted profit: p=%+v state=%+v", p, st)
	}
	if p.Step != 6 || p.Started || p.Camped || p.Relayed {
		t.Fatalf("zero-step return did not close run cleanly: %+v", p)
	}
	zeroPhrase := harborEntryPixelPhrase(p.Seed, 1)
	if !strings.Contains(res.Text, zeroPhrase) {
		t.Fatalf("zero-step return missing reproducible phrase %q: %s", zeroPhrase, res.Text)
	}
	cont, _ := harborEntryTestCall(t, st, "zero", "继续", 0)
	if cont.State != nil || !strings.Contains(cont.Text, zeroPhrase) {
		t.Fatalf("#继续 after zero-step return changed phrase: %#v", cont)
	}
	// The next run starts clean and never re-claims the opening links.
	_, st = harborEntryTestCall(t, st, "zero", "启程", 7)
	p = harborEntryTestProfile(t, st, "zero")
	if p.Oil != 8 || p.Cargo != 0 || p.Step != 0 {
		t.Fatalf("second run re-awarded links: %+v", p)
	}
	res, after := harborEntryTestCall(t, st, "zero", "继续", 0)
	if res.State != nil || !strings.Contains(res.Text, "第1/6步") {
		t.Fatalf("#继续 read-only resume failed: %#v", res)
	}
	_ = after
}

func TestHarborEntryCapacityRefusesOverwriteAndJSONBound(t *testing.T) {
	st := harborState{Players: make(map[string]*harborPlayer)}
	longLine := harborEntryOneLine(strings.Repeat("<&>\"", 40))
	for i := 0; i < harborEntryCapacity; i++ {
		logs := make([]string, harborEntryLogLimit)
		for j := range logs {
			logs[j] = longLine
		}
		key := fmt.Sprintf("u%02d", i)
		st.Players[key] = &harborPlayer{
			Job: "灯师", Theme: "详细", Step: i % 6, Oil: 8, Cargo: 1,
			Seed: uint64(i + 1), Log: append([]string(nil), logs...),
			Started: i%6 > 0, Opening: true, Camped: false, Relayed: false,
		}
	}
	raw := harborEntryTestState(t, st)
	res, unchanged := harborEntryTestCall(t, st, "overflow", "入港 信使", 0)
	if res.State != nil || !strings.Contains(res.Text, "已满") {
		t.Fatalf("full harbor must refuse new profile without state write: %#v", res)
	}
	if _, exists := unchanged.Players["overflow"]; exists {
		t.Fatal("full harbor overwrote or admitted overflow player")
	}
	// Mutating an existing profile in a full state must stay below 96KiB.
	res, fullState := harborEntryTestCall(t, st, "u00", "修灯", 0)
	if res.State == nil {
		t.Fatalf("existing player could not mutate full state: %s", res.Text)
	}
	payload, err := json.Marshal(fullState)
	if err != nil {
		t.Fatalf("marshal full state: %v", err)
	}
	if len(payload) >= arcadeMaxStateBytes {
		t.Fatalf("full state JSON %d bytes exceeds limit %d; raw=%d", len(payload), arcadeMaxStateBytes, len(raw))
	}
}

func TestHarborEntryExplicitFlagsAndSafeRecovery(t *testing.T) {
	st := harborState{
		Players: map[string]*harborPlayer{
			"flags": {
				Job: "灯师", Theme: "夜蓝", Step: 2, Oil: 1, Cargo: 4,
				Seed: 77, Started: true, Opening: true,
			},
		},
		Light: 2, Relay: 2,
	}
	_, st = harborEntryTestCall(t, st, "flags", "扎营", 0)
	p := harborEntryTestProfile(t, st, "flags")
	if !p.Camped || p.Oil != 3 {
		t.Fatalf("camp must use explicit flag: %+v", p)
	}
	// Clearing Log must not reopen camping; Camped is persisted independently.
	p.Log = nil
	res, same := harborEntryTestCall(t, st, "flags", "扎营", 0)
	if res.State != nil || harborEntryTestProfile(t, same, "flags").Oil != 3 {
		t.Fatalf("camp limit depended on Log: %#v", res)
	}
	// Active return works with an empty Log and settles the full cargo.
	res, st = harborEntryTestCall(t, st, "flags", "返航", 0)
	p = harborEntryTestProfile(t, st, "flags")
	if p.Step != 6 || p.Started || p.Camped || p.Relayed || p.Bank != 4 ||
		p.Runs != 1 || p.Rank < 1 || st.Relay != 3 || p.Cargo != 0 {
		t.Fatalf("empty-Log return failed recovery: p=%+v state=%+v", p, st)
	}

	// Oil exhaustion rescues from both 返航 and choices without relying on Log.
	for _, action := range []string{"返航", "1"} {
		oilState := harborState{
			Players: map[string]*harborPlayer{
				"rescue": {
					Job: "信使", Theme: "夜蓝", Step: 3, Oil: 0, Cargo: 4,
					Seed: 88, Started: true, Opening: true,
				},
			},
		}
		res, got := harborEntryTestCall(t, oilState, "rescue", action, 0)
		p = harborEntryTestProfile(t, got, "rescue")
		if p.Step != 6 || p.Started || p.Cargo != 0 || p.Bank != 2 ||
			p.Runs != 1 || p.Rank < 1 || !strings.Contains(res.Text, "油尽") ||
			!strings.Contains(res.Text, "#像素岛 ") {
			t.Fatalf("oil rescue %q failed: res=%#v p=%+v", action, res, p)
		}
	}
	// A corrupted zero-step oil-empty state is rescued with zero profit.
	zeroOil := harborState{Players: map[string]*harborPlayer{
		"zero-oil": {
			Job: "灯师", Theme: "夜蓝", Step: 0, Oil: 0, Cargo: 5,
			Seed: 99, Started: true, Opening: true,
		},
	}}
	_, got := harborEntryTestCall(t, zeroOil, "zero-oil", "返航", 0)
	p = harborEntryTestProfile(t, got, "zero-oil")
	if p.Step != 6 || p.Bank != 0 || p.Runs != 0 || p.Rank != 0 || got.Relay != 0 {
		t.Fatalf("zero-step oil rescue granted profit: p=%+v state=%+v", p, got)
	}
	// Opening flag prevents a second linked bonus even when Log is gone.
	opened := harborState{Players: map[string]*harborPlayer{
		"opened": {
			Job: "灯师", Theme: "夜蓝", Step: 6, Oil: 4, Seed: 5,
			Opening: true,
		},
	}}
	_, got = harborEntryTestCall(t, opened, "opened", "启程", 7)
	p = harborEntryTestProfile(t, got, "opened")
	if p.Oil != 8 || p.Cargo != 0 || !p.Started || !p.Opening {
		t.Fatalf("Opening flag failed with empty Log: %+v", p)
	}
}

func TestHarborEntryCampRelayRepairGrowthAndTheme(t *testing.T) {
	st := harborEntryTestJoin(t, "a", 0)
	_, st = harborEntryTestCall(t, st, "a", "启程", 0)
	_, st = harborEntryTestCall(t, st, "a", "扎营", 0)
	pA := harborEntryTestProfile(t, st, "a")
	if pA.Oil != 10 || !pA.Camped {
		t.Fatalf("camp did not restore oil once: %+v", pA)
	}
	res, same := harborEntryTestCall(t, st, "a", "扎营", 0)
	if res.State != nil || harborEntryTestProfile(t, same, "a").Oil != 10 {
		t.Fatalf("second camp in one run must be refused: %#v", res)
	}
	_, st = harborEntryTestCall(t, st, "a", "1", 0)
	_, st = harborEntryTestCall(t, st, "a", "返航", 0)
	pA = harborEntryTestProfile(t, st, "a")
	if pA.Runs != 1 || pA.Rank != 1 || st.Relay != 1 {
		t.Fatalf("first return growth/relay mismatch: p=%+v state=%+v", pA, st)
	}
	res, _ = harborEntryTestCall(t, st, "a", "档案", 0)
	if !strings.Contains(res.Text, "成长") || !strings.Contains(res.Text, "引航学徒") {
		t.Fatalf("archive missing growth unlock: %s", res.Text)
	}

	// Player B spends the shared relay supply earned by A.
	_, st = harborEntryTestCall(t, st, "b", "入港 信使", 0)
	_, st = harborEntryTestCall(t, st, "b", "启程", 0)
	_, st = harborEntryTestCall(t, st, "b", "接力", 0)
	pB := harborEntryTestProfile(t, st, "b")
	if pB.Oil != 10 || !pB.Relayed || st.Relay != 0 {
		t.Fatalf("shared relay did not spend one supply: p=%+v state=%+v", pB, st)
	}
	// A second supply can be spent in the same run while oil has room.
	st.Relay = 1
	_, st = harborEntryTestCall(t, st, "b", "接力", 0)
	pB = harborEntryTestProfile(t, st, "b")
	if pB.Oil != 12 || st.Relay != 0 {
		t.Fatalf("second shared relay did not consume supply: p=%+v state=%+v", pB, st)
	}
	res, same = harborEntryTestCall(t, st, "b", "接力", 0)
	if res.State != nil || harborEntryTestProfile(t, same, "b").Oil != 12 {
		t.Fatalf("relay without supply must be refused: %#v", res)
	}
	// Repair changes group Light forever, including for A's next voyage.
	_, st = harborEntryTestCall(t, st, "b", "修灯", 0)
	if st.Light != 1 {
		t.Fatalf("repair did not increase shared Light: %+v", st)
	}
	_, st = harborEntryTestCall(t, st, "a", "启程", 0)
	if st.Light != 1 || harborEntryTestProfile(t, st, "a").Step != 0 {
		t.Fatalf("Light did not persist across player/run: %+v", st)
	}
	// Theme modes persist and compact mode is reflected in read-only continue.
	res, st = harborEntryTestCall(t, st, "a", "设置 极简", 0)
	pA = harborEntryTestProfile(t, st, "a")
	if pA.Theme != "极简" || !pA.Brief {
		t.Fatalf("极简 setting not persisted: %+v", pA)
	}
	compact, _ := harborEntryTestCall(t, st, "a", "继续", 0)
	if compact.State != nil || !strings.Contains(compact.Text, "第1/6步") {
		t.Fatalf("continue failed in compact mode: %#v", compact)
	}
	res, st = harborEntryTestCall(t, st, "a", "设置 详细", 0)
	pA = harborEntryTestProfile(t, st, "a")
	if pA.Theme != "详细" || pA.Brief {
		t.Fatalf("详细 setting not persisted: %+v", pA)
	}
	res, _ = harborEntryTestCall(t, st, "a", "设置 无效", 0)
	if res.State != nil {
		t.Fatalf("invalid theme persisted state: %#v", res)
	}
	// Tutorial changes with progression and stays read-only.
	freshRes, _ := harborEntryTestCall(t, harborState{}, "t", "教学", 0)
	if !strings.Contains(freshRes.Text, "入港") {
		t.Fatalf("fresh tutorial not progressive: %s", freshRes.Text)
	}
	res, _ = harborEntryTestCall(t, st, "a", "教学", 0)
	if res.State != nil || !strings.Contains(res.Text, "渐进引导") {
		t.Fatalf("active tutorial not progressive/read-only: %#v", res)
	}
}

func TestHarborEntrySixStepsEndingAndBoundedReview(t *testing.T) {
	const user = "SECRET-USER-42"
	st := harborEntryTestJoin(t, user, 7)
	res, st := harborEntryTestCall(t, st, user, "启程", 7)
	if res.State == nil {
		t.Fatalf("start failed: %s", res.Text)
	}
	for p := harborEntryTestProfile(t, st, user); p.Step < 6 && p.Started; p = harborEntryTestProfile(t, st, user) {
		_, oil1, _ := harborScene(*p, st, 1)
		_, oil2, _ := harborScene(*p, st, 2)
		choice := 1
		if oil2 > oil1 {
			choice = 2
		}
		res, st = harborEntryTestCall(t, st, user, strconv.Itoa(choice), 0)
		if res.State == nil && harborEntryTestProfile(t, st, user).Step < 6 {
			t.Fatalf("step %d did not advance state: %s", p.Step, res.Text)
		}
	}
	p := harborEntryTestProfile(t, st, user)
	if p.Step != 6 || p.Started || p.Cargo != 0 || p.Runs != 1 || p.Rank < 1 || st.Relay != 1 {
		t.Fatalf("six-step settlement mismatch: p=%+v state=%+v", p, st)
	}
	phrase := harborEntryPixelPhrase(p.Seed, p.Runs)
	if !strings.Contains(phrase, "#像素岛 ") || strings.Contains(phrase, user) {
		t.Fatalf("invalid reproducible pixel phrase: %q", phrase)
	}
	if !strings.Contains(res.Text, phrase) || strings.Contains(res.Text, user) {
		t.Fatalf("ending missing safe pixel phrase %q: %s", phrase, res.Text)
	}
	if p.Oil > 0 && !strings.Contains(res.Text, "结局") {
		t.Fatalf("natural six-step ending text missing: %s", res.Text)
	}
	cont, _ := harborEntryTestCall(t, st, user, "继续", 0)
	if cont.State != nil || !strings.Contains(cont.Text, phrase) {
		t.Fatalf("#继续 did not reproduce ending phrase: %#v", cont)
	}
	review, _ := harborEntryTestCall(t, st, user, "回顾", 0)
	if review.State != nil || !strings.Contains(review.Text, phrase) {
		t.Fatalf("回顾 missing ending phrase: %#v", review)
	}
	// Repair log spam remains bounded.
	for i := 0; i < harborEntryLogLimit+8; i++ {
		_, st = harborEntryTestCall(t, st, user, "修灯", 0)
	}
	p = harborEntryTestProfile(t, st, user)
	if len(p.Log) > harborEntryLogLimit {
		t.Fatalf("review log grew to %d entries", len(p.Log))
	}
	payload, err := json.Marshal(st)
	if err != nil || len(payload) >= arcadeMaxStateBytes {
		t.Fatalf("bounded log state too large: bytes=%d err=%v", len(payload), err)
	}
}
