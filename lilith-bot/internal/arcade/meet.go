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
	meetVersion       = 1
	meetOpen          = "open"
	meetConfirmed     = "confirmed"
	meetMaxSlots      = 6
	meetMaxPeople     = 20
	meetMaxStateBytes = 96 << 10
	meetLoadNone      = 0
	meetLoadOK        = 1
	meetLoadBad       = 2
	meetLoadExpired   = 3
)

type meetSlot struct {
	Start int64 `json:"s"`
	End   int64 `json:"e"`
}

type meetPerson struct {
	ID      uint64 `json:"i"`
	Name    string `json:"n"`
	Choices []int  `json:"c"`
}

type meetState struct {
	Version     int          `json:"v"`
	Activity    string       `json:"a"`
	Status      string       `json:"u"`
	Owner       uint64       `json:"o"`
	Slots       []meetSlot   `json:"l,omitempty"`
	People      []meetPerson `json:"p,omitempty"`
	ChosenStart int64        `json:"c,omitempty"`
	ChosenEnd   int64        `json:"d,omitempty"`
}

func meetEmpty() meetState {
	return meetState{Version: meetVersion}
}

func meetCanonicalActivity(raw string) (string, bool) {
	switch strings.TrimSpace(raw) {
	case "桌游", "桌游局":
		return "桌游", true
	case "约饭", "吃饭", "聚餐", "饭局":
		return "约饭", true
	case "开黑", "线上开黑", "游戏", "打游戏":
		return "开黑", true
	case "散步", "遛弯", "走走":
		return "散步", true
	case "读书", "共读", "阅读", "看书":
		return "读书", true
	default:
		return "", false
	}
}

func meetDayHours(activity string) [4]int {
	switch activity {
	case "约饭":
		return [4]int{12, 0, 18, 30}
	case "开黑":
		return [4]int{19, 30, 21, 30}
	case "散步":
		return [4]int{9, 0, 17, 30}
	case "读书":
		return [4]int{14, 30, 20, 0}
	default:
		return [4]int{14, 0, 19, 30}
	}
}

func meetNewSlots(activity string, now time.Time) []meetSlot {
	hours := meetDayHours(activity)
	y, m, d := now.Date()
	loc := arcadeShanghai()
	slots := make([]meetSlot, 0, meetMaxSlots)
	for day := 1; day <= 3; day++ {
		first := time.Date(y, m, d+day, hours[0], hours[1], 0, 0, loc)
		second := time.Date(y, m, d+day, hours[2], hours[3], 0, 0, loc)
		slots = append(slots,
			meetSlot{Start: first.Unix(), End: first.Add(2 * time.Hour).Unix()},
			meetSlot{Start: second.Unix(), End: second.Add(2 * time.Hour).Unix()},
		)
	}
	return slots
}

func meetWeekday(t time.Time) string {
	switch t.Weekday() {
	case time.Monday:
		return "周一"
	case time.Tuesday:
		return "周二"
	case time.Wednesday:
		return "周三"
	case time.Thursday:
		return "周四"
	case time.Friday:
		return "周五"
	case time.Saturday:
		return "周六"
	default:
		return "周日"
	}
}

func meetWhen(start, end int64) string {
	loc := arcadeShanghai()
	a := time.Unix(start, 0).In(loc)
	b := time.Unix(end, 0).In(loc)
	return fmt.Sprintf("%02d-%02d %s %02d:%02d-%02d:%02d",
		int(a.Month()), a.Day(), meetWeekday(a),
		a.Hour(), a.Minute(), b.Hour(), b.Minute())
}

func meetValidAlias(name string) bool {
	r := []rune(name)
	if len(r) != 5 {
		return false
	}
	left, mid, last := string(r[:2]), string(r[2:4]), string(r[4:])
	okLeft, okMid, okLast := false, false, false
	for _, x := range arcadeAliasPrefix {
		okLeft = okLeft || x == left
	}
	for _, x := range arcadeAliasScene {
		okMid = okMid || x == mid
	}
	for _, x := range arcadeAliasRole {
		okLast = okLast || x == last
	}
	return okLeft && okMid && okLast
}

