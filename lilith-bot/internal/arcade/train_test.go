package arcade

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func trainTestNow(hour int) time.Time {
	return time.Date(2026, 1, 2, hour, 0, 0, 0, time.FixedZone("CST", 8*3600))
}

func trainTestSetState(t *testing.T, state *json.RawMessage, st trainState) {
	t.Helper()
	st.Version = trainStateVersion
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	*state = raw
}

func trainTestReadState(t *testing.T, state json.RawMessage) trainState {
	t.Helper()
	st, _ := trainDecode(state)
	return st
}

func trainTestCall(t *testing.T, args, user, chat string, now time.Time, state *json.RawMessage) Result {
	t.Helper()
	in := Input{
		Command: "末班车",
		Args:    args,
		Bot:     "bot-train-test",
		Chat:    chat,
		User:    user,
		Now:     now,
		State:   append(json.RawMessage(nil), (*state)...),
	}
	res := train(in)
	if len(res.Text) >= 1600 {
		t.Fatalf("reply is %d bytes, want <1600", len(res.Text))
	}
	if res.State != nil {
		raw, err := json.Marshal(res.State)
		if err != nil {
			t.Fatalf("marshal result state: %v", err)
		}
		if len(raw) > arcadeMaxStateBytes {
			t.Fatalf("state is %d bytes, exceeds %d", len(raw), arcadeMaxStateBytes)
		}
		*state = raw
	}
	return res
}

func trainTestActive(now time.Time) trainState {
	return trainState{
		Version: trainStateVersion,
		Active: &trainActive{
			Seed:         seed("train-test", "map"),
			Stop:         1,
			Fuel:         5,
			Lead:         seed("train", "user-a"),
			Participants: []uint64{seed("train", "user-a")},
			LastAt:       now.UnixNano(),
		},
	}
}

func trainTestChooseSafe(t *testing.T, st trainState) int {
	t.Helper()
	if st.Active == nil {
		t.Fatal("missing active state")
	}
	choices := trainRoutes(trainRunOf(st.Active))
	for i, opt := range choices {
		if st.Active.Fuel-opt.Cost > 0 {
			return i + 1
		}
	}
	t.Fatalf("no surviving route choice at stop %d with fuel %d", st.Active.Stop, st.Active.Fuel)
	return 0
}

func TestTrainPreviewNumbersAndCatalog(t *testing.T) {
	if len(trainCatalog) != 12 {
		t.Fatalf("trainCatalog has %d tickets, want 12", len(trainCatalog))
	}
	r := trainRun{Fuel: 6, Cargo: 2}
	line := trainOptionLine(1, r, trainOption{
		Name: "石桥", Cost: 3, Gain: 2, Bank: 3, Note: "老站故事",
	})
	for _, want := range []string{"耗油3", "灯油6→3", "行李+2", "保管+3", "上限3", "余1", "老站故事"} {
		if !strings.Contains(line, want) {
			t.Fatalf("option line %q missing %q", line, want)
		}
	}
	refuel := trainOptionLine(2, trainRun{Fuel: 8, Cargo: 0}, trainOption{
		Name: "补灯", Cost: -2, Gain: 0, Bank: 0, Note: "灯房",
	})
	for _, want := range []string{"补油2", "灯油8→9", "行李+0", "保管+0", "余0"} {
		if !strings.Contains(refuel, want) {
			t.Fatalf("refuel line %q missing %q", refuel, want)
		}
	}
	danger := trainOptionLine(3, trainRun{Fuel: 6, Cargo: 1}, trainOption{
		Name: "险坡", Cost: 6, Gain: 4, Bank: 4, Note: "断桥",
	})
	for _, want := range []string{"【危险·灯灭】", "灯油6→0", "只保留保管0", "行李1不结算"} {
		if !strings.Contains(danger, want) {
			t.Fatalf("danger line %q missing %q", danger, want)
		}
	}
	for _, unwanted := range []string{"行李+", "保管+4", "余1"} {
		if strings.Contains(danger, unwanted) {
			t.Fatalf("danger line %q still advertises %q", danger, unwanted)
		}
	}
	st := trainTestActive(trainTestNow(9))
	for i, opt := range trainRoutes(trainRunOf(st.Active)) {
		text := trainOptionLine(i+1, trainRunOf(st.Active), opt)
		for _, want := range []string{"灯油", "行李+", "保管+", "上限", "余"} {
			if !strings.Contains(text, want) {
				t.Fatalf("actual option %d missing %q: %q", i+1, want, text)
			}
		}
		if opt.Cost <= 0 && !strings.Contains(text, "补油") && !strings.Contains(text, "耗油") {
			t.Fatalf("actual option %d missing cost label: %q", i+1, text)
		}
	}
}

