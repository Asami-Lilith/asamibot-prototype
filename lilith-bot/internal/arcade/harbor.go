package arcade

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type harborPlayer struct {
	Job, Theme                         string
	Brief                              bool
	Step, Oil, Cargo, Bank, Rank, Runs int
	Seed                               uint64
	Log                                []string
	Started, Opening, Camped, Relayed  bool
}

type harborState struct {
	Players      map[string]*harborPlayer
	Light, Relay int
}

const (
	harborEntryCapacity  = 16
	harborEntryMaxOil    = 12
	harborEntryMaxCargo  = 99
	harborEntryMaxBank   = 9999
	harborEntryMaxRuns   = 999
	harborEntryMaxLight  = 99
	harborEntryMaxRelay  = 99
	harborEntryLogLimit  = 16
	harborEntryLogRunes  = 64
	harborEntryLogBytes  = 64
	harborEntryKeyBytes  = 64
	harborEntryReplySize = 1900
)

func harborEntryClamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func harborEntryOneLine(s string) string {
	s = strings.ToValidUTF8(s, " ")
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '<':
			return '＜'
		case r == '>':
			return '＞'
		case r == '&':
			return '＆'
		case unicode.IsControl(r):
			return ' '
		default:
			return r
		}
	}, s)
	s = strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	r := []rune(s)
	if len(r) > harborEntryLogRunes {
		s = string(r[:harborEntryLogRunes-1]) + "…"
	}
	return harborEntryTrim(s, harborEntryLogBytes)
}

func harborEntryTrim(text string, maxBytes int) string {
	text = strings.TrimSpace(text)
	if len(text) <= maxBytes {
		return text
	}
	r := []rune(text)
	used := 0
	for i, ch := range r {
		size := utf8.RuneLen(ch)
		if used+size+len("…") > maxBytes {
			return string(r[:i]) + "…"
		}
		used += size
	}
	return text
}

func harborEntryAppendLog(p *harborPlayer, entry string) {
	entry = harborEntryOneLine(entry)
	if entry == "" {
		return
	}
	p.Log = append(p.Log, entry)
	if len(p.Log) > harborEntryLogLimit {
		p.Log = append([]string(nil), p.Log[len(p.Log)-harborEntryLogLimit:]...)
	}
}

func harborEntryValidJob(job string) bool {
	return job == "灯师" || job == "信使" || job == "潜客"
}

func harborEntryValidTheme(theme string) bool {
	return theme == "夜蓝" || theme == "琥珀" || theme == "极简" || theme == "详细"
}

func harborEntrySanitizePlayer(key string, p *harborPlayer) bool {
	if p == nil {
		return false
	}
	if !harborEntryValidJob(p.Job) {
		p.Job = "灯师"
	}
	if !harborEntryValidTheme(p.Theme) {
		p.Theme = "夜蓝"
	}
	if p.Theme == "极简" {
		p.Brief = true
	}
	if p.Theme == "详细" {
		p.Brief = false
	}
	p.Step = harborEntryClamp(p.Step, 0, 6)
	p.Oil = harborEntryClamp(p.Oil, 0, harborEntryMaxOil)
	p.Cargo = harborEntryClamp(p.Cargo, 0, harborEntryMaxCargo)
	p.Bank = harborEntryClamp(p.Bank, 0, harborEntryMaxBank)
	p.Rank = harborEntryClamp(p.Rank, 0, 99)
	p.Runs = harborEntryClamp(p.Runs, 0, harborEntryMaxRuns)
	if p.Seed == 0 {
		p.Seed = seed("harbor-seed-v1", key)
	}
	if p.Step == 6 {
		p.Started, p.Camped, p.Relayed = false, false, false
	} else if p.Step > 0 {
		p.Started = true
	}
	if !p.Started && p.Step < 6 {
		p.Camped, p.Relayed = false, false
	}
	if p.Runs > 0 || p.Bank > 0 || p.Step > 0 || p.Started {
		p.Opening = true
	}
	clean := make([]string, 0, len(p.Log))
	for _, raw := range p.Log {
		if line := harborEntryOneLine(raw); line != "" {
			clean = append(clean, line)
		}
	}
	if len(clean) > harborEntryLogLimit {
		clean = clean[len(clean)-harborEntryLogLimit:]
	}
	if len(clean) == 0 {
		clean = nil
	}
	p.Log = clean
	return true
}

