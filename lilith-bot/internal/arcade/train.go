package arcade

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type trainRun struct {
	Seed    uint64
	Stop    int
	Fuel    int
	Cargo   int
	Safe    int
	Last    int
	Tickets []int
}

type trainOption struct {
	Name string
	Cost int
	Gain int
	Bank int
	Note string
}

type trainTicket struct {
	Name   string
	Effect string
}

const (
	trainStateVersion = 1
	trainStations     = 7
	trainFuelMax      = 9
	trainFuelStart    = 6
	trainGoal         = 12
	trainIdleLimit    = 2 * time.Hour
	trainConfirmLimit = 60 * time.Second
	trainMaxValue     = 1000000
	trainMaxPeople    = 16
	trainMaxTextBytes = 1580
)

const (
	trainBadgeFirstClear uint16 = 1 << iota
	trainBadgeSafeFive
	trainBadgeGoal
	trainBadgeAll = trainBadgeFirstClear | trainBadgeSafeFive | trainBadgeGoal
)

const (
	trainStoryOut uint16 = 1 << iota
	trainStoryLeave
	trainStoryArrive
	trainStoryGoal
	trainStoryFirst
	trainStorySafe
	trainStoryGoalStory
	trainStoryDaily
)

type trainProfile struct {
	Runs        int    `json:"n,omitempty"`
	Finished    int    `json:"f,omitempty"`
	Clears      int    `json:"c,omitempty"`
	Best        int    `json:"b,omitempty"`
	DailyDay    string `json:"dd,omitempty"`
	DailyBest   int    `json:"db,omitempty"`
	DailyDone   int    `json:"dn,omitempty"`
	Badges      uint16 `json:"bd,omitempty"`
	Stories     uint16 `json:"st,omitempty"`
	SeenTickets uint16 `json:"tk,omitempty"`
}

type trainActive struct {
	Seed         uint64   `json:"s"`
	Daily        bool     `json:"m,omitempty"`
	Day          string   `json:"k,omitempty"`
	Stop         int      `json:"p"`
	Fuel         int      `json:"f"`
	Cargo        int      `json:"c"`
	Safe         int      `json:"b"`
	Last         int      `json:"l,omitempty"`
	Tickets      []int    `json:"t,omitempty"`
	Stage        int      `json:"g,omitempty"`
	Lead         uint64   `json:"o"`
	Participants []uint64 `json:"u,omitempty"`
	LastAt       int64    `json:"a"`
	LeaveBy      uint64   `json:"r,omitempty"`
	LeaveAt      int64    `json:"e,omitempty"`
}

type trainState struct {
	Version int          `json:"v"`
	Profile trainProfile `json:"p"`
	Active  *trainActive `json:"x,omitempty"`
}

type trainEnd int

const (
	trainEndOut trainEnd = iota
	trainEndLeave
	trainEndArrive
)

func trainInBounds(v, lo, hi int) bool {
	return v >= lo && v <= hi
}

func trainValidDay(day string) bool {
	if len(day) != 10 {
		return false
	}
	_, err := time.Parse("2006-01-02", day)
	return err == nil
}

func trainDayOf(now time.Time) string {
	return now.In(arcadeShanghai()).Format("2006-01-02")
}

func trainDecode(raw json.RawMessage) (trainState, bool) {
	st := trainState{Version: trainStateVersion}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return st, false
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return trainState{Version: trainStateVersion}, true
	}
	return st, trainSanitize(&st)
}

func trainSanitize(st *trainState) bool {
	if st == nil {
		return false
	}
	changed := false
	if st.Version != trainStateVersion {
		st.Version = trainStateVersion
		changed = true
	}
	p := &st.Profile
	values := []*int{&p.Runs, &p.Finished, &p.Clears, &p.Best, &p.DailyBest, &p.DailyDone}
	for _, v := range values {
		if *v < 0 {
			*v = 0
			changed = true
		}
		if *v > trainMaxValue {
			*v = trainMaxValue
			changed = true
		}
	}
	if p.DailyDay != "" && !trainValidDay(p.DailyDay) {
		p.DailyDay = ""
		changed = true
	}
	if p.DailyDay == "" && (p.DailyBest != 0 || p.DailyDone != 0) {
		p.DailyBest, p.DailyDone = 0, 0
		changed = true
	}
	if p.Badges&^trainBadgeAll != 0 {
		p.Badges &= trainBadgeAll
		changed = true
	}
	if p.Stories&^uint16(0xff) != 0 {
		p.Stories &= 0xff
		changed = true
	}
	if p.SeenTickets&^uint16(0x0fff) != 0 {
		p.SeenTickets &= 0x0fff
		changed = true
	}
	if st.Active != nil {
		ok, activeChanged := trainSanitizeActive(st.Active)
		if !ok {
			st.Active = nil
			changed = true
		} else if activeChanged {
			changed = true
		}
		if ok {
			for _, id := range st.Active.Tickets {
				bit := uint16(1) << uint(id)
				if st.Profile.SeenTickets&bit == 0 {
					st.Profile.SeenTickets |= bit
					changed = true
				}
			}
		}
	}
	return changed
}

