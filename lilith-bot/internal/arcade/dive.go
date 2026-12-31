package arcade

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

const (
	diveVersion, diveMaxDepth, diveMaxOxy, diveMaxHull, diveMaxCrew = 1, 150, 100, 3, 8
	diveTimeout                                                     = 15 * time.Minute
)

type diveState struct {
	Version                                     int
	Updated                                     int64
	Active                                      bool
	Oxy, Hull, Depth, Turn, Score, Cargo, Event int
	Seed, LastKey                               uint64
	Members                                     map[string]int
	LastReply                                   string
}

type diveEvent struct {
	Name, Text, SafeWin, BoldWin, BoldLose string
	Oxy, Score                             [3]int
	Chance                                 int
}

var diveEvents = []diveEvent{
	{"水母灯潮", "蓝光封住航槽。稳：耗氧7，得4分；搏：耗氧1，55%得16分，失败艇体-1。", "避开光带，耗氧7，+4分", "抢过光潮，耗氧1，+16分", "被触手缠住，艇体-1", [3]int{-7, -1, -1}, [3]int{4, 16, 0}, 55},
	{"沉默救生舱", "沙下舱门低鸣。稳：耗氧4，得3分；搏：耗氧7，50%得20分，失败艇体-1。", "标下坐标，耗氧4，+3分", "撬开舱门，耗氧7，+20分", "舱锁反噬，艇体-1", [3]int{-4, -7, -7}, [3]int{3, 20, 0}, 50},
	{"热泉喷口", "暖流托住艇身。稳：回氧6；搏：耗氧2，50%得18分，失败艇体-1。", "借流回氧6", "抓住矿脉，耗氧2，+18分", "喷口突沸，艇体-1", [3]int{6, -2, -2}, [3]int{0, 18, 0}, 50},
	{"巨影迁徙", "庞大身影横越探照灯。稳：耗氧6，得5分；搏：耗氧2，40%得24分，失败艇体-1且耗氧5。", "静默避让，耗氧6，+5分", "尾随拾遗，耗氧2，+24分", "被尾流掀翻，艇体-1，耗氧5", [3]int{-6, -2, -7}, [3]int{5, 24, 0}, 40},
	{"气泡迷宫", "气泡遮住声呐。稳：耗氧5，得4分；搏：回氧4，55%得14分，失败艇体-1且耗氧4。", "绕行测线，耗氧5，+4分", "借泡上浮，回氧4，+14分", "气泡破裂，艇体-1，耗氧4", [3]int{-5, 4, -4}, [3]int{4, 14, 0}, 55},
}

var diveSceneText = []string{"推进器切开暗流，探照灯扫过未知海床。", "潜水钟缓缓下沉，声呐捕到几粒金属回波。", "船壳外掠过成群银鳞，深度表又跳了一格。", "淡蓝海雪退向身后，压力灯静静亮起。"}
var diveLoot = []string{"琉璃海螺", "沉船银币", "星纹陶片", "黑曜矿核", "珊瑚玉枝", "深海珍珠"}
var diveHelpText = "【深潜】多人共用一艘船，氧气与积分实时共享。\n开始｜下潜｜打捞｜上浮｜状态｜帮助，前面加 #深潜。\n事件用“稳”求安全，用“搏”争高分；下潜、打捞可能触发。\n返航前看状态里的上浮耗氧；最多8人接力，15分钟无行动自动收队。\n下一步：#深潜 开始"
var diveChoiceMap = map[string]int{"稳": 1, "保守": 1, "绕": 1, "1": 1, "选1": 1, "搏": 2, "冒险": 2, "冲": 2, "2": 2, "选2": 2}
var diveNextTexts = []string{"#深潜 下潜", "#深潜 打捞 / 下潜 / 上浮", "#深潜 稳 或 #深潜 搏 处理事件"}

