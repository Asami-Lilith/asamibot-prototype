package arcade

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

const harborSceneSteps = 6

type harborSceneChoice struct {
	Name    string
	Tag     string
	Gain    string
	Risk    string
	Outcome string
	Oil     int
	Cargo   int
	Note    string
}

type harborSceneEvent struct {
	Title   string
	Scene   string
	Choices [2]harborSceneChoice
}

type harborSceneRegion struct {
	Name   string
	Mark   string
	Events []harborSceneEvent
}

var harborSceneRegionMarks = []string{
	"盐晶船票", "铜钟暗号", "沉船封蜡", "镜潮纹", "潮汐残页", "黎明泊位",
}

func harborSceneHash(text string) uint64 {
	const (
		offset = uint64(1469598103934665603)
		prime  = uint64(1099511628211)
	)
	h := offset
	for i := 0; i < len(text); i++ {
		h ^= uint64(text[i])
		h *= prime
	}
	return h
}

func harborSceneJobIndex(job string) int {
	switch job {
	case "灯师":
		return 0
	case "信使":
		return 1
	case "潜客":
		return 2
	default:
		return 0
	}
}

func harborSceneSeed(p harborPlayer) uint64 {
	if p.Seed != 0 {
		return p.Seed
	}
	return harborSceneHash(p.Job + "|" + strconv.Itoa(p.Rank))
}

func harborScenePick(p harborPlayer, s harborState, region int) harborSceneEvent {
	if region < 0 || region >= len(harborRegions) || len(harborRegions[region].Events) == 0 {
		return harborSceneEvent{
			Title: "雾港静潮",
			Scene: "雾贴着栈桥缓缓铺开，远处的灯号引你辨认下一处泊位。",
			Choices: [2]harborSceneChoice{
				{Name: "循灯", Tag: "lamp", Gain: "稳妥航线", Risk: "行程稍缓", Outcome: "你循着灯号穿过雾幕，港路在脚下重新清晰。", Oil: -1},
				{Name: "听潮", Tag: "fast", Gain: "捷径线索", Risk: "暗礁难辨", Outcome: "你贴着潮声找出一道窄道，记下隐秘的水纹。", Cargo: 1},
			},
		}
	}
	events := harborRegions[region].Events
	seed := harborSceneSeed(p)
	x := seed ^ uint64(p.Runs+1)*0x9e3779b97f4a7c15
	x ^= uint64(p.Step+1) * 0xbf58476d1ce4e5b9
	x ^= uint64(region+1) * 0x94d049bb133111eb
	idx := int(x%uint64(len(events))) + harborSceneJobIndex(p.Job) + p.Runs
	idx += int((s.Light + s.Relay) % len(events))
	idx %= len(events)
	return events[idx]
}

func harborSceneHiddenReady(p harborPlayer, s harborState, region int) bool {
	switch p.Job {
	case "灯师":
		return (p.Rank >= 2 && s.Light >= 2) ||
			(p.Runs >= 1 && s.Light >= 1) ||
			harborSceneLogHas(p, "暗灯", "无灯海门", "沉钟")
	case "信使":
		return (p.Rank >= 2 && s.Relay >= 2) ||
			(p.Runs >= 1 && s.Relay >= 1) ||
			harborSceneLogHas(p, "旧邮路", "断代航图", "接力")
	case "潜客":
		return (p.Cargo >= 2 && (p.Rank >= 2 || s.Relay >= 2)) ||
			(p.Runs >= 2 && p.Cargo >= 1) ||
			harborSceneLogHas(p, "暗渠", "潮下", "封蜡")
	default:
		return p.Rank >= 4 && s.Light+s.Relay >= 6
	}
}

