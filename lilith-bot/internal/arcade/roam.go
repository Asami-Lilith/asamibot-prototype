package arcade

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

const (
	roamVersion       = 1
	roamJourneySecond = int64(6 * 60 * 60)
	roamOwnerGrace    = int64(30 * 60)
	roamMaxCount      = 99
	roamRouteTotal    = 3
	roamPackTotal     = 3
	roamPlaceTotal    = 6
)

type roamChoice struct {
	Name string
	Verb string
}

type roamPlace struct {
	Name, Item, Launch, Early, Mid, Late, Carry string
}

type roamStamp struct {
	Place int `json:"p"`
	Count int `json:"c"`
}

type roamState struct {
	Version int         `json:"v"`
	Active  bool        `json:"a,omitempty"`
	Owner   uint64      `json:"o,omitempty"`
	Start   int64       `json:"s,omitempty"`
	Route   int         `json:"r,omitempty"`
	Pack    int         `json:"k,omitempty"`
	Dest    int         `json:"d,omitempty"`
	Last    int         `json:"l,omitempty"`
	Stamps  []roamStamp `json:"m,omitempty"`
}

func roamRoutes() [roamRouteTotal]roamChoice {
	return [roamRouteTotal]roamChoice{
		{"沿河", "沿河慢行"}, {"登高", "向高处走"}, {"穿夜", "循着晚灯穿夜"},
	}
}

func roamPacks() [roamPackTotal]roamChoice {
	return [roamPackTotal]roamChoice{
		{"纸伞", "带上纸伞"}, {"糖罐", "揣好糖罐"}, {"旧票", "收好旧票"},
	}
}

func roamRouteAt(i int) roamChoice { return roamRoutes()[i] }
func roamPackAt(i int) roamChoice  { return roamPacks()[i] }

func roamPlaceAt(i int) roamPlace {
	switch i {
	case 0:
		return roamPlace{"云鲸观测站", "鲸息玻璃片",
			"列车在云上停稳，透明的鲸群正从观测窗外缓缓游过。",
			"观测镜里浮起一圈蓝色潮声，云鲸换了口气。",
			"鲸群绕过风向标，把一小片星屑拍在窗沿。",
			"远方传来回航铃，云鲸驮着暮色掠过头顶。",
			"鲸息玻璃片在行囊里映出一小片海。"}
	case 1:
		return roamPlace{"倒行车站", "逆时针车票",
			"站牌上的字从右往左亮起，列车踏着昨天的轨道进站。",
			"检票员把钟表倒拨一格，月台飘起刚烤好的面包香。",
			"车窗外的雨从地面升回云里，汽笛轻轻收拢。",
			"列车把清晨送回站台，门缝里露出一线返程灯。",
			"逆时针车票在夹层里悄悄倒走半格。"}
	case 2:
		return roamPlace{"旧磁带港", "潮声磁带",
			"磁带缠成的栈桥伸进暮色，货船正播放海浪的 B 面。",
			"吊机吊起一段副歌，海鸥跟着节拍落在缆绳上。",
			"潮水把磁粉洗成金色，远处的汽笛缓慢转弯。",
			"港口录下最后一声浪，磁带卷轴开始倒回。",
			"潮声磁带贴着箱壁，轻轻哼起 B 面。"}
	case 3:
		return roamPlace{"雾灯图书馆", "空白借书签",
			"一排雾灯悬在书架间，翻页声像潮水从走廊里退远。",
			"有本书把借阅者读到一半，书脊里掉出一小片晨雾。",
			"馆员点亮最暗的一格，许多故事同时睁开眼。",
			"闭馆铃在雾里荡开，那枚书签自己夹进了行囊。",
			"空白借书签上，不知何时多了一行雾字。"}
	case 4:
		return roamPlace{"盐月集市", "月盐糖",
			"摊位把月相摆成细盐，风一吹，整条街亮起淡淡的银边。",
			"摊主称了一勺新月，纸袋里沙沙落下细小的潮声。",
			"灯笼换成满月，糖霜在旧秤上堆出一座小山。",
			"集市收拢最后一片月色，猫把甜味装进箱底。",
			"月盐糖把行囊染成微咸的月色。"}
	default:
		return roamPlace{"星屑邮局", "未寄星戳",
			"邮筒藏在屋顶的银河旁，每一封信都寄往还没到来的清晨。",
			"柜台滚下一枚星形邮戳，地址栏写着明晚的风向。",
			"分拣员把星座装进麻袋，窗外有一颗星准点亮起。",
			"末班邮车拖走一条光轨，猫替明天盖好回执。",
			"未寄星戳在封口处闪了一下，像还有一句话没寄出。"}
	}
}