func diveWho(user string) string { return strconv.FormatUint(seed("dive-member-v1", user), 16) }
func diveKey(key string) uint64  { return seed("dive-key-v1", key) }
func diveFresh() diveState       { return diveState{Version: diveVersion, Members: make(map[string]int)} }

func diveLoad(raw json.RawMessage) (diveState, bool) {
	s, t := diveFresh(), strings.TrimSpace(string(raw))
	if t == "" || t == "null" {
		return s, false
	}
	if json.Unmarshal(raw, &s) != nil || s.Version != diveVersion {
		return diveFresh(), true
	}
	if s.Oxy < 0 || s.Oxy > diveMaxOxy || s.Hull < 0 || s.Hull > diveMaxHull || s.Depth < 0 || s.Depth > diveMaxDepth || s.Score < 0 || s.Score > 1000000 || s.Cargo < 0 || s.Cargo > 500 || s.Turn < 0 || s.Turn > 100000 || s.Event < 0 || s.Event > len(diveEvents) || s.Updated < 0 || s.Members == nil || len(s.Members) > diveMaxCrew || (s.Active && (s.Oxy == 0 || s.Hull == 0 || s.Updated == 0)) || len(s.LastReply) > 1800 {
		return diveFresh(), true
	}
	return s, false
}

func diveNormalize(in Input) (string, string) {
	cmd, args := strings.ToLower(strings.TrimSpace(in.Command)), strings.ToLower(strings.TrimSpace(in.Args))
	if cmd != "深潜" {
		return cmd, args
	}
	p := strings.Fields(args)
	if len(p) == 0 {
		return "帮助", ""
	}
	return p[0], strings.Join(p[1:], " ")
}

func diveChoice(cmd, args string) int {
	a, b := diveChoiceMap[cmd], diveChoiceMap[strings.Fields(args + " x")[0]]
	return [...]int{b, a}[min(1, a)]
}

func diveRemember(s diveState, in Input, text string) Result {
	s.LastKey, s.LastReply = diveKey(in.Key), text
	return Result{Text: text, State: s}
}

func diveProgressReply(s diveState, now time.Time, in Input, text string) Result {
	s.Updated = now.Unix()
	return diveRemember(s, in, text)
}

func diveTouch(s *diveState, in Input) {
	uid := diveWho(in.User)
	if _, ok := s.Members[uid]; ok || len(s.Members) < diveMaxCrew {
		s.Members[uid]++
	}
}

func diveRoll(s diveState, in Input, salt string) uint64 {
	return seed("dive-rng-v1", strconv.FormatUint(s.Seed, 10), strconv.Itoa(s.Turn), diveWho(in.User), salt)
}
func diveEventText(s diveState) string {
	return "【事件·" + diveEvents[s.Event-1].Name + "】" + diveEvents[s.Event-1].Text
}
func diveMaybeEvent(s *diveState, in Input, op string, pct uint64, next string) string {
	if er := diveRoll(*s, in, op); er%100 < pct {
		s.Event = 1 + int((er>>16)%uint64(len(diveEvents)))
		return "\n" + diveEventText(*s) + "\n下一步：#深潜 稳 或 #深潜 搏"
	}
	return "\n下一步：" + next
}

func diveNext(s diveState) string { return diveNextTexts[min(2, min(1, s.Event)*2+min(1, s.Depth))] }

func diveStatusText(s diveState) string {
	text := "【深潜】深度" + strconv.Itoa(s.Depth) + "米｜氧气" + strconv.Itoa(s.Oxy) + "/100｜艇体" + strconv.Itoa(s.Hull) + "/3｜积分" + strconv.Itoa(s.Score) + "｜宝物" + strconv.Itoa(s.Cargo) + "件｜接力" + strconv.Itoa(len(s.Members)) + "人\n上浮预估耗氧" + strconv.Itoa(7+s.Depth/7) + "。"
	if s.Event > 0 {
		return text + "\n" + diveEventText(s) + "\n下一步：#深潜 稳 或 #深潜 搏"
	}
	return text + "\n下一步：" + diveNext(s)
}