func trainSanitizeActive(a *trainActive) (bool, bool) {
	if a == nil || !trainInBounds(a.Stop, 0, trainStations-1) ||
		!trainInBounds(a.Fuel, 1, trainFuelMax) ||
		!trainInBounds(a.Cargo, 0, trainMaxValue) ||
		!trainInBounds(a.Safe, 0, trainMaxValue) ||
		!trainInBounds(a.Last, 0, trainMaxValue) ||
		a.LastAt <= 0 {
		return false, false
	}
	changed := false
	if a.Stage != 0 && a.Stage != 1 {
		a.Stage = 0
		changed = true
	}
	if a.Stage == 1 && a.Stop != 2 && a.Stop != 4 && a.Stop != 6 {
		a.Stage = 0
		changed = true
	}
	if a.Stage == 1 && a.Stop == 6 && a.Fuel < 2 {
		a.Stage = 0
		changed = true
	}
	if a.Daily {
		if !trainValidDay(a.Day) {
			a.Day = ""
			a.Daily = false
			changed = true
		}
	} else if a.Day != "" {
		a.Day = ""
		changed = true
	}
	cleanTickets := make([]int, 0, len(a.Tickets))
	for _, id := range a.Tickets {
		if id < 0 || id >= 12 {
			changed = true
			continue
		}
		dup := false
		for _, old := range cleanTickets {
			if old == id {
				dup = true
				break
			}
		}
		if dup {
			changed = true
			continue
		}
		cleanTickets = append(cleanTickets, id)
	}
	sort.Ints(cleanTickets)
	if len(cleanTickets) != len(a.Tickets) {
		changed = true
	}
	for i := range cleanTickets {
		if i < len(a.Tickets) && cleanTickets[i] != a.Tickets[i] {
			changed = true
			break
		}
	}
	a.Tickets = cleanTickets
	cleanPeople := make([]uint64, 0, len(a.Participants))
	for _, id := range a.Participants {
		dup := false
		for _, old := range cleanPeople {
			if old == id {
				dup = true
				break
			}
		}
		if dup {
			changed = true
			continue
		}
		if len(cleanPeople) >= trainMaxPeople {
			changed = true
			continue
		}
		cleanPeople = append(cleanPeople, id)
	}
	if len(cleanPeople) != len(a.Participants) {
		changed = true
	}
	a.Participants = cleanPeople
	if a.LeaveBy == 0 {
		if a.LeaveAt != 0 {
			a.LeaveAt = 0
			changed = true
		}
	} else {
		valid := a.LeaveAt > 0 && len(a.Participants) >= 2 &&
			(a.LeaveBy == a.Lead || trainInPeople(a.LeaveBy, a.Participants))
		if !valid {
			a.LeaveBy, a.LeaveAt = 0, 0
			changed = true
		}
	}
	return true, changed
}

func trainInPeople(id uint64, people []uint64) bool {
	for _, candidate := range people {
		if candidate == id {
			return true
		}
	}
	return false
}

func trainAddPerson(a *trainActive, id uint64) {
	if trainInPeople(id, a.Participants) || len(a.Participants) >= trainMaxPeople {
		return
	}
	a.Participants = append(a.Participants, id)
}

func trainHasTicket(a *trainActive, id int) bool {
	for _, ticket := range a.Tickets {
		if ticket == id {
			return true
		}
	}
	return false
}

func trainAddTicket(a *trainActive, id int) {
	if id < 0 || id >= 12 || trainHasTicket(a, id) {
		return
	}
	a.Tickets = append(a.Tickets, id)
	sort.Ints(a.Tickets)
}

func trainRunOf(a *trainActive) trainRun {
	return trainRun{
		Seed:    a.Seed,
		Stop:    a.Stop,
		Fuel:    a.Fuel,
		Cargo:   a.Cargo,
		Safe:    a.Safe,
		Last:    a.Last,
		Tickets: append([]int(nil), a.Tickets...),
	}
}

func trainActiveExpired(a *trainActive, now time.Time) bool {
	if a == nil || a.LastAt <= 0 {
		return true
	}
	last := time.Unix(0, a.LastAt)
	return now.Before(last) || now.Sub(last) >= trainIdleLimit
}

func trainPendingExpired(a *trainActive, now time.Time) bool {
	if a == nil || a.LeaveBy == 0 || a.LeaveAt <= 0 {
		return false
	}
	at := time.Unix(0, a.LeaveAt)
	return now.Before(at) || now.Sub(at) > trainConfirmLimit
}

func trainPrepare(st *trainState, now time.Time) bool {
	if st.Active == nil {
		return false
	}
	if trainActiveExpired(st.Active, now) {
		st.Active = nil
		return true
	}
	if trainPendingExpired(st.Active, now) {
		st.Active.LeaveBy, st.Active.LeaveAt = 0, 0
		return true
	}
	return false
}

func trainDailyReset(p *trainProfile, day string) bool {
	if p.DailyDay == day {
		return false
	}
	p.DailyDay, p.DailyBest, p.DailyDone = day, 0, 0
	return true
}

func trainTicketAt(id int) (trainTicket, bool) {
	if id < 0 || id >= len(trainCatalog) {
		return trainTicket{}, false
	}
	return trainCatalog[id], true
}

func trainClip(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes]) + "…"
}

func trainBoundText(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= trainMaxTextBytes {
		return s
	}
	const suffix = "\n下一步：发送 #末班车 状态 查看当前进展。"
	limit := trainMaxTextBytes - len(suffix)
	for len(s) > limit {
		_, size := utf8.DecodeLastRuneInString(s)
		if size == 0 {
			break
		}
		s = s[:len(s)-size]
	}
	return strings.TrimRight(s, "\n") + suffix
}

func trainFuelAfter(r trainRun, opt trainOption) (int, bool) {
	raw := r.Fuel - opt.Cost
	if raw <= 0 {
		return 0, true
	}
	if raw > trainFuelMax {
		raw = trainFuelMax
	}
	return raw, false
}

