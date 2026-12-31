package arcade

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"
)

func vaultTestNow(date string) time.Time {
	value, err := time.ParseInLocation("2006-01-02 15:04", date+" 09:30", vaultShanghai())
	if err != nil {
		panic(err)
	}
	return value
}

func vaultTestInput(args string, raw json.RawMessage, now time.Time) Input {
	return Input{
		Command: vaultCommand,
		Args:    args,
		Bot:     "vault-test-bot",
		Chat:    "vault-test-chat",
		User:    "vault-test-user-id",
		Key:     "vault-test-key",
		Now:     now,
		State:   raw,
	}
}

func vaultTestState(t *testing.T, result Result) vaultState {
	t.Helper()
	state, ok := result.State.(vaultState)
	if !ok {
		t.Fatalf("state type = %T, want vaultState", result.State)
	}
	return state
}

func vaultTestRaw(t *testing.T, state vaultState) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	return raw
}

func vaultTestAbsentDigits(secret string) [2]byte {
	var absent [2]byte
	found := 0
	for digit := byte('0'); digit <= '9' && found < 2; digit++ {
		if strings.IndexByte(secret, digit) < 0 {
			absent[found] = digit
			found++
		}
	}
	return absent
}

func TestVaultStartsDailyWithRulesAndProgress(t *testing.T) {
	now := vaultTestNow("2026-02-03")
	result := vault(vaultTestInput("", nil, now))
	if len(result.PNG) != 0 {
		t.Fatalf("PNG len = %d, want 0", len(result.PNG))
	}
	state := vaultTestState(t, result)
	if state.Mode != vaultDailyMode || state.Date != "2026-02-03" {
		t.Fatalf("unexpected daily state: mode=%q date=%q", state.Mode, state.Date)
	}
	if !vaultValidGuess(state.Secret) || state.Secret != vaultDailySecret("2026-02-03") {
		t.Fatalf("invalid daily secret %q", state.Secret)
	}
	if len(state.Guesses) != 0 || len(state.Hints) != 0 {
		t.Fatalf("new state should be empty: %+v", state)
	}
	for _, want := range []string{"【破译规则】", "5040", "命中", "错位", "#破译 0123", "#破译 提示", "同群共享"} {
		if !strings.Contains(result.Text, want) {
			t.Errorf("welcome text missing %q: %s", want, result.Text)
		}
	}
	for _, private := range []string{"vault-test-user-id", "vault-test-chat", "vault-test-bot", "vault-test-key"} {
		if strings.Contains(result.Text, private) {
			t.Errorf("welcome text leaked %q", private)
		}
	}

	other := vaultTestInput("", nil, now)
	other.Chat = "another-chat"
	other.User = "another-user"
	otherResult := vault(other)
	otherState := vaultTestState(t, otherResult)
	if otherState.Secret != state.Secret {
		t.Fatalf("daily secrets differ across chats: %q vs %q", state.Secret, otherState.Secret)
	}
}

func TestVaultCandidateSpaceIs5040UniquePasswords(t *testing.T) {
	candidates := vaultCandidates()
	if len(candidates) != 5040 {
		t.Fatalf("candidate count = %d, want 5040", len(candidates))
	}
	seen := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		if !vaultValidGuess(candidate) {
			t.Fatalf("invalid candidate %q", candidate)
		}
		if _, exists := seen[candidate]; exists {
			t.Fatalf("duplicate candidate %q", candidate)
		}
		seen[candidate] = struct{}{}
	}
}

