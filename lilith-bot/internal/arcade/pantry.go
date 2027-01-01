package arcade

import (
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	pantryCommand     = "冰箱"
	pantryMaxReply    = 1599
	pantryMinuteFloor = 1
	pantryMinuteCeil  = 240
)

type pantryRequest struct {
	pantryIngredients []string
	pantryMinutes     int
	pantrySwap        bool
	pantryPrefs       []string
	pantryKeywords    []string
	pantryID          int
	pantryUnknown     bool
	pantrySaw         bool
	pantryProblem     string
}

type pantryScored struct {
	pantryRecipe pantryRecipe
	pantryScore  int
	pantryMiss   int
	pantryHit    int
	pantryRank   uint64
}

// pantryRecipe is one built-in home dish. All ingredients and names are catalog data.
type pantryRecipe struct {
	pantryID       int
	pantryName     string
	pantryKind     string
	pantryMinutes  int
	pantryTools    string
	pantryCore     []string
	pantryOptional []string
	pantrySteps    []string
	pantryTags     []string
}

func pantryCatalog() []pantryRecipe {
	return []pantryRecipe{
		{1, "番茄炒蛋", "家常菜", 10, "炒锅", []string{"番茄", "鸡蛋"}, []string{"葱"}, []string{"鸡蛋加少许盐打散，热锅少油炒至刚凝固盛出", "番茄切块下锅炒软出汁", "倒回鸡蛋，加少许盐和一小撮糖翻匀"}, []string{"快手", "下饭", "不辣", "酸甜"}},
		{2, "青椒土豆丝", "家常菜", 12, "炒锅", []string{"土豆", "青椒"}, []string{"蒜"}, []string{"土豆切细丝，清水冲去表面淀粉并沥干", "热锅少油炒香蒜末，下土豆丝大火翻炒两分钟", "加青椒丝、盐和少许醋，再炒一分钟至断生"}, []string{"快手", "素食", "下饭", "不辣"}},
		{3, "香煎豆腐", "家常菜", 10, "平底锅", []string{"豆腐"}, []string{"葱", "蒜"}, []string{"豆腐切厚片，用厨房纸吸干表面水分", "平底锅刷薄油，中小火煎至两面金黄", "加生抽和两勺水焖一分钟，撒葱末"}, []string{"快手", "素食", "下饭", "不辣"}},
		{4, "土豆豆腐煲", "家常菜", 15, "炒锅", []string{"土豆", "豆腐"}, []string{"葱", "青菜"}, []string{"土豆切小丁，加少量水盖盖焖八分钟至微软", "加豆腐块、生抽和盐，轻推均匀再焖四分钟", "大火收至汤汁浓稠，撒葱花"}, []string{"素食", "下饭", "软嫩", "不辣"}},
		{5, "酸辣土豆丝", "家常菜", 12, "炒锅", []string{"土豆"}, []string{"干辣椒"}, []string{"土豆切细丝，清水冲洗两遍去淀粉", "热锅少油放干辣椒，下土豆丝大火快炒两分钟", "沿锅边淋醋，加盐炒一分钟出锅"}, []string{"快手", "素食", "下饭", "酸辣"}},
		{6, "凉拌黄瓜", "凉菜", 5, "砧板", []string{"黄瓜"}, []string{"蒜"}, []string{"黄瓜拍裂切段，加少许盐腌五分钟", "倒掉腌出的水，加蒜末、生抽、醋和少许香油", "拌匀即可，现做现吃"}, []string{"快手", "素食", "清淡", "不辣", "少油"}},
		{7, "白菜豆腐汤", "汤", 15, "汤锅", []string{"白菜", "豆腐"}, []string{"香菇", "葱"}, []string{"锅中水开后下白菜帮，煮三分钟至变软", "加豆腐块和白菜叶，再煮四分钟", "加盐和几滴香油调味"}, []string{"素食", "清淡", "不辣", "少油", "汤"}},
		{8, "香菇滑蛋", "家常菜", 12, "炒锅", []string{"香菇", "鸡蛋"}, []string{"葱"}, []string{"香菇切片，热锅少油炒至变软出香", "鸡蛋加少许盐打散，倒入锅中", "待底部稍凝，轻推炒至刚熟，撒葱花"}, []string{"快手", "下饭", "不辣"}},
		{9, "蛋炒饭", "主食", 10, "炒锅", []string{"米饭", "鸡蛋"}, []string{"葱", "胡萝卜"}, []string{"冷饭提前拨散，鸡蛋加少许盐打匀", "热锅少油炒蛋至刚凝盛出，再下饭炒散", "倒回鸡蛋，加盐和葱花炒匀"}, []string{"快手", "早餐", "主食", "不辣"}},
		{10, "番茄鸡蛋面", "面食", 15, "汤锅", []string{"番茄", "鸡蛋", "面条"}, []string{"葱"}, []string{"番茄切块，少油炒软出汁后加两碗水烧开", "下面条煮三分钟至将熟", "淋入打散的鸡蛋，凝固后加盐和葱花"}, []string{"快手", "主食", "汤", "面", "不辣"}},
		{11, "紫菜蛋花汤", "汤", 8, "汤锅", []string{"紫菜", "鸡蛋"}, []string{"葱"}, []string{"锅中水烧开，放入紫菜煮一分钟", "鸡蛋打散后沿锅边细细淋入", "蛋花浮起加盐和少许香油，撒葱花"}, []string{"快手", "清淡", "不辣", "少油", "汤"}},
		{12, "牛奶燕麦粥", "早餐", 8, "小锅", []string{"牛奶", "燕麦"}, []string{"香蕉"}, []string{"牛奶和燕麦一同入小锅，小火边煮边搅", "煮四到五分钟至燕麦软糯浓稠", "关火稍晾，可铺香蕉片"}, []string{"快手", "早餐", "清淡", "甜", "不辣", "少油"}},
		{13, "胡萝卜炒蛋", "家常菜", 12, "炒锅", []string{"胡萝卜", "鸡蛋"}, []string{"葱"}, []string{"胡萝卜切细丝，热锅少油中火炒三分钟至变软", "鸡蛋加少许盐打散，淋入锅中", "轻推炒至蛋液凝固，和胡萝卜翻匀，撒葱花"}, []string{"快手", "下饭", "不辣"}},
		{14, "黄瓜炒虾仁", "家常菜", 12, "炒锅", []string{"黄瓜", "虾仁"}, []string{"蒜"}, []string{"虾仁去壳去虾线，冲净并吸干水分，黄瓜切片", "热锅少油炒香蒜末，下虾仁炒至变红卷曲", "加黄瓜片和盐，大火翻匀一分钟出锅"}, []string{"快手", "高蛋白", "清淡", "不辣"}},
		{15, "虾仁蒸蛋", "家常菜", 15, "蒸锅", []string{"鸡蛋", "虾仁"}, []string{"葱"}, []string{"鸡蛋加1.5倍温水和少许盐打匀，撇去浮沫，盖盘中小火蒸八分钟", "虾仁去壳去虾线，放在蛋面再蒸三分钟", "淋少许生抽和香油，撒葱花"}, []string{"高蛋白", "软嫩", "清淡", "不辣", "少油"}},
		{16, "青椒炒肉丝", "家常菜", 15, "炒锅", []string{"青椒", "猪肉"}, []string{"蒜"}, []string{"猪肉切丝，加少许生抽、淀粉和油抓匀，青椒切丝", "热锅少油下肉丝炒散至完全变色盛出", "原锅下蒜末和青椒丝大火炒一分钟，倒回肉丝加盐炒匀"}, []string{"下饭", "高蛋白", "不辣"}},
		{17, "香菇青菜", "家常菜", 12, "炒锅", []string{"香菇", "青菜"}, []string{"蒜"}, []string{"香菇切片，青菜洗净，菜帮和菜叶分开", "热锅少油炒香蒜末和香菇，至香菇变软", "先下菜帮再下菜叶，大火炒至断生，加盐翻匀"}, []string{"快手", "素食", "清淡", "下饭", "不辣"}},
		{18, "蒜蓉生菜", "家常菜", 6, "炒锅", []string{"生菜"}, []string{"蒜"}, []string{"生菜洗净掰大片并沥干，蒜切末", "热锅薄油爆香蒜末，下生菜大火快炒三十秒", "叶片稍软立即加盐翻匀，盛出以免出水"}, []string{"快手", "素食", "清淡", "不辣", "少油"}},
		{19, "醋溜白菜", "家常菜", 10, "炒锅", []string{"白菜"}, []string{"蒜", "干辣椒"}, []string{"白菜帮斜切片，菜叶撕块，菜帮和菜叶分开放", "热锅少油爆香蒜末，先下菜帮大火炒两分钟", "下菜叶，沿锅边淋一勺醋，加盐和少许生抽炒至断生"}, []string{"快手", "素食", "下饭", "不辣"}},
		{20, "土豆焖鸡", "家常菜", 30, "炖锅", []string{"土豆", "鸡腿"}, []string{"葱", "蒜"}, []string{"鸡腿切块冷水下锅煮开，撇去浮沫后捞出冲净", "炖锅少油炒香葱蒜和鸡块，加生抽和少许老抽翻匀，倒热水没过鸡块焖十五分钟", "放土豆块再焖十二分钟至软烂，加盐收汁"}, []string{"下饭", "高蛋白", "不辣", "炖菜"}},
		{21, "红烧茄子", "家常菜", 18, "炒锅", []string{"茄子"}, []string{"青椒", "蒜"}, []string{"茄子切条，撒少许盐腌五分钟，挤去水分", "热锅少油下茄子，中小火煎至软塌，加蒜末炒香", "加生抽、少许醋和糖，倒小半碗水焖三分钟，大火收汁"}, []string{"素食", "下饭", "不辣"}},
		{22, "吐司煎蛋", "小吃", 8, "平底锅", []string{"面包", "鸡蛋"}, []string{"生菜", "番茄"}, []string{"面包片小火烘至两面微脆盛出", "平底锅少油，中小火煎蛋至蛋白凝固、蛋黄熟透", "撒少许盐，把煎蛋和可选蔬菜夹入面包"}, []string{"快手", "早餐", "小吃", "不辣"}},
		{23, "玉米鸡蛋饼", "小吃", 15, "平底锅", []string{"玉米粒", "鸡蛋"}, []string{"葱"}, []string{"玉米剥粒或取玉米粒，焯水两分钟沥干，鸡蛋加少许盐打散", "拌入玉米粒、葱花和两勺淀粉或面粉，调成稠糊", "平底锅刷薄油，分小份摊圆，中小火每面煎两三分钟至熟透"}, []string{"快手", "早餐", "小吃", "不辣"}},
		{24, "清汤阳春面", "面食", 8, "汤锅", []string{"面条"}, []string{"青菜", "葱"}, []string{"碗里放生抽、几滴香油和葱花，冲入半碗热开水", "另起锅烧开水下面条，煮两分钟时放入青菜", "再煮约一分钟至面条熟，捞入汤碗拌匀"}, []string{"快手", "清淡", "少油", "主食", "汤", "面", "不辣"}},
	}
}

