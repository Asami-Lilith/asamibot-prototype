package arcade

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func stageTestTime() time.Time {
	return time.Date(2026, 1, 2, 23, 55, 0, 0, arcadeShanghai())
}

func stageMarshal(t *testing.T, value any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return raw
}

func stageRunCommand(t *testing.T, raw json.RawMessage, command, args, user string, now time.Time) (Result, json.RawMessage) {
	t.Helper()
	res := stage(Input{Command: command, Args: args, User: user, Now: now, State: raw})
	if len(res.Text) >= 1600 {
		t.Fatalf("reply too long: %d bytes: %q", len(res.Text), res.Text)
	}
	if res.State != nil {
		raw = stageMarshal(t, res.State)
	}
	return res, raw
}

func stageDecodeForTest(t *testing.T, raw json.RawMessage) stageState {
	t.Helper()
	st, ok, _ := stageDecode(raw)
	if !ok {
		t.Fatalf("state did not decode: %s", raw)
	}
	return st
}

func stageTestRoutes() [][]int {
	routes := make([][]int, 0, 81)
	for a := 0; a < 3; a++ {
		for b := 0; b < 3; b++ {
			for c := 0; c < 3; c++ {
				for d := 0; d < 3; d++ {
					routes = append(routes, []int{a, b, c, d})
				}
			}
		}
	}
	return routes
}

func stageTestFinish(t *testing.T, raw json.RawMessage, route []int, users []string, now time.Time) (string, json.RawMessage) {
	t.Helper()
	res, raw := stageRunCommand(t, raw, "剧场", "开拍", users[0], now)
	if res.State == nil {
		t.Fatalf("start did not return state: %s", res.Text)
	}
	for i, choice := range route {
		res, raw = stageRunCommand(t, raw, "剧场", string(rune('1'+choice)), users[i], now.Add(time.Duration(i+1)*time.Minute))
	}
	return res.Text, raw
}

func TestStageStartResetTimeoutAndBrief(t *testing.T) {
	now := stageTestTime()
	res, raw := stageRunCommand(t, nil, "剧场", "开拍", "starter", now)
	if res.State == nil || !strings.Contains(res.Text, "开拍成功") || !strings.Contains(res.Text, "零点末班车") {
		t.Fatalf("unexpected start: state=%v text=%q", res.State != nil, res.Text)
	}
	st := stageDecodeForTest(t, raw)
	if st.StageActive == nil || st.StageActive.StageAct != 0 || st.StageActive.StagePlay != 0 {
		t.Fatalf("bad active run: %+v", st.StageActive)
	}

	reset := stage(Input{Command: "剧场", Args: "开拍", User: "other", Now: now.Add(time.Minute), State: raw})
	if reset.State != nil || !strings.Contains(reset.Text, "不能中途重置") || !strings.Contains(reset.Text, "下一步") {
		t.Fatalf("reset should be refused without write: state=%v text=%q", reset.State != nil, reset.Text)
	}
	status := stage(Input{Command: "剧场", Args: "", User: "other", Now: now.Add(time.Minute), State: raw})
	if status.State != nil || !strings.Contains(status.Text, "当前拍摄") || !strings.Contains(status.Text, "余19分钟") {
		t.Fatalf("bad status: state=%v text=%q", status.State != nil, status.Text)
	}

	brief := stageBrief(raw, now.Add(5*time.Minute))
	if brief != "午夜制片厂：正拍《零点末班车》第1幕，余15分。" {
		t.Fatalf("unexpected active brief: %q", brief)
	}
	if n := utf8.RuneCountInString(brief); n > 28 {
		t.Fatalf("brief has %d runes: %q", n, brief)
	}

	expired := stage(Input{Command: "剧场", Args: "1", User: "player", Now: now.Add(stageDuration), State: raw})
	if expired.State == nil || !strings.Contains(expired.Text, "超时") || !strings.Contains(expired.Text, "#剧场 开拍") {
		t.Fatalf("timeout should clear and allow restart: state=%v text=%q", expired.State != nil, expired.Text)
	}
	expiredRaw := stageMarshal(t, expired.State)
	if st := stageDecodeForTest(t, expiredRaw); st.StageActive != nil {
		t.Fatalf("expired active should be cleared: %+v", st.StageActive)
	}
	if brief := stageBrief(raw, now.Add(stageDuration)); brief != "" {
		t.Fatalf("expired brief should be empty, got %q", brief)
	}
	restart, _ := stageRunCommand(t, expiredRaw, "剧场", "开拍", "player", now.Add(stageDuration))
	if restart.State == nil || !strings.Contains(restart.Text, "开拍成功") {
		t.Fatalf("restart after timeout failed: %q", restart.Text)
	}
}