func harborEntrySanitize(st harborState, keep string) harborState {
	st.Light = harborEntryClamp(st.Light, 0, harborEntryMaxLight)
	st.Relay = harborEntryClamp(st.Relay, 0, harborEntryMaxRelay)
	if st.Players == nil {
		st.Players = make(map[string]*harborPlayer)
		return st
	}
	keys := make([]string, 0, len(st.Players))
	normalized := make(map[string]*harborPlayer, len(st.Players))
	rawKeys := make([]string, 0, len(st.Players))
	for key := range st.Players {
		rawKeys = append(rawKeys, key)
	}
	sort.Strings(rawKeys)
	for _, key := range rawKeys {
		p := st.Players[key]
		nextKey := harborEntryStorageKey(key)
		if _, exists := normalized[nextKey]; !exists {
			normalized[nextKey] = p
			keys = append(keys, nextKey)
		}
	}
	sort.Strings(keys)
	if len(keys) > harborEntryCapacity {
		keepKeys := make([]string, 0, harborEntryCapacity)
		if _, ok := normalized[keep]; ok {
			keepKeys = append(keepKeys, keep)
		}
		for _, key := range keys {
			if key == keep || len(keepKeys) >= harborEntryCapacity {
				continue
			}
			keepKeys = append(keepKeys, key)
		}
		keys = keepKeys
	}
	players := make(map[string]*harborPlayer, len(keys))
	for _, key := range keys {
		p := normalized[key]
		if harborEntrySanitizePlayer(key, p) {
			players[key] = p
		}
	}
	st.Players = players
	return st
}

func harborEntryDecode(raw json.RawMessage, keep string) harborState {
	var st harborState
	if len(raw) > 0 && json.Valid(raw) {
		_ = json.Unmarshal(raw, &st)
	}
	return harborEntrySanitize(st, keep)
}

func harborEntryKey(in Input) string {
	key := strings.TrimSpace(in.User)
	if key == "" {
		key = "guest"
	}
	return harborEntryStorageKey(key)
}

func harborEntryStorageKey(key string) string {
	if len(key) <= harborEntryKeyBytes {
		return key
	}
	return fmt.Sprintf("h-%016x", seed("harbor-player-key-v1", key))
}

func harborEntryPlayer(st harborState, key string) (*harborPlayer, bool) {
	p, ok := st.Players[key]
	return p, ok && p != nil
}

func harborEntryReply(text string, st harborState, changed bool) Result {
	text = harborEntryTrim(text, harborEntryReplySize)
	if !changed {
		return Result{Text: text}
	}
	if payload, err := json.Marshal(st); err != nil || len(payload) >= arcadeMaxStateBytes {
		st = harborEntryShrinkState(st)
	}
	return Result{Text: text, State: st}
}

func harborEntryCompose(body, tail string) string {
	body = strings.TrimSpace(body)
	tail = strings.TrimSpace(tail)
	if tail == "" {
		return harborEntryTrim(body, harborEntryReplySize)
	}
	if len(tail) >= harborEntryReplySize {
		return harborEntryTrim(tail, harborEntryReplySize)
	}
	budget := harborEntryReplySize - len(tail) - 1
	if budget <= len("…") {
		return tail
	}
	body = harborEntryTrim(body, budget)
	if body == "" {
		return tail
	}
	return body + "\n" + tail
}

func harborEntryCompact(p harborPlayer) bool {
	return p.Brief || p.Theme == "极简"
}

func harborEntryShrinkState(st harborState) harborState {
	for _, keep := range []int{4, 1, 0} {
		for _, p := range st.Players {
			if p == nil || len(p.Log) <= keep {
				continue
			}
			if keep == 0 {
				p.Log = nil
			} else {
				p.Log = append([]string(nil), p.Log[len(p.Log)-keep:]...)
			}
		}
		if payload, err := json.Marshal(st); err == nil && len(payload) < arcadeMaxStateBytes {
			return st
		}
	}
	return st
}

func harborEntryActive(p harborPlayer) bool {
	return p.Step < 6 && p.Started
}

func harborEntryClaimedOpening(p harborPlayer) bool {
	return p.Opening || p.Runs > 0 || p.Bank > 0
}

func harborEntryRunNo(p harborPlayer) int {
	return harborEntryClamp(p.Runs+1, 1, harborEntryMaxRuns)
}

func harborEntryEndedRun(p harborPlayer) int {
	if p.Runs > 0 {
		return p.Runs
	}
	return 1
}

func harborEntryPixelPhrase(seedValue uint64, run int) string {
	n := seed("harbor-pixel-island-v1", strconv.FormatUint(seedValue, 10), strconv.Itoa(run))
	places := []string{"雾港夜航", "长灯盐潮", "归舟灯塔", "沉钟星图", "暗潮邮路", "晨雾泊位"}
	colors := []string{"蓝潮", "琥珀", "银雾", "铜灯", "青汐", "暮雪"}
	return fmt.Sprintf("#像素岛 %s%s%d", places[n%uint64(len(places))],
		colors[(n>>13)%uint64(len(colors))], 100+(n>>27)%900)
}