// pantry is the stateless fridge-rescue module. It never stores or echoes input text.
func pantry(in Input) Result {
	if strings.TrimSpace(in.Command) != pantryCommand {
		return Result{Text: pantryUsageReply()}
	}
	recipes := pantryCatalog()
	req := pantryParse(in.Args, recipes)
	if req.pantryProblem != "" {
		return Result{Text: pantryProblemReply(req.pantryProblem)}
	}
	if !req.pantrySaw {
		return Result{Text: pantryInspiration(in, recipes)}
	}
	if req.pantrySwap && req.pantryID == 0 && len(req.pantryIngredients) == 0 &&
		len(req.pantryKeywords) == 0 {
		return Result{Text: "换菜要带上原食材或指定编号。\n下一步：发 #冰箱 番茄 鸡蛋 换一个，或发 #冰箱 12 换一个。"}
	}
	if len(req.pantryIngredients) == 0 && req.pantryID == 0 &&
		len(req.pantryKeywords) == 0 && len(req.pantryPrefs) == 0 &&
		(req.pantryMinutes == 0 || req.pantryUnknown) {
		return Result{Text: "这些信息还配不出菜，基础调料默认厨房常备，陌生食材不参与乱配。\n下一步：补一样常见主食材再试，如 #冰箱 番茄 鸡蛋 或 #冰箱 土豆 豆腐 15分钟。"}
	}
	return Result{Text: pantryAnswer(in, req, recipes)}
}