func roamFresh() roamState {
	return roamState{Version: roamVersion}
}

func roamActor(user string) uint64 {
	id := seed("roam", user)
	if id == 0 {
		return 1
	}
	return id
}

func roamValid(s roamState, now time.Time) bool {
	if s.Version != roamVersion || len(s.Stamps) > roamPlaceTotal ||
		s.Last < 0 || s.Last > roamPlaceTotal {
		return false
	}
	var seen uint
	for _, stamp := range s.Stamps {
		if stamp.Place < 0 || stamp.Place >= roamPlaceTotal ||
			stamp.Count < 1 || stamp.Count > roamMaxCount ||
			seen&(1<<uint(stamp.Place)) != 0 {
			return false
		}
		seen |= 1 << uint(stamp.Place)
	}
	if s.Last > 0 && seen&(1<<uint(s.Last-1)) == 0 {
		return false
	}
	if !s.Active {
		return s.Owner == 0 && s.Start == 0 && s.Route == 0 && s.Pack == 0 && s.Dest == 0
	}
	if s.Owner == 0 || s.Start < 0 ||
		s.Route < 0 || s.Route >= roamRouteTotal ||
		s.Pack < 0 || s.Pack >= roamPackTotal ||
		s.Dest < 0 || s.Dest >= roamPlaceTotal {
		return false
	}
	if !now.IsZero() && s.Start-now.Unix() > 24*60*60 {
		return false
	}
	return true
}

func roamLoad(raw json.RawMessage, now time.Time) (roamState, bool) {
	if len(raw) == 0 || strings.TrimSpace(string(raw)) == "null" {
		return roamFresh(), false
	}
	s := roamFresh()
	if err := json.Unmarshal(raw, &s); err != nil || !roamValid(s, now) {
		return roamFresh(), true
	}
	return s, false
}

func roamTrueElapsed(s roamState, now time.Time) int64 {
	if now.IsZero() || s.Start < 0 {
		return 0
	}
	delta := now.Unix() - s.Start
	if delta <= 0 {
		return 0
	}
	return delta
}

func roamElapsed(s roamState, now time.Time) int64 {
	delta := roamTrueElapsed(s, now)
	if delta >= roamJourneySecond {
		return roamJourneySecond
	}
	return delta
}

func roamDuration(sec int64) string {
	if sec < 60 {
		return "刚启程"
	}
	minute := sec / 60
	if minute < 60 {
		return "已行" + strconv.FormatInt(minute, 10) + "分"
	}
	return "已行" + strconv.FormatInt(minute/60, 10) + "时" +
		strconv.FormatInt(minute%60, 10) + "分"
}

func roamStageLine(p roamPlace, sec int64) string {
	switch {
	case sec < 60:
		return p.Launch
	case sec < 15*60:
		return p.Early
	case sec < 2*60*60:
		return p.Mid
	default:
		return p.Late
	}
}

func roamPick(word string, list []roamChoice) (int, bool) {
	if n, err := strconv.Atoi(word); err == nil {
		if n >= 1 && n <= len(list) {
			return n - 1, true
		}
		return 0, false
	}
	for i := range list {
		if list[i].Name == word {
			return i, true
		}
	}
	return 0, false
}

func roamCount(s roamState, place int) int {
	for _, stamp := range s.Stamps {
		if stamp.Place == place {
			return stamp.Count
		}
	}
	return 0
}

func roamUsage() string {
	return "没听懂这一步。\n路线：1沿河 2登高 3穿夜；打包：1纸伞 2糖罐 3旧票。\n下一步：发送 #猫旅 出发 沿河 纸伞。"
}

