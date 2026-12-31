package arcade

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	vaultCommand         = "破译"
	vaultDailyMode       = "daily"
	vaultReplayMode      = "replay"
	vaultMaxGuesses      = 64
	vaultMaxHints        = 4
	vaultMaxRound        = 1000000
	vaultMaxStateBytes   = 16 << 10
	vaultHintAbsent      = "absent"
	vaultHintNotPos      = "notpos"
	vaultHintParity      = "parity"
	vaultHintHalf        = "half"
	vaultRulesText       = "【破译规则】\n密码由0-9中的4个不重复数字组成，允许0开头。\n猜后反馈“命中”（数字和位置都对）和“错位”（数字对但位置错）。\n同群共享进度与线索，候选从5040种按反馈实时收窄。\n指令：#破译 0123 猜一次；#破译 提示；#破译 规则；通关后 #破译 再来。"
	vaultInvalidText     = "无效输入。密码需为4位互不重复的0-9数字，允许0开头。\n下一步：发送 #破译 0123，或 #破译 规则。"
	vaultCommandHelp     = "破译指令暂不可用。\n下一步：发送 #破译 查看规则与当前进度。"
	vaultReplayLocked    = "需先完成当前题局，通关后才能开启新局。\n下一步：发送 #破译 四位数字 继续破译，或 #破译 提示。"
	vaultReplayExhausted = "轮次已达上限，无法继续生成新局。\n下一步：发送 #破译 每日 返回今日题局。"
)

type vaultHint struct {
	Kind   string `json:"kind"`
	Pos    int    `json:"pos,omitempty"`
	Digit  int    `json:"digit,omitempty"`
	Parity int    `json:"parity,omitempty"`
	High   bool   `json:"high,omitempty"`
}

type vaultState struct {
	Date    string      `json:"date"`
	Mode    string      `json:"mode"`
	Round   int         `json:"round,omitempty"`
	Secret  string      `json:"secret"`
	Guesses []string    `json:"guesses,omitempty"`
	Hints   []vaultHint `json:"hints,omitempty"`
}

type vaultScore struct {
	Hit  int
	Miss int
}

func vault(in Input) Result {
	if strings.TrimSpace(in.Command) != vaultCommand {
		return Result{Text: vaultCommandHelp}
	}

	today := in.Now
	if today.IsZero() {
		today = time.Now()
	}
	date := today.In(vaultShanghai()).Format("2006-01-02")

	state, ok := vaultLoad(in.State, date)
	if !ok {
		state = vaultNewDaily(date)
	}

	args := strings.TrimSpace(in.Args)
	if args == "" {
		return Result{Text: vaultWelcomeText(state), State: state}
	}

	switch args {
	case "规则", "帮助":
		return Result{Text: vaultRulesWithProgress(state), State: state}
	case "提示":
		return vaultHintResult(state)
	case "每日":
		return vaultDailyResult(state, date)
	case "再来", "重开", "新局":
		return vaultReplayResult(state, date)
	}

	if !vaultValidGuess(args) {
		return Result{Text: vaultInvalidText, State: state}
	}
	return vaultGuessResult(state, args)
}

func vaultShanghai() *time.Location {
	return time.FixedZone("Asia/Shanghai", 8*60*60)
}

var vaultCandidateTable = sync.OnceValue(func() []string {
	out := make([]string, 0, 5040)
	for a := 0; a < 10; a++ {
		for b := 0; b < 10; b++ {
			if b == a {
				continue
			}
			for c := 0; c < 10; c++ {
				if c == a || c == b {
					continue
				}
				for d := 0; d < 10; d++ {
					if d == a || d == b || d == c {
						continue
					}
					out = append(out, string([]byte{
						byte('0' + a),
						byte('0' + b),
						byte('0' + c),
						byte('0' + d),
					}))
				}
			}
		}
	}
	return out
})

// vaultCandidates returns the shared immutable candidate table. Callers must
// not append to it or modify its elements.
func vaultCandidates() []string {
	return vaultCandidateTable()
}

func vaultDailySecret(date string) string {
	candidates := vaultCandidates()
	index := seed("vault", "daily", date) % uint64(len(candidates))
	return candidates[index]
}

func vaultReplaySecret(date string, round int) string {
	candidates := vaultCandidates()
	index := seed("vault", "replay", date, strconv.Itoa(round)) % uint64(len(candidates))
	return candidates[index]
}

func vaultNewDaily(date string) vaultState {
	return vaultState{
		Date:   date,
		Mode:   vaultDailyMode,
		Secret: vaultDailySecret(date),
	}
}

func vaultNewReplay(date string, round int) vaultState {
	return vaultState{
		Date:   date,
		Mode:   vaultReplayMode,
		Round:  round,
		Secret: vaultReplaySecret(date, round),
	}
}