func trainOptionLine(index int, r trainRun, opt trainOption) string {
	name := strings.TrimSpace(opt.Name)
	if name == "" {
		name = "未名路线"
	}
	afterFuel, danger := trainFuelAfter(r, opt)
	cost := "耗油" + strconv.Itoa(opt.Cost)
	if opt.Cost == 0 {
		cost = "不耗油"
	} else if opt.Cost < 0 {
		cost = "补油" + strconv.Itoa(-opt.Cost)
	}
	if danger {
		line := fmt.Sprintf("%d. %s｜%s 灯油%d→%d｜【危险·灯灭】只保留保管%d，行李%d不结算",
			index, name, cost, r.Fuel, afterFuel, r.Safe, r.Cargo)
		if note := strings.TrimSpace(opt.Note); note != "" {
			line += "｜" + note
		}
		return line
	}
	gain := opt.Gain
	if gain < 0 {
		gain = 0
	}
	bankLimit := opt.Bank
	if bankLimit < 0 {
		bankLimit = 0
	}
	afterCargo := r.Cargo + gain
	banked := afterCargo
	if banked > bankLimit {
		banked = bankLimit
	}
	if banked < 0 {
		banked = 0
	}
	remain := afterCargo - banked
	line := fmt.Sprintf("%d. %s｜%s 灯油%d→%d｜行李+%d 保管+%d（上限%d，余%d）",
		index, name, cost, r.Fuel, afterFuel, gain, banked, bankLimit, remain)
	if note := strings.TrimSpace(opt.Note); note != "" {
		line += "｜" + note
	}
	return line
}

func trainTicketList(a *trainActive) string {
	if len(a.Tickets) == 0 {
		return "暂无"
	}
	items := make([]string, 0, len(a.Tickets))
	for _, id := range a.Tickets {
		card, ok := trainTicketAt(id)
		if !ok {
			continue
		}
		items = append(items, trainClip(card.Name, 12)+"("+strconv.Itoa(id)+")")
	}
	if len(items) == 0 {
		return "暂无"
	}
	return strings.Join(items, "、")
}

func trainTicketLine(index, id int) string {
	card, ok := trainTicketAt(id)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%d. 「%s」：%s", index, strings.TrimSpace(card.Name), strings.TrimSpace(card.Effect))
}

func trainMultiHint(a *trainActive) string {
	if len(a.Participants) < 2 {
		return ""
	}
	return "多人局：下车发 #末班车 下车，再由同行在60秒内发 #末班车 确认；继续选择会撤销。"
}

func trainPendingHint(a *trainActive) string {
	if a.LeaveBy == 0 {
		return ""
	}
	return "【待确认下车】请同行在60秒内发 #末班车 确认；继续选路或选票会撤销。"
}

func trainRenderActive(a *trainActive, title string, quiet bool) string {
	if a == nil {
		return ""
	}
	r := trainRunOf(a)
	var b strings.Builder
	b.WriteString("【末班车·")
	b.WriteString(title)
	b.WriteString("】\n")
	if a.Stage == 1 {
		fmt.Fprintf(&b, "第%d/7站后 · 当前阶段：选票\n", a.Stop)
	} else if a.Stop == 6 && a.Fuel < 2 {
		b.WriteString("第7/7站 · 灯油不足2，无法进站\n")
	} else if a.Stop == 6 {
		b.WriteString("第7/7站 · 当前阶段：选路\n")
	} else {
		fmt.Fprintf(&b, "第%d/7站 · 当前阶段：选路\n", a.Stop+1)
	}
	fmt.Fprintf(&b, "灯油%d/%d｜行李%d｜保管%d｜上站新增%d｜达标线%d件\n",
		a.Fuel, trainFuelMax, a.Cargo, a.Safe, a.Last, trainGoal)
	fmt.Fprintf(&b, "本局票：%s\n", trainTicketList(a))
	if a.Stage == 1 {
		choices := trainDraft(r)
		for i, id := range choices {
			if line := trainTicketLine(i+1, id); line != "" {
				b.WriteString(line)
				b.WriteByte('\n')
			}
		}
		b.WriteString("下一步：发 #末班车 1/2/3 选票，如 #末班车 1。")
	} else if a.Stop == 6 && a.Fuel < 2 {
		b.WriteString("下一步：发 #末班车 下车 提前结算，保留行李+保管。")
	} else {
		choices := trainRoutes(r)
		for i, opt := range choices {
			b.WriteString(trainOptionLine(i+1, r, opt))
			b.WriteByte('\n')
		}
		if a.Stop == 6 {
			b.WriteString("终点门槛：至少2灯油，已满足。\n")
		}
		b.WriteString("下一步：发 #末班车 1/2/3 选路，如 #末班车 2。")
	}
	if hint := trainPendingHint(a); hint != "" {
		b.WriteByte('\n')
		b.WriteString(hint)
	} else if !quiet {
		if hint := trainMultiHint(a); hint != "" {
			b.WriteByte('\n')
			b.WriteString(hint)
		}
	}
	return trainBoundText(b.String())
}

func trainPhaseHint(a *trainActive) string {
	if a == nil {
		return "当前没有进站车次。下一步：发送 #末班车 发车，或 #末班车 每日。"
	}
	if a.Stage == 1 {
		return fmt.Sprintf("当前：第%d/7站后 · 当前阶段：选票。下一步：发 #末班车 1/2/3，如 #末班车 1。", a.Stop)
	}
	if a.Stop == 6 && a.Fuel < 2 {
		return "当前：第7/7站 · 灯油不足2，无法进站。下一步：发 #末班车 下车 提前结算。"
	}
	return fmt.Sprintf("当前：第%d/7站 · 当前阶段：选路。下一步：发 #末班车 1/2/3，如 #末班车 2。", a.Stop+1)
}

