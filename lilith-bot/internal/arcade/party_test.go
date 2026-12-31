package arcade

import (
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func partyTestNow() time.Time {
	return time.Date(2026, 1, 2, 12, 0, 0, 0, time.FixedZone("CST", 8*3600))
}

func partyTestInput(cmd, args, user, chat, key string, state any, now time.Time) Input {
	in := Input{
		Command: cmd,
		Args:    args,
		Bot:     "party-test-bot",
		Chat:    chat,
		User:    user,
		Key:     key,
		Now:     now,
	}
	if state != nil {
		raw, err := json.Marshal(state)
		if err != nil {
			panic(err)
		}
		in.State = raw
	}
	return in
}

func partyTestDecode(t *testing.T, result Result) partyState {
	t.Helper()
	if result.State == nil {
		t.Fatalf("expected state, text=%q", result.Text)
	}
	raw, err := json.Marshal(result.State)
	if err != nil {
		t.Fatal(err)
	}
	var state partyState
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatal(err)
	}
	return state
}

func partyTestNoLeak(t *testing.T, text string, secrets ...string) {
	t.Helper()
	for _, secret := range secrets {
		if strings.Contains(text, secret) {
			t.Fatalf("output leaked %q: %s", secret, text)
		}
	}
}

func TestPartyDuelStrategyAndGuards(t *testing.T) {
	now := partyTestNow()
	chat := "duel-strategy"
	u1, u2, outsider := "secret-u1", "secret-u2", "secret-u3"

	first := party(partyTestInput("擂台", "", u1, chat, "k1", nil, now))
	partyTestNoLeak(t, first.Text, u1, chat)
	if !strings.Contains(first.Text, "加入") || !strings.Contains(first.Text, "陪练") {
		t.Fatalf("missing onboarding: %s", first.Text)
	}
	state := partyTestDecode(t, first)
	if state.Duel == nil || state.Duel.Mode != partyDuelModeWait {
		t.Fatalf("bad waiting state: %+v", state.Duel)
	}

	ownJoin := party(partyTestInput("擂台", "加入", u1, chat, "k2", &state, now))
	if strings.Contains(ownJoin.Text, "开打") {
		t.Fatalf("owner joined self: %s", ownJoin.Text)
	}

	joined := party(partyTestInput("擂台", "加入", u2, chat, "k3", &state, now))
	partyTestNoLeak(t, joined.Text, u1, u2, chat)
	state = partyTestDecode(t, joined)
	if state.Duel == nil || state.Duel.Mode != partyDuelModeFight || state.Duel.Turn != 1 {
		t.Fatalf("join failed: %+v", state.Duel)
	}

	steal := party(partyTestInput("擂台", "快攻", outsider, chat, "k4", &state, now))
	if steal.State != nil || !strings.Contains(steal.Text, "旁观者") {
		t.Fatalf("outsider stole turn: %+v", steal)
	}
	outOfTurn := party(partyTestInput("擂台", "快攻", u2, chat, "k5", &state, now))
	if outOfTurn.State != nil || !strings.Contains(outOfTurn.Text, "轮到") {
		t.Fatalf("out-of-turn action accepted: %+v", outOfTurn)
	}

	charged := party(partyTestInput("擂台", "蓄力", u1, chat, "k6", &state, now))
	state = partyTestDecode(t, charged)
	if state.Duel.Qi1 != 4 || state.Duel.Turn != 2 {
		t.Fatalf("charge did not update: %+v", state.Duel)
	}

	guarded := party(partyTestInput("擂台", "格挡", u2, chat, "k7", &state, now))
	state = partyTestDecode(t, guarded)
	if state.Duel.Stance2 != "guard" || state.Duel.Round != 2 || state.Duel.Turn != 1 {
		t.Fatalf("guard/turn flow wrong: %+v", state.Duel)
	}

	broken := party(partyTestInput("擂台", "破防", u1, chat, "k8", &state, now))
	state = partyTestDecode(t, broken)
	if state.Duel.HP2 != 8 || state.Duel.Stance2 != "" || state.Duel.Turn != 2 {
		t.Fatalf("break did not counter guard: %+v", state.Duel)
	}
}

