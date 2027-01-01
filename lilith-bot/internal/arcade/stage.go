package arcade

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	stageVersion  = 1
	stageDuration = 20 * time.Minute
	stageMaxFilms = 6
	stageMaxCast  = 12
	stageAliasMax = 1 << 15
)

type stageState struct {
	StageVersion  int         `json:"v"`
	StageNextPlay int         `json:"n,omitempty"`
	StageActive   *stageRun   `json:"a,omitempty"`
	StageFilms    []stageFilm `json:"f,omitempty"`
	StageHidden   uint8       `json:"h,omitempty"`
}

type stageRun struct {
	StagePlay     int         `json:"p"`
	StageAct      int         `json:"a"`
	StageRoute    []int       `json:"r,omitempty"`
	StageCast     []stageCast `json:"c,omitempty"`
	StageDeadline int64       `json:"d"`
}

type stageFilm struct {
	StagePlay   int         `json:"p"`
	StageRoute  []int       `json:"r"`
	StageEnding int         `json:"e"`
	StageCast   []stageCast `json:"c,omitempty"`
}

type stageCast struct {
	StageID   uint64 `json:"i"`
	StageCode uint16 `json:"n"`
}

type stageScene struct {
	StageText    string
	StageOptions [3]string
}

type stageEnding struct {
	StageKey     int
	StageTitle   string
	StageHidden  bool
	StageOutcome string
}

type stagePlay struct {
	StageTitle    string
	StageActCount int
}

func stageNow(now time.Time) time.Time {
	if now.IsZero() {
		return time.Now().In(arcadeShanghai())
	}
	return now.In(arcadeShanghai())
}

func stage(in Input) Result {
	command := strings.TrimSpace(in.Command)
	args := strings.TrimSpace(in.Args)
	if command != "剧场" && command != "片单" {
		return Result{Text: "未识别制片厂指令。\n下一步：发送 #剧场 开拍 或 #片单。"}
	}

	st, ok, dirty := stageDecode(in.State)
	now := stageNow(in.Now)
	stale := false
	if !ok {
		dirty = true
	}
	if st.StageActive != nil {
		deadline := st.StageActive.StageDeadline
		if deadline <= now.Unix() || deadline > now.Add(stageDuration).Unix() {
			st.StageActive = nil
			dirty = true
			stale = true
		}
	}

	if command == "片单" {
		text := stageMenu(&st, args)
		if dirty {
			return Result{Text: text, State: st}
		}
		return Result{Text: text}
	}

	switch args {
	case "":
		if st.StageActive == nil {
			prefix := "午夜制片厂欢迎你"
			if stale {
				prefix = "本场拍摄已超时，已收档"
			}
			text := prefix + "。\n这里用 4 幕短剧接力讲故事，每个有效选择都会改变伏笔与结局。\n下一步：发送 #剧场 开拍，或 #片单 回看旧作。"
			return stageResult(text, st, dirty)
		}
		text := stageRenderScene("当前拍摄", st.StageActive, now, false)
		return stageResult(text, st, dirty)
	case "开拍":
		if st.StageActive != nil {
			text := fmt.Sprintf("《%s》正在拍摄第%d幕，不能中途重置。\n下一步：发送 #剧场 1 / 2 / 3 推进剧情。",
				stagePlayAt(st.StageActive.StagePlay).StageTitle, st.StageActive.StageAct+1)
			return stageResult(text, st, dirty)
		}
		plays := stagePlayList()
		playIdx := st.StageNextPlay
		if playIdx < 0 || playIdx >= len(plays) {
			playIdx = 0
		}
		st.StageActive = &stageRun{
			StagePlay:     playIdx,
			StageAct:      0,
			StageDeadline: now.Add(stageDuration).Unix(),
		}
		text := stageRenderScene("开拍成功", st.StageActive, now, true)
		return stageResult(text, st, true)
	case "1", "2", "3":
		if st.StageActive == nil {
			prefix := "当前没有拍摄中的短剧"
			if stale {
				prefix = "本场拍摄已超时，已收档"
			}
			return stageResult(prefix+"。\n下一步：发送 #剧场 开拍。", st, dirty)
		}
		choice := int(args[0] - '1')
		text, changed := stageChoose(&st, choice, in.User, now)
		return stageResult(text, st, changed || dirty)
	default:
		if st.StageActive == nil {
			prefix := "拍摄尚未开拍"
			if stale {
				prefix = "本场拍摄已超时，已收档"
			}
			return stageResult(prefix+"。\n下一步：发送 #剧场 开拍，再用 #剧场 1 / 2 / 3 接力。", st, dirty)
		}
		return stageResult("这一幕只接受编号选择。\n下一步：发送 #剧场 1 / 2 / 3 推进剧情。", st, dirty)
	}
}

