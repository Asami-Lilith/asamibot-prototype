package arcade

import (
	"context"
	"strings"
	"time"

	"lilith-bot/internal/store"
)

const (
	arcadeMenuCommand = "游乐场"
	arcadeHelpCommand = "游戏帮助"

	arcadeUnknownText  = "没认出这个指令。\n下一步：发送 #游乐场 查看可用玩法。"
	arcadeTooLongText  = "输入太长了，请精简后再试。\n下一步：发送 #游戏帮助 模块名 查看用法。"
	arcadeArgsLongText = "参数太长了，请精简后再试。\n下一步：发送 #游戏帮助 模块名 查看用法。"
	arcadeMenuExtra    = "菜单不带参数。\n下一步：发送 #游乐场 查看可用玩法。"
	arcadeHelpUnknown  = "没找到这个玩法。\n下一步：发送 #游戏帮助 查看全部可用模块。"
)

var arcadeModules = []arcadeModule{
	{
		ID: "dive", Label: "深潜", Category: "游戏", Commands: []string{"深潜"},
		Summary: "分工打捞并返航",
		Usage:   "#深潜 开始|下潜|打捞|上浮|状态|帮助；事件时发 #深潜 稳 或 #深潜 搏。",
		Example: "#深潜 开始", Run: dive,
	},
	{
		ID: "vault", Label: "破译", Category: "游戏", Commands: []string{"破译"},
		Summary: "猜四位数字解线索",
		Usage:   "#破译 0123 猜一次；#破译 提示；#破译 规则；通关后 #破译 再来。",
		Example: "#破译 0123", Run: vault,
	},
	{
		ID: "reef", Label: "钓鱼", Category: "游戏", Commands: []string{"钓鱼", "鱼缸", "鱼谱"},
		Summary: "共享鱼缸按潮汐钓鱼",
		Usage:   "#钓鱼 [浅滩|礁盘|暗礁|深海]；#鱼缸；#鱼谱。",
		Example: "#钓鱼 浅滩", RenderBound: true, Run: reef,
	},
	{
		ID: "sky", Label: "星图与像素岛", Category: "创作", Commands: []string{"星图", "像素岛"},
		Summary: "生成星图与像素岛",
		Usage:   "#星图|#像素岛 留空用今日种子；可加短语、随机、夜雨/雪夜/金昏、配方1~6、@世界码。",
		Example: "#星图", RenderBound: true, Run: sky,
	},
	{
		ID: "party", Label: "擂台与碰运气", Category: "游戏", Commands: []string{"擂台", "碰运气"},
		Summary: "擂台对决或掷骰冲榜",
		Usage:   "#擂台 发起|加入|陪练|状态|认输，轮到时发招式；#碰运气 开始|再掷|收手|榜。",
		Example: "#擂台 发起", Run: party,
	},
	{
		ID: "lantern", Label: "灯阵", Category: "游戏", Commands: []string{"灯阵"},
		Summary: "5×5 追灯解谜",
		Usage:   "#灯阵 11 或 #灯阵 1,1；批量 #灯阵 11 23 34；#灯阵 提示；全灭后 #灯阵 再来。",
		Example: "#灯阵 11", Run: lantern,
	},
	{
		ID: "gazette", Label: "街报", Category: "生活", Commands: []string{"街报"},
		Summary: "今日群内小报与进展",
		Usage:   "#街报（不带参数）；每天按群生成报头、短讯或彩蛋、今日可玩推荐与已启用模块进展。",
		Example: "#街报",
	},
	{
		ID: "meet", Label: "凑局", Category: "生活", Commands: []string{"凑局"},
		Summary: "选空闲时间推荐交集",
		Usage:   "#凑局 发起 桌游|约饭|开黑|散步|读书；#凑局 选 1 3 选时段；#凑局 统计；#凑局 敲定 [编号]；#凑局 退出；#凑局 取消。",
		Example: "#凑局 发起 桌游", Run: meet,
	},
	{
		ID: "pantry", Label: "冰箱", Category: "生活", Commands: []string{"冰箱"},
		Summary: "按食材推荐做法",
		Usage:   "#冰箱 番茄 鸡蛋 [1-240分钟] [换一个]；可加 不辣|清淡|少油|素食|高蛋白|快手；#冰箱 1-24 指定菜谱；只读推荐，不存状态、不回显输入。",
		Example: "#冰箱 番茄 鸡蛋", Run: pantry,
	},
	{
		ID: "roam", Label: "猫旅", Category: "连载", Commands: []string{"猫旅", "旅册"},
		Summary: "带纪念物旅行，跨日回信",
		Usage:   "#猫旅 出发 [沿河|登高|穿夜] [纸伞|糖罐|旧票]（也可用编号 1/2/3）；#猫旅 查看|接回；#旅册 翻盖章收藏。",
		Example: "#猫旅 出发", Run: roam,
	},
	{
		ID: "street", Label: "造街", Category: "创作", Commands: []string{"造街", "街景"},
		Summary: "共建商店，街景出图",
		Usage:   "#造街 书店（书店/茶铺/花店/面包房/面馆/钟表铺/灯铺/唱片行/照相馆/邮局）；#造街 灯光 暖黄|招牌 木牌|装饰 花箱；#造街 点灯 2|换店 花店|退店|状态；#街景 只读生成全景 PNG。",
		Example: "#造街 书店", RenderBound: true, Run: street,
	},
	{
		ID: "stage", Label: "剧场", Category: "创作", Commands: []string{"剧场", "片单"},
		Summary: "群友多幕选择拍电影",
		Usage:   "#剧场 开拍；#剧场 1|2|3 选幕接力（4幕短剧，20分钟）；#片单 看片单；#片单 1-6 回看结局与匿名演职员表。",
		Example: "#剧场 开拍", Run: stage,
	},
	{
		ID: "doll", Label: "潮汐衣橱", Category: "创作", Commands: []string{"捏人", "角色卡"},
		Summary: "16bit像素角色换装与角色卡",
		Usage:   "#捏人 查看草稿；#捏人 随机|选项|帮助；#捏人 导入 外观码|使用|保存 1-3|切换 1-3；#捏人 性别=女 长发 樱粉；#角色卡 生成当前角色卡 PNG。",
		Example: "#捏人", RenderBound: true, Run: doll,
	},
	{
		ID: "train", Label: "末班车", Category: "游戏", Commands: []string{"末班车"},
		Summary: "每日七站选路肉鸽构筑",
		Usage:   "#末班车 发车 [1/2]|每日；#末班车 1/2/3 选路或选票（2/4/6站后构筑异能票）；#末班车 状态|票夹|图鉴|下车|确认|帮助；#末班车 试跑 [1-3顺序，最多10位]（只读模拟）；终点赢纪念章。",
		Example: "#末班车 发车", Run: train,
	},
	{
		ID: "harbor", Label: "雾港", Category: "游戏", Commands: []string{"雾港", "身份卡", "雾港地图", "继续"},
		Summary: "六程雾港航程",
		Usage:   "#雾港 入港 灯师|信使|潜客；启程；1|2；扎营|返航|接力|修灯；档案|设置 夜蓝|琥珀|极简|详细、教学、地图、身份卡、回顾、帮助；别名 #继续 #身份卡 #雾港地图。",
		Example: "#雾港 入港 灯师", RenderBound: true, Run: harbor,
	},
	{
		ID: "night", Label: "雾港夜班", Category: "游戏", Commands: []string{"跑团", "团况"},
		Summary: "2-6人四幕夜班协作",
		Usage:   "#跑团 开团 灯师|潜客|信使|加入 灯师|潜客|信使|出发|1|2|助阵|催场|离队|收团|战报|教学|帮助|状态；#团况 只读查看当前局面。",
		Example: "#跑团 开团 灯师", RenderBound: true, Run: night,
	},
}