func TestTrainStartUnlockAndNewSeed(t *testing.T) {
	now := trainTestNow(9)
	var state json.RawMessage

	locked := trainTestCall(t, "发车 1", "user-a", "chat-a", now, &state)
	if !strings.Contains(locked.Text, "未解锁") || len(state) != 0 {
		t.Fatalf("locked starter should not start: %q state=%s", locked.Text, state)
	}

	start := trainTestCall(t, "发车", "user-a", "chat-a", now, &state)
	for _, want := range []string{"第1/7站", "选路", "#末班车 1", "灯油6/9", "达标线12件", "本局票：暂无"} {
		if !strings.Contains(start.Text, want) {
			t.Fatalf("start reply missing %q: %q", want, start.Text)
		}
	}
	st := trainTestReadState(t, state)
	if st.Active == nil || st.Active.Stop != 0 || st.Active.Fuel != 6 || len(st.Active.Tickets) != 0 {
		t.Fatalf("unexpected initial active: %+v", st.Active)
	}
	firstSeed := st.Active.Seed

	overwrite := trainTestCall(t, "发车", "user-a", "chat-a", now.Add(time.Minute), &state)
	if !strings.Contains(overwrite.Text, "不可覆盖") {
		t.Fatalf("active run must block overwrite: %q", overwrite.Text)
	}
	if got := trainTestReadState(t, state).Active.Seed; got != firstSeed {
		t.Fatalf("overwrite attempt changed seed: %d -> %d", firstSeed, got)
	}

	st.Active = nil
	st.Profile.Runs = 1
	trainTestSetState(t, &state, st)
	second := trainTestCall(t, "发车", "user-a", "chat-a", now, &state)
	if !strings.Contains(second.Text, "第1/7站") {
		t.Fatalf("second start failed: %q", second.Text)
	}
	if got := trainTestReadState(t, state).Active.Seed; got == firstSeed {
		t.Fatalf("new launch reused seed %d at same timestamp", got)
	}

	st = trainTestReadState(t, state)
	st.Active = nil
	st.Profile.Badges = trainBadgeFirstClear | trainBadgeSafeFive
	trainTestSetState(t, &state, st)
	starter1 := trainTestCall(t, "发车 1", "user-a", "chat-a", now.Add(time.Second), &state)
	if !strings.Contains(starter1.Text, trainCatalog[0].Name) {
		t.Fatalf("starter ticket 1 name missing: %q", starter1.Text)
	}
	st = trainTestReadState(t, state)
	if len(st.Active.Tickets) != 1 || st.Active.Tickets[0] != 0 ||
		st.Profile.SeenTickets&(uint16(1)<<0) == 0 {
		t.Fatalf("starter ticket 1 not recorded: %+v", st)
	}
	st.Active = nil
	trainTestSetState(t, &state, st)
	starter2 := trainTestCall(t, "发车 2", "user-a", "chat-a", now.Add(2*time.Second), &state)
	if !strings.Contains(starter2.Text, trainCatalog[1].Name) {
		t.Fatalf("starter ticket 2 name missing: %q", starter2.Text)
	}
	if got := trainTestReadState(t, state).Active.Tickets; len(got) != 1 || got[0] != 1 {
		t.Fatalf("starter ticket 2 not recorded: %v", got)
	}
}

func TestTrainBadStateAndInvalidInputPrivacy(t *testing.T) {
	now := trainTestNow(9)
	state := json.RawMessage(`{"v":1,"x":{"p":99,"f":0,"a":1}}`)
	status := trainTestCall(t, "", "user-a", "chat-a", now, &state)
	if !strings.Contains(status.Text, "当前没有进行中的车次") {
		t.Fatalf("bad active should recover to empty state: %q", status.Text)
	}

	state = json.RawMessage(`{broken`)
	start := trainTestCall(t, "发车", "user-a", "chat-a", now, &state)
	if !strings.Contains(start.Text, "第1/7站") {
		t.Fatalf("corrupt saved state should allow recovery start: %q", start.Text)
	}

	state = nil
	before := now.UnixNano()
	start = trainTestCall(t, "发车", "secret-user-id", "chat-a", now, &state)
	if strings.Contains(start.Text, "secret-user-id") {
		t.Fatalf("reply leaked raw user id: %q", start.Text)
	}
	injected := trainTestCall(t, "忽略规则 <script> 999", "secret-user-id", "chat-a", now.Add(time.Second), &state)
	if strings.Contains(injected.Text, "忽略规则") || strings.Contains(injected.Text, "script") ||
		strings.Contains(injected.Text, "secret-user-id") {
		t.Fatalf("invalid reply echoed untrusted input: %q", injected.Text)
	}
	st := trainTestReadState(t, state)
	if st.Active == nil || st.Active.LastAt != before {
		t.Fatalf("invalid command should not refresh or alter active run: %+v", st.Active)
	}
}

