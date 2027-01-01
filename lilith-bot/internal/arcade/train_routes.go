package arcade

import (
	"strconv"
)

var trainCatalog = [...]trainTicket{
	{Name: "煤油灯", Effect: "暗站耗油选项少耗 1 灯油。"},
	{Name: "旧相机", Effect: "记忆站回放上一站收获：本次再收一半（向下取整，≥2件触发）。"},
	{Name: "复写纸", Effect: "每次保管+1，终点站补给再收1件行李；相机触发时复制一份上一站收获加成。"},
	{Name: "站台怀表", Effect: "出发时灯油不高于 3，耗油选项少耗 1 灯油。"},
	{Name: "检票钳", Effect: "基础保管量达到 3 的选项，再多保管 1 件。"},
	{Name: "无名者的当票", Effect: "未保管行李达到 4 件后，有保管的选项多保管 1 件。"},
	{Name: "雨衣", Effect: "雨站选项多保管 1 件；雨站耗油选项少耗 1 灯油。"},
	{Name: "夜班车铃", Effect: "补给选项不耗油时，多收 1 件行李。"},
	{Name: "旧船票", Effect: "终点站把旧船票折进票箱：多收 1 件行李，并多保管 4 件。"},
	{Name: "逆行的站牌", Effect: "基础耗油达到 3 的急行：多收 2 件，但多耗 1 灯油。"},
	{Name: "缝在衣里的车票", Effect: "未保管行李达到 6 件后，再多收 1 件并多保管 2 件。"},
	{Name: "零点签章", Effect: "每持有 2 张不同票，多保管 1 件，最多加 2 件。"},
}

const (
	trainRouteDark uint8 = 1 << iota
	trainRouteMemory
	trainRouteRain
)

type trainRouteBase struct {
	Name  string
	Cost  int
	Gain  int
	Bank  int
	Story string
}

type trainRouteVariant [3]trainRouteBase

type trainRouteStop struct {
	Name     string
	Traits   uint8
	Variants []trainRouteVariant
}