func TestVaultFeedbackFiltersCandidatesAndBlocksDuplicates(t *testing.T) {
	now := vaultTestNow("2026-02-03")
	start := vault(vaultTestInput("", nil, now))
	state := vaultTestState(t, start)
	secret := state.Secret

	allMiss := secret[1:] + secret[:1]
	result := vault(vaultTestInput(allMiss, vaultTestRaw(t, state), now))
	state = vaultTestState(t, result)
	if len(state.Guesses) != 1 || state.Guesses[0] != allMiss {
		t.Fatalf("guesses = %v, want [%s]", state.Guesses, allMiss)
	}
	remaining := vaultRemaining(state.Secret, state.Guesses, state.Hints)
	if len(remaining) != 9 {
		t.Fatalf("remaining after 0 hit 4 misplaced = %d, want 9", len(remaining))
	}
	for _, want := range []string{"命中 0，错位 4", "9 种候选", "#破译 提示"} {
		if !strings.Contains(result.Text, want) {
			t.Errorf("feedback text missing %q: %s", want, result.Text)
		}
	}
	if strings.Contains(result.Text, secret) {
		t.Fatalf("feedback leaked secret %q", secret)
	}

	dup := vault(vaultTestInput(allMiss, vaultTestRaw(t, state), now))
	dupState := vaultTestState(t, dup)
	if len(dupState.Guesses) != 1 {
		t.Fatalf("duplicate changed guesses: %v", dupState.Guesses)
	}
	if !strings.Contains(dup.Text, "已经猜过") || !strings.Contains(dup.Text, "命中 0，错位 4") {
		t.Fatalf("duplicate feedback unexpected: %s", dup.Text)
	}

	fresh := vaultTestState(t, vault(vaultTestInput("", nil, now)))
	absent := vaultTestAbsentDigits(fresh.Secret)
	partial := fresh.Secret[:2] + string(absent[:])
	partialResult := vault(vaultTestInput(partial, vaultTestRaw(t, fresh), now))
	partialState := vaultTestState(t, partialResult)
	partialRemaining := vaultRemaining(partialState.Secret, partialState.Guesses, partialState.Hints)
	if len(partialRemaining) != 180 {
		t.Fatalf("remaining after 2 hit 0 misplaced = %d, want 180", len(partialRemaining))
	}
	if !strings.Contains(partialResult.Text, "命中 2，错位 0") ||
		!strings.Contains(partialResult.Text, "180 种候选") {
		t.Fatalf("partial feedback unexpected: %s", partialResult.Text)
	}
}

func TestVaultRejectsInvalidRepeatedAndOversizedGuesses(t *testing.T) {
	now := vaultTestNow("2026-02-03")
	state := vaultTestState(t, vault(vaultTestInput("", nil, now)))
	raw := vaultTestRaw(t, state)

	for _, args := range []string{"12", "01234", "1123", "12a4", "9999", "012345", "你好0123"} {
		result := vault(vaultTestInput(args, raw, now))
		got := vaultTestState(t, result)
		if len(got.Guesses) != 0 {
			t.Errorf("invalid %q changed guesses: %v", args, got.Guesses)
		}
		if !strings.Contains(result.Text, "无效输入") || !strings.Contains(result.Text, "下一步：") {
			t.Errorf("invalid %q text unexpected: %s", args, result.Text)
		}
	}

	marker := "USER_FREE_TEXT_LEAK_987"
	unknown := vault(vaultTestInput(marker, raw, now))
	if strings.Contains(unknown.Text, marker) {
		t.Fatalf("unknown input echoed user text: %s", unknown.Text)
	}
	got := vaultTestState(t, unknown)
	if len(got.Guesses) != 0 || len(got.Hints) != 0 {
		t.Fatalf("unknown input changed state: %+v", got)
	}

	spacey := vault(vaultTestInput("0 1 2 3", raw, now))
	if !strings.Contains(spacey.Text, "无效输入") {
		t.Fatalf("spaced digits should be rejected: %s", spacey.Text)
	}
}

func TestVaultHintsShrinkCandidatesWithoutSpoiling(t *testing.T) {
	now := vaultTestNow("2026-02-03")
	state := vaultTestState(t, vault(vaultTestInput("", nil, now)))
	previous := len(vaultRemaining(state.Secret, state.Guesses, state.Hints))

	for i := 0; i < vaultMaxHints; i++ {
		result := vault(vaultTestInput("提示", vaultTestRaw(t, state), now))
		state = vaultTestState(t, result)
		if len(state.Hints) != i+1 {
			t.Fatalf("hint count = %d, want %d", len(state.Hints), i+1)
		}
		current := len(vaultRemaining(state.Secret, state.Guesses, state.Hints))
		if current >= previous {
			t.Fatalf("hint %d did not shrink candidates: %d -> %d", i+1, previous, current)
		}
		if current < 2 {
			t.Fatalf("hint %d spoiled down to %d candidates", i+1, current)
		}
		if !strings.Contains(result.Text, "线索：") ||
			!strings.Contains(result.Text, "候选从") ||
			!strings.Contains(result.Text, "下一步：") {
			t.Fatalf("hint %d text unexpected: %s", i+1, result.Text)
		}
		if strings.Contains(result.Text, state.Secret) {
			t.Fatalf("hint %d leaked secret %q", i+1, state.Secret)
		}
		if strings.Contains(result.Text, "vault-test-user-id") {
			t.Fatalf("hint %d leaked user id", i+1)
		}
		previous = current
	}

	limited := vault(vaultTestInput("提示", vaultTestRaw(t, state), now))
	limitedState := vaultTestState(t, limited)
	if len(limitedState.Hints) != vaultMaxHints {
		t.Fatalf("hint limit changed count: %d", len(limitedState.Hints))
	}
	if !strings.Contains(limited.Text, "已获得") || !strings.Contains(limited.Text, "下一步：") {
		t.Fatalf("limit text unexpected: %s", limited.Text)
	}
}

