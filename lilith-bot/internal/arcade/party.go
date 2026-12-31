package arcade

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	partyStateVersion       = 1
	partyMaxStateBytes      = 16 << 10
	partyDuelWaitTimeout    = 3 * time.Minute
	partyDuelTurnTimeout    = 60 * time.Second
	partyDuelMaxRounds      = 6
	partyDuelStartHP        = 10
	partyDuelStartQi        = 2
	partyDuelMaxQi          = 4
	partyDuelModeWait       = "wait"
	partyDuelModeFight      = "fight"
	partyDuelModeSolo       = "solo"
	partyPracticeName       = "陪练木偶"
	partyDiceMaxRolls       = 4
	partyDiceDailyAttempts  = 3
	partyDiceBoardLimit     = 10
	partyDiceBoardShow      = 5
	partyDiceActiveLimit    = 24
	partyDicePlaysLimit     = 64
	partyDiceMaxScore       = 44
	partyDiceMaxSeq         = 1000000000
	partyDuelHelpText       = "【擂台规则】公开回合制，每人体力10、能量2，最多6回合。蓄力+2能量；快攻耗1打2；重击耗3打4；格挡耗1挡下击2伤；闪避耗1避下击；破防耗2打1，克制格挡与闪避时打2。打满6回合先比体力，再比能量。\n指令：#擂台 发起 开擂，#擂台 加入 应战，#擂台 陪练 单人；轮到你时发送 #擂台 蓄力|快攻|重击|格挡|闪避|破防。"
	partyDiceHelpText       = "【碰运气】掷两枚骰子累加本轮积分，出现对子立即归零；最多4掷，随时可收手。每日3次机会，取最高分进本群日榜，纯积分娱乐。\n下一步：发送 #碰运气 开始（裸发 #碰运气 也会开局），或 #碰运气 榜 看今日群榜。"
	partyDiceInvalidText    = "未识别操作。下一步：发送 #碰运气 开始|再掷|收手|榜|状态|规则。"
	partyDiceEmptyBoardText = "今日群榜暂无成绩。\n下一步：发送 #碰运气 开始 掷骰冲榜。"
)

var partyZone = time.FixedZone("Asia/Shanghai", 8*60*60)

type partyState struct {
	Version int        `json:"v"`
	Duel    *partyDuel `json:"duel,omitempty"`
	Dice    *partyDice `json:"dice,omitempty"`
}

type partyDuel struct {
	Mode     string `json:"mode"`
	User1    uint64 `json:"u1"`
	User2    uint64 `json:"u2,omitempty"`
	Name1    string `json:"n1"`
	Name2    string `json:"n2,omitempty"`
	HP1      int    `json:"h1"`
	HP2      int    `json:"h2"`
	Qi1      int    `json:"q1"`
	Qi2      int    `json:"q2"`
	Stance1  string `json:"s1,omitempty"`
	Stance2  string `json:"s2,omitempty"`
	Round    int    `json:"round"`
	Turn     int    `json:"turn"`
	Deadline int64  `json:"deadline"`
}

type partyDuelOutcome struct {
	QiBefore       int
	QiAfter        int
	TargetHPBefore int
	TargetHPAfter  int
	Damage         int
	Guarded        bool
	Dodged         bool
	Broke          bool
}

type partyDice struct {
	Day    string          `json:"day"`
	Seq    int             `json:"seq"`
	Board  []partyDiceRank `json:"board,omitempty"`
	Active []partyDiceRun  `json:"active,omitempty"`
	Plays  []partyDicePlay `json:"plays,omitempty"`
}

type partyDiceRank struct {
	User  uint64 `json:"u"`
	Name  string `json:"n"`
	Score int    `json:"s"`
	Order int    `json:"o"`
}

type partyDiceRun struct {
	User    uint64 `json:"u"`
	Name    string `json:"n"`
	Pending int    `json:"p"`
	Rolls   int    `json:"r"`
	Order   int    `json:"o"`
}

type partyDicePlay struct {
	User uint64 `json:"u"`
	Used int    `json:"n"`
}

func party(in Input) Result {
	return partyDispatch(in, partyClock(in))
}

func partyDispatch(in Input, now time.Time) Result {
	state, duelReset, diceReset := partyLoadState(in.State)
	var res Result

	switch strings.TrimSpace(in.Command) {
	case "擂台":
		res = partyDuelCommand(in, &state, now, duelReset)
	case "碰运气":
		res = partyDiceCommand(in, &state, now, diceReset)
	default:
		res = Result{Text: "未识别玩法。下一步：发送 #擂台 规则，或 #碰运气 规则。"}
	}

	if (duelReset || diceReset) && res.State == nil {
		clean := state
		res.State = &clean
	}
	return res
}

func partyClock(in Input) time.Time {
	now := in.Now
	if now.IsZero() {
		now = time.Now()
	}
	return now.In(partyZone)
}

func partyUserID(user string) uint64 {
	return seed("party-user", user)
}

func partyLoadState(raw json.RawMessage) (partyState, bool, bool) {
	fresh := partyState{Version: partyStateVersion}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return fresh, false, false
	}
	if len(trimmed) > partyMaxStateBytes {
		return fresh, true, true
	}

	var state partyState
	if err := json.Unmarshal(trimmed, &state); err != nil || state.Version != partyStateVersion {
		return fresh, true, true
	}

	duelReset := false
	diceReset := false
	if state.Duel != nil && !partyValidDuel(state.Duel) {
		state.Duel = nil
		duelReset = true
	}
	if state.Dice != nil && !partyValidDice(state.Dice) {
		state.Dice = nil
		diceReset = true
	}
	return state, duelReset, diceReset
}

func partyValidName(name string) bool {
	if name == "" {
		return false
	}
	count := 0
	for _, r := range name {
		count++
		if count > 8 || !unicode.Is(unicode.Han, r) {
			return false
		}
	}
	return count >= 1
}

func partyValidStance(stance string) bool {
	return stance == "" || stance == "guard" || stance == "dodge"
}