func stageResult(text string, st stageState, save bool) Result {
	if save {
		return Result{Text: text, State: st}
	}
	return Result{Text: text}
}

func stageChoose(st *stageState, choice int, user string, now time.Time) (string, bool) {
	run := st.StageActive
	if run == nil || choice < 0 || choice > 2 {
		return "这一幕只接受编号选择。\n下一步：发送 #剧场 1 / 2 / 3 推进剧情。", false
	}
	run.StageCast = stageAddCast(run.StageCast, user)
	route := append(append([]int(nil), run.StageRoute...), choice)
	play := stagePlayAt(run.StagePlay)
	if run.StageAct+1 >= play.StageActCount {
		ending := stageEndingFor(run.StagePlay, route)
		film := stageFilm{
			StagePlay:   run.StagePlay,
			StageRoute:  route,
			StageEnding: ending.StageKey,
			StageCast:   append([]stageCast(nil), run.StageCast...),
		}
		st.StageFilms = append(st.StageFilms, film)
		if len(st.StageFilms) > stageMaxFilms {
			st.StageFilms = append([]stageFilm(nil), st.StageFilms[len(st.StageFilms)-stageMaxFilms:]...)
		}
		if ending.StageHidden {
			st.StageHidden |= uint8(1) << uint(run.StagePlay)
		}
		st.StageActive = nil
		st.StageNextPlay = (run.StagePlay + 1) % len(stagePlayList())
		hiddenNote := ""
		if ending.StageHidden {
			hiddenNote = "隐藏结局已收入 #片单。\n"
		}
		text := fmt.Sprintf("《%s》杀青！\n结局：%s%s\n回顾：%s\n匿名演职员表：%s\n%s下一步：发送 #片单 回看收藏，或 #剧场 开拍 拍下一部。",
			play.StageTitle, ending.StageTitle, stageEndingMark(ending.StageHidden), ending.StageOutcome,
			stageCredits(film.StageCast), hiddenNote)
		return text, true
	}
	run.StageRoute = route
	run.StageAct++
	run.StageDeadline = now.Add(stageDuration).Unix()
	text := stageRenderScene(fmt.Sprintf("第%d幕已拍板，继续接力", run.StageAct), run, now, false)
	return text, true
}

func stageEndingMark(hidden bool) string {
	if hidden {
		return "（隐藏结局）"
	}
	return ""
}

func stageDecode(raw json.RawMessage) (stageState, bool, bool) {
	empty := stageState{StageVersion: stageVersion}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return empty, true, false
	}
	var decoded stageState
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded.StageVersion != stageVersion {
		return empty, false, true
	}

	plays := stagePlayList()
	playCount := len(plays)
	st := empty
	next := decoded.StageNextPlay % playCount
	if next < 0 {
		next += playCount
	}
	st.StageNextPlay = next
	dirty := decoded.StageNextPlay != next

	mask := uint8((1 << uint(playCount)) - 1)
	st.StageHidden = decoded.StageHidden & mask
	dirty = dirty || decoded.StageHidden != st.StageHidden

	if decoded.StageActive != nil {
		run := *decoded.StageActive
		if stageValidRun(run) {
			cast, changed := stageCleanCast(run.StageCast)
			run.StageCast = cast
			run.StageRoute = append([]int(nil), run.StageRoute...)
			st.StageActive = &run
			dirty = dirty || changed
		} else {
			dirty = true
		}
	}

	for _, film := range decoded.StageFilms {
		if !stageValidFilm(film) {
			dirty = true
			continue
		}
		cast, changed := stageCleanCast(film.StageCast)
		film.StageCast = cast
		film.StageRoute = append([]int(nil), film.StageRoute...)
		if changed {
			dirty = true
		}
		if ending := stageEndingFor(film.StagePlay, film.StageRoute); ending.StageHidden {
			st.StageHidden |= uint8(1) << uint(film.StagePlay)
		}
		st.StageFilms = append(st.StageFilms, film)
	}
	if len(st.StageFilms) > stageMaxFilms {
		st.StageFilms = append([]stageFilm(nil), st.StageFilms[len(st.StageFilms)-stageMaxFilms:]...)
		dirty = true
	}
	return st, true, dirty
}

