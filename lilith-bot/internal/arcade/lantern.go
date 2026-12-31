package arcade

import (
	"encoding/json"
	"strconv"
	"strings"
)

const (
	lanternCommand   = "灯阵"
	lanternSize      = 5
	lanternVersion   = 1
	lanternMaxBatch  = 16
	lanternMaxRounds = 1000000
	lanternBoardMask = (1 << (lanternSize * lanternSize)) - 1
	lanternRules     = "【灯阵】5×5 灯盘，按一个坐标会翻转自身与上下左右四盏灯，越界忽略。目标：全灭，多人共享同一盘接力。\n指令：#灯阵 11 或 #灯阵 1,1；批量：#灯阵 11 23 34；#灯阵 提示；全灭后 #灯阵 再来。"
	lanternBadMove   = "这个坐标看不清。\n下一步：发送 #灯阵 11 或 #灯阵 1,1；批量用空格隔开，最多16步。"
)

type lanternPoint struct {
	R, C int
}

type lanternState struct {
	V int    `json:"v"`
	B uint32 `json:"b"`
	R int    `json:"r"`
	M int    `json:"m"`
}

func lantern(in Input) Result {
	args := strings.TrimSpace(in.Args)
	if args == "规则" || args == "帮助" {
		return Result{Text: lanternRules}
	}
	st, ok := lanternLoad(in.State)
	if !ok {
		st = lanternFresh(in.Bot, in.Chat, 1)
	}
	if args == "" {
		return Result{Text: lanternStatus(st, in.User), State: st}
	}
	switch args {
	case "提示":
		if st.B == 0 {
			return Result{Text: lanternSolvedText(st, in.User), State: st}
		}
		solution, solved := lanternSolve(st.B)
		if !solved || len(solution) == 0 {
			st = lanternFresh(in.Bot, in.Chat, 1)
			solution, _ = lanternSolve(st.B)
		}
		point := solution[0]
		code := lanternCode(point)
		text := "提示：先按 " + lanternName(point) + "。\n" + lanternBoard(st.B) +
			"\n下一步：发送 #灯阵 " + code + "。"
		return Result{Text: text, State: st}
	case "再来", "重开", "新局":
		if ok && st.B != 0 {
			return Result{Text: "本局还没全灭，先继续破阵。\n下一步：发送 #灯阵 坐标，或 #灯阵 提示。"}
		}
		round := 1
		if ok {
			round = st.R + 1
			if round > lanternMaxRounds {
				round = 1
			}
		}
		st = lanternFresh(in.Bot, in.Chat, round)
		text := alias(in.User) + " 开启新盘。\n" + lanternBoard(st.B) +
			"\n下一步：发送 #灯阵 坐标（如 11 或 1,1）。"
		return Result{Text: text, State: st}
	}
	if st.B == 0 {
		return Result{Text: lanternSolvedText(st, in.User), State: st}
	}
	moves, valid := lanternParseMoves(args)
	if !valid {
		return Result{Text: lanternBadMove}
	}
	for _, point := range moves {
		st.B = lanternToggle(st.B, point)
		st.M++
	}
	if st.B == 0 {
		return Result{Text: lanternSolvedText(st, in.User), State: st}
	}
	text := alias(in.User) + " 按下 " + strconv.Itoa(len(moves)) + " 步，本局共 " +
		strconv.Itoa(st.M) + " 步。\n" + lanternBoard(st.B) +
		"\n下一步：继续发送坐标，或 #灯阵 提示。"
	return Result{Text: text, State: st}
}

func lanternLoad(raw json.RawMessage) (lanternState, bool) {
	if len(raw) == 0 || len(raw) > 2048 {
		return lanternState{}, false
	}
	var st lanternState
	if err := json.Unmarshal(raw, &st); err != nil {
		return lanternState{}, false
	}
	if st.V != lanternVersion || st.R < 1 || st.R > lanternMaxRounds ||
		st.M < 0 || st.M > lanternMaxRounds || st.B&^uint32(lanternBoardMask) != 0 {
		return lanternState{}, false
	}
	if st.B == 0 && st.M == 0 {
		return lanternState{}, false
	}
	if _, ok := lanternSolve(st.B); !ok {
		return lanternState{}, false
	}
	return st, true
}

