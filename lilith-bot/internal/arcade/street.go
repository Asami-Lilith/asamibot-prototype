package arcade

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	streetStateVersion = 1
	streetMaxShops     = 20
	streetMaxSparks    = 7
	streetMaxDawn      = 24
	streetMaxDay       = 10_000_000
	streetMaxState     = 96 << 10
	streetRenderW      = 640
	streetRenderH      = 360
	streetReplyLimit   = 1600
)

type streetShopLook struct {
	Wall, WallLit, Trim, Roof, RoofLit, Accent color.RGBA
}

func streetKindCount() int { return 10 }

func streetKindName(index int) string {
	switch index {
	case 0:
		return "书店"
	case 1:
		return "茶铺"
	case 2:
		return "花店"
	case 3:
		return "面包房"
	case 4:
		return "面馆"
	case 5:
		return "钟表铺"
	case 6:
		return "灯铺"
	case 7:
		return "唱片行"
	case 8:
		return "照相馆"
	case 9:
		return "邮局"
	default:
		return ""
	}
}

func streetKindIndex(text string) int {
	for i := 0; i < streetKindCount(); i++ {
		if streetKindName(i) == text {
			return i
		}
	}
	return -1
}

func streetLightCount() int { return 5 }

func streetLightName(index int) string {
	switch index {
	case 0:
		return "暖黄"
	case 1:
		return "月白"
	case 2:
		return "青绿"
	case 3:
		return "霓虹"
	case 4:
		return "烛光"
	default:
		return ""
	}
}

func streetLightIndex(text string) int {
	for i := 0; i < streetLightCount(); i++ {
		if streetLightName(i) == text {
			return i
		}
	}
	return -1
}

func streetSignCount() int { return 4 }

func streetSignName(index int) string {
	switch index {
	case 0:
		return "木牌"
	case 1:
		return "布幡"
	case 2:
		return "灯箱"
	case 3:
		return "铜字"
	default:
		return ""
	}
}

func streetSignIndex(text string) int {
	for i := 0; i < streetSignCount(); i++ {
		if streetSignName(i) == text {
			return i
		}
	}
	return -1
}

func streetDecorCount() int { return 6 }

func streetDecorName(index int) string {
	switch index {
	case 0:
		return "花箱"
	case 1:
		return "风铃"
	case 2:
		return "邮筒"
	case 3:
		return "盆栽"
	case 4:
		return "旗子"
	case 5:
		return "长椅"
	default:
		return ""
	}
}

func streetDecorIndex(text string) int {
	for i := 0; i < streetDecorCount(); i++ {
		if streetDecorName(i) == text {
			return i
		}
	}
	return -1
}

func streetDigitPattern(digit int) string {
	switch digit {
	case 0:
		return "111101101101111"
	case 1:
		return "010110010010111"
	case 2:
		return "111001111100111"
	case 3:
		return "111001111001111"
	case 4:
		return "101101111001001"
	case 5:
		return "111100111001111"
	case 6:
		return "111100111101111"
	case 7:
		return "111001001010010"
	case 8:
		return "111101111101111"
	case 9:
		return "111101111001111"
	default:
		return "111101101101111"
	}
}

type streetState struct {
	Version int          `json:"v"`
	Shops   []streetShop `json:"s,omitempty"`
	Dawn    int          `json:"d,omitempty"`
}

type streetShop struct {
	Owner     uint64 `json:"u"`
	Kind      int    `json:"k"`
	Light     int    `json:"l"`
	Sign      int    `json:"g"`
	Decor     int    `json:"e"`
	Sparks    int    `json:"p,omitempty"`
	VisitDay  int    `json:"t,omitempty"`
	RewardDay int    `json:"r,omitempty"`
	LightDay  int    `json:"q,omitempty"`
}

func streetClock(now time.Time) time.Time {
	if now.IsZero() {
		return time.Date(2026, 12, 31, 19, 30, 0, 0, arcadeShanghai())
	}
	return now.In(arcadeShanghai())
}