func pantryUsageReply() string {
	return "冰箱救援这样用：#冰箱 番茄 鸡蛋，或 #冰箱 土豆 豆腐 15分钟。\n下一步：带上手头食材发送，也可只发 #冰箱 看今日灵感。"
}

func pantryProblemReply(problem string) string {
	if problem == "time" {
		return "这个时限不合适，请用 1 到 240 分钟。\n下一步：换成 #冰箱 土豆 豆腐 15分钟 这样的写法再试。"
	}
	return "编号只认 1 到 24 号，一次选一个。\n下一步：发 #冰箱 番茄 鸡蛋 让词库推荐，或发 #冰箱 12 土豆 豆腐 指定菜谱。"
}

func pantryFold(s string) string {
	return strings.ToLower(strings.Map(func(r rune) rune {
		if r >= '０' && r <= '９' {
			return '0' + (r - '０')
		}
		if r >= 'Ａ' && r <= 'Ｚ' {
			return 'a' + (r - 'Ａ')
		}
		if r >= 'ａ' && r <= 'ｚ' {
			return 'a' + (r - 'ａ')
		}
		return r
	}, strings.TrimSpace(s)))
}

func pantryCleanToken(s string) string {
	return pantryFold(strings.TrimFunc(s, func(r rune) bool {
		if r == '-' || r == '－' || r == '−' {
			return false
		}
		return unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r)
	}))
}