func vaultLoad(raw json.RawMessage, today string) (vaultState, bool) {
	var state vaultState
	if len(raw) == 0 || len(raw) > vaultMaxStateBytes {
		return state, false
	}
	if err := json.Unmarshal(raw, &state); err != nil {
		return vaultState{}, false
	}
	if state.Date == "" {
		return vaultState{}, false
	}
	parsedDate, err := time.Parse("2006-01-02", state.Date)
	if err != nil || parsedDate.Format("2006-01-02") != state.Date {
		return vaultState{}, false
	}
	if !vaultValidGuess(state.Secret) {
		return vaultState{}, false
	}

	switch state.Mode {
	case vaultDailyMode:
		if state.Date != today || state.Round != 0 || state.Secret != vaultDailySecret(state.Date) {
			return vaultState{}, false
		}
	case vaultReplayMode:
		if state.Round < 1 || state.Round > vaultMaxRound ||
			state.Secret != vaultReplaySecret(state.Date, state.Round) {
			return vaultState{}, false
		}
	default:
		return vaultState{}, false
	}

	if len(state.Guesses) > vaultMaxGuesses || len(state.Hints) > vaultMaxHints {
		return vaultState{}, false
	}

	seenGuesses := make(map[string]struct{}, len(state.Guesses))
	winIndex := -1
	for i, guess := range state.Guesses {
		if !vaultValidGuess(guess) {
			return vaultState{}, false
		}
		if _, exists := seenGuesses[guess]; exists {
			return vaultState{}, false
		}
		seenGuesses[guess] = struct{}{}
		if guess == state.Secret {
			winIndex = i
		}
	}
	if winIndex >= 0 && winIndex != len(state.Guesses)-1 {
		return vaultState{}, false
	}

	seenHints := make(map[string]struct{}, len(state.Hints))
	for _, hint := range state.Hints {
		if !vaultValidHint(hint) {
			return vaultState{}, false
		}
		key := vaultHintKey(hint)
		if _, exists := seenHints[key]; exists {
			return vaultState{}, false
		}
		seenHints[key] = struct{}{}
	}

	return state, true
}

func vaultValidGuess(value string) bool {
	if len(value) != 4 {
		return false
	}
	var used [10]bool
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
		digit := int(value[i] - '0')
		if used[digit] {
			return false
		}
		used[digit] = true
	}
	return true
}

func vaultValidHint(hint vaultHint) bool {
	switch hint.Kind {
	case vaultHintAbsent:
		return hint.Pos == 0 && hint.Digit >= 0 && hint.Digit <= 9 && hint.Parity == 0 && !hint.High
	case vaultHintNotPos:
		return hint.Pos >= 0 && hint.Pos < 4 && hint.Digit >= 0 && hint.Digit <= 9 &&
			hint.Parity == 0 && !hint.High
	case vaultHintParity:
		return hint.Pos >= 0 && hint.Pos < 4 && (hint.Parity == 0 || hint.Parity == 1) &&
			hint.Digit == 0 && !hint.High
	case vaultHintHalf:
		return hint.Pos >= 0 && hint.Pos < 4 && hint.Digit == 0 && hint.Parity == 0
	default:
		return false
	}
}

func vaultHintKey(hint vaultHint) string {
	high := 0
	if hint.High {
		high = 1
	}
	return hint.Kind + "|" + strconv.Itoa(hint.Pos) + "|" + strconv.Itoa(hint.Digit) + "|" +
		strconv.Itoa(hint.Parity) + "|" + strconv.Itoa(high)
}

func vaultFeedback(guess, secret string) vaultScore {
	var score vaultScore
	for i := 0; i < 4; i++ {
		switch {
		case guess[i] == secret[i]:
			score.Hit++
		case strings.IndexByte(secret, guess[i]) >= 0:
			score.Miss++
		}
	}
	return score
}

func vaultRemaining(secret string, guesses []string, hints []vaultHint) []string {
	candidates := vaultCandidates()
	remaining := make([]string, 0, len(candidates))
	targets := vaultGuessTargets(secret, guesses)

	for _, candidate := range candidates {
		if vaultCandidateMatches(candidate, guesses, hints, targets) {
			remaining = append(remaining, candidate)
		}
	}
	return remaining
}

func vaultRemainingCount(secret string, guesses []string, hints []vaultHint) int {
	targets := vaultGuessTargets(secret, guesses)
	count := 0
	for _, candidate := range vaultCandidates() {
		if vaultCandidateMatches(candidate, guesses, hints, targets) {
			count++
		}
	}
	return count
}

func vaultGuessTargets(secret string, guesses []string) []vaultScore {
	if len(guesses) == 0 {
		return nil
	}
	targets := make([]vaultScore, len(guesses))
	for i, guess := range guesses {
		targets[i] = vaultFeedback(guess, secret)
	}
	return targets
}