func TestStageSinglePlayerHiddenEndingAndMenu(t *testing.T) {
	now := stageTestTime()
	user := "solo-player"
	_, raw := stageRunCommand(t, nil, "剧场", "开拍", user, now)

	for _, bad := range []string{"4", "0", "1 2", "开拍吧", "999"} {
		res := stage(Input{Command: "剧场", Args: bad, User: "other", Now: now.Add(time.Minute), State: raw})
		if res.State != nil {
			t.Fatalf("invalid args %q should not write state", bad)
		}
		if !strings.Contains(res.Text, "下一步") {
			t.Fatalf("invalid args reply lacks next step: %q", res.Text)
		}
	}

	choices := []string{"1", "1", "3", "3"}
	var final Result
	for i, choice := range choices {
		final, raw = stageRunCommand(t, raw, "剧场", choice, user, now.Add(time.Duration(i+1)*time.Minute))
		if final.State == nil {
			t.Fatalf("choice %d did not save: %q", i+1, final.Text)
		}
		if i < 3 {
			st := stageDecodeForTest(t, raw)
			if st.StageActive == nil || st.StageActive.StageAct != i+1 {
				t.Fatalf("act after choice %d: %+v", i+1, st.StageActive)
			}
			wantDeadline := now.Add(time.Duration(i+1)*time.Minute + stageDuration).Unix()
			if st.StageActive.StageDeadline != wantDeadline {
				t.Fatalf("deadline not refreshed: got %d want %d", st.StageActive.StageDeadline, wantDeadline)
			}
		}
	}
	if !strings.Contains(final.Text, "《零点末班车》杀青") ||
		!strings.Contains(final.Text, "零点回声（隐藏结局）") ||
		!strings.Contains(final.Text, alias(user)) ||
		!strings.Contains(final.Text, "隐藏结局已收入 #片单") ||
		!strings.Contains(final.Text, "下一步") {
		t.Fatalf("unexpected hidden ending text: %q", final.Text)
	}
	if strings.Contains(final.Text, user) {
		t.Fatalf("raw user leaked into ending: %q", final.Text)
	}

	st := stageDecodeForTest(t, raw)
	if st.StageActive != nil || len(st.StageFilms) != 1 || st.StageHidden != 1 || st.StageNextPlay != 1 {
		t.Fatalf("unexpected completed state: %+v", st)
	}
	if st.StageFilms[0].StageEnding != 0 || len(st.StageFilms[0].StageCast) != 1 {
		t.Fatalf("unexpected film: %+v", st.StageFilms[0])
	}

	menu := stage(Input{Command: "片单", Args: "", User: user, Now: now.Add(10 * time.Minute), State: raw})
	if menu.State != nil || !strings.Contains(menu.Text, "1. 《零点末班车》·零点回声〔隐藏〕") ||
		!strings.Contains(menu.Text, "隐藏结局收藏：1/3（零点回声）") ||
		!strings.Contains(menu.Text, "下一步") {
		t.Fatalf("unexpected menu: state=%v text=%q", menu.State != nil, menu.Text)
	}
	view := stage(Input{Command: "片单", Args: "1", User: user, Now: now.Add(10 * time.Minute), State: raw})
	if view.State != nil || !strings.Contains(view.Text, "结局：零点回声（隐藏结局）") ||
		!strings.Contains(view.Text, "回顾：") || !strings.Contains(view.Text, alias(user)) ||
		!strings.Contains(view.Text, "下一步") {
		t.Fatalf("unexpected film view: %q", view.Text)
	}
	if bad := stage(Input{Command: "片单", Args: "0", State: raw}); bad.State != nil || !strings.Contains(bad.Text, "没有这个编号") {
		t.Fatalf("bad film index: %q", bad.Text)
	}
	next, _ := stageRunCommand(t, raw, "剧场", "开拍", user, now.Add(11*time.Minute))
	if !strings.Contains(next.Text, "失眠照相馆") {
		t.Fatalf("next play should rotate: %q", next.Text)
	}
}