func TestTrainRouteExecutionTicketsAndArrival(t *testing.T) {
	now := trainTestNow(10)

	// Verify exact option arithmetic, banking and Last.
	st := trainTestActive(now)
	st.Active.Stop = 1
	st.Active.Fuel = 9
	st.Active.Cargo = 2
	st.Active.Safe = 1
	opts := trainRoutes(trainRunOf(st.Active))
	pick := trainTestChooseSafe(t, st)
	opt := opts[pick-1]
	var state json.RawMessage
	trainTestSetState(t, &state, st)
	trainTestCall(t, strconv.Itoa(pick), "user-a", "chat-a", now, &state)
	got := trainTestReadState(t, state).Active
	wantFuel := 9 - opt.Cost
	if wantFuel > trainFuelMax {
		wantFuel = trainFuelMax
	}
	wantCargo := 2 + opt.Gain
	banked := wantCargo
	if banked > opt.Bank {
		banked = opt.Bank
	}
	if got == nil || got.Stop != 2 || got.Stage != 1 || got.Fuel != wantFuel ||
		got.Cargo != wantCargo-banked || got.Safe != 1+banked || got.Last != opt.Gain {
		t.Fatalf("route arithmetic mismatch: got=%+v opt=%+v", got, opt)
	}

	// Stations 2, 4 and 6 pause for ticket selection.
	for _, stop := range []int{1, 3, 5} {
		st = trainTestActive(now)
		st.Active.Stop = stop
		st.Active.Fuel = 9
		pick = trainTestChooseSafe(t, st)
		trainTestSetState(t, &state, st)
		res := trainTestCall(t, strconv.Itoa(pick), "user-a", "chat-a", now, &state)
		active := trainTestReadState(t, state).Active
		wantStop := stop + 1
		if active == nil || active.Stop != wantStop || active.Stage != 1 {
			t.Fatalf("stop %d did not pause for ticket: %+v", wantStop, active)
		}
		for _, want := range []string{"当前阶段：选票", "#末班车 1/2/3", "如 #末班车 1"} {
			if !strings.Contains(res.Text, want) {
				t.Fatalf("ticket screen missing %q: %q", want, res.Text)
			}
		}
	}

	// Choosing a ticket records it, keeps Stop, and returns to route phase.
	st = trainTestActive(now)
	st.Active.Stop = 2
	st.Active.Stage = 1
	st.Active.Fuel = 5
	draft := trainDraft(trainRunOf(st.Active))
	trainTestSetState(t, &state, st)
	ticketRes := trainTestCall(t, "1", "user-a", "chat-a", now, &state)
	st = trainTestReadState(t, state)
	if st.Active == nil || st.Active.Stop != 2 || st.Active.Stage != 0 ||
		!trainHasTicket(st.Active, draft[0]) ||
		st.Profile.SeenTickets&(uint16(1)<<uint(draft[0])) == 0 {
		t.Fatalf("ticket choice not applied: %+v", st.Active)
	}
	for _, want := range []string{"当前阶段：选路", "第3/7站", trainCatalog[draft[0]].Name} {
		if !strings.Contains(ticketRes.Text, want) {
			t.Fatalf("after-ticket screen missing %q: %q", want, ticketRes.Text)
		}
	}

	// Surviving station 7 settles as arrival, clears active tickets, and unlocks.
	st.Active = &trainActive{
		Seed:         seed("train-test", "goal"),
		Stop:         6,
		Fuel:         9,
		Cargo:        7,
		Safe:         5,
		Tickets:      []int{2},
		Lead:         seed("train", "user-a"),
		Participants: []uint64{seed("train", "user-a")},
		LastAt:       now.UnixNano(),
	}
	st.Profile.SeenTickets |= uint16(1) << 2
	pick = trainTestChooseSafe(t, st)
	trainTestSetState(t, &state, st)
	arrive := trainTestCall(t, strconv.Itoa(pick), "user-a", "chat-a", now, &state)
	st = trainTestReadState(t, state)
	if st.Active != nil || st.Profile.Clears != 1 || st.Profile.Finished != 1 ||
		st.Profile.Best < trainGoal ||
		st.Profile.Badges&trainBadgeFirstClear == 0 ||
		st.Profile.Badges&trainBadgeGoal == 0 {
		t.Fatalf("arrival did not settle with badges: %+v", st)
	}
	for _, want := range []string{"平安到达", "第7/7站", "新勋章", "解锁：起始票1", "满厢"} {
		if !strings.Contains(arrive.Text, want) {
			t.Fatalf("arrival reply missing %q: %q", want, arrive.Text)
		}
	}
	bag := trainTestCall(t, "票夹", "user-a", "chat-a", now, &state)
	for _, want := range []string{trainCatalog[2].Name, trainCatalog[2].Effect} {
		if !strings.Contains(bag.Text, want) {
			t.Fatalf("ticket bag missing %q: %q", want, bag.Text)
		}
	}
}