func TestPartyDuelTimeoutsSoloAndForfeit(t *testing.T) {
	now := partyTestNow()

	waitChat := "duel-wait-timeout"
	started := party(partyTestInput("擂台", "发起", "u-wait", waitChat, "w1", nil, now))
	state := partyTestDecode(t, started)
	expired := party(partyTestInput("擂台", "加入", "u-other", waitChat, "w2", &state, now.Add(4*time.Minute)))
	state = partyTestDecode(t, expired)
	if state.Duel != nil || !strings.Contains(expired.Text, "超时") {
		t.Fatalf("wait timeout failed: %+v %s", state.Duel, expired.Text)
	}

	soloChat := "duel-solo"
	solo := party(partyTestInput("擂台", "陪练", "u-solo-secret", soloChat, "s1", nil, now))
	partyTestNoLeak(t, solo.Text, "u-solo-secret", soloChat)
	state = partyTestDecode(t, solo)
	if state.Duel == nil || state.Duel.Mode != partyDuelModeSolo {
		t.Fatalf("solo not started: %+v", state.Duel)
	}
	turn := party(partyTestInput("擂台", "蓄力", "u-solo-secret", soloChat, "s2", &state, now))
	state = partyTestDecode(t, turn)
	if state.Duel == nil || state.Duel.Round != 2 || state.Duel.Turn != 1 {
		t.Fatalf("solo round did not advance: %+v", state.Duel)
	}
	if !strings.Contains(turn.Text, "陪练木偶") {
		t.Fatalf("missing practice opponent: %s", turn.Text)
	}
	endSolo := party(partyTestInput("擂台", "认输", "u-solo-secret", soloChat, "s3", &state, now))
	state = partyTestDecode(t, endSolo)
	if state.Duel != nil {
		t.Fatalf("solo forfeit failed: %+v", state.Duel)
	}

	fightChat := "duel-turn-timeout"
	first := party(partyTestInput("擂台", "", "u-a", fightChat, "f1", nil, now))
	state = partyTestDecode(t, first)
	join := party(partyTestInput("擂台", "加入", "u-b", fightChat, "f2", &state, now))
	state = partyTestDecode(t, join)
	timedOut := party(partyTestInput("擂台", "状态", "u-a", fightChat, "f3", &state, now.Add(61*time.Second)))
	state = partyTestDecode(t, timedOut)
	if state.Duel != nil || !strings.Contains(timedOut.Text, "超时") || !strings.Contains(timedOut.Text, "获胜") {
		t.Fatalf("turn timeout failed: %+v %s", state.Duel, timedOut.Text)
	}
}

func TestPartyDuelMaxRoundsAndBadState(t *testing.T) {
	now := partyTestNow()
	u1, u2 := "max-u1", "max-u2"
	state := partyState{
		Version: partyStateVersion,
		Duel: &partyDuel{
			Mode:     partyDuelModeFight,
			User1:    partyUserID(u1),
			User2:    partyUserID(u2),
			Name1:    alias(u1),
			Name2:    alias(u2),
			HP1:      10,
			HP2:      10,
			Qi1:      2,
			Qi2:      2,
			Round:    partyDuelMaxRounds,
			Turn:     2,
			Deadline: now.Add(time.Minute).UnixNano(),
		},
	}
	last := party(partyTestInput("擂台", "蓄力", u2, "max-round", "m1", &state, now))
	state = partyTestDecode(t, last)
	if state.Duel != nil || !strings.Contains(last.Text, "6回合打满") {
		t.Fatalf("round cap failed: %+v %s", state.Duel, last.Text)
	}

	bad := Input{
		Command: "擂台",
		Args:    "状态",
		Bot:     "party-test-bot",
		Chat:    "bad-state",
		User:    "safe-user",
		Key:     "b1",
		Now:     now,
		State:   json.RawMessage(`{"v":1,"duel":{"mode":"fight","n1":"secret-user-content"}}`),
	}
	reset := party(bad)
	partyTestNoLeak(t, reset.Text, "secret-user-content", "safe-user")
	state = partyTestDecode(t, reset)
	if state.Duel != nil || !strings.Contains(reset.Text, "已重置") {
		t.Fatalf("bad state was not reset: %+v %s", state.Duel, reset.Text)
	}
}

func partyTestStartDice(t *testing.T, chat, user string, state *partyState, now time.Time, prefix string, wantBust bool) (Result, partyState) {
	t.Helper()
	for i := 0; i < 200; i++ {
		key := prefix + "-" + strconv.Itoa(i)
		res := party(partyTestInput("碰运气", "", user, chat, key, state, now))
		partyTestNoLeak(t, res.Text, user, chat, key)
		next := partyTestDecode(t, res)
		isBust := strings.Contains(res.Text, "对子熄火")
		if isBust == wantBust {
			return res, next
		}
	}
	t.Fatalf("could not find dice key with bust=%v", wantBust)
	return Result{}, partyState{}
}