func lanternFresh(bot, chat string, round int) lanternState {
	for salt := 0; salt < 32; salt++ {
		var board uint32
		for i := 0; i < 9; i++ {
			idx := int(seed("lantern-gen", bot, chat, strconv.Itoa(round),
				strconv.Itoa(salt), strconv.Itoa(i)) % 25)
			board = lanternToggle(board, lanternPoint{R: idx / lanternSize, C: idx % lanternSize})
		}
		if board != 0 {
			return lanternState{V: lanternVersion, B: board, R: round}
		}
	}
	return lanternState{
		V: lanternVersion, R: round,
		B: lanternToggle(0, lanternPoint{R: 0, C: 0}),
	}
}

func lanternToggle(board uint32, point lanternPoint) uint32 {
	for _, delta := range [...]lanternPoint{{0, 0}, {-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		r, c := point.R+delta.R, point.C+delta.C
		if r >= 0 && r < lanternSize && c >= 0 && c < lanternSize {
			board ^= 1 << uint(r*lanternSize+c)
		}
	}
	return board
}

// lanternSolve enumerates all 32 first-row press patterns, then chases each
// next row downward. It returns the shortest found solution for a board.
func lanternSolve(board uint32) ([]lanternPoint, bool) {
	var best []lanternPoint
	for first := 0; first < 1<<lanternSize; first++ {
		work := board
		presses := make([]lanternPoint, 0, 15)
		for c := 0; c < lanternSize; c++ {
			if first&(1<<uint(c)) != 0 {
				point := lanternPoint{R: 0, C: c}
				work = lanternToggle(work, point)
				presses = append(presses, point)
			}
		}
		for r := 1; r < lanternSize; r++ {
			for c := 0; c < lanternSize; c++ {
				if work&(1<<uint((r-1)*lanternSize+c)) != 0 {
					point := lanternPoint{R: r, C: c}
					work = lanternToggle(work, point)
					presses = append(presses, point)
				}
			}
		}
		if work == 0 && (best == nil || len(presses) < len(best)) {
			best = presses
		}
	}
	return best, best != nil
}

func lanternParseMoves(args string) ([]lanternPoint, bool) {
	fields := strings.Fields(args)
	if len(fields) == 0 || len(fields) > lanternMaxBatch {
		return nil, false
	}
	replacer := strings.NewReplacer("，", ",", "（", "", "）", "")
	out := make([]lanternPoint, 0, len(fields))
	for _, field := range fields {
		token := replacer.Replace(strings.TrimSpace(field))
		token = strings.TrimPrefix(token, "(")
		token = strings.TrimSuffix(token, ")")
		var row, col string
		if strings.Count(token, ",") == 1 {
			parts := strings.Split(token, ",")
			row, col = parts[0], parts[1]
		} else {
			runes := []rune(token)
			if len(runes) != 2 {
				return nil, false
			}
			row, col = string(runes[0]), string(runes[1])
		}
		if len(row) != 1 || len(col) != 1 || row[0] < '1' || row[0] > '5' ||
			col[0] < '1' || col[0] > '5' {
			return nil, false
		}
		out = append(out, lanternPoint{R: int(row[0] - '1'), C: int(col[0] - '1')})
	}
	return out, true
}

func lanternStatus(st lanternState, user string) string {
	if st.B == 0 {
		return lanternSolvedText(st, user)
	}
	return alias(user) + " 接力中，本局已操作 " + strconv.Itoa(st.M) + " 步。\n" +
		lanternBoard(st.B) + "\n下一步：发送 #灯阵 坐标（如 11 或 1,1），或 #灯阵 提示。"
}

func lanternSolvedText(st lanternState, user string) string {
	return alias(user) + " 最后落子，灯阵全灭！本局共 " + strconv.Itoa(st.M) + " 步。\n" +
		lanternBoard(st.B) + "\n下一步：发送 #灯阵 再来 开新局。"
}

func lanternBoard(board uint32) string {
	var b strings.Builder
	b.WriteString("  1 2 3 4 5\n")
	for r := 0; r < lanternSize; r++ {
		b.WriteString(strconv.Itoa(r + 1))
		b.WriteByte(' ')
		for c := 0; c < lanternSize; c++ {
			if board&(1<<uint(r*lanternSize+c)) != 0 {
				b.WriteString("●")
			} else {
				b.WriteString("·")
			}
			if c < lanternSize-1 {
				b.WriteByte(' ')
			}
		}
		if r < lanternSize-1 {
			b.WriteByte('\n')
		}
	}
	b.WriteString("\n●亮 ·灭")
	return b.String()
}

func lanternCode(p lanternPoint) string {
	return strconv.Itoa(p.R+1) + strconv.Itoa(p.C+1)
}

func lanternName(p lanternPoint) string {
	return strconv.Itoa(p.R+1) + "行" + strconv.Itoa(p.C+1) + "列"
}