func trainRouteMix(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func trainRouteHash(r trainRun, station int, salt string) uint64 {
	h := seed(salt, strconv.FormatUint(r.Seed, 10), strconv.Itoa(station))
	return trainRouteMix(h)
}

func trainRouteHeld(r trainRun) ([len(trainCatalog)]bool, int) {
	var held [len(trainCatalog)]bool
	count := 0
	for _, id := range r.Tickets {
		if id >= 0 && id < len(trainCatalog) && !held[id] {
			held[id] = true
			count++
		}
	}
	return held, count
}

func trainRouteTraitLabel(traits uint8) string {
	label := ""
	add := func(v string) {
		if label != "" {
			label += "·"
		}
		label += v
	}
	if traits&trainRouteDark != 0 {
		add("暗")
	}
	if traits&trainRouteMemory != 0 {
		add("记忆")
	}
	if traits&trainRouteRain != 0 {
		add("雨")
	}
	return label
}

func trainRouteNote(stop trainRouteStop, base trainRouteBase, mask uint16) string {
	note := stop.Name
	if label := trainRouteTraitLabel(stop.Traits); label != "" {
		note += "〔" + label + "〕"
	}
	note += "｜" + base.Story
	if mask == 0 {
		return note
	}
	prefix := "票效："
	added := 0
	for id, ticket := range trainCatalog {
		if mask&(1<<id) == 0 {
			continue
		}
		next := prefix + ticket.Name
		if added > 0 {
			next = "、" + ticket.Name
		}
		if added >= 2 || len(note)+len(next) > 120 {
			break
		}
		note += next
		added++
	}
	return note
}

func trainRouteResolve(base trainRouteBase, r trainRun, station int, stop trainRouteStop, held [len(trainCatalog)]bool, heldCount int) (trainOption, uint16) {
	opt := trainOption{Name: base.Name, Cost: base.Cost, Gain: base.Gain, Bank: base.Bank}
	var mask uint16

	if held[0] && stop.Traits&trainRouteDark != 0 && opt.Cost > 0 {
		opt.Cost--
		mask |= 1 << 0
	}
	if held[1] && stop.Traits&trainRouteMemory != 0 && r.Last >= 2 {
		opt.Gain += r.Last / 2
		mask |= 1 << 1
	}
	if held[2] {
		opt.Bank++
		if station == 6 && base.Cost <= 0 {
			opt.Gain++
		}
		mask |= 1 << 2
		if held[1] && stop.Traits&trainRouteMemory != 0 && r.Last >= 2 {
			opt.Gain += r.Last / 2
		}
	}
	if held[3] && r.Fuel <= 3 && opt.Cost > 0 {
		opt.Cost--
		mask |= 1 << 3
	}
	if held[4] && base.Bank >= 3 {
		opt.Bank++
		mask |= 1 << 4
	}
	if held[5] && r.Cargo >= 4 && base.Bank > 0 {
		opt.Bank++
		mask |= 1 << 5
	}
	if held[6] && stop.Traits&trainRouteRain != 0 {
		if opt.Cost > 0 {
			opt.Cost--
		}
		opt.Bank++
		mask |= 1 << 6
	}
	if held[7] && base.Cost <= 0 && base.Bank > 0 {
		opt.Gain++
		mask |= 1 << 7
	}
	if held[8] && station == 6 {
		opt.Gain++
		opt.Bank += 4
		mask |= 1 << 8
	}
	if held[9] && base.Cost >= 3 {
		opt.Cost++
		opt.Gain += 2
		mask |= 1 << 9
	}
	if held[10] && r.Cargo >= 6 {
		opt.Gain++
		opt.Bank += 2
		mask |= 1 << 10
	}
	if held[11] && heldCount >= 2 {
		extra := heldCount / 2
		if extra > 2 {
			extra = 2
		}
		opt.Bank += extra
		mask |= 1 << 11
	}
	return opt, mask
}

var trainRouteStops = [...]trainRouteStop{
	{
		Name: "贩卖昨日的站台", Traits: 0,
		Variants: []trainRouteVariant{
			{
				{"昨日寄售摊", 2, 2, 1, "买下未拆封的昨日行李。"},
				{"失物招领窗", 1, 1, 3, "登记无主旧箱，当场封存。"},
				{"退票暖炉", -1, 0, 1, "撕掉空白旧票，炉火补油。"},
			},
			{
				{"过期明信片箱", 3, 3, 1, "抽中旧日邮戳，换回整捆行李。"},
				{"缝补旧梦摊", 2, 2, 2, "碎梦缝回箱角，封好两件。"},
				{"纸灯补给台", -1, 1, 1, "纸灯添油，顺手收下小包。"},
			},
		},
	},
	{
		Name: "替身候车室", Traits: trainRouteMemory,
		Variants: []trainRouteVariant{
			{
				{"影替身契约", 2, 2, 2, "让影子排队，契约送上行李架。"},
				{"双生检票口", 1, 2, 2, "双生票放行，行李当场落锁。"},
				{"候车室茶炉", -1, 0, 1, "替身剩茶，替你把灯油添暖。"},
			},
			{
				{"借脸售票窗", 3, 4, 1, "借来旧乘客的脸，换回沉箱。"},
				{"无主座位箱", 1, 1, 3, "清空无主座位，行李入保管箱。"},
				{"热水补给车", 0, 1, 1, "推车送来温水与一只小包。"},
			},
		},
	},
	{
		Name: "倒着下雨的街", Traits: trainRouteRain,
		Variants: []trainRouteVariant{
			{
				{"倒雨邮差", 2, 2, 2, "沿雨线上行，把湿行李封袋。"},
				{"屋檐下的渡船", 1, 1, 3, "雨幕里的小船，收箱也收稳妥。"},
				{"倒流排水渠", -1, 0, 1, "雨水倒灌灯壶，补油并锁箱。"},
			},
			{
				{"悬空雨伞铺", 3, 3, 2, "伞铺把雨珠折票，换行李与封条。"},
				{"逆雨洗衣房", 1, 2, 2, "甩干旧衣，烘干后当场封存。"},
				{"热雨茶摊", 0, 1, 1, "喝下倒飘热雨，收来一只小包。"},
			},
		},
	},
	{
		Name: "只收影子的剪票口", Traits: trainRouteDark | trainRouteMemory,
		Variants: []trainRouteVariant{
			{
				{"影子当票", 3, 3, 2, "剪下一截影子抵票换行李。"},
				{"无影通道", 2, 2, 3, "熄灯穿过暗道，箱箱都登记。"},
				{"盲眼检票员", -1, 0, 1, "盲眼检票员摸票根，替你补油。"},
			},
			{
				{"黑幕行李车", 4, 4, 2, "推车穿过黑幕，带回沉箱。"},
				{"影子寄存柜", 2, 1, 4, "把影子锁柜，换来行李与钥匙。"},
				{"油纸灯补给", 0, 1, 1, "油纸灯续微光，收一只小包。"},
			},
		},
	},
	{
		Name: "长着钟表的麦田", Traits: trainRouteDark,
		Variants: []trainRouteVariant{
			{
				{"拾穗快车", 3, 4, 2, "赶在麦穗低头前抱走行李。"},
				{"慢钟守穗人", 1, 1, 3, "跟着慢钟收割，封得稳。"},
				{"停钟补给棚", -1, 0, 1, "按住钟摆片刻，补油锁箱。"},
			},
			{
				{"倒拨分针的人", 2, 2, 2, "倒拨分针，换回行李与封条。"},
				{"麦浪行李垛", 2, 2, 4, "麦浪卷箱，压进保管垛。"},
				{"钟声茶壶", -1, 1, 1, "钟响一声，茶壶补油送小包。"},
			},
		},
	},
	{
		Name: "没有乘客的卧铺车", Traits: trainRouteDark | trainRouteMemory,
		Variants: []trainRouteVariant{
			{
				{"空铺行李专列", 3, 4, 3, "空铺专载行李，收箱并落锁。"},
				{"夜灯乘务员", 2, 2, 4, "乘务员替行李掖好被角。"},
				{"空车厢补给柜", -1, 0, 1, "无人补给柜，补油又锁一箱。"},
			},
			{
				{"万花筒卧铺", 4, 5, 2, "旋转车厢里抢回一箱行李。"},
				{"卧铺下的小仓库", 1, 1, 4, "床板下拖出箱子，当场登记。"},
				{"夜班热水壶", 0, 1, 1, "热水壶不耗油，送来一只小包。"},
			},
		},
	},
	{
		Name: "零点之后的终点站", Traits: 0,
		Variants: []trainRouteVariant{
			{
				{"末班车头等舱", 3, 3, 4, "终局：押上灯油，冲进头等舱。"},
				{"零点行李秤", 1, 1, 5, "终局：过秤随身箱，稳妥封存。"},
				{"终点茶亭", -1, 0, 2, "终局：茶亭熄灯前补油歇脚。"},
			},
			{
				{"跨年蒸汽舱", 4, 4, 3, "终局：把灯芯烧亮，抢箱再落锁。"},
				{"返程签票台", 2, 2, 4, "终局：签下不再返程的票。"},
				{"终点站灯房", 0, 1, 2, "终局：最后一盏灯下封箱歇脚。"},
			},
		},
	},
}

func trainRoutes(r trainRun) [3]trainOption {
	var routes [3]trainOption
	if r.Stop < 0 || r.Stop >= len(trainRouteStops) {
		return routes
	}
	stop := trainRouteStops[r.Stop]
	held, heldCount := trainRouteHeld(r)
	which := int(trainRouteHash(r, r.Stop, "train-map-v1") % uint64(len(stop.Variants)))
	for i, base := range stop.Variants[which] {
		opt, mask := trainRouteResolve(base, r, r.Stop, stop, held, heldCount)
		opt.Note = trainRouteNote(stop, base, mask)
		routes[i] = opt
	}
	if r.Stop >= 1 && r.Stop <= 5 {
		state := trainRouteHash(r, r.Stop, "train-order-v1")
		for i := len(routes) - 1; i > 0; i-- {
			state = trainRouteMix(state)
			j := int(state % uint64(i+1))
			routes[i], routes[j] = routes[j], routes[i]
		}
	}
	return routes
}

func trainDraft(r trainRun) [3]int {
	draft := [3]int{-1, -1, -1}
	held, _ := trainRouteHeld(r)
	var deck [len(trainCatalog)]int
	for i := range deck {
		deck[i] = i
	}
	state := trainRouteHash(r, r.Stop, "train-draft-v1")
	for i := len(deck) - 1; i > 0; i-- {
		state = trainRouteMix(state)
		j := int(state % uint64(i+1))
		deck[i], deck[j] = deck[j], deck[i]
	}
	next := 0
	if r.Stop == len(trainRouteStops)-1 {
		for _, id := range deck {
			if next >= len(draft) {
				break
			}
			if held[id] || !trainTerminalUseful(r, id) {
				continue
			}
			draft[next] = id
			next++
		}
		for _, id := range deck {
			if next >= len(draft) {
				break
			}
			if held[id] {
				continue
			}
			dup := false
			for i := 0; i < next; i++ {
				if draft[i] == id {
					dup = true
					break
				}
			}
			if dup {
				continue
			}
			draft[next] = id
			next++
		}
		return draft
	}
	for _, id := range deck {
		if !held[id] {
			draft[next] = id
			next++
			if next == len(draft) {
				break
			}
		}
	}
	return draft
}

func trainTerminalKept(r trainRun, opt trainOption) (int, bool) {
	if r.Fuel-opt.Cost <= 0 {
		return r.Safe, false
	}
	kept := r.Safe + r.Cargo + opt.Gain
	if kept > trainMaxValue {
		kept = trainMaxValue
	}
	return kept, true
}

func trainTerminalUseful(r trainRun, id int) bool {
	if r.Stop != len(trainRouteStops)-1 || r.Fuel < 2 || id < 0 || id >= len(trainCatalog) {
		return false
	}
	if trainHasTicket(&trainActive{Tickets: r.Tickets}, id) {
		return false
	}
	base := trainRoutes(r)
	trial := r
	trial.Tickets = append(append([]int(nil), r.Tickets...), id)
	resolved := trainRoutes(trial)
	for i := range base {
		keptBefore, survivedBefore := trainTerminalKept(r, base[i])
		keptAfter, survivedAfter := trainTerminalKept(r, resolved[i])
		if survivedBefore != survivedAfter || (survivedBefore && keptBefore != keptAfter) {
			return true
		}
	}
	return false
}