func harborSceneHiddenChoice(p harborPlayer, region int) harborSceneChoice {
	mark := harborSceneRegionMarks[(region+len(harborSceneRegionMarks))%len(harborSceneRegionMarks)]
	if region >= 0 && region < len(harborRegions) {
		mark = harborRegions[region].Mark
	}
	switch p.Job {
	case "信使":
		return harborSceneChoice{
			Name: "旧邮路捷径", Tag: "hidden-fast",
			Gain:    "旧邮路暗号与「" + mark + "」",
			Risk:    "漏送一班船会折损信用",
			Outcome: "你翻过蜡封背面的旧邮路暗号，潮巷尽头的门应声而开，一箱无人认领的货随你登舟，断代航图补上了新墨。",
			Oil:     -1, Cargo: 2,
		}
	case "潜客":
		return harborSceneChoice{
			Name: "潮下暗渠", Tag: "hidden-deep",
			Gain:    "潮下暗渠与双份封存货",
			Risk:    "重货压舱，回程转向迟缓",
			Outcome: "你撬开潮下暗渠的铜栅，海水把两箱封蜡货轻轻推来，也把沉钟的低鸣送进舱底。",
			Oil:     -1, Cargo: 2,
		}
	default:
		return harborSceneChoice{
			Name: "暗灯密约", Tag: "hidden-lamp",
			Gain:    "无灯海门坐标与补给箱",
			Risk:    "停灯片刻会削弱港中声望",
			Outcome: "你以三短一长叩响暗灯，海雾退出一道无人知晓的水门，补给箱沿着微光滑入货舱，无灯海门在你身后悄然合拢。",
			Oil:     0, Cargo: 2,
		}
	}
}

func harborSceneOption(c harborSceneChoice, number int) string {
	cost := harborSceneDeltaList(true, c.Oil, c.Cargo)
	gainParts := []string{}
	resGain := harborSceneDeltaList(false, c.Oil, c.Cargo)
	if resGain != "" {
		gainParts = append(gainParts, resGain)
	}
	if c.Gain != "" {
		gainParts = append(gainParts, c.Gain)
	}
	if len(gainParts) == 0 {
		gainParts = append(gainParts, "珍贵见闻")
	}
	text := fmt.Sprintf("选项 %d｜%s\n消耗：%s\n收益：%s\n风险：%s",
		number, c.Name, cost, strings.Join(gainParts, "，"), c.Risk)
	if c.Note != "" {
		text += "\n变数：" + c.Note
	}
	return text
}

func harborSceneDeltaList(cost bool, oil, cargo int) string {
	parts := make([]string, 0, 2)
	if cost {
		if oil < 0 {
			parts = append(parts, "灯油 "+strconv.Itoa(oil))
		}
		if cargo < 0 {
			parts = append(parts, "货舱 "+strconv.Itoa(cargo))
		}
		if len(parts) == 0 {
			return "不动用灯油与货舱"
		}
		return strings.Join(parts, "，")
	}
	if oil > 0 {
		parts = append(parts, "灯油 +"+strconv.Itoa(oil))
	}
	if cargo > 0 {
		parts = append(parts, "货舱 +"+strconv.Itoa(cargo))
	}
	return strings.Join(parts, "，")
}

func harborScenePreview(p harborPlayer, s harborState, region int, ev harborSceneEvent, one, two harborSceneChoice, compact bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "【雾港·%s｜第 %d/6 程｜%s】\n", harborSceneRegionName(region), p.Step+1, harborSceneHeader(p))
	b.WriteString(harborSceneLead(p))
	b.WriteString(harborSceneNarrative(ev, compact))
	b.WriteByte('\n')
	if world := harborSceneWorldLine(p, s, compact); world != "" {
		b.WriteString(world)
		b.WriteByte('\n')
	}
	if echo := harborSceneEcho(p, compact); echo != "" {
		b.WriteString(echo)
		b.WriteByte('\n')
	}
	b.WriteString(harborSceneOption(one, 1))
	b.WriteByte('\n')
	b.WriteString(harborSceneOption(two, 2))
	b.WriteString("\n下一步：发送 1 或 2 执行所选航案。")
	return b.String()
}

