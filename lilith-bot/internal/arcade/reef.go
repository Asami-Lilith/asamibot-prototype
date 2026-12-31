package arcade

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	reefStateVersion     = 1
	reefStateLimitBytes  = 96 << 10
	reefMaxPlayers       = 48
	reefDailyCasts       = 8
	reefCastCooldown     = 8 * time.Second
	reefPityLimit        = 10
	reefMaxFishCount     = 99999
	reefAquariumWidth    = 480
	reefAquariumHeight   = 300
	reefTankVisible      = 16
	reefFutureClockLimit = int64(time.Hour / time.Millisecond)
)

var reefZone = time.FixedZone("CST", 8*60*60)

type reefState struct {
	Version int                 `json:"v"`
	Players map[string]reefUser `json:"p,omitempty"`
	Group   map[int]int         `json:"g,omitempty"`
}

type reefUser struct {
	Day      string      `json:"d,omitempty"`
	Casts    int         `json:"c,omitempty"`
	Caught   map[int]int `json:"f,omitempty"`
	LastCast int64       `json:"l,omitempty"`
	Seen     int64       `json:"s,omitempty"`
	Pity     int         `json:"p,omitempty"`
}

type reefCatch struct {
	Fish        int    `json:"f"`
	Spot        int    `json:"s"`
	Tide        int    `json:"t"`
	Casts       int    `json:"c"`
	PersonalNew bool   `json:"pn,omitempty"`
	GroupNew    bool   `json:"gn,omitempty"`
	First       bool   `json:"fi,omitempty"`
	Unlocked    string `json:"-"`
}

type reefSpotDef struct {
	Name   string
	Unlock int
}

type reefFishDef struct {
	Name   string
	Tier   int
	Shape  int
	Scale  int
	Zone   int
	Spots  uint8
	Tides  uint8
	Body   color.RGBA
	Accent color.RGBA
	Dark   color.RGBA
}

func reef(in Input) Result {
	switch strings.TrimSpace(in.Command) {
	case "钓鱼":
		return reefHandleCast(in)
	case "鱼缸":
		return reefHandleAquarium(in)
	case "鱼谱":
		return reefHandleCatalog(in)
	default:
		return reefHelp(false)
	}
}

var reefSpots = [...]reefSpotDef{
	{"浅滩", 0}, {"礁盘", 3}, {"暗礁", 6}, {"深海", 10},
}

var reefTideNames = [...]string{"晨汐", "日汐", "暮汐", "星汐"}
var reefTideSpots = [...]int{0, 1, 2, 3}
var reefTierNames = [...]string{"常见", "少见", "稀有", "传说"}
var reefEcoNames = [...]string{"初生", "清朗", "繁盛", "丰饶"}

var reefSpotWeights = [...][4]uint64{
	{100, 32, 6, 0},
	{86, 42, 11, 1},
	{68, 44, 18, 3},
	{42, 36, 25, 7},
}

var reefFishTable = [...]reefFishDef{
	{"银梭鱼", 0, 0, 2, 0, 0b0111, 0b1111, color.RGBA{185, 215, 232, 255}, color.RGBA{244, 251, 255, 255}, color.RGBA{71, 118, 143, 255}},
	{"橘小丑", 0, 1, 2, 3, 0b0011, 0b0111, color.RGBA{244, 123, 32, 255}, color.RGBA{255, 243, 214, 255}, color.RGBA{100, 38, 26, 255}},
	{"黄蝴蝶", 0, 2, 2, 3, 0b0111, 0b0011, color.RGBA{255, 211, 78, 255}, color.RGBA{36, 41, 61, 255}, color.RGBA{183, 115, 32, 255}},
	{"蓝雀鲷", 0, 3, 2, 1, 0b1111, 0b1111, color.RGBA{43, 167, 224, 255}, color.RGBA{255, 213, 74, 255}, color.RGBA{19, 62, 115, 255}},
	{"青针鱼", 0, 4, 2, 0, 0b0011, 0b0111, color.RGBA{64, 201, 162, 255}, color.RGBA{201, 255, 229, 255}, color.RGBA{20, 89, 92, 255}},
	{"小圆豚", 0, 5, 2, 2, 0b1110, 0b1111, color.RGBA{241, 215, 138, 255}, color.RGBA{255, 245, 199, 255}, color.RGBA{121, 90, 50, 255}},
	{"蓝带神仙", 1, 6, 3, 1, 0b1110, 0b1111, color.RGBA{38, 113, 217, 255}, color.RGBA{244, 247, 255, 255}, color.RGBA{27, 40, 90, 255}},
	{"赤纹虾虎", 1, 7, 2, 2, 0b0101, 0b0101, color.RGBA{217, 81, 69, 255}, color.RGBA{255, 224, 168, 255}, color.RGBA{99, 42, 48, 255}},
	{"绿海马", 1, 8, 2, 3, 0b0110, 0b1111, color.RGBA{103, 201, 87, 255}, color.RGBA{242, 228, 107, 255}, color.RGBA{37, 93, 57, 255}},
	{"墨纹海鳝", 1, 9, 3, 2, 0b1100, 0b1100, color.RGBA{29, 90, 82, 255}, color.RGBA{122, 215, 180, 255}, color.RGBA{16, 45, 53, 255}},
	{"霞光鹦嘴", 1, 10, 2, 3, 0b0010, 0b0111, color.RGBA{32, 182, 174, 255}, color.RGBA{255, 122, 140, 255}, color.RGBA{21, 91, 115, 255}},
	{"云纹鳐", 2, 11, 3, 2, 0b1101, 0b1111, color.RGBA{49, 75, 122, 255}, color.RGBA{155, 200, 237, 255}, color.RGBA{24, 36, 62, 255}},
	{"星灯鱼", 2, 12, 2, 1, 0b1000, 0b1000, color.RGBA{36, 53, 138, 255}, color.RGBA{100, 245, 255, 255}, color.RGBA{16, 22, 54, 255}},
	{"锤头鲨", 2, 13, 3, 0, 0b1000, 0b1111, color.RGBA{129, 153, 168, 255}, color.RGBA{217, 231, 232, 255}, color.RGBA{52, 75, 92, 255}},
	{"月冠翻车鱼", 2, 14, 3, 1, 0b1000, 0b0011, color.RGBA{122, 184, 217, 255}, color.RGBA{231, 247, 242, 255}, color.RGBA{49, 89, 118, 255}},
	{"金帆旗鱼", 3, 15, 3, 0, 0b1100, 0b1100, color.RGBA{255, 194, 63, 255}, color.RGBA{255, 242, 168, 255}, color.RGBA{156, 79, 34, 255}},
}