func meetDecode(raw json.RawMessage) (meetState, int) {
	empty := meetEmpty()
	if len(raw) == 0 {
		return empty, meetLoadNone
	}
	if len(raw) > meetMaxStateBytes {
		return empty, meetLoadBad
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return empty, meetLoadNone
	}
	var st meetState
	if err := json.Unmarshal(trimmed, &st); err != nil || st.Version != meetVersion {
		return empty, meetLoadBad
	}
	if st.Activity == "" && st.Status == "" && st.Owner == 0 &&
		len(st.Slots) == 0 && len(st.People) == 0 && st.ChosenStart == 0 && st.ChosenEnd == 0 {
		return empty, meetLoadNone
	}
	activity, ok := meetCanonicalActivity(st.Activity)
	if !ok || activity != st.Activity || st.Owner == 0 {
		return empty, meetLoadBad
	}
	if st.Status != meetOpen && st.Status != meetConfirmed {
		return empty, meetLoadBad
	}
	if len(st.Slots) < 1 || len(st.Slots) > meetMaxSlots {
		return empty, meetLoadBad
	}
	for i, s := range st.Slots {
		if s.Start <= 0 || s.End <= s.Start || s.End-s.Start > int64(6*time.Hour) {
			return empty, meetLoadBad
		}
		if i > 0 && s.Start <= st.Slots[i-1].Start {
			return empty, meetLoadBad
		}
	}
	if len(st.People) > meetMaxPeople {
		return empty, meetLoadBad
	}
	seen := make(map[uint64]bool, len(st.People))
	for _, p := range st.People {
		if p.ID == 0 || seen[p.ID] || !meetValidAlias(p.Name) ||
			len(p.Choices) == 0 || len(p.Choices) > len(st.Slots) {
			return empty, meetLoadBad
		}
		prev := 0
		for _, c := range p.Choices {
			if c <= prev || c > len(st.Slots) {
				return empty, meetLoadBad
			}
			prev = c
		}
		seen[p.ID] = true
	}
	if st.Status == meetConfirmed {
		matched := false
		for _, s := range st.Slots {
			if s.Start == st.ChosenStart && s.End == st.ChosenEnd {
				matched = true
				break
			}
		}
		if !matched {
			return empty, meetLoadBad
		}
	} else if st.ChosenStart != 0 || st.ChosenEnd != 0 {
		return empty, meetLoadBad
	}
	return st, meetLoadOK
}

func meetPrune(st meetState, now time.Time) (meetState, bool, bool) {
	nowUnix := now.Unix()
	if st.Status == meetConfirmed {
		if nowUnix >= st.ChosenEnd {
			return meetEmpty(), true, false
		}
		return st, false, true
	}
	remap := make([]int, len(st.Slots))
	slots := make([]meetSlot, 0, len(st.Slots))
	changed := false
	for i, slot := range st.Slots {
		if slot.Start > nowUnix {
			slots = append(slots, slot)
			remap[i] = len(slots)
		} else {
			changed = true
		}
	}
	if len(slots) == 0 {
		return meetEmpty(), true, false
	}
	if !changed {
		return st, false, true
	}
	people := make([]meetPerson, 0, len(st.People))
	for _, person := range st.People {
		choices := make([]int, 0, len(person.Choices))
		for _, choice := range person.Choices {
			if mapped := remap[choice-1]; mapped > 0 {
				choices = append(choices, mapped)
			}
		}
		if len(choices) > 0 {
			person.Choices = choices
			people = append(people, person)
		}
	}
	st.Slots = slots
	st.People = people
	return st, true, true
}

func meetParseChoices(parts []string, slotCount int) ([]int, bool) {
	if len(parts) < 2 || len(parts) > meetMaxSlots+1 {
		return nil, false
	}
	text := strings.Join(parts[1:], " ")
	fields := strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || r == ',' || r == '，' ||
			r == '、' || r == '/' || r == '／'
	})
	if len(fields) == 0 || len(fields) > meetMaxSlots {
		return nil, false
	}
	seen := make(map[int]bool, len(fields))
	choices := make([]int, 0, len(fields))
	for _, field := range fields {
		for _, r := range field {
			if r < '0' || r > '9' {
				return nil, false
			}
		}
		n, err := strconv.Atoi(field)
		if err != nil || n < 1 || n > slotCount {
			return nil, false
		}
		if !seen[n] {
			seen[n] = true
			choices = append(choices, n)
		}
	}
	sort.Ints(choices)
	return choices, true
}