func harborSceneExecution(p harborPlayer, s harborState, region int, chosen harborSceneChoice, number int) string {
	compact := harborSceneCompact(p)
	var b strings.Builder
	fmt.Fprintf(&b, "【雾港·%s｜第 %d/6 程结卷｜%s】\n", harborSceneRegionName(region), p.Step+1, harborSceneHeader(p))
	if !compact {
		b.WriteString(harborSceneLead(p))
	}
	fmt.Fprintf(&b, "选择 %d｜%s\n%s", number, chosen.Name, chosen.Outcome)
	if chosen.Note != "" {
		b.WriteString(" ")
		b.WriteString(chosen.Note)
	}
	fmt.Fprintf(&b, "\n结算：灯油 %s，货舱 %s。",
		harborSceneSigned(chosen.Oil), harborSceneSigned(chosen.Cargo))
	if chosen.Oil < 0 || chosen.Cargo < 0 {
		b.WriteString("风险已计入，航行将据此改变。")
	}
	if p.Step+1 >= harborSceneSteps {
		b.WriteString("\n六程已尽，回港结算结局。下一步：发送 #回顾 或 #档案 查看本次航程。")
	} else {
		b.WriteString("\n下一程将循此选择回响。发送 0 预览，或发送 1/2 继续。")
	}
	return b.String()
}

func harborSceneHeader(p harborPlayer) string {
	theme := p.Theme
	switch theme {
	case "夜蓝", "琥珀", "极简", "详细":
	default:
		theme = "夜蓝"
	}
	job := p.Job
	if job == "" {
		job = "旅人"
	}
	suffix := ""
	if p.Brief {
		suffix = "·简"
	}
	return job + "｜" + theme + suffix
}

func harborSceneCompact(p harborPlayer) bool {
	return p.Brief || p.Theme == "极简"
}

func harborSceneLead(p harborPlayer) string {
	if harborSceneCompact(p) {
		return ""
	}
	switch p.Theme {
	case "琥珀":
		return "琥珀灯影烘暖湿石，港口在暮潮里低声翻页。"
	case "详细":
		return "潮雾、铁锈与盐粒一同落进灯影，每块石阶都藏着旧航线的回声。"
	default:
		return "夜蓝潮雾漫过石阶，灯火像沉在水底的星。"
	}
}

func harborSceneNarrative(ev harborSceneEvent, compact bool) string {
	if !compact {
		return ev.Title + "。" + ev.Scene
	}
	return ev.Title + "。" + harborSceneFirstSentence(ev.Scene)
}

func harborSceneFirstSentence(text string) string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\n", " "))
	if idx := strings.Index(text, "。"); idx >= 0 && idx+len("。") <= len(text) {
		return text[:idx+len("。")]
	}
	if utf8.RuneCountInString(text) > 42 {
		r := []rune(text)
		return string(r[:42]) + "。"
	}
	return text
}

func harborSceneSigned(v int) string {
	if v > 0 {
		return "+" + strconv.Itoa(v)
	}
	return strconv.Itoa(v)
}

func harborSceneRegionName(region int) string {
	if region >= 0 && region < len(harborRegions) {
		return harborRegions[region].Name
	}
	return "未知泊位"
}

func harborSceneLogHas(p harborPlayer, words ...string) bool {
	for _, entry := range p.Log {
		for _, word := range words {
			if word != "" && strings.Contains(entry, word) {
				return true
			}
		}
	}
	return false
}

func harborSceneEcho(p harborPlayer, compact bool) string {
	if len(p.Log) == 0 {
		return ""
	}
	raw := strings.TrimSpace(strings.ReplaceAll(p.Log[len(p.Log)-1], "\n", " "))
	if raw == "" {
		return ""
	}
	r := []rune(raw)
	limit := 28
	if compact {
		limit = 16
	}
	if len(r) > limit {
		raw = string(r[:limit]) + "…"
	}
	return "回响：" + raw
}

func harborSceneClamp(v int) int {
	if v < -2 {
		return -2
	}
	if v > 2 {
		return 2
	}
	return v
}

