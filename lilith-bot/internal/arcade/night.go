package arcade

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	nightMinPlayers  = 2
	nightMaxPlayers  = 6
	nightActs        = 4
	nightActTimeout  = 10 * time.Minute
	nightIdleTimeout = 30 * time.Minute
	nightMaxScore    = nightActs * 2
)

const (
	nightPhaseLobby = "lobby"
	nightPhasePlay  = "play"
	nightPhaseDone  = "done"
)

type nightMember struct {
	User   string `json:"u"`
	Role   string `json:"r"`
	Joined int64  `json:"j"`
	Doll   string `json:"d,omitempty"`
	Vote   int    `json:"v,omitempty"`
	Auto   bool   `json:"a,omitempty"`
}

type nightActLog struct {
	Act     int    `json:"a"`
	Title   string `json:"t"`
	Favored int    `json:"f"`
	Good    int    `json:"g"`
	Bad     int    `json:"b"`
	Help    int    `json:"h,omitempty"`
	Risk    int    `json:"r,omitempty"`
	Points  int    `json:"p"`
	Auto    int    `json:"m,omitempty"`
	Detail  string `json:"d"`
}

type nightState struct {
	Phase     string        `json:"phase"`
	Host      string        `json:"host"`
	Seed      uint64        `json:"seed"`
	Act       int           `json:"act"`
	Score     int           `json:"score"`
	Members   []nightMember `json:"members"`
	History   []nightActLog `json:"history,omitempty"`
	Helpers   []string      `json:"helpers,omitempty"`
	StartAt   int64         `json:"start_at"`
	LastAt    int64         `json:"last_at"`
	Deadline  int64         `json:"deadline,omitempty"`
	EndedAt   int64         `json:"ended_at,omitempty"`
	FinalText string        `json:"final,omitempty"`
	Serial    uint64        `json:"serial,omitempty"`
	dollOn    bool
}

func nightLoad(raw json.RawMessage) *nightState {
	if len(raw) == 0 {
		return nil
	}
	var st nightState
	if json.Unmarshal(raw, &st) != nil {
		return nil
	}
	if st.Phase != nightPhaseLobby && st.Phase != nightPhasePlay &&
		st.Phase != nightPhaseDone {
		return nil
	}
	if st.Host == "" || len(st.Members) == 0 || len(st.Members) > nightMaxPlayers ||
		st.Act < 0 || st.Act >= nightActs ||
		st.Score < 0 || st.Score > nightMaxScore ||
		len(st.History) > nightActs {
		return nil
	}
	seen := make(map[string]struct{}, len(st.Members))
	hasHost := false
	for _, m := range st.Members {
		if m.User == "" || nightRole(m.Role) == "" {
			return nil
		}
		if _, duplicate := seen[m.User]; duplicate {
			return nil
		}
		seen[m.User] = struct{}{}
		if m.User == st.Host {
			hasHost = true
		}
	}
	if !hasHost {
		return nil
	}
	return &st
}

func nightReply(body string, st *nightState, next string) Result {
	if next == "" {
		next = "发送 #跑团 帮助 查看可用指令。"
	}
	suffix := "\n下一步：" + next
	if !utf8.ValidString(body) {
		body = strings.ToValidUTF8(body, "")
	}
	limit := arcadeMaxOutputBytes - len(suffix)
	if len(body) > limit {
		body = body[:limit]
		for len(body) > 0 && !utf8.ValidString(body) {
			body = body[:len(body)-1]
		}
	}
	res := Result{Text: strings.TrimSpace(body) + suffix}
	if st != nil {
		res.State = st
	}
	return res
}

func nightRole(raw string) string {
	switch strings.TrimSpace(raw) {
	case "灯师", "潜客", "信使":
		return strings.TrimSpace(raw)
	default:
		return ""
	}
}

func nightAt(now time.Time) int64 {
	return now.UTC().UnixNano()
}

func nightMemberIndex(st *nightState, user string) int {
	for i := range st.Members {
		if st.Members[i].User == user {
			return i
		}
	}
	return -1
}

func nightClearVotes(st *nightState) {
	for i := range st.Members {
		st.Members[i].Vote = 0
		st.Members[i].Auto = false
	}
}