func roamIdle(s roamState) string {
	lead := "猫正趴在门廊的旅行箱上，等你替它选一条路。"
	if len(s.Stamps) > 0 {
		lead = "猫已回到门廊，行囊里还留着远方的余温。"
	}
	return lead + "\n路线：1沿河 2登高 3穿夜；打包：1纸伞 2糖罐 3旧票。\n下一步：发送 #猫旅 出发 沿河 纸伞，或 #旅册 翻收藏。"
}

func roamStartText(s roamState, user string, route, pack int) string {
	p := roamPlaceAt(s.Dest)
	var b strings.Builder
	b.WriteString(alias(user))
	b.WriteString("替猫扣好旅行箱：")
	b.WriteString(roamRouteAt(route).Verb)
	b.WriteString("，")
	b.WriteString(roamPackAt(pack).Verb)
	b.WriteString("。\n目的地：")
	b.WriteString(p.Name)
	b.WriteString("\n")
	b.WriteString(p.Launch)
	b.WriteString("\n")
	if s.Last > 0 {
		b.WriteString(roamPlaceAt(s.Last - 1).Carry)
		b.WriteString("\n")
	}
	b.WriteString("下一步：数分钟后发送 #猫旅 查看。")
	return b.String()
}

func roamLaunch(s *roamState, args []string, user string, now time.Time) (string, bool) {
	if len(args) != 0 && len(args) != 2 {
		return roamUsage(), false
	}
	if s.Active {
		if roamElapsed(*s, now) >= roamJourneySecond {
			return "猫已归来，先把这次的纪念物接回家。\n下一步：发送 #猫旅 接回 收下印章。", false
		}
		return "猫还在路上，一趟归来后再出发。\n下一步：发送 #猫旅 查看 它的近况。", false
	}
	owner := roamActor(user)
	routes, packs := roamRoutes(), roamPacks()
	route := int(owner % uint64(len(routes)))
	pack := int((owner >> 17) % uint64(len(packs)))
	if len(args) == 2 {
		var ok bool
		route, ok = roamPick(args[0], routes[:])
		if !ok {
			return roamUsage(), false
		}
		pack, ok = roamPick(args[1], packs[:])
		if !ok {
			return roamUsage(), false
		}
	}
	stamps := append([]roamStamp(nil), s.Stamps...)
	*s = roamState{
		Version: roamVersion, Active: true, Owner: owner,
		Start: now.Unix(), Route: route, Pack: pack,
		Dest: (route*2 + pack) % roamPlaceTotal,
		Last: s.Last, Stamps: stamps,
	}
	return roamStartText(*s, user, route, pack), true
}

func roamView(s roamState, now time.Time) string {
	if !s.Active {
		return roamIdle(s)
	}
	sec := roamElapsed(s, now)
	p := roamPlaceAt(s.Dest)
	if sec >= roamJourneySecond {
		return "猫已从" + p.Name + "归来，带回" + p.Item +
			"。\n出发者优先接回30分钟，超时后同伴也能接回。\n下一步：发送 #猫旅 接回 收下印章。"
	}
	return "猫在去" + p.Name + "的路上｜路线「" + roamRouteAt(s.Route).Name +
		"」｜打包「" + roamPackAt(s.Pack).Name + "」｜" + roamDuration(sec) + "\n" +
		roamStageLine(p, sec) + "\n下一步：稍后发送 #猫旅 查看；归航后发送 #猫旅 接回。"
}