func trainBadgeName(bit uint16) string {
	switch bit {
	case trainBadgeFirstClear:
		return "初灯"
	case trainBadgeSafeFive:
		return "守箱"
	case trainBadgeGoal:
		return "满载"
	default:
		return ""
	}
}

func trainBadgeNames(mask uint16) string {
	items := make([]string, 0, 3)
	for _, bit := range []uint16{trainBadgeFirstClear, trainBadgeSafeFive, trainBadgeGoal} {
		if mask&bit != 0 {
			items = append(items, trainBadgeName(bit))
		}
	}
	if len(items) == 0 {
		return "暂无"
	}
	return strings.Join(items, "、")
}

func trainStoryTitle(id int) string {
	switch id {
	case 0:
		return "灯灭岔口"
	case 1:
		return "晨雾下车"
	case 2:
		return "七站钟声"
	case 3:
		return "满厢越线"
	case 4:
		return "初灯站台"
	case 5:
		return "守箱客栈"
	case 6:
		return "满厢终点"
	case 7:
		return "每日早班"
	default:
		return ""
	}
}

func trainStoryText(id int) string {
	switch id {
	case 0:
		return "灯芯熄在岔口，保管箱仍亮着微光。"
	case 1:
		return "你在晨雾前收好行李，把余程留给下一班。"
	case 2:
		return "第七站钟声响起，车灯稳稳照进站台。"
	case 3:
		return "行李越过挑战线，乘务为你系上满厢章。"
	case 4:
		return "首通点亮站牌，起始票1在灯下展开。"
	case 5:
		return "五件保管品落柜，起始票2随钥匙解锁。"
	case 6:
		return "满载抵达终点，稀有章映亮整节车厢。"
	case 7:
		return "同图早班再次启程，空白起点记下新成绩。"
	default:
		return ""
	}
}

func trainUnlockStory(st *trainState, id int) (uint16, bool) {
	if id < 0 || id > 7 {
		return 0, false
	}
	bit := uint16(1) << uint(id)
	if st.Profile.Stories&bit != 0 {
		return 0, false
	}
	st.Profile.Stories |= bit
	return bit, true
}

func trainStartTicket(choice int) (int, bool) {
	switch choice {
	case 1:
		return 0, true
	case 2:
		return 1, true
	default:
		return 0, false
	}
}

func trainStartUnlocked(p *trainProfile, choice int) bool {
	switch choice {
	case 1:
		return p.Badges&trainBadgeFirstClear != 0
	case 2:
		return p.Badges&trainBadgeSafeFive != 0
	default:
		return true
	}
}

func trainStartLabel(choice int) string {
	id, ok := trainStartTicket(choice)
	if !ok {
		return ""
	}
	card, ok := trainTicketAt(id)
	if !ok {
		return ""
	}
	return trainClip(card.Name, 12)
}

func trainSettle(st *trainState, a *trainActive, end trainEnd, now time.Time) string {
	p := &st.Profile
	kept := a.Safe
	unbanked := a.Cargo
	if end == trainEndLeave || end == trainEndArrive {
		kept = a.Safe + a.Cargo
		unbanked = 0
	}
	if kept > trainMaxValue {
		kept = trainMaxValue
	}
	if p.Finished < trainMaxValue {
		p.Finished++
	}
	if kept > p.Best {
		p.Best = kept
	}

	var newBadges, newStories uint16
	oldBadges := p.Badges
	oldStories := p.Stories
	switch end {
	case trainEndOut:
		if bit, ok := trainUnlockStory(st, 0); ok {
			newStories |= bit
		}
	case trainEndLeave:
		if bit, ok := trainUnlockStory(st, 1); ok {
			newStories |= bit
		}
	case trainEndArrive:
		if p.Clears < trainMaxValue {
			p.Clears++
		}
		if bit, ok := trainUnlockStory(st, 2); ok {
			newStories |= bit
		}
		if p.Clears == 1 {
			p.Badges |= trainBadgeFirstClear
			if bit, ok := trainUnlockStory(st, 4); ok {
				newStories |= bit
			}
		}
		if kept >= trainGoal {
			p.Badges |= trainBadgeGoal
			if bit, ok := trainUnlockStory(st, 3); ok {
				newStories |= bit
			}
			if bit, ok := trainUnlockStory(st, 6); ok {
				newStories |= bit
			}
		}
	}
	if a.Safe >= 5 {
		p.Badges |= trainBadgeSafeFive
		if bit, ok := trainUnlockStory(st, 5); ok {
			newStories |= bit
		}
	}
	if a.Daily {
		day := a.Day
		if !trainValidDay(day) {
			day = trainDayOf(now)
		}
		trainDailyReset(p, day)
		if p.DailyDone < trainMaxValue {
			p.DailyDone++
		}
		if kept > p.DailyBest {
			p.DailyBest = kept
		}
		if bit, ok := trainUnlockStory(st, 7); ok {
			newStories |= bit
		}
	}
	newBadges = p.Badges &^ oldBadges
	newStories &^= oldStories

	var b strings.Builder
	switch end {
	case trainEndOut:
		fmt.Fprintf(&b, "【末班车·灯灭】第%d/7站 · 未抵达\n", a.Stop+1)
		fmt.Fprintf(&b, "灯油耗尽，本次只保留保管%d件；未保管%d件散失。\n", a.Safe, unbanked)
		fmt.Fprintf(&b, "达标线%d件（未抵达不记达标与平安通关）。\n", trainGoal)
	case trainEndLeave:
		fmt.Fprintf(&b, "【末班车·中途下车】已过%d/7站\n", a.Stop)
		fmt.Fprintf(&b, "本次保留行李%d+保管%d=%d件；未抵达第7站，不记平安通关与达标章。\n", a.Cargo, a.Safe, kept)
		fmt.Fprintf(&b, "达标线%d件（抵达第7站并达到才获稀有章）。\n", trainGoal)
	case trainEndArrive:
		fmt.Fprintf(&b, "【末班车·平安到达】第7/7站\n")
		hit := "未达标"
		if kept >= trainGoal {
			hit = "达标"
		}
		fmt.Fprintf(&b, "本次保留行李%d+保管%d=%d件（达标线%d件，%s）。\n", a.Cargo, a.Safe, kept, trainGoal, hit)
	}
	fmt.Fprintf(&b, "历史最佳%d件｜平安通关%d次｜结算%d次\n", p.Best, p.Clears, p.Finished)
	if newBadges != 0 {
		fmt.Fprintf(&b, "新勋章：%s\n", trainBadgeNames(newBadges))
	}
	if newBadges&trainBadgeFirstClear != 0 {
		fmt.Fprintf(&b, "解锁：起始票1「%s」\n", trainClip(trainStartLabel(1), 12))
	}
	if newBadges&trainBadgeSafeFive != 0 {
		fmt.Fprintf(&b, "解锁：起始票2「%s」\n", trainClip(trainStartLabel(2), 12))
	}
	for id := 0; id < 8; id++ {
		if newStories&(uint16(1)<<uint(id)) != 0 {
			fmt.Fprintf(&b, "新故事「%s」：%s\n", trainStoryTitle(id), trainStoryText(id))
		}
	}
	if a.Daily {
		fmt.Fprintf(&b, "今日最佳%d件（已结算%d次，可重跑）。\n", p.DailyBest, p.DailyDone)
		b.WriteString("下一步：发送 #末班车 每日 重跑，或 #末班车 图鉴 查看记录。")
	} else {
		b.WriteString("下一步：发送 #末班车 发车 再开一局，或 #末班车 图鉴 查看记录。")
	}
	return trainBoundText(b.String())
}