func nightVoted(st *nightState) int {
	n := 0
	for i := range st.Members {
		if st.Members[i].Vote == 1 || st.Members[i].Vote == 2 {
			n++
		}
	}
	return n
}

func nightRoleCounts(st *nightState, option int) (light, diver, courier int) {
	for _, m := range st.Members {
		if m.Vote != option {
			continue
		}
		switch m.Role {
		case "灯师":
			light++
		case "潜客":
			diver++
		case "信使":
			courier++
		}
	}
	return
}

func nightCanReopen(st *nightState, now int64) bool {
	if st == nil {
		return true
	}
	if st.Phase == nightPhaseDone {
		return true
	}
	return now-st.LastAt >= int64(nightIdleTimeout)
}

func nightAutoChoice(st *nightState, act int, user string) int {
	h := seed("night-auto", strconv.FormatUint(st.Seed, 10),
		strconv.Itoa(act), user)
	if h&1 == 0 {
		return 1
	}
	return 2
}

func nightClampText(s string, max int) string {
	if max <= 0 {
		return ""
	}
	if len(s) <= max {
		return s
	}
	s = s[:max]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return strings.TrimSpace(s)
}

func nightSceneView(st *nightState) string {
	title, story, a, b, _ := nightScene(st.Seed, st.Act)
	return "第" + strconv.Itoa(st.Act+1) + "/4幕「" +
		nightClampText(title, 36) + "」\n" +
		"状态：得分 " + strconv.Itoa(st.Score) + "/" +
		strconv.Itoa(nightMaxScore) + "，已选 " +
		strconv.Itoa(nightVoted(st)) + "/" + strconv.Itoa(len(st.Members)) +
		"，限时10分钟\n" +
		nightClampText(story, 420) + "\n" +
		"  1. " + nightClampText(a, 70) + "\n" +
		"  2. " + nightClampText(b, 70)
}

func nightRoster(st *nightState) string {
	var b strings.Builder
	for i, m := range st.Members {
		if i > 0 {
			b.WriteString("、")
		}
		b.WriteString(alias(m.User))
		b.WriteString("（")
		b.WriteString(m.Role)
		if m.User == st.Host {
			b.WriteString("，团长")
		}
		b.WriteString("）")
	}
	names := b.String()
	return nightClampText(names, 360)
}

func nightStale(st *nightState, now int64) bool {
	return st != nil && st.Phase != nightPhaseDone &&
		now-st.LastAt >= int64(nightIdleTimeout)
}

func night(in Input) Result {
	now := arcadeNow(in.Now)
	nowNS := nightAt(now)
	st := nightLoad(in.State)
	if st != nil {
		st.dollOn = in.DollOn
	}
	command := strings.TrimSpace(strings.TrimLeft(
		strings.TrimSpace(in.Command), "#/"))
	args := strings.TrimSpace(in.Args)

	switch command {
	case "团况":
		if args != "" {
			return nightReply("团况为无参只读指令，本次未改动牌桌。", st,
				"发送 #团况；或发送 #跑团 状态。")
		}
		return nightStatus(st, nowNS)
	case "跑团", "night":
	default:
		return nightReply("未识别该指令。", st,
			"发送 #跑团 帮助 查看指令；查看牌桌发送 #团况。")
	}

	fields := strings.Fields(args)
	if len(fields) == 0 {
		return nightHelp(st)
	}
	switch fields[0] {
	case "状态":
		if len(fields) != 1 {
			return nightReply("状态指令不接受参数，本次未改动牌桌。", st,
				"发送 #团况；或发送 #跑团 状态。")
		}
		return nightStatus(st, nowNS)
	case "帮助":
		if len(fields) != 1 {
			return nightReply("帮助指令不接受参数。", st,
				"发送 #跑团 帮助。")
		}
		return nightHelp(st)
	case "教学":
		if len(fields) != 1 {
			return nightReply("教学指令不接受参数。", st,
				"发送 #跑团 教学 查看规则。")
		}
		return nightTeach(st)
	case "开团":
		return nightOpen(st, in, fields, now, nowNS)
	case "加入":
		return nightJoin(st, in, fields, now, nowNS)
	case "出发":
		return nightStart(st, in, fields, now, nowNS)
	case "1", "2":
		return nightVote(st, in, fields, now, nowNS)
	case "助阵":
		return nightSupport(st, in, fields, now, nowNS)
	case "催场":
		return nightHurry(st, in, fields, now, nowNS)
	case "离队":
		return nightLeave(st, in, fields, now, nowNS)
	case "收团":
		return nightClose(st, in, fields, now, nowNS)
	case "战报":
		return nightReport(st, fields)
	default:
		return nightReply("未识别跑团动作「"+nightClampText(fields[0], 24)+"」。",
			st, "发送 #跑团 帮助 查看可用动作。")
	}
}