func meetParseIndex(raw string, slotCount int) (int, bool) {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "[")
	raw = strings.TrimSuffix(raw, "]")
	if raw == "" {
		return 0, false
	}
	for _, r := range raw {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > slotCount {
		return 0, false
	}
	return n, true
}

func meetJoinNumbers(nums []int) string {
	parts := make([]string, len(nums))
	for i, n := range nums {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, "、")
}

func meetSlotCounts(st meetState) []int {
	counts := make([]int, len(st.Slots))
	for _, person := range st.People {
		for _, choice := range person.Choices {
			if choice >= 1 && choice <= len(counts) {
				counts[choice-1]++
			}
		}
	}
	return counts
}

func meetRecommend(st meetState) (int, int) {
	counts := meetSlotCounts(st)
	bestIndex, bestCount := 0, 0
	for i, count := range counts {
		if count > bestCount {
			bestIndex, bestCount = i+1, count
		}
	}
	return bestIndex, bestCount
}

func meetUsageText() string {
	return "用法：\n" +
		"#凑局 发起 桌游｜约饭｜开黑｜散步｜读书\n" +
		"#凑局 选 1 3 4（整组替换你的时段）\n" +
		"#凑局 统计\n" +
		"#凑局 敲定 [编号]（发起人）\n" +
		"#凑局 退出\n" +
		"#凑局 取消（发起人）\n" +
		"下一步：发送 #凑局 发起 桌游 开始。"
}

func meetCreatedText(st meetState) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s局已发起。\n", st.Activity)
	for i, slot := range st.Slots {
		fmt.Fprintf(&b, "%d. %s\n", i+1, meetWhen(slot.Start, slot.End))
	}
	b.WriteString("下一步：发送 #凑局 选 1 3 选择空闲时段，发起人可发送 #凑局 敲定 编号。")
	return b.String()
}

func meetStatsText(st meetState) string {
	counts := meetSlotCounts(st)
	var b strings.Builder
	status := "进行中"
	if st.Status == meetConfirmed {
		status = "已敲定"
	}
	fmt.Fprintf(&b, "%s局%s\n", st.Activity, status)
	for i, slot := range st.Slots {
		fmt.Fprintf(&b, "%d. %s（%d人）\n", i+1, meetWhen(slot.Start, slot.End), counts[i])
	}
	if len(st.People) == 0 {
		b.WriteString("参与：暂无\n")
	} else {
		b.WriteString("参与：")
		for i, person := range st.People {
			if i > 0 {
				b.WriteString("、")
			}
			fmt.Fprintf(&b, "%s[%s]", person.Name, meetJoinNumbers(person.Choices))
		}
		b.WriteString("\n")
	}
	if st.Status == meetConfirmed {
		b.WriteString("下一步：按约定时间见；发起人可发送 #凑局 取消 结束。")
	} else if len(st.People) == 0 {
		b.WriteString("下一步：发送 #凑局 选 1 3 选择你的空闲时段。")
	} else {
		best, votes := meetRecommend(st)
		fmt.Fprintf(&b, "推荐：%d号（%d人交集）\n", best, votes)
		b.WriteString("下一步：发送 #凑局 选 修改；发起人发送 #凑局 敲定 或 #凑局 敲定 编号。")
	}
	return b.String()
}

func meetNoState(mode int) Result {
	switch mode {
	case meetLoadBad:
		return Result{
			Text:  "原记录异常，已重置。\n下一步：发送 #凑局 发起 桌游 重新开始。",
			State: meetEmpty(),
		}
	case meetLoadExpired:
		return Result{
			Text:  "原凑局已过期并回收。\n下一步：发送 #凑局 发起 桌游 重新开始。",
			State: meetEmpty(),
		}
	default:
		return Result{Text: "当前没有进行中的凑局。\n下一步：发送 #凑局 发起 桌游 开一局。"}
	}
}