func TestVaultWinReplayAndDailySwitch(t *testing.T) {
	now := vaultTestNow("2026-02-03")
	state := vaultTestState(t, vault(vaultTestInput("", nil, now)))

	locked := vault(vaultTestInput("再来", vaultTestRaw(t, state), now))
	lockedState := vaultTestState(t, locked)
	if lockedState.Mode != vaultDailyMode || !strings.Contains(locked.Text, "通关后") {
		t.Fatalf("replay should be locked before win: %+v %s", lockedState, locked.Text)
	}

	won := vault(vaultTestInput(state.Secret, vaultTestRaw(t, state), now))
	state = vaultTestState(t, won)
	if !vaultWon(state) {
		t.Fatal("correct guess did not mark won")
	}
	if !strings.Contains(won.Text, state.Secret) ||
		!strings.Contains(won.Text, "破译成功") ||
		!strings.Contains(won.Text, "#破译 再来") {
		t.Fatalf("win text unexpected: %s", won.Text)
	}
	if len(vaultRemaining(state.Secret, state.Guesses, state.Hints)) != 1 {
		t.Fatal("won state should retain only one candidate")
	}

	afterWin := vault(vaultTestInput("0123", vaultTestRaw(t, state), now))
	afterState := vaultTestState(t, afterWin)
	if len(afterState.Guesses) != len(state.Guesses) || !strings.Contains(afterWin.Text, "破译成功") {
		t.Fatalf("post-win guess should not mutate state: %+v %s", afterState, afterWin.Text)
	}

	replay := vault(vaultTestInput("再来", vaultTestRaw(t, state), now))
	replayState := vaultTestState(t, replay)
	if replayState.Mode != vaultReplayMode || replayState.Round != 1 ||
		len(replayState.Guesses) != 0 || len(replayState.Hints) != 0 {
		t.Fatalf("unexpected replay state: %+v", replayState)
	}
	if !strings.Contains(replay.Text, "自由局第 1 局") ||
		!strings.Contains(replay.Text, "5040 种候选") {
		t.Fatalf("replay text unexpected: %s", replay.Text)
	}

	replayWon := vault(vaultTestInput(replayState.Secret, vaultTestRaw(t, replayState), now))
	replayWonState := vaultTestState(t, replayWon)
	nextReplay := vault(vaultTestInput("再来", vaultTestRaw(t, replayWonState), now))
	nextState := vaultTestState(t, nextReplay)
	if nextState.Round != 2 || nextState.Mode != vaultReplayMode {
		t.Fatalf("second replay state unexpected: %+v", nextState)
	}

	backDaily := vault(vaultTestInput("每日", vaultTestRaw(t, nextState), now))
	dailyState := vaultTestState(t, backDaily)
	if dailyState.Mode != vaultDailyMode || dailyState.Round != 0 ||
		dailyState.Secret != vaultDailySecret("2026-02-03") {
		t.Fatalf("daily switch state unexpected: %+v", dailyState)
	}
}