func reefHelp(full bool) Result {
	if !full {
		return Result{Text: "可选指令：#钓鱼 [钓点]、#鱼缸、#鱼谱。首发 #钓鱼 浅滩 下第一竿。"}
	}
	return Result{Text: "【礁湾钓鱼】发 #钓鱼 浅滩，也可填 礁盘/暗礁/深海；不填会跟潮选点。\n每日 8 竿、间隔 8 秒；稀有鱼随潮汐与群鱼缸生态加成。\n先发 #钓鱼 浅滩，随后 #鱼谱 看记录、#鱼缸 看群鱼。"}
}

func reefNow(t time.Time) time.Time {
	if t.IsZero() {
		return time.Now().In(reefZone)
	}
	return t.In(reefZone)
}

func reefLoadState(raw json.RawMessage) (reefState, bool) {
	clean := bytes.TrimSpace(raw)
	if len(clean) == 0 || bytes.Equal(clean, []byte("null")) {
		return reefState{Version: reefStateVersion}, false
	}
	if len(clean) > reefStateLimitBytes {
		return reefState{Version: reefStateVersion}, true
	}
	var st reefState
	if err := json.Unmarshal(clean, &st); err != nil || (st.Version != 0 && st.Version != reefStateVersion) {
		return reefState{Version: reefStateVersion}, true
	}
	st.Version = reefStateVersion
	st, changed := reefSanitizeState(st)
	return st, changed
}