func harborEntryRankTitle(rank int) string {
	titles := []string{"雾桥新客", "引航学徒", "雾港熟手", "长灯引航员", "潮汐信标", "雾港守望者"}
	if rank < 0 {
		rank = 0
	}
	if rank >= len(titles) {
		rank = len(titles) - 1
	}
	return titles[rank]
}

func harborEntryHelp() string {
	return "【雾港】六步航程，油尽会获救，提前返航可保住货物。\n" +
		"建档：#雾港 入港 灯师|信使|潜客\n" +
		"航行：#雾港 启程、#雾港 1|2、#雾港 扎营、#雾港 返航、#雾港 接力\n" +
		"共享：#雾港 修灯（永久点亮群灯塔，归港会存下1份接力补给）\n" +
		"设置：#雾港 设置 夜蓝|琥珀|极简|详细\n" +
		"只读：#雾港、#雾港 档案|教学|地图|身份卡|回顾|帮助\n" +
		"别名：#继续、#身份卡、#雾港地图"
}

func harborEntryTutorial(p *harborPlayer, s harborState) string {
	if p == nil {
		return "【雾港教学】\n" +
			"1. 先发 #雾港 入港 灯师|信使|潜客 建档。\n" +
			"2. 发 #雾港 启程，入港后的首次启程会结算一次街铺/猫旅/末班车奖励。\n" +
			"3. 每步先看两条选项的消耗、收益与风险，再发 #雾港 1 或 #雾港 2。\n" +
			"4. 扎营每航一次；共享接力每次耗1份补给；随时可提前返航。\n" +
			"下一步：#雾港 入港 灯师"
	}
	if p.Step >= 6 {
		return fmt.Sprintf("【雾港教学·已回港】\n本次航程已完成。可看 #雾港 回顾、#雾港 档案，再发 #雾港 启程 开始下一航。\n像素岛短语可在回港或回顾中找到，同一航次始终复现。")
	}
	if !p.Started {
		return "【雾港教学·首次启程】\n建档完成，下一步发 #雾港 启程。首次启程只结算一次联动油货，随后预览第1步两条选项。"
	}
	if p.Oil <= 0 {
		return "【雾港教学·油尽】\n灯油耗尽会触发救援，发 #雾港 返航 立刻结算，或重新发 #雾港 继续 查看当前状态。"
	}
	return fmt.Sprintf("【雾港教学·渐进引导】\n当前第%d/6步，灯油%d，货舱%d。\n先读两条选项的消耗、收益与风险，再发 #雾港 1 或 #雾港 2；每航可扎营一次，可返航结算。",
		p.Step+1, p.Oil, p.Cargo)
}

func harborEntryArchive(p harborPlayer, s harborState) string {
	next := "已满"
	if p.Rank < 5 {
		next = fmt.Sprintf("累计回港%d航解锁「%s」", p.Rank+1, harborEntryRankTitle(p.Rank+1))
	}
	text := fmt.Sprintf("【雾港档案】\n职业：%s｜主题：%s\n"+
		"航程：%d/6｜灯油：%d/%d｜货舱：%d\n"+
		"累计入账：%d｜回港次数：%d｜成长等级：%d「%s」\n"+
		"共享补给：塔光%d｜接力%d\n"+
		"成长解锁：%s\n下一步：%s",
		p.Job, p.Theme, p.Step, p.Oil, harborEntryMaxOil, p.Cargo,
		p.Bank, p.Runs, p.Rank, harborEntryRankTitle(p.Rank), s.Light, s.Relay, next,
		harborEntryNextAction(p))
	return text
}

func harborEntryNextAction(p harborPlayer) string {
	if p.Step >= 6 {
		return "#雾港 启程 开始下一航"
	}
	if p.Started && p.Step < 6 {
		return "#雾港 继续 查看本步选项"
	}
	return "#雾港 启程"
}

func harborEntryReview(p harborPlayer) string {
	if len(p.Log) == 0 {
		body := "【雾港回顾】\n暂无航行记录。"
		if p.Step >= 6 {
			return harborEntryCompose(body, "本次复现短语：\n"+harborEntryPixelPhrase(p.Seed, harborEntryEndedRun(p)))
		}
		return body
	}
	lines := make([]string, 0, len(p.Log)+1)
	lines = append(lines, "【雾港回顾】")
	for i := len(p.Log) - 1; i >= 0; i-- {
		lines = append(lines, "· "+p.Log[i])
	}
	if p.Step >= 6 {
		return harborEntryCompose(strings.Join(lines, "\n"),
			"本次复现短语：\n"+harborEntryPixelPhrase(p.Seed, harborEntryEndedRun(p)))
	}
	return strings.Join(lines, "\n")
}