func stageValidRun(run stageRun) bool {
	play, ok := stagePlayIndex(run.StagePlay)
	if !ok || run.StageAct < 0 || run.StageAct >= play.StageActCount || run.StageDeadline <= 0 {
		return false
	}
	return stageValidRoute(run.StageRoute, run.StageAct)
}

func stageValidFilm(film stageFilm) bool {
	if _, ok := stagePlayIndex(film.StagePlay); !ok {
		return false
	}
	if !stageValidRoute(film.StageRoute, 4) {
		return false
	}
	return stageEndingFor(film.StagePlay, film.StageRoute).StageKey == film.StageEnding
}

func stageValidRoute(route []int, length int) bool {
	if len(route) != length {
		return false
	}
	for _, choice := range route {
		if choice < 0 || choice > 2 {
			return false
		}
	}
	return true
}

func stageCleanCast(cast []stageCast) ([]stageCast, bool) {
	if len(cast) == 0 {
		return nil, false
	}
	seen := make(map[uint64]struct{}, stageMaxCast)
	out := make([]stageCast, 0, stageMaxCast)
	changed := false
	for _, member := range cast {
		if member.StageID == 0 || member.StageCode >= stageAliasMax {
			changed = true
			continue
		}
		if _, duplicate := seen[member.StageID]; duplicate {
			changed = true
			continue
		}
		if len(out) >= stageMaxCast {
			changed = true
			continue
		}
		seen[member.StageID] = struct{}{}
		out = append(out, member)
	}
	if len(out) != len(cast) {
		changed = true
	}
	return out, changed
}

func stageAddCast(cast []stageCast, user string) []stageCast {
	id := seed("stage", user)
	for _, member := range cast {
		if member.StageID == id {
			return cast
		}
	}
	if len(cast) >= stageMaxCast {
		return cast
	}
	return append(cast, stageCast{StageID: id, StageCode: stageAliasCode(user)})
}

func stageAliasCode(user string) uint16 {
	name := alias(user)
	for prefixIdx, prefix := range arcadeAliasPrefix {
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		rest := strings.TrimPrefix(name, prefix)
		for sceneIdx, scene := range arcadeAliasScene {
			if !strings.HasPrefix(rest, scene) {
				continue
			}
			role := strings.TrimPrefix(rest, scene)
			for roleIdx, candidate := range arcadeAliasRole {
				if role == candidate {
					return uint16(prefixIdx<<10 | sceneIdx<<5 | roleIdx)
				}
			}
		}
	}
	return 0
}

func stageAliasName(code uint16) string {
	if code >= stageAliasMax {
		return ""
	}
	return arcadeAliasPrefix[(code>>10)&31] +
		arcadeAliasScene[(code>>5)&31] +
		arcadeAliasRole[code&31]
}

func stageCastRole(index, total int) string {
	if total == 1 {
		return "编剧·导演·掌镜"
	}
	switch index {
	case 0:
		return "编剧·导演"
	case 1:
		return "联合编剧"
	case 2:
		return "掌镜"
	case 3:
		return "场记"
	case 4:
		return "灯光"
	case 5:
		return "道具"
	case 6:
		return "录音"
	case 7:
		return "美术"
	case 8:
		return "剪辑"
	case 9:
		return "配乐"
	case 10:
		return "服装"
	default:
		return "统筹"
	}
}

func stageCredits(cast []stageCast) string {
	if len(cast) == 0 {
		return "全体匿名群友"
	}
	parts := make([]string, 0, len(cast))
	for i, member := range cast {
		name := stageAliasName(member.StageCode)
		if name == "" {
			continue
		}
		parts = append(parts, name+"（"+stageCastRole(i, len(cast))+"）")
	}
	if len(parts) == 0 {
		return "全体匿名群友"
	}
	return strings.Join(parts, "、")
}

