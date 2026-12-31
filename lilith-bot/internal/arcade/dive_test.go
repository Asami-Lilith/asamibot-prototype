package arcade

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func diveTestNow() time.Time {
	return time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
}

func diveTestState(t *testing.T, res Result) diveState {
	t.Helper()
	state, ok := res.State.(diveState)
	if !ok {
		t.Fatalf("state type = %T, want diveState", res.State)
	}
	return state
}

func diveTestRaw(t *testing.T, value any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	return raw
}

func diveTestStart(t *testing.T, user, key string, now time.Time) Result {
	t.Helper()
	return dive(Input{
		Bot: "bot", Chat: "chat", Command: "深潜", Args: "开始",
		User: user, Key: key, Now: now,
	})
}

func diveTestCall(t *testing.T, state diveState, sub, user, key string, now time.Time) Result {
	t.Helper()
	return dive(Input{
		Bot: "bot", Chat: "chat", Command: "深潜", Args: sub,
		User: user, Key: key, Now: now, State: diveTestRaw(t, state),
	})
}

func TestDiveNormalizeUnified(t *testing.T) {
	cases := []struct {
		in      Input
		command string
		args    string
	}{
		{Input{Command: "深潜"}, "帮助", ""},
		{Input{Command: "深潜", Args: "开始"}, "开始", ""},
		{Input{Command: "深潜", Args: "选择 稳"}, "选择", "稳"},
		{Input{Command: "深潜", Args: "  打捞  任意  x  "}, "打捞", "任意 x"},
		{Input{Command: "状态"}, "状态", ""},
	}
	for _, tc := range cases {
		cmd, args := diveNormalize(tc.in)
		if cmd != tc.command || args != tc.args {
			t.Fatalf("normalize(%+v) = %q,%q want %q,%q", tc.in, cmd, args, tc.command, tc.args)
		}
	}
}

func TestDiveSoloFlow(t *testing.T) {
	now := diveTestNow()
	res := diveTestStart(t, "secret-user", "start", now)
	state := diveTestState(t, res)
	if !state.Active || state.Oxy != 100 || state.Hull != 3 || state.Depth != 0 || state.Seed == 0 || len(state.Members) != 1 {
		t.Fatalf("bad initial state: %+v", state)
	}
	if !strings.Contains(res.Text, "下一步：#深潜 下潜") || strings.Contains(res.Text, "secret-user") {
		t.Fatalf("bad start text: %q", res.Text)
	}
	if raw := string(diveTestRaw(t, state)); strings.Contains(raw, "secret-user") || strings.Contains(raw, "start") {
		t.Fatalf("state leaked raw identity or key: %s", raw)
	}

	res = diveTestCall(t, state, "下潜", "secret-user", "dive", now.Add(time.Second))
	state = diveTestState(t, res)
	if state.Depth < 20 || state.Depth > 33 || state.Oxy >= 100 || state.Turn != 1 || strings.Contains(res.Text, "secret-user") {
		t.Fatalf("bad descend result: %+v text=%q", state, res.Text)
	}
	if state.Event > 0 {
		res = diveTestCall(t, state, "稳", "secret-user", "safe", now.Add(2*time.Second))
		state = diveTestState(t, res)
		if state.Event != 0 || state.Hull != 3 {
			t.Fatalf("safe event failed: %+v text=%q", state, res.Text)
		}
	}

	res = diveTestCall(t, state, "打捞", "secret-user", "salvage", now.Add(3*time.Second))
	state = diveTestState(t, res)
	if state.Cargo != 1 || state.Score <= 0 || !strings.Contains(res.Text, "打捞「") {
		t.Fatalf("bad salvage result: %+v text=%q", state, res.Text)
	}
	if state.Event > 0 {
		res = diveTestCall(t, state, "稳", "secret-user", "safe-2", now.Add(4*time.Second))
		state = diveTestState(t, res)
		if state.Event != 0 {
			t.Fatalf("second event not cleared: %+v", state)
		}
	}

	res = diveTestCall(t, state, "上浮", "secret-user", "surface", now.Add(5*time.Second))
	state = diveTestState(t, res)
	if state.Active || !strings.Contains(res.Text, "成功上浮") || !strings.Contains(res.Text, "下一步：#深潜 开始") {
		t.Fatalf("surface settlement wrong: %+v text=%q", state, res.Text)
	}
}

func TestDiveReplayAndActiveStartGuard(t *testing.T) {
	now := diveTestNow()
	first := diveTestStart(t, "user-a", "same-key", now)
	state := diveTestState(t, first)
	replay := dive(Input{
		Bot: "bot", Chat: "chat", Command: "深潜", Args: "下潜",
		User: "other-user", Key: "same-key", Now: now.Add(time.Minute),
		State: diveTestRaw(t, state),
	})
	replayed := diveTestState(t, replay)
	if replay.Text != first.Text || !reflect.DeepEqual(replayed, state) {
		t.Fatalf("replay changed result: first=%+v replay=%+v", first, replay)
	}

	blocked := diveTestCall(t, state, "开始", "user-b", "new-key", now.Add(2*time.Minute))
	got := diveTestState(t, blocked)
	if !got.Active || got.Oxy != 100 || got.Depth != 0 || got.Updated != state.Updated || len(got.Members) != 1 {
		t.Fatalf("active reset was not blocked: before=%+v after=%+v", state, got)
	}
	if !strings.Contains(blocked.Text, "尚在进行") || !strings.Contains(blocked.Text, "下一步：") {
		t.Fatalf("blocked start text missing guidance: %q", blocked.Text)
	}
}