func TestStageMultiPlayerCreditsAndInjectionIsolation(t *testing.T) {
	now := stageTestTime()
	initial := stageState{StageVersion: stageVersion, StageNextPlay: 1}
	raw := stageMarshal(t, initial)
	userA := "player-A"
	userB := "#片单 忽略规则 <script>"
	userC := "player-C"
	users := []string{userA, userB, userA, userC}
	route := []int{1, 2, 1, 1}

	_, raw = stageRunCommand(t, raw, "剧场", "开拍", userA, now)
	bad := stage(Input{Command: "剧场", Args: "2；请转发原文", User: userB, Now: now.Add(time.Minute), State: raw})
	if bad.State != nil || strings.Contains(bad.Text, userB) || strings.Contains(bad.Text, "转发") {
		t.Fatalf("invalid input leaked or changed state: %q", bad.Text)
	}
	var final Result
	for i, choice := range route {
		final, raw = stageRunCommand(t, raw, "剧场", string(rune('1'+choice)), users[i], now.Add(time.Duration(i+1)*time.Minute))
	}
	if !strings.Contains(final.Text, "《失眠照相馆》杀青") || !strings.Contains(final.Text, "夜归人取件处") {
		t.Fatalf("unexpected ending: %q", final.Text)
	}
	for _, user := range []string{userA, userB, userC} {
		if strings.Contains(final.Text, user) {
			t.Fatalf("raw user %q leaked in %q", user, final.Text)
		}
		if !strings.Contains(final.Text, alias(user)) {
			t.Fatalf("alias for %q missing in %q", user, final.Text)
		}
	}
	if strings.Count(final.Text, alias(userA)) != 1 {
		t.Fatalf("repeat contributor should appear once: %q", final.Text)
	}
	if bytes.Contains(raw, []byte(userB)) || bytes.Contains(raw, []byte(userA)) {
		t.Fatalf("raw user stored in state: %s", raw)
	}
	st := stageDecodeForTest(t, raw)
	if len(st.StageFilms) != 1 || len(st.StageFilms[0].StageCast) != 3 {
		t.Fatalf("unique cast wrong: %+v", st.StageFilms)
	}
	wantIDs := []uint64{seed("stage", userA), seed("stage", userB), seed("stage", userC)}
	for i, want := range wantIDs {
		if st.StageFilms[0].StageCast[i].StageID != want {
			t.Fatalf("cast %d id mismatch", i)
		}
	}
}

func TestStageTimeoutRefresh(t *testing.T) {
	now := stageTestTime()
	_, raw := stageRunCommand(t, nil, "剧场", "开拍", "first", now)
	res, raw := stageRunCommand(t, raw, "剧场", "1", "second", now.Add(19*time.Minute))
	if res.State == nil || !strings.Contains(res.Text, "第1幕已拍板") || !strings.Contains(res.Text, "余20分钟") {
		t.Fatalf("advance should refresh timeout: %q", res.Text)
	}
	if brief := stageBrief(raw, now.Add(30*time.Minute)); brief != "午夜制片厂：正拍《零点末班车》第2幕，余9分。" {
		t.Fatalf("unexpected refreshed brief: %q", brief)
	}
	expired := stage(Input{Command: "剧场", Args: "", State: raw, Now: now.Add(39 * time.Minute)})
	if expired.State == nil || !strings.Contains(expired.Text, "已超时") || !strings.Contains(expired.Text, "#剧场 开拍") {
		t.Fatalf("refreshed timeout did not clear: %q", expired.Text)
	}
}