func partyValidDuel(d *partyDuel) bool {
	if d == nil || d.User1 == 0 || !partyValidName(d.Name1) {
		return false
	}
	if d.HP1 < 1 || d.HP1 > partyDuelStartHP || d.HP2 < 1 || d.HP2 > partyDuelStartHP {
		return false
	}
	if d.Qi1 < 0 || d.Qi1 > partyDuelMaxQi || d.Qi2 < 0 || d.Qi2 > partyDuelMaxQi {
		return false
	}
	if !partyValidStance(d.Stance1) || !partyValidStance(d.Stance2) {
		return false
	}
	if d.Round < 1 || d.Round > partyDuelMaxRounds || d.Deadline <= 0 {
		return false
	}

	switch d.Mode {
	case partyDuelModeWait:
		return d.User2 == 0 && d.Name2 == "" && d.Stance1 == "" && d.Stance2 == "" &&
			d.HP1 == partyDuelStartHP && d.HP2 == partyDuelStartHP &&
			d.Qi1 == partyDuelStartQi && d.Qi2 == partyDuelStartQi &&
			d.Round == 1 && d.Turn == 1
	case partyDuelModeFight:
		return d.User2 != 0 && d.User2 != d.User1 && partyValidName(d.Name2) &&
			(d.Turn == 1 || d.Turn == 2)
	case partyDuelModeSolo:
		return d.User2 == 0 && d.Name2 == partyPracticeName && d.Turn == 1
	default:
		return false
	}
}

func partyValidDice(d *partyDice) bool {
	if d == nil || !partyDayValid(d.Day) || d.Seq < 0 || d.Seq > partyDiceMaxSeq {
		return false
	}
	if len(d.Board) > partyDiceBoardLimit || len(d.Active) > partyDiceActiveLimit ||
		len(d.Plays) > partyDicePlaysLimit {
		return false
	}

	seenBoard := make(map[uint64]struct{}, len(d.Board))
	for _, entry := range d.Board {
		if entry.User == 0 || !partyValidName(entry.Name) ||
			entry.Score < 1 || entry.Score > partyDiceMaxScore ||
			entry.Order < 1 || entry.Order > d.Seq {
			return false
		}
		if _, exists := seenBoard[entry.User]; exists {
			return false
		}
		seenBoard[entry.User] = struct{}{}
	}

	seenActive := make(map[uint64]struct{}, len(d.Active))
	for _, run := range d.Active {
		if run.User == 0 || !partyValidName(run.Name) ||
			run.Pending < 1 || run.Pending > partyDiceMaxScore ||
			run.Rolls < 1 || run.Rolls >= partyDiceMaxRolls ||
			run.Order < 1 || run.Order > d.Seq {
			return false
		}
		if _, exists := seenActive[run.User]; exists {
			return false
		}
		seenActive[run.User] = struct{}{}
	}

	seenPlays := make(map[uint64]struct{}, len(d.Plays))
	for _, play := range d.Plays {
		if play.User == 0 || play.Used < 0 || play.Used > partyDiceDailyAttempts {
			return false
		}
		if _, exists := seenPlays[play.User]; exists {
			return false
		}
		seenPlays[play.User] = struct{}{}
	}
	return true
}

func partyDayValid(day string) bool {
	if len(day) != 10 {
		return false
	}
	parsed, err := time.Parse("2006-01-02", day)
	return err == nil && parsed.Format("2006-01-02") == day
}

func partyDay(now time.Time) string {
	return now.In(partyZone).Format("2006-01-02")
}

func partyDuelIntent(args string) string {
	trimmed := strings.TrimSpace(args)
	if trimmed == "" {
		return "bare"
	}
	fields := strings.Fields(trimmed)
	switch fields[0] {
	case "发起", "创建", "开擂", "开局", "设擂":
		return "start"
	case "加入", "应战", "参战", "接擂":
		return "join"
	case "陪练", "练习", "单练", "训练":
		return "solo"
	case "认输", "放弃", "退出", "撤擂":
		return "forfeit"
	case "规则", "帮助", "玩法", "?":
		return "help"
	case "状态", "查看", "看":
		return "status"
	}
	if _, ok := partyParseMove(trimmed); ok {
		return "move"
	}
	return "unknown"
}

func partyParseMove(args string) (string, bool) {
	fields := strings.Fields(args)
	if len(fields) == 0 {
		return "", false
	}
	token := fields[0]
	if (token == "出招" || token == "使用" || token == "用") && len(fields) > 1 {
		token = fields[1]
	}
	switch token {
	case "蓄力", "蓄":
		return "charge", true
	case "快攻", "快":
		return "fast", true
	case "重击", "重":
		return "heavy", true
	case "格挡", "挡":
		return "guard", true
	case "闪避", "闪":
		return "dodge", true
	case "破防", "破":
		return "break", true
	default:
		return "", false
	}
}

func partyMoveLabel(move string) string {
	switch move {
	case "charge":
		return "蓄力"
	case "fast":
		return "快攻"
	case "heavy":
		return "重击"
	case "guard":
		return "格挡"
	case "dodge":
		return "闪避"
	case "break":
		return "破防"
	default:
		return "招式"
	}
}

func partyMoveCost(move string) int {
	switch move {
	case "fast", "guard", "dodge":
		return 1
	case "break":
		return 2
	case "heavy":
		return 3
	default:
		return 0
	}
}