func init() {
	for i := range arcadeModules {
		if arcadeModules[i].ID == "gazette" {
			arcadeModules[i].Run = gazette
		}
	}
}

type arcadeDisabledSet struct {
	all bool
	ids map[string]struct{}
}

// Match accepts only an explicit # or / followed by a complete first word.
func Match(text string) bool {
	command, _, ok := arcadeParse(text)
	if !ok {
		return false
	}
	if command == arcadeMenuCommand || command == arcadeHelpCommand {
		return true
	}
	_, found := arcadeFindCommand(command)
	return found
}

type GroupTarget struct {
	Member  string
	Invalid bool
}

func Handle(ctx context.Context, db *store.Store, disabled []string, bot, chat, user, key, text string, now time.Time) (Result, error) {
	return HandleTarget(ctx, db, disabled, bot, chat, user, key, text, now, GroupTarget{})
}
func HandleTarget(ctx context.Context, db *store.Store, disabled []string, bot, chat, user, key, text string, now time.Time, target GroupTarget) (Result, error) {
	if len(text) > arcadeMaxInputBytes {
		return Result{Text: arcadeTooLongText}, nil
	}
	command, args, ok := arcadeParse(text)
	if !ok {
		return Result{Text: arcadeUnknownText}, nil
	}
	blocked := arcadeParseDisabled(disabled)
	if command == arcadeMenuCommand {
		if blocked.all {
			return Result{Text: arcadePausedText}, nil
		}
		if len(args) > arcadeMaxArgsBytes {
			return Result{Text: arcadeArgsLongText}, nil
		}
		if args != "" {
			return Result{Text: arcadeMenuExtra}, nil
		}
		mods := arcadeEnabledModules(blocked)
		if len(mods) == 0 {
			return Result{Text: arcadePausedText}, nil
		}
		return Result{Text: arcadeMenuText(mods)}, nil
	}
	if command == arcadeHelpCommand {
		if blocked.all {
			return Result{Text: arcadePausedText}, nil
		}
		if len(args) > arcadeMaxArgsBytes {
			return Result{Text: arcadeArgsLongText}, nil
		}
		if args == "" {
			mods := arcadeEnabledModules(blocked)
			if len(mods) == 0 {
				return Result{Text: arcadePausedText}, nil
			}
			return Result{Text: arcadeHelpOverview(mods)}, nil
		}
		mod, found := arcadeFindModule(args)
		if !found {
			return Result{Text: arcadeHelpUnknown}, nil
		}
		if arcadeModuleBlocked(blocked, mod) {
			return Result{Text: arcadeModuleDisabled(mod)}, nil
		}
		return Result{Text: arcadeHelpDetail(mod)}, nil
	}
	mod, found := arcadeFindCommand(command)
	if !found {
		return Result{Text: arcadeUnknownText}, nil
	}
	if arcadeModuleBlocked(blocked, mod) {
		return Result{Text: arcadeModuleDisabled(mod)}, nil
	}
	if len(args) > arcadeMaxArgsBytes {
		return Result{Text: arcadeArgsLongText}, nil
	}
	in := Input{
		Command: command, Args: args, Bot: bot, Chat: chat, User: user,
		Key: key, Now: arcadeNow(now), GroupTarget: target,
	}
	if mod.ID == "train" {
		fields := strings.Fields(args)
		if len(fields) > 0 && fields[0] == "试跑" {
			return previewTrain(ctx, nil, mod, in, fields)
		}
	}
	if mod.ID == "harbor" {
		fields := strings.Fields(args)
		if len(fields) == 1 && fields[0] == "启程" {
			in.HarborLinks = harborLinks(ctx, db, blocked, in)
		}
	}
	if mod.ID == "harbor" || mod.ID == "night" {
		in = dollResolveInput(ctx, db, blocked, in)
	}
	if mod.ID == "gazette" {
		return arcadeGazette(ctx, db, blocked, in)
	}
	return arcadeExecuteModule(ctx, db, mod, in)
}

