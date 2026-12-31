package arcade

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

func TestLanternFreshSolvableAndDeterministic(t *testing.T) {
	a := lanternFresh("bot", "chat", 1)
	b := lanternFresh("bot", "chat", 1)
	c := lanternFresh("bot", "chat", 2)
	if a != b {
		t.Fatalf("fresh board not deterministic: %+v vs %+v", a, b)
	}
	if a.B == 0 || a == c {
		t.Fatalf("fresh board trivial or round ignored: %+v %+v", a, c)
	}
	if _, ok := lanternSolve(a.B); !ok {
		t.Fatalf("generated board is not solvable: %025b", a.B)
	}
}

func TestLanternParseMoves(t *testing.T) {
	points, ok := lanternParseMoves("11 1,2 (3,4) （5，5）")
	if !ok || len(points) != 4 {
		t.Fatalf("valid batch rejected: %+v ok=%v", points, ok)
	}
	want := []lanternPoint{{0, 0}, {0, 1}, {2, 3}, {4, 4}}
	for i := range want {
		if points[i] != want[i] {
			t.Fatalf("point %d = %+v, want %+v", i, points[i], want[i])
		}
	}
	for _, bad := range []string{"", "00", "66", "1,6", "123", "11 22 33 11 22 33 11 22 33 11 22 33 11 22 33 11 22"} {
		if _, ok := lanternParseMoves(bad); ok {
			t.Fatalf("bad batch accepted: %q", bad)
		}
	}
	if res := lantern(Input{Args: "坏坐标内容", User: "u"}); !strings.Contains(res.Text, "下一步") {
		t.Fatalf("bad move lacks guidance: %q", res.Text)
	}
	if res := lantern(Input{Args: "坏坐标内容", User: "u"}); strings.Contains(res.Text, "坏坐标内容") {
		t.Fatalf("bad move echoed arbitrary input: %q", res.Text)
	}
}

func TestLanternHintChaseSolvesBoard(t *testing.T) {
	st := lanternFresh("bot", "hint-chat", 1)
	raw, _ := json.Marshal(st)
	re := regexp.MustCompile(`#灯阵 ([1-5]{2})`)
	for step := 0; step < 25 && st.B != 0; step++ {
		hint := lantern(Input{Args: "提示", User: "finder", State: raw})
		match := re.FindStringSubmatch(hint.Text)
		if len(match) != 2 {
			t.Fatalf("hint has no actionable coordinate: %q", hint.Text)
		}
		next := lantern(Input{Args: match[1], User: "finder", State: raw})
		var nextState lanternState
		if err := json.Unmarshal(mustMarshal(t, next.State), &nextState); err != nil {
			t.Fatalf("decode hinted state: %v", err)
		}
		if nextState.M != st.M+1 {
			t.Fatalf("hinted move did not advance state: %+v -> %+v", st, nextState)
		}
		st = nextState
		raw = mustMarshal(t, next.State)
	}
	if st.B != 0 {
		t.Fatalf("following hints failed to solve board: %025b", st.B)
	}
	if st.M > 20 {
		t.Fatalf("hint path took too many moves: %d", st.M)
	}
}

func TestLanternMultiplayerRelayAndReplay(t *testing.T) {
	st := lanternFresh("bot", "group", 1)
	raw := mustMarshal(t, st)
	user := "raw-open-id-123456789"
	pick := lanternPoint{0, 0}
	for _, candidate := range []lanternPoint{{0, 0}, {0, 1}, {2, 2}, {4, 4}} {
		if lanternToggle(st.B, candidate) != 0 {
			pick = candidate
			break
		}
	}
	code := lanternCode(pick)
	res := lantern(Input{Args: code, User: user, State: raw})
	if strings.Contains(res.Text, user) || !strings.Contains(res.Text, alias(user)) {
		t.Fatalf("reply leaked raw id or missed anonymous name: %q", res.Text)
	}
	if !strings.Contains(res.Text, "接力") && !strings.Contains(res.Text, "按下") {
		t.Fatalf("reply lacks relay feedback: %q", res.Text)
	}
	var got lanternState
	raw = mustMarshal(t, res.State)
	if err := json.Unmarshal(raw, &got); err != nil || got.M != 1 || got.B != lanternToggle(st.B, pick) {
		t.Fatalf("move state wrong: %+v err=%v", got, err)
	}
	beforeRestart := lantern(Input{Args: "再来", User: "second-user", State: raw})
	if beforeRestart.State != nil || !strings.Contains(beforeRestart.Text, "还没全灭") {
		t.Fatalf("restart allowed before completion: %+v", beforeRestart)
	}
}

func TestLanternSolveAndCompletion(t *testing.T) {
	st := lanternFresh("bot", "finish", 1)
	solution, ok := lanternSolve(st.B)
	if !ok || len(solution) == 0 {
		t.Fatal("initial board must have a solution")
	}
	raw := mustMarshal(t, st)
	var last Result
	for i, point := range solution {
		last = lantern(Input{Args: lanternCode(point), User: fmt.Sprintf("player-%d", i%2), State: raw})
		raw = mustMarshal(t, last.State)
	}
	var finished lanternState
	if err := json.Unmarshal(raw, &finished); err != nil || finished.B != 0 {
		t.Fatalf("solution did not finish board: %+v err=%v", finished, err)
	}
	if !strings.Contains(last.Text, "全灭") || !strings.Contains(last.Text, "再来") {
		t.Fatalf("completion prompt missing: %q", last.Text)
	}
	again := lantern(Input{Args: "再来", User: "third-user", State: raw})
	var fresh lanternState
	if err := json.Unmarshal(mustMarshal(t, again.State), &fresh); err != nil {
		t.Fatalf("restart state decode: %v", err)
	}
	if fresh.R != 2 || fresh.B == 0 || fresh.M != 0 {
		t.Fatalf("restart state invalid: %+v", fresh)
	}
}

func TestLanternBadStateAndRules(t *testing.T) {
	var unsolvable uint32
	for candidate := uint32(1); candidate < 1<<10; candidate++ {
		if _, ok := lanternSolve(candidate); !ok {
			unsolvable = candidate
			break
		}
	}
	if unsolvable == 0 {
		t.Fatal("expected an unsolvable test board")
	}
	bad := mustMarshal(t, lanternState{V: 1, B: unsolvable, R: 1, M: 3})
	recovered := lantern(Input{Bot: "b", Chat: "recover", User: "u", State: bad})
	var fresh lanternState
	if err := json.Unmarshal(mustMarshal(t, recovered.State), &fresh); err != nil || fresh.B == 0 || fresh.M != 0 {
		t.Fatalf("bad state was not reset: %+v err=%v", fresh, err)
	}
	rules := lantern(Input{Args: "规则", User: "u"})
	for _, want := range []string{"#灯阵 11", "#灯阵 1,1", "#灯阵 提示", "#灯阵 再来", "5×5"} {
		if !strings.Contains(rules.Text, want) {
			t.Fatalf("rules missing %q: %q", want, rules.Text)
		}
	}
}

func mustMarshal(t *testing.T, value any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return raw
}