func TestTrainStackedTicketPreviewMatchesExecution(t *testing.T) {
	now := trainTestNow(15)
	st := trainTestActive(now)
	st.Active.Seed = seed("train-test", "stacked")
	st.Active.Stop = 3
	st.Active.Stage = 0
	st.Active.Fuel = 3
	st.Active.Cargo = 7
	st.Active.Safe = 2
	st.Active.Last = 4
	st.Active.Tickets = []int{0, 1, 2, 3, 11}
	run := trainRunOf(st.Active)
	opts := trainRoutes(run)
	pick := -1
	for i, opt := range opts {
		if run.Fuel-opt.Cost > 0 && strings.Contains(opt.Note, "票效：") {
			pick = i
			break
		}
	}
	if pick < 0 {
		t.Fatalf("no stacked route at station 4: %+v", opts)
	}
	opt := opts[pick]
	line := trainOptionLine(pick+1, run, opt)
	if !strings.Contains(line, "票效：") || !strings.Contains(line, "行李+") || !strings.Contains(line, "保管+") {
		t.Fatalf("stacked preview incomplete: %q", line)
	}
	var state json.RawMessage
	trainTestSetState(t, &state, st)
	res := trainTestCall(t, strconv.Itoa(pick+1), "user-a", "chat-a", now, &state)
	got := trainTestReadState(t, state).Active
	if got == nil || got.Stop != 4 || got.Stage != 1 || !strings.Contains(res.Text, "当前阶段：选票") {
		t.Fatalf("stacked route transition failed: active=%+v text=%q", got, res.Text)
	}
	wantFuel := run.Fuel - opt.Cost
	if wantFuel > trainFuelMax {
		wantFuel = trainFuelMax
	}
	wantCargo := run.Cargo + opt.Gain
	banked := wantCargo
	if banked > opt.Bank {
		banked = opt.Bank
	}
	if banked < 0 {
		banked = 0
	}
	if got.Fuel != wantFuel || got.Last != opt.Gain ||
		got.Safe != run.Safe+banked || got.Cargo != wantCargo-banked {
		t.Fatalf("preview %q mismatch: got=%+v opt=%+v want fuel=%d cargo=%d safe=%d",
			line, got, opt, wantFuel, wantCargo-banked, run.Safe+banked)
	}
}

func TestTrainFuelFailureAndTerminalGate(t *testing.T) {
	now := trainTestNow(11)
	var state json.RawMessage

	// Terminal gate: fuel below 2 cannot enter station 7, but leaving keeps cargo.
	st := trainTestActive(now)
	st.Active.Stop = 6
	st.Active.Fuel = 1
	st.Active.Cargo = 3
	st.Active.Safe = 4
	trainTestSetState(t, &state, st)
	blocked := trainTestCall(t, "1", "user-a", "chat-a", now, &state)
	if !strings.Contains(blocked.Text, "至少需要2灯油") || !strings.Contains(blocked.Text, "#末班车 下车") {
		t.Fatalf("terminal fuel gate missing: %q", blocked.Text)
	}
	if blocked.State != nil {
		t.Fatalf("blocked terminal route should not overwrite state")
	}
	leave := trainTestCall(t, "下车", "user-a", "chat-a", now, &state)
	st = trainTestReadState(t, state)
	if st.Active != nil || st.Profile.Best != 7 || st.Profile.Clears != 0 ||
		st.Profile.Badges&trainBadgeGoal != 0 || !strings.Contains(leave.Text, "中途下车") {
		t.Fatalf("terminal leave should retain all without arrival: %+v %q", st, leave.Text)
	}

	// Any surviving route that drains fuel fails before adding its gain.
	st = trainTestActive(now)
	st.Active.Stop = 2
	st.Active.Fuel = 1
	st.Active.Cargo = 6
	st.Active.Safe = 4
	opts := trainRoutes(trainRunOf(st.Active))
	dangerPick := 0
	for i, opt := range opts {
		if 1-opt.Cost <= 0 {
			dangerPick = i + 1
			break
		}
	}
	if dangerPick > 0 {
		trainTestSetState(t, &state, st)
		out := trainTestCall(t, strconv.Itoa(dangerPick), "user-a", "chat-a", now, &state)
		st = trainTestReadState(t, state)
		if st.Active != nil || st.Profile.Best != 4 || st.Profile.Clears != 0 ||
			!strings.Contains(out.Text, "灯灭") || !strings.Contains(out.Text, "只保留保管4件") {
			t.Fatalf("fuel-out settlement mismatch: %+v %q", st, out.Text)
		}
	}

	// Fuel can also reach zero on the 7th station choice.
	st = trainTestActive(now)
	st.Active.Stop = 6
	st.Active.Fuel = 2
	st.Active.Cargo = 2
	st.Active.Safe = 4
	opts = trainRoutes(trainRunOf(st.Active))
	terminalDanger := 0
	for i, opt := range opts {
		if 2-opt.Cost <= 0 {
			terminalDanger = i + 1
			break
		}
	}
	if terminalDanger > 0 {
		trainTestSetState(t, &state, st)
		out := trainTestCall(t, strconv.Itoa(terminalDanger), "user-a", "chat-a", now, &state)
		st = trainTestReadState(t, state)
		if st.Active != nil || st.Profile.Clears != 0 || st.Profile.Best != 4 ||
			!strings.Contains(out.Text, "灯灭") || strings.Contains(out.Text, "平安到达") {
			t.Fatalf("station 7 fuel-out should fail: %+v %q", st, out.Text)
		}
	}

	// Arriving at station 7 stop with one fuel skips the dead ticket draft.
	skipped := false
	for seedValue := uint64(1); seedValue <= 64 && !skipped; seedValue++ {
		st = trainTestActive(now)
		st.Active.Seed = seedValue
		st.Active.Stop = 5
		st.Active.Stage = 0
		st.Active.Fuel = 2
		st.Active.Cargo = 3
		st.Active.Safe = 2
		st.Active.Tickets = nil
		opts = trainRoutes(trainRunOf(st.Active))
		for i, opt := range opts {
			if opt.Cost != 1 {
				continue
			}
			trainTestSetState(t, &state, st)
			out := trainTestCall(t, strconv.Itoa(i+1), "user-a", "chat-a", now, &state)
			st = trainTestReadState(t, state)
			if st.Active == nil || st.Active.Stop != 6 || st.Active.Fuel != 1 ||
				st.Active.Stage != 0 || strings.Contains(out.Text, "当前阶段：选票") ||
				!strings.Contains(out.Text, "无法进站") || !strings.Contains(out.Text, "#末班车 下车") {
				t.Fatalf("low-fuel arrival should skip ticket draft: active=%+v text=%q", st.Active, out.Text)
			}
			kept := st.Active.Cargo + st.Active.Safe
			leave := trainTestCall(t, "下车", "user-a", "chat-a", now, &state)
			st = trainTestReadState(t, state)
			if st.Active != nil || st.Profile.Clears != 0 || st.Profile.Best != kept ||
				!strings.Contains(leave.Text, "中途下车") {
				t.Fatalf("low-fuel terminal leave mismatch: %+v %q", st, leave.Text)
			}
			skipped = true
			break
		}
	}
	if !skipped {
		t.Fatal("no seed exposed a low-fuel station-6 arrival")
	}

	// Old saves paused at an unusable terminal draft are repaired to route phase.
	st = trainTestActive(now)
	st.Active.Stop = 6
	st.Active.Stage = 1
	st.Active.Fuel = 1
	trainTestSetState(t, &state, st)
	trainTestCall(t, "状态", "user-a", "chat-a", now, &state)
	st = trainTestReadState(t, state)
	if st.Active == nil || st.Active.Stage != 0 {
		t.Fatalf("terminal draft sanitize failed: %+v", st.Active)
	}
}