func nightHelp(st *nightState) Result {
	return nightReply(
		"雾港夜班指令\n"+
			"开团/加入 灯师|潜客|信使；2-6人后由团长出发。\n"+
			"冒险中成员发送 1 或 2；非成员可 助阵；团长可 催场。\n"+
			"离队可转交团长；收团/战报查看结算；教学看完整规则。\n"+
			"#团况 与 #跑团 状态 均为只读查看。",
		st, "发送 #跑团 开团 灯师，或发送 #跑团 教学。")
}

func nightTeach(st *nightState) Result {
	return nightReply(
		"雾港夜班规则\n"+
			"每群一桌限2-6人，角色为灯师、潜客、信使，仅群成员主动加入并投票。\n"+
			"团长开团和出发；共4幕随机剧情，每幕成员各选1或2，人齐立即结算。\n"+
			"有利选项过半得1分，有利方含至少两种角色再得1分，每幕上限2分，满分8分。\n"+
			"错选形成风险；非成员每幕可助阵，同一幕限2人且各1次，用于抵消风险，不能代替成员投票或加分。\n"+
			"每幕限时10分钟，超时可催场，缺席者按牌桌种子确定性托管；团长离队自动转交，闲置30分钟或收团后可重开。\n"+
			"系统只作讲述，所有加入、选择与推进均需群成员主动发送指令。",
		st, "发送 #跑团 开团 灯师 开始新桌。")
}

func nightStatus(st *nightState, now int64) Result {
	if st == nil {
		return nightReply("本群暂无「雾港夜班」牌桌。", nil,
			"发送 #跑团 开团 灯师|潜客|信使 开桌。")
	}
	if nightStale(st, now) {
		return nightReply(
			"本桌闲置已满30分钟，可由任意群成员重新开团；旧进度不再推进。",
			st, "发送 #跑团 开团 灯师 重新开桌。")
	}
	switch st.Phase {
	case nightPhaseLobby:
		return nightReply(
			"雾港夜班·候场\n团长："+alias(st.Host)+"\n成员："+
				strconv.Itoa(len(st.Members))+"/6\n名单："+nightRoster(st),
			st, "其他人发送 #跑团 加入 灯师|潜客|信使；团长满2人后发送 #跑团 出发。")
	case nightPhasePlay:
		return nightReply(
			"雾港夜班·进行中\n"+
				nightSceneView(st),
			st, "成员发送 #跑团 1 或 #跑团 2；团长发送 #跑团 催场 托管缺席。")
	case nightPhaseDone:
		return nightReply(
			"雾港夜班·已收团 得分 "+strconv.Itoa(st.Score)+"/8\n"+
				nightClampText(st.FinalText, 520),
			st, "发送 #跑团 战报 查看记录；发送 #跑团 开团 灯师 重开。")
	default:
		return nightReply("牌桌状态异常，本次未改动。", nil,
			"发送 #跑团 开团 灯师 重新开桌。")
	}
}