func partyDuelCommand(in Input, state *partyState, now time.Time, reset bool) Result {
	prefix := ""
	if reset {
		prefix = "擂台记录异常，已重置。\n"
	}

	if state.Duel != nil {
		if timeoutText, expired := partyDuelTimeout(state.Duel, now); expired {
			state.Duel = nil
			return Result{Text: prefix + "【擂台】" + timeoutText, State: state}
		}
	}

	id := partyUserID(in.User)
	name := alias(in.User)
	intent := partyDuelIntent(in.Args)
	duel := state.Duel

	switch intent {
	case "help":
		text := prefix + partyDuelHelpText
		if duel != nil {
			text += "\n" + partyDuelStatus(duel, now)
		}
		return partyDuelKeepOrReset(text, reset, state)
	case "status":
		if duel == nil {
			text := "当前没有擂台。\n下一步：发送 #擂台 发起 双人开擂，或 #擂台 陪练 单人练习。"
			return partyDuelKeepOrReset(prefix+text, reset, state)
		}
		return partyDuelKeepOrReset(prefix+partyDuelStatus(duel, now), reset, state)
	case "bare":
		if duel == nil {
			return partyDuelStartWait(state, id, name, now, reset)
		}
		if duel.Mode == partyDuelModeWait {
			if duel.User1 == id {
				text := fmt.Sprintf("你已设擂（擂主·%s），仍在等待对手。\n下一步：对手发送 #擂台 加入 应战；你可发送 #擂台 陪练 转为单人练习。", duel.Name1)
				return partyDuelKeepOrReset(prefix+text, reset, state)
			}
			return partyDuelJoinWait(state, duel, id, name, now, reset)
		}
		return partyDuelKeepOrReset(prefix+partyDuelStatus(duel, now), reset, state)
	case "start":
		if duel == nil {
			return partyDuelStartWait(state, id, name, now, reset)
		}
		var text string
		if duel.Mode == partyDuelModeWait {
			if duel.User1 == id {
				text = fmt.Sprintf("你已设擂（擂主·%s），等待对手加入。\n下一步：对手发送 #擂台 加入；你可发送 #擂台 陪练 转为单人练习。", duel.Name1)
			} else {
				text = fmt.Sprintf("已有擂主·%s设擂。\n下一步：发送 #擂台 加入 应战，不能另开抢位。", duel.Name1)
			}
		} else {
			text = "当前擂台进行中，不能另开新局。\n下一步：发送 #擂台 状态 查看，或用过 #擂台 认输 退出。"
		}
		return partyDuelKeepOrReset(prefix+text, reset, state)
	case "join":
		if duel == nil {
			text := "当前没有可加入的擂台。\n下一步：发送 #擂台 发起 开擂，或 #擂台 陪练 单人练习。"
			return partyDuelKeepOrReset(prefix+text, reset, state)
		}
		if duel.Mode == partyDuelModeWait {
			if duel.User1 == id {
				text := fmt.Sprintf("擂主·%s不能加入自己的擂台。\n下一步：等待对手发送 #擂台 加入；单人请发 #擂台 陪练。", duel.Name1)
				return partyDuelKeepOrReset(prefix+text, reset, state)
			}
			return partyDuelJoinWait(state, duel, id, name, now, reset)
		}
		if duel.Mode == partyDuelModeFight && (id == duel.User1 || id == duel.User2) {
			text := "你已在本局擂台。\n下一步：发送 #擂台 状态 查看，轮到你时再出招。"
			return partyDuelKeepOrReset(prefix+text, reset, state)
		}
		text := "本局已满两人，不能抢位。\n下一步：等本局结束或超时后再开；途中可用 #擂台 状态 查看。"
		return partyDuelKeepOrReset(prefix+text, reset, state)
	case "solo":
		if duel != nil && !(duel.Mode == partyDuelModeWait && duel.User1 == id) {
			text := "当前擂台占用中，暂不能另开陪练。\n下一步：先完成或等待本局超时；发送 #擂台 状态 查看。"
			return partyDuelKeepOrReset(prefix+text, reset, state)
		}
		state.Duel = partyDuelNewSolo(id, name, now)
		text := fmt.Sprintf("【陪练】%s vs %s开打。体力10、能量2，共6回合。\n蓄力+2；快攻/格挡/闪避耗1；破防耗2；重击耗3。\n你先手，60秒内发送 #擂台 蓄力|快攻|重击|格挡|闪避|破防。", name, partyPracticeName)
		return Result{Text: prefix + text, State: state}
	case "forfeit":
		if duel == nil {
			text := "当前没有进行中的擂台。\n下一步：发送 #擂台 发起 或 #擂台 陪练。"
			return partyDuelKeepOrReset(prefix+text, reset, state)
		}
		if duel.Mode == partyDuelModeWait {
			if duel.User1 != id {
				text := "只有设擂者可以撤擂。\n下一步：想应战可发送 #擂台 加入。"
				return partyDuelKeepOrReset(prefix+text, reset, state)
			}
			state.Duel = nil
			text := "已撤擂。\n下一步：发送 #擂台 发起 重新开擂，或 #擂台 陪练。"
			return Result{Text: prefix + text, State: state}
		}
		if duel.Mode == partyDuelModeSolo {
			if duel.User1 != id {
				text := "当前陪练属于其他玩家。\n下一步：等结束后发送 #擂台 陪练。"
				return partyDuelKeepOrReset(prefix+text, reset, state)
			}
			state.Duel = nil
			text := "陪练已结束。\n下一步：发送 #擂台 陪练 再来一局，或 #擂台 发起 双人开擂。"
			return Result{Text: prefix + text, State: state}
		}
		var loser, winner int
		if id == duel.User1 {
			loser, winner = 1, 2
		} else if id == duel.User2 {
			loser, winner = 2, 1
		} else {
			text := "只有场上两人可以认输。\n下一步：发送 #擂台 状态 查看当前对局。"
			return partyDuelKeepOrReset(prefix+text, reset, state)
		}
		state.Duel = nil
		text := fmt.Sprintf("%s认输，%s获胜！\n下一步：发送 #擂台 发起 可再开一局。",
			partyDuelActorLabel(duel, loser), partyDuelActorLabel(duel, winner))
		return Result{Text: prefix + text, State: state}
	case "move":
		return partyDuelMoveCommand(in, state, now, reset, id, prefix)
	default:
		text := "未识别操作。\n下一步：发送 #擂台 发起|加入|陪练|状态|认输，轮到你时发送 蓄力|快攻|重击|格挡|闪避|破防。"
		return partyDuelKeepOrReset(prefix+text, reset, state)
	}
}

func partyDuelKeepOrReset(text string, reset bool, state *partyState) Result {
	if reset {
		return Result{Text: text, State: state}
	}
	return Result{Text: text}
}

func partyDuelStartWait(state *partyState, id uint64, name string, now time.Time, reset bool) Result {
	state.Duel = &partyDuel{
		Mode:     partyDuelModeWait,
		User1:    id,
		Name1:    name,
		HP1:      partyDuelStartHP,
		HP2:      partyDuelStartHP,
		Qi1:      partyDuelStartQi,
		Qi2:      partyDuelStartQi,
		Round:    1,
		Turn:     1,
		Deadline: now.Add(partyDuelWaitTimeout).UnixNano(),
	}
	text := fmt.Sprintf("【擂台】擂主·%s已设擂，等待对手加入（3分钟有效）。\n公开回合制：体力10、能量2，最多6回合。蓄力+2；快攻耗1打2；重击耗3打4；格挡耗1减2伤；闪避耗1避一击；破防耗2打1，克制格挡/闪避时打2。\n下一步：对手发送 #擂台 加入 应战；单人练习发送 #擂台 陪练。", name)
	if reset {
		text = "擂台记录异常，已重置。\n" + text
	}
	return Result{Text: text, State: state}
}