func trainStatusNoActive(st *trainState) string {
	p := st.Profile
	var b strings.Builder
	b.WriteString("【末班车·状态】当前没有进行中的车次\n")
	fmt.Fprintf(&b, "历史最佳%d件｜平安通关%d次｜勋章%d/3｜已见票%d/12\n",
		p.Best, p.Clears, trainBadgeNamesCount(p.Badges), trainSeenCount(p.SeenTickets))
	b.WriteString("下一步：发送 #末班车 发车 开新局，或 #末班车 每日 挑战今日同图；#末班车 帮助 查看玩法。")
	return trainBoundText(b.String())
}

func trainBadgeNamesCount(mask uint16) int {
	count := 0
	for _, bit := range []uint16{trainBadgeFirstClear, trainBadgeSafeFive, trainBadgeGoal} {
		if mask&bit != 0 {
			count++
		}
	}
	return count
}

func trainSeenCount(mask uint16) int {
	count := 0
	for id := 0; id < 12; id++ {
		if mask&(uint16(1)<<uint(id)) != 0 {
			count++
		}
	}
	return count
}

func trainHelpText() string {
	return trainBoundText("【末班车】7站一局：第1-6站选路，第2/4/6站后选票。每项显示耗油/补油、行李收益、实际保管与余量；【危险·灯灭】表示灯油归零，只保留保管。第7站需至少2灯油；不足时发 #末班车 下车 提前结算（保留行李+保管）。抵达第7站算平安到达；行李+保管达到达标线12得满载章。\n" +
		"指令：\n" +
		"#末班车 发车 [1/2]：新种子；不带为空白起点，1/2起始票由勋章解锁\n" +
		"#末班车 每日：全体同图，可重跑并记今日最佳\n" +
		"#末班车 1 / 2 / 3：按当前阶段选路或选票\n" +
		"#末班车 下车：至少过1站；多人由同行在60秒内发 #末班车 确认，继续选择会撤销\n" +
		"#末班车 状态 / #末班车 票夹 / #末班车 图鉴 / #末班车 帮助\n" +
		"例：选路发 #末班车 2；选票发 #末班车 1；下车发 #末班车 下车；确认发 #末班车 确认。")
}

func trainTicketBagText(st *trainState) string {
	var b strings.Builder
	fmt.Fprintf(&b, "【末班车·票夹】已获票效 %d/12\n", trainSeenCount(st.Profile.SeenTickets))
	if st.Profile.SeenTickets == 0 {
		b.WriteString("票夹还是空的。\n下一步：发送 #末班车 发车 开始一局。")
		return trainBoundText(b.String())
	}
	for id := 0; id < 12; id++ {
		if st.Profile.SeenTickets&(uint16(1)<<uint(id)) == 0 {
			continue
		}
		card, ok := trainTicketAt(id)
		if !ok {
			continue
		}
		mark := ""
		if st.Active != nil && trainHasTicket(st.Active, id) {
			mark = "（本局）"
		}
		fmt.Fprintf(&b, "%d. 「%s」%s：%s\n", id, trainClip(card.Name, 20), mark, trainClip(card.Effect, 64))
	}
	if st.Active != nil {
		b.WriteString("下一步：发送 #末班车 状态 回到当前阶段。")
	} else {
		b.WriteString("下一步：发送 #末班车 发车 带着新理解再开一局。")
	}
	return trainBoundText(b.String())
}