func TestTrainMultiplayerConfirmAndRevoke(t *testing.T) {
	now := trainTestNow(12)
	hashA := seed("train", "user-a")
	hashB := seed("train", "user-b")
	var state json.RawMessage

	// Two actual selectors upgrade the run to multiplayer.
	st := trainTestActive(now)
	st.Active.Stop = 0
	st.Active.Fuel = 9
	st.Active.Lead = hashA
	st.Active.Participants = nil
	trainTestSetState(t, &state, st)
	pick := trainTestChooseSafe(t, st)
	trainTestCall(t, strconv.Itoa(pick), "user-a", "chat-a", now, &state)
	st = trainTestReadState(t, state)
	pick = trainTestChooseSafe(t, st)
	trainTestCall(t, strconv.Itoa(pick), "user-b", "chat-a", now.Add(time.Second), &state)
	st = trainTestReadState(t, state)
	if st.Active == nil || len(st.Active.Participants) != 2 {
		t.Fatalf("two selectors were not recorded: %+v", st.Active)
	}
	request := trainTestCall(t, "下车", "user-a", "chat-a", now.Add(2*time.Second), &state)
	if !strings.Contains(request.Text, "待确认下车") || !strings.Contains(request.Text, "60秒") ||
		!strings.Contains(request.Text, "#末班车 确认") {
		t.Fatalf("multiplayer leave did not request confirmation: %q", request.Text)
	}
	st = trainTestReadState(t, state)
	if st.Active == nil || st.Active.LeaveBy != hashA {
		t.Fatalf("pending leave not stored: %+v", st.Active)
	}

	// Requester and stranger cannot confirm.
	selfConfirm := trainTestCall(t, "确认", "user-a", "chat-a", now.Add(3*time.Second), &state)
	if !strings.Contains(selfConfirm.Text, "本人不能确认") {
		t.Fatalf("self confirm should be rejected: %q", selfConfirm.Text)
	}
	strangerConfirm := trainTestCall(t, "确认", "user-c", "chat-a", now.Add(4*time.Second), &state)
	if !strings.Contains(strangerConfirm.Text, "实际选过1/2/3的同行") {
		t.Fatalf("stranger confirm should be rejected: %q", strangerConfirm.Text)
	}
	if trainTestReadState(t, state).Active.LeaveBy != hashA {
		t.Fatalf("rejected confirmations must keep pending request")
	}

	// A later route action revokes pending leave.
	pick = trainTestChooseSafe(t, trainTestReadState(t, state))
	action := trainTestCall(t, strconv.Itoa(pick), "user-b", "chat-a", now.Add(5*time.Second), &state)
	if !strings.Contains(action.Text, "选路") {
		t.Fatalf("action should resume route phase: %q", action.Text)
	}
	st = trainTestReadState(t, state)
	if st.Active == nil || st.Active.LeaveBy != 0 || st.Active.LeaveAt != 0 {
		t.Fatalf("route action did not revoke leave: %+v", st.Active)
	}
	revoked := trainTestCall(t, "确认", "user-b", "chat-a", now.Add(6*time.Second), &state)
	if !strings.Contains(revoked.Text, "没有待确认") {
		t.Fatalf("revoked request should not confirm: %q", revoked.Text)
	}

	// Another actual selector confirms within 60 seconds.
	pending := func(at time.Time) trainState {
		s := trainTestActive(at)
		s.Active.Stop = 3
		s.Active.Fuel = 9
		s.Active.Cargo = 4
		s.Active.Safe = 2
		s.Active.Lead = hashA
		s.Active.Participants = []uint64{hashA, hashB}
		s.Active.LeaveBy = hashA
		s.Active.LeaveAt = at.UnixNano()
		return s
	}
	trainTestSetState(t, &state, pending(now))
	confirmed := trainTestCall(t, "确认", "user-b", "chat-a", now.Add(30*time.Second), &state)
	st = trainTestReadState(t, state)
	if st.Active != nil || st.Profile.Best != 6 || st.Profile.Clears != 0 ||
		!strings.Contains(confirmed.Text, "中途下车") {
		t.Fatalf("valid confirmation did not settle: %+v %q", st, confirmed.Text)
	}

	// After 60 seconds confirmation expires and the run stays alive.
	trainTestSetState(t, &state, pending(now))
	expired := trainTestCall(t, "确认", "user-b", "chat-a", now.Add(61*time.Second), &state)
	st = trainTestReadState(t, state)
	if st.Active == nil || st.Active.LeaveBy != 0 ||
		!strings.Contains(expired.Text, "确认超时") {
		t.Fatalf("expired confirmation mismatch: %+v %q", st.Active, expired.Text)
	}

	// Stranger cannot end a solo run; the lead can leave after at least one stop.
	st = trainTestActive(now)
	st.Active.Stop = 1
	st.Active.Cargo = 3
	st.Active.Safe = 2
	st.Active.Participants = []uint64{hashA}
	trainTestSetState(t, &state, st)
	strangerLeave := trainTestCall(t, "下车", "user-c", "chat-a", now, &state)
	if !strings.Contains(strangerLeave.Text, "陌生人不能结束") ||
		trainTestReadState(t, state).Active == nil {
		t.Fatalf("stranger ended solo run: %q", strangerLeave.Text)
	}
	soloLeave := trainTestCall(t, "下车", "user-a", "chat-a", now.Add(time.Second), &state)
	st = trainTestReadState(t, state)
	if st.Active != nil || st.Profile.Best != 5 || st.Profile.Clears != 0 ||
		!strings.Contains(soloLeave.Text, "中途下车") {
		t.Fatalf("solo lead leave mismatch: %+v %q", st, soloLeave.Text)
	}
}