func partyDuelJoinWait(state *partyState, duel *partyDuel, id uint64, name string, now time.Time, reset bool) Result {
	duel.Mode = partyDuelModeFight
	duel.User2 = id
	duel.Name2 = name
	duel.HP1 = partyDuelStartHP
	duel.HP2 = partyDuelStartHP
	duel.Qi1 = partyDuelStartQi
	duel.Qi2 = partyDuelStartQi
	duel.Stance1 = ""
	duel.Stance2 = ""
	duel.Round = 1
	duel.Turn = 1
	duel.Deadline = now.Add(partyDuelTurnTimeout).UnixNano()
	text := fmt.Sprintf("【擂台】开打：擂主·%s vs 挑战者·%s。\n双方体力10、能量2，共6回合。第1回合由擂主·%s先手，60秒内出手。\n招式：#擂台 蓄力|快攻|重击|格挡|闪避|破防（蓄力+2；快攻/格挡/闪避耗1；破防耗2；重击耗3）。",
		duel.Name1, duel.Name2, duel.Name1)
	if reset {
		text = "擂台记录异常，已重置。\n" + text
	}
	return Result{Text: text, State: state}
}

func partyDuelNewSolo(id uint64, name string, now time.Time) *partyDuel {
	return &partyDuel{
		Mode:     partyDuelModeSolo,
		User1:    id,
		Name1:    name,
		Name2:    partyPracticeName,
		HP1:      partyDuelStartHP,
		HP2:      partyDuelStartHP,
		Qi1:      partyDuelStartQi,
		Qi2:      partyDuelStartQi,
		Round:    1,
		Turn:     1,
		Deadline: now.Add(partyDuelTurnTimeout).UnixNano(),
	}
}

func partyDuelTimeout(d *partyDuel, now time.Time) (string, bool) {
	if now.UnixNano() < d.Deadline {
		return "", false
	}
	switch d.Mode {
	case partyDuelModeWait:
		return fmt.Sprintf("等待对手超时，擂主·%s的擂台已撤下。\n下一步：发送 #擂台 发起 重新开擂，或 #擂台 陪练。", d.Name1), true
	case partyDuelModeFight:
		loser := d.Turn
		winner := 3 - loser
		return fmt.Sprintf("第%d回合超时，%s未出招判负，%s获胜！\n下一步：发送 #擂台 发起 可再开一局。",
			d.Round, partyDuelActorLabel(d, loser), partyDuelActorLabel(d, winner)), true
	default:
		return "陪练出招超时，陪练木偶获胜。\n下一步：发送 #擂台 陪练 可再试。", true
	}
}

func partyDuelStatus(d *partyDuel, now time.Time) string {
	left := partyDuelSecondsLeft(d.Deadline, now)
	switch d.Mode {
	case partyDuelModeWait:
		return fmt.Sprintf("【擂台】擂主·%s已设擂，等待对手加入（剩%d秒）。\n下一步：发送 #擂台 加入 应战，或 #擂台 陪练 单人练习。",
			d.Name1, left)
	case partyDuelModeFight:
		return fmt.Sprintf("【擂台】第%d回合，体力 擂主·%s %d/10、挑战者·%s %d/10；能量 %d、%d。\n轮到%s出手（剩%d秒）。\n下一步：#擂台 蓄力|快攻|重击|格挡|闪避|破防；#擂台 认输 可退出。",
			d.Round, d.Name1, d.HP1, d.Name2, d.HP2, d.Qi1, d.Qi2, partyDuelActorLabel(d, d.Turn), left)
	default:
		return fmt.Sprintf("【擂台·陪练】第%d回合，%s体力 %d/10、能量 %d；%s体力 %d/10、能量 %d（剩%d秒）。\n下一步：发送 #擂台 蓄力|快攻|重击|格挡|闪避|破防。",
			d.Round, d.Name1, d.HP1, d.Qi1, partyPracticeName, d.HP2, d.Qi2, left)
	}
}

func partyDuelSecondsLeft(deadline int64, now time.Time) int {
	diff := deadline - now.UnixNano()
	if diff <= 0 {
		return 0
	}
	seconds := (diff + int64(time.Second) - 1) / int64(time.Second)
	if seconds > 86400 {
		return 86400
	}
	return int(seconds)
}

func partyDuelActorLabel(d *partyDuel, who int) string {
	if d.Mode == partyDuelModeSolo {
		if who == 2 {
			return partyPracticeName
		}
		return d.Name1
	}
	if who == 1 {
		return "擂主·" + d.Name1
	}
	return "挑战者·" + d.Name2
}