func pantryDigits(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

func pantryMinuteUnit(s string) bool {
	switch s {
	case "分钟", "分", "min", "mins", "minutes":
		return true
	}
	return false
}

func pantryMinutesWord(tok string) (n int, recognized bool, valid bool) {
	switch tok {
	case "一刻钟":
		return 15, true, true
	case "半小时", "半小时内", "半小时以内", "半个小时内", "半个小时以内":
		return 30, true, true
	}
	suffixes := []string{"分钟以内", "分钟内", "分钟", "分内", "分", "个小时以内", "小时以内", "个小时内", "小时内", "个小时", "小时", "minutes", "mins", "min"}
	for _, suffix := range suffixes {
		if !strings.HasSuffix(tok, suffix) {
			continue
		}
		n, ok := pantryDigits(strings.TrimSuffix(tok, suffix))
		if !ok || n < pantryMinuteFloor || n > pantryMinuteCeil {
			return 0, true, false
		}
		if strings.Contains(suffix, "小时") {
			if n > pantryMinuteCeil/60 {
				return 0, true, false
			}
			n *= 60
		}
		return n, true, true
	}
	return 0, false, false
}

func pantryPreference(tok string) (string, bool) {
	switch tok {
	case "不吃辣", "不辣", "免辣", "不要辣", "忌辣":
		return "不辣", true
	case "清淡", "少盐", "少盐少油", "清淡少油":
		return "清淡", true
	case "少油":
		return "少油", true
	case "素食", "吃素", "素菜", "素", "全素":
		return "素食", true
	case "高蛋白", "多蛋白", "蛋白质", "多蛋白质":
		return "高蛋白", true
	case "下饭":
		return "下饭", true
	case "软嫩", "嫩滑", "嫩一点":
		return "软嫩", true
	case "酸甜":
		return "酸甜", true
	case "甜", "甜口", "香甜":
		return "甜", true
	case "酸辣":
		return "酸辣", true
	case "快手", "快点", "赶时间", "尽快", "简单", "简单点", "省事":
		return "快手", true
	}
	return "", false
}

func pantryDirective(tok string) bool {
	switch tok {
	case "换一个", "换个", "换一道", "换一道菜", "换菜", "再来一个", "再来一道", "下一个", "下一道", "另一个":
		return true
	}
	return false
}

// pantryCanonical maps synonymous names to catalog names. An empty canonical
// name with ok=true means a common kitchen staple that needs no matching.
func pantryCanonical(tok string) (string, bool) {
	switch tok {
	case "盐", "食盐", "油", "食用油", "生抽", "酱油", "醋", "陈醋", "香醋", "糖", "白糖", "淀粉", "面粉", "香油", "水", "清水":
		return "", true
	case "番茄", "西红柿", "洋柿子":
		return "番茄", true
	case "鸡蛋", "蛋", "土鸡蛋", "笨鸡蛋":
		return "鸡蛋", true
	case "土豆", "马铃薯", "洋芋":
		return "土豆", true
	case "豆腐", "嫩豆腐", "老豆腐", "南豆腐", "北豆腐", "内酯豆腐", "水豆腐":
		return "豆腐", true
	case "青椒", "甜椒", "柿子椒", "彩椒", "尖椒", "菜椒":
		return "青椒", true
	case "葱", "小葱", "香葱", "大葱", "葱花":
		return "葱", true
	case "蒜", "大蒜", "蒜末", "蒜头", "蒜瓣":
		return "蒜", true
	case "干辣椒", "辣椒", "小米辣", "辣椒段":
		return "干辣椒", true
	case "白菜", "大白菜", "娃娃菜", "黄芽白":
		return "白菜", true
	case "香菇", "鲜香菇", "冬菇", "花菇":
		return "香菇", true
	case "米饭", "剩米饭", "冷饭", "隔夜饭", "白米饭":
		return "米饭", true
	case "面条", "挂面", "鲜面条", "细面", "粗面", "手擀面", "龙须面":
		return "面条", true
	case "紫菜", "干紫菜", "免洗紫菜":
		return "紫菜", true
	case "虾仁", "鲜虾仁", "冻虾仁", "虾", "鲜虾", "大虾", "基围虾", "明虾":
		return "虾仁", true
	case "黄瓜", "青瓜", "旱黄瓜":
		return "黄瓜", true
	case "青菜", "小白菜", "油菜", "小油菜", "上海青", "菜心", "小青菜":
		return "青菜", true
	case "猪肉", "瘦肉", "猪瘦肉", "猪里脊", "里脊肉", "猪肉丝", "肉丝":
		return "猪肉", true
	case "生菜", "球生菜", "叶生菜", "罗马生菜":
		return "生菜", true
	case "鸡腿", "鸡腿肉", "琵琶腿", "鸡大腿":
		return "鸡腿", true
	case "茄子", "紫茄子", "长茄子", "圆茄子":
		return "茄子", true
	case "面包", "吐司", "吐司片", "全麦吐司", "全麦面包":
		return "面包", true
	case "玉米粒", "玉米", "甜玉米", "甜玉米粒", "玉米罐头":
		return "玉米粒", true
	case "牛奶", "纯牛奶", "鲜牛奶", "鲜奶":
		return "牛奶", true
	case "燕麦", "燕麦片", "即食燕麦", "即食燕麦片", "生燕麦":
		return "燕麦", true
	case "胡萝卜", "红萝卜":
		return "胡萝卜", true
	case "香蕉":
		return "香蕉", true
	}
	return "", false
}

func pantryHas(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

func pantryIDWord(tok string) (int, bool, bool) {
	s := tok
	tagged := strings.HasPrefix(s, "编号")
	if tagged {
		s = strings.TrimPrefix(s, "编号")
	}
	if strings.HasPrefix(s, "第") {
		s = strings.TrimPrefix(s, "第")
		tagged = true
	}
	if strings.HasSuffix(s, "号") {
		s = strings.TrimSuffix(s, "号")
		tagged = true
	}
	if s == "" {
		return 0, tagged, false
	}
	allDigits := true
	for _, r := range s {
		if r < '0' || r > '9' {
			allDigits = false
			break
		}
	}
	if !tagged && !allDigits {
		return 0, false, false
	}
	n, ok := pantryDigits(s)
	if !ok || n < 1 || n > 24 {
		return 0, true, false
	}
	return n, true, true
}

func pantryKeywordMatches(tok string, recipe pantryRecipe) bool {
	if strings.Contains(recipe.pantryName, tok) || recipe.pantryKind == tok {
		return true
	}
	return pantryHas(recipe.pantryTags, tok)
}

func pantryKeywordKnown(tok string, recipes []pantryRecipe) bool {
	if utf8.RuneCountInString(tok) == 0 {
		return false
	}
	for _, recipe := range recipes {
		if pantryKeywordMatches(tok, recipe) {
			return true
		}
	}
	return false
}

func pantryParse(args string, recipes []pantryRecipe) pantryRequest {
	var req pantryRequest
	tokens := strings.FieldsFunc(args, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune("，、,。；;＋+／/：:！!？?|", r)
	})
	for i := 0; i < len(tokens); i++ {
		tok := pantryCleanToken(tokens[i])
		if tok == "" {
			continue
		}
		req.pantrySaw = true
		if minutes, recognized, valid := pantryMinutesWord(tok); recognized {
			if !valid || (req.pantryMinutes != 0 && req.pantryMinutes != minutes) {
				req.pantryProblem = "time"
				return req
			}
			req.pantryMinutes = minutes
			continue
		}
		if n, ok := pantryDigits(tok); ok && i+1 < len(tokens) && pantryMinuteUnit(pantryCleanToken(tokens[i+1])) {
			if n < pantryMinuteFloor || n > pantryMinuteCeil ||
				(req.pantryMinutes != 0 && req.pantryMinutes != n) {
				req.pantryProblem = "time"
				return req
			}
			req.pantryMinutes = n
			i++
			continue
		}
		if pantryDirective(tok) {
			req.pantrySwap = true
			continue
		}
		if pref, ok := pantryPreference(tok); ok {
			if !pantryHas(req.pantryPrefs, pref) {
				req.pantryPrefs = append(req.pantryPrefs, pref)
			}
			continue
		}
		if tok == "编号" && i+1 < len(tokens) {
			id, ok := pantryDigits(pantryCleanToken(tokens[i+1]))
			if !ok || id < 1 || id > 24 || (req.pantryID != 0 && req.pantryID != id) {
				req.pantryProblem = "id"
				return req
			}
			req.pantryID = id
			i++
			continue
		}
		if id, recognized, valid := pantryIDWord(tok); recognized {
			if !valid || (req.pantryID != 0 && req.pantryID != id) {
				req.pantryProblem = "id"
				return req
			}
			req.pantryID = id
			continue
		}
		if canonical, ok := pantryCanonical(tok); ok {
			if canonical != "" && !pantryHas(req.pantryIngredients, canonical) {
				req.pantryIngredients = append(req.pantryIngredients, canonical)
			}
			continue
		}
		if pantryKeywordKnown(tok, recipes) {
			if !pantryHas(req.pantryKeywords, tok) {
				req.pantryKeywords = append(req.pantryKeywords, tok)
			}
			continue
		}
		req.pantryUnknown = true
	}
	return req
}

func pantryEffectiveMinutes(req pantryRequest) int {
	if pantryHas(req.pantryPrefs, "快手") && (req.pantryMinutes == 0 || req.pantryMinutes > 15) {
		return 15
	}
	return req.pantryMinutes
}

func pantryScoreRecipe(recipe pantryRecipe, req pantryRequest, limit int) pantryScored {
	item := pantryScored{pantryRecipe: recipe, pantryMiss: len(recipe.pantryCore), pantryRank: 0}
	for _, name := range recipe.pantryCore {
		if pantryHas(req.pantryIngredients, name) {
			item.pantryScore += 100
			item.pantryHit++
			item.pantryMiss--
		} else {
			item.pantryScore -= 140
		}
	}
	for _, name := range recipe.pantryOptional {
		if pantryHas(req.pantryIngredients, name) {
			item.pantryScore += 12
		}
	}
	for _, pref := range req.pantryPrefs {
		if pantryHas(recipe.pantryTags, pref) {
			item.pantryScore += 65
		} else if pref == "素食" || pref == "不辣" {
			item.pantryScore -= 120
		} else {
			item.pantryScore -= 35
		}
	}
	if limit > 0 {
		if recipe.pantryMinutes <= limit {
			item.pantryScore += 45
		} else {
			item.pantryScore -= 160 + 4*(recipe.pantryMinutes-limit)
		}
	}
	return item
}

func pantryRanked(req pantryRequest, recipes []pantryRecipe, user string) []pantryScored {
	limit := pantryEffectiveMinutes(req)
	ranked := make([]pantryScored, 0, len(recipes))
	for _, recipe := range recipes {
		item := pantryScoreRecipe(recipe, req, limit)
		item.pantryRank = seed("pantry", user, strconv.Itoa(recipe.pantryID))
		ranked = append(ranked, item)
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		a, b := ranked[i], ranked[j]
		if a.pantryScore != b.pantryScore {
			return a.pantryScore > b.pantryScore
		}
		if a.pantryMiss != b.pantryMiss {
			return a.pantryMiss < b.pantryMiss
		}
		if a.pantryHit != b.pantryHit {
			return a.pantryHit > b.pantryHit
		}
		if a.pantryRecipe.pantryMinutes != b.pantryRecipe.pantryMinutes {
			return a.pantryRecipe.pantryMinutes < b.pantryRecipe.pantryMinutes
		}
		if a.pantryRank != b.pantryRank {
			return a.pantryRank < b.pantryRank
		}
		return a.pantryRecipe.pantryID < b.pantryRecipe.pantryID
	})
	return ranked
}