func streetDay(t time.Time) int {
	year, month, day := t.Date()
	return int(time.Date(year, month, day, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

func streetClamp(value, low, high int) int {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

func streetDecode(raw json.RawMessage) streetState {
	fresh := streetState{Version: streetStateVersion}
	if len(raw) == 0 || len(raw) > streetMaxState || !json.Valid(raw) {
		return fresh
	}
	var decoded streetState
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return fresh
	}
	if decoded.Version != 0 && decoded.Version != streetStateVersion {
		return fresh
	}
	out := streetState{Version: streetStateVersion}
	out.Dawn = streetClamp(decoded.Dawn, 0, streetMaxDawn)
	seen := make(map[uint64]struct{}, streetMaxShops)
	for _, shop := range decoded.Shops {
		if len(out.Shops) >= streetMaxShops {
			break
		}
		if shop.Owner == 0 ||
			shop.Kind < 0 || shop.Kind >= streetKindCount() ||
			shop.Light < 0 || shop.Light >= streetLightCount() ||
			shop.Sign < 0 || shop.Sign >= streetSignCount() ||
			shop.Decor < 0 || shop.Decor >= streetDecorCount() ||
			shop.VisitDay < 0 || shop.VisitDay > streetMaxDay ||
			shop.RewardDay < 0 || shop.RewardDay > streetMaxDay ||
			shop.LightDay < 0 || shop.LightDay > streetMaxDay {
			continue
		}
		shop.Sparks = streetClamp(shop.Sparks, 0, streetMaxSparks)
		if _, duplicate := seen[shop.Owner]; duplicate {
			continue
		}
		seen[shop.Owner] = struct{}{}
		out.Shops = append(out.Shops, shop)
	}
	return out
}

func streetOwner(in Input) uint64 {
	return seed("street", in.User)
}

func streetFindOwn(shops []streetShop, owner uint64) int {
	for i := range shops {
		if shops[i].Owner == owner {
			return i
		}
	}
	return -1
}

func streetDaily(state *streetState, shop *streetShop, day int) bool {
	shop.VisitDay = day
	if shop.RewardDay == day {
		return false
	}
	shop.RewardDay = day
	if state.Dawn >= streetMaxDawn {
		return false
	}
	state.Dawn++
	return true
}

func streetRewardLine(rewarded bool, state streetState) string {
	if !rewarded {
		return ""
	}
	return fmt.Sprintf("\n今日晨光 +1（共 %d 束）。", state.Dawn)
}

func streetStreetNext(state streetState) string {
	if len(state.Shops) < 2 {
		return "下一步：发 #街景 看新街，或把 #造街 茶铺 发给群友。"
	}
	return "下一步：发 #街景 看效果，或 #造街 点灯 2 问候街坊。"
}

func streetRecycleIndex(shops []streetShop, owner uint64) int {
	best := 0
	for i := 1; i < len(shops); i++ {
		left, right := shops[i], shops[best]
		if left.VisitDay != right.VisitDay {
			if left.VisitDay < right.VisitDay {
				best = i
			}
			continue
		}
		if left.Sparks != right.Sparks {
			if left.Sparks < right.Sparks {
				best = i
			}
			continue
		}
		leftTurn := (i - int(owner%uint64(len(shops))) + len(shops)) % len(shops)
		rightTurn := (best - int(owner%uint64(len(shops))) + len(shops)) % len(shops)
		if leftTurn < rightTurn {
			best = i
		}
	}
	return best
}

func streetHelp() string {
	return "【长明街】每人一间小店，一起点亮街景。\n" +
		"开店：#造街 书店（可选：书店/茶铺/花店/面包房/面馆/钟表铺/灯铺/唱片行/照相馆/邮局）\n" +
		"灯光：#造街 灯光 暖黄（暖黄/月白/青绿/霓虹/烛光）\n" +
		"招牌：#造街 招牌 木牌（木牌/布幡/灯箱/铜字）\n" +
		"装饰：#造街 装饰 花箱（花箱/风铃/邮筒/盆栽/旗子/长椅）\n" +
		"互动：#造街 点灯 2（替街坊点灯）；#造街 换店 花店；#造街 退店\n" +
		"查看：#街景 生成全景；#街报 看本群进展\n" +
		"规则：每人一间；每天首次互动添天灯；满街时最久未互动铺位让位。\n" +
		"下一步：复制 #造街 书店 认领小店。"
}

func streetStatus(in Input, state streetState) string {
	owner := streetOwner(in)
	owned := streetFindOwn(state.Shops, owner)
	dark := 0
	for _, shop := range state.Shops {
		dark += shop.Sparks
	}
	text := fmt.Sprintf("长明街｜%d/%d 间小店 · 晨光 %d · 邻里灯火 %d。",
		len(state.Shops), streetMaxShops, state.Dawn, dark)
	if owned >= 0 {
		shop := state.Shops[owned]
		text += fmt.Sprintf("\n%s｜%d 号铺「%s」· 灯光 %s · 招牌 %s · 装饰 %s · 暖意 %d。",
			alias(in.User), owned+1, streetKindName(shop.Kind), streetLightName(shop.Light),
			streetSignName(shop.Sign), streetDecorName(shop.Decor), shop.Sparks)
		return text + "\n下一步：发 #街景 看看，或 #造街 灯光 暖黄 调整。"
	}
	return text + "\n下一步：发 #造街 书店 认领一间小店。"
}

func streetCreate(in Input, state streetState, kind int, day int) Result {
	owner := streetOwner(in)
	if owned := streetFindOwn(state.Shops, owner); owned >= 0 {
		shop := state.Shops[owned]
		if shop.Kind == kind {
			rewarded := streetDaily(&state, &state.Shops[owned], day)
			return Result{
				Text: fmt.Sprintf("你已经认领了 %d 号铺「%s」。%s\n下一步：发 #造街 灯光 暖黄 换灯，或 #街景 看街。",
					owned+1, streetKindName(kind), streetRewardLine(rewarded, state)),
				State: state,
			}
		}
		return Result{
			Text: fmt.Sprintf("你已有一间「%s」。\n下一步：发 #造街 换店 %s 更换店型。",
				streetKindName(shop.Kind), streetKindName(kind)),
		}
	}
	fresh := streetShop{Owner: owner, Kind: kind, Light: 0, Sign: 0, Decor: 0}
	rewarded := streetDaily(&state, &fresh, day)
	note := ""
	if len(state.Shops) < streetMaxShops {
		state.Shops = append(state.Shops, fresh)
		note = fmt.Sprintf("%s 的 %d 号铺「%s」开张了，街灯亮起。",
			alias(in.User), len(state.Shops), streetKindName(kind))
	} else {
		recycle := streetRecycleIndex(state.Shops, owner)
		oldKind := streetKindName(state.Shops[recycle].Kind)
		state.Shops[recycle] = fresh
		note = fmt.Sprintf("街铺已满，原「%s」铺按最久未互动次序让位。%s 的 %d 号铺「%s」开张了。",
			oldKind, alias(in.User), recycle+1, streetKindName(kind))
	}
	return Result{
		Text:  note + streetRewardLine(rewarded, state) + "\n" + streetStreetNext(state),
		State: state,
	}
}

func streetTune(in Input, state streetState, field, value int, day int) Result {
	owner := streetOwner(in)
	owned := streetFindOwn(state.Shops, owner)
	if owned < 0 {
		return Result{Text: "还没有你的小店。\n下一步：发 #造街 书店 先认领一间。"}
	}
	shop := &state.Shops[owned]
	switch field {
	case 0:
		shop.Light = value
	case 1:
		shop.Sign = value
	case 2:
		shop.Decor = value
	}
	rewarded := streetDaily(&state, shop, day)
	action := []string{"灯光", "招牌", "装饰"}[field]
	option := ""
	switch field {
	case 0:
		option = streetLightName(value)
	case 1:
		option = streetSignName(value)
	default:
		option = streetDecorName(value)
	}
	text := fmt.Sprintf("%s 的「%s」已换%s：%s。", alias(in.User), streetKindName(shop.Kind), action, option)
	return Result{
		Text:  text + streetRewardLine(rewarded, state) + "\n" + streetStreetNext(state),
		State: state,
	}
}

func streetKindChange(in Input, state streetState, kind int, day int) Result {
	owner := streetOwner(in)
	owned := streetFindOwn(state.Shops, owner)
	if owned < 0 {
		return Result{Text: "还没有你的小店。\n下一步：发 #造街 书店 先认领一间。"}
	}
	state.Shops[owned].Kind = kind
	rewarded := streetDaily(&state, &state.Shops[owned], day)
	text := fmt.Sprintf("%s 的 %d 号铺已改建为「%s」，老招牌收入檐下。",
		alias(in.User), owned+1, streetKindName(kind))
	return Result{
		Text:  text + streetRewardLine(rewarded, state) + "\n" + streetStreetNext(state),
		State: state,
	}
}

func streetLightNeighbor(in Input, state streetState, targetArg string, day int) Result {
	owner := streetOwner(in)
	owned := streetFindOwn(state.Shops, owner)
	if owned < 0 {
		return Result{Text: "先认领一间小店，才能替街坊点灯。\n下一步：发 #造街 书店 开店。"}
	}
	if len(state.Shops) < 2 {
		return Result{Text: "街上还要有邻铺才能点灯。\n下一步：把 #造街 茶铺 发给群友，或发 #街景 看空铺。"}
	}
	target := -1
	if targetArg == "" {
		target = (owned + 1) % len(state.Shops)
	} else {
		slot, err := strconv.Atoi(targetArg)
		if err != nil || slot < 1 || slot > len(state.Shops) {
			return Result{Text: "铺位编号不在当前街面上。\n下一步：发 #造街 状态 查看编号。"}
		}
		target = slot - 1
	}
	if target == owned {
		neighbor := (owned+1)%len(state.Shops) + 1
		return Result{Text: fmt.Sprintf("自家的灯要留给街坊点亮。\n下一步：发 #造街 点灯 %d 换一间邻铺。", neighbor)}
	}
	if state.Shops[owned].LightDay == day {
		return Result{Text: "今天已经替街坊点过灯了。\n下一步：发 #街景 看灯火，明天再来。"}
	}
	state.Shops[owned].LightDay = day
	targetShop := &state.Shops[target]
	gained := targetShop.Sparks < streetMaxSparks
	if gained {
		targetShop.Sparks++
	}
	rewarded := streetDaily(&state, &state.Shops[owned], day)
	if gained {
		return Result{
			Text: fmt.Sprintf("%s 替 %d 号铺「%s」点了一盏灯，暖意 %d/%d。%s\n下一步：发 #街景 看灯火变化。",
				alias(in.User), target+1, streetKindName(targetShop.Kind), targetShop.Sparks, streetMaxSparks,
				streetRewardLine(rewarded, state)),
			State: state,
		}
	}
	return Result{
		Text:  fmt.Sprintf("%d 号铺「%s」灯火已满，仍收下今日问候。%s\n下一步：发 #街景 看街。", target+1, streetKindName(targetShop.Kind), streetRewardLine(rewarded, state)),
		State: state,
	}
}

func streetClose(in Input, state streetState) Result {
	owner := streetOwner(in)
	owned := streetFindOwn(state.Shops, owner)
	if owned < 0 {
		return Result{Text: "没有找到你的小店。\n下一步：发 #造街 书店 开一间。"}
	}
	old := streetKindName(state.Shops[owned].Kind)
	state.Shops = append(state.Shops[:owned], state.Shops[owned+1:]...)
	return Result{
		Text:  fmt.Sprintf("%s 的「%s」暂告歇业，空铺留给新邻。\n下一步：发 #造街 书店 可重新开店。", alias(in.User), old),
		State: state,
	}
}

func streetBrief(raw json.RawMessage, now time.Time) string {
	state := streetDecode(raw)
	if len(state.Shops) == 0 {
		return ""
	}
	day := streetDay(streetClock(now))
	today := 0
	for _, shop := range state.Shops {
		if shop.RewardDay == day {
			today++
		}
	}
	if today > 0 {
		return fmt.Sprintf("长明街｜%d店·晨光%d·今日%d店焕新", len(state.Shops), state.Dawn, today)
	}
	return fmt.Sprintf("长明街｜%d店·晨光%d·空位%d", len(state.Shops), state.Dawn, streetMaxShops-len(state.Shops))
}

func street(in Input) Result {
	clock := streetClock(in.Now)
	day := streetDay(clock)
	state := streetDecode(in.State)
	command := strings.TrimSpace(in.Command)
	switch command {
	case "街景":
		if strings.TrimSpace(in.Args) != "" {
			return Result{Text: "街景不带参数。\n下一步：发送 #街景 查看长明街全景。"}
		}
		raw, err := streetRender(state, clock)
		if err != nil || len(raw) == 0 {
			return Result{Text: "街景暂时没画成，本次未保存。\n下一步：稍后再发 #街景。"}
		}
		text := fmt.Sprintf("长明街的街景画好了（%d 间小店）。\n下一步：发 #造街 书店 添一间，或再发 #街景 留存。", len(state.Shops))
		if len(state.Shops) == 0 {
			text = "长明街的画布已铺开，还留着 20 间空铺。\n下一步：发 #造街 书店 认领第一间小店。"
		}
		return Result{Text: text, PNG: raw}
	case "街报":
		brief := streetBrief(in.State, clock)
		if brief == "" {
			return Result{Text: "长明街还没有小店。\n下一步：发 #造街 书店 认领第一间。"}
		}
		return Result{Text: brief + "。\n下一步：发 #街景 看本群长明街，或 #造街 继续添彩。"}
	case "造街":
	default:
		return Result{Text: streetHelp()}
	}

	words := strings.Fields(in.Args)
	if len(words) == 0 || (len(words) == 1 && (words[0] == "帮助" || words[0] == "玩法")) {
		return Result{Text: streetHelp()}
	}
	if len(words) == 1 && words[0] == "状态" {
		return Result{Text: streetStatus(in, state)}
	}
	if len(words) == 1 && words[0] == "退店" {
		return streetClose(in, state)
	}
	if words[0] == "点灯" && len(words) <= 2 {
		arg := ""
		if len(words) == 2 {
			arg = words[1]
		}
		return streetLightNeighbor(in, state, arg, day)
	}
	if (words[0] == "换店" || words[0] == "改建") && len(words) == 2 {
		kind := streetKindIndex(words[1])
		if kind < 0 {
			return Result{Text: "没有这个店型选项。\n下一步：发 #造街 帮助 查看固定店型。"}
		}
		return streetKindChange(in, state, kind, day)
	}
	tune := -1
	option := -1
	if len(words) == 2 {
		head := words[0]
		switch head {
		case "灯光", "换灯":
			tune = 0
			option = streetLightIndex(words[1])
		case "招牌", "换招牌":
			tune = 1
			option = streetSignIndex(words[1])
		case "装饰", "换装饰":
			tune = 2
			option = streetDecorIndex(words[1])
		}
	}
	if tune >= 0 {
		if option < 0 {
			return Result{Text: "没有这个样式选项。\n下一步：发 #造街 帮助 查看固定样式。"}
		}
		return streetTune(in, state, tune, option, day)
	}
	if len(words) == 1 {
		kind := streetKindIndex(words[0])
		if kind < 0 {
			return Result{Text: "没有这个店型选项。\n下一步：复制 #造街 书店 开店。"}
		}
		return streetCreate(in, state, kind, day)
	}
	return Result{Text: "这条造街指令还不会读。\n下一步：发 #造街 帮助 查看可复制例子。"}
}

type streetTone struct {
	Top, Mid, Bottom       color.RGBA
	Horizon, Far, Near     color.RGBA
	Cloud, CloudLit        color.RGBA
	Road, RoadLit          color.RGBA
	Walk, WalkLit          color.RGBA
	Ink, Wire, WindowFrame color.RGBA
}

type streetScene struct {
	Img     *image.RGBA
	State   streetState
	Clock   time.Time
	Salt    uint32
	Phase   int
	Weather int
	Night   bool
	Rain    bool
	Cloudy  bool
	Warm    bool
	Tone    streetTone
}

func streetBayerAt(x, y int) int {
	switch (y&3)*4 + (x & 3) {
	case 0:
		return 0
	case 1:
		return 8
	case 2:
		return 2
	case 3:
		return 10
	case 4:
		return 12
	case 5:
		return 4
	case 6:
		return 14
	case 7:
		return 6
	case 8:
		return 3
	case 9:
		return 11
	case 10:
		return 1
	case 11:
		return 9
	case 12:
		return 15
	case 13:
		return 7
	case 14:
		return 13
	default:
		return 5
	}
}

func streetC(rgb uint32) color.RGBA {
	return color.RGBA{
		R: byte(rgb >> 16), G: byte(rgb >> 8), B: byte(rgb), A: 255,
	}
}

func streetMix(a, b color.RGBA, t int) color.RGBA {
	t = streetClamp(t, 0, 1000)
	return color.RGBA{
		R: byte((int(a.R)*(1000-t) + int(b.R)*t + 500) / 1000),
		G: byte((int(a.G)*(1000-t) + int(b.G)*t + 500) / 1000),
		B: byte((int(a.B)*(1000-t) + int(b.B)*t + 500) / 1000),
		A: 255,
	}
}

func streetNoise(x, y int, salt uint32) uint32 {
	value := uint32(x)*374761393 + uint32(y)*668265263 + salt*2246822519
	value = (value ^ (value >> 13)) * 1274126177
	return value ^ (value >> 16)
}

func streetPut(img *image.RGBA, x, y int, col color.RGBA) {
	if x < 0 || y < 0 || x >= img.Rect.Dx() || y >= img.Rect.Dy() {
		return
	}
	i := img.PixOffset(x, y)
	img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = col.R, col.G, col.B, 255
}

func streetBlend(img *image.RGBA, x, y int, over color.RGBA, alpha int) {
	if x < 0 || y < 0 || x >= img.Rect.Dx() || y >= img.Rect.Dy() || alpha <= 0 {
		return
	}
	alpha = streetClamp(alpha, 0, 255)
	i := img.PixOffset(x, y)
	base := color.RGBA{img.Pix[i], img.Pix[i+1], img.Pix[i+2], 255}
	streetPut(img, x, y, streetMix(base, over, alpha*1000/255))
}

func streetRect(img *image.RGBA, x, y, w, h int, col color.RGBA) {
	for yy := y; yy < y+h; yy++ {
		for xx := x; xx < x+w; xx++ {
			streetPut(img, xx, yy, col)
		}
	}
}

func streetFrame(img *image.RGBA, x, y, w, h int, col color.RGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	streetRect(img, x, y, w, 1, col)
	streetRect(img, x, y+h-1, w, 1, col)
	streetRect(img, x, y, 1, h, col)
	streetRect(img, x+w-1, y, 1, h, col)
}

func streetLine(img *image.RGBA, x0, y0, x1, y1 int, col color.RGBA) {
	dx := x1 - x0
	if dx < 0 {
		dx = -dx
	}
	dy := y1 - y0
	if dy < 0 {
		dy = -dy
	}
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	err := dx - dy
	for {
		streetPut(img, x0, y0, col)
		if x0 == x1 && y0 == y1 {
			break
		}
		twice := err * 2
		if twice > -dy {
			err -= dy
			x0 += sx
		}
		if twice < dx {
			err += dx
			y0 += sy
		}
	}
}

func streetCurve(img *image.RGBA, x0, y0, x1, y1, sag int, col color.RGBA) {
	if x1 < x0 {
		x0, x1 = x1, x0
		y0, y1 = y1, y0
	}
	lastY := -1
	for x := x0; x <= x1; x++ {
		t := (x - x0) * 1000 / (x1 - x0 + 1)
		y := y0 + (y1-y0)*t/1000 + sag*4*t*(1000-t)/(1000*1000)
		if lastY >= 0 && y != lastY {
			step := 1
			if y < lastY {
				step = -1
			}
			for yy := lastY + step; yy != y; yy += step {
				streetPut(img, x, yy, col)
			}
		}
		streetPut(img, x, y, col)
		lastY = y
	}
}

func streetDisk(img *image.RGBA, cx, cy, radius int, col color.RGBA) {
	r2 := radius * radius
	for y := -radius; y <= radius; y++ {
		for x := -radius; x <= radius; x++ {
			if x*x+y*y <= r2 {
				streetPut(img, cx+x, cy+y, col)
			}
		}
	}
}

func streetToneFor(phase int) streetTone {
	switch phase {
	case 0: // day
		return streetTone{
			Top: streetC(0x4786bd), Mid: streetC(0x82b9dc), Bottom: streetC(0xf0d4af),
			Horizon: streetC(0xf4b982), Far: streetC(0x7894aa), Near: streetC(0x536f83),
			Cloud: streetC(0xdce7ee), CloudLit: streetC(0xfbf4e8),
			Road: streetC(0x465164), RoadLit: streetC(0x66748a),
			Walk: streetC(0xbcae9a), WalkLit: streetC(0xe6d0ad),
			Ink: streetC(0x263242), Wire: streetC(0x354150), WindowFrame: streetC(0x39404b),
		}
	case 1: // dawn
		return streetTone{
			Top: streetC(0x294774), Mid: streetC(0x8e86a4), Bottom: streetC(0xf1a879),
			Horizon: streetC(0xffcf92), Far: streetC(0x625f7e), Near: streetC(0x3f465f),
			Cloud: streetC(0xb99cb0), CloudLit: streetC(0xf3c3af),
			Road: streetC(0x343a50), RoadLit: streetC(0x565d76),
			Walk: streetC(0x9c8f8c), WalkLit: streetC(0xd2af99),
			Ink: streetC(0x252a3b), Wire: streetC(0x292d3c), WindowFrame: streetC(0x333643),
		}
	case 3: // dusk
		return streetTone{
			Top: streetC(0x353965), Mid: streetC(0x9a628b), Bottom: streetC(0xf08b64),
			Horizon: streetC(0xffc27f), Far: streetC(0x65577c), Near: streetC(0x423d5b),
			Cloud: streetC(0x895f82), CloudLit: streetC(0xf0a07f),
			Road: streetC(0x30344e), RoadLit: streetC(0x54516f),
			Walk: streetC(0x9b858b), WalkLit: streetC(0xd9a28f),
			Ink: streetC(0x23263d), Wire: streetC(0x28293e), WindowFrame: streetC(0x323244),
		}
	default: // night
		return streetTone{
			Top: streetC(0x10172e), Mid: streetC(0x20294b), Bottom: streetC(0x3b3d63),
			Horizon: streetC(0x65536e), Far: streetC(0x303853), Near: streetC(0x242c44),
			Cloud: streetC(0x303858), CloudLit: streetC(0x555e83),
			Road: streetC(0x1c2236), RoadLit: streetC(0x3b4562),
			Walk: streetC(0x66677c), WalkLit: streetC(0x9892a0),
			Ink: streetC(0x121729), Wire: streetC(0x171d31), WindowFrame: streetC(0x22283b),
		}
	}
}

func streetPhaseAt(hour int) int {
	switch {
	case hour >= 5 && hour < 7:
		return 1
	case hour >= 7 && hour < 17:
		return 0
	case hour >= 17 && hour < 19:
		return 3
	default:
		return 2
	}
}

func streetDither(img *image.RGBA, x, y int, t int, a, b color.RGBA, salt uint32) {
	threshold := streetBayerAt(x, y)*64 + int(streetNoise(x, y, salt)%64)
	t = streetClamp(t, 0, 1000)
	if t*1024/1000 > threshold {
		streetPut(img, x, y, b)
	} else {
		streetPut(img, x, y, a)
	}
}

func streetPaintSky(sc *streetScene) {
	img := sc.Img
	for y := 0; y < 236; y++ {
		for x := 0; x < streetRenderW; x++ {
			var a, b color.RGBA
			var t int
			if y < 112 {
				a, b = sc.Tone.Top, sc.Tone.Mid
				t = y * 1000 / 112
			} else {
				a, b = sc.Tone.Mid, sc.Tone.Bottom
				t = (y - 112) * 1000 / 124
			}
			salt := sc.Salt + uint32(y/18)*97
			streetDither(img, x, y, t, a, b, salt)
			if streetNoise(x, y, sc.Salt+91)%19 == 0 {
				i := img.PixOffset(x, y)
				col := color.RGBA{img.Pix[i], img.Pix[i+1], img.Pix[i+2], 255}
				col = streetMix(col, sc.Tone.CloudLit, 70)
				streetPut(img, x, y, col)
			}
		}
	}
}

func streetPaintStars(sc *streetScene) {
	if sc.Phase != 2 && sc.Phase != 1 {
		return
	}
	density := uint32(83)
	if sc.Cloudy || sc.Rain {
		density = 211
	}
	for y := 8; y < 144; y += 5 {
		for x := 6; x < streetRenderW-6; x += 7 {
			h := streetNoise(x, y, sc.Salt+17)
			if h%density == 0 {
				col := streetC(0xf7edc4)
				if h%3 == 0 {
					col = streetC(0xbfd5ff)
				}
				streetPut(sc.Img, x, y, col)
				if h%11 == 0 {
					twinkle := streetMix(col, sc.Tone.Top, 420)
					streetPut(sc.Img, x-1, y, twinkle)
					streetPut(sc.Img, x+1, y, twinkle)
					streetPut(sc.Img, x, y-1, twinkle)
					streetPut(sc.Img, x, y+1, twinkle)
				}
			}
		}
	}
}

func streetPaintOrb(sc *streetScene) {
	img := sc.Img
	cx, cy := 500, 50
	if sc.Phase == 0 {
		minutes := sc.Clock.Hour()*60 + sc.Clock.Minute()
		progress := streetClamp((minutes-360)*1000/(14*60), 0, 1000)
		cx = 70 + progress*500/1000
		delta := cx - 320
		if delta < 0 {
			delta = -delta
		}
		cy = 47 + delta*delta/900
	} else if sc.Phase == 1 {
		cx, cy = 520, 142
	} else if sc.Phase == 3 {
		cx, cy = 538, 143
	}
	core := streetC(0xffedb0)
	halo := streetC(0xffd589)
	if sc.Phase == 2 {
		core, halo = streetC(0xf3e9ca), streetC(0x9fb0db)
	}
	for r := 22; r >= 10; r -= 3 {
		alpha := 24
		if r == 10 {
			alpha = 150
		}
		streetDiskBlend(img, cx, cy, r, halo, alpha)
	}
	streetDisk(img, cx, cy, 10, core)
	if sc.Phase == 2 {
		streetDisk(img, cx-3, cy-2, 2, streetC(0xd5cfb8))
		streetDisk(img, cx+4, cy+3, 1, streetC(0xd5cfb8))
		streetDisk(img, cx-1, cy+5, 1, streetC(0xd5cfb8))
		streetDisk(img, cx-11, cy-1, 10, streetMix(sc.Tone.Top, sc.Tone.Mid, 250))
	} else {
		streetRect(img, cx-5, cy-5, 6, 2, streetC(0xfff8dd))
	}
}

func streetDiskBlend(img *image.RGBA, cx, cy, radius int, col color.RGBA, alpha int) {
	r2 := radius * radius
	for y := -radius; y <= radius; y++ {
		for x := -radius; x <= radius; x++ {
			if x*x+y*y <= r2 {
				streetBlend(img, cx+x, cy+y, col, alpha)
			}
		}
	}
}

func streetPaintCloud(sc *streetScene, x, y, w, h int, lit bool) {
	if w < 18 {
		w = 18
	}
	if h < 7 {
		h = 7
	}
	base := sc.Tone.Cloud
	light := sc.Tone.CloudLit
	if sc.Rain {
		base = streetMix(sc.Tone.Cloud, sc.Tone.Near, 620)
		light = streetMix(sc.Tone.CloudLit, sc.Tone.Far, 420)
	}
	streetDiskBlend(sc.Img, x+w/4, y+h/2, h/2+2, base, 224)
	streetDiskBlend(sc.Img, x+w/2, y+h/2-2, h/2+3, base, 228)
	streetDiskBlend(sc.Img, x+w*3/4, y+h/2+1, h/2+1, base, 220)
	streetRect(sc.Img, x+w/6, y+h/2, w*2/3, h/2+1, base)
	for xx := x + w/5; xx < x+w*4/5; xx++ {
		top := y + h/4 - int(streetNoise(xx, y, sc.Salt)%3)
		for yy := top; yy < top+2; yy++ {
			if lit {
				streetBlend(sc.Img, xx, yy, light, 185)
			} else {
				streetBlend(sc.Img, xx, yy, light, 105)
			}
		}
	}
}

func streetPaintClouds(sc *streetScene) {
	count := 2
	if sc.Cloudy {
		count = 5
	}
	if sc.Rain {
		count = 6
	}
	for i := 0; i < count; i++ {
		w := 44 + int(streetNoise(i, 3, sc.Salt)%44)
		h := 12 + int(streetNoise(i, 7, sc.Salt)%9)
		x := (i*131 + int(sc.Salt%53) - 34 + streetRenderW) % streetRenderW
		y := 26 + (i*37+int(sc.Salt%29))%82
		if sc.Weather == 8 {
			w += 22
			y = 110 + (i*13)%28
			h = 8 + i%5
		}
		streetPaintCloud(sc, x-w/2, y, w, h, sc.Phase != 2)
		if x+w/2 > streetRenderW {
			streetPaintCloud(sc, x-w/2-streetRenderW, y, w, h, sc.Phase != 2)
		}
	}
}

func streetPaintSkyLanterns(sc *streetScene) {
	count := streetClamp(sc.State.Dawn, 0, streetMaxDawn)
	for i := 0; i < count; i++ {
		x := 18 + (i*73+int(sc.Salt%31))%(streetRenderW-36)
		y := 34 + (i*41+int(sc.Salt%47))%102
		if sc.Rain && i%3 == 1 {
			continue
		}
		glow := streetC(0xffa14a)
		streetDiskBlend(sc.Img, x, y, 5, glow, 52)
		if sc.Night || sc.Warm {
			streetRect(sc.Img, x-2, y-3, 5, 7, streetC(0xd95d3f))
			streetRect(sc.Img, x-1, y-2, 3, 5, streetC(0xffbe62))
			streetPut(sc.Img, x, y-2, streetC(0xfff1b0))
			streetPut(sc.Img, x, y+4, streetC(0xffda7c))
			streetPut(sc.Img, x-1, y+4, streetC(0xd95d3f))
			streetPut(sc.Img, x+1, y+4, streetC(0xd95d3f))
		} else {
			streetRect(sc.Img, x-1, y-2, 3, 4, streetC(0xe48a58))
			streetPut(sc.Img, x, y-2, streetC(0xffd18a))
		}
	}
}

func streetPaintDistant(sc *streetScene) {
	img := sc.Img
	hillBack := streetMix(sc.Tone.Far, sc.Tone.Horizon, 340)
	hillFront := streetMix(sc.Tone.Far, sc.Tone.Near, 260)
	for x := 0; x < streetRenderW; x++ {
		y0 := 192 + ((x*7 + int(sc.Salt%19)) % 17) - 8
		streetRect(img, x, y0, 1, 238-y0, hillBack)
		y1 := 208 + ((x*11 + int(sc.Salt%23)) % 13) - 6
		streetRect(img, x, y1, 1, 238-y1, hillFront)
	}
	x := -8
	index := 0
	for x < streetRenderW {
		w := 14 + int(streetNoise(index, 5, sc.Salt)%20)
		h := 20 + int(streetNoise(index, 8, sc.Salt)%45)
		col := streetMix(sc.Tone.Far, sc.Tone.Near, 350+index%3*120)
		top := 236 - h
		streetRect(img, x, top, w, h, col)
		if index%3 == 0 {
			streetRect(img, x+w/3, top-5, w/3, 5, col)
			streetRect(img, x+w/2-1, top-10, 2, 6, sc.Tone.Wire)
		}
		if index%4 == 1 {
			streetRect(img, x+2, top+5, w-4, 1, streetMix(col, sc.Tone.CloudLit, 170))
		}
		if sc.Night || sc.Phase == 3 {
			for wy := top + 6; wy < 230; wy += 7 {
				for wx := x + 4; wx < x+w-3; wx += 6 {
					if streetNoise(wx, wy, sc.Salt+33)%4 == 0 {
						streetPut(img, wx, wy, streetC(0xf4cf87))
					}
				}
			}
		}
		x += w + 2 + int(streetNoise(index, 2, sc.Salt)%4)
		index++
	}
	if !sc.Cloudy && !sc.Rain && sc.Phase == 0 {
		for i := 0; i < 3; i++ {
			bx := 160 + i*136 + int(sc.Salt%23)
			by := 76 + i*13
			streetPut(img, bx-2, by-1, sc.Tone.Wire)
			streetPut(img, bx-1, by, sc.Tone.Wire)
			streetPut(img, bx, by+1, sc.Tone.Wire)
			streetPut(img, bx+1, by, sc.Tone.Wire)
			streetPut(img, bx+2, by-1, sc.Tone.Wire)
		}
	}
}

func streetPaintGround(sc *streetScene) {
	img := sc.Img
	for y := 236; y < streetRenderH; y++ {
		for x := 0; x < streetRenderW; x++ {
			var col color.RGBA
			switch {
			case y < 262:
				col = streetMix(sc.Tone.Near, sc.Tone.Walk, 240+(y-236)*12)
			case y < 308:
				col = streetMix(sc.Tone.Walk, sc.Tone.WalkLit, (y-262)*8)
			case y < 312:
				col = streetMix(sc.Tone.Ink, sc.Tone.WalkLit, 260)
			default:
				col = streetMix(sc.Tone.Road, sc.Tone.RoadLit, (y-312)*4)
			}
			if y >= 262 && y < 308 {
				row := (y - 262) / 7
				brickX := (x + row*11) % 23
				if y%7 == 0 || brickX == 0 {
					col = streetMix(col, sc.Tone.Ink, 260)
				} else if streetNoise(x/3, y/3, sc.Salt+57)%7 == 0 {
					col = streetMix(col, sc.Tone.WalkLit, 360)
				}
			} else if y >= 312 {
				if streetNoise(x/2, y/2, sc.Salt+67)%23 == 0 {
					col = streetMix(col, sc.Tone.RoadLit, 520)
				}
				if y >= 355 {
					col = streetMix(col, sc.Tone.Ink, 360)
				}
			}
			streetPut(img, x, y, col)
		}
	}
	streetRect(img, 0, 308, streetRenderW, 2, streetMix(sc.Tone.Ink, sc.Tone.WalkLit, 260))
	streetRect(img, 0, 310, streetRenderW, 2, streetMix(sc.Tone.Ink, sc.Tone.Road, 520))
	if sc.Rain {
		for i := 0; i < 8; i++ {
			px := 30 + (i*79+int(sc.Salt%41))%575
			py := 288 + (i*9)%38
			pw := 10 + i%3*7
			streetRect(img, px, py, pw, 2, streetMix(sc.Tone.RoadLit, sc.Tone.Bottom, 420))
			streetRect(img, px+2, py-1, pw-4, 1, streetMix(sc.Tone.Bottom, sc.Tone.WalkLit, 480))
		}
	}
}

func streetRender(state streetState, clock time.Time) ([]byte, error) {
	clock = streetClock(clock)
	weather := int(seed("street-weather", fmt.Sprintf("%04d:%03d", clock.Year(), clock.YearDay())) % 10)
	phase := streetPhaseAt(clock.Hour())
	sc := &streetScene{
		Img: image.NewRGBA(image.Rect(0, 0, streetRenderW, streetRenderH)), State: state, Clock: clock,
		Salt:  uint32(seed("street-scene", fmt.Sprintf("%04d:%03d", clock.Year(), clock.YearDay()))),
		Phase: phase, Weather: weather, Night: phase == 2, Rain: weather == 9,
		Cloudy: weather >= 6 && weather <= 8, Warm: phase == 1 || phase == 3 || phase == 2,
		Tone: streetToneFor(phase),
	}
	streetPaintSky(sc)
	streetPaintStars(sc)
	streetPaintOrb(sc)
	streetPaintClouds(sc)
	streetPaintSkyLanterns(sc)
	streetPaintDistant(sc)
	streetPaintGround(sc)
	streetPaintRail(sc)
	streetPaintStation(sc)
	streetPaintBackRow(sc)
	streetPaintWires(sc)
	streetPaintFrontRow(sc)
	streetPaintLamps(sc)
	streetPaintReflections(sc)
	streetPaintMist(sc)
	streetPaintCat(sc)
	streetPaintRain(sc)

	var buf bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestCompression}
	if err := encoder.Encode(&buf, sc.Img); err != nil {
		return nil, err
	}
	if buf.Len() > 1<<20 {
		return nil, fmt.Errorf("street png exceeds limit")
	}
	return buf.Bytes(), nil
}

func streetPaintRail(sc *streetScene) {
	img := sc.Img
	sleeper := streetMix(sc.Tone.Ink, streetC(0x7b5547), 520)
	edge := streetMix(sc.Tone.Ink, sc.Tone.RoadLit, 300)
	for i := 0; i < 19; i++ {
		t := (i*57 + 25) * 1000 / 1100
		if t > 980 {
			break
		}
		x := 16 + t*626/1000
		y := 318 + t*24/1000
		half := 3 + t*12/1000
		streetLine(img, x, y-half, x, y+half, sleeper)
		streetPut(img, x+1, y-half+1, edge)
	}
	rail := streetMix(sc.Tone.RoadLit, sc.Tone.WalkLit, 560)
	shine := streetMix(sc.Tone.WalkLit, sc.Tone.Bottom, 320)
	lastTop, lastBottom := 0, 0
	for x := 16; x <= 642; x += 4 {
		t := streetClamp((x-16)*1000/626, 0, 1000)
		y := 318 + t*24/1000
		half := 3 + t*12/1000
		top, bottom := y-half, y+half
		if x > 16 {
			streetLine(img, lastTop+1, lastTop, x, top, rail)
			streetLine(img, lastBottom+1, lastBottom, x, bottom, rail)
			if sc.Night || sc.Rain {
				streetBlend(img, x, top, shine, 140)
			}
		}
		lastTop, lastBottom = top, bottom
	}
	streetLine(img, 0, 350, 640, 355, streetMix(sc.Tone.RoadLit, sc.Tone.WalkLit, 320))
}

func streetPaintStation(sc *streetScene) {
	img := sc.Img
	t := sc.Tone
	roof := streetMix(streetC(0x36535d), t.Ink, 150)
	roofDark := streetMix(roof, t.Ink, 330)
	roofLit := streetMix(roof, t.CloudLit, 260)
	trim := streetMix(streetC(0xe9cda1), t.WalkLit, 140)
	wall := streetMix(streetC(0xb9906e), t.Walk, 180)
	wallLit := streetMix(streetC(0xd6b28a), t.WalkLit, 180)
	wallDark := streetMix(wall, t.Ink, 360)
	wood := streetC(0x603e35)
	metal := streetMix(streetC(0x424b56), t.Wire, 250)
	warmCore := streetC(0xffe3a2)
	warmMid := streetC(0xedb463)
	warmDim := streetC(0x9d653f)

	streetRect(img, 3, 276, 118, 12, streetMix(t.Ink, t.Road, 520))
	streetRect(img, 4, 274, 112, 4, streetMix(t.WalkLit, trim, 380))
	streetRect(img, 6, 279, 108, 3, wallDark)
	streetRect(img, 8, 282, 104, 10, wall)
	for yy := 284; yy < 292; yy += 2 {
		streetRect(img, 8, yy, 104, 1, streetMix(wall, t.Ink, 230))
	}

	// Tiled station roof with generous eaves and a small ridge vent.
	for row := 0; row < 28; row++ {
		half := 20 + row*2
		if half > 60 {
			half = 60
		}
		y := 122 + row
		col := roof
		if row < 3 || row == 27 {
			col = roofLit
		}
		streetRect(img, 66-half, y, half*2, 1, col)
		for x := 66 - half + 2; x < 66+half-2; x++ {
			if (x+row*2)%9 == 0 {
				streetPut(img, x, y, roofDark)
			} else if (x+row*2)%9 == 1 && streetNoise(x, y, sc.Salt)%4 == 0 {
				streetPut(img, x, y, roofLit)
			}
		}
	}
	streetRect(img, 8, 147, 116, 4, streetMix(wood, roofDark, 450))
	streetRect(img, 11, 151, 110, 2, roofLit)
	streetRect(img, 8, 153, 116, 1, roofDark)
	streetRect(img, 58, 115, 16, 7, roof)
	streetRect(img, 60, 113, 12, 2, roofLit)
	streetRect(img, 60, 119, 2, 4, roofDark)
	streetRect(img, 70, 119, 2, 4, roofDark)
	streetDisk(img, 66, 137, 4, trim)
	streetDisk(img, 66, 137, 2, wood)

	// Brick body and stone corners.
	streetRect(img, 18, 155, 96, 118, wall)
	for yy := 155; yy < 273; yy++ {
		for xx := 18; xx < 114; xx++ {
			noise := streetNoise(xx, yy, sc.Salt+5) % 19
			if yy%6 == 0 || (xx+(yy/6)*7)%15 == 0 {
				streetPut(img, xx, yy, wallDark)
			} else if noise == 0 {
				streetPut(img, xx, yy, wallLit)
			}
		}
	}
	streetRect(img, 102, 155, 12, 118, streetMix(wall, t.Ink, 420))
	streetRect(img, 17, 155, 5, 119, trim)
	streetRect(img, 14, 268, 104, 7, trim)
	streetRect(img, 12, 274, 108, 3, wallDark)
	for _, px := range []int{47, 78} {
		streetRect(img, px, 190, 7, 80, trim)
		streetRect(img, px+5, 190, 2, 80, wallDark)
		streetRect(img, px-2, 192, 11, 3, wood)
	}
	streetRect(img, 18, 202, 4, 65, trim)
	streetRect(img, 19, 202, 1, 65, wallLit)
	streetRect(img, 108, 202, 5, 65, trim)

	// Station name board, clock and tiny station marks.
	streetRect(img, 23, 158, 84, 13, roofDark)
	streetFrame(img, 23, 158, 84, 13, trim)
	streetRect(img, 27, 162, 2, 5, trim)
	streetRect(img, 32, 161, 6, 1, trim)
	streetRect(img, 32, 164, 5, 1, trim)
	streetRect(img, 32, 167, 6, 1, trim)
	streetRect(img, 44, 161, 1, 7, trim)
	streetRect(img, 46, 161, 4, 1, trim)
	streetRect(img, 48, 165, 2, 1, trim)
	streetRect(img, 57, 161, 5, 4, trim)
	streetRect(img, 58, 164, 4, 1, trim)
	streetRect(img, 67, 161, 5, 1, trim)
	streetRect(img, 68, 161, 1, 7, trim)
	streetRect(img, 75, 161, 5, 7, trim)
	streetRect(img, 77, 163, 2, 3, roofDark)
	streetRect(img, 84, 161, 1, 7, trim)
	streetRect(img, 86, 167, 5, 1, trim)
	streetRect(img, 90, 161, 5, 1, trim)
	streetRect(img, 88, 163, 2, 1, trim)

	streetDisk(img, 66, 184, 12, wood)
	streetDisk(img, 66, 184, 10, trim)
	streetDisk(img, 66, 184, 8, streetC(0xf8edcf))
	for hour := 0; hour < 12; hour++ {
		angle := float64(hour) * math.Pi / 6
		hx := 66 + int(math.Round(math.Sin(angle)*7))
		hy := 184 - int(math.Round(math.Cos(angle)*7))
		streetPut(img, hx, hy, wood)
	}
	hourAngle := (float64(sc.Clock.Hour()%12)*60 + float64(sc.Clock.Minute())) / 720 * 2 * math.Pi
	minuteAngle := float64(sc.Clock.Minute()) / 60 * 2 * math.Pi
	streetLine(img, 66, 184,
		66+int(math.Round(math.Sin(hourAngle)*4)),
		184-int(math.Round(math.Cos(hourAngle)*4)), wood)
	streetLine(img, 66, 184,
		66+int(math.Round(math.Sin(minuteAngle)*6)),
		184-int(math.Round(math.Cos(minuteAngle)*6)), streetMix(wood, streetC(0xb5483c), 600))
	streetPut(img, 66, 184, streetC(0xb5483c))

	streetStationPane(sc, 23, 207, 24, 35, warmCore, warmMid, warmDim)
	streetStationPane(sc, 85, 207, 23, 35, warmCore, warmMid, warmDim)
	streetStationDoor(sc, 54, 211, 24, 62, warmCore, warmMid, warmDim)

	// Platform details, hanging station lamp and bench.
	streetRect(img, 11, 258, 4, 17, metal)
	streetRect(img, 9, 255, 8, 4, wood)
	streetRect(img, 10, 259, 6, 3, warmCore)
	if sc.Night || sc.Warm {
		streetDiskBlend(img, 13, 260, 11, warmMid, 45)
	}
	streetRect(img, 89, 272, 19, 2, wood)
	streetRect(img, 91, 274, 2, 5, metal)
	streetRect(img, 104, 274, 2, 5, metal)
	streetRect(img, 90, 269, 17, 3, streetMix(wood, trim, 250))
	streetRect(img, 7, 269, 6, 3, streetMix(trim, t.WalkLit, 320))
	streetRect(img, 7, 271, 6, 1, wallDark)
}

func streetStationPane(sc *streetScene, x, y, w, h int, core, mid, dim color.RGBA) {
	img := sc.Img
	streetRect(img, x-2, y-2, w+4, h+4, streetMix(sc.Tone.WindowFrame, dim, 260))
	for row := 0; row < h; row++ {
		cut := 0
		if row < 3 {
			cut = 3 - row
		}
		for col := cut; col < w-cut; col++ {
			t := 380 + int(streetNoise(x+col, y+row, sc.Salt+7)%280)
			if sc.Night || sc.Warm {
				t += 260
			}
			var px color.RGBA
			if t > 720 {
				px = streetMix(mid, core, (t-720)*3)
			} else {
				px = streetMix(dim, mid, t*1000/720)
			}
			streetPut(img, x+col, y+row, px)
		}
	}
	streetRect(img, x+w/2, y+2, 1, h-4, streetMix(sc.Tone.WindowFrame, dim, 240))
	streetRect(img, x, y+h/2, w, 1, streetMix(sc.Tone.WindowFrame, dim, 220))
	streetRect(img, x-1, y+h+2, w+2, 2, streetC(0xd5bc94))
	if sc.Night || sc.Warm {
		for row := 3; row < h; row++ {
			streetBlend(img, x-3, y+row, mid, 35)
			streetBlend(img, x+w+2, y+row, mid, 35)
		}
	}
}

func streetStationDoor(sc *streetScene, x, y, w, h int, core, mid, dim color.RGBA) {
	img := sc.Img
	streetRect(img, x-3, y-3, w+6, h+3, streetMix(sc.Tone.Ink, dim, 460))
	for row := 0; row < h; row++ {
		cut := 0
		if row < 5 {
			cut = 4 - row
		}
		for col := cut; col < w-cut; col++ {
			t := 520 + int(streetNoise(x+col, y+row, sc.Salt+15)%260)
			colr := streetMix(dim, mid, t)
			if t > 650 {
				colr = streetMix(mid, core, (t-650)*2)
			}
			streetPut(img, x+col, y+row, colr)
		}
	}
	streetRect(img, x+w/2, y+5, 2, h-5, streetMix(sc.Tone.Ink, dim, 520))
	streetRect(img, x+4, y+h-23, w-8, 3, streetMix(streetC(0x4a302d), dim, 240))
	streetRect(img, x+7, y+h-26, 3, 3, core)
	streetRect(img, x+14, y+h-26, 4, 3, streetMix(mid, core, 360))
	streetRect(img, x-3, y+h, w+6, 3, streetC(0xd9bd97))
	streetRect(img, x-5, y+h+3, w+10, 2, sc.Tone.Walk)
	if sc.Night || sc.Warm {
		for row := 6; row < h; row++ {
			streetBlend(img, x-5, y+row, mid, 42)
			streetBlend(img, x+w+4, y+row, mid, 42)
		}
	}
}

func streetPaintWires(sc *streetScene) {
	img := sc.Img
	poles := []int{118, 282, 445, 612}
	poleCol := sc.Tone.Wire
	topCol := streetMix(sc.Tone.Wire, sc.Tone.CloudLit, 150)
	for _, px := range poles {
		streetRect(img, px-1, 98, 3, 202, poleCol)
		streetRect(img, px-1, 98, 1, 202, topCol)
		streetRect(img, px-10, 106, 21, 2, poleCol)
		streetRect(img, px-7, 113, 15, 2, poleCol)
		for _, sx := range []int{px - 9, px - 4, px + 4, px + 9} {
			streetRect(img, sx, 103, 2, 3, streetC(0x9dafbb))
		}
		streetDisk(img, px, 101, 2, streetMix(poleCol, topCol, 500))
	}
	wire := sc.Tone.Wire
	streetCurve(img, 108, 150, 118, 107, 6, wire)
	for i := 0; i < len(poles)-1; i++ {
		streetCurve(img, poles[i], 107, poles[i+1], 107, 12, wire)
		streetCurve(img, poles[i], 114, poles[i+1], 114, 9, streetMix(wire, sc.Tone.RoadLit, 180))
	}
	streetCurve(img, poles[3], 107, 632, 101, 3, wire)
	// A pair of tiny sparrows resting between rooftop wires and sky.
	for i := 0; i < 2; i++ {
		bx := 342 + i*8
		by := 117 + i
		streetRect(img, bx, by, 3, 3, streetMix(sc.Tone.Ink, streetC(0x795c4c), 420))
		streetPut(img, bx, by-1, streetMix(sc.Tone.Ink, streetC(0x795c4c), 420))
		streetPut(img, bx+3, by, streetC(0xc58a52))
	}
}

func streetLookFor(kind int) streetShopLook {
	switch streetClamp(kind, 0, streetKindCount()-1) {
	case 0:
		return streetShopLook{streetC(0x875049), streetC(0xae6b59), streetC(0xf0d7aa), streetC(0x4e6472), streetC(0x708997), streetC(0x6da7c8)}
	case 1:
		return streetShopLook{streetC(0x65784e), streetC(0x879768), streetC(0xe8d49a), streetC(0x36514b), streetC(0x52736a), streetC(0xd9a64c)}
	case 2:
		return streetShopLook{streetC(0xd09380), streetC(0xedb195), streetC(0xf8e1bd), streetC(0x765169), streetC(0x9d6c86), streetC(0xf18ca4)}
	case 3:
		return streetShopLook{streetC(0xc68b52), streetC(0xe4ae6d), streetC(0xf5ddb0), streetC(0x693d35), streetC(0x89564a), streetC(0xd65b59)}
	case 4:
		return streetShopLook{streetC(0xa34b43), streetC(0xc46755), streetC(0xead2a2), streetC(0x40343a), streetC(0x5c4d54), streetC(0xdfb45a)}
	case 5:
		return streetShopLook{streetC(0x58677a), streetC(0x77899b), streetC(0xdfddd0), streetC(0x333d4c), streetC(0x4e5d70), streetC(0xd0aa57)}
	case 6:
		return streetShopLook{streetC(0x3f6e6b), streetC(0x598f87), streetC(0xe8d9b3), streetC(0x2e3f4b), streetC(0x455d6a), streetC(0xf09c4b)}
	case 7:
		return streetShopLook{streetC(0x705077), streetC(0x8f6c96), streetC(0xe5d0ca), streetC(0x3c324b), streetC(0x58496a), streetC(0xf06aa8)}
	case 8:
		return streetShopLook{streetC(0x5d7c8b), streetC(0x7e9eac), streetC(0xe7dcc4), streetC(0x38495d), streetC(0x50667c), streetC(0xf0c56a)}
	default:
		return streetShopLook{streetC(0x477054), streetC(0x638a6b), streetC(0xeed9ad), streetC(0x38504a), streetC(0x4e695f), streetC(0xdc6655)}
	}
}

func streetLightLook(index int) (color.RGBA, color.RGBA, color.RGBA) {
	switch index {
	case 1:
		return streetC(0xeaf7ff), streetC(0xb9ddf4), streetC(0x6284a8)
	case 2:
		return streetC(0xd9ffe6), streetC(0x70d5ae), streetC(0x2b776c)
	case 3:
		return streetC(0xffd9f4), streetC(0xff65b8), streetC(0x73336d)
	case 4:
		return streetC(0xffe1aa), streetC(0xe48643), streetC(0x843c27)
	default:
		return streetC(0xffe8a8), streetC(0xf3b75e), streetC(0xa25f36)
	}
}

func streetShopHeight(sc *streetScene, shop streetShop, front bool) int {
	h := int((shop.Owner>>17)%17) + int(streetNoise(int(shop.Owner), sc.Phase, sc.Salt)%7)
	if front {
		return 76 + h
	}
	return 67 + h
}

func streetDrawPageMarker(img *image.RGBA, x, y, number int, col color.RGBA) {
	digits := []int{number / 10, number % 10}
	start := 0
	if digits[0] == 0 {
		start = 1
	}
	cursor := 0
	for i := start; i < 2; i++ {
		pattern := streetDigitPattern(streetClamp(digits[i], 0, 9))
		for py := 0; py < 5; py++ {
			for px := 0; px < 3; px++ {
				if pattern[py*3+px] == '1' {
					streetPut(img, x+cursor+px, y+py, col)
				}
			}
		}
		cursor += 4
	}
}

func streetPaintEmptyLot(sc *streetScene, slot, x, baseY, w int, front bool) {
	img := sc.Img
	line := streetMix(sc.Tone.WalkLit, sc.Tone.Ink, 240)
	if front {
		wood := streetMix(streetC(0x8e6a4c), sc.Tone.Ink, 160)
		woodHi := streetMix(wood, sc.Tone.WalkLit, 360)
		streetRect(img, x+2, baseY-4, w-4, 3, streetMix(sc.Tone.WalkLit, sc.Tone.Ink, 340))
		for xx := x + 4; xx < x+w-4; xx += 5 {
			streetRect(img, xx, baseY-4, 1, 3, line)
		}
		// A low timber frame makes empty plots look ready for a new shop.
		for _, px := range []int{x + 3, x + w - 5} {
			streetRect(img, px, baseY-37, 2, 34, wood)
			streetRect(img, px, baseY-37, 1, 34, woodHi)
		}
		streetRect(img, x+3, baseY-37, w-6, 2, wood)
		streetRect(img, x+3, baseY-20, w-6, 1, streetMix(wood, sc.Tone.Walk, 480))
		for k := 0; k < 16; k += 3 {
			streetPut(img, x+5+k, baseY-34+k*2, woodHi)
		}
		streetLine(img, x+5, baseY-35, x+w-7, baseY-22, streetMix(wood, sc.Tone.Walk, 450))
		streetRect(img, x+w/2-7, baseY-31, 14, 11, streetMix(sc.Tone.WalkLit, sc.Tone.Bottom, 260))
		streetFrame(img, x+w/2-7, baseY-31, 14, 11, sc.Tone.Ink)
		streetDrawPageMarker(img, x+w/2-5, baseY-28, slot+1, sc.Tone.Ink)
		for k := 0; k < 4; k++ {
			gx := x + 4 + int(streetNoise(slot, k, sc.Salt+11)%uint32(w-8))
			streetPut(img, gx, baseY-2, streetC(0x6f8a58))
			streetPut(img, gx+1, baseY-3, streetC(0x86a068))
			streetPut(img, gx+2, baseY-2, streetC(0x6f8a58))
		}
	} else {
		streetRect(img, x+4, baseY-13, w-8, 2, line)
		for _, px := range []int{x + 7, x + w - 9} {
			streetRect(img, px, baseY-13, 1, 12, line)
		}
		streetRect(img, x+w/2-4, baseY-12, 9, 6, streetMix(sc.Tone.Walk, sc.Tone.Road, 250))
		for k := 0; k < 5; k++ {
			gx := x + 8 + k*9
			streetPut(img, gx, baseY-11, streetMix(sc.Tone.Walk, streetC(0x7c8e62), 520))
			streetPut(img, gx+1, baseY-12, streetMix(sc.Tone.Walk, streetC(0x95a672), 520))
		}
	}
}

func streetPaintBackRow(sc *streetScene) {
	for i := 0; i < 8; i++ {
		slot := 12 + i
		x := 126 + i*61
		if slot < len(sc.State.Shops) {
			shop := sc.State.Shops[slot]
			h := streetShopHeight(sc, shop, false)
			streetDrawShop(sc, shop, slot, x, 260, 56, h, false)
		} else {
			streetPaintEmptyLot(sc, slot, x, 260, 56, false)
		}
	}
}

func streetPaintFrontRow(sc *streetScene) {
	for i := 0; i < 12; i++ {
		slot := i
		x := 122 + i*41
		if slot < len(sc.State.Shops) {
			shop := sc.State.Shops[slot]
			h := streetShopHeight(sc, shop, true)
			streetDrawShop(sc, shop, slot, x, 288, 38, h, true)
		} else {
			streetPaintEmptyLot(sc, slot, x, 288, 38, true)
		}
	}
}

func streetDrawShop(sc *streetScene, shop streetShop, slot, x, baseY, w, h int, front bool) {
	img := sc.Img
	look := streetLookFor(shop.Kind)
	roofH := 8
	if !front {
		roofH = 7
	}
	top := baseY - h
	bodyTop := top + roofH
	wallDark := streetMix(look.Wall, sc.Tone.Ink, 380)
	wallShade := streetMix(look.Wall, sc.Tone.Ink, 180)
	streetRect(img, x+2, baseY, w-4, 3, streetMix(sc.Tone.Ink, sc.Tone.Road, 420))
	for yy := bodyTop; yy < baseY; yy++ {
		for xx := x; xx < x+w; xx++ {
			localX := xx - x
			localY := yy - bodyTop
			col := look.Wall
			if localX >= w-3 {
				col = wallShade
			}
			if localY%5 == 4 || (localX+(localY/5)*4)%12 == 0 {
				col = streetMix(col, wallDark, 460)
			}
			noise := streetNoise(xx, yy, sc.Salt+uint32(shop.Kind*13)) % 23
			if noise == 0 {
				col = streetMix(col, look.WallLit, 320)
			} else if noise == 1 && localX < w-3 {
				col = streetMix(col, look.WallLit, 130)
			}
			if sc.Night {
				col = streetMix(col, sc.Tone.Top, 105)
			}
			streetPut(img, xx, yy, col)
		}
	}
	streetRect(img, x, bodyTop, 2, h-roofH, look.WallLit)
	streetRect(img, x+w-2, bodyTop, 2, h-roofH, streetMix(wallDark, sc.Tone.Ink, 300))
	streetRect(img, x, baseY-5, w, 5, streetMix(wallDark, sc.Tone.Ink, 240))
	for bx := x + 1; bx < x+w-1; bx += 5 {
		streetRect(img, bx, baseY-5, 1, 5, look.Trim)
	}
	streetRect(img, x, baseY-6, w, 1, look.Trim)
	streetRect(img, x, bodyTop, w, 2, streetMix(look.Trim, wallDark, 220))

	streetPaintShopRoof(sc, shop, slot, x, top, bodyTop, w, roofH, front)

	displayX, displayY, displayW, displayH := x+4, bodyTop+13, w-17, 0
	doorX, doorY, doorW, doorH := x+w-11, baseY-27, 7, 23
	if !front {
		displayX, displayY, displayW = x+6, bodyTop+11, 24
		doorX, doorY, doorW, doorH = x+w-17, baseY-23, 8, 19
	}
	displayH = baseY - displayY - 7
	if displayH < 18 {
		displayH = 18
	}
	streetPaintShopWindow(sc, shop, displayX, displayY, displayW, displayH, front)
	streetPaintShopDoor(sc, shop, doorX, doorY, doorW, doorH, look)
	streetPaintShopSign(sc, shop, x, bodyTop, w, front)
	streetPaintShopDecor(sc, shop, x, baseY, w, bodyTop, displayX, displayY, displayW, displayH, front)
	streetPaintShopSparks(sc, shop, x, bodyTop, w)
}

func streetPaintShopRoof(sc *streetScene, shop streetShop, slot, x, top, bodyTop, w, roofH int, front bool) {
	img := sc.Img
	look := streetLookFor(shop.Kind)
	roofDark := streetMix(look.Roof, sc.Tone.Ink, 360)
	roofLight := streetMix(look.RoofLit, look.Trim, 160)
	shape := shop.Kind % 4
	switch shape {
	case 0:
		rows := roofH + 2
		for row := 0; row < rows; row++ {
			half := 2 + row*(w/2-2)/(rows-1)
			if half > w/2 {
				half = w / 2
			}
			yy := top + row
			left := x + w/2 - half
			streetRect(img, left, yy, half*2, 1, look.Roof)
			streetPut(img, left, yy, roofDark)
			streetPut(img, left+half*2-1, yy, roofDark)
			for xx := left + 2; xx < left+half*2-2; xx++ {
				if (xx+row*2)%7 == 0 {
					streetPut(img, xx, yy, roofDark)
				} else if row < 2 || (xx+row)%11 == 0 {
					streetPut(img, xx, yy, roofLight)
				}
			}
		}
		streetRect(img, x-1, bodyTop-1, w+2, 2, look.Trim)
		streetRect(img, x-1, bodyTop+1, w+2, 1, roofDark)
	case 1:
		rows := roofH + 2
		for row := 0; row < rows; row++ {
			half := w/4 + row*(w/2-w/4+2)/(rows-1)
			if half > w/2+2 {
				half = w/2 + 2
			}
			yy := top + row
			left := x + w/2 - half
			streetRect(img, left, yy, half*2, 1, look.Roof)
			streetPut(img, left, yy, roofLight)
			streetPut(img, left+half*2-1, yy, roofDark)
			for xx := left + 3; xx < left+half*2-2; xx += 5 {
				streetPut(img, xx+row%2, yy, roofDark)
			}
		}
		streetRect(img, x-2, bodyTop-1, w+4, 2, look.Trim)
		streetRect(img, x-1, bodyTop+1, w+2, 1, roofDark)
	case 2:
		rows := roofH + 1
		for row := 0; row < rows; row++ {
			half := w/3 + row*(w/2-w/3+2)/(rows-1)
			yy := top + row
			left := x + w/2 - half
			streetRect(img, left, yy, half*2, 1, look.Roof)
			if row == 0 {
				streetRect(img, left, yy, half*2, 1, roofLight)
			}
			for xx := left + 2; xx < left+half*2-2; xx += 4 {
				streetPut(img, xx+row%2*2, yy, roofDark)
			}
		}
		streetRect(img, x-2, bodyTop, w+4, 3, look.Roof)
		for xx := x - 2; xx < x+w+2; xx += 4 {
			streetRect(img, xx, bodyTop, 2, 3, look.RoofLit)
		}
		streetRect(img, x-2, bodyTop+3, w+4, 1, roofDark)
	default:
		streetRect(img, x+1, top+1, w-2, roofH, look.Roof)
		streetRect(img, x+2, top+1, w-4, 1, roofLight)
		streetRect(img, x+1, top+1, 1, roofH, roofDark)
		streetRect(img, x+w-2, top+1, 1, roofH, roofDark)
		for xx := x + 4; xx < x+w-4; xx += 7 {
			streetRect(img, xx, top+2, 4, 2, roofLight)
			streetRect(img, xx+1, top+4, 2, roofH-4, roofDark)
		}
		streetRect(img, x-1, bodyTop-1, w+2, 2, look.Trim)
		streetRect(img, x+2, top-1, w-4, 2, roofDark)
		streetRect(img, x+3, top-1, w-6, 1, roofLight)
	}
	streetRoofTopper(sc, shop, x, top, bodyTop, w, roofH, front)
	_ = slot
}

func streetRoofTopper(sc *streetScene, shop streetShop, x, top, bodyTop, w, roofH int, front bool) {
	img := sc.Img
	look := streetLookFor(shop.Kind)
	core, mid, _ := streetLightLook(shop.Light)
	switch shop.Kind {
	case 0:
		streetRect(img, x+w-12, top-3, 5, 8, streetMix(look.Wall, sc.Tone.Ink, 300))
		streetRect(img, x+w-13, top-4, 7, 2, look.Trim)
		streetRect(img, x+w-10, top-5, 1, 2, streetMix(sc.Tone.CloudLit, look.Trim, 500))
	case 1:
		streetRect(img, x+w/2-1, top-5, 2, 5, look.Roof)
		streetDisk(img, x+w/2, top-6, 2, look.Accent)
	case 2:
		streetRect(img, x+w/2-5, top-1, 10, 5, look.WallLit)
		streetRect(img, x+w/2-4, top-1, 8, 1, look.RoofLit)
		streetDisk(img, x+w/2, top-1, 3, look.Roof)
		streetRect(img, x+w/2-1, top, 2, 3, streetMix(look.Accent, core, 320))
	case 3:
		streetRect(img, x+w-12, top-4, 5, 7, streetMix(look.Roof, sc.Tone.Ink, 200))
		streetRect(img, x+w-13, top-5, 7, 2, look.Trim)
		if !sc.Rain {
			for k := 0; k < 3; k++ {
				streetBlend(img, x+w-10+(k%2), top-8-k*3, sc.Tone.CloudLit, 115-k*20)
				streetBlend(img, x+w-9-(k%2), top-10-k*3, sc.Tone.Cloud, 100-k*15)
			}
		}
	case 4:
		lx := x + w/2
		streetRect(img, lx-1, bodyTop+1, 2, 3, look.Roof)
		streetRect(img, lx-3, bodyTop+4, 6, 7, look.Accent)
		streetRect(img, lx-2, bodyTop+5, 4, 5, streetMix(core, look.Accent, 420))
		streetPut(img, lx-3, bodyTop+11, core)
		streetPut(img, lx+2, bodyTop+11, core)
	case 5:
		cx := x + w/2
		streetDisk(img, cx, top-2, 5, look.Roof)
		streetDisk(img, cx, top-2, 4, look.Trim)
		streetRect(img, cx, top-4, 1, 3, sc.Tone.Ink)
		streetPut(img, cx+1, top-2, sc.Tone.Ink)
	case 6:
		for k := 0; k < 3; k++ {
			lx := x + 8 + k*(w-16)/2
			streetRect(img, lx, top-4, 3, 5, mid)
			streetPut(img, lx+1, top-2, core)
			streetDiskBlend(img, lx+1, top-2, 4, mid, 35)
		}
	case 7:
		cx := x + w/2
		streetRect(img, cx, top-7, 1, 7, sc.Tone.Wire)
		streetRect(img, cx-5, top-6, 11, 1, sc.Tone.Wire)
		streetRect(img, cx-3, top-3, 7, 1, look.Accent)
		streetDisk(img, cx+5, top-7, 2, mid)
	case 8:
		cx := x + w/2
		streetDisk(img, cx, top-2, 4, look.Trim)
		streetDisk(img, cx, top-2, 2, look.Roof)
		streetPut(img, cx, top-2, core)
	case 9:
		streetRect(img, x+w-8, top-9, 1, 10, sc.Tone.Wire)
		streetRect(img, x+w-7, top-9, 6, 4, look.Accent)
		streetPut(img, x+w-5, top-8, core)
		streetPut(img, x+w-3, top-7, core)
	}
	if !front {
		streetRect(img, x, bodyTop+1, w, 1, streetMix(look.Roof, sc.Tone.Ink, 260))
	}
}

func streetPaintShopWindow(sc *streetScene, shop streetShop, x, y, w, h int, front bool) {
	img := sc.Img
	core, mid, dim := streetLightLook(shop.Light)
	frame := sc.Tone.WindowFrame
	alpha := 26
	if sc.Night || sc.Warm {
		alpha = 55
	}
	for yy := y - 2; yy < y+h+3; yy++ {
		streetBlend(img, x-3, yy, mid, alpha)
		streetBlend(img, x-2, yy, mid, alpha+25)
		streetBlend(img, x+w+1, yy, mid, alpha+25)
		streetBlend(img, x+w+2, yy, mid, alpha)
	}
	for xx := x - 2; xx < x+w+2; xx++ {
		streetBlend(img, xx, y-2, mid, alpha)
		streetBlend(img, xx, y+h+2, mid, alpha/2)
	}
	streetRect(img, x-2, y-2, w+4, h+4, frame)
	streetRect(img, x-1, y-1, w+2, 1, streetMix(frame, dim, 300))
	innerX, innerY, innerW, innerH := x+2, y+2, w-4, h-4
	for row := 0; row < innerH; row++ {
		for col := 0; col < innerW; col++ {
			t := 170 + int(streetNoise(innerX+col, innerY+row, sc.Salt+uint32(shop.Light*17))%290)
			t += shop.Sparks * 34
			if sc.Night || sc.Warm {
				t += 240
			}
			if t > 780 {
				streetPut(img, innerX+col, innerY+row, streetMix(mid, core, (t-780)*4))
			} else {
				streetPut(img, innerX+col, innerY+row, streetMix(dim, mid, streetClamp(t, 0, 1000)))
			}
		}
	}
	// Warm interior silhouettes and a transom give each shop a readable motif.
	streetRect(img, innerX, innerY+innerH/3, innerW, 1, streetMix(frame, dim, 420))
	streetRect(img, innerX+innerW/2, innerY, 1, innerH, streetMix(frame, dim, 330))
	streetShopMotif(sc, shop, innerX, innerY, innerW, innerH, core, mid, dim)
	streetRect(img, x-2, y+h+2, w+4, 2, streetMix(sc.Tone.CloudLit, mid, 360))
	streetRect(img, x-2, y+h+4, w+4, 1, frame)
	if !front {
		streetRect(img, x, y+h+3, w, 1, streetShopTrim(shop.Kind))
	}
}

func streetShopTrim(kind int) color.RGBA {
	return streetLookFor(kind).Trim
}

func streetShopMotif(sc *streetScene, shop streetShop, x, y, w, h int, core, mid, dim color.RGBA) {
	img := sc.Img
	wood := streetC(0x4f302b)
	bright := mid
	if sc.Night || sc.Warm {
		bright = core
	}
	switch shop.Kind {
	case 0: // books
		shelf := y + h - 8
		streetRect(img, x+1, shelf, w-2, 1, wood)
		books := []color.RGBA{streetC(0xf0d6a5), streetC(0xc95a4e), streetC(0x6d9dc2), streetC(0xdca751), streetC(0x80aa79), streetC(0xc9899e)}
		for i := 0; i < 5 && i*3+2 < w-2; i++ {
			bh := 4 + int(streetNoise(i, int(shop.Owner), sc.Salt)%3)
			bx := x + 2 + i*3
			streetRect(img, bx, shelf-bh, 2, bh, books[(i+shop.Sign)%len(books)])
			streetPut(img, bx, shelf-bh+1, core)
			streetPut(img, bx+1, shelf-2, wood)
		}
		if w >= 18 {
			streetDisk(img, x+w-4, y+4, 2, bright)
			streetRect(img, x+w-4, y+1, 1, 2, wood)
		}
	case 1: // tea
		cx, by := x+w/2, y+h-8
		streetDisk(img, cx, by-1, 4, streetMix(dim, bright, 520))
		streetRect(img, cx-3, by-4, 7, 1, bright)
		streetPut(img, cx, by-6, streetMix(dim, sc.Tone.Ink, 280))
		streetLine(img, cx+4, by-2, cx+7, by-4, streetMix(dim, bright, 520))
		streetRect(img, cx-6, by+3, 3, 2, bright)
		streetRect(img, cx+4, by+3, 3, 2, bright)
		for s := 0; s < 2; s++ {
			sx := cx - 2 + s*4
			for k := 0; k < 3; k++ {
				streetPut(img, sx+(k%2), y+4+k*2, streetMix(core, sc.Tone.CloudLit, 260))
			}
		}
	case 2: // flowers
		petals := []color.RGBA{streetC(0xf47f9b), streetC(0xffd36e), streetC(0xf5e8d0), streetC(0xd671b5)}
		sx := x + 2
		streetRect(img, sx, y+h-6, 6, 4, streetMix(wood, streetLookFor(2).Accent, 420))
		streetRect(img, sx+1, y+h-7, 4, 1, streetLookFor(2).Trim)
		for i := 0; i < 4 && x+4+i*4 < x+w-2; i++ {
			fx := x + 4 + i*4 + (i%2)*2
			fy := y + 8 + (i*5)%streetMaxInt(1, h-16)
			streetLine(img, fx, fy, fx+(i%3)-1, y+h-7, streetC(0x557f56))
			streetDisk(img, fx, fy, 2, petals[i%len(petals)])
			streetPut(img, fx, fy, streetC(0xffe596))
			streetPut(img, fx-3, fy+3, streetC(0x6e9960))
			streetPut(img, fx+2, fy+2, streetC(0x86b36f))
		}
	case 3: // bakery
		for row := 0; row < 2; row++ {
			sy := y + h - 8 - row*10
			streetRect(img, x+1, sy+4, w-2, 1, wood)
			for i := 0; i < 3 && i*5+4 < w-2; i++ {
				lx := x + 2 + i*5
				streetDisk(img, lx+2, sy+2, 2, streetC(0xe1a451))
				streetPut(img, lx+1, sy+1, streetC(0xffd58a))
				streetPut(img, lx+3, sy+2, streetC(0xb16f39))
			}
		}
	case 4: // noodles
		cx, by := x+w/2, y+h-7
		streetDisk(img, cx, by-2, 5, streetC(0xe9d4ad))
		streetRect(img, cx-5, by-2, 11, 4, streetC(0xb84e43))
		streetRect(img, cx-4, by-3, 9, 1, bright)
		streetLine(img, cx-4, by+2, cx+4, by+2, wood)
		streetLine(img, cx+2, by-5, cx+6, y+3, wood)
		for s := 0; s < 2; s++ {
			sx := cx - 2 + s*4
			for k := 0; k < 3; k++ {
				streetPut(img, sx+(k%2), y+5+k*2, streetMix(core, sc.Tone.CloudLit, 260))
			}
		}
		streetRect(img, x+3, y+3, 3, 5, streetC(0xd75b48))
		streetPut(img, x+4, y+5, bright)
	case 5: // clocks
		cx, cy := x+w/2, y+h/2
		streetDisk(img, cx-4, cy, 5, streetC(0xe9d7ad))
		streetDisk(img, cx-4, cy, 4, streetMix(wood, dim, 260))
		streetLine(img, cx-4, cy, cx-4, cy-3, bright)
		streetLine(img, cx-4, cy, cx-1, cy+1, bright)
		if w >= 18 {
			streetDisk(img, cx+4, cy+3, 3, streetC(0xe9d7ad))
			streetDisk(img, cx+4, cy+3, 2, streetMix(wood, dim, 260))
			streetPut(img, cx+4, cy+1, bright)
			streetPut(img, cx+5, cy+3, bright)
		}
	case 6: // lamps
		for i := 0; i < 3; i++ {
			lx := x + 4 + i*(w-9)/2
			ly := y + 8 + (i%2)*7
			streetRect(img, lx, ly, 3, 4, mid)
			streetPut(img, lx+1, ly+1, core)
			streetPut(img, lx+1, ly+4, core)
			streetDiskBlend(img, lx+1, ly+1, 3, mid, 48)
		}
	case 7: // records
		cx, cy := x+w/2, y+h/2+2
		r := 6
		if w < 20 || h < 24 {
			r = 4
		}
		streetDisk(img, cx, cy, r, streetC(0x252234))
		streetDisk(img, cx, cy, r-2, streetC(0x39334f))
		streetDisk(img, cx, cy, 2, bright)
		streetPut(img, cx, cy, wood)
		streetPut(img, cx-r+1, cy-r+1, streetC(0xa98bb8))
	case 8: // photo studio
		streetFrame(img, x+2, y+4, 7, 7, streetC(0xd6b97f))
		streetRect(img, x+4, y+6, 3, 3, streetC(0x7f9eac))
		streetPut(img, x+5, y+5, core)
		if w >= 22 {
			streetFrame(img, x+w-9, y+4, 7, 7, streetC(0xd6b97f))
			streetRect(img, x+w-7, y+6, 3, 3, streetC(0xb88078))
		}
		cy := y + h - 8
		streetRect(img, x+w/2-4, cy-2, 9, 6, streetC(0x353a45))
		streetDisk(img, x+w/2, cy+1, 2, streetMix(dim, bright, 520))
		streetPut(img, x+w/2, cy, core)
	case 9: // post office
		bx, by := x+2, y+h-12
		streetRect(img, bx, by, 9, 8, streetC(0xb88a58))
		streetRect(img, bx+3, by, 2, 8, streetC(0xe8d4a6))
		streetRect(img, bx+3, by+2, 4, 1, wood)
		streetRect(img, bx+1, by-4, 7, 5, streetC(0xd9c28f))
		streetLine(img, bx+1, by-4, bx+4, by-1, wood)
		streetLine(img, bx+7, by-4, bx+4, by-1, wood)
		if w >= 22 {
			streetRect(img, x+w-9, y+6, 6, 7, streetC(0x4c8066))
			streetRect(img, x+w-8, y+8, 4, 3, bright)
		}
	}
}

func streetMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func streetPaintShopDoor(sc *streetScene, shop streetShop, x, y, w, h int, look streetShopLook) {
	img := sc.Img
	core, mid, dim := streetLightLook(shop.Light)
	frame := sc.Tone.WindowFrame
	streetRect(img, x-1, y-1, w+2, h+1, frame)
	streetRect(img, x, y, w, 3, streetMix(frame, dim, 360))
	for yy := y + 3; yy < y+h; yy++ {
		for xx := x + 1; xx < x+w-1; xx++ {
			t := 220 + int(streetNoise(xx, yy, sc.Salt+uint32(shop.Sign*19))%260)
			if sc.Night || sc.Warm {
				t += 280
			}
			col := streetMix(dim, mid, streetClamp(t, 0, 1000))
			if t > 760 {
				col = streetMix(mid, core, (t-760)*4)
			}
			streetPut(img, xx, yy, col)
		}
	}
	streetRect(img, x+1, y+3, 1, h-4, streetMix(look.Wall, frame, 420))
	streetRect(img, x+w-2, y+3, 1, h-4, streetMix(look.Wall, frame, 560))
	streetRect(img, x+3, y+h/2, w-6, 1, frame)
	streetRect(img, x+w-3, y+h-8, 2, 2, core)
	streetRect(img, x-2, y+h, w+4, 2, streetMix(look.Trim, sc.Tone.WalkLit, 350))
	streetRect(img, x-3, y+h+2, w+6, 2, streetMix(sc.Tone.Walk, sc.Tone.Ink, 360))
}

func streetPaintShopSign(sc *streetScene, shop streetShop, x, bodyTop, w int, front bool) {
	img := sc.Img
	look := streetLookFor(shop.Kind)
	core, mid, dim := streetLightLook(shop.Light)
	sx := x + 5
	sw := w - 10
	sy := bodyTop + 3
	if !front {
		sx = x + 6
		sw = w - 12
	}
	switch shop.Sign {
	case 0: // timber board
		board := streetMix(streetC(0x59362c), sc.Tone.Ink, 130)
		streetRect(img, sx, sy, sw, 6, board)
		streetFrame(img, sx, sy, sw, 6, streetMix(look.Trim, core, 170))
		streetDrawSignMarks(img, sx+3, sy+2, sw-6, look.Trim, board)
		streetRect(img, sx+1, sy-1, sw-2, 1, streetMix(board, sc.Tone.CloudLit, 180))
	case 1: // cloth banner
		bx := x + w - 11
		if !front {
			bx = x + w - 12
		}
		by := bodyTop + 3
		streetRect(img, bx-1, by, 8, 15, streetMix(look.Trim, sc.Tone.Ink, 260))
		streetRect(img, bx, by+1, 6, 12, look.Accent)
		streetRect(img, bx+1, by+2, 4, 1, streetMix(core, look.Accent, 460))
		streetRect(img, bx+1, by+6, 4, 2, streetMix(look.Accent, dim, 350))
		streetRect(img, bx+1, by+10, 4, 1, streetMix(core, look.Accent, 440))
		streetRect(img, bx+2, by+13, 2, 2, look.Accent)
		if sc.Night || sc.Warm {
			streetBlend(img, bx+3, by+5, mid, 55)
			streetBlend(img, bx+3, by+9, mid, 42)
		}
	case 2: // illuminated box
		streetRect(img, sx-1, sy-1, sw+2, 8, streetMix(sc.Tone.WindowFrame, dim, 180))
		for yy := sy; yy < sy+6; yy++ {
			for xx := sx; xx < sx+sw; xx++ {
				t := 540 + int(streetNoise(xx, yy, sc.Salt+73)%260)
				col := streetMix(mid, core, t)
				streetPut(img, xx, yy, col)
			}
		}
		streetDrawSignMarks(img, sx+3, sy+2, sw-6, streetMix(dim, sc.Tone.Ink, 360), core)
		for yy := sy - 2; yy < sy+8; yy++ {
			streetBlend(img, sx-3, yy, mid, 50)
			streetBlend(img, sx+sw+2, yy, mid, 50)
		}
	case 3: // brass lettering
		brass := streetC(0xe2bc63)
		shadow := streetMix(look.Wall, sc.Tone.Ink, 540)
		streetRect(img, sx+1, sy+1, sw-2, 1, shadow)
		for k := 0; k < 3; k++ {
			gx := sx + 2 + k*(sw-7)/2
			streetRect(img, gx+1, sy+2, 3, 1, shadow)
			streetRect(img, gx, sy+1, 4, 1, streetMix(brass, core, 260))
			streetRect(img, gx+1, sy+3, 3, 1, brass)
			streetPut(img, gx+2, sy+4, streetMix(brass, dim, 360))
		}
	}
}

func streetDrawSignMarks(img *image.RGBA, x, y, w int, light, dark color.RGBA) {
	if w <= 2 {
		return
	}
	for k := 0; k < 3 && x+2+k*5 < x+w; k++ {
		gx := x + k*5
		streetRect(img, gx, y, 3, 1, light)
		streetRect(img, gx+1, y+1, 1, 1, light)
		streetRect(img, gx, y+2, 3, 1, dark)
	}
}

func streetPaintShopDecor(sc *streetScene, shop streetShop, x, baseY, w, bodyTop, displayX, displayY, displayW, displayH int, front bool) {
	img := sc.Img
	look := streetLookFor(shop.Kind)
	core, mid, _ := streetLightLook(shop.Light)
	switch shop.Decor {
	case 0: // flower box
		fx, fy := displayX+1, displayY+displayH+4
		streetRect(img, fx, fy, displayW-2, 3, streetMix(streetC(0x6a4735), sc.Tone.Ink, 160))
		streetRect(img, fx, fy, displayW-2, 1, look.Trim)
		for i := 0; i < displayW-4; i += 3 {
			streetPut(img, fx+1+i, fy-2, streetC(0x6e9b5f))
			streetPut(img, fx+1+i, fy-1, streetC(0x8ab775))
			streetPut(img, fx+2+i, fy-1, streetC(0x6e9b5f))
			bloom := look.Accent
			if i%2 == 0 {
				bloom = core
			}
			streetPut(img, fx+i, fy-1, bloom)
		}
	case 1: // wind chimes
		cx := x + w - 6
		cy := bodyTop + 8
		streetRect(img, cx, cy, 1, 10, sc.Tone.Wire)
		for k := 0; k < 3; k++ {
			streetRect(img, cx-2+k*2, cy+4+k%2*2, 1, 4, streetMix(core, look.Accent, 520))
			streetPut(img, cx-2+k*2, cy+7+k%2*2, mid)
		}
		streetRect(img, cx-2, cy+1, 5, 1, look.Trim)
	case 2: // post box
		px, py := x+2, baseY-12
		streetRect(img, px, py+2, 6, 9, streetMix(streetC(0xb54d45), sc.Tone.Ink, 120))
		streetRect(img, px+1, py, 4, 2, streetC(0xcf6456))
		streetRect(img, px+1, py+4, 4, 1, streetC(0x342932))
		streetRect(img, px, py+10, 6, 1, streetC(0x3a3038))
		streetPut(img, px+4, py+7, core)
	case 3: // potted plant
		px, py := x+2, baseY-10
		streetRect(img, px+1, py+6, 5, 4, streetMix(look.Accent, sc.Tone.Ink, 220))
		streetRect(img, px, py+5, 7, 2, look.Accent)
		streetLine(img, px+3, py+5, px+3, py-3, streetC(0x5b8758))
		streetLine(img, px+3, py+2, px, py-1, streetC(0x6f9e66))
		streetLine(img, px+3, py+1, px+6, py-3, streetC(0x6f9e66))
		streetDisk(img, px+3, py-4, 2, streetC(0x79aa6d))
		streetPut(img, px+1, py-2, streetC(0x98c185))
		streetPut(img, px+5, py-4, core)
	case 4: // bunting flags
		fy := bodyTop - 1
		colors := []color.RGBA{look.Accent, core, look.Trim, mid}
		for i := 0; i < 7 && x+4+i*5 < x+w-4; i++ {
			fx := x + 4 + i*5
			streetPut(img, fx, fy, sc.Tone.Wire)
			streetRect(img, fx, fy+1, 3, 2, colors[i%len(colors)])
			streetPut(img, fx+1, fy+3, colors[i%len(colors)])
		}
	case 5: // sidewalk bench
		bx, by := x+1, baseY-8
		streetRect(img, bx, by, 16, 2, streetMix(streetC(0x9a6f47), sc.Tone.Ink, 140))
		streetRect(img, bx+1, by-3, 14, 1, streetC(0xb68455))
		streetRect(img, bx+2, by+2, 2, 5, sc.Tone.Wire)
		streetRect(img, bx+12, by+2, 2, 5, sc.Tone.Wire)
		streetPut(img, bx, by, core)
	}
	_ = front
}

func streetPaintShopSparks(sc *streetScene, shop streetShop, x, bodyTop, w int) {
	count := streetClamp(shop.Sparks, 0, streetMaxSparks)
	if count == 0 {
		return
	}
	img := sc.Img
	core, mid, _ := streetLightLook(shop.Light)
	start, end := x+4, x+w-5
	last := start
	for i := 0; i < count; i++ {
		pos := start
		if count > 1 {
			pos = start + i*(end-start)/(count-1)
		}
		if i > 0 {
			streetLine(img, last, bodyTop-2, pos, bodyTop-2, streetMix(sc.Tone.Wire, mid, 320))
		}
		last = pos
		if sc.Night || sc.Warm {
			streetDiskBlend(img, pos, bodyTop-2, 4, mid, 46)
		}
		streetRect(img, pos-1, bodyTop-3, 2, 2, core)
		streetPut(img, pos, bodyTop-4, mid)
		streetPut(img, pos-1, bodyTop-1, streetMix(mid, sc.Tone.WalkLit, 350))
	}
	if count >= 6 {
		for fx := x + 7; fx < x+w-7; fx += 8 {
			streetRect(img, fx, bodyTop+2, 3, 2, core)
			streetPut(img, fx+1, bodyTop+4, mid)
		}
	}
}

func streetPaintLamps(sc *streetScene) {
	img := sc.Img
	positions := []int{117, 281, 445, 615}
	core, mid, _ := streetLightLook(0)
	for _, lx := range positions {
		streetRect(img, lx, 238, 2, 69, sc.Tone.Wire)
		streetRect(img, lx, 238, 1, 69, streetMix(sc.Tone.Wire, sc.Tone.WalkLit, 230))
		streetRect(img, lx-3, 236, 8, 2, sc.Tone.Ink)
		streetRect(img, lx-2, 238, 6, 6, streetMix(sc.Tone.Ink, mid, 360))
		streetRect(img, lx-1, 239, 4, 4, core)
		streetRect(img, lx-3, 234, 8, 2, streetMix(sc.Tone.Ink, sc.Tone.WalkLit, 220))
		streetPut(img, lx+1, 233, sc.Tone.Wire)
		streetRect(img, lx-2, 305, 6, 3, streetMix(sc.Tone.Ink, mid, 420))
		if sc.Night || sc.Warm || sc.Rain {
			streetDiskBlend(img, lx+1, 241, 15, mid, 26)
			if sc.Night || sc.Rain {
				streetDiskBlend(img, lx+1, 241, 8, core, 38)
			}
			for row := 0; row < 10; row++ {
				half := 5 + row*2
				alpha := 46 - row*3
				for xx := lx + 1 - half; xx <= lx+1+half; xx++ {
					if streetNoise(xx, row, sc.Salt+201)%3 != 0 {
						streetBlend(img, xx, 300+row, mid, alpha)
					}
				}
			}
		}
	}
}

func streetPaintReflections(sc *streetScene) {
	for i := 0; i < len(sc.State.Shops) && i < 12; i++ {
		shop := sc.State.Shops[i]
		core, mid, dim := streetLightLook(shop.Light)
		cx := 122 + i*41 + 19
		strength := 2
		if sc.Night || sc.Rain || sc.Phase == 3 {
			strength = 4
		}
		if shop.Sparks >= 4 {
			strength++
		}
		streetReflectShards(sc, cx, 307, strength, core, mid, dim, i)
	}
	// Station doorway and the four street lamps also spill onto the paving.
	for _, item := range []struct {
		X, Y, W, H int
	}{{56, 296, 20, 25}, {117, 309, 7, 23}, {281, 309, 7, 23}, {445, 309, 7, 23}, {615, 309, 7, 23}} {
		core, mid, _ := streetLightLook(0)
		streetReflectShards(sc, item.X+item.W/2, item.Y, 3, core, mid, streetC(0x9d653f), item.X)
	}
}

func streetReflectShards(sc *streetScene, cx, startY, strength int, core, mid, dim color.RGBA, salt int) {
	img := sc.Img
	alpha := 42
	if sc.Night || sc.Rain {
		alpha = 86
	} else if sc.Warm {
		alpha = 58
	}
	for k := 0; k < strength*3+2; k++ {
		px := cx - 8 + int(streetNoise(salt, k, sc.Salt+301)%17)
		py := startY + k*3 + int(streetNoise(k, salt, sc.Salt+303)%5)
		pw := 1 + int(streetNoise(k, salt, sc.Salt+307)%4)
		ph := 3 + int(streetNoise(salt, k, sc.Salt+311)%7)
		if py+ph > 346 {
			ph = 346 - py
		}
		col := mid
		if k%4 == 0 {
			col = core
		} else if k%5 == 0 {
			col = dim
		}
		for yy := 0; yy < ph; yy++ {
			for xx := 0; xx < pw; xx++ {
				if streetNoise(px+xx, py+yy, sc.Salt+317)%4 != 0 {
					streetBlend(img, px+xx, py+yy, col, alpha-yy*5)
				}
			}
		}
	}
}

func streetPaintMist(sc *streetScene) {
	if sc.Weather != 8 {
		return
	}
	img := sc.Img
	for band := 0; band < 9; band++ {
		y := 132 + band*14
		start := (int(sc.Salt) + band*97) % 140
		for x := start - 80; x < streetRenderW; x++ {
			t := (x - start) * 1000 / (streetRenderW - start + 1)
			if t < 0 || t > 1000 {
				continue
			}
			alpha := 24 + band%3*6
			if streetNoise(x/3, band, sc.Salt+401)%5 != 0 {
				streetBlend(img, x, y, sc.Tone.CloudLit, alpha)
				streetBlend(img, x, y+1, sc.Tone.Cloud, alpha/2)
			}
		}
	}
}

func streetPaintCat(sc *streetScene) {
	img := sc.Img
	cx := 588 + int(sc.Salt%8)
	base := 306
	fur := streetMix(streetC(0xb8734e), sc.Tone.Ink, 230)
	furLit := streetMix(fur, sc.Tone.CloudLit, 300)
	furDark := streetMix(fur, sc.Tone.Ink, 360)
	cream := streetMix(streetC(0xf0d8b6), sc.Tone.WalkLit, 170)
	// Soft shadow and curling tail.
	for xx := cx - 2; xx < cx+13; xx++ {
		streetBlend(img, xx, base, sc.Tone.Ink, 110)
		streetBlend(img, xx, base+1, sc.Tone.Ink, 70)
	}
	streetLine(img, cx+6, base-3, cx+10, base-4, furDark)
	streetLine(img, cx+6, base-4, cx+10, base-5, fur)
	streetLine(img, cx+10, base-5, cx+11, base-11, fur)
	streetLine(img, cx+11, base-5, cx+12, base-12, furLit)
	streetLine(img, cx+11, base-12, cx+9, base-15, furDark)
	// Body, haunch, chest and paws.
	streetRect(img, cx+1, base-9, 7, 9, fur)
	streetRect(img, cx+2, base-8, 2, 7, furLit)
	streetRect(img, cx+4, base-7, 2, 6, cream)
	streetRect(img, cx, base-5, 4, 5, fur)
	streetRect(img, cx+3, base-2, 2, 2, furDark)
	streetRect(img, cx+6, base-1, 4, 2, furLit)
	streetPut(img, cx+8, base-1, cream)
	// Head and pointed ears.
	streetRect(img, cx, base-15, 8, 6, fur)
	streetRect(img, cx+1, base-16, 6, 2, furLit)
	streetRect(img, cx, base-17, 2, 3, fur)
	streetRect(img, cx+6, base-17, 2, 3, fur)
	streetPut(img, cx+1, base-16, streetMix(fur, streetC(0xe3a49a), 420))
	streetPut(img, cx+6, base-16, streetMix(fur, streetC(0xe3a49a), 420))
	streetRect(img, cx+2, base-12, 4, 3, cream)
	eye := streetMix(sc.Tone.Ink, streetC(0xd9b84f), 260)
	if sc.Night {
		eye = streetC(0xd6ef9b)
		if streetNoise(cx, base, sc.Salt)%2 == 0 {
			eye = streetC(0x9ee6d9)
		}
	}
	if streetNoise(cx/3, base, sc.Salt+9)%3 != 0 {
		streetPut(img, cx+2, base-13, eye)
		streetPut(img, cx+5, base-13, eye)
	}
	streetPut(img, cx+4, base-11, streetC(0xc86f72))
	streetLine(img, cx+1, base-11, cx-3, base-12, cream)
	streetLine(img, cx+7, base-11, cx+10, base-12, cream)
	streetLine(img, cx+7, base-10, cx+10, base-9, furLit)
}

func streetPaintRain(sc *streetScene) {
	if !sc.Rain {
		return
	}
	img := sc.Img
	rain := streetC(0xb9d4ed)
	for i := 0; i < 210; i++ {
		x := int(streetNoise(i, 1, sc.Salt+501)%708) - 34
		y := int(streetNoise(i, 2, sc.Salt+503)%404) - 24
		length := 4 + int(streetNoise(i, 3, sc.Salt+509)%5)
		alpha := 105 + int(streetNoise(i, 4, sc.Salt+521)%72)
		for k := 0; k < length; k++ {
			streetBlend(img, x-k/3, y+k, rain, alpha-k*8)
			if i%4 == 0 {
				streetBlend(img, x-1-k/3, y+k, rain, alpha/2)
			}
		}
	}
	for i := 0; i < 18; i++ {
		x := 12 + int(streetNoise(i, 5, sc.Salt+523)%610)
		y := 302 + int(streetNoise(i, 6, sc.Salt+529)%43)
		streetBlend(img, x, y, sc.Tone.CloudLit, 95)
		streetBlend(img, x+2, y, sc.Tone.CloudLit, 82)
		streetBlend(img, x+1, y-1, sc.Tone.CloudLit, 72)
	}
}