func harborSceneTune(c harborSceneChoice, p harborPlayer, s harborState, region, number int) harborSceneChoice {
	addNote := func(note string) {
		if note == "" {
			return
		}
		if c.Note == "" {
			c.Note = note
		} else if !strings.Contains(c.Note, note) {
			c.Note += " " + note
		}
	}
	if p.Oil <= 2 && c.Oil < 0 {
		c.Oil++
		c.Cargo--
		addNote("油舱告急，改押一件货换灯，少耗一油。")
	}
	if number == 1 && p.Cargo >= 3 {
		c.Name = "清关轻载·" + c.Name
		c.Cargo--
		c.Oil++
		addNote("重货清关，卸一货换一油。")
	} else if number == 2 && p.Cargo >= 3 {
		c.Risk += "，满载易遭港务抽检"
	}
	switch p.Job {
	case "灯师":
		if strings.Contains(c.Tag, "lamp") && (s.Light >= 1 || p.Rank >= 1) {
			c.Oil++
			addNote("灯师熟门熟路，少耗一油。")
		}
	case "信使":
		if strings.Contains(c.Tag, "fast") {
			c.Cargo++
			addNote("信使顺路替港人捎货，多得一件。")
		}
	case "潜客":
		if strings.Contains(c.Tag, "deep") {
			c.Cargo++
			addNote("潜客识水路，多捞一件暗货。")
		} else if strings.Contains(c.Tag, "risk") && c.Cargo < 0 {
			c.Cargo++
			addNote("潜客卸去一件压舱，损失减轻。")
		}
	}
	if s.Light >= 3 && (region == 1 || region == 5) && strings.Contains(c.Tag, "lamp") {
		c.Oil++
		addNote("长明灯塔照路，续航加一。")
	}
	if s.Relay >= 3 && (region == 2 || region == 4) && number == 1 && c.Cargo <= 0 {
		c.Cargo++
		addNote("接力船网补来一件急货。")
	}
	c.Oil = harborSceneClamp(c.Oil)
	c.Cargo = harborSceneClamp(c.Cargo)
	if c.Oil > 0 && strings.Contains(c.Gain, "灯油") {
		c.Gain = strings.ReplaceAll(c.Gain, "灯油", "续航")
	}
	return c
}

func harborSceneWorldLine(p harborPlayer, s harborState, compact bool) string {
	parts := make([]string, 0, 4)
	switch {
	case s.Light >= 4:
		parts = append(parts, "塔灯如昼，长光切开了雾幕")
	case s.Light <= 1:
		parts = append(parts, "灯塔只余一粒微光")
	}
	switch {
	case s.Relay >= 4:
		parts = append(parts, "接力船灯首尾相接")
	case s.Relay <= 1:
		parts = append(parts, "补给线断续，咳出旧雾")
	}
	switch {
	case p.Oil <= 2:
		parts = append(parts, "油舱探底")
	case p.Cargo >= 3:
		parts = append(parts, "满舱货物压低了水线")
	case p.Rank >= 3:
		parts = append(parts, "港务吏向你的船票欠身")
	}
	if compact {
		if len(parts) == 0 {
			return ""
		}
		return "航况：" + strings.Join(parts, "，") + "。"
	}
	if len(parts) == 0 {
		parts = append(parts, "潮位平稳，雾中灯号尚可辨认")
	}
	res := fmt.Sprintf("航况：灯油 %d，货舱 %d，等级 %d，塔光 %d，接力 %d。",
		p.Oil, p.Cargo, p.Rank, s.Light, s.Relay)
	if len(parts) > 0 {
		res += "\n潮讯：" + strings.Join(parts, "，") + "。"
	}
	return res
}

func harborSceneAtEnd(p harborPlayer, s harborState, choice int) string {
	text := harborEnding(p, s)
	if choice == 0 || choice == 1 || choice == 2 {
		return "六程已经结算，无须继续选择。\n" + text
	}
	return text
}

func harborScene(p harborPlayer, s harborState, choice int) (text string, oilDelta, cargoDelta int) {
	if p.Step >= harborSceneSteps {
		return harborSceneAtEnd(p, s, choice), 0, 0
	}
	if p.Step < 0 {
		p.Step = 0
	}
	region := p.Step % len(harborRegions)
	ev := harborScenePick(p, s, region)
	one := harborSceneTune(ev.Choices[0], p, s, region, 1)
	two := harborSceneTune(ev.Choices[1], p, s, region, 2)
	if harborSceneHiddenReady(p, s, region) {
		two = harborSceneTune(harborSceneHiddenChoice(p, region), p, s, region, 2)
	}
	compact := harborSceneCompact(p)
	if choice != 1 && choice != 2 {
		return harborScenePreview(p, s, region, ev, one, two, compact), 0, 0
	}
	chosen := one
	if choice == 2 {
		chosen = two
	}
	return harborSceneExecution(p, s, region, chosen, choice), chosen.Oil, chosen.Cargo
}