func stageRenderScene(prefix string, run *stageRun, now time.Time, announce bool) string {
	play := stagePlayAt(run.StagePlay)
	scene := stageSceneFor(run.StagePlay, run.StageAct, run.StageRoute)
	var b strings.Builder
	b.WriteString(prefix)
	if !announce {
		b.WriteString(fmt.Sprintf("（余%d分钟）", stageRemainMinutes(run.StageDeadline, now)))
	}
	b.WriteString(fmt.Sprintf("\n《%s》· 第%d幕\n", play.StageTitle, run.StageAct+1))
	b.WriteString(scene.StageText)
	b.WriteString("\n")
	for i, option := range scene.StageOptions {
		b.WriteString(fmt.Sprintf("%d. %s\n", i+1, option))
	}
	b.WriteString("下一步：发送 #剧场 1 / 2 / 3，首个有效选择生效。")
	return b.String()
}

func stageRemainMinutes(deadline int64, now time.Time) int {
	left := time.Unix(deadline, 0).Sub(now)
	if left <= 0 {
		return 0
	}
	minutes := int((left + time.Minute - 1) / time.Minute)
	maxMinutes := int(stageDuration / time.Minute)
	if minutes > maxMinutes {
		minutes = maxMinutes
	}
	return minutes
}

func stageMenu(st *stageState, args string) string {
	if args == "" {
		if len(st.StageFilms) == 0 {
			return "片单还是空的。\n下一步：发送 #剧场 开拍 完成第一部短剧。"
		}
		var b strings.Builder
		b.WriteString(fmt.Sprintf("午夜片单（共%d部，新→旧）\n", len(st.StageFilms)))
		plays := stagePlayList()
		for offset := 0; offset < len(st.StageFilms); offset++ {
			film := st.StageFilms[len(st.StageFilms)-1-offset]
			ending := stageEndingFor(film.StagePlay, film.StageRoute)
			b.WriteString(fmt.Sprintf("%d. 《%s》·%s", offset+1, plays[film.StagePlay].StageTitle, ending.StageTitle))
			if ending.StageHidden {
				b.WriteString("〔隐藏〕")
			}
			b.WriteString("\n")
		}
		b.WriteString(stageHiddenLine(st.StageHidden))
		b.WriteString("\n下一步：发送 #片单 1 回看结局，或 #剧场 开拍。")
		return b.String()
	}

	number := 0
	if len(args) == 1 && args[0] >= '1' && args[0] <= '6' {
		number = int(args[0] - '0')
	}
	if number < 1 || number > len(st.StageFilms) {
		if len(st.StageFilms) == 0 {
			return "片单还没有可回看的结局。\n下一步：发送 #剧场 开拍 完成一部短剧。"
		}
		return "片单里没有这个编号。\n下一步：发送 #片单 查看最近结局。"
	}
	film := st.StageFilms[len(st.StageFilms)-number]
	return stageFilmView(film)
}

func stageFilmView(film stageFilm) string {
	play := stagePlayAt(film.StagePlay)
	ending := stageEndingFor(film.StagePlay, film.StageRoute)
	endingLabel := ending.StageTitle
	if ending.StageHidden {
		endingLabel += "（隐藏结局）"
	}
	return fmt.Sprintf("《%s》\n结局：%s\n回顾：%s\n匿名演职员表：%s\n下一步：发送 #片单 查看列表，或 #剧场 开拍 拍下一部。",
		play.StageTitle, endingLabel, ending.StageOutcome, stageCredits(film.StageCast))
}

func stageHiddenLine(mask uint8) string {
	count := 0
	titles := make([]string, 0, len(stagePlayList()))
	for i := range stagePlayList() {
		if mask&(uint8(1)<<uint(i)) == 0 {
			continue
		}
		count++
		ending := stageHiddenEndingFor(i)
		if ending.StageTitle != "" {
			titles = append(titles, ending.StageTitle)
		}
	}
	line := fmt.Sprintf("隐藏结局收藏：%d/%d", count, len(stagePlayList()))
	if len(titles) > 0 {
		line += "（" + strings.Join(titles, "、") + "）"
	}
	return line
}