func harborEntryResume(p harborPlayer, s harborState) string {
	if p.Step >= 6 {
		ending := strings.TrimSpace(harborEnding(p, s))
		return harborEntryCompose(ending, "像素岛复现："+harborEntryPixelPhrase(p.Seed, harborEntryEndedRun(p)))
	}
	if !p.Started {
		return fmt.Sprintf("【雾港】%s｜%s\n灯油%d，货舱%d，航程尚未启程。\n下一步：#雾港 启程（首次启程结算联动补给）\n教学：#雾港 教学",
			p.Job, p.Theme, p.Oil, p.Cargo)
	}
	if p.Oil <= 0 {
		return fmt.Sprintf("【雾港】油尽救援待结算｜第%d/6步\n货舱%d会按救援规则带回。\n下一步：#雾港 返航 立即结算", p.Step, p.Cargo)
	}
	preview, _, _ := harborScene(p, s, 0)
	if harborEntryCompact(p) {
		return fmt.Sprintf("【雾港】第%d/6步｜油%d 货%d｜灯%d 接力%d\n%s",
			p.Step+1, p.Oil, p.Cargo, s.Light, s.Relay, preview)
	}
	return fmt.Sprintf("【雾港】第%d/6步｜灯油%d/%d 货舱%d｜塔光%d 接力%d\n%s\n发送 #雾港 1 或 #雾港 2 执行；#雾港 扎营 每航一次。",
		p.Step+1, p.Oil, harborEntryMaxOil, p.Cargo, s.Light, s.Relay, preview)
}

func harborEntryCardResult(p harborPlayer, s harborState, worldMap bool, dollCode, title string) Result {
	png := harborCardWithDoll(p, s, worldMap, dollCode)
	text := title
	if len(png) == 0 {
		text += "\n图像暂未生成，可稍后重试只读命令。"
	}
	return Result{Text: harborEntryTrim(text, harborEntryReplySize), PNG: png}
}

func harborEntryOpeningBonus(p *harborPlayer, links int) string {
	parts := make([]string, 0, 3)
	if links&1 != 0 {
		p.Oil = harborEntryClamp(p.Oil+1, 0, harborEntryMaxOil)
		parts = append(parts, "街铺 +1油")
	}
	if links&2 != 0 {
		p.Cargo = harborEntryClamp(p.Cargo+1, 0, harborEntryMaxCargo)
		parts = append(parts, "猫旅 +1货")
	}
	if links&4 != 0 {
		p.Oil = harborEntryClamp(p.Oil+1, 0, harborEntryMaxOil)
		parts = append(parts, "末班车车站 +1油")
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "，")
}

func harborEntryFinish(p *harborPlayer, s *harborState, run int, reason string, awardRelay bool) (string, string, int) {
	banked := p.Cargo
	if reason == "rescue" {
		banked = p.Cargo / 2
	}
	nextBank := harborEntryClamp(p.Bank+banked, 0, harborEntryMaxBank)
	nextRuns := harborEntryClamp(p.Runs+1, 0, harborEntryMaxRuns)
	nextRank := p.Rank
	if nextRank < nextRuns && nextRank < 5 {
		nextRank = nextRuns
		if nextRank > 5 {
			nextRank = 5
		}
	}
	view := *p
	view.Step = 6
	view.Bank, view.Runs, view.Rank = nextBank, nextRuns, nextRank
	view.Started, view.Camped, view.Relayed = false, false, false
	ending := strings.TrimSpace(harborEnding(view, *s))
	p.Step = 6
	p.Bank, p.Runs, p.Rank = nextBank, nextRuns, nextRank
	p.Cargo = 0
	if awardRelay {
		s.Relay = harborEntryClamp(s.Relay+1, 0, harborEntryMaxRelay)
	}
	p.Started, p.Camped, p.Relayed = false, false, false
	phrase := harborEntryPixelPhrase(p.Seed, run)
	harborEntryAppendLog(p, fmt.Sprintf("航%d｜归港：入账%d，接力%d，%s", run, banked, s.Relay, phrase))
	return ending, phrase, banked
}

func harborEntryFinishText(prefix, ending string, p harborPlayer, s harborState, phrase string, banked, lost int) string {
	summary := ""
	if lost > 0 {
		summary = fmt.Sprintf("归港结算：入账 %d，救援损失 %d；累计港银 %d，成长等级 %d「%s」，共享接力 %d。",
			banked, lost, p.Bank, p.Rank, harborEntryRankTitle(p.Rank), s.Relay)
	} else {
		summary = fmt.Sprintf("归港结算：入账 %d；累计港银 %d，成长等级 %d「%s」，共享接力 %d。",
			banked, p.Bank, p.Rank, harborEntryRankTitle(p.Rank), s.Relay)
	}
	return harborEntryCompose(strings.TrimSpace(prefix)+"\n"+ending,
		summary+"\n本次复现："+phrase)
}