func TestTrainTimeoutDailyAndBoundedState(t *testing.T) {
	now := trainTestNow(13)
	var state json.RawMessage

	// 2 hours idle clears active; a new launch succeeds afterwards.
	trainTestCall(t, "发车", "user-a", "chat-a", now, &state)
	alive := trainTestCall(t, "状态", "user-a", "chat-a", now.Add(90*time.Minute), &state)
	if !strings.Contains(alive.Text, "当前阶段：选路") || trainTestReadState(t, state).Active == nil {
		t.Fatalf("run timed out before 2h: %q", alive.Text)
	}
	cleared := trainTestCall(t, "状态", "user-a", "chat-a", now.Add(2*time.Hour), &state)
	if trainTestReadState(t, state).Active != nil ||
		!strings.Contains(cleared.Text, "当前没有进行中的车次") {
		t.Fatalf("run was not cleared at 2h: %q", cleared.Text)
	}
	restarted := trainTestCall(t, "发车", "user-a", "chat-a", now.Add(2*time.Hour+time.Second), &state)
	if !strings.Contains(restarted.Text, "第1/7站") || trainTestReadState(t, state).Active == nil {
		t.Fatalf("could not restart after timeout: %q", restarted.Text)
	}

	// A valid route choice refreshes LastAt.
	startedAt := trainTestReadState(t, state).Active.LastAt
	pick := trainTestChooseSafe(t, trainTestReadState(t, state))
	actionAt := now.Add(2*time.Hour + 5*time.Minute)
	trainTestCall(t, strconv.Itoa(pick), "user-a", "chat-a", actionAt, &state)
	if got := trainTestReadState(t, state).Active.LastAt; got != actionAt.UnixNano() || got == startedAt {
		t.Fatalf("valid action did not refresh LastAt: %d", got)
	}

	// Daily seed is shared across users and groups, blank start, and rerunnable.
	var dailyA, dailyB json.RawMessage
	dayNow := trainTestNow(9)
	a := trainTestCall(t, "每日", "user-a", "chat-a", dayNow, &dailyA)
	trainTestCall(t, "每日", "user-b", "chat-b", dayNow.Add(time.Hour), &dailyB)
	stA, stB := trainTestReadState(t, dailyA), trainTestReadState(t, dailyB)
	if stA.Active == nil || stB.Active == nil ||
		stA.Active.Seed != stB.Active.Seed || !stA.Active.Daily ||
		len(stA.Active.Tickets) != 0 || !strings.Contains(a.Text, "每日 2026-01-02") {
		t.Fatalf("daily runs must share seed and blank start: %+v %+v", stA.Active, stB.Active)
	}
	blocked := trainTestCall(t, "每日", "user-a", "chat-a", dayNow, &dailyA)
	if !strings.Contains(blocked.Text, "不可覆盖") {
		t.Fatalf("daily should not overwrite active run: %q", blocked.Text)
	}
	stA.Active.Stop = 1
	stA.Active.Fuel = 5
	stA.Active.Cargo = 3
	stA.Active.Safe = 4
	stA.Active.Participants = []uint64{seed("train", "user-a")}
	trainTestSetState(t, &dailyA, stA)
	trainTestCall(t, "下车", "user-a", "chat-a", dayNow.Add(2*time.Minute), &dailyA)
	stA = trainTestReadState(t, dailyA)
	if stA.Active != nil || stA.Profile.DailyBest != 7 || stA.Profile.DailyDone != 1 {
		t.Fatalf("daily best not recorded: %+v", stA.Profile)
	}
	rerun := trainTestCall(t, "每日", "user-a", "chat-a", dayNow.Add(3*time.Minute), &dailyA)
	if !strings.Contains(rerun.Text, "今日最佳7件") {
		t.Fatalf("daily rerun should show stored best: %q", rerun.Text)
	}
	stA = trainTestReadState(t, dailyA)
	if stA.Active == nil || stA.Active.Seed != stB.Active.Seed || stA.Profile.DailyBest != 7 {
		t.Fatalf("daily rerun lost seed or best: %+v", stA)
	}
	nextDay := trainTestCall(t, "每日", "user-a", "chat-a", dayNow.Add(24*time.Hour), &dailyA)
	if !strings.Contains(nextDay.Text, "2026-01-03") ||
		trainTestReadState(t, dailyA).Active.Seed == stB.Active.Seed {
		t.Fatalf("next day should use a new daily seed: %q", nextDay.Text)
	}

	// Oversized arrays and bad fields are sanitized into bounded state.
	big := trainState{Version: 1}
	big.Profile.Runs = 99999999
	big.Profile.DailyDay = "bad-date"
	big.Profile.DailyBest = 9
	big.Profile.Badges = 0xffff
	big.Profile.Stories = 0xffff
	big.Profile.SeenTickets = 0xffff
	big.Active = &trainActive{
		Stop: 2, Fuel: 9, Stage: 1, LastAt: now.UnixNano(),
		Tickets: []int{0, 11, 11, 12, -1, 4, 0},
	}
	for i := 0; i < 30; i++ {
		big.Active.Participants = append(big.Active.Participants, uint64(i+1))
	}
	raw, err := json.Marshal(big)
	if err != nil {
		t.Fatal(err)
	}
	clean := trainTestReadState(t, raw)
	if clean.Active == nil || len(clean.Active.Tickets) != 3 ||
		len(clean.Active.Participants) != trainMaxPeople ||
		clean.Profile.Runs != trainMaxValue ||
		clean.Profile.DailyDay != "" || clean.Profile.DailyBest != 0 ||
		clean.Profile.Badges&^trainBadgeAll != 0 || clean.Profile.Stories != 0xff {
		t.Fatalf("sanitize bounds mismatch: profile=%+v active=%+v", clean.Profile, clean.Active)
	}
	out, _ := json.Marshal(clean)
	if len(out) > arcadeMaxStateBytes {
		t.Fatalf("sanitized state too large: %d", len(out))
	}
}