func stageBrief(raw json.RawMessage, now time.Time) string {
	st, ok, _ := stageDecode(raw)
	if !ok {
		return ""
	}
	current := stageNow(now)
	if run := st.StageActive; run != nil {
		limit := current.Add(stageDuration).Unix()
		if run.StageDeadline > current.Unix() && run.StageDeadline <= limit {
			play := stagePlayAt(run.StagePlay)
			left := stageRemainMinutes(run.StageDeadline, current)
			return fmt.Sprintf("午夜制片厂：正拍《%s》第%d幕，余%d分。", play.StageTitle, run.StageAct+1, left)
		}
	}
	hidden := 0
	for i := range stagePlayList() {
		if st.StageHidden&(uint8(1)<<uint(i)) != 0 {
			hidden++
		}
	}
	if len(st.StageFilms) == 0 {
		if hidden == 0 {
			return ""
		}
		return fmt.Sprintf("午夜制片厂：已收藏隐藏结局%d枚。", hidden)
	}
	return fmt.Sprintf("午夜制片厂：已杀青%d部，收藏隐藏结局%d枚。", len(st.StageFilms), hidden)
}

func stagePlayList() []stagePlay {
	return []stagePlay{
		{StageTitle: "零点末班车", StageActCount: 4},
		{StageTitle: "失眠照相馆", StageActCount: 4},
		{StageTitle: "屋顶邮局", StageActCount: 4},
	}
}

func stagePlayAt(index int) stagePlay {
	play, _ := stagePlayIndex(index)
	return play
}

func stagePlayIndex(index int) (stagePlay, bool) {
	plays := stagePlayList()
	if index < 0 || index >= len(plays) {
		return stagePlay{}, false
	}
	return plays[index], true
}

func stageSceneFor(play, act int, route []int) stageScene {
	switch play {
	case 0:
		return stageSceneZero(act, route)
	case 1:
		return stageSceneOne(act, route)
	case 2:
		return stageSceneTwo(act, route)
	default:
		return stageScene{}
	}
}

func stageRouteChoice(route []int, index int) int {
	if index < 0 || index >= len(route) {
		return 0
	}
	return route[index]
}

func stageSceneZero(act int, route []int) stageScene {
	switch act {
	case 0:
		return stageScene{
			StageText: "午夜，旧电车终点站的拆迁牌已经挂好。失物盒里躺着一只慢三分的怀表，守站老人往手心呵着气，" +
				"站台上的老钟差三分到零点，玻璃后的售票铃忽然自己响了。",
			StageOptions: [3]string{
				"把慢三分的怀表挂上站牌",
				"给守站老人递一杯姜茶",
				"按响那只旧售票铃",
			},
		}
	case 1:
		texts := [3]string{
			"怀表贴上站牌，墙面浮出一条新线路图，终点写着「明早」。一辆没开车灯的末班车缓缓进站。",
			"守站老人捧着姜茶咳了两声，从口袋摸出一张缺角的末班车票。他说，今晚还有一位乘客没到。",
			"售票铃吐出一张旧票，背面是三十年前的铅笔字：「零点留灯，等人回家」。站牌下亮起一盏暖灯。",
		}
		return stageScene{
			StageText: texts[stageRouteChoice(route, 0)],
			StageOptions: [3]string{
				"拿手帕擦亮末班车的车头灯",
				"把候车长椅挪到路灯下面",
				"去找那位还没到的乘客",
			},
		}
	case 2:
		texts := [3]string{
			"车灯扫过候车亭，照出一排没寄出的信，收信人全写着守站老人的名字。",
			"长椅挪开，地上露出一个铁皮盒，里面躺着一把刻着「末班」的发条钥匙。",
			"你在茶水间找到打瞌睡的老司机，他怀里抱着半张旧车票，正等另一半来拼上。",
		}
		return stageScene{
			StageText: texts[stageRouteChoice(route, 1)],
			StageOptions: [3]string{
				"把刚找到的旧物交给守站老人",
				"请守站老人亲手发动末班车",
				"把站牌、车灯和旧钟重新对时",
			},
		}
	default:
		texts := [3]string{
			"老人接过旧物，沉默很久。他说三十年前答应过一个人，最后一班车一定等人到齐。",
			"老人把刚找到的旧物安进驾驶台，生锈的指针抖了抖，末班车的车门慢慢打开。",
			"站牌、车灯和旧钟一齐亮起，整座站台像舞台换景。老钟仍差三分到零点，只等最后一声口令。",
		}
		return stageScene{
			StageText: texts[stageRouteChoice(route, 2)],
			StageOptions: [3]string{
				"发动末班车，开往「明早」那一站",
				"留下末班车，把终点站改成「等候专线」",
				"拉响汽笛，按三十年前的方式发车",
			},
		}
	}
}