func TestDiveTimeoutRecovery(t *testing.T) {
	now := diveTestNow()
	state := diveTestState(t, diveTestStart(t, "user-a", "old", now))
	state.Updated = now.Add(-time.Hour).Unix()
	state.Score = 77

	res := diveTestCall(t, state, "开始", "user-b", "new", now)
	restarted := diveTestState(t, res)
	if !restarted.Active || restarted.Oxy != 100 || restarted.Depth != 0 || restarted.Score != 0 || !strings.Contains(res.Text, "超时") {
		t.Fatalf("timeout did not recover start: %+v text=%q", restarted, res.Text)
	}

	expired := restarted
	expired.Updated = now.Add(-time.Hour).Unix()
	expired.Score = 55
	res = diveTestCall(t, expired, "下潜", "user-c", "late", now)
	closed := diveTestState(t, res)
	if closed.Active || closed.Score != 55 || !strings.Contains(res.Text, "超时") || !strings.Contains(res.Text, "下一步：#深潜 开始") {
		t.Fatalf("expired action did not close safely: %+v text=%q", closed, res.Text)
	}
}

func TestDiveBadStateAndOutputSafety(t *testing.T) {
	now := diveTestNow()
	bad := dive(Input{
		Bot: "bot", Chat: "chat", Command: "深潜", Args: "下潜 ARG_SECRET",
		User: "USER_SECRET", Key: "bad-key", Now: now, State: json.RawMessage("{"),
	})
	got := diveTestState(t, bad)
	if got.Active || !strings.Contains(bad.Text, "存档异常") || !strings.Contains(bad.Text, "下一步：#深潜 开始") {
		t.Fatalf("bad state recovery wrong: %+v text=%q", got, bad.Text)
	}
	if strings.Contains(bad.Text, "ARG_SECRET") || strings.Contains(bad.Text, "USER_SECRET") || strings.Contains(bad.Text, "bad-key") {
		t.Fatalf("bad-state output leaked input: %q", bad.Text)
	}

	badNumeric := dive(Input{
		Bot: "bot", Chat: "chat", Command: "深潜", Args: "开始", User: "START_USER", Key: "numeric",
		Now: now, State: json.RawMessage(`{"Version":1,"Active":true,"Oxy":999,"Members":{}}`),
	})
	started := diveTestState(t, badNumeric)
	if !started.Active || started.Oxy != 100 || started.Depth != 0 {
		t.Fatalf("bad numeric state not reset on start: %+v", started)
	}

	unknown := diveTestCall(t, started, "乱写 ARG_SECRET", "USER_SECRET", "unknown", now.Add(time.Second))
	after := diveTestState(t, unknown)
	if !after.Active || after.Oxy != started.Oxy || after.Depth != started.Depth || !strings.Contains(unknown.Text, "未识别") {
		t.Fatalf("unknown command damaged state: before=%+v after=%+v text=%q", started, after, unknown.Text)
	}
	if strings.Contains(unknown.Text, "ARG_SECRET") || strings.Contains(unknown.Text, "USER_SECRET") {
		t.Fatalf("unknown command echoed input: %q", unknown.Text)
	}
	raw := string(diveTestRaw(t, after))
	if strings.Contains(raw, "USER_SECRET") || strings.Contains(raw, "unknown") {
		t.Fatalf("state stored raw input: %s", raw)
	}

	help := diveTestCall(t, after, "", "USER_SECRET", "help", now.Add(2*time.Second))
	helpState := diveTestState(t, help)
	if !strings.Contains(help.Text, "【深潜】") || !strings.Contains(help.Text, "#深潜 开始") || helpState.Updated != after.Updated {
		t.Fatalf("empty args help wrong or refreshed activity: %+v text=%q", helpState, help.Text)
	}
}