func harborEntryStart(in Input, st *harborState, p *harborPlayer) Result {
	first := !harborEntryClaimedOpening(*p)
	run := harborEntryRunNo(*p)
	p.Step = 0
	p.Oil = 8
	p.Cargo = 0
	p.Started = true
	p.Camped = false
	p.Relayed = false
	bonus := ""
	if first {
		bonus = harborEntryOpeningBonus(p, in.HarborLinks)
	}
	p.Opening = true
	entry := fmt.Sprintf("航%d｜启程", run)
	if bonus != "" {
		entry += "｜启程礼：" + bonus
	}
	harborEntryAppendLog(p, entry)
	preview, _, _ := harborScene(*p, *st, 0)
	var head string
	switch {
	case bonus != "":
		head = fmt.Sprintf("【雾港】第%d航启程，联动补给已就地结算：%s。", run, bonus)
	case first:
		head = fmt.Sprintf("【雾港】第%d航启程，本次未检测到可领取的联动补给。灯油8，货舱0。", run)
	default:
		head = fmt.Sprintf("【雾港】第%d航启程，灯油8，货舱0。", run)
	}
	if harborEntryCompact(*p) {
		return harborEntryReply(head+"\n"+preview, *st, true)
	}
	return harborEntryReply(head+"\n"+preview+"\n发送 #雾港 1 或 #雾港 2；每航可扎营一次。#雾港 帮助 查看全部指令。", *st, true)
}

func harborEntrySettleCurrent(p *harborPlayer, st *harborState, prefix string) Result {
	if p.Step == 0 {
		return harborEntryZeroReturn(p, st, "第0步油尽，救援船只接回港口，本航不计收益。")
	}
	run := harborEntryRunNo(*p)
	p.Oil = 0
	harborEntryAppendLog(p, fmt.Sprintf("航%d｜油尽救援：%s", run, harborEntryOneLine(prefix)))
	lost := p.Cargo - p.Cargo/2
	ending, phrase, banked := harborEntryFinish(p, st, run, "rescue", false)
	text := harborEntryFinishText("油尽救援：灯油耗尽，雾港救援船拖回内港。\n"+prefix, ending, *p, *st, phrase, banked, lost)
	return harborEntryReply(text, *st, true)
}

func harborEntryZeroReturn(p *harborPlayer, st *harborState, reason string) Result {
	run := harborEntryRunNo(*p)
	p.Step = 6
	p.Oil = harborEntryClamp(p.Oil, 0, harborEntryMaxOil)
	p.Cargo = 0
	p.Started, p.Camped, p.Relayed = false, false, false
	harborEntryAppendLog(p, fmt.Sprintf("航%d｜0步返航：不计收益", run))
	ending := strings.TrimSpace(harborEnding(*p, *st))
	phrase := harborEntryPixelPhrase(p.Seed, run)
	text := harborEntryCompose(reason+"\n"+ending,
		"归港结算：0步返航不计港银、航次、等级与共享接力。\n本次复现："+phrase)
	return harborEntryReply(text, *st, true)
}

func harborEntryChoose(p *harborPlayer, st *harborState, choice int) Result {
	if p.Step >= 6 {
		return harborEntryReply("本航已结算。\n下一步：#雾港 继续 查看结局，#雾港 启程 开始下一航。", *st, false)
	}
	if !p.Started {
		return harborEntryReply("航程尚未启程。\n下一步：#雾港 启程", *st, false)
	}
	if p.Oil <= 0 {
		return harborEntrySettleCurrent(p, st, fmt.Sprintf("第%d程发现灯油见底，救援队接手本航。", p.Step+1))
	}
	scene, oilDelta, cargoDelta := harborScene(*p, *st, choice)
	run := harborEntryRunNo(*p)
	p.Oil = harborEntryClamp(p.Oil+oilDelta, 0, harborEntryMaxOil)
	p.Cargo = harborEntryClamp(p.Cargo+cargoDelta, 0, harborEntryMaxCargo)
	p.Step++
	harborEntryAppendLog(p, fmt.Sprintf("航%d｜第%d程：%s", run, p.Step, scene))
	if p.Oil <= 0 {
		return harborEntrySettleCurrent(p, st, scene)
	}
	if p.Step >= 6 {
		ending, phrase, banked := harborEntryFinish(p, st, run, "complete", true)
		text := harborEntryFinishText(scene, ending, *p, *st, phrase, banked, 0)
		return harborEntryReply(text, *st, true)
	}
	preview, _, _ := harborScene(*p, *st, 0)
	text := scene + "\n\n" + preview
	if harborEntryCompact(*p) {
		return harborEntryReply(text, *st, true)
	}
	head := fmt.Sprintf("【航况】第%d/6程完成｜灯油%d｜货舱%d｜塔光%d｜接力%d\n", p.Step, p.Oil, p.Cargo, st.Light, st.Relay)
	return harborEntryReply(head+text, *st, true)
}