func nightOpen(st *nightState, in Input, fields []string,
	now time.Time, nowNS int64) Result {
	if in.User == "" {
		return nightReply("无法确认开团成员，本次未改动牌桌。", st,
			"由群成员本人发送 #跑团 开团 灯师|潜客|信使。")
	}
	role := ""
	if len(fields) == 2 {
		role = nightRole(fields[1])
	}
	if role == "" {
		return nightReply("开团必须选择一个角色：灯师、潜客或信使。", st,
			"发送 #跑团 开团 灯师（也可选潜客或信使）。")
	}
	if st != nil && !nightCanReopen(st, nowNS) {
		return nightReply(
			"本群已有一桌进行中，不能重复开团。\n团长："+alias(st.Host)+
				"，当前 "+strconv.Itoa(len(st.Members))+"/6 人。",
			st, "发送 #团况 查看；加入发送 #跑团 加入 灯师|潜客|信使。")
	}
	serial := uint64(1)
	if st != nil {
		serial = st.Serial + 1
		if serial == 0 {
			serial = 1
		}
	}
	tableSeed := seed("night-table-v1", in.Chat, in.User,
		strconv.FormatInt(nowNS, 10), strconv.FormatUint(serial, 10))
	next := &nightState{
		Phase:   nightPhaseLobby,
		Host:    in.User,
		Seed:    tableSeed,
		Members: []nightMember{{User: in.User, Role: role, Joined: nowNS, Doll: dollSnapshot(in)}},
		StartAt: nowNS,
		LastAt:  nowNS,
		Serial:  serial,
		dollOn:  in.DollOn,
	}
	return nightReply(
		"雾港夜班已开桌。团长 "+alias(in.User)+" 选择 "+role+"。\n"+
			"成员：1/6。每群一桌限2-6人。",
		next, "其他群成员发送 #跑团 加入 灯师|潜客|信使；满2人后团长发送 #跑团 出发。")
}

func nightJoin(st *nightState, in Input, fields []string,
	now time.Time, nowNS int64) Result {
	if st == nil || nightStale(st, nowNS) {
		return nightReply("本群当前没有可加入的夜班桌。", st,
			"由群成员发送 #跑团 开团 灯师|潜客|信使。")
	}
	if st.Phase == nightPhaseDone {
		return nightReply("本桌已经收团，不能加入。", st,
			"发送 #跑团 战报 查看记录；发送 #跑团 开团 灯师 可重开。")
	}
	if in.User == "" {
		return nightReply("无法确认加入成员，本次未改动牌桌。", st,
			"由群成员本人发送 #跑团 加入 灯师|潜客|信使。")
	}
	if idx := nightMemberIndex(st, in.User); idx >= 0 {
		if st.Phase == nightPhasePlay {
			return nightReply("你已在本桌中，未重复加入。当前请等待并投票。", st,
				"发送 #跑团 1 或 #跑团 2 选择本幕行动。")
		}
		return nightReply("你已以"+st.Members[idx].Role+"身份在本桌中，未重复加入。", st,
			"等待其他人加入；团长满2人后发送 #跑团 出发。")
	}
	role := ""
	if len(fields) == 2 {
		role = nightRole(fields[1])
	}
	if role == "" {
		return nightReply("加入必须指定角色：灯师、潜客或信使。", st,
			"发送 #跑团 加入 灯师（也可选潜客或信使）。")
	}
	if st.Phase != nightPhaseLobby {
		return nightReply("本桌已经出发，不能再加入；非成员可助阵。", st,
			"发送 #跑团 助阵 协助当前一幕。")
	}
	if len(st.Members) >= nightMaxPlayers {
		return nightReply("本桌已满6人，不能再加入。", st,
			"发送 #团况 查看名单，或等待下一桌。")
	}
	st.Members = append(st.Members, nightMember{
		User: in.User, Role: role, Joined: nowNS, Doll: dollSnapshot(in),
	})
	st.LastAt = nowNS
	next := "继续发送 #跑团 加入 灯师|潜客|信使"
	if len(st.Members) >= nightMinPlayers {
		next = "团长发送 #跑团 出发；其他人仍可继续加入至6人。"
	}
	return nightReply(
		alias(in.User)+" 以"+role+"加入，当前 "+
			strconv.Itoa(len(st.Members))+"/6 人。\n名单："+nightRoster(st),
		st, next)
}