func partyDuelMoveCommand(in Input, state *partyState, now time.Time, reset bool, id uint64, prefix string) Result {
	duel := state.Duel
	if duel == nil {
		text := "当前没有擂台，不能出招。\n下一步：发送 #擂台 发起 或 #擂台 陪练。"
		return partyDuelKeepOrReset(prefix+text, reset, state)
	}
	move, ok := partyParseMove(in.Args)
	if !ok {
		text := "招式未识别。\n下一步：发送 #擂台 蓄力|快攻|重击|格挡|闪避|破防。"
		return partyDuelKeepOrReset(prefix+text, reset, state)
	}

	if duel.Mode == partyDuelModeWait {
		if duel.User1 == id {
			text := "对手尚未加入，暂不能出招。\n下一步：对手发送 #擂台 加入；你可发 #擂台 陪练 转为单人练习。"
			return partyDuelKeepOrReset(prefix+text, reset, state)
		}
		text := "本局尚缺一位对手。\n下一步：先发送 #擂台 加入 应战，再加入后出招。"
		return partyDuelKeepOrReset(prefix+text, reset, state)
	}

	actor := 0
	if duel.Mode == partyDuelModeSolo {
		if duel.User1 != id {
			text := "旁观者不能操作本局陪练。\n下一步：等结束后发送 #擂台 陪练。"
			return partyDuelKeepOrReset(prefix+text, reset, state)
		}
		actor = 1
	} else {
		if duel.User1 == id {
			actor = 1
		} else if duel.User2 == id {
			actor = 2
		} else {
			text := "旁观者不能操作本局擂台。\n下一步：发送 #擂台 状态 查看当前对局。"
			return partyDuelKeepOrReset(prefix+text, reset, state)
		}
	}

	if duel.Turn != actor {
		text := fmt.Sprintf("现在轮到%s出招，请稍候（60秒内未出招判负）。\n下一步：发送 #擂台 状态 查看。", partyDuelActorLabel(duel, duel.Turn))
		return partyDuelKeepOrReset(prefix+text, reset, state)
	}

	qi := partyDuelQi(duel, actor)
	cost := partyMoveCost(move)
	if move == "charge" && qi >= partyDuelMaxQi {
		text := "能量已满（4/4），蓄力不会增加能量。\n下一步：改选 #擂台 快攻|重击|格挡|闪避|破防。"
		return partyDuelKeepOrReset(prefix+text, reset, state)
	}
	if qi < cost {
		text := fmt.Sprintf("%s能量不足（%d/4），【%s】需要%d点。\n下一步：先发送 #擂台 蓄力。",
			partyDuelActorLabel(duel, actor), qi, partyMoveLabel(move), cost)
		return partyDuelKeepOrReset(prefix+text, reset, state)
	}

	round := duel.Round
	line := partyDuelApplyLine(duel, actor, move, round)
	lines := []string{line}

	target := 3 - actor
	if partyDuelHP(duel, target) == 0 {
		state.Duel = nil
		lines = append(lines, fmt.Sprintf("%s体力归零，%s获胜！\n下一步：发送 #擂台 发起 可再开一局。",
			partyDuelActorLabel(duel, target), partyDuelActorLabel(duel, actor)))
		return Result{Text: prefix + strings.Join(lines, "\n"), State: state}
	}

	if duel.Mode == partyDuelModeSolo {
		aiMove := partyPracticeChoice(in, duel)
		aiLine := partyDuelApplyLine(duel, 2, aiMove, round)
		lines = append(lines, aiLine)
		if partyDuelHP(duel, 1) == 0 {
			state.Duel = nil
			lines = append(lines, "体力归零，陪练木偶获胜。\n下一步：发送 #擂台 陪练 可再试。")
			return Result{Text: prefix + strings.Join(lines, "\n"), State: state}
		}
		if duel.Round >= partyDuelMaxRounds {
			lines = append(lines, partyDuelFinishLine(duel))
			state.Duel = nil
			return Result{Text: prefix + strings.Join(lines, "\n"), State: state}
		}
		duel.Round++
		duel.Turn = 1
		duel.Deadline = now.Add(partyDuelTurnTimeout).UnixNano()
		lines = append(lines, partyDuelNextPrompt(duel))
		return Result{Text: prefix + strings.Join(lines, "\n"), State: state}
	}

	if actor == 1 {
		duel.Turn = 2
		duel.Deadline = now.Add(partyDuelTurnTimeout).UnixNano()
		lines = append(lines, partyDuelNextPrompt(duel))
		return Result{Text: prefix + strings.Join(lines, "\n"), State: state}
	}

	if duel.Round >= partyDuelMaxRounds {
		lines = append(lines, partyDuelFinishLine(duel))
		state.Duel = nil
		return Result{Text: prefix + strings.Join(lines, "\n"), State: state}
	}
	duel.Round++
	duel.Turn = 1
	duel.Deadline = now.Add(partyDuelTurnTimeout).UnixNano()
	lines = append(lines, partyDuelNextPrompt(duel))
	return Result{Text: prefix + strings.Join(lines, "\n"), State: state}
}

func partyDuelQi(d *partyDuel, who int) int {
	if who == 1 {
		return d.Qi1
	}
	return d.Qi2
}

func partyDuelHP(d *partyDuel, who int) int {
	if who == 1 {
		return d.HP1
	}
	return d.HP2
}

func partyDuelStats(d *partyDuel, who int) (*int, *int, *string) {
	if who == 1 {
		return &d.HP1, &d.Qi1, &d.Stance1
	}
	return &d.HP2, &d.Qi2, &d.Stance2
}

func partyDuelApply(d *partyDuel, actor int, move string) partyDuelOutcome {
	actorHP, actorQi, actorStance := partyDuelStats(d, actor)
	targetHP, _, targetStance := partyDuelStats(d, 3-actor)
	out := partyDuelOutcome{
		QiBefore:       *actorQi,
		TargetHPBefore: *targetHP,
	}

	facing := *targetStance
	*targetStance = ""
	*actorStance = ""
	*actorQi -= partyMoveCost(move)

	switch move {
	case "charge":
		*actorQi += 2
		if *actorQi > partyDuelMaxQi {
			*actorQi = partyDuelMaxQi
		}
	case "guard":
		*actorStance = "guard"
	case "dodge":
		*actorStance = "dodge"
	case "fast", "heavy", "break":
		damage := 1
		if move == "fast" {
			damage = 2
		} else if move == "heavy" {
			damage = 4
		}
		switch {
		case move == "break" && facing != "":
			damage = 2
			out.Broke = true
		case (move == "fast" || move == "heavy") && facing == "dodge":
			damage = 0
			out.Dodged = true
		case move == "fast" && facing == "guard":
			damage = 0
			out.Guarded = true
		case move == "heavy" && facing == "guard":
			damage -= 2
			out.Guarded = true
		}
		out.Damage = damage
		*targetHP -= damage
		if *targetHP < 0 {
			*targetHP = 0
		}
	}

	out.QiAfter = *actorQi
	out.TargetHPAfter = *targetHP
	_ = actorHP
	return out
}

func partyDuelApplyLine(d *partyDuel, actor int, move string, round int) string {
	out := partyDuelApply(d, actor, move)
	actorLabel := partyDuelActorLabel(d, actor)
	targetLabel := partyDuelActorLabel(d, 3-actor)

	switch move {
	case "charge":
		return fmt.Sprintf("第%d回合 %s 蓄力，能量 %d→%d。", round, actorLabel, out.QiBefore, out.QiAfter)
	case "guard":
		return fmt.Sprintf("第%d回合 %s 格挡，进入格挡姿态（能量剩%d）。", round, actorLabel, out.QiAfter)
	case "dodge":
		return fmt.Sprintf("第%d回合 %s 闪避，进入闪避姿态（能量剩%d）。", round, actorLabel, out.QiAfter)
	case "break":
		if out.Broke {
			return fmt.Sprintf("第%d回合 %s 破防，破开%s的防御，%s体力 %d→%d。",
				round, actorLabel, targetLabel, targetLabel, out.TargetHPBefore, out.TargetHPAfter)
		}
		return fmt.Sprintf("第%d回合 %s 破防命中，%s体力 %d→%d。",
			round, actorLabel, targetLabel, out.TargetHPBefore, out.TargetHPAfter)
	default:
		label := partyMoveLabel(move)
		switch {
		case out.Dodged:
			return fmt.Sprintf("第%d回合 %s %s，被%s闪避，体力仍为%d。",
				round, actorLabel, label, targetLabel, out.TargetHPAfter)
		case out.Guarded:
			return fmt.Sprintf("第%d回合 %s %s，被%s格挡减伤，体力 %d→%d。",
				round, actorLabel, label, targetLabel, out.TargetHPBefore, out.TargetHPAfter)
		default:
			return fmt.Sprintf("第%d回合 %s %s命中，%s体力 %d→%d。",
				round, actorLabel, label, targetLabel, out.TargetHPBefore, out.TargetHPAfter)
		}
	}
}