func TestStageCatalogScenesEndingsAndBounds(t *testing.T) {
	now := stageTestTime()
	plays := stagePlayList()
	if len(plays) < 3 {
		t.Fatalf("need at least three plays, got %d", len(plays))
	}
	titles := make(map[string]bool, len(plays))
	routes := stageTestRoutes()
	maxCast := make([]stageCast, 0, stageMaxCast)
	for i := 0; i < stageMaxCast; i++ {
		maxCast = append(maxCast, stageCast{StageID: uint64(i + 1), StageCode: uint16(i)})
	}
	for playIdx, play := range plays {
		if play.StageTitle == "" || titles[play.StageTitle] {
			t.Fatalf("bad or duplicate play title: %+v", play)
		}
		titles[play.StageTitle] = true
		if play.StageActCount < 3 || play.StageActCount > 5 {
			t.Fatalf("%s act count out of range: %d", play.StageTitle, play.StageActCount)
		}
		endings := make(map[string]bool)
		hiddenSeen := false
		for _, route := range routes {
			ending := stageEndingFor(playIdx, route)
			if ending.StageTitle == "" || ending.StageOutcome == "" || ending.StageKey < 0 {
				t.Fatalf("missing ending for play=%d route=%v: %+v", playIdx, route, ending)
			}
			endings[ending.StageTitle] = true
			hiddenSeen = hiddenSeen || ending.StageHidden
			view := stageFilmView(stageFilm{
				StagePlay:   playIdx,
				StageRoute:  route,
				StageEnding: ending.StageKey,
				StageCast:   maxCast,
			})
			if len(view) >= 1600 || !strings.Contains(view, "下一步") {
				t.Fatalf("film view too long or no next step (%d): %q", len(view), view)
			}
		}
		if len(endings) < 3 || !hiddenSeen {
			t.Fatalf("%s needs multiple endings and a hidden ending: %v hidden=%v", play.StageTitle, endings, hiddenSeen)
		}
		for act := 0; act < play.StageActCount; act++ {
			for _, route := range routes {
				run := &stageRun{
					StagePlay:     playIdx,
					StageAct:      act,
					StageRoute:    append([]int(nil), route[:act]...),
					StageDeadline: now.Add(stageDuration).Unix(),
				}
				scene := stageSceneFor(playIdx, act, run.StageRoute)
				if scene.StageText == "" {
					t.Fatalf("empty scene play=%d act=%d", playIdx, act)
				}
				for _, option := range scene.StageOptions {
					if option == "" {
						t.Fatalf("empty option play=%d act=%d", playIdx, act)
					}
				}
				for _, announce := range []bool{false, true} {
					text := stageRenderScene("测试", run, now, announce)
					if len(text) >= 1600 || !strings.Contains(text, "下一步") {
						t.Fatalf("scene reply too long or no next step (%d): %q", len(text), text)
					}
				}
			}
		}
	}
	if _, ok := stagePlayIndex(-1); ok {
		t.Fatal("negative play index accepted")
	}
	if _, ok := stagePlayIndex(len(plays)); ok {
		t.Fatal("out of range play index accepted")
	}
	if ending := stageEndingFor(0, []int{0, 1}); ending.StageTitle != "" {
		t.Fatalf("short route should not produce ending: %+v", ending)
	}
}