func nightStart(st *nightState, in Input, fields []string,
	now time.Time, nowNS int64) Result {
	if len(fields) != 1 {
		return nightReply("出发指令不接受参数。", st,
			"团长发送 #跑团 出发。")
	}
	if st == nil || nightStale(st, nowNS) {
		return nightReply("本群当前没有可出发的牌桌。", st,
			"发送 #跑团 开团 灯师|潜客|信使 开桌。")
	}
	if in.User != st.Host {
		return nightReply("只有团长可以出发，本次未改动牌桌。", st,
			"请团长 "+alias(st.Host)+" 发送 #跑团 出发。")
	}
	if st.Phase == nightPhasePlay {
		return nightReply("本桌已经出发，未重复开局。\n"+nightSceneView(st), st,
			"成员发送 #跑团 1 或 #跑团 2。")
	}
	if st.Phase != nightPhaseLobby {
		return nightReply("本桌已经收团，不能再次出发。", st,
			"发送 #跑团 战报 查看；发送 #跑团 开团 灯师 重开。")
	}
	if len(st.Members) < nightMinPlayers {
		return nightReply("至少需要2名成员才可出发，当前 "+
			strconv.Itoa(len(st.Members))+"/2。", st,
			"其他人发送 #跑团 加入 灯师|潜客|信使；满2人后团长再出发。")
	}
	st.Phase = nightPhasePlay
	st.Act = 0
	st.Score = 0
	st.History = nil
	st.Helpers = nil
	st.Deadline = nowNS + int64(nightActTimeout)
	st.LastAt = nowNS
	nightClearVotes(st)
	res := nightReply(
		"已出发，进入雾港夜班4幕。\n"+nightSceneView(st),
		st, "成员发送 #跑团 1 或 #跑团 2；人齐即结算，团长可发送 #跑团 催场。")
	res.PNG = nightCardWithDoll(*st, st.dollOn)
	return res
}

func nightVote(st *nightState, in Input, fields []string,
	now time.Time, nowNS int64) Result {
	if len(fields) != 1 {
		return nightReply("投票指令只接受 1 或 2，不加其他参数。", st,
			"发送 #跑团 1 或 #跑团 2。")
	}
	if st == nil || nightStale(st, nowNS) {
		return nightReply("本群当前没有进行中的夜班桌。", st,
			"发送 #跑团 开团 灯师|潜客|信使 开新桌。")
	}
	if st.Phase != nightPhasePlay {
		return nightReply("本桌当前不在投票阶段，本次选择未记录。", st,
			"发送 #团况 查看状态与下一步。")
	}
	idx := nightMemberIndex(st, in.User)
	if idx < 0 {
		return nightReply("只有本桌成员可以投票，非成员不能代选。", st,
			"非成员可发送 #跑团 助阵 协助本幕。")
	}
	option := 1
	if fields[0] == "2" {
		option = 2
	}
	if st.Members[idx].Vote != 0 {
		return nightReply(
			alias(in.User)+" 本幕已选择 "+strconv.Itoa(st.Members[idx].Vote)+
				"，未重复计票且不可改票。", st,
			"等待其他成员发送 #跑团 1 或 #跑团 2；团长必要时发送 #跑团 催场。")
	}
	st.Members[idx].Vote = option
	st.Members[idx].Auto = false
	st.LastAt = nowNS

	if nowNS >= st.Deadline {
		return nightResolve(st, now, nowNS, true)
	}
	if nightVoted(st) == len(st.Members) {
		return nightResolve(st, now, nowNS, false)
	}
	return nightReply(
		"已记录 "+alias(in.User)+" 的选择。当前 "+
			strconv.Itoa(nightVoted(st))+"/"+strconv.Itoa(len(st.Members))+
			" 人已选；未揭示有利选项。", st,
		"其余成员发送 #跑团 1 或 #跑团 2；满10分钟团长可发送 #跑团 催场 托管缺席。")
}