func pantryAnswer(in Input, req pantryRequest, recipes []pantryRecipe) string {
	ranked := pantryRanked(req, recipes, in.User)
	pool := ranked
	if len(req.pantryKeywords) > 0 {
		pool = make([]pantryScored, 0, len(ranked))
		for _, item := range ranked {
			for _, keyword := range req.pantryKeywords {
				if pantryKeywordMatches(keyword, item.pantryRecipe) {
					pool = append(pool, item)
					break
				}
			}
		}
	}
	chosen := pool[0]
	if req.pantryID != 0 {
		target := req.pantryID
		if req.pantrySwap {
			target = target%len(recipes) + 1
		}
		for _, item := range ranked {
			if item.pantryRecipe.pantryID == target {
				chosen = item
				break
			}
		}
	} else if req.pantrySwap {
		if len(pool) < 2 {
			return "这套条件下只找到一道合适的菜。\n下一步：补一样食材或放宽时限，如发 #冰箱 番茄 鸡蛋 换一个。"
		}
		chosen = pool[1]
	}
	if req.pantryID == 0 && len(req.pantryKeywords) > 0 && len(pool) == 1 {
		pool = ranked
	}
	return pantryRenderReply(req, chosen, pool, pantryEffectiveMinutes(req))
}

func pantrySwapHint(name string) string {
	switch name {
	case "番茄":
		return "可换圣女果，切开后多炒半分钟"
	case "豆腐":
		return "可换豆干，口感更紧实"
	case "青椒":
		return "可换彩椒，不辣"
	case "白菜":
		return "可换娃娃菜"
	case "香菇":
		return "可换口蘑"
	case "猪肉":
		return "可换鸡胸肉，切丝后同样炒至全熟"
	case "面包":
		return "可换馒头片"
	case "面条":
		return "可换挂面或鲜面，按包装时间煮"
	}
	return ""
}