func partyPracticeChoice(in Input, d *partyDuel) string {
	roll := int(partyMix(seed(
		"party-practice",
		in.Bot,
		in.Chat,
		in.Key,
		strconv.FormatUint(d.User1, 10),
		strconv.Itoa(d.Round),
		strconv.Itoa(d.HP1),
		strconv.Itoa(d.HP2),
		strconv.Itoa(d.Qi1),
		strconv.Itoa(d.Qi2),
	)) % 100)
	qi := d.Qi2
	if qi == 0 {
		return "charge"
	}
	if d.HP2 <= 4 && qi >= 1 && roll < 25 {
		if roll < 13 {
			return "guard"
		}
		return "dodge"
	}
	if qi >= 3 {
		switch {
		case roll < 22:
			return "heavy"
		case roll < 44:
			return "break"
		case roll < 66:
			return "fast"
		case roll < 78:
			return "guard"
		case roll < 90:
			return "dodge"
		case qi < partyDuelMaxQi:
			return "charge"
		default:
			return "fast"
		}
	}
	if qi == 2 {
		switch {
		case roll < 25:
			return "break"
		case roll < 50:
			return "fast"
		case roll < 68:
			return "guard"
		case roll < 84:
			return "dodge"
		default:
			return "charge"
		}
	}
	switch {
	case roll < 40:
		return "fast"
	case roll < 65:
		return "charge"
	case roll < 84:
		return "dodge"
	default:
		return "guard"
	}
}

func partyDuelFinishLine(d *partyDuel) string {
	if d.HP1 > d.HP2 {
		return fmt.Sprintf("6回合打满，体力占优，胜者%s！\n下一步：发送 #擂台 发起 可再开一局。", partyDuelActorLabel(d, 1))
	}
	if d.HP2 > d.HP1 {
		return fmt.Sprintf("6回合打满，体力占优，胜者%s！\n下一步：发送 #擂台 发起 可再开一局。", partyDuelActorLabel(d, 2))
	}
	if d.Qi1 > d.Qi2 {
		return fmt.Sprintf("6回合打满，体力持平、能量占优，胜者%s！\n下一步：发送 #擂台 发起 可再开一局。", partyDuelActorLabel(d, 1))
	}
	if d.Qi2 > d.Qi1 {
		return fmt.Sprintf("6回合打满，体力持平、能量占优，胜者%s！\n下一步：发送 #擂台 发起 可再开一局。", partyDuelActorLabel(d, 2))
	}
	return "6回合打满，双方体力与能量持平，平局。\n下一步：发送 #擂台 发起 再来一局。"
}

func partyDuelNextPrompt(d *partyDuel) string {
	who := d.Turn
	if d.Mode == partyDuelModeSolo {
		who = 1
	}
	return fmt.Sprintf("第%d回合，轮到%s出手（60秒内）：#擂台 蓄力|快攻|重击|格挡|闪避|破防。",
		d.Round, partyDuelActorLabel(d, who))
}

func partyDiceIntent(args string) string {
	trimmed := strings.TrimSpace(args)
	if trimmed == "" {
		return "start"
	}
	switch strings.Fields(trimmed)[0] {
	case "开始", "开局", "新局", "掷骰":
		return "start"
	case "再掷", "掷", "继续", "投":
		return "roll"
	case "收手", "收", "落袋", "锁定", "停":
		return "cash"
	case "榜", "排行", "榜单", "成绩":
		return "board"
	case "状态", "查看":
		return "status"
	case "放弃", "弃局":
		return "abandon"
	case "规则", "帮助", "玩法", "?":
		return "help"
	default:
		return "unknown"
	}
}

func partyDiceCommand(in Input, state *partyState, now time.Time, reset bool) Result {
	prefix := ""
	if reset {
		prefix = "碰运气记录异常，已重置。\n"
	}
	today := partyDay(now)
	freshState := false
	if state.Dice == nil {
		state.Dice = partyDiceFresh(today)
		state.Dice.Seq = 1
		freshState = true
	} else if state.Dice.Day != today {
		state.Dice = partyDiceFresh(today)
		state.Dice.Seq = 1
		freshState = true
	} else if state.Dice.Seq >= partyDiceMaxSeq-100 {
		state.Dice = partyDiceFresh(today)
		state.Dice.Seq = 1
		freshState = true
	}
	dice := state.Dice

	id := partyUserID(in.User)
	name := alias(in.User)
	intent := partyDiceIntent(in.Args)
	dirty := reset || freshState

	var res Result
	switch intent {
	case "start":
		res = partyDiceStart(in, state, dice, id, name, dirty, prefix)
	case "roll":
		res = partyDiceRollCommand(in, state, dice, id, dirty, prefix)
	case "cash":
		res = partyDiceCashCommand(state, dice, id, name, dirty, prefix)
	case "board":
		res = partyDiceBoardResult(state, dice, id, dirty, prefix)
	case "status":
		res = partyDiceStatusResult(state, dice, id, name, dirty, prefix)
	case "abandon":
		res = partyDiceAbandon(state, dice, id, dirty, prefix)
	case "help":
		res = partyDiceHelpResult(state, dice, id, dirty, prefix)
	default:
		res = partyDiceHelpResult(state, dice, id, dirty, prefix+partyDiceInvalidText+"\n")
	}
	return res
}

func partyDiceFresh(day string) *partyDice {
	return &partyDice{
		Day:    day,
		Seq:    1,
		Board:  make([]partyDiceRank, 0, partyDiceBoardLimit),
		Active: make([]partyDiceRun, 0, partyDiceActiveLimit),
		Plays:  make([]partyDicePlay, 0, partyDicePlaysLimit),
	}
}