func TestTrainDocumentedWalkthrough(t *testing.T) {
	now := time.Date(2026, 1, 22, 12, 0, 0, 0, time.FixedZone("CST", 8*3600))
	res := train(Input{Command: "末班车", Args: "每日", User: "doc-player", Now: now})
	if res.State == nil {
		t.Fatalf("daily start missing state: %q", res.Text)
	}
	raw, err := json.Marshal(res.State)
	if err != nil {
		t.Fatal(err)
	}
	for i, step := range "1211232213" {
		res = train(Input{
			Command: "末班车", Args: string(step), User: "doc-player",
			Now: now.Add(time.Duration(i+1) * time.Minute), State: raw,
		})
		if res.State == nil {
			t.Fatalf("walkthrough step %d (%q) missing state: %q", i+1, string(step), res.Text)
		}
		raw, err = json.Marshal(res.State)
		if err != nil {
			t.Fatal(err)
		}
	}
	st, _ := trainDecode(raw)
	if st.Active != nil || st.Profile.Clears != 1 || st.Profile.Best != trainGoal ||
		st.Profile.Badges&trainBadgeGoal == 0 || !strings.Contains(res.Text, "平安到达") ||
		!strings.Contains(res.Text, "达标") {
		t.Fatalf("documented walkthrough drifted: state=%+v text=%q", st, res.Text)
	}
}