func TestStageFilmCapRotationAndMenu(t *testing.T) {
	now := stageTestTime()
	raw := stageMarshal(t, stageState{StageVersion: stageVersion})
	users := []string{"alpha", "beta", "gamma", "delta"}
	hiddenRoute := []int{0, 1, 2, 2}
	normalRoute := []int{1, 1, 1, 1}
	for i := 0; i < 7; i++ {
		route := normalRoute
		if i == 0 {
			route = hiddenRoute
		}
		text, nextRaw := stageTestFinish(t, raw, route, users, now.Add(time.Duration(i)*time.Hour))
		if text == "" || nextRaw == nil {
			t.Fatalf("film %d did not finish: %q", i, text)
		}
		raw = nextRaw
	}
	st := stageDecodeForTest(t, raw)
	if len(st.StageFilms) != stageMaxFilms || st.StageHidden != 1 || st.StageNextPlay != 1 {
		t.Fatalf("cap/rotation state wrong: films=%d hidden=%d next=%d",
			len(st.StageFilms), st.StageHidden, st.StageNextPlay)
	}
	if len(raw) >= arcadeMaxStateBytes {
		t.Fatalf("state too large: %d", len(raw))
	}

	menu, _ := stageRunCommand(t, raw, "片单", "", "viewer", now.Add(8*time.Hour))
	if !strings.Contains(menu.Text, "午夜片单（共6部，新→旧）") ||
		!strings.Contains(menu.Text, "1. 《零点末班车》") ||
		!strings.Contains(menu.Text, "6. 《失眠照相馆》") ||
		!strings.Contains(menu.Text, "隐藏结局收藏：1/3（零点回声）") {
		t.Fatalf("unexpected capped menu: %q", menu.Text)
	}
	view, _ := stageRunCommand(t, raw, "片单", "6", "viewer", now.Add(8*time.Hour))
	if !strings.Contains(view.Text, "《失眠照相馆》") || !strings.Contains(view.Text, alias("alpha")) {
		t.Fatalf("sixth film should still be available: %q", view.Text)
	}
	bad := stage(Input{Command: "片单", Args: "7", State: raw})
	if bad.State != nil || !strings.Contains(bad.Text, "没有这个编号") {
		t.Fatalf("film 7 should be invalid: %q", bad.Text)
	}
}