func arcadeParseDisabled(disabled []string) arcadeDisabledSet {
	set := arcadeDisabledSet{ids: make(map[string]struct{}, len(disabled))}
	for _, raw := range disabled {
		id := strings.ToLower(strings.TrimSpace(raw))
		if id == "" {
			continue
		}
		if id == "all" {
			set.all = true
			continue
		}
		set.ids[id] = struct{}{}
	}
	return set
}

func arcadeModuleBlocked(blocked arcadeDisabledSet, mod arcadeModule) bool {
	if blocked.all {
		return true
	}
	_, found := blocked.ids[strings.ToLower(mod.ID)]
	return found
}

func arcadeEnabledModules(blocked arcadeDisabledSet) []arcadeModule {
	out := make([]arcadeModule, 0, len(arcadeModules))
	for _, mod := range arcadeModules {
		if !arcadeModuleBlocked(blocked, mod) {
			out = append(out, mod)
		}
	}
	return out
}

func arcadeFindCommand(command string) (arcadeModule, bool) {
	for _, mod := range arcadeModules {
		if arcadeModuleCommands(mod, command) {
			return mod, true
		}
	}
	return arcadeModule{}, false
}

func arcadeFindModule(argument string) (arcadeModule, bool) {
	name := strings.TrimSpace(argument)
	if strings.HasPrefix(name, "#") || strings.HasPrefix(name, "/") {
		name = strings.TrimSpace(name[1:])
	}
	for _, mod := range arcadeModules {
		if strings.EqualFold(mod.ID, name) || mod.Label == name {
			return mod, true
		}
	}
	return arcadeFindCommand(name)
}

func arcadeMenuText(mods []arcadeModule) string {
	var b strings.Builder
	b.WriteString("【游乐场】发指令开局，群内共享进度\n")
	for _, category := range []string{"生活", "连载", "创作", "游戏"} {
		wrote := false
		for _, mod := range mods {
			if mod.Category != category {
				continue
			}
			if !wrote {
				b.WriteString(category)
				b.WriteByte('\n')
				wrote = true
			}
			b.WriteString("• #")
			b.WriteString(strings.Join(mod.Commands, " #"))
			b.WriteString(" 例：")
			b.WriteString(mod.Example)
			b.WriteString("｜")
			b.WriteString(mod.Summary)
			b.WriteByte('\n')
		}
	}
	b.WriteString("下一步：#游戏帮助 模块名 看详细用法。")
	return b.String()
}

func arcadeHelpOverview(mods []arcadeModule) string {
	var b strings.Builder
	b.WriteString("【游戏帮助】\n")
	for _, mod := range mods {
		b.WriteString("#")
		b.WriteString(strings.Join(mod.Commands, " / #"))
		b.WriteString("｜")
		b.WriteString(mod.Summary)
		b.WriteByte('\n')
	}
	b.WriteString("下一步：发送 #游戏帮助 模块名 查看详细用法。")
	return b.String()
}

func arcadeHelpDetail(mod arcadeModule) string {
	return "【" + mod.Label + "】\n" + mod.Summary + "\n指令：" + mod.Usage +
		"\n示例：" + mod.Example + "\n下一步：发送 " + mod.Example + "。"
}

func arcadeModuleDisabled(mod arcadeModule) string {
	return mod.Label + "暂未开放。\n下一步：发送 #游乐场 查看可用玩法。"
}