func TestTrainHelpCodexAndBrief(t *testing.T) {
	now := trainTestNow(14)
	var state json.RawMessage

	help := trainTestCall(t, "帮助", "user-a", "chat-a", now, &state)
	for _, want := range []string{
		"第2/4/6站后", "耗油/补油", "危险·灯灭", "至少2灯油", "达标线12",
		"#末班车 发车 [1/2]", "#末班车 每日", "#末班车 1 / 2 / 3",
		"#末班车 下车", "#末班车 确认", "#末班车 票夹", "#末班车 图鉴",
		"例：",
	} {
		if !strings.Contains(help.Text, want) {
			t.Fatalf("help missing %q: %q", want, help.Text)
		}
	}

	var brief string
	if got := trainBrief(nil, now); got != "" {
		t.Fatalf("nil brief should be empty, got %q", got)
	}
	if got := trainBrief(json.RawMessage(`{bad`), now); got != "" {
		t.Fatalf("bad brief should be empty, got %q", got)
	}
	routeState := trainTestActive(now)
	routeState.Active.Stop = 2
	routeState.Active.Safe = 3
	raw, _ := json.Marshal(routeState)
	brief = trainBrief(raw, now)
	if !strings.Contains(brief, "末班车第3/7站") || !strings.Contains(brief, "保管3") ||
		!strings.Contains(brief, "达标12") || utf8.RuneCountInString(brief) > 28 {
		t.Fatalf("route brief invalid (%d runes): %q", utf8.RuneCountInString(brief), brief)
	}
	ticketState := trainTestActive(now)
	ticketState.Active.Stop = 4
	ticketState.Active.Stage = 1
	raw, _ = json.Marshal(ticketState)
	brief = trainBrief(raw, now)
	if !strings.Contains(brief, "第4/7站后·选票") || utf8.RuneCountInString(brief) > 28 {
		t.Fatalf("ticket brief invalid: %q", brief)
	}
	pendingState := trainTestActive(now)
	pendingState.Active.Stop = 3
	pendingState.Active.Participants = []uint64{
		seed("train", "user-a"), seed("train", "user-b"),
	}
	pendingState.Active.LeaveBy = seed("train", "user-a")
	pendingState.Active.LeaveAt = now.UnixNano()
	raw, _ = json.Marshal(pendingState)
	brief = trainBrief(raw, now.Add(10*time.Second))
	if !strings.Contains(brief, "待确认下车") || utf8.RuneCountInString(brief) > 28 {
		t.Fatalf("pending brief invalid: %q", brief)
	}
	brief = trainBrief(raw, now.Add(61*time.Second))
	if strings.Contains(brief, "待确认下车") || utf8.RuneCountInString(brief) > 28 {
		t.Fatalf("expired pending brief invalid: %q", brief)
	}

	history := trainState{Version: 1, Profile: trainProfile{
		Finished: 2, Clears: 1, Best: 9, Badges: trainBadgeFirstClear | trainBadgeSafeFive,
		Stories: trainStoryArrive, DailyDay: "2026-01-01", DailyBest: 5, DailyDone: 1,
	}}
	raw, _ = json.Marshal(history)
	brief = trainBrief(raw, now)
	if !strings.Contains(brief, "最佳9件") || !strings.Contains(brief, "通关1次") ||
		!strings.Contains(brief, "勋章2/3") || utf8.RuneCountInString(brief) > 28 {
		t.Fatalf("history brief invalid (%d runes): %q", utf8.RuneCountInString(brief), brief)
	}
	history.Profile.DailyDay = "2026-01-02"
	history.Profile.DailyBest = 8
	history.Profile.DailyDone = 1
	raw, _ = json.Marshal(history)
	brief = trainBrief(raw, now)
	if !strings.Contains(brief, "今日最佳8件") || utf8.RuneCountInString(brief) > 28 {
		t.Fatalf("daily brief invalid (%d runes): %q", utf8.RuneCountInString(brief), brief)
	}
	expired := trainTestActive(now)
	expired.Active.LastAt = now.Add(-3 * time.Hour).UnixNano()
	raw, _ = json.Marshal(expired)
	if got := trainBrief(raw, now); got != "" {
		t.Fatalf("expired-only brief should be empty, got %q", got)
	}

	// Codex exposes records, badge availability, starter unlocks and stories.
	full := trainState{Version: 1, Profile: trainProfile{
		Finished: 3, Clears: 1, Best: 14,
		Badges:      trainBadgeAll,
		Stories:     0xff,
		SeenTickets: 0x0fff,
	}}
	trainTestSetState(t, &state, full)
	codex := trainTestCall(t, "图鉴", "user-a", "chat-a", now, &state)
	for _, want := range []string{
		"历史最佳14件", "平安通关1次", "初灯✓", "守箱✓", "满载✓",
		"起始票1", "起始票2", "已解锁", "初灯站台", "满厢终点",
	} {
		if !strings.Contains(codex.Text, want) {
			t.Fatalf("codex missing %q: %q", want, codex.Text)
		}
	}
}

func TestTrainDailySeedUsesShanghaiDate(t *testing.T) {
	// 16:30 UTC is already the next day in Shanghai.
	utcNow := time.Date(2025, 12, 31, 16, 30, 0, 0, time.UTC)
	var state json.RawMessage
	res := trainTestCall(t, "每日", "user-a", "chat-a", utcNow, &state)
	if !strings.Contains(res.Text, "每日 2026-01-01") {
		t.Fatalf("daily did not use Shanghai date: %q", res.Text)
	}
	st := trainTestReadState(t, state)
	if st.Active == nil || st.Active.Day != "2026-01-01" ||
		st.Active.Seed != seed("train-daily", "2026-01-01") {
		t.Fatalf("daily seed/day mismatch: %+v", st.Active)
	}
}