func diveStart(s diveState, now time.Time, in Input, prefix string) Result {
	if s.Active {
		return diveRemember(s, in, "本潜次尚在进行（深度"+strconv.Itoa(s.Depth)+"米，氧气"+strconv.Itoa(s.Oxy)+"）。\n下一步："+diveNext(s))
	}
	s = diveState{Version: diveVersion, Active: true, Oxy: diveMaxOxy, Hull: diveMaxHull, Seed: seed("dive-run-v1", in.Bot, in.Chat, strconv.FormatInt(now.UnixNano(), 10), diveWho(in.User), in.Key), Members: make(map[string]int)}
	diveTouch(&s, in)
	return diveProgressReply(s, now, in, prefix+"新潜次已开始，队长："+alias(in.User)+"。\n艇况：氧气100｜艇体3｜深度0米。\n下一步：#深潜 下潜\n提示：留意返航耗氧，事件由队员接力抉择。")
}

func diveEmergency(s diveState, now time.Time, in Input, before, cause string) Result {
	s.Active, s.Event, s.Score = false, 0, s.Score/2
	return diveProgressReply(s, now, in, before+"\n紧急上浮："+cause+"，半数积分丢失，结算积分"+strconv.Itoa(s.Score)+"。\n下一步：#深潜 开始")
}

func diveDescend(s diveState, now time.Time, in Input) Result {
	s.Turn++
	roll := diveRoll(s, in, "下潜-深度")
	s.Depth = min(diveMaxDepth, s.Depth+20+int(roll%14))
	cost := 6 + s.Depth/40
	s.Oxy = max(0, s.Oxy-cost)
	diveTouch(&s, in)
	text := "下潜至" + strconv.Itoa(s.Depth) + "米，耗氧" + strconv.Itoa(cost) + "。" + diveSceneText[int((roll>>16)%uint64(len(diveSceneText)))]
	if s.Oxy == 0 {
		return diveEmergency(s, now, in, text, "氧气耗尽")
	}
	text += diveMaybeEvent(&s, in, "下潜-事件", 45, "#深潜 打捞 / 继续下潜 / 上浮")
	return diveProgressReply(s, now, in, text)
}

func diveSalvage(s diveState, now time.Time, in Input) Result {
	if s.Depth < 20 {
		return diveRemember(s, in, "深度不足，海床还未进入打捞范围。\n下一步：#深潜 下潜")
	}
	s.Turn++
	roll := diveRoll(s, in, "打捞")
	cost, worth := 8+s.Depth/40, 8+s.Depth/10+int((roll>>8)%9)
	worth += 5 * (s.Depth / 100)
	s.Oxy = max(0, s.Oxy-cost)
	s.Score, s.Cargo = s.Score+worth, s.Cargo+1
	diveTouch(&s, in)
	text := "在" + strconv.Itoa(s.Depth) + "米打捞「" + diveLoot[int(roll%uint64(len(diveLoot)))] + "」，+" + strconv.Itoa(worth) + "分，耗氧" + strconv.Itoa(cost) + "。"
	if s.Oxy == 0 {
		return diveEmergency(s, now, in, text, "氧气耗尽")
	}
	text += diveMaybeEvent(&s, in, "打捞-事件", 32, "#深潜 打捞 / 下潜 / 上浮")
	return diveProgressReply(s, now, in, text)
}