func pantryInspiration(in Input, recipes []pantryRecipe) string {
	now := in.Now
	if now.IsZero() {
		now = time.Now()
	}
	now = now.In(time.FixedZone("Asia/Shanghai", 8*60*60))
	dateSeed := strconv.Itoa(now.Year()*1000 + now.YearDay())
	recipe := recipes[int(seed("pantry", in.User, dateSeed)%uint64(len(recipes)))]
	id := strconv.Itoa(recipe.pantryID)
	minutes := strconv.Itoa(recipe.pantryMinutes)
	return "【冰箱救援 · 今日灵感】给 " + alias(in.User) + "：" + id + "号" + recipe.pantryName +
		"，约" + minutes + "分钟，用" + recipe.pantryTools + "。\n下一步：直接发 #冰箱 番茄 鸡蛋 或 #冰箱 土豆 豆腐 15分钟；也可以发 #冰箱 " +
		id + " 看完整做法。"
}

func pantryRenderReply(req pantryRequest, chosen pantryScored, pool []pantryScored, limit int) string {
	recipe := chosen.pantryRecipe
	id := strconv.Itoa(recipe.pantryID)
	minutes := strconv.Itoa(recipe.pantryMinutes)
	header := "【冰箱救援】主推 " + id + " 号" + recipe.pantryName + "，约" + minutes + "分钟，用" + recipe.pantryTools + "。"
	steps := make([]string, 0, len(recipe.pantrySteps))
	for i, step := range recipe.pantrySteps {
		steps = append(steps, strconv.Itoa(i+1)+". "+step)
	}
	stepsLine := "做法：" + strings.Join(steps, " ")
	lines := []string{header, stepsLine}
	missing := make([]string, 0, len(recipe.pantryCore))
	for _, name := range recipe.pantryCore {
		if pantryHas(req.pantryIngredients, name) {
			continue
		}
		entry := name
		if hint := pantrySwapHint(name); hint != "" {
			entry += "（" + hint + "）"
		}
		missing = append(missing, entry)
	}
	if len(missing) > 0 {
		lines = append(lines, "缺料："+strings.Join(missing, "；")+"。")
	} else {
		lines = append(lines, "食材："+strings.Join(recipe.pantryCore, "、")+"已齐，盐油等基础调料默认厨房常有。")
	}
	extras := make([]string, 0, len(recipe.pantryOptional))
	for _, name := range recipe.pantryOptional {
		if pantryHas(req.pantryIngredients, name) {
			extras = append(extras, name)
		}
	}
	if len(extras) > 0 {
		lines = append(lines, "可顺手加："+strings.Join(extras, "、")+"。")
	}
	if limit > 0 && recipe.pantryMinutes > limit {
		label := "当前时限"
		if req.pantryMinutes == 0 {
			label = "快手目标"
		}
		lines = append(lines, "提醒：约需"+minutes+"分钟，超过"+label+strconv.Itoa(limit)+"分钟，请先确认时间够用。")
	}
	if req.pantryUnknown {
		lines = append(lines, "备注：未收录的食材没有参与匹配。")
	}
	alternatives := make([]string, 0, 2)
	for _, item := range pool {
		if item.pantryRecipe.pantryID == recipe.pantryID {
			continue
		}
		alt := strconv.Itoa(item.pantryRecipe.pantryID) + "号" + item.pantryRecipe.pantryName +
			" " + strconv.Itoa(item.pantryRecipe.pantryMinutes) + "分钟"
		if item.pantryMiss > 0 {
			alt += "，缺" + strconv.Itoa(item.pantryMiss) + "样"
		} else {
			alt += "，食材齐"
		}
		alternatives = append(alternatives, alt)
		if len(alternatives) == 2 {
			break
		}
	}
	if len(alternatives) > 0 {
		lines = append(lines, "备选："+strings.Join(alternatives, "；")+"。")
	}
	if limit > 0 && recipe.pantryMinutes > limit {
		lines = append(lines, "下一步：把时限放宽到 "+minutes+" 分钟再试，或按编号看别的菜，如 #冰箱 9 番茄 鸡蛋。")
	} else {
		lines = append(lines, "下一步：同食材加“换一个”看别的主推；点名某道可发 #冰箱 9 番茄 鸡蛋。")
	}
	text := strings.Join(lines, "\n")
	if len(text) >= pantryMaxReply {
		short := header + "\n" + stepsLine + "\n下一步：同食材加“换一个”可以换道，或发 #冰箱 " + id + " 再点这道。"
		if len(short) < pantryMaxReply {
			return short
		}
		return "【冰箱救援】回复较长，已精简显示。\n下一步：带上主要食材并加“换一个”，或补上缺料后再发 #冰箱。"
	}
	return text
}