func harborEntryReturn(p *harborPlayer, st *harborState) Result {
	if p.Step >= 6 {
		return harborEntryReply("本航已经回港，无需再次返航。\n下一步：#雾港 启程 开始下一航，#雾港 回顾 查看航程。", *st, false)
	}
	if p.Step == 0 {
		if p.Started {
			if p.Oil <= 0 {
				return harborEntryZeroReturn(p, st, "第0步油尽，雾港救援接回，本航不计收益。")
			}
			return harborEntryZeroReturn(p, st, "第0步主动返航，雾港收船，本航不计收益。")
		}
		if p.Oil <= 0 {
			return harborEntryZeroReturn(p, st, "第0步油尽，雾港救援接回，本航不计收益。")
		}
		return harborEntryReply("尚未启程，无需返航。\n下一步：#雾港 启程", *st, false)
	}
	if p.Oil <= 0 {
		return harborEntrySettleCurrent(p, st, fmt.Sprintf("第%d程油舱见底，救援拖船接回港口。", p.Step+1))
	}
	if !p.Started {
		return harborEntryReply("尚未启程，无需返航。\n下一步：#雾港 启程", *st, false)
	}
	run := harborEntryRunNo(*p)
	step := p.Step
	harborEntryAppendLog(p, fmt.Sprintf("航%d｜提前返航：第%d程主动归港", run, step))
	ending, phrase, banked := harborEntryFinish(p, st, run, "early", step > 0)
	prefix := fmt.Sprintf("提前返航：第%d程主动回港，已保住本次货物。", step)
	text := harborEntryFinishText(prefix, ending, *p, *st, phrase, banked, 0)
	return harborEntryReply(text, *st, true)
}

func harborEntryCamp(p *harborPlayer, st *harborState) Result {
	if p.Step >= 6 || !p.Started {
		return harborEntryReply("当前不在航行中，无法扎营。\n下一步：#雾港 启程", *st, false)
	}
	if p.Oil <= 0 {
		return harborEntrySettleCurrent(p, st, "扎营前油舱已空，救援队立即接手。")
	}
	if p.Camped {
		return harborEntryReply("本航已经扎营休整过，每航只能扎营一次。\n下一步：#雾港 继续 查看当前选项。", *st, false)
	}
	if p.Oil >= harborEntryMaxOil {
		return harborEntryReply("灯油已经装满，当前无需扎营。\n下一步：#雾港 继续 查看当前选项。", *st, false)
	}
	run := harborEntryRunNo(*p)
	p.Oil = harborEntryClamp(p.Oil+2, 0, harborEntryMaxOil)
	p.Camped = true
	harborEntryAppendLog(p, fmt.Sprintf("航%d｜扎营：休整补油至%d", run, p.Oil))
	preview, _, _ := harborScene(*p, *st, 0)
	text := fmt.Sprintf("【扎营】本航唯一一次休整，灯油补至%d。\n%s", p.Oil, preview)
	return harborEntryReply(text, *st, true)
}

func harborEntryRelay(p *harborPlayer, st *harborState) Result {
	if p.Step >= 6 || !p.Started {
		return harborEntryReply("当前不在航行中，无法使用接力补给。\n下一步：#雾港 启程", *st, false)
	}
	if st.Relay <= 0 {
		if p.Oil <= 0 {
			return harborEntrySettleCurrent(p, st, "接力补给不足，油尽救援船到港。")
		}
		return harborEntryReply("共享接力补给不足。前一航安全归港会存入1份补给。\n下一步：#雾港 继续 查看当前选项。", *st, false)
	}
	if p.Oil >= harborEntryMaxOil {
		return harborEntryReply("灯油已满，暂不消耗共享接力补给。\n下一步：#雾港 继续 查看当前选项。", *st, false)
	}
	run := harborEntryRunNo(*p)
	st.Relay--
	p.Oil = harborEntryClamp(p.Oil+2, 0, harborEntryMaxOil)
	p.Relayed = true
	harborEntryAppendLog(p, fmt.Sprintf("航%d｜接力：耗共享1，补油至%d", run, p.Oil))
	preview, _, _ := harborScene(*p, *st, 0)
	text := fmt.Sprintf("【接力】消耗共享补给1份，灯油补至%d，剩余共享接力%d。\n%s", p.Oil, st.Relay, preview)
	return harborEntryReply(text, *st, true)
}

func harborEntryNoProfileText() string {
	return "尚未建立雾港档案。\n下一步：#雾港 入港 灯师|信使|潜客\n先看引导：#雾港 教学"
}