func reefValidHex(s string) bool {
	if len(s) == 0 || len(s) > 32 {
		return false
	}
	for i := range len(s) {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func reefValidDate(s string) bool {
	if len(s) != 10 {
		return false
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func reefClamp(v, low, high int) int {
	if v < low {
		return low
	}
	if v > high {
		return high
	}
	return v
}

func reefUserHash(user string) string {
	return strconv.FormatUint(seed("reef-user", user), 16)
}

func reefKeyHash(key string) string {
	return strconv.FormatUint(seed("reef-event", key), 16)
}

func reefWho(user string) string {
	if name := strings.TrimSpace(alias(user)); name != "" {
		return name
	}
	return "海风客"
}

func reefTideAt(now time.Time) (int, time.Duration) {
	minute := now.Hour()*60 + now.Minute()
	index, end := 3, 5*60
	switch {
	case minute >= 5*60 && minute < 11*60:
		index, end = 0, 11*60
	case minute >= 11*60 && minute < 17*60:
		index, end = 1, 17*60
	case minute >= 17*60 && minute < 22*60:
		index, end = 2, 22*60
	case minute >= 22*60:
		index, end = 3, 24*60+5*60
	}
	remain := time.Duration(end-minute)*time.Minute -
		time.Duration(now.Second())*time.Second -
		time.Duration(now.Nanosecond())
	if remain < 0 {
		remain = 0
	}
	return index, remain
}

func reefFormatWait(d time.Duration) string {
	if d < time.Minute {
		return "不足 1 分钟"
	}
	minutes := int((d + time.Minute - 1) / time.Minute)
	if minutes < 60 {
		return strconv.Itoa(minutes) + " 分钟"
	}
	hours, rest := minutes/60, minutes%60
	if rest == 0 {
		return strconv.Itoa(hours) + " 小时"
	}
	return fmt.Sprintf("%d 小时 %d 分", hours, rest)
}

func reefSanitizeState(st reefState) (reefState, bool) {
	changed := false
	group := make(map[int]int, len(st.Group))
	for id, count := range st.Group {
		if id < 0 || id >= len(reefFishTable) || count <= 0 {
			changed = true
			continue
		}
		if count > reefMaxFishCount {
			count, changed = reefMaxFishCount, true
		}
		group[id] = count
	}
	if len(group) != len(st.Group) {
		changed = true
	}
	if len(group) == 0 {
		group = nil
	}
	st.Group = group

	players := make(map[string]reefUser, len(st.Players))
	for key, p := range st.Players {
		if !reefValidHex(key) {
			changed = true
			continue
		}
		if p.Day != "" && !reefValidDate(p.Day) {
			p.Day, p.Casts, changed = "", 0, true
		}
		if p.Casts < 0 || p.Casts > reefDailyCasts {
			p.Casts, changed = reefClamp(p.Casts, 0, reefDailyCasts), true
		}
		if p.Pity < 0 || p.Pity > reefPityLimit {
			p.Pity, changed = reefClamp(p.Pity, 0, reefPityLimit), true
		}
		if p.LastCast < 0 {
			p.LastCast, changed = 0, true
		}
		if p.Seen < 0 {
			p.Seen, changed = 0, true
		}
		caught := make(map[int]int, len(p.Caught))
		for id, count := range p.Caught {
			if id < 0 || id >= len(reefFishTable) || count <= 0 {
				changed = true
				continue
			}
			if count > reefMaxFishCount {
				count, changed = reefMaxFishCount, true
			}
			caught[id] = count
		}
		if len(caught) != len(p.Caught) {
			changed = true
		}
		if len(caught) == 0 {
			changed = true
			continue
		}
		p.Caught = caught
		players[key] = p
	}
	if len(players) > reefMaxPlayers {
		keys := make([]string, 0, len(players))
		for key := range players {
			keys = append(keys, key)
		}
		sort.Slice(keys, func(i, j int) bool {
			if players[keys[i]].Seen != players[keys[j]].Seen {
				return players[keys[i]].Seen > players[keys[j]].Seen
			}
			return keys[i] < keys[j]
		})
		for _, key := range keys[reefMaxPlayers:] {
			delete(players, key)
		}
		changed = true
	}
	if len(players) != len(st.Players) {
		changed = true
	}
	if len(players) == 0 {
		players = nil
	}
	st.Players = players
	return st, changed
}

func reefFindSpot(name string) (int, bool) {
	for i, spot := range reefSpots {
		if name == spot.Name {
			return i, true
		}
	}
	return 0, false
}

func reefSpotUnlocked(spot int, group map[int]int) bool {
	return spot >= 0 && spot < len(reefSpots) && len(group) >= reefSpots[spot].Unlock
}

func reefAutoSpot(group map[int]int, tide int) int {
	for i := reefTideSpots[tide]; i >= 0; i-- {
		if reefSpotUnlocked(i, group) {
			return i
		}
	}
	return 0
}

func reefEco(group map[int]int) (score int, label string, bonus int) {
	if len(group) == 0 {
		return 0, reefEcoNames[0], 0
	}
	unique, total, maxCount, rareUnique := 0, 0, 0, 0
	var zones uint8
	for id, count := range group {
		if id < 0 || id >= len(reefFishTable) || count <= 0 {
			continue
		}
		fish := reefFishTable[id]
		unique++
		total += count
		if count > maxCount {
			maxCount = count
		}
		zones |= 1 << uint(fish.Zone)
		if fish.Tier >= 2 {
			rareUnique++
		}
	}
	zoneCount := 0
	for z := range 4 {
		if zones&(1<<uint(z)) != 0 {
			zoneCount++
		}
	}
	score = 24 + unique*3 + zoneCount*4 + rareUnique*2
	if total >= 12 && maxCount*100/total > 52 {
		score -= (maxCount*100/total - 50) / 5
	}
	score = reefClamp(score, 8, 100)
	switch {
	case score >= 80:
		return score, reefEcoNames[3], 12
	case score >= 60:
		return score, reefEcoNames[2], 8
	case score >= 35:
		return score, reefEcoNames[1], 4
	default:
		return score, reefEcoNames[0], 0
	}
}

func reefProgressHint(unique int) string {
	for _, spot := range reefSpots[1:] {
		if unique < spot.Unlock {
			return fmt.Sprintf("距解锁%s还差 %d 种", spot.Name, spot.Unlock-unique)
		}
	}
	return "全钓点已解锁"
}

func reefRecordStats(caught map[int]int) (species, total, rare int) {
	for id, count := range caught {
		if id < 0 || id >= len(reefFishTable) || count <= 0 {
			continue
		}
		species++
		total += count
		if reefFishTable[id].Tier >= 2 {
			rare += count
		}
	}
	return species, total, rare
}

func reefPrunePlayers(st *reefState, current string) {
	if len(st.Players) <= reefMaxPlayers {
		return
	}
	keys := make([]string, 0, len(st.Players))
	for key := range st.Players {
		if key != current {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := st.Players[keys[i]], st.Players[keys[j]]
		if a.Seen != b.Seen {
			return a.Seen < b.Seen
		}
		return keys[i] < keys[j]
	})
	for i := 0; i < len(st.Players)-reefMaxPlayers && i < len(keys); i++ {
		delete(st.Players, keys[i])
	}
}

func reefFishEligible(id, spot, tide int) bool {
	if id < 0 || id >= len(reefFishTable) {
		return false
	}
	f := reefFishTable[id]
	if f.Spots&(1<<uint(spot)) == 0 || f.Tides&(1<<uint(tide)) == 0 {
		return false
	}
	return f.Shape != 11 || spot != 0 || tide == 0
}

func reefChooseFish(userKey, chat, day, keyHash string, cast, spot, tide int, group map[int]int, pity int) int {
	_, _, ecoBonus := reefEco(group)
	active := spot == reefTideSpots[tide]
	weights := make([]uint64, len(reefFishTable))
	var total uint64
	for id, f := range reefFishTable {
		if !reefFishEligible(id, spot, tide) {
			continue
		}
		weight := reefSpotWeights[spot][f.Tier]
		if weight == 0 {
			continue
		}
		if f.Tier >= 1 {
			if active {
				if f.Tier >= 2 {
					weight = weight * 170 / 100
				} else {
					weight = weight * 120 / 100
				}
			} else if f.Tier >= 2 {
				weight = weight * 60 / 100
			}
		}
		if f.Tier >= 2 {
			weight = weight * uint64(100+ecoBonus) / 100
			if pity >= reefPityLimit {
				weight *= 3
			}
		}
		if weight < 1 {
			weight = 1
		}
		weights[id] = weight
		total += weight
	}
	if total == 0 {
		return 0
	}
	roll := seed("reef-cast", userKey, chat, day, keyHash,
		strconv.Itoa(cast), strconv.Itoa(spot), strconv.Itoa(tide)) % total
	var seen uint64
	for id, weight := range weights {
		seen += weight
		if weight > 0 && roll < seen {
			return id
		}
	}
	return 0
}

func reefCatchText(who string, r reefCatch) string {
	f := reefFishTable[r.Fish]
	active := r.Spot == reefTideSpots[r.Tide]
	suffix := ""
	if active {
		suffix = "·顺势"
	}
	lead := who + " 在"
	if r.First {
		lead = who + " 首次出海，在"
	}
	record := "已入缸"
	switch {
	case r.PersonalNew && r.GroupNew:
		record = "个人与群图鉴 +1"
	case r.PersonalNew:
		record = "个人新收录"
	case r.GroupNew:
		record = "群鱼缸新收录"
	}
	if r.Unlocked != "" {
		record += "，解锁" + r.Unlocked
	}
	return fmt.Sprintf("%s【%s·%s%s】钓上「%s」（%s，%s）。\n今日 %d/%d 竿，每竿间隔 %d 秒；发 #鱼谱 选钓点，发 #鱼缸 看群鱼。",
		lead, reefTideNames[r.Tide], reefSpots[r.Spot].Name, suffix,
		f.Name, reefTierNames[f.Tier], record, r.Casts, reefDailyCasts,
		int(reefCastCooldown/time.Second))
}

func reefHandleCast(in Input) Result {
	now := reefNow(in.Now)
	today := now.Format("2006-01-02")
	nowMillis := now.UnixMilli()
	tide, _ := reefTideAt(now)
	st, repaired := reefLoadState(in.State)
	userKey := reefUserHash(in.User)
	eventKey := reefKeyHash(strings.TrimSpace(in.Key))
	who := reefWho(in.User)

	args := strings.TrimSpace(in.Args)
	if args == "帮助" || args == "?" {
		return reefHelp(true)
	}
	if len(args) > 16 {
		out := Result{Text: "没找到这个钓点。可选：浅滩、礁盘、暗礁、深海；发 #鱼谱 看当前潮汐推荐。"}
		if repaired {
			out.State = st
		}
		return out
	}
	spot := 0
	if args == "" {
		spot = reefAutoSpot(st.Group, tide)
	} else {
		var ok bool
		if spot, ok = reefFindSpot(args); !ok {
			out := Result{Text: "没找到这个钓点。可选：浅滩、礁盘、暗礁、深海；发 #鱼谱 看当前潮汐推荐。"}
			if repaired {
				out.State = st
			}
			return out
		}
	}
	if !reefSpotUnlocked(spot, st.Group) {
		fallback := reefAutoSpot(st.Group, tide)
		out := Result{Text: fmt.Sprintf(
			"「%s」需本群 %d 种鱼解锁，现有 %d 种。先发 #钓鱼 %s，或发 #鱼谱 看潮汐推荐。",
			reefSpots[spot].Name, reefSpots[spot].Unlock, len(st.Group), reefSpots[fallback].Name)}
		if repaired {
			out.State = st
		}
		return out
	}

	p, exists := st.Players[userKey]
	casts := 0
	if exists && p.Day == today {
		casts = p.Casts
	}
	if casts >= reefDailyCasts {
		out := Result{Text: "今日 8 竿已用完，明早 0 点刷新。可发 #鱼谱 选明日钓点，或 #鱼缸 看群鱼。"}
		if repaired {
			out.State = st
		}
		return out
	}
	dirty := repaired
	lastCast := p.LastCast
	if lastCast > nowMillis+reefFutureClockLimit || lastCast < 0 {
		lastCast = 0
		if exists {
			p.LastCast = 0
			st.Players[userKey] = p
		}
		dirty = true
	}
	if lastCast > 0 {
		remaining := reefCastCooldown
		if lastCast <= nowMillis {
			if elapsed := time.Duration(nowMillis-lastCast) * time.Millisecond; elapsed < reefCastCooldown {
				remaining = reefCastCooldown - elapsed
			} else {
				remaining = 0
			}
		}
		if remaining > 0 {
			sec := int((remaining + time.Second - 1) / time.Second)
			if sec < 1 {
				sec = 1
			}
			if sec > int(reefCastCooldown/time.Second) {
				sec = int(reefCastCooldown / time.Second)
			}
			out := Result{Text: fmt.Sprintf("海面仍在回稳，%d 秒后再抛竿。可发 #鱼谱 选下一处钓点，或 #鱼缸 看群鱼。", sec)}
			if dirty {
				out.State = st
			}
			return out
		}
	}
	return reefCastSuccess(in, st, p, exists, userKey, eventKey, who, today, nowMillis, casts, spot, tide)
}

func reefCastSuccess(in Input, st reefState, p reefUser, exists bool, userKey, eventKey, who, today string, nowMillis int64, casts, spot, tide int) Result {
	totalBefore := 0
	for _, count := range p.Caught {
		totalBefore += count
	}
	first := !exists || totalBefore == 0
	if st.Players == nil {
		st.Players = make(map[string]reefUser)
	}
	if st.Group == nil {
		st.Group = make(map[int]int)
	}
	if p.Caught == nil {
		p.Caught = make(map[int]int)
	}
	id := reefChooseFish(userKey, in.Chat, today, eventKey, casts+1, spot, tide, st.Group, p.Pity)
	personalNew, groupNew := p.Caught[id] == 0, st.Group[id] == 0
	if p.Caught[id] < reefMaxFishCount {
		p.Caught[id]++
	}
	if st.Group[id] < reefMaxFishCount {
		st.Group[id]++
	}
	unlocked := ""
	if groupNew {
		for i := 1; i < len(reefSpots); i++ {
			if len(st.Group) == reefSpots[i].Unlock {
				unlocked = reefSpots[i].Name
				break
			}
		}
	}
	casts++
	p.Day, p.Casts, p.LastCast, p.Seen = today, casts, nowMillis, nowMillis
	if reefFishTable[id].Tier >= 2 {
		p.Pity = 0
	} else if p.Pity < reefPityLimit {
		p.Pity++
	}
	st.Players[userKey] = p
	reefPrunePlayers(&st, userKey)
	r := reefCatch{Fish: id, Spot: spot, Tide: tide, Casts: casts, PersonalNew: personalNew, GroupNew: groupNew, First: first, Unlocked: unlocked}
	return Result{Text: reefCatchText(who, r), State: st}
}

func reefHandleCatalog(in Input) Result {
	now := reefNow(in.Now)
	today := now.Format("2006-01-02")
	tide, remain := reefTideAt(now)
	st, repaired := reefLoadState(in.State)
	userKey := reefUserHash(in.User)
	groupSpecies := len(st.Group)
	groupTotal := 0
	for _, count := range st.Group {
		groupTotal += count
	}
	ecoScore, ecoLabel, ecoBonus := reefEco(st.Group)
	recommended := reefAutoSpot(st.Group, tide)
	active := reefTideSpots[tide]
	nextTide := (tide + 1) % len(reefTideNames)

	var b strings.Builder
	fmt.Fprintf(&b, "【鱼谱·%s】\n", reefTideNames[tide])
	if p, ok := st.Players[userKey]; ok {
		species, total, rare := reefRecordStats(p.Caught)
		casts := 0
		if p.Day == today {
			casts = p.Casts
		}
		if total == 0 {
			fmt.Fprintf(&b, "你：尚未开竿，今日 %d/%d 竿。\n", casts, reefDailyCasts)
		} else {
			fmt.Fprintf(&b, "你：%d 种 / %d 尾（稀有 %d），今日 %d/%d 竿，连续未见稀有 %d/%d。\n",
				species, total, rare, casts, reefDailyCasts, p.Pity, reefPityLimit)
		}
	} else {
		fmt.Fprintf(&b, "你：尚未开竿，今日 0/%d 竿。\n", reefDailyCasts)
	}
	if groupTotal == 0 {
		fmt.Fprintf(&b, "本群：0 种 / 0 尾，%s。\n", reefProgressHint(0))
	} else if ecoBonus > 0 {
		fmt.Fprintf(&b, "本群：%d 种 / %d 尾，生态 %d·%s（稀有率 +%d%%），%s。\n",
			groupSpecies, groupTotal, ecoScore, ecoLabel, ecoBonus, reefProgressHint(groupSpecies))
	} else {
		fmt.Fprintf(&b, "本群：%d 种 / %d 尾，生态 %d·%s，%s。\n",
			groupSpecies, groupTotal, ecoScore, ecoLabel, reefProgressHint(groupSpecies))
	}
	if reefSpotUnlocked(active, st.Group) {
		fmt.Fprintf(&b, "当前%s顺势：%s；距%s %s。\n",
			reefTideNames[tide], reefSpots[active].Name, reefTideNames[nextTide], reefFormatWait(remain))
	} else {
		fmt.Fprintf(&b, "当前%s顺势：%s（需本群 %d 种）；距%s %s。\n",
			reefTideNames[tide], reefSpots[active].Name, reefSpots[active].Unlock, reefTideNames[nextTide], reefFormatWait(remain))
	}
	suffix := ""
	if recommended == active {
		suffix = " 顺势"
	}
	fmt.Fprintf(&b, "下一步：发 #钓鱼 %s%s 下竿，或 #鱼缸 看群鱼。", reefSpots[recommended].Name, suffix)
	out := Result{Text: b.String()}
	if repaired {
		out.State = st
	}
	return out
}

func reefHandleAquarium(in Input) Result {
	now := reefNow(in.Now)
	tide, _ := reefTideAt(now)
	st, repaired := reefLoadState(in.State)
	score, label, bonus := reefEco(st.Group)
	unique, total := len(st.Group), 0
	for _, count := range st.Group {
		total += count
	}
	recommended := reefAutoSpot(st.Group, tide)
	data := reefAquariumPNG(st.Group, score)
	var text string
	switch {
	case total == 0:
		text = fmt.Sprintf("【群鱼缸】空缸已注水，生态 0·%s。\n下一步：发 #钓鱼 %s 投下第一尾，发 #鱼谱 看潮汐。",
			reefEcoNames[0], reefSpots[recommended].Name)
	case unique >= len(reefFishTable):
		extra := ""
		if bonus > 0 {
			extra = fmt.Sprintf("（稀有率 +%d%%）", bonus)
		}
		text = fmt.Sprintf("【群鱼缸】%d 种 / %d 尾集齐，生态 %d·%s%s。\n下一步：发 #钓鱼 %s 刷新个人记录，或 #鱼谱 看潮汐。",
			unique, total, score, label, extra, reefSpots[recommended].Name)
	default:
		extra := ""
		if bonus > 0 {
			extra = fmt.Sprintf("（稀有率 +%d%%）", bonus)
		}
		text = fmt.Sprintf("【群鱼缸】%d 种 / %d 尾，生态 %d·%s%s，%s。\n下一步：发 #钓鱼 %s 补新种，或 #鱼谱 看潮汐。",
			unique, total, score, label, extra, reefProgressHint(unique), reefSpots[recommended].Name)
	}
	out := Result{Text: text, PNG: data}
	if repaired {
		out.State = st
	}
	return out
}

type reefSlot struct{ x, y int }

var reefSlots = [...]reefSlot{
	{64, 51}, {187, 50}, {315, 54}, {432, 52},
	{57, 102}, {183, 101}, {310, 105}, {433, 106},
	{67, 153}, {189, 151}, {318, 155}, {431, 153},
	{62, 198}, {193, 197}, {318, 199}, {434, 197},
}

func reefTankSelection(counts map[int]int) []int {
	selected := make([]int, 0, reefTankVisible)
	remaining := make(map[int]int, len(reefFishTable))
	for id := range reefFishTable {
		count := counts[id]
		if count > 0 {
			selected = append(selected, id)
			if count > 1 {
				remaining[id] = count - 1
			}
			if len(selected) == reefTankVisible {
				return selected
			}
		}
	}
	for len(selected) < reefTankVisible {
		added := false
		for id := range reefFishTable {
			if remaining[id] <= 0 {
				continue
			}
			remaining[id]--
			selected = append(selected, id)
			added = true
			if len(selected) == reefTankVisible {
				break
			}
		}
		if !added {
			break
		}
	}
	return selected
}

var reefFishSprites = [...][]string{
	{
		"..k..kkkkkk...",
		".kkkkbbbbhbk..",
		"kbkkbbbbbbebk.",
		".kkkkddddbbk..",
		"..k..kkkkkk...",
	},
	{
		"...kkkkkk...",
		".kkbbbbbbkk.",
		"bbbwwwbbbbbk",
		"bbbbwwwbbbek",
		"bbbwwwbbbbbk",
		".kkbbbbbbkk.",
		"...kkkkkk...",
	},
	{
		".....kkkk..",
		"...kkbbbbk.",
		".kkkbaabbbk",
		"kkkbbabbbbkk",
		".kkkbaabbbk",
		"...kkbbbbk.",
		".....kkkk..",
	},
	{
		"..kkkkkk...",
		"kkbbbbbbkk.",
		"fbbbbhbbbebk",
		"kkbbbbbbbbk",
		"..kkkkkk...",
	},
	{
		"..k...kkkkkkk..",
		"kkkkkkbbbbhhbek.",
		"..k...kkkkkkk..",
		"......ff.......",
	},
	{
		".k..k..k..k.",
		"..kkkkkkkk..",
		".kbbhbbbbbk.",
		"kbbbbbbbbbek",
		".kbbbbbbbbk.",
		"..kkkkkkkk..",
		".k..k..k..k.",
	},
	{
		"...kkkk...",
		"..kbbbbk..",
		".kbaabbbk.",
		"kfbaabbbek",
		"kfbaabbbek",
		".kbaabbbk.",
		"..kbbbbk..",
		"...kkkk...",
	},
	{
		".......kkkk..",
		".kkkkkbaabbb.",
		"kbhbbbabbebk.",
		"kbbbbbbbbbbk.",
		".kkbbbbbbkk..",
		"..k..k...k...",
	},
	{
		"...kkkk..",
		"..kbbbbk.",
		".kbbbbek.",
		".kbbbbk..",
		"..kbbbkf.",
		"..kbbkf..",
		".kbbbk...",
		".kbbk....",
		"kbbkk....",
		".kbbbk...",
		"..kkk....",
	},
	{
		".......kkkk..",
		"......kbbbbk.",
		".....kbbbbek.",
		"....kbbbbk...",
		"..k.kbbbbk...",
		".kbkbbbbk....",
		"..kbbbbk.....",
		".kbbbbk......",
		"kbbbk........",
		".kk..........",
	},
	{
		"...kkkkkk....",
		".kkbbbbbbkk..",
		"kbhhbbbbbbbk.",
		"kbbbbbbbbbbek",
		".kkbbbbkaabk.",
		"..kkbbbbkk...",
		"....kkkk.....",
	},
	{
		"......kk......",
		"....kkbbkk....",
		"..kkbhbbbbkk..",
		"kkbbbbbbbbbbkk",
		"kbbabbbbbbbbek",
		"kkbbbbbbbbbbkk",
		"..kkbbbbbbkk.k",
		"....kkbbkk..k.",
		"......kk..kkk.",
	},
	{
		".....g......",
		"....kgk.....",
		"..kkkkkk....",
		"kbbgbbgbbebk",
		".kkbbbbbbk..",
		"..kkkkkk....",
		"...k..k.....",
	},
	{
		"...........kk....kk",
		"....kkkkkkkbbkkkkbbk",
		"fkkbbbbbbbbbbbbbbbebk",
		"kbbbhbbbbbbbbbbbbbbbk",
		"fkkbbbbbbbbbbbbbbbkk",
		"....kkkkkkkbbkkkkk..",
		"......k..ff..k......",
		".........kk.........",
	},
	{
		"....aaaaa....",
		"..kkbbbbbkk..",
		".kbbhhbbbbbk.",
		"fkkbbbbbbbbk.",
		".kbbbbbbbbebk",
		"..kbbbbbbbbk.",
		"...kbbbbbbbk.",
		"....kkbbbbbkk",
		"......aaaaa..",
	},
	{
		".......kkkk.........",
		"...kk.kaaaak........",
		"..kaakkaaaaaak......",
		".kaaaaaakaaaakbkkkkk",
		"kaaaaaaaahbbbbbbbebk",
		"kkaaaaaabbbbbbbbbbbk",
		"..kkbbbbbbbbbbbbbbk.",
		"....kkbbbbbbbbbbkk..",
		"......kkkkkkkkkkk...",
	},
}

func reefAquariumPNG(counts map[int]int, eco int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, reefAquariumWidth, reefAquariumHeight))
	reefDrawWater(img)
	reefDrawReef(img)
	reefDrawBeams(img)
	reefDrawSeabed(img)
	reefDrawPlants(img, eco)
	reefDrawBubbles(img, 10+eco/12)
	reefDrawTankFish(img, counts)
	reefDrawGlass(img)
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func reefSet(img *image.RGBA, x, y int, c color.RGBA) {
	if x >= 0 && y >= 0 && x < img.Rect.Dx() && y < img.Rect.Dy() {
		img.SetRGBA(x, y, c)
	}
}

func reefBlend(img *image.RGBA, x, y int, c color.RGBA, alpha uint8) {
	if x < 0 || y < 0 || x >= img.Rect.Dx() || y >= img.Rect.Dy() || alpha == 0 {
		return
	}
	d, a := img.RGBAAt(x, y), int(alpha)
	img.SetRGBA(x, y, color.RGBA{
		uint8((int(c.R)*a + int(d.R)*(255-a)) / 255),
		uint8((int(c.G)*a + int(d.G)*(255-a)) / 255),
		uint8((int(c.B)*a + int(d.B)*(255-a)) / 255),
		255,
	})
}

func reefRect(img *image.RGBA, x, y, w, h int, c color.RGBA) {
	x0, y0, x1, y1 := max(0, x), max(0, y), min(img.Rect.Dx(), x+w), min(img.Rect.Dy(), y+h)
	for yy := y0; yy < y1; yy++ {
		for xx := x0; xx < x1; xx++ {
			img.SetRGBA(xx, yy, c)
		}
	}
}

func reefBlendRect(img *image.RGBA, x, y, w, h int, c color.RGBA, alpha uint8) {
	x0, y0, x1, y1 := max(0, x), max(0, y), min(img.Rect.Dx(), x+w), min(img.Rect.Dy(), y+h)
	for yy := y0; yy < y1; yy++ {
		for xx := x0; xx < x1; xx++ {
			reefBlend(img, xx, yy, c, alpha)
		}
	}
}

func reefMix(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func reefDrawWater(img *image.RGBA) {
	p := [...]color.RGBA{
		{24, 101, 127, 255}, {20, 91, 121, 255}, {16, 80, 112, 255}, {13, 70, 101, 255},
		{11, 60, 91, 255}, {9, 51, 80, 255}, {7, 42, 68, 255}, {5, 34, 57, 255},
	}
	for y := 0; y < reefAquariumHeight; y += 4 {
		base := p[y*len(p)/reefAquariumHeight]
		for x := 0; x < reefAquariumWidth; x += 4 {
			d := int(reefMix(uint64(x/4+1)*0x9e37+uint64(y/4+1)*0x85eb)%7) - 3
			reefRect(img, x, y, 4, 4, color.RGBA{uint8(reefClamp(int(base.R)+d, 0, 255)), uint8(reefClamp(int(base.G)+d, 0, 255)), uint8(reefClamp(int(base.B)+d, 0, 255)), 255})
		}
	}
	for x := 0; x < reefAquariumWidth; x += 12 {
		w := int(math.Round(math.Sin(float64(x)*0.07)*3 + math.Sin(float64(x)*0.19)*1.5))
		reefBlendRect(img, x, 8+w, 12, 2, color.RGBA{150, 242, 231, 255}, 42)
		reefBlendRect(img, x, 21-w, 12, 2, color.RGBA{107, 207, 217, 255}, 18)
	}
	for i := range 38 {
		h := reefMix(uint64(i)*0x1d2f + 91)
		reefBlendRect(img, 8+int(h%464), 18+int((h>>16)%205), 1+int((h>>24)%2), 1, color.RGBA{180, 237, 230, 255}, uint8(28+(h>>32)%34))
	}
}

func reefDrawReef(img *image.RGBA) {
	far := color.RGBA{9, 48, 69, 255}
	mid := color.RGBA{12, 57, 78, 255}
	reefRect(img, 0, 220, 118, 42, far)
	reefRect(img, 18, 207, 34, 28, far)
	reefRect(img, 50, 215, 54, 24, mid)
	reefRect(img, 102, 225, 84, 30, far)
	reefRect(img, 144, 211, 27, 30, mid)
	reefRect(img, 286, 225, 94, 29, far)
	reefRect(img, 318, 210, 38, 29, mid)
	reefRect(img, 349, 202, 20, 37, far)
	reefRect(img, 369, 218, 92, 34, far)
	reefRect(img, 430, 208, 24, 34, mid)
}

func reefDrawBeams(img *image.RGBA) {
	type beam struct {
		base       int
		slope      float64
		width, idx int
	}
	beams := [...]beam{{-32, .36, 48, 0}, {82, .27, 34, 1}, {238, .30, 42, 2}, {386, .23, 32, 3}}
	light := color.RGBA{151, 244, 231, 255}
	for _, b := range beams {
		for y := 0; y < 240; y += 4 {
			left, width := b.base+int(float64(y)*b.slope), b.width+y/5
			alpha := uint8(11 + (y/4+b.idx)%3*4)
			for x := left; x < left+width; x += 4 {
				extra := uint8(0)
				if ((x/4)+(y/4)*2+b.idx)%7 == 0 {
					extra = 9
				}
				reefBlendRect(img, x, y, 4, 4, light, alpha+extra)
			}
		}
	}
}

func reefDrawSeabed(img *image.RGBA) {
	hi := color.RGBA{207, 180, 113, 255}
	base := color.RGBA{176, 148, 88, 255}
	mid := color.RGBA{145, 120, 73, 255}
	low := color.RGBA{112, 91, 62, 255}
	for x := 0; x < reefAquariumWidth; x += 2 {
		top := 244 + int(math.Round(math.Sin(float64(x)*.045+.8)*3+math.Sin(float64(x)*.13)*1.4))
		for y := top; y < reefAquariumHeight; y++ {
			d := y - top
			c := base
			if d < 2 {
				c = hi
			} else if d < 6 {
				c = base
			} else if d < 18 || (y%9 < 3 && (x/8+y/4)%3 == 0) {
				c = mid
			} else if d > 33 {
				c = low
			}
			h := reefMix(uint64(x/2+7)*0x71 + uint64(y/2+3)*0x3d)
			if h%17 == 0 {
				c = reefAdjust(c, 12)
			} else if h%19 == 0 {
				c = reefAdjust(c, -10)
			}
			reefRect(img, x, y, 2, 1, c)
		}
	}
	for i := range 28 {
		h := reefMix(uint64(i)*0x9c1 + 17)
		x, y, w := 8+int(h%464), 252+int((h>>12)%36), 3+int((h>>20)%7)
		c := low
		if i%3 == 0 {
			c = color.RGBA{82, 99, 94, 255}
		} else if i%3 == 1 {
			c = color.RGBA{165, 119, 85, 255}
		}
		reefRect(img, x, y, w, 2, c)
		reefRect(img, x+1, y-1, w-2, 1, reefAdjust(c, 24))
	}
	reefDrawRock(img, 24, 236, 72, 33)
	reefDrawRock(img, 393, 238, 65, 29)
	reefDrawShell(img, 294, 274)
	reefDrawShell(img, 114, 286)
	reefDrawShell(img, 408, 281)
}

func reefDrawShell(img *image.RGBA, x, y int) {
	c, d := color.RGBA{242, 196, 173, 255}, color.RGBA{161, 104, 108, 255}
	reefRect(img, x-5, y+2, 10, 3, d)
	reefRect(img, x-4, y, 8, 2, c)
	reefRect(img, x-4, y+2, 2, 3, c)
	reefRect(img, x, y+1, 2, 3, c)
	reefRect(img, x+3, y+2, 2, 3, c)
}

func reefDrawRock(img *image.RGBA, x, y, w, h int) {
	dark, base, hi := color.RGBA{30, 51, 67, 255}, color.RGBA{46, 72, 84, 255}, color.RGBA{76, 105, 107, 255}
	reefRect(img, x, y+8, w, h-8, dark)
	reefRect(img, x+8, y+3, w-12, h-3, base)
	reefRect(img, x+17, y, w-30, 8, base)
	reefRect(img, x+15, y+3, w-31, 4, hi)
	reefRect(img, x+w-18, y+10, 8, 13, hi)
	reefRect(img, x+6, y+h-8, w-10, 4, dark)
	for i := range 5 {
		reefRect(img, x+12+i*10, y+14+(i%2)*4, 5, 3, reefAdjust(base, 12))
	}
}

func reefDrawPlants(img *image.RGBA, eco int) {
	coral, coralHi := color.RGBA{230, 103, 124, 255}, color.RGBA{255, 160, 157, 255}
	purple, purpleHi := color.RGBA{157, 91, 180, 255}, color.RGBA{217, 143, 218, 255}
	orange, teal := color.RGBA{224, 145, 67, 255}, color.RGBA{32, 151, 139, 255}
	reefCoral(img, 75, 249, 64, coral, coralHi, -1)
	reefCoral(img, 98, 251, 45, coral, coralHi, 1)
	reefCoral(img, 414, 250, 60, purple, purpleHi, 1)
	reefCoral(img, 392, 252, 41, purple, purpleHi, -1)
	reefTube(img, 143, 252, 21, orange, color.RGBA{255, 204, 118, 255})
	reefTube(img, 456, 249, 23, teal, color.RGBA{106, 218, 183, 255})
	if eco >= 50 {
		reefCoral(img, 354, 253, 37, coral, coralHi, -1)
		reefTube(img, 24, 251, 17, purple, purpleHi)
	}
	height, blades := 66+eco/3, 4+eco/30
	reefWeeds(img, 17, 250, height+15, blades, 11)
	reefWeeds(img, 127, 253, height-9, blades-1, 29)
	reefWeeds(img, 338, 252, height, blades, 43)
	reefWeeds(img, 463, 251, height-5, blades-1, 61)
}

func reefCoral(img *image.RGBA, x, baseY, height int, c, hi color.RGBA, dir int) {
	steps, stemX := height/4, x
	for i := 0; i < steps; i++ {
		y := baseY - i*4
		reefRect(img, stemX, y-3, 4, 4, c)
		if i%3 == 1 {
			reefRect(img, stemX, y-3, 2, 3, hi)
		}
		if i == steps/3 || i == steps*2/3 || i == steps-2 {
			d := dir
			if i == steps/3 {
				d = -dir
			}
			for j := 0; j < 5; j++ {
				reefRect(img, stemX+2+d*j*2, y-1-j*3, 4, 4, c)
				if j >= 3 {
					reefRect(img, stemX+2+d*j*2, y-1-j*3, 2, 2, hi)
				}
			}
		}
		if i%4 == 2 {
			stemX += dir
		}
	}
	reefRect(img, stemX-1, baseY-height-1, 5, 5, hi)
}

func reefTube(img *image.RGBA, x, baseY, height int, c, hi color.RGBA) {
	for i, dx := range []int{-8, 0, 8} {
		h := height - i%2*4
		reefRect(img, x+dx, baseY-h, 5, h, c)
		reefRect(img, x+dx, baseY-h, 5, 3, hi)
	}
	reefRect(img, x-8, baseY-4, 20, 5, reefAdjust(c, -20))
}

func reefWeeds(img *image.RGBA, baseX, baseY, height, blades, family int) {
	dark, base, hi := color.RGBA{12, 93, 72, 255}, color.RGBA{21, 132, 89, 255}, color.RGBA{78, 184, 112, 255}
	sway := [...]int{-3, -2, 0, 3, 4, 2, -1, -4, -2, 1, 3, 1, -2, -3}
	for b := range blades {
		bh := height - b%3*13
		phase, x := (b+family)%len(sway), baseX+(b-blades/2)*5
		for y := 0; y < bh; y += 4 {
			step := y / 4
			dx := sway[(phase+step)%len(sway)]
			if step%5 == 0 {
				dx = 0
			}
			c := dark
			if (step+b)%3 == 0 {
				c = base
			}
			yy := baseY - y - 4
			reefRect(img, x+dx, yy, 3, 4, c)
			if (step+b)%4 == 2 {
				side := -1
				if (step+b)%2 == 0 {
					side = 1
				}
				reefRect(img, x+dx+side*2, yy+1, 5, 2, hi)
			}
		}
	}
	reefRect(img, baseX-blades*2, baseY-3, blades*5, 4, dark)
}

func reefDrawBubbles(img *image.RGBA, count int) {
	count = reefClamp(count, 5, 26)
	c := color.RGBA{161, 238, 234, 255}
	for i := range count {
		h := reefMix(uint64(i)*0x5bd1 + 0x123)
		x := 18 + int(h%uint64(reefAquariumWidth-36))
		if i%3 == 0 {
			x = 324 + int((h>>3)%136)
		} else if i%2 == 0 {
			x = 22 + int((h>>3)%112)
		}
		y, r := 64+int((h>>17)%152), 2+int((h>>27)%3)
		reefBubble(img, x, y, r, c)
	}
}

func reefBubble(img *image.RGBA, x, y, r int, c color.RGBA) {
	x, y = x&^1, y&^1
	for dy := -r; dy <= r; dy += 2 {
		for dx := -r; dx <= r; dx += 2 {
			if d := dx*dx + dy*dy; d <= r*r && d >= max(0, (r-2)*(r-2)) {
				reefBlend(img, x+dx, y+dy, c, 150)
			}
		}
	}
	reefSet(img, x-r/2, y-r/2, color.RGBA{230, 255, 249, 255})
}

func reefDrawTankFish(img *image.RGBA, counts map[int]int) {
	ids := reefTankSelection(counts)
	if len(ids) == 0 {
		return
	}
	order := make([]int, len(reefSlots))
	for i := range order {
		order[i] = i
	}
	layout := uint64(0x51f15e)
	for id, count := range counts {
		layout ^= reefMix(uint64(id+1)*0x9e37 + uint64(count)*0x85eb)
	}
	rng := reefMix(layout)
	for i := len(order) - 1; i > 0; i-- {
		rng = reefMix(rng ^ uint64(i))
		j := int(rng % uint64(i+1))
		order[i], order[j] = order[j], order[i]
	}
	for i, id := range ids {
		slot := reefSlots[order[i%len(order)]]
		h := reefMix(layout ^ uint64(i+1)*0x6a09 ^ uint64(id+1)*0xbb67)
		x := reefClamp(slot.x+int(h%13)-6, 46, reefAquariumWidth-46)
		y := reefClamp(slot.y+int((h>>8)%7)-3+int((h>>20)%3)-1, 45, 203)
		reefDrawFish(img, reefFishTable[id], x, y, (h>>16)&1 == 1)
	}
}

func reefDrawFish(img *image.RGBA, f reefFishDef, cx, cy int, flip bool) {
	rows := reefFishSprites[f.Shape]
	width := 0
	for _, row := range rows {
		width = max(width, len(row))
	}
	if width == 0 {
		return
	}
	scale := max(2, f.Scale)
	ox, oy := (cx-width*scale/2)&^1, (cy-len(rows)*scale/2)&^1
	pal := map[byte]color.RGBA{
		'k': f.Dark,
		'b': f.Body,
		'h': reefLighten(f.Body, 78),
		'd': reefDarken(f.Body, 34),
		'a': f.Accent,
		'f': reefDarken(f.Body, 26),
		'w': reefBlendColor(f.Accent, color.RGBA{247, 250, 231, 255}, 82),
		'g': f.Accent,
		'e': color.RGBA{7, 16, 27, 255},
	}
	for sy, row := range rows {
		for sx := range len(row) {
			c, ok := pal[row[sx]]
			if !ok || row[sx] == '.' {
				continue
			}
			col := sx
			if flip {
				col = width - 1 - sx
			}
			x, y := ox+col*scale, oy+sy*scale
			reefRect(img, x, y, scale, scale, c)
			if row[sx] == 'g' {
				reefBlendRect(img, x-1, y-1, scale+2, scale+2, f.Accent, 70)
			}
		}
	}
}

func reefDrawGlass(img *image.RGBA) {
	frame, edge, shine := color.RGBA{5, 22, 35, 255}, color.RGBA{15, 55, 73, 255}, color.RGBA{66, 159, 169, 255}
	reefRect(img, 0, 0, 480, 4, frame)
	reefRect(img, 0, 296, 480, 4, frame)
	reefRect(img, 0, 0, 4, 300, frame)
	reefRect(img, 476, 0, 4, 300, frame)
	reefRect(img, 4, 4, 472, 2, edge)
	reefRect(img, 4, 4, 2, 292, edge)
	reefRect(img, 10, 9, 36, 2, shine)
	reefRect(img, 10, 11, 22, 2, edge)
	reefBlendRect(img, 10, 13, 8, 28, shine, 42)
	reefBlendRect(img, 465, 282, 4, 10, shine, 55)
}

func reefLighten(c color.RGBA, amount int) color.RGBA {
	return reefBlendColor(c, color.RGBA{255, 255, 240, 255}, reefClamp(amount, 0, 255))
}

func reefDarken(c color.RGBA, amount int) color.RGBA {
	return reefBlendColor(c, color.RGBA{5, 22, 31, 255}, reefClamp(amount, 0, 255))
}

func reefAdjust(c color.RGBA, delta int) color.RGBA {
	return color.RGBA{uint8(reefClamp(int(c.R)+delta, 0, 255)), uint8(reefClamp(int(c.G)+delta, 0, 255)), uint8(reefClamp(int(c.B)+delta, 0, 255)), 255}
}

func reefBlendColor(a, b color.RGBA, percentB int) color.RGBA {
	percentB = reefClamp(percentB, 0, 255)
	percentA := 255 - percentB
	return color.RGBA{
		uint8((int(a.R)*percentA + int(b.R)*percentB) / 255),
		uint8((int(a.G)*percentA + int(b.G)*percentB) / 255),
		uint8((int(a.B)*percentA + int(b.B)*percentB) / 255),
		255,
	}
}