func trainCodexText(st *trainState, now time.Time) string {
	p := st.Profile
	var b strings.Builder
	b.WriteString("【末班车·图鉴】\n")
	fmt.Fprintf(&b, "历史最佳%d件｜平安通关%d次｜结算%d次｜已见票%d/12\n", p.Best, p.Clears, p.Finished, trainSeenCount(p.SeenTickets))
	day := trainDayOf(now)
	if p.DailyDay == day && p.DailyDone > 0 {
		fmt.Fprintf(&b, "今日每日最佳%d件（%d次）\n", p.DailyBest, p.DailyDone)
	} else {
		b.WriteString("今日每日最佳：暂无结算\n")
	}
	b.WriteString("勋章：")
	for _, item := range []struct {
		bit  uint16
		need string
	}{
		{trainBadgeFirstClear, "首次抵达第7站"},
		{trainBadgeSafeFive, "单次结算保管≥5"},
		{trainBadgeGoal, "抵达第7站且保留≥12"},
	} {
		if p.Badges&item.bit != 0 {
			fmt.Fprintf(&b, "%s✓（%s） ", trainBadgeName(item.bit), item.need)
		} else {
			fmt.Fprintf(&b, "%s未（%s） ", trainBadgeName(item.bit), item.need)
		}
	}
	b.WriteByte('\n')
	for choice := 1; choice <= 2; choice++ {
		state := "未解锁"
		if trainStartUnlocked(&p, choice) {
			state = "已解锁"
		}
		fmt.Fprintf(&b, "起始票%d「%s」：%s\n", choice, trainClip(trainStartLabel(choice), 12), state)
	}
	for id := 0; id < 8; id++ {
		bit := uint16(1) << uint(id)
		if p.Stories&bit != 0 {
			fmt.Fprintf(&b, "✓「%s」：%s\n", trainStoryTitle(id), trainStoryText(id))
		} else {
			fmt.Fprintf(&b, "·「%s」未解锁\n", trainStoryTitle(id))
		}
	}
	b.WriteString("下一步：发送 #末班车 发车 或 #末班车 每日 继续解锁。")
	return trainBoundText(b.String())
}

func trainReply(text string, st *trainState, changed bool) Result {
	res := Result{Text: trainBoundText(text)}
	if changed && st != nil {
		res.State = *st
	}
	return res
}

func trainDenyActive(st *trainState, action string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "【末班车·不可覆盖】已有活跃车次，本次%s未执行。\n", action)
	b.WriteString(trainPhaseHint(st.Active))
	b.WriteString("\n先完成或发送 #末班车 下车 结算；无动作满2小时会清理后可重开。")
	return trainBoundText(b.String())
}

func trainStartMain(st *trainState, in Input, now time.Time, fields []string) (string, bool) {
	if st.Active != nil {
		return trainDenyActive(st, "发车"), false
	}
	choice := 0
	if len(fields) > 2 {
		return "【末班车·发车】格式错误，本次未发车。\n下一步：发送 #末班车 发车 [1或2]，空白为默认起点。", false
	}
	if len(fields) == 2 {
		switch strings.TrimSpace(fields[1]) {
		case "0", "空白":
			choice = 0
		case "1", "2":
			choice = int(fields[1][0] - '0')
		default:
			return "【末班车·发车】起始票只能填1或2，空白为默认起点。\n下一步：发送 #末班车 发车 或 #末班车 发车 1。", false
		}
	}
	if choice != 0 && !trainStartUnlocked(&st.Profile, choice) {
		need := "初灯（首次抵达第7站）"
		if choice == 2 {
			need = "守箱（单次结算保管≥5）"
		}
		return fmt.Sprintf("【末班车·起始票未解锁】起始票%d「%s」需勋章「%s」。本次未发车。\n下一步：先发 #末班车 发车 用空白起点，或发 #末班车 图鉴 查看解锁。",
			choice, trainClip(trainStartLabel(choice), 12), need), false
	}
	runNo := st.Profile.Runs
	if st.Profile.Runs < trainMaxValue {
		st.Profile.Runs++
	}
	runSeed := seed("train-run", strconv.FormatInt(now.UnixNano(), 10),
		strconv.Itoa(runNo), in.User, in.Bot, in.Chat)
	a := &trainActive{
		Seed:   runSeed,
		Fuel:   trainFuelStart,
		Lead:   seed("train", in.User),
		LastAt: now.UnixNano(),
	}
	if choice != 0 {
		id, _ := trainStartTicket(choice)
		trainAddTicket(a, id)
		st.Profile.SeenTickets |= uint16(1) << uint(id)
	}
	st.Active = a
	return trainRenderActive(a, "发车", false), true
}

func trainStartDaily(st *trainState, in Input, now time.Time, fields []string) (string, bool) {
	if st.Active != nil {
		return trainDenyActive(st, "每日发车"), false
	}
	if len(fields) != 1 {
		return "【末班车·每日】不需要附加参数，本次未发车。\n下一步：发送 #末班车 每日 开始今日同图。", false
	}
	day := trainDayOf(now)
	trainDailyReset(&st.Profile, day)
	if st.Profile.Runs < trainMaxValue {
		st.Profile.Runs++
	}
	a := &trainActive{
		Seed:   seed("train-daily", day),
		Daily:  true,
		Day:    day,
		Fuel:   trainFuelStart,
		Lead:   seed("train", in.User),
		LastAt: now.UnixNano(),
	}
	st.Active = a
	text := trainRenderActive(a, "每日 "+day, false)
	if first := strings.IndexByte(text, '\n'); first >= 0 && st.Profile.DailyDone > 0 {
		info := fmt.Sprintf("今日最佳%d件（已结算%d次）\n", st.Profile.DailyBest, st.Profile.DailyDone)
		text = trainBoundText(text[:first+1] + info + text[first+1:])
	}
	return text, true
}