func harbor(in Input) Result {
	command := strings.TrimSpace(in.Command)
	args := strings.TrimSpace(in.Args)
	if len(in.Args) > arcadeMaxArgsBytes {
		return harborEntryReply("参数过长，本次未执行。\n下一步：#雾港 帮助", harborState{}, false)
	}
	key := harborEntryKey(in)
	st := harborEntryDecode(in.State, key)
	p, hasPlayer := harborEntryPlayer(st, key)
	fields := strings.Fields(args)

	switch command {
	case "继续":
		if args != "" {
			return harborEntryReply("继续指令只读且不带参数。\n下一步：#雾港 帮助", st, false)
		}
		if !hasPlayer {
			return harborEntryReply(harborEntryNoProfileText(), st, false)
		}
		return harborEntryReply(harborEntryResume(*p, st), st, false)
	case "身份卡":
		if args != "" {
			return harborEntryReply("身份卡指令只读且不带参数。\n下一步：#雾港 地图", st, false)
		}
		if !hasPlayer {
			return harborEntryReply(harborEntryNoProfileText(), st, false)
		}
		return harborEntryCardResult(*p, st, false, in.DollCode, "【雾港身份卡】只读")
	case "雾港地图":
		if args != "" {
			return harborEntryReply("雾港地图指令只读且不带参数。\n下一步：#雾港 帮助", st, false)
		}
		profile := harborPlayer{Job: "灯师", Theme: "夜蓝", Oil: 8, Seed: seed("harbor-map-v1", in.Bot, in.Chat)}
		if hasPlayer {
			profile = *p
		}
		return harborEntryCardResult(profile, st, true, "", "【雾港地图】只读｜塔光与全港玩家共享")
	case "雾港":
	default:
		return harborEntryReply(harborEntryHelp(), st, false)
	}

	if len(fields) == 0 {
		if !hasPlayer {
			return harborEntryReply(harborEntryNoProfileText(), st, false)
		}
		return harborEntryReply(harborEntryResume(*p, st), st, false)
	}

	word := fields[0]
	switch word {
	case "帮助":
		if len(fields) != 1 {
			return harborEntryReply("帮助指令只读且不带参数。\n下一步：#雾港 帮助", st, false)
		}
		return harborEntryReply(harborEntryHelp(), st, false)
	case "教学":
		if len(fields) != 1 {
			return harborEntryReply("教学指令只读且不带参数。\n下一步：#雾港 教学", st, false)
		}
		if !hasPlayer {
			return harborEntryReply(harborEntryTutorial(nil, st), st, false)
		}
		return harborEntryReply(harborEntryTutorial(p, st), st, false)
	case "档案":
		if len(fields) != 1 {
			return harborEntryReply("档案指令只读且不带参数。\n下一步：#雾港 档案", st, false)
		}
		if !hasPlayer {
			return harborEntryReply(harborEntryNoProfileText(), st, false)
		}
		return harborEntryReply(harborEntryArchive(*p, st), st, false)
	case "回顾":
		if len(fields) != 1 {
			return harborEntryReply("回顾指令只读且不带参数。\n下一步：#雾港 回顾", st, false)
		}
		if !hasPlayer {
			return harborEntryReply(harborEntryNoProfileText(), st, false)
		}
		return harborEntryReply(harborEntryReview(*p), st, false)
	case "地图":
		if len(fields) != 1 {
			return harborEntryReply("地图指令只读且不带参数。\n下一步：#雾港 地图", st, false)
		}
		profile := harborPlayer{Job: "灯师", Theme: "夜蓝", Oil: 8, Seed: seed("harbor-map-v1", in.Bot, in.Chat)}
		if hasPlayer {
			profile = *p
		}
		return harborEntryCardResult(profile, st, true, "", "【雾港地图】只读｜塔光与全港玩家共享")
	case "身份卡":
		if len(fields) != 1 {
			return harborEntryReply("身份卡指令只读且不带参数。\n下一步：#雾港 身份卡", st, false)
		}
		if !hasPlayer {
			return harborEntryReply(harborEntryNoProfileText(), st, false)
		}
		return harborEntryCardResult(*p, st, false, in.DollCode, "【雾港身份卡】只读")
	case "继续":
		if len(fields) != 1 {
			return harborEntryReply("继续指令只读且不带参数。\n下一步：#雾港 帮助", st, false)
		}
		if !hasPlayer {
			return harborEntryReply(harborEntryNoProfileText(), st, false)
		}
		return harborEntryReply(harborEntryResume(*p, st), st, false)
	case "入港":
		if len(fields) != 2 || !harborEntryValidJob(fields[1]) {
			return harborEntryReply("入港格式：入港 灯师|信使|潜客\n下一步：#雾港 入港 灯师", st, false)
		}
		if hasPlayer {
			return harborEntryReply(fmt.Sprintf("已入港：%s｜%s。档案已存在，不覆盖原有职业与进度。\n下一步：%s",
				p.Job, p.Theme, harborEntryNextAction(*p)), st, false)
		}
		if len(st.Players) >= harborEntryCapacity {
			return harborEntryReply(fmt.Sprintf("雾港档案已满（%d/%d），本次未覆盖任何玩家。\n下一步：#雾港 档案 查看自己的进度。",
				len(st.Players), harborEntryCapacity), st, false)
		}
		fresh := &harborPlayer{
			Job: fields[1], Theme: "夜蓝", Oil: 8, Step: 0,
			Seed: seed("harbor-seed-v1", in.Bot, in.Chat, key),
			Log:  []string{"入港｜" + fields[1]},
		}
		st.Players[key] = fresh
		text := fmt.Sprintf("已入港建档：%s｜夜蓝\n灯油%d，货舱0，共6程。首次启程会就地结算一次街铺/猫旅/末班车联动补给。\n下一步：#雾港 启程\n也可先看 #雾港 教学 或 #雾港 设置 琥珀|极简|详细。",
			fresh.Job, fresh.Oil)
		return harborEntryReply(text, st, true)
	case "设置":
		if len(fields) != 2 || !harborEntryValidTheme(fields[1]) {
			return harborEntryReply("设置格式：设置 夜蓝|琥珀|极简|详细\n下一步：#雾港 设置 夜蓝", st, false)
		}
		if !hasPlayer {
			return harborEntryReply(harborEntryNoProfileText(), st, false)
		}
		theme := fields[1]
		brief := theme == "极简"
		if p.Theme == theme && p.Brief == brief {
			return harborEntryReply(fmt.Sprintf("雾港显示已为「%s」。", theme), st, false)
		}
		p.Theme, p.Brief = theme, brief
		return harborEntryReply(fmt.Sprintf("雾港显示已设为「%s」。\n下一步：#雾港 继续", theme), st, true)
	case "启程":
		if len(fields) != 1 {
			return harborEntryReply("启程指令不带参数。\n下一步：#雾港 启程", st, false)
		}
		if !hasPlayer {
			return harborEntryReply(harborEntryNoProfileText(), st, false)
		}
		if harborEntryActive(*p) {
			if p.Oil <= 0 {
				return harborEntrySettleCurrent(p, &st, "启程时发现灯油见底，立即转入油尽救援。")
			}
			preview, _, _ := harborScene(*p, st, 0)
			text := fmt.Sprintf("本航正在进行第%d/6步，启程联动奖励不会重复领取。\n%s\n可发 #雾港 1|2，或 #雾港 返航 提前结算。",
				p.Step+1, preview)
			return harborEntryReply(text, st, false)
		}
		return harborEntryStart(in, &st, p)
	case "1", "2":
		if len(fields) != 1 {
			return harborEntryReply("选择指令只发送一个编号。\n下一步：#雾港 1 或 #雾港 2", st, false)
		}
		if !hasPlayer {
			return harborEntryReply(harborEntryNoProfileText(), st, false)
		}
		choice := int(word[0] - '0')
		return harborEntryChoose(p, &st, choice)
	case "扎营":
		if len(fields) != 1 {
			return harborEntryReply("扎营指令不带参数。\n下一步：#雾港 扎营", st, false)
		}
		if !hasPlayer {
			return harborEntryReply(harborEntryNoProfileText(), st, false)
		}
		return harborEntryCamp(p, &st)
	case "返航":
		if len(fields) != 1 {
			return harborEntryReply("返航指令不带参数。\n下一步：#雾港 返航", st, false)
		}
		if !hasPlayer {
			return harborEntryReply(harborEntryNoProfileText(), st, false)
		}
		return harborEntryReturn(p, &st)
	case "接力":
		if len(fields) != 1 {
			return harborEntryReply("接力指令不带参数。\n下一步：#雾港 接力", st, false)
		}
		if !hasPlayer {
			return harborEntryReply(harborEntryNoProfileText(), st, false)
		}
		return harborEntryRelay(p, &st)
	case "修灯":
		if len(fields) != 1 {
			return harborEntryReply("修灯指令不带参数。\n下一步：#雾港 修灯", st, false)
		}
		if !hasPlayer {
			return harborEntryReply(harborEntryNoProfileText(), st, false)
		}
		if st.Light >= harborEntryMaxLight {
			return harborEntryReply(fmt.Sprintf("雾港塔光已达上限%d，本次未变化。", st.Light), st, false)
		}
		st.Light++
		harborEntryAppendLog(p, fmt.Sprintf("修灯｜塔光永久升至%d", st.Light))
		text := fmt.Sprintf("修灯完成：雾港塔光永久升至%d，全体船员共享。\n当前共享接力补给%d。\n下一步：#雾港 档案 或 #雾港 地图", st.Light, st.Relay)
		return harborEntryReply(text, st, true)
	default:
		return harborEntryReply("无法识别该指令，本次未执行。\n下一步：#雾港 帮助", st, false)
	}
}