func diveResolve(s diveState, now time.Time, in Input, bold bool) Result {
	e, roll, idx := diveEvents[s.Event-1], diveRoll(s, in, "事件-"+strconv.Itoa(s.Event)), 0
	if bold {
		idx = 1
		if roll%100 >= uint64(e.Chance) {
			idx = 2
		}
	}
	s.Turn++
	s.Oxy = min(diveMaxOxy, max(0, s.Oxy+e.Oxy[idx]))
	s.Score += e.Score[idx]
	s.Hull -= idx / 2
	s.Event = 0
	diveTouch(&s, in)
	choice := [...]string{"稳", "搏"}[min(1, idx)]
	text := "【事件·" + e.Name + "】" + alias(in.User) + "选择" + choice + "：" + [3]string{e.SafeWin, e.BoldWin, e.BoldLose}[idx] + "。"
	if s.Hull == 0 || s.Oxy == 0 {
		return diveEmergency(s, now, in, text, [...]string{"艇体失压", "氧气耗尽"}[min(1, s.Hull)])
	}
	return diveProgressReply(s, now, in, text+"\n下一步：#深潜 下潜 / 打捞 / 上浮")
}

func diveSurface(s diveState, now time.Time, in Input) Result {
	if s.Depth == 0 {
		return diveRemember(s, in, "仍在海面，尚未下潜。\n下一步：#深潜 下潜")
	}
	cost := 7 + s.Depth/7
	s.Turn++
	diveTouch(&s, in)
	if s.Oxy < cost {
		return diveEmergency(s, now, in, "上浮需耗氧"+strconv.Itoa(cost)+"，当前仅"+strconv.Itoa(s.Oxy)+"。", "氧气不足")
	}
	s.Oxy, s.Active, s.Event = s.Oxy-cost, false, 0
	return diveProgressReply(s, now, in, "成功上浮！结算：积分"+strconv.Itoa(s.Score)+"，宝物"+strconv.Itoa(s.Cargo)+"件，最深"+strconv.Itoa(s.Depth)+"米，接力"+strconv.Itoa(len(s.Members))+"人，余氧"+strconv.Itoa(s.Oxy)+"。\n下一步：#深潜 开始 再来一潜。")
}

func dive(in Input) Result {
	now := arcadeNow(in.Now)
	s, bad := diveLoad(in.State)
	cmd, args := diveNormalize(in)
	if in.Key != "" && s.LastKey == diveKey(in.Key) && s.LastReply != "" {
		return Result{Text: s.LastReply, State: s}
	}
	if cmd == "帮助" || cmd == "说明" || cmd == "玩法" || cmd == "help" || cmd == "?" {
		return diveRemember(s, in, diveHelpText)
	}
	start := cmd == "开始" || cmd == "出发" || cmd == "go"
	if bad && !start {
		return diveProgressReply(diveFresh(), now, in, "存档异常，已安全重置。\n下一步：#深潜 开始 开启新潜次。")
	}
	if expired := s.Active && s.Updated > 0 && now.Unix()-s.Updated > int64(diveTimeout/time.Second); expired {
		if start {
			return diveStart(diveFresh(), now, in, "上一潜已超时，已自动收队。\n")
		}
		s.Active, s.Event = false, 0
		return diveProgressReply(s, now, in, "上一潜已超时，打捞队自动撤离，结算积分"+strconv.Itoa(s.Score)+"。\n下一步：#深潜 开始")
	}
	if start {
		return diveStart(s, now, in, "")
	}
	if !s.Active {
		return diveRemember(diveFresh(), in, "当前没有进行中的潜次。\n下一步：#深潜 开始")
	}
	if choice := diveChoice(cmd, args); choice > 0 && s.Event > 0 {
		return diveResolve(s, now, in, choice == 2)
	}
	if s.Event > 0 && cmd != "状态" && cmd != "查看" && cmd != "情况" && cmd != "st" {
		return diveRemember(s, in, diveEventText(s)+"\n下一步：#深潜 稳 或 #深潜 搏")
	}
	switch cmd {
	case "下潜", "潜", "下":
		return diveDescend(s, now, in)
	case "打捞", "捞", "搜", "拾":
		return diveSalvage(s, now, in)
	case "上浮", "返航", "撤离", "走":
		return diveSurface(s, now, in)
	case "状态", "查看", "情况", "st":
		return diveRemember(s, in, diveStatusText(s))
	}
	return diveRemember(s, in, "未识别该操作。\n下一步：#深潜 帮助 查看玩法。")
}