func stageSceneOne(act int, route []int) stageScene {
	switch act {
	case 0:
		return stageScene{
			StageText: "午夜，巷口照相馆的霓虹灯只亮半个「照」字。修理台上摊着一盏旧台灯，柜台上的老相机自己咔嚓一声，" +
				"吐出一张空白相纸，暗房里还传来轻响。",
			StageOptions: [3]string{
				"把空白相纸夹进窗边的相册",
				"给修理台上的旧台灯接上电线",
				"朝暗房里喊一声「有人吗」",
			},
		}
	case 1:
		texts := [3]string{
			"相册翻到最后一页：满墙合影里都少一个人，唯有边角留着一枚红围巾的扣子。",
			"台灯亮起，照亮镜框后面一张便签：「欠每位夜归人一张好照片」，落款是照相馆老板。",
			"暗房传来一声轻咳。老板正给漏气的相机气囊补气，手里还攥着一把红围巾。",
		}
		return stageScene{
			StageText: texts[stageRouteChoice(route, 0)],
			StageOptions: [3]string{
				"把相纸放进老相机再拍一次",
				"问问老板合影里缺了谁",
				"帮老板把老相机修好",
			},
		}
	case 2:
		texts := [3]string{
			"快门响过，相纸上渐渐显出一扇亮着灯的窗，窗边站着一个等照片的夜班人。",
			"相册背面夹着一张取件单，日期是十年前，取件人只写着「今晚会来」。",
			"相机终于不再漏气，取景框里却显出一行提示：请先让拍照的人笑一个。",
		}
		return stageScene{
			StageText: texts[stageRouteChoice(route, 1)],
			StageOptions: [3]string{
				"给等照片的人留一把椅子",
				"把取件单贴在门口最显眼处",
				"对着镜面先练习一个笑",
			},
		}
	default:
		texts := [3]string{
			"你把椅子摆在暖灯下，巷口的脚步声越来越近，门铃却停在半声。",
			"取件单贴上门框，风一吹，背面露出小字：「照片会等，灯也会等，人别散就行」。",
			"镜面里的你笑了一下，老相机跟着咔嚓作响，整间照相馆忽然亮成满格。",
		}
		return stageScene{
			StageText: texts[stageRouteChoice(route, 2)],
			StageOptions: [3]string{
				"按下快门，把今晚的人都拍进同一张照片",
				"把照相馆改成「夜归人免费取件处」",
				"关掉霓虹招牌，只留一盏暖灯",
			},
		}
	}
}