func vaultCandidateMatches(candidate string, guesses []string, hints []vaultHint, targets []vaultScore) bool {
	for _, hint := range hints {
		if !vaultMatchesHint(candidate, hint) {
			return false
		}
	}
	for i, guess := range guesses {
		if vaultFeedback(candidate, guess) != targets[i] {
			return false
		}
	}
	return true
}

func vaultMatchesHint(candidate string, hint vaultHint) bool {
	digit := int(candidate[hint.Pos] - '0')
	switch hint.Kind {
	case vaultHintAbsent:
		return strings.IndexByte(candidate, byte('0'+hint.Digit)) < 0
	case vaultHintNotPos:
		return digit != hint.Digit
	case vaultHintParity:
		return digit%2 == hint.Parity
	case vaultHintHalf:
		if hint.High {
			return digit >= 5
		}
		return digit <= 4
	default:
		return false
	}
}

func vaultWon(state vaultState) bool {
	return len(state.Guesses) > 0 && state.Guesses[len(state.Guesses)-1] == state.Secret
}

func vaultRulesWithProgress(state vaultState) string {
	if vaultWon(state) {
		return vaultSolvedText(state)
	}
	remaining := vaultRemainingCount(state.Secret, state.Guesses, state.Hints)
	return vaultRulesText + fmt.Sprintf("\n当前还剩 %d 种候选。\n%s", remaining, vaultNextStep(remaining, len(state.Hints)))
}

func vaultWelcomeText(state vaultState) string {
	if vaultWon(state) {
		return vaultSolvedText(state)
	}
	label := "今日挑战"
	if state.Mode == vaultReplayMode {
		label = "自由局"
	}
	remaining := vaultRemainingCount(state.Secret, state.Guesses, state.Hints)
	return fmt.Sprintf("%s\n\n%s已备好，当前还剩 %d 种候选。\n%s",
		vaultRulesText, label, remaining, vaultNextStep(remaining, len(state.Hints)))
}

func vaultDailyResult(state vaultState, date string) Result {
	if state.Mode == vaultDailyMode {
		return Result{Text: vaultWelcomeText(state), State: state}
	}
	fresh := vaultNewDaily(date)
	return Result{Text: vaultWelcomeText(fresh), State: fresh}
}

func vaultReplayResult(state vaultState, date string) Result {
	if !vaultWon(state) && len(state.Guesses) < vaultMaxGuesses {
		return Result{Text: vaultReplayLocked, State: state}
	}
	if state.Round >= vaultMaxRound {
		return Result{Text: vaultReplayExhausted, State: state}
	}
	round := state.Round + 1
	fresh := vaultNewReplay(date, round)
	remaining := vaultRemainingCount(fresh.Secret, fresh.Guesses, fresh.Hints)
	text := fmt.Sprintf("自由局第 %d 局已开启，当前还剩 %d 种候选。\n%s",
		round, remaining, vaultNextStep(remaining, 0))
	return Result{Text: text, State: fresh}
}

func vaultGuessResult(state vaultState, guess string) Result {
	if vaultWon(state) {
		return Result{Text: vaultSolvedText(state), State: state}
	}

	remaining := vaultRemainingCount(state.Secret, state.Guesses, state.Hints)
	score := vaultFeedback(guess, state.Secret)
	for _, previous := range state.Guesses {
		if previous != guess {
			continue
		}
		text := fmt.Sprintf("这组数字已经猜过：命中 %d，错位 %d，按现有线索还剩 %d 种候选。\n%s",
			score.Hit, score.Miss, remaining, vaultNextStep(remaining, len(state.Hints)))
		return Result{Text: text, State: state}
	}

	if len(state.Guesses) >= vaultMaxGuesses {
		text := fmt.Sprintf("本轮猜测记录已满，当前还剩 %d 种候选。\n下一步：发送 #破译 再来 换一局。",
			remaining)
		return Result{Text: text, State: state}
	}

	state.Guesses = append(state.Guesses, guess)
	remaining = vaultRemainingCount(state.Secret, state.Guesses, state.Hints)
	if score.Hit == 4 {
		return Result{Text: vaultSolvedText(state), State: state}
	}

	text := fmt.Sprintf("命中 %d，错位 %d。按现有线索从 5040 种收窄到还剩 %d 种候选。\n%s",
		score.Hit, score.Miss, remaining, vaultNextStep(remaining, len(state.Hints)))
	return Result{Text: text, State: state}
}

func vaultSolvedText(state vaultState) string {
	var next string
	if state.Mode == vaultDailyMode {
		next = "下一步：#破译 再来 开始自由局，或 #破译 规则 查看玩法。"
	} else {
		next = fmt.Sprintf("下一步：#破译 再来 继续第 %d 局，或 #破译 每日 返回今日挑战。", state.Round+1)
	}
	return fmt.Sprintf("破译成功！答案是 %s，同群共用 %d 次猜测。\n候选收窄到 1 种，本轮挑战完成。\n%s",
		state.Secret, len(state.Guesses), next)
}