func TestPartyDiceCashBoardAttemptsAndDailyReset(t *testing.T) {
	now := partyTestNow()
	chat := "dice-daily"
	user := "secret-dice-user"

	start, state := partyTestStartDice(t, chat, user, nil, now, "d1", false)
	if state.Dice == nil || len(state.Dice.Active) != 1 || state.Dice.Active[0].Pending <= 0 {
		t.Fatalf("dice start failed: %+v %s", state.Dice, start.Text)
	}
	if !strings.Contains(start.Text, "收手") || !strings.Contains(start.Text, "再掷") {
		t.Fatalf("missing dice choice prompt: %s", start.Text)
	}
	pending := state.Dice.Active[0].Pending

	cash := party(partyTestInput("碰运气", "收手", user, chat, "c1", &state, now))
	partyTestNoLeak(t, cash.Text, user, chat)
	state = partyTestDecode(t, cash)
	if len(state.Dice.Active) != 0 || len(state.Dice.Board) != 1 || state.Dice.Board[0].Score != pending {
		t.Fatalf("cash did not rank score: %+v %s", state.Dice, cash.Text)
	}
	board := party(partyTestInput("碰运气", "榜", user, chat, "b1", &state, now))
	if !strings.Contains(board.Text, "群榜") || !strings.Contains(board.Text, "（你）") {
		t.Fatalf("daily board missing user marker: %s", board.Text)
	}

	for i := 0; i < 2; i++ {
		_, state = partyTestStartDice(t, chat, user, &state, now, "run"+strconv.Itoa(i), false)
		res := party(partyTestInput("碰运气", "收手", user, chat, "cash"+strconv.Itoa(i), &state, now))
		state = partyTestDecode(t, res)
	}
	exhausted := party(partyTestInput("碰运气", "开始", user, chat, "last", &state, now))
	if !strings.Contains(exhausted.Text, "用完") {
		t.Fatalf("daily attempts not limited: %s", exhausted.Text)
	}
	if state.Dice.Plays[0].Used != partyDiceDailyAttempts {
		t.Fatalf("attempt count wrong: %+v", state.Dice.Plays)
	}

	nextDay := now.Add(24 * time.Hour)
	reset := party(partyTestInput("碰运气", "榜", user, chat, "next", &state, nextDay))
	state = partyTestDecode(t, reset)
	if state.Dice.Day != partyDay(nextDay) || len(state.Dice.Board) != 0 || !strings.Contains(reset.Text, "暂无成绩") {
		t.Fatalf("daily reset failed: %+v %s", state.Dice, reset.Text)
	}
}

func TestPartyDiceBustBoundedAndCorruptState(t *testing.T) {
	now := partyTestNow()

	bust, state := partyTestStartDice(t, "dice-bust", "u-bust", nil, now, "x", true)
	if state.Dice == nil || len(state.Dice.Active) != 0 || len(state.Dice.Board) != 0 ||
		!strings.Contains(bust.Text, "归零") {
		t.Fatalf("bust handling wrong: %+v %s", state.Dice, bust.Text)
	}

	dice := partyDiceFresh(partyDay(now))
	dice.Seq = 100
	for i := 0; i < partyDiceBoardLimit; i++ {
		dice.Board = append(dice.Board, partyDiceRank{User: uint64(1000 + i), Name: "甲", Score: 30 - i, Order: i + 1})
	}
	for i := 0; i < partyDiceActiveLimit; i++ {
		dice.Active = append(dice.Active, partyDiceRun{User: uint64(2000 + i), Name: "乙", Pending: 5, Rolls: 1, Order: 20 + i})
	}
	for i := 0; i < partyDicePlaysLimit; i++ {
		dice.Plays = append(dice.Plays, partyDicePlay{User: uint64(3000 + i), Used: 1})
	}
	boundedState := partyState{Version: partyStateVersion, Dice: dice}
	start := party(partyTestInput("碰运气", "开始", "new-user", "dice-bounded", "new-start", &boundedState, now))
	boundedState = partyTestDecode(t, start)
	if len(boundedState.Dice.Board) > partyDiceBoardLimit ||
		len(boundedState.Dice.Active) > partyDiceActiveLimit ||
		len(boundedState.Dice.Plays) > partyDicePlaysLimit {
		t.Fatalf("dice state exceeded bounds: %+v", boundedState.Dice)
	}

	bad := Input{
		Command: "碰运气",
		Args:    "榜",
		Bot:     "party-test-bot",
		Chat:    "dice-bad",
		User:    "safe-dice",
		Key:     "bad1",
		Now:     now,
		State:   json.RawMessage(`{broken`),
	}
	recovered := party(bad)
	partyTestNoLeak(t, recovered.Text, "safe-dice", "dice-bad")
	boundedState = partyTestDecode(t, recovered)
	if boundedState.Dice == nil || !strings.Contains(recovered.Text, "已重置") {
		t.Fatalf("corrupt dice state not reset: %+v %s", boundedState.Dice, recovered.Text)
	}
}

func TestPartyConcurrentIsolatedChats(t *testing.T) {
	now := partyTestNow()
	var wg sync.WaitGroup
	errs := make(chan string, 8)
	for i := 0; i < 8; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			chat := "parallel-" + strconv.Itoa(i)
			res := party(partyTestInput("擂台", "陪练", "user-"+strconv.Itoa(i), chat, "p"+strconv.Itoa(i), nil, now))
			if res.State == nil || !strings.Contains(res.Text, "陪练木偶") {
				errs <- chat + ": " + res.Text
			}
		}()
	}
	wg.Wait()
	close(errs)
	for msg := range errs {
		t.Fatal(msg)
	}
}