func meetReply(text string, st meetState, save bool) Result {
	res := Result{Text: text}
	if save {
		res.State = st
	}
	return res
}

func meet(in Input) Result {
	now := arcadeNow(in.Now)
	st, mode := meetDecode(in.State)
	changed := false
	if mode == meetLoadOK {
		var active bool
		st, changed, active = meetPrune(st, now)
		if !active {
			mode = meetLoadExpired
			st = meetEmpty()
		}
	}
	parts := strings.Fields(in.Args)
	sub := ""
	if len(parts) > 0 {
		sub = parts[0]
	}
	uid := seed("meet", in.User)

	switch sub {
	case "", "帮助", "说明", "怎么玩":
		if mode == meetLoadBad || mode == meetLoadExpired {
			return meetNoState(mode)
		}
		return meetReply(meetUsageText(), st, changed)

	case "发起":
		if len(parts) != 2 {
			if mode == meetLoadBad || mode == meetLoadExpired {
				return meetNoState(mode)
			}
			return meetReply("用法：#凑局 发起 桌游｜约饭｜开黑｜散步｜读书\n下一步：发送 #凑局 发起 桌游 开始。", st, changed)
		}
		activity, ok := meetCanonicalActivity(parts[1])
		if !ok {
			if mode == meetLoadBad || mode == meetLoadExpired {
				return meetNoState(mode)
			}
			return meetReply("该活动不在内置词库。\n用法：#凑局 发起 桌游｜约饭｜开黑｜散步｜读书\n下一步：发送 #凑局 发起 桌游 开始。", st, changed)
		}
		if mode == meetLoadOK {
			label := "进行中"
			if st.Status == meetConfirmed {
				label = "已敲定"
			}
			text := fmt.Sprintf("本群已有%s局%s。\n下一步：发送 #凑局 统计 查看，或由发起人发送 #凑局 取消 后重开。", st.Activity, label)
			return meetReply(text, st, changed)
		}
		st = meetState{
			Version:  meetVersion,
			Activity: activity,
			Status:   meetOpen,
			Owner:    uid,
			Slots:    meetNewSlots(activity, now),
		}
		return Result{Text: meetCreatedText(st), State: st}

	case "选":
		if mode != meetLoadOK {
			return meetNoState(mode)
		}
		if st.Status != meetOpen {
			return meetReply("本局已敲定，不能改选。\n下一步：发送 #凑局 统计 查看，或由发起人发送 #凑局 取消 后重开。", st, changed)
		}
		choices, ok := meetParseChoices(parts, len(st.Slots))
		if !ok {
			return meetReply("编号无效，未改动你的选择。\n下一步：发送 #凑局 统计 查看可选编号。", st, changed)
		}
		index := -1
		for i := range st.People {
			if st.People[i].ID == uid {
				index = i
				break
			}
		}
		if index < 0 && len(st.People) >= meetMaxPeople {
			text := fmt.Sprintf("人数已达上限（%d人），本次未记录。\n下一步：发送 #凑局 统计 查看当前进展。", meetMaxPeople)
			return meetReply(text, st, changed)
		}
		person := meetPerson{ID: uid, Name: alias(in.User), Choices: choices}
		verb := "已记录"
		if index >= 0 {
			st.People[index] = person
			verb = "已更新"
		} else {
			st.People = append(st.People, person)
		}
		text := fmt.Sprintf("%s你的空闲时段：%s，代号：%s。\n下一步：发送 #凑局 统计 查看交集，或继续 #凑局 选 修改。", verb, meetJoinNumbers(choices), person.Name)
		return Result{Text: text, State: st}

	case "统计":
		if mode != meetLoadOK {
			return meetNoState(mode)
		}
		return meetReply(meetStatsText(st), st, changed)

	case "退出":
		if mode != meetLoadOK {
			return meetNoState(mode)
		}
		if st.Status != meetOpen {
			return meetReply("本局已敲定，不能退出。\n下一步：发送 #凑局 统计 查看，或由发起人发送 #凑局 取消 结束。", st, changed)
		}
		index := -1
		for i := range st.People {
			if st.People[i].ID == uid {
				index = i
				break
			}
		}
		if index < 0 {
			return meetReply("你还没有选择时段。\n下一步：发送 #凑局 选 1 3 选择空闲，或等待发起人敲定。", st, changed)
		}
		st.People = append(st.People[:index], st.People[index+1:]...)
		return Result{Text: "已退出本局选时段。\n下一步：需要时发送 #凑局 选 重新加入。", State: st}

	case "敲定":
		if mode != meetLoadOK {
			return meetNoState(mode)
		}
		if uid != st.Owner {
			return meetReply("只有发起人可以敲定本局。\n下一步：发送 #凑局 统计 查看进展，等待发起人决定。", st, changed)
		}
		if st.Status == meetConfirmed {
			text := fmt.Sprintf("本局已敲定：%s。\n下一步：发送 #凑局 统计 查看，发起人可发送 #凑局 取消 结束。",
				meetWhen(st.ChosenStart, st.ChosenEnd))
			return meetReply(text, st, changed)
		}
		index := 0
		if len(parts) > 2 {
			return meetReply("编号无效，未改动本局。\n下一步：发送 #凑局 统计 查看可选编号。", st, changed)
		}
		if len(parts) == 2 {
			n, ok := meetParseIndex(parts[1], len(st.Slots))
			if !ok {
				return meetReply("编号无效，未改动本局。\n下一步：发送 #凑局 统计 查看可选编号。", st, changed)
			}
			index = n
		} else {
			if len(st.People) == 0 {
				return meetReply("还没有人选择时段，无法自动推荐。\n下一步：发送 #凑局 选 1 3，或由发起人发送 #凑局 敲定 编号。", st, changed)
			}
			index, _ = meetRecommend(st)
		}
		slot := st.Slots[index-1]
		st.Status = meetConfirmed
		st.ChosenStart = slot.Start
		st.ChosenEnd = slot.End
		text := fmt.Sprintf("%s局已敲定：%s。\n下一步：发送 #凑局 统计 查看，开场前发起人可发送 #凑局 取消 结束。",
			st.Activity, meetWhen(slot.Start, slot.End))
		return Result{Text: text, State: st}

	case "取消":
		if mode != meetLoadOK {
			return meetNoState(mode)
		}
		if uid != st.Owner {
			return meetReply("只有发起人可以取消本局。\n下一步：发送 #凑局 统计 查看进展，等待发起人决定。", st, changed)
		}
		return Result{
			Text:  "已取消本局凑局。\n下一步：发送 #凑局 发起 桌游 可重新开始。",
			State: meetEmpty(),
		}

	default:
		if mode == meetLoadBad || mode == meetLoadExpired {
			return meetNoState(mode)
		}
		return meetReply("未识别指令。\n"+meetUsageText(), st, changed)
	}
}

func meetBrief(raw json.RawMessage, now time.Time) string {
	now = arcadeNow(now)
	st, mode := meetDecode(raw)
	if mode != meetLoadOK {
		return ""
	}
	st, _, active := meetPrune(st, now)
	if !active {
		return ""
	}
	if st.Status == meetConfirmed {
		t := time.Unix(st.ChosenStart, 0).In(arcadeShanghai())
		when := fmt.Sprintf("%02d-%02d %02d:%02d", int(t.Month()), t.Day(), t.Hour(), t.Minute())
		if len(st.People) > 0 {
			return fmt.Sprintf("%s局已敲定 %s，%d人已选", st.Activity, when, len(st.People))
		}
		return fmt.Sprintf("%s局已敲定 %s", st.Activity, when)
	}
	if len(st.People) > 0 {
		return fmt.Sprintf("%s局筹备中，%d人已选，%d个时段", st.Activity, len(st.People), len(st.Slots))
	}
	return fmt.Sprintf("%s局筹备中，等待大家选时段", st.Activity)
}