func stageSceneTwo(act int, route []int) stageScene {
	switch act {
	case 0:
		return stageScene{
			StageText: "午夜，屋顶邮局的挂钟停摆，生锈的风向标自己转了半格。绿色邮筒里塞满没写地址的信，" +
				"封口全朝同一个方向翘起，筒身还留着一枚缺角邮票的印子。",
			StageOptions: [3]string{
				"按信封上的折痕把它们排成一列",
				"给邮筒补上一枚缺角的邮票",
				"转动屋顶生锈的风向标",
			},
		}
	case 1:
		texts := [3]string{
			"信封排成一列，最末端露出一个共同的地址：「明天早上的天台」。远处传来纸飞机撞门的声音。",
			"邮票刚贴好，邮筒肚子咕噜一响，吐出一封退回的信：收件人不在昨天，也不在今天。",
			"风向标转了三圈，停在「往明天吹」。满屋信纸飘起来，像一场慢慢落下的雪。",
		}
		return stageScene{
			StageText: texts[stageRouteChoice(route, 0)],
			StageOptions: [3]string{
				"接住那只撞门的纸飞机",
				"把退回的信重新投进邮筒",
				"请风把散落的信吹回木箱",
			},
		}
	case 2:
		texts := [3]string{
			"纸飞机拆开，里面包着一把小钥匙和一句话：「天台的锁，只认愿意多等一会儿的人」。",
			"退回的信第二次落回桌面，这回背面多出一个新地址：「你正站的地方」。",
			"信件落回木箱，箱底露出一本旧投递簿，最后一页写着「午夜零点，寄给还没放弃的人」。",
		}
		return stageScene{
			StageText: texts[stageRouteChoice(route, 1)],
			StageOptions: [3]string{
				"打开天台角落那只旧铁柜",
				"往最显眼的投递口投一封信",
				"在邮局值班簿记下今晚日期",
			},
		}
	default:
		texts := [3]string{
			"铁柜里没有贵重物品，只叠着许多写了一半的明信片，每张开头都是「等你看到这封信的时候」。",
			"回信顺着投递口滑走，邮筒顶端的指示灯由红转绿，像终于确认有人收件。",
			"日期写下的那一刻，停摆的挂钟轻轻走了一格，所有信封一起鼓起，像在等最后一阵风。",
		}
		return stageScene{
			StageText: texts[stageRouteChoice(route, 2)],
			StageOptions: [3]string{
				"把今晚的信全部寄往「明天」",
				"给每封没地址的信补上「给此刻的你」",
				"打开邮筒最底层，看看积压最久的那封",
			},
		}
	}
}

func stageEndingFor(play int, route []int) stageEnding {
	if !stageValidRoute(route, 4) {
		return stageEnding{}
	}
	switch play {
	case 0:
		return stageEndingZero(route)
	case 1:
		return stageEndingOne(route)
	case 2:
		return stageEndingTwo(route)
	default:
		return stageEnding{}
	}
}

func stageEndingZero(route []int) stageEnding {
	if route[0] == 0 && route[2] == 2 && route[3] == 2 {
		return stageEnding{
			StageKey:    0,
			StageTitle:  "零点回声",
			StageHidden: true,
			StageOutcome: "你挂上的怀表、一路找回的旧物和重新对齐的钟同时轻响。最后一声汽笛补齐零点，" +
				"三十年前错过末班车的人终于推门下车，站牌多了一行小字：「留灯，等得到」。",
		}
	}
	switch route[3] {
	case 0:
		if route[0] == 1 {
			return stageEnding{
				StageKey:   1,
				StageTitle: "姜茶抵站",
				StageOutcome: "守站老人把你递的姜茶分给每个空座位，一路找回的旧物摆上驾驶台。末班车开到「明早」，" +
					"拆迁牌被乘客翻面，背面写着：「今晚有人等你，明早也有人」。",
			}
		}
		if route[0] == 2 {
			return stageEnding{
				StageKey:   3,
				StageTitle: "铃声终点站",
				StageOutcome: "你按响的旧售票铃被挂上车头，一路找回的旧物也摆进车厢。末班车叮当开到「明早」，" +
					"沿途早餐铺以为来了新报站员，纷纷探头招手，" +
					"末班车顺路收下了全街第一锅热豆浆。",
			}
		}
		return stageEnding{
			StageKey:   2,
			StageTitle: "开往明早",
			StageOutcome: "末班车穿过还没醒的街，你挂上的怀表在终点轻轻走准。守站老人抱紧一路找回的旧物，" +
				"宣布这趟车以后只载愿意等一等的人。",
		}
	case 1:
		return stageEnding{
			StageKey:   4,
			StageTitle: "等候专线",
			StageOutcome: "站牌今晚不拆了，末班车改成二十四小时「等候专线」。守站老人抱着你们找回的旧物坐在第一班，" +
				"认真给自己检了票，还提醒下一位乘客：「别急，车等人」。",
		}
	default:
		outcome := "汽笛响过，末班车没开远，只在站台认真绕了一圈。守站老人追着车喊「方向反了」，" +
			"全车人笑着帮他掉头，连旧钟都笑得多走了两分钟。"
		if route[0] == 0 {
			outcome = "汽笛响过，末班车只绕站台一圈。你挂上的怀表仍停在差三分的位置，守站老人追着车喊「方向反了」，" +
				"全车人笑着帮他掉头，约好明晚把钟再对一次。"
		}
		return stageEnding{
			StageKey:     5,
			StageTitle:   "绕站一圈",
			StageOutcome: outcome,
		}
	}
}