func nightSupport(st *nightState, in Input, fields []string,
	now time.Time, nowNS int64) Result {
	if len(fields) != 1 {
		return nightReply("助阵指令不需要选项或参数。", st,
			"非成员发送 #跑团 助阵。")
	}
	if st == nil || nightStale(st, nowNS) {
		return nightReply("本群当前没有进行中的牌桌，无法助阵。", st,
			"发送 #跑团 开团 灯师|潜客|信使 开新桌。")
	}
	if st.Phase != nightPhasePlay {
		return nightReply("本桌当前不在冒险中，本次助阵未记录。", st,
			"等待成员出发后再发送 #跑团 助阵。")
	}
	if in.User == "" {
		return nightReply("无法确认助阵成员。", st,
			"由非成员本人发送 #跑团 助阵。")
	}
	if nightMemberIndex(st, in.User) >= 0 {
		return nightReply("本桌成员不能助阵替代自己的投票。", st,
			"发送 #跑团 1 或 #跑团 2 完成本幕选择。")
	}
	for _, helper := range st.Helpers {
		if helper == in.User {
			return nightReply("你本幕已经助阵，未重复记录。", st,
				"等待成员完成选择；下一幕可再次 #跑团 助阵。")
		}
	}
	st.Helpers = append(st.Helpers, in.User)
	st.LastAt = nowNS
	if nowNS >= st.Deadline {
		return nightResolve(st, now, nowNS, true)
	}
	return nightReply(
		"已记录非成员 "+alias(in.User)+" 助阵，本幕共 "+
			strconv.Itoa(len(st.Helpers))+
			" 人。助阵仅抵消风险，不加分，也不代替成员投票。", st,
		"成员仍需发送 #跑团 1 或 #跑团 2；人齐自动结算。")
}

func nightHurry(st *nightState, in Input, fields []string,
	now time.Time, nowNS int64) Result {
	if len(fields) != 1 {
		return nightReply("催场指令不接受参数。", st,
			"成员发送 #跑团 1 或 #跑团 2，团长发送 #跑团 催场。")
	}
	if st == nil || nightStale(st, nowNS) {
		return nightReply("本群当前没有可催场的牌桌。", st,
			"发送 #跑团 开团 灯师|潜客|信使 开新桌。")
	}
	if st.Phase != nightPhasePlay {
		return nightReply("本桌当前不在冒险中，无需催场。", st,
			"发送 #团况 查看当前进度。")
	}
	if nightMemberIndex(st, in.User) < 0 {
		return nightReply("只有本桌成员可以催场。", st,
			"非成员可发送 #跑团 助阵 协助本幕。")
	}
	if in.User != st.Host && nowNS < st.Deadline {
		return nightReply("本幕尚未超时，只有团长可提前催场。", st,
			"成员发送 #跑团 1 或 #跑团 2；超时后成员可发送 #跑团 催场。")
	}
	return nightResolve(st, now, nowNS, true)
}