func partyDiceStart(in Input, state *partyState, dice *partyDice, id uint64, name string, dirty bool, prefix string) Result {
	if idx := partyDiceFindRun(dice, id); idx >= 0 {
		run := dice.Active[idx]
		text := fmt.Sprintf("%s当前本轮 %d 分（已掷 %d/%d），无需重开。\n下一步：#碰运气 再掷 继续，#碰运气 收手 锁定。",
			prefixedParty(prefix, "【碰运气】"), run.Pending, run.Rolls, partyDiceMaxRolls)
		return partyDiceResult(state, text, dirty)
	}
	used := partyDiceUsed(dice, id)
	if used >= partyDiceDailyAttempts {
		text := fmt.Sprintf("%s今日3次挑战已用完。\n下一步：发送 #碰运气 榜 看今日群榜；明日刷新次数。", prefixedParty(prefix, "【碰运气】"))
		return partyDiceResult(state, text, dirty)
	}
	partyDiceMarkUsed(dice, id)
	dirty = true

	run := partyDiceRun{
		User:  id,
		Name:  name,
		Order: partyDiceNextSeq(dice),
	}
	a, b, bust := partyDiceRollOne(in, dice, &run)
	if bust {
		text := fmt.Sprintf("%s%s掷出 %d、%d，对子熄火！本轮积分归零。\n%s",
			prefix, "【碰运气】", a, b, partyDiceAttemptNext(dice, id))
		return Result{Text: text, State: state}
	}
	if run.Rolls >= partyDiceMaxRolls {
		text := fmt.Sprintf("%s%s第4掷 %d、%d，累计 %d 分，自动收手。\n%s",
			prefix, "【碰运气】", a, b, run.Pending, partyDiceBankAndNext(dice, &run))
		return Result{Text: text, State: state}
	}
	partyDiceAddRun(dice, run)
	text := fmt.Sprintf("%s【碰运气·%s】掷出 %d、%d，本轮 %d 分（1/%d掷）。\n下一步：#碰运气 再掷 继续（对子归零），或 #碰运气 收手 锁定。",
		prefix, name, a, b, run.Pending, partyDiceMaxRolls)
	return Result{Text: text, State: state}
}

func partyDiceRollCommand(in Input, state *partyState, dice *partyDice, id uint64, dirty bool, prefix string) Result {
	idx := partyDiceFindRun(dice, id)
	if idx < 0 {
		text := "今日没有进行中的挑战。\n下一步：发送 #碰运气 开始 掷第一次骰子。"
		return partyDiceResult(state, prefixedParty(prefix, "【碰运气】")+text, dirty)
	}
	run := dice.Active[idx]
	lost := run.Pending
	a, b, bust := partyDiceRollOne(in, dice, &run)
	if bust {
		dice.Active = append(dice.Active[:idx], dice.Active[idx+1:]...)
		text := fmt.Sprintf("%s【碰运气·%s】掷出 %d、%d，对子熄火！本轮 %d 分归零。\n%s",
			prefix, run.Name, a, b, lost, partyDiceAttemptNext(dice, id))
		return Result{Text: text, State: state}
	}
	if run.Rolls >= partyDiceMaxRolls {
		dice.Active = append(dice.Active[:idx], dice.Active[idx+1:]...)
		text := fmt.Sprintf("%s【碰运气·%s】第4掷 %d、%d，累计 %d 分，自动收手。\n%s",
			prefix, run.Name, a, b, run.Pending, partyDiceBankAndNext(dice, &run))
		return Result{Text: text, State: state}
	}
	dice.Active[idx] = run
	text := fmt.Sprintf("%s【碰运气·%s】掷出 %d、%d，本轮 %d 分（%d/%d掷）。\n下一步：#碰运气 再掷 继续（对子归零），或 #碰运气 收手 锁定。",
		prefix, run.Name, a, b, run.Pending, run.Rolls, partyDiceMaxRolls)
	return Result{Text: text, State: state}
}

func partyDiceCashCommand(state *partyState, dice *partyDice, id uint64, name string, dirty bool, prefix string) Result {
	idx := partyDiceFindRun(dice, id)
	if idx < 0 {
		text := "今日没有可收手的本轮积分。\n下一步：发送 #碰运气 开始 掷骰。"
		return partyDiceResult(state, prefixedParty(prefix, "【碰运气】")+text, dirty)
	}
	run := dice.Active[idx]
	dice.Active = append(dice.Active[:idx], dice.Active[idx+1:]...)
	run.Name = name
	text := fmt.Sprintf("%s【碰运气·%s】收手锁定 %d 分。\n%s",
		prefix, run.Name, run.Pending, partyDiceBankAndNext(dice, &run))
	return Result{Text: text, State: state}
}

func partyDiceBoardResult(state *partyState, dice *partyDice, id uint64, dirty bool, prefix string) Result {
	var lines []string
	lines = append(lines, fmt.Sprintf("%s【碰运气·%s 群榜】", prefix, dice.Day))
	if len(dice.Board) == 0 {
		lines = append(lines, partyDiceEmptyBoardText)
		return partyDiceResult(state, strings.Join(lines, "\n"), dirty)
	}
	limit := len(dice.Board)
	if limit > partyDiceBoardShow {
		limit = partyDiceBoardShow
	}
	for i := 0; i < limit; i++ {
		entry := dice.Board[i]
		mark := ""
		if entry.User == id {
			mark = "（你）"
		}
		lines = append(lines, fmt.Sprintf("%d. %s %d分%s", i+1, entry.Name, entry.Score, mark))
	}
	if len(dice.Board) > limit {
		lines = append(lines, fmt.Sprintf("共上榜%d人，此处展示前%d名。", len(dice.Board), limit))
	}
	lines = append(lines, "下一步：#碰运气 开始 冲榜，或 #碰运气 状态 看个人情况。")
	return partyDiceResult(state, strings.Join(lines, "\n"), dirty)
}

func partyDiceStatusResult(state *partyState, dice *partyDice, id uint64, name string, dirty bool, prefix string) Result {
	used := partyDiceUsed(dice, id)
	remaining := partyDiceDailyAttempts - used
	if remaining < 0 {
		remaining = 0
	}
	lines := []string{
		fmt.Sprintf("%s【碰运气·%s】%s 今日剩余 %d/%d 次机会。", prefix, dice.Day, name, remaining, partyDiceDailyAttempts),
	}
	if idx := partyDiceFindRun(dice, id); idx >= 0 {
		run := dice.Active[idx]
		if run.Rolls >= partyDiceMaxRolls {
			lines = append(lines, fmt.Sprintf("当前本轮 %d 分（已掷 %d/%d）。", run.Pending, run.Rolls, partyDiceMaxRolls))
			lines = append(lines, "下一步：发送 #碰运气 收手 锁定。")
		} else {
			lines = append(lines, fmt.Sprintf("当前本轮 %d 分（已掷 %d/%d）。", run.Pending, run.Rolls, partyDiceMaxRolls))
			lines = append(lines, "下一步：发送 #碰运气 再掷，或 #碰运气 收手 锁定。")
		}
	} else {
		lines = append(lines, "当前没有进行中的挑战。")
		if remaining > 0 {
			lines = append(lines, "下一步：发送 #碰运气 开始 掷骰。")
		} else {
			lines = append(lines, "下一步：#碰运气 榜 看今日群榜，明日刷新次数。")
		}
	}
	if rank := partyDiceBoardRank(dice, id); rank > 0 {
		entry := dice.Board[rank-1]
		lines = append(lines, fmt.Sprintf("今日个人最高 %d 分，群榜第%d名。", entry.Score, rank))
	}
	return partyDiceResult(state, strings.Join(lines, "\n"), dirty)
}