func trainChoose(st *trainState, in Input, now time.Time, choice int) (string, bool) {
	a := st.Active
	if a == nil {
		return fmt.Sprintf("【末班车】当前没有进行中的车次，编号%d未使用。\n下一步：发送 #末班车 发车 开新局，或 #末班车 每日 挑战今日同图。", choice), false
	}
	actor := seed("train", in.User)
	if a.Stage == 1 {
		draft := trainDraft(trainRunOf(a))
		id := draft[choice-1]
		if _, ok := trainTicketAt(id); !ok || trainHasTicket(a, id) {
			return trainBoundText("【末班车·选票】该票当前不可选，本次未变更。\n" + trainPhaseHint(a)), false
		}
		trainAddTicket(a, id)
		st.Profile.SeenTickets |= uint16(1) << uint(id)
		a.Stage = 0
	} else {
		if a.Stop == 6 && a.Fuel < 2 {
			return trainBoundText("【末班车·终点限油】进入第7站至少需要2灯油，当前" +
				strconv.Itoa(a.Fuel) + "，本次未执行。\n下一步：发 #末班车 下车 提前结算，保留行李+保管。"), false
		}
		options := trainRoutes(trainRunOf(a))
		opt := options[choice-1]
		rawFuel := a.Fuel - opt.Cost
		survived := rawFuel > 0
		a.Fuel = rawFuel
		if a.Fuel > trainFuelMax {
			a.Fuel = trainFuelMax
		}
		if a.Fuel < 0 {
			a.Fuel = 0
		}
		a.LeaveBy, a.LeaveAt = 0, 0
		a.LastAt = now.UnixNano()
		trainAddPerson(a, actor)
		if !survived {
			text := trainSettle(st, a, trainEndOut, now)
			st.Active = nil
			return text, true
		}
		gain := opt.Gain
		if gain < 0 {
			gain = 0
		}
		a.Cargo += gain
		if a.Cargo > trainMaxValue {
			a.Cargo = trainMaxValue
		}
		a.Last = gain
		bankLimit := opt.Bank
		if bankLimit < 0 {
			bankLimit = 0
		}
		banked := a.Cargo
		if banked > bankLimit {
			banked = bankLimit
		}
		if banked < 0 {
			banked = 0
		}
		a.Safe += banked
		if a.Safe > trainMaxValue {
			a.Safe = trainMaxValue
		}
		a.Cargo -= banked
		a.Stop++
		if a.Stop >= trainStations {
			text := trainSettle(st, a, trainEndArrive, now)
			st.Active = nil
			return text, true
		}
		if a.Stop == 2 || a.Stop == 4 || (a.Stop == 6 && a.Fuel >= 2) {
			a.Stage = 1
		} else {
			a.Stage = 0
		}
	}
	a.LastAt = now.UnixNano()
	a.LeaveBy, a.LeaveAt = 0, 0
	trainAddPerson(a, actor)
	title := "选路完成"
	if a.Stage == 1 {
		title = "进站选票"
	}
	return trainRenderActive(a, title, false), true
}

func trainLeave(st *trainState, in Input, now time.Time) (string, bool) {
	a := st.Active
	if a == nil {
		return "【末班车】当前没有可结算的车次。\n下一步：发送 #末班车 发车 开新局，或 #末班车 每日 挑战今日同图。", false
	}
	if a.Stop < 1 {
		return trainBoundText("【末班车·下车】至少通过1站后才能结算，本次未执行。\n" + trainPhaseHint(a)), false
	}
	actor := seed("train", in.User)
	if actor != a.Lead && !trainInPeople(actor, a.Participants) {
		return trainLeaveStranger(a)
	}
	if len(a.Participants) >= 2 {
		if a.LeaveBy != 0 {
			return trainBoundText("【末班车·下车】已有待确认申请，本次未重复发起。\n" + trainPendingHint(a) + "\n" + trainPhaseHint(a)), false
		}
		a.LeaveBy = actor
		a.LeaveAt = now.UnixNano()
		a.LastAt = now.UnixNano()
		return trainRenderActive(a, "等待下车确认", false), true
	}
	if actor != a.Lead {
		return trainBoundText("【末班车·下车】单人局由发车者结算；已有其他乘客选过路，需两人以上后才可联签。\n" + trainPhaseHint(a)), false
	}
	text := trainSettle(st, a, trainEndLeave, now)
	st.Active = nil
	return text, true
}

func trainLeaveStranger(a *trainActive) (string, bool) {
	return trainBoundText("【末班车·下车】只有本局发车者或实际参与者可以申请下车，陌生人不能结束他人的车次。\n" + trainPhaseHint(a)), false
}

func trainConfirm(st *trainState, in Input, now time.Time, pendingExpired bool) (string, bool) {
	a := st.Active
	if a == nil {
		return "【末班车·确认】当前没有可确认的下车申请。\n下一步：发送 #末班车 状态 查看车次。", false
	}
	if pendingExpired {
		return trainBoundText("【末班车·确认超时】60秒确认期已过，下车申请自动撤销，车次继续。\n" + trainPhaseHint(a)), true
	}
	if a.LeaveBy == 0 {
		return trainBoundText("【末班车·确认】当前没有待确认的下车申请。\n" + trainPhaseHint(a)), false
	}
	actor := seed("train", in.User)
	if actor == a.LeaveBy {
		return trainBoundText("【末班车·确认】需另一位实际选过编号的同行确认，本人不能确认自己的下车申请。\n" + trainPendingHint(a)), false
	}
	if !trainInPeople(actor, a.Participants) {
		return trainBoundText("【末班车·确认】只有实际选过1/2/3的同行可以确认，本次未结算。\n" + trainPendingHint(a)), false
	}
	text := trainSettle(st, a, trainEndLeave, now)
	st.Active = nil
	return text, true
}