func vaultHintResult(state vaultState) Result {
	if vaultWon(state) {
		return Result{Text: vaultSolvedText(state), State: state}
	}
	remaining := vaultRemaining(state.Secret, state.Guesses, state.Hints)
	if len(remaining) <= 2 {
		text := fmt.Sprintf("候选只剩 %d 种，先提交其中一种更直接。\n下一步：发送 #破译 四位数字 验证。",
			len(remaining))
		return Result{Text: text, State: state}
	}
	if len(state.Hints) >= vaultMaxHints {
		text := fmt.Sprintf("已获得 %d 条线索，候选还剩 %d 种。\n下一步：发送 #破译 四位数字 收束答案。",
			len(state.Hints), len(remaining))
		return Result{Text: text, State: state}
	}

	hint, ok := vaultChooseHint(state, remaining)
	if !ok {
		text := fmt.Sprintf("当前线索下暂无可补充的提示，候选还剩 %d 种。\n下一步：发送 #破译 四位数字 验证。",
			len(remaining))
		return Result{Text: text, State: state}
	}

	state.Hints = append(state.Hints, hint)
	after := vaultRemainingCount(state.Secret, state.Guesses, state.Hints)
	text := fmt.Sprintf("线索：%s。候选从 %d 种收窄到 %d 种。\n%s",
		vaultDescribeHint(hint), len(remaining), after, vaultNextStep(after, len(state.Hints)))
	return Result{Text: text, State: state}
}

func vaultChooseHint(state vaultState, remaining []string) (vaultHint, bool) {
	used := make(map[string]struct{}, len(state.Hints))
	for _, hint := range state.Hints {
		used[vaultHintKey(hint)] = struct{}{}
	}

	options := make([]vaultHint, 0, 64)
	for pos := 0; pos < 4; pos++ {
		digit := int(state.Secret[pos] - '0')
		for other := 0; other < 10; other++ {
			if other != digit {
				options = append(options, vaultHint{Kind: vaultHintNotPos, Pos: pos, Digit: other})
			}
		}
		options = append(options, vaultHint{Kind: vaultHintParity, Pos: pos, Parity: digit % 2})
		options = append(options, vaultHint{Kind: vaultHintHalf, Pos: pos, High: digit >= 5})
	}
	for digit := 0; digit < 10; digit++ {
		if strings.IndexByte(state.Secret, byte('0'+digit)) < 0 {
			options = append(options, vaultHint{Kind: vaultHintAbsent, Digit: digit})
		}
	}

	total := len(remaining)
	var best vaultHint
	bestDelta := int(^uint(0) >> 1)
	bestRemoved := -1
	found := false

	for _, option := range options {
		if _, exists := used[vaultHintKey(option)]; exists {
			continue
		}
		kept := 0
		for _, candidate := range remaining {
			if vaultMatchesHint(candidate, option) {
				kept++
			}
		}
		removed := total - kept
		minRemoved := total * 12 / 100
		if minRemoved < 1 {
			minRemoved = 1
		}
		if kept < 2 || removed < minRemoved || removed*100 > total*60 {
			continue
		}
		ratio := removed * 100 / total
		delta := ratio - 35
		if delta < 0 {
			delta = -delta
		}
		if delta < bestDelta || (delta == bestDelta && removed > bestRemoved) {
			best = option
			bestDelta = delta
			bestRemoved = removed
			found = true
		}
	}
	return best, found
}

func vaultDescribeHint(hint vaultHint) string {
	switch hint.Kind {
	case vaultHintAbsent:
		return fmt.Sprintf("数字 %d 不在密码中", hint.Digit)
	case vaultHintNotPos:
		return fmt.Sprintf("第 %d 位的数字不是 %d", hint.Pos+1, hint.Digit)
	case vaultHintParity:
		if hint.Parity == 0 {
			return fmt.Sprintf("第 %d 位是偶数", hint.Pos+1)
		}
		return fmt.Sprintf("第 %d 位是奇数", hint.Pos+1)
	case vaultHintHalf:
		if hint.High {
			return fmt.Sprintf("第 %d 位在 5-9 之间", hint.Pos+1)
		}
		return fmt.Sprintf("第 %d 位在 0-4 之间", hint.Pos+1)
	default:
		return "继续收束候选"
	}
}

func vaultNextStep(remaining, hintCount int) string {
	if remaining <= 1 {
		return "下一步：直接提交唯一候选。"
	}
	if hintCount >= vaultMaxHints {
		return "下一步：发送 #破译 四位数字 验证。"
	}
	return "下一步：发送 #破译 四位数字，或 #破译 提示 获取线索。"
}