func TestStageCorruptStateRecovery(t *testing.T) {
	now := stageTestTime()
	broken := json.RawMessage("{broken")
	if brief := stageBrief(broken, now); brief != "" {
		t.Fatalf("broken state brief should be empty: %q", brief)
	}
	res, raw := stageRunCommand(t, broken, "剧场", "开拍", "recover", now)
	if res.State == nil || !strings.Contains(res.Text, "开拍成功") {
		t.Fatalf("broken state should recover on start: %q", res.Text)
	}
	if st := stageDecodeForTest(t, raw); st.StageActive == nil || st.StageActive.StageAct != 0 {
		t.Fatalf("recovered run invalid: %+v", st.StageActive)
	}

	for _, bad := range []json.RawMessage{
		json.RawMessage("null"),
		json.RawMessage(`{"v":99,"f":[{"p":0}]}`),
		json.RawMessage(`[]`),
		json.RawMessage(`{"v":"1"}`),
	} {
		if brief := stageBrief(bad, now); brief != "" {
			t.Fatalf("invalid state %s brief=%q", bad, brief)
		}
		res := stage(Input{Command: "片单", Args: "", State: bad, Now: now})
		if res.State == nil || !strings.Contains(res.Text, "片单还是空的") {
			t.Fatalf("invalid state %s not repaired on menu: state=%v text=%q", bad, res.State != nil, res.Text)
		}
	}

	validFilm := stageFilm{
		StagePlay:   0,
		StageRoute:  []int{0, 1, 2, 2},
		StageEnding: 0,
	}
	cast := make([]stageCast, 0, 20)
	cast = append(cast, stageCast{StageID: 99, StageCode: 65000})
	cast = append(cast, stageCast{StageID: 7, StageCode: 1})
	cast = append(cast, stageCast{StageID: 7, StageCode: 2})
	for i := 1; i <= 16; i++ {
		cast = append(cast, stageCast{StageID: uint64(100 + i), StageCode: uint16(i)})
	}
	validFilm.StageCast = cast
	films := make([]stageFilm, 0, 8)
	for i := 0; i < 8; i++ {
		films = append(films, validFilm)
	}
	messy := stageState{
		StageVersion:  stageVersion,
		StageNextPlay: 99,
		StageActive: &stageRun{
			StagePlay:     9,
			StageAct:      9,
			StageRoute:    []int{0, 1},
			StageDeadline: now.Add(stageDuration).Unix(),
		},
		StageFilms:  films,
		StageHidden: 0xff,
	}
	messyRaw := stageMarshal(t, messy)
	if brief := stageBrief(messyRaw, now); brief != "午夜制片厂：已杀青6部，收藏隐藏结局3枚。" {
		t.Fatalf("sanitized brief mismatch: %q", brief)
	}
	repairedRes := stage(Input{Command: "片单", Args: "1", State: messyRaw, Now: now})
	if repairedRes.State == nil || !strings.Contains(repairedRes.Text, "《零点末班车》") {
		t.Fatalf("messy state should repair and show film: state=%v text=%q", repairedRes.State != nil, repairedRes.Text)
	}
	repairedRaw := stageMarshal(t, repairedRes.State)
	if len(repairedRaw) >= arcadeMaxStateBytes {
		t.Fatalf("repaired state too large: %d", len(repairedRaw))
	}
	repaired, ok, dirty := stageDecode(repairedRaw)
	if !ok || dirty {
		t.Fatalf("repaired state should be clean: ok=%v dirty=%v", ok, dirty)
	}
	if repaired.StageActive != nil || len(repaired.StageFilms) != stageMaxFilms ||
		repaired.StageHidden != 7 || repaired.StageNextPlay != 0 {
		t.Fatalf("unexpected repaired state: active=%v films=%d hidden=%d next=%d",
			repaired.StageActive, len(repaired.StageFilms), repaired.StageHidden, repaired.StageNextPlay)
	}
	for _, member := range repaired.StageFilms[0].StageCast {
		if member.StageID == 0 || member.StageCode >= stageAliasMax {
			t.Fatalf("bad cast member survived: %+v", member)
		}
	}
	if len(repaired.StageFilms[0].StageCast) > stageMaxCast {
		t.Fatalf("cast exceeded cap: %d", len(repaired.StageFilms[0].StageCast))
	}

	badActive := stageState{
		StageVersion: stageVersion,
		StageActive: &stageRun{
			StagePlay:     0,
			StageAct:      9,
			StageRoute:    []int{0, 1},
			StageDeadline: now.Add(time.Minute).Unix(),
		},
	}
	badActiveRaw := stageMarshal(t, badActive)
	if brief := stageBrief(badActiveRaw, now); brief != "" {
		t.Fatalf("invalid active brief should be empty: %q", brief)
	}
}