func nightResolve(st *nightState, now time.Time, nowNS int64, _ bool) Result {
	missing := 0
	for i := range st.Members {
		if st.Members[i].Vote == 1 || st.Members[i].Vote == 2 {
			continue
		}
		st.Members[i].Vote = nightAutoChoice(st, st.Act, st.Members[i].User)
		st.Members[i].Auto = true
		missing++
	}
	_ = missing
	title, _, a, b, favored := nightScene(st.Seed, st.Act)
	if favored != 1 && favored != 2 {
		favored = 1
	}
	good, bad, distinct, autoCount := 0, 0, 0, 0
	for _, m := range st.Members {
		if m.Auto {
			autoCount++
		}
		if m.Vote == favored {
			good++
		} else {
			bad++
		}
	}
	light, diver, courier := nightRoleCounts(st, favored)
	if light > 0 {
		distinct++
	}
	if diver > 0 {
		distinct++
	}
	if courier > 0 {
		distinct++
	}
	help := len(st.Helpers)
	risk := bad - help
	if risk < 0 {
		risk = 0
	}
	points := 0
	if good > bad {
		points++
	}
	if distinct >= 2 {
		points++
	}
	if points > 2 {
		points = 2
	}
	st.Score += points
	label := a
	if favored == 2 {
		label = b
	}
	detail := "有利选项：" + strconv.Itoa(favored) + ". " +
		nightClampText(label, 60) + "；有利票 " + strconv.Itoa(good) +
		"，冒险票 " + strconv.Itoa(bad) + "，角色组合 " +
		strconv.Itoa(distinct) + " 类，助阵 " + strconv.Itoa(help) +
		"，未抵消风险 " + strconv.Itoa(risk) + "。本幕 +" +
		strconv.Itoa(points) + " 分。"
	st.History = append(st.History, nightActLog{
		Act: st.Act, Title: title, Favored: favored, Good: good, Bad: bad,
		Help: help, Risk: risk, Points: points, Auto: autoCount, Detail: detail,
	})
	line := "第" + strconv.Itoa(st.Act+1) + "幕「" +
		nightClampText(title, 36) + "」结算\n" + detail
	if autoCount > 0 {
		line += "\n托管缺席：" + strconv.Itoa(autoCount) + " 人（按牌桌种子确定）。"
	}
	nightClearVotes(st)
	st.Helpers = nil
	st.LastAt = nowNS
	if st.Act >= nightActs-1 {
		st.Phase = nightPhaseDone
		st.Deadline = 0
		st.EndedAt = nowNS
		st.FinalText = nightFinal(st.Seed, st.Score, nightMaxScore)
		res := nightReply(
			line+"\n四幕结束，雾港夜班得分 "+strconv.Itoa(st.Score)+
				"/"+strconv.Itoa(nightMaxScore)+"。\n"+
				nightClampText(st.FinalText, 520),
			st, "发送 #跑团 战报 查看完整记录；发送 #跑团 开团 灯师 开启下一桌。")
		res.PNG = nightCardWithDoll(*st, st.dollOn)
		return res
	}
	st.Act++
	st.Deadline = now.Add(nightActTimeout).UTC().UnixNano()
	return nightReply(
		line+"\n当前得分 "+strconv.Itoa(st.Score)+"/"+
			strconv.Itoa(nightMaxScore)+"。\n"+nightSceneView(st),
		st, "成员发送 #跑团 1 或 #跑团 2；满10分钟团长可发送 #跑团 催场。")
}

func nightPrefixResult(res Result, st *nightState, prefix string) Result {
	const marker = "\n下一步："
	i := strings.LastIndex(res.Text, marker)
	if i < 0 {
		return nightReply(prefix+"\n"+res.Text, st, "")
	}
	return nightReply(prefix+"\n"+res.Text[:i], st, res.Text[i+len(marker):])
}

func nightLeave(st *nightState, in Input, fields []string,
	now time.Time, nowNS int64) Result {
	if len(fields) != 1 {
		return nightReply("离队指令不接受参数。", st,
			"发送 #跑团 离队。")
	}
	if st == nil || nightStale(st, nowNS) {
		return nightReply("本群当前没有可离队的牌桌。", st,
			"发送 #跑团 开团 灯师|潜客|信使 开新桌。")
	}
	if st.Phase == nightPhaseDone {
		return nightReply("本桌已经收团，无需离队。", st,
			"发送 #跑团 战报 查看记录；发送 #跑团 开团 灯师 可重开。")
	}
	idx := nightMemberIndex(st, in.User)
	if idx < 0 {
		return nightReply("你不在本桌成员名单中，本次未改动牌桌。", st,
			"发送 #团况 查看成员与当前状态。")
	}
	wasHost := st.Host == in.User
	leftAlias := alias(in.User)
	st.Members = append(st.Members[:idx], st.Members[idx+1:]...)
	st.LastAt = nowNS
	if len(st.Members) == 0 {
		st.Phase = nightPhaseDone
		st.Host = ""
		st.Deadline = 0
		st.EndedAt = nowNS
		st.FinalText = "全员离队，本桌已解散。"
		return nightReply(leftAlias+" 离队，本桌已无成员并解散。", st,
			"发送 #跑团 开团 灯师|潜客|信使 重新开桌。")
	}
	notice := leftAlias + " 已离队，当前 " +
		strconv.Itoa(len(st.Members)) + " 人。"
	if wasHost {
		st.Host = st.Members[0].User
		notice += "\n团长已转交给 " + alias(st.Host) + "。"
	}
	if st.Phase == nightPhasePlay &&
		(nightVoted(st) == len(st.Members) || nowNS >= st.Deadline) {
		res := nightResolve(st, now, nowNS, true)
		return nightPrefixResult(res, st, notice)
	}
	if st.Phase == nightPhaseLobby {
		next := "其他人发送 #跑团 加入 灯师|潜客|信使；满2人后团长发送 #跑团 出发。"
		if len(st.Members) >= nightMinPlayers {
			next = "团长 " + alias(st.Host) + " 发送 #跑团 出发。"
		}
		return nightReply(notice+"\n名单："+nightRoster(st), st, next)
	}
	return nightReply(notice+"\n当前 "+
		strconv.Itoa(nightVoted(st))+"/"+strconv.Itoa(len(st.Members))+
		" 人已选，得分 "+strconv.Itoa(st.Score)+"/8。", st,
		"剩余成员发送 #跑团 1 或 #跑团 2；团长可发送 #跑团 催场。")
}