func trainBadArgs(st *trainState, detail string) string {
	var b strings.Builder
	b.WriteString("【末班车·指令无效】")
	b.WriteString(detail)
	b.WriteByte('\n')
	b.WriteString(trainPhaseHint(st.Active))
	b.WriteString("\n不确定时发送 #末班车 帮助 查看示例。")
	return trainBoundText(b.String())
}

func train(in Input) Result {
	now := arcadeNow(in.Now)
	st, changed := trainDecode(in.State)
	expiredActive := st.Active != nil && trainActiveExpired(st.Active, now)
	expiredPending := st.Active != nil && !expiredActive && trainPendingExpired(st.Active, now)
	if trainPrepare(&st, now) {
		changed = true
	}
	if strings.TrimSpace(in.Command) != "末班车" {
		return trainReply(trainHelpText(), &st, changed)
	}
	if len(in.Args) > arcadeMaxArgsBytes {
		return trainReply(trainBadArgs(&st, "参数过长，本次未执行。"), &st, changed)
	}
	fields := strings.Fields(strings.TrimSpace(in.Args))
	if len(fields) == 0 {
		if st.Active != nil {
			return trainReply(trainRenderActive(st.Active, "状态", false), &st, changed)
		}
		return trainReply(trainStatusNoActive(&st), &st, changed)
	}
	word := fields[0]
	switch word {
	case "状态", "status":
		if len(fields) != 1 {
			return trainReply(trainBadArgs(&st, "状态指令不带参数。"), &st, changed)
		}
		if st.Active != nil {
			return trainReply(trainRenderActive(st.Active, "状态", false), &st, changed)
		}
		return trainReply(trainStatusNoActive(&st), &st, changed)
	case "帮助", "help", "玩法", "说明":
		if len(fields) != 1 {
			return trainReply(trainBadArgs(&st, "帮助指令不带参数。"), &st, changed)
		}
		return trainReply(trainHelpText(), &st, changed)
	case "票夹", "票", "tickets":
		if len(fields) != 1 {
			return trainReply(trainBadArgs(&st, "票夹指令不带参数。"), &st, changed)
		}
		return trainReply(trainTicketBagText(&st), &st, changed)
	case "图鉴", "图册", "记录", "codex":
		if len(fields) != 1 {
			return trainReply(trainBadArgs(&st, "图鉴指令不带参数。"), &st, changed)
		}
		return trainReply(trainCodexText(&st, now), &st, changed)
	case "发车":
		text, didChange := trainStartMain(&st, in, now, fields)
		if didChange {
			changed = true
		}
		return trainReply(text, &st, changed)
	case "每日":
		text, didChange := trainStartDaily(&st, in, now, fields)
		if didChange {
			changed = true
		}
		return trainReply(text, &st, changed)
	case "下车":
		if len(fields) != 1 {
			return trainReply(trainBadArgs(&st, "下车指令不带参数。"), &st, changed)
		}
		text, didChange := trainLeave(&st, in, now)
		return trainReply(text, &st, changed || didChange)
	case "确认":
		if len(fields) != 1 {
			return trainReply(trainBadArgs(&st, "确认指令不带参数。"), &st, changed)
		}
		text, didChange := trainConfirm(&st, in, now, expiredPending)
		return trainReply(text, &st, changed || didChange)
	case "1", "2", "3":
		if len(fields) != 1 {
			return trainReply(trainBadArgs(&st, "选择指令只发送一个编号。"), &st, changed)
		}
		choice := int(word[0] - '0')
		text, didChange := trainChoose(&st, in, now, choice)
		return trainReply(text, &st, changed || didChange)
	default:
		return trainReply(trainBadArgs(&st, "无法识别该指令，本次未执行。"), &st, changed)
	}
}

func trainBrief(raw json.RawMessage, now time.Time) string {
	st, _ := trainDecode(raw)
	now = now.In(arcadeShanghai())
	if st.Active != nil && trainActiveExpired(st.Active, now) {
		st.Active = nil
	}
	if st.Active != nil {
		a := st.Active
		if a.LeaveBy != 0 && !trainPendingExpired(a, now) {
			if a.Stage == 1 {
				return fmt.Sprintf("末班车第%d/7站后待确认下车，保管%d件。", a.Stop, a.Safe)
			}
			return fmt.Sprintf("末班车第%d/7站待确认下车，保管%d件。", a.Stop+1, a.Safe)
		}
		if a.Stage == 1 {
			return fmt.Sprintf("末班车第%d/7站后·选票，保管%d/达标%d。", a.Stop, a.Safe, trainGoal)
		}
		return fmt.Sprintf("末班车第%d/7站·选路，保管%d/达标%d。", a.Stop+1, a.Safe, trainGoal)
	}
	p := st.Profile
	if p.DailyDay == trainDayOf(now) && p.DailyDone > 0 {
		return fmt.Sprintf("末班车今日最佳%d件，勋章%d/3。", p.DailyBest, trainBadgeNamesCount(p.Badges))
	}
	if p.Finished > 0 || p.Best > 0 || p.Clears > 0 || p.Badges != 0 {
		return fmt.Sprintf("末班车最佳%d件，通关%d次，勋章%d/3。", p.Best, p.Clears, trainBadgeNamesCount(p.Badges))
	}
	return ""
}