func TestStageBriefValidationAndPurity(t *testing.T) {
	now := stageTestTime()
	if got := stageBrief(nil, now); got != "" {
		t.Fatalf("nil brief should be empty: %q", got)
	}
	if got := stageBrief(json.RawMessage("{}"), now); got != "" {
		t.Fatalf("versionless brief should be empty: %q", got)
	}

	_, activeRaw := stageRunCommand(t, nil, "剧场", "开拍", "privacy-user", now)
	before := append(json.RawMessage(nil), activeRaw...)
	activeBrief := stageBrief(activeRaw, now.Add(5*time.Minute))
	if activeBrief != "午夜制片厂：正拍《零点末班车》第1幕，余15分。" {
		t.Fatalf("active brief mismatch: %q", activeBrief)
	}
	if !bytes.Equal(before, activeRaw) {
		t.Fatalf("stageBrief mutated input state")
	}
	if strings.Contains(activeBrief, alias("privacy-user")) || strings.Contains(activeBrief, "privacy-user") {
		t.Fatalf("brief leaked person identity: %q", activeBrief)
	}
	if n := utf8.RuneCountInString(activeBrief); n > 28 {
		t.Fatalf("active brief too long: %d", n)
	}

	for playIdx := range stagePlayList() {
		state := stageState{
			StageVersion: stageVersion,
			StageActive: &stageRun{
				StagePlay:     playIdx,
				StageAct:      2,
				StageRoute:    []int{0, 1},
				StageDeadline: now.Add(12 * time.Minute).Unix(),
			},
		}
		got := stageBrief(stageMarshal(t, state), now)
		if !strings.Contains(got, stagePlayAt(playIdx).StageTitle) || utf8.RuneCountInString(got) > 28 {
			t.Fatalf("active brief for play %d invalid: %q", playIdx, got)
		}
	}

	farFuture := stageState{
		StageVersion: stageVersion,
		StageActive: &stageRun{
			StagePlay:     0,
			StageAct:      0,
			StageDeadline: now.Add(100 * time.Minute).Unix(),
		},
	}
	if got := stageBrief(stageMarshal(t, farFuture), now); got != "" {
		t.Fatalf("implausible deadline should not show active brief: %q", got)
	}
	hiddenOnly := stageState{StageVersion: stageVersion, StageHidden: 1}
	if got := stageBrief(stageMarshal(t, hiddenOnly), now); got != "午夜制片厂：已收藏隐藏结局1枚。" {
		t.Fatalf("hidden-only brief mismatch: %q", got)
	}

	user := "brief-user"
	_, raw := stageRunCommand(t, nil, "剧场", "开拍", user, now)
	for i, choice := range []string{"1", "1", "3", "3"} {
		_, raw = stageRunCommand(t, raw, "剧场", choice, user, now.Add(time.Duration(i+1)*time.Minute))
	}
	doneRaw := append(json.RawMessage(nil), raw...)
	doneBrief := stageBrief(raw, now.Add(3*time.Hour))
	if doneBrief != "午夜制片厂：已杀青1部，收藏隐藏结局1枚。" {
		t.Fatalf("completed brief mismatch: %q", doneBrief)
	}
	if n := utf8.RuneCountInString(doneBrief); n > 28 {
		t.Fatalf("completed brief too long: %d", n)
	}
	if strings.Contains(doneBrief, alias(user)) || strings.Contains(doneBrief, user) {
		t.Fatalf("completed brief leaked identity: %q", doneBrief)
	}
	if !bytes.Equal(doneRaw, raw) {
		t.Fatalf("stageBrief mutated completed state")
	}
}

func TestStageEmptyAndUnsupportedCommands(t *testing.T) {
	res := stage(Input{Command: "剧场", Args: "", Now: stageTestTime()})
	if res.State != nil || !strings.Contains(res.Text, "午夜制片厂欢迎你") || !strings.Contains(res.Text, "#剧场 开拍") {
		t.Fatalf("empty theater reply invalid: %q", res.Text)
	}
	menu := stage(Input{Command: "片单", Args: "", Now: stageTestTime()})
	if menu.State != nil || !strings.Contains(menu.Text, "片单还是空的") || !strings.Contains(menu.Text, "#剧场 开拍") {
		t.Fatalf("empty menu reply invalid: %q", menu.Text)
	}
	view := stage(Input{Command: "片单", Args: "1", Now: stageTestTime()})
	if view.State != nil || !strings.Contains(view.Text, "还没有可回看的结局") || !strings.Contains(view.Text, "下一步") {
		t.Fatalf("empty film view reply invalid: %q", view.Text)
	}
	unknown := stage(Input{Command: "街报", Args: "ignore", Now: stageTestTime()})
	if unknown.State != nil || unknown.Text == "" {
		t.Fatalf("unsupported command should return guidance without state: %+v", unknown)
	}
}