func nightClose(st *nightState, in Input, fields []string,
	now time.Time, nowNS int64) Result {
	if len(fields) != 1 {
		return nightReply("收团指令不接受参数。", st,
			"团长发送 #跑团 收团。")
	}
	if st == nil || nightStale(st, nowNS) {
		return nightReply("本群当前没有可收团的牌桌。", st,
			"发送 #跑团 开团 灯师|潜客|信使 开新桌。")
	}
	if st.Phase == nightPhaseDone {
		return nightReply("本桌已经收团，未重复结算。", st,
			"发送 #跑团 战报 查看记录；发送 #跑团 开团 灯师 可重开。")
	}
	if in.User != st.Host {
		return nightReply("只有团长可以收团，本次未改动牌桌。", st,
			"请团长 "+alias(st.Host)+" 发送 #跑团 收团。")
	}
	st.Phase = nightPhaseDone
	st.Deadline = 0
	st.EndedAt = nowNS
	st.LastAt = nowNS
	st.FinalText = nightFinal(st.Seed, st.Score, nightMaxScore)
	return nightReply(
		"团长 "+alias(in.User)+" 已收团。\n最终得分 "+strconv.Itoa(st.Score)+
			"/"+strconv.Itoa(nightMaxScore)+"。\n"+
			nightClampText(st.FinalText, 520),
		st, "发送 #跑团 战报 查看完整记录；发送 #跑团 开团 灯师 开启下一桌。")
}

func nightReport(st *nightState, fields []string) Result {
	if len(fields) != 1 {
		return nightReply("战报指令不接受参数。", st,
			"发送 #跑团 战报。")
	}
	if st == nil {
		return nightReply("本群暂无可用战报。", nil,
			"发送 #跑团 开团 灯师|潜客|信使 开桌。")
	}
	if st.Phase != nightPhaseDone {
		progress := "当前处于候场。"
		if st.Phase == nightPhasePlay {
			progress = "当前进行第" + strconv.Itoa(st.Act+1) + "/4幕，得分 " +
				strconv.Itoa(st.Score) + "/" + strconv.Itoa(nightMaxScore) + "。"
		}
		return nightReply("本桌尚未收团，暂无最终战报。\n"+progress, st,
			"继续推进至四幕结束，或由团长发送 #跑团 收团。")
	}
	var b strings.Builder
	b.WriteString("雾港夜班·战报\n最终得分：")
	b.WriteString(strconv.Itoa(st.Score) + "/" + strconv.Itoa(nightMaxScore))
	b.WriteString("\n结局：" + nightClampText(st.FinalText, 1000))
	for _, h := range st.History {
		b.WriteString("\n第" + strconv.Itoa(h.Act+1) + "幕「" +
			nightClampText(h.Title, 36) + "」 有利" +
			strconv.Itoa(h.Favored) + "，利" + strconv.Itoa(h.Good) +
			" 险" + strconv.Itoa(h.Bad) + " 助" + strconv.Itoa(h.Help) +
			" 余险" + strconv.Itoa(h.Risk) + " +" + strconv.Itoa(h.Points) +
			" 托管" + strconv.Itoa(h.Auto))
	}
	if len(st.Members) > 0 {
		b.WriteString("\n成员：" + nightClampText(nightRoster(st), 300))
	}
	return nightReply(b.String(), st,
		"发送 #跑团 开团 灯师|潜客|信使 开启下一桌；#团况 可随时查看。")
}
