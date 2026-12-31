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
		ID: "dive", Label: "深潜", Commands: []string{"深潜"},
		Summary: "多人共用一艘船，分配氧气打捞并返航。",
		Usage:   "#深潜 开始|下潜|打捞|上浮|状态|帮助；事件时发 #深潜 稳 或 #深潜 搏。",
		Example: "#深潜 开始", Run: dive,
	},
	{
		ID: "vault", Label: "破译", Commands: []string{"破译"},
		Summary: "猜四位数字，共享命中与错位线索。",
		Usage:   "#破译 0123 猜一次；#破译 提示；#破译 规则；通关后 #破译 再来。",
		Example: "#破译 0123", Run: vault,
	},
	{
		ID: "reef", Label: "钓鱼", Commands: []string{"钓鱼", "鱼缸", "鱼谱"},
		Summary: "群共享鱼缸，按潮汐选钓点集鱼。",
		Usage:   "#钓鱼 [浅滩|礁盘|暗礁|深海]；#鱼缸；#鱼谱。",
		Example: "#钓鱼 浅滩", RenderBound: true, Run: reef,
	},
	{
		ID: "sky", Label: "星图与像素岛", Commands: []string{"星图", "像素岛"},
		Summary: "用短语或今日种子生成星图、像素岛。",
		Usage:   "#星图 [种子短语]；#像素岛 [种子短语]；短语留空用今日种子。",
		Example: "#星图", RenderBound: true, Run: sky,
	},
	{
		ID: "party", Label: "擂台与碰运气", Commands: []string{"擂台", "碰运气"},
		Summary: "回合制擂台对决，或掷骰冲今日群榜。",
		Usage:   "#擂台 发起|加入|陪练|状态|认输，轮到时发招式；#碰运气 开始|再掷|收手|榜。",
		Example: "#擂台 发起", Run: party,
	},
	{
		ID: "lantern", Label: "灯阵", Commands: []string{"灯阵"},
		Summary: "5×5 追灯解谜，群友接力点灯。",
		Usage:   "#灯阵 11 或 #灯阵 1,1；批量 #灯阵 11 23 34；#灯阵 提示；全灭后 #灯阵 再来。",
		Example: "#灯阵 11", Run: lantern,
	},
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

func Handle(ctx context.Context, db *store.Store, disabled []string, bot, chat, user, key, text string, now time.Time) (Result, error) {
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
		Key: key, Now: arcadeNow(now),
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
	b.WriteString("【游乐场】群内共享进度，发指令即可开局\n")
	for _, mod := range mods {
		b.WriteString("• #")
		b.WriteString(strings.Join(mod.Commands, " / #"))
		b.WriteString("｜")
		b.WriteString(mod.Summary)
		b.WriteString("\n  例：")
		b.WriteString(mod.Example)
		b.WriteByte('\n')
	}
	b.WriteString("下一步：发送 #游戏帮助 模块名 查看详细指令。")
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