func roamCollect(s *roamState, user string, now time.Time) (string, bool) {
	if !s.Active {
		return roamIdle(*s), false
	}
	sec := roamTrueElapsed(*s, now)
	p := roamPlaceAt(s.Dest)
	if sec < roamJourneySecond {
		return "猫还在" + p.Name + "，" + roamDuration(sec) + "。\n" +
			roamStageLine(p, sec) + "\n下一步：稍后再发送 #猫旅 接回。", false
	}
	if s.Owner != roamActor(user) && sec < roamJourneySecond+roamOwnerGrace {
		return "猫刚归来，先给出发者留30分钟接回。\n下一步：稍后发送 #猫旅 接回，或 #猫旅 查看。", false
	}
	count := 1
	found := false
	for i := range s.Stamps {
		if s.Stamps[i].Place == s.Dest {
			count = s.Stamps[i].Count + 1
			if count > roamMaxCount {
				count = roamMaxCount
			}
			s.Stamps[i].Count = count
			found = true
			break
		}
	}
	if !found {
		s.Stamps = append(s.Stamps, roamStamp{Place: s.Dest, Count: 1})
	}
	s.Last = s.Dest + 1
	s.Active, s.Owner, s.Start, s.Route, s.Pack, s.Dest = false, 0, 0, 0, 0, 0
	seal := p.Name + "的印章第一次落进旅册。"
	if count > 1 {
		seal = p.Name + "的印章再添一道，累计" + strconv.Itoa(count) + "次。"
	}
	return "猫踩着晨雾回来，把" + p.Item + "放进你手里。\n" + seal +
		"\n下一步：发送 #旅册 翻收藏，或 #猫旅 出发 再走一程。", true
}

func roamBook(s roamState) string {
	var b strings.Builder
	b.WriteString("旅册｜已盖章")
	b.WriteString(strconv.Itoa(len(s.Stamps)))
	b.WriteString("/")
	b.WriteString(strconv.Itoa(roamPlaceTotal))
	b.WriteString("\n")
	for i := 0; i < roamPlaceTotal; i++ {
		p := roamPlaceAt(i)
		count := roamCount(s, i)
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteString(".")
		b.WriteString(p.Name)
		b.WriteString("｜")
		if count > 0 {
			b.WriteString(p.Item)
			b.WriteString("｜")
			b.WriteString(strconv.Itoa(count))
			b.WriteString("次\n")
		} else {
			b.WriteString("未盖章\n")
		}
	}
	if len(s.Stamps) == roamPlaceTotal {
		b.WriteString("六枚印章齐全，旧故事已连成一条远路。\n")
	}
	if s.Active {
		b.WriteString("下一步：发送 #猫旅 查看，归航后接回。")
	} else {
		b.WriteString("下一步：发送 #猫旅 出发 沿河 纸伞，再去一站。")
	}
	return b.String()
}

func roam(in Input) Result {
	now := arcadeNow(in.Now)
	s, repaired := roamLoad(in.State, now)
	fields := strings.Fields(in.Args)
	text := roamUsage()
	save := false
	switch strings.TrimSpace(in.Command) {
	case "猫旅":
		if len(fields) == 0 {
			text = roamView(s, now)
			break
		}
		switch fields[0] {
		case "查看":
			if len(fields) == 1 {
				text = roamView(s, now)
			}
		case "出发":
			text, save = roamLaunch(&s, fields[1:], in.User, now)
		case "接回":
			if len(fields) == 1 {
				text, save = roamCollect(&s, in.User, now)
			}
		}
	case "旅册":
		if len(fields) == 0 || (len(fields) == 1 && fields[0] == "翻收藏") {
			text = roamBook(s)
		} else {
			text = "旅册只需单独翻看。\n下一步：发送 #旅册 翻收藏。"
		}
	}
	res := Result{Text: text}
	if save || repaired {
		res.State = s
	}
	return res
}

func roamBrief(raw json.RawMessage, now time.Time) string {
	if len(raw) == 0 || len(raw) > arcadeMaxStateBytes {
		return ""
	}
	s, repaired := roamLoad(raw, now)
	if repaired {
		return ""
	}
	if s.Active {
		p := roamPlaceAt(s.Dest)
		sec := roamElapsed(s, now)
		switch {
		case sec >= roamJourneySecond:
			return "猫旅：" + p.Name + "已归航"
		case sec < 60:
			return "猫旅：" + p.Name + "刚启程"
		default:
			minute := sec / 60
			if minute < 60 {
				return "猫旅：" + p.Name + "行" + strconv.FormatInt(minute, 10) + "分"
			}
			return "猫旅：" + p.Name + "行" + strconv.FormatInt(minute/60, 10) + "时"
		}
	}
	if len(s.Stamps) == 0 {
		return ""
	}
	if len(s.Stamps) == roamPlaceTotal {
		return "猫旅：六站印章已集齐"
	}
	return "猫旅：已盖" + strconv.Itoa(len(s.Stamps)) + "枚章，待再出发"
}