func partyDiceAbandon(state *partyState, dice *partyDice, id uint64, dirty bool, prefix string) Result {
	idx := partyDiceFindRun(dice, id)
	if idx < 0 {
		text := "今日没有可放弃的本轮挑战。\n下一步：发送 #碰运气 开始 掷骰。"
		return partyDiceResult(state, prefixedParty(prefix, "【碰运气】")+text, dirty)
	}
	dice.Active = append(dice.Active[:idx], dice.Active[idx+1:]...)
	text := fmt.Sprintf("%s【碰运气】已放弃本轮，不记入群榜。\n%s", prefix, partyDiceAttemptNext(dice, id))
	return Result{Text: text, State: state}
}

func partyDiceHelpResult(state *partyState, dice *partyDice, id uint64, dirty bool, prefix string) Result {
	text := prefix + partyDiceHelpText
	if idx := partyDiceFindRun(dice, id); idx >= 0 {
		run := dice.Active[idx]
		text += fmt.Sprintf("\n当前本轮 %d 分（%d/%d掷）。", run.Pending, run.Rolls, partyDiceMaxRolls)
	}
	return partyDiceResult(state, text, dirty)
}

func partyDiceResult(state *partyState, text string, dirty bool) Result {
	if dirty {
		return Result{Text: text, State: state}
	}
	return Result{Text: text}
}

func prefixedParty(prefix, body string) string {
	if prefix == "" {
		return body
	}
	return prefix + body
}

func partyDiceFindRun(dice *partyDice, id uint64) int {
	for i := range dice.Active {
		if dice.Active[i].User == id {
			return i
		}
	}
	return -1
}

func partyDiceUsed(dice *partyDice, id uint64) int {
	for _, play := range dice.Plays {
		if play.User == id {
			return play.Used
		}
	}
	return 0
}

func partyDiceMarkUsed(dice *partyDice, id uint64) {
	for i := range dice.Plays {
		if dice.Plays[i].User == id {
			dice.Plays[i].Used++
			return
		}
	}
	if len(dice.Plays) >= partyDicePlaysLimit {
		dice.Plays = append(dice.Plays[:0], dice.Plays[1:]...)
	}
	dice.Plays = append(dice.Plays, partyDicePlay{User: id, Used: 1})
}

func partyDiceNextSeq(dice *partyDice) int {
	dice.Seq++
	return dice.Seq
}

func partyDiceAddRun(dice *partyDice, run partyDiceRun) {
	if len(dice.Active) >= partyDiceActiveLimit {
		oldest := 0
		for i := 1; i < len(dice.Active); i++ {
			if dice.Active[i].Order < dice.Active[oldest].Order {
				oldest = i
			}
		}
		dice.Active = append(dice.Active[:oldest], dice.Active[oldest+1:]...)
	}
	dice.Active = append(dice.Active, run)
}

func partyDiceRollOne(in Input, dice *partyDice, run *partyDiceRun) (int, int, bool) {
	seq := partyDiceNextSeq(dice)
	user := strconv.FormatUint(run.User, 10)
	seqText := strconv.Itoa(seq)
	r := partyMix(seed("party-dice-roll", in.Bot, in.Chat, in.Key, user, dice.Day, seqText))
	a := int(r%6) + 1
	b := int((r>>32)%6) + 1
	run.Rolls++
	if a == b {
		run.Pending = 0
		return a, b, true
	}
	run.Pending += a + b
	return a, b, false
}

func partyMix(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func partyDiceBankAndNext(dice *partyDice, run *partyDiceRun) string {
	order := partyDiceNextSeq(dice)
	rank, best, improved := partyDiceBank(dice, run.User, run.Name, run.Pending, order)
	rankText := "今日群榜未进前10"
	switch {
	case improved && rank > 0:
		rankText = fmt.Sprintf("新纪录 %d 分，今日群榜第%d名", best, rank)
	case improved:
		rankText = fmt.Sprintf("本局 %d 分，今日群榜未进前10", best)
	case rank > 0:
		rankText = fmt.Sprintf("今日最高 %d 分，当前群榜第%d名", best, rank)
	default:
		rankText = fmt.Sprintf("本局 %d 分，今日最高 %d 分，未进前10", run.Pending, best)
	}
	return fmt.Sprintf("%s。\n%s", rankText, partyDiceAttemptNext(dice, run.User))
}

func partyDiceBank(dice *partyDice, id uint64, name string, score int, order int) (int, int, bool) {
	updated := false
	improved := false
	best := score
	for i := range dice.Board {
		if dice.Board[i].User != id {
			continue
		}
		if score > dice.Board[i].Score {
			dice.Board[i].Name = name
			dice.Board[i].Score = score
			dice.Board[i].Order = order
			improved = true
		} else {
			best = dice.Board[i].Score
		}
		updated = true
		break
	}
	if !updated {
		dice.Board = append(dice.Board, partyDiceRank{
			User:  id,
			Name:  name,
			Score: score,
			Order: order,
		})
		improved = true
	}
	sort.Slice(dice.Board, func(i, j int) bool {
		if dice.Board[i].Score != dice.Board[j].Score {
			return dice.Board[i].Score > dice.Board[j].Score
		}
		if dice.Board[i].Order != dice.Board[j].Order {
			return dice.Board[i].Order < dice.Board[j].Order
		}
		return dice.Board[i].User < dice.Board[j].User
	})
	if len(dice.Board) > partyDiceBoardLimit {
		dice.Board = dice.Board[:partyDiceBoardLimit]
	}
	return partyDiceBoardRank(dice, id), best, improved
}

func partyDiceBoardRank(dice *partyDice, id uint64) int {
	for i, entry := range dice.Board {
		if entry.User == id {
			return i + 1
		}
	}
	return 0
}

func partyDiceAttemptNext(dice *partyDice, id uint64) string {
	remaining := partyDiceDailyAttempts - partyDiceUsed(dice, id)
	if remaining > 0 {
		return fmt.Sprintf("今日还剩 %d 次机会，发送 #碰运气 开始 再冲榜。", remaining)
	}
	return "今日3次机会已用完，明日刷新；发送 #碰运气 榜 看今日群榜。"
}