func TestVaultRollsOverDailyAndResetsCorruptState(t *testing.T) {
	dayOne := vaultTestNow("2026-02-03")
	dayTwo := vaultTestNow("2026-02-04")
	state := vaultTestState(t, vault(vaultTestInput("", nil, dayOne)))
	guess := state.Secret[1:] + state.Secret[:1]
	state = vaultTestState(t, vault(vaultTestInput(guess, vaultTestRaw(t, state), dayOne)))
	if len(state.Guesses) != 1 {
		t.Fatalf("setup guess not saved: %+v", state)
	}

	rollover := vault(vaultTestInput("", vaultTestRaw(t, state), dayTwo))
	rolled := vaultTestState(t, rollover)
	if rolled.Date != "2026-02-04" || len(rolled.Guesses) != 0 || len(rolled.Hints) != 0 {
		t.Fatalf("daily rollover failed: %+v", rolled)
	}
	if rolled.Secret != vaultDailySecret("2026-02-04") {
		t.Fatalf("rollover secret = %q, want daily secret", rolled.Secret)
	}

	badInputs := []json.RawMessage{
		json.RawMessage(`{"date":"2026-02-04"`),
		json.RawMessage(strings.Repeat(" ", vaultMaxStateBytes+1)),
		json.RawMessage(`{"date":"2026-02-04","mode":"daily","secret":"0123"}`),
		json.RawMessage(`{"date":"2026-02-04","mode":"weird","secret":"0123"}`),
	}
	for i, raw := range badInputs {
		result := vault(vaultTestInput("规则", raw, dayTwo))
		got := vaultTestState(t, result)
		if got.Mode != vaultDailyMode || got.Date != "2026-02-04" ||
			got.Secret != vaultDailySecret("2026-02-04") ||
			len(got.Guesses) != 0 || len(got.Hints) != 0 {
			t.Errorf("bad state %d was not reset: %+v", i, got)
		}
		if !strings.Contains(result.Text, "【破译规则】") {
			t.Errorf("bad state %d text unexpected: %s", i, result.Text)
		}
	}

	invalidHintRaw := json.RawMessage(`{"date":"2026-02-04","mode":"daily","secret":"` +
		vaultDailySecret("2026-02-04") + `","hints":[{"kind":"bad"}]}`)
	gotInvalidHint := vaultTestState(t, vault(vaultTestInput("规则", invalidHintRaw, dayTwo)))
	if len(gotInvalidHint.Hints) != 0 || gotInvalidHint.Secret != vaultDailySecret("2026-02-04") {
		t.Fatalf("invalid hint was not reset: %+v", gotInvalidHint)
	}
}

func TestVaultConcurrentCallsAreIndependent(t *testing.T) {
	now := vaultTestNow("2026-02-03")
	state := vaultTestState(t, vault(vaultTestInput("", nil, now)))
	raw := vaultTestRaw(t, state)

	const workers = 12
	results := make([]Result, workers)
	var wait sync.WaitGroup
	wait.Add(workers)
	for i := 0; i < workers; i++ {
		go func(index int) {
			defer wait.Done()
			results[index] = vault(vaultTestInput("提示", raw, now))
		}(i)
	}
	wait.Wait()

	firstText := results[0].Text
	firstState := vaultTestState(t, results[0])
	for i := 1; i < workers; i++ {
		if results[i].Text != firstText {
			t.Fatalf("worker %d text differs", i)
		}
		got := vaultTestState(t, results[i])
		if len(got.Hints) != 1 || got.Hints[0] != firstState.Hints[0] {
			t.Fatalf("worker %d state differs: %+v", i, got)
		}
	}
}

func TestVaultCandidatesAreSharedAndNotMutatedByFiltering(t *testing.T) {
	first := vaultCandidates()
	second := vaultCandidates()
	if len(first) != 5040 || &first[0] != &second[0] {
		t.Fatal("candidate table was not initialized once")
	}

	snapshot := append([]string(nil), first...)
	state := vaultTestState(t, vault(vaultTestInput("", nil, vaultTestNow("2026-02-03"))))
	absent := vaultTestAbsentDigits(state.Secret)
	guess := state.Secret[1:] + state.Secret[:1]
	hints := []vaultHint{{Kind: vaultHintAbsent, Digit: int(absent[0] - '0')}}

	remaining := vaultRemaining(state.Secret, []string{guess}, hints)
	if got, want := vaultRemainingCount(state.Secret, []string{guess}, hints), len(remaining); got != want {
		t.Fatalf("remaining count = %d, want %d", got, want)
	}
	if len(remaining) == 0 {
		t.Fatal("filtered candidates unexpectedly empty")
	}
	remaining[0] = "INVALID"

	current := vaultCandidates()
	if &current[0] != &first[0] {
		t.Fatal("filtering replaced the shared candidate table")
	}
	for i := range snapshot {
		if current[i] != snapshot[i] {
			t.Fatalf("candidate %d changed from %q to %q", i, snapshot[i], current[i])
		}
	}
}