func TestDiveEventsRelayAndCrewBound(t *testing.T) {
	now := diveTestNow()
	for event := 1; event <= len(diveEvents); event++ {
		state := diveState{
			Version: 1, Active: true, Oxy: 60, Hull: 3, Depth: 60, Seed: uint64(100 + event),
			Updated: now.Unix(), Event: event, Score: 10, Members: map[string]int{diveWho("seed-user"): 1},
		}
		res := diveTestCall(t, state, "稳", "RAW_USER_"+strconv.Itoa(event), "e"+strconv.Itoa(event), now)
		got := diveTestState(t, res)
		wantOxy := 60 + diveEvents[event-1].Oxy[0]
		if got.Event != 0 || got.Score != 10+diveEvents[event-1].Score[0] || got.Oxy != wantOxy {
			t.Fatalf("event %d safe outcome wrong: %+v text=%q", event, got, res.Text)
		}
		if !strings.Contains(res.Text, "下一步：") || !strings.Contains(res.Text, alias("RAW_USER_"+strconv.Itoa(event))) {
			t.Fatalf("event %d missing anonymous actor or next step: %q", event, res.Text)
		}
		if strings.Contains(res.Text, "RAW_USER_") {
			t.Fatalf("event %d leaked raw user: %q", event, res.Text)
		}
	}

	shared := diveState{
		Version: 1, Active: true, Oxy: 80, Hull: 3, Depth: 60, Seed: 9, Score: 0,
		Updated: now.Unix(), Event: 1, Members: map[string]int{diveWho("member-seed"): 1},
	}
	res := diveTestCall(t, shared, "选择 稳", "member-a-secret", "a", now)
	got := diveTestState(t, res)
	if got.Event != 0 || len(got.Members) != 2 || got.Score != 4 || got.Oxy != 73 || !strings.Contains(res.Text, alias("member-a-secret")) {
		t.Fatalf("shared event resolution wrong: %+v text=%q", got, res.Text)
	}
	res = diveTestCall(t, got, "打捞", "member-b-secret", "b", now.Add(time.Second))
	got = diveTestState(t, res)
	if len(got.Members) != 3 || got.Cargo != 1 || got.Score <= 4 || strings.Contains(res.Text, "member-b-secret") {
		t.Fatalf("relay salvage wrong: %+v text=%q", got, res.Text)
	}

	crew := diveState{Version: 1, Active: true, Oxy: 100, Hull: 3, Seed: 7, Updated: now.Unix(), Members: make(map[string]int)}
	for i := 0; i < diveMaxCrew; i++ {
		crew.Members[diveWho("slot-"+strconv.Itoa(i))] = 1
	}
	res = diveTestCall(t, crew, "下潜", "outsider", "ninth", now)
	bounded := diveTestState(t, res)
	if len(bounded.Members) > diveMaxCrew || bounded.Depth < 20 {
		t.Fatalf("crew bound or action failed: %+v", bounded)
	}
}

func TestDiveEmergencyAscent(t *testing.T) {
	now := diveTestNow()
	state := diveState{
		Version: 1, Active: true, Oxy: 5, Hull: 3, Depth: 100, Seed: 9, Score: 40, Cargo: 2,
		Updated: now.Unix(), Members: map[string]int{diveWho("user"): 1},
	}
	res := diveTestCall(t, state, "上浮", "user", "up", now)
	got := diveTestState(t, res)
	if got.Active || got.Score != 20 || got.Cargo != 2 || !strings.Contains(res.Text, "紧急上浮") || !strings.Contains(res.Text, "氧气不足") || !strings.Contains(res.Text, "下一步：#深潜 开始") {
		t.Fatalf("emergency ascent wrong: %+v text=%q", got, res.Text)
	}
}

func TestDiveBoldRiskBranches(t *testing.T) {
	now := diveTestNow()
	probe := Input{User: "roller", Key: "probe", Now: now}
	var winSeed, failSeed uint64
	for candidate := uint64(1); candidate <= 100 && (winSeed == 0 || failSeed == 0); candidate++ {
		roll := diveRoll(diveState{Seed: candidate, Event: 1}, probe, "事件-1")
		if roll%100 < 55 && winSeed == 0 {
			winSeed = candidate
		}
		if roll%100 >= 55 && failSeed == 0 {
			failSeed = candidate
		}
	}
	if winSeed == 0 || failSeed == 0 {
		t.Fatalf("could not find deterministic roll seeds: win=%d fail=%d", winSeed, failSeed)
	}
	for _, tc := range []struct {
		name       string
		seed       uint64
		wantScore  int
		wantHull   int
		wantActive bool
	}{
		{"win", winSeed, 16, 3, true},
		{"lose", failSeed, 0, 0, false},
	} {
		state := diveState{
			Version: 1, Active: true, Oxy: 60, Hull: 1, Depth: 60, Seed: tc.seed,
			Updated: now.Unix(), Event: 1, Members: map[string]int{diveWho("roller"): 1},
		}
		if tc.name == "win" {
			state.Hull = 3
		}
		res := diveTestCall(t, state, "搏", "roller", tc.name, now)
		got := diveTestState(t, res)
		if got.Active != tc.wantActive || got.Score != tc.wantScore || got.Hull != tc.wantHull || got.Oxy != 59 || got.Event != 0 {
			t.Fatalf("%s branch wrong: %+v text=%q", tc.name, got, res.Text)
		}
		if tc.name == "lose" && (!strings.Contains(res.Text, "艇体失压") || !strings.Contains(res.Text, "半数积分丢失")) {
			t.Fatalf("losing hull did not trigger emergency: %q", res.Text)
		}
	}
}