func stageEndingOne(route []int) stageEnding {
	if route[0] == 0 && route[3] == 0 {
		return stageEnding{
			StageKey:    0,
			StageTitle:  "未署名的合影",
			StageHidden: true,
			StageOutcome: "你把空白相纸夹进相册，最后一张合影正好补上缺页。缺席的人站在最边上，红围巾和十年前一样，" +
				"照片背面多了一行字：「这次没人迟到」。",
		}
	}
	switch route[3] {
	case 0:
		if route[1] == 2 {
			return stageEnding{
				StageKey:   1,
				StageTitle: "满格快门",
				StageOutcome: "你修好的相机一次拍下整条巷子，连漏进窗的风都没错过。老板把合影挂在最中间，郑重题名《今晚不缺人》，" +
					"还把自己画进了反光镜。",
			}
		}
		return stageEnding{
			StageKey:   2,
			StageTitle: "今晚不缺人",
			StageOutcome: "老相机咔嚓一声，把等照片的人、墙上的旧合影和整条巷子的灯光一起收进画面。老板数了三遍人头，" +
				"宣布这是他拍过最拥挤、也最完整的一张合影。",
		}
	case 1:
		return stageEnding{
			StageKey:   3,
			StageTitle: "夜归人取件处",
			StageOutcome: "招牌换成「夜归人免费取件处」，取件暗号是「今天辛苦了」。第一位客人取走的不是照片，" +
				"而是一碗热汤和一个大笑脸，从此照相馆夜里总有人排队。",
		}
	default:
		if route[0] == 1 {
			return stageEnding{
				StageKey:   4,
				StageTitle: "半盏灯",
				StageOutcome: "你接亮的旧台灯留到天亮，每个路过的人都能免费拍一张。老板把霓虹换成一行手写小字：" +
					"「灯小一点，等的人就好找一点」。",
			}
		}
		return stageEnding{
			StageKey:   5,
			StageTitle: "替你留光",
			StageOutcome: "霓虹招牌熄了，照相馆只留一盏暖灯。每个路过的人都能免费拍一张，照片背面统一印着：" +
				"「今晚也有人替你留光」。",
		}
	}
}

func stageEndingTwo(route []int) stageEnding {
	if route[0] == 2 && route[2] == 1 && route[3] == 0 {
		return stageEnding{
			StageKey:    0,
			StageTitle:  "寄往明天",
			StageHidden: true,
			StageOutcome: "你转动的风向标稳稳指向明天，放回投递口的信让邮筒亮起绿灯。所有迟疑的信一起起飞，" +
				"第二天清晨天台落满回信，最上面一张写着：「谢谢你先寄出了这一封」。",
		}
	}
	switch route[3] {
	case 0:
		return stageEnding{
			StageKey:   1,
			StageTitle: "追招牌的人",
			StageOutcome: "午夜零点，满屋信件排队飞向明天。风太大，把邮局招牌也一起寄走了，大家追着招牌跑了半条街，" +
				"顺手又多收了三封回信。",
		}
	case 1:
		return stageEnding{
			StageKey:   2,
			StageTitle: "给此刻的你",
			StageOutcome: "每封没地址的信都补上「给此刻的你」。它们没有飞远，只落在楼下失眠的人窗台；第二天，" +
				"邮筒收到最多的一句回信是：「原来有人在惦记我」。",
		}
	default:
		return stageEnding{
			StageKey:   3,
			StageTitle: "最早的一封",
			StageOutcome: "最底层那封信已经泛黄，收件人竟写着「未来的屋顶邮局」。拆开后只有一张纸条：" +
				"「别怕慢，风总会来；记得给等信的人留灯」。门外的风轻轻应了一声。",
		}
	}
}

func stageHiddenEndingFor(play int) stageEnding {
	switch play {
	case 0:
		return stageEnding{StageTitle: "零点回声", StageHidden: true}
	case 1:
		return stageEnding{StageTitle: "未署名的合影", StageHidden: true}
	case 2:
		return stageEnding{StageTitle: "寄往明天", StageHidden: true}
	default:
		return stageEnding{}
	}
}
