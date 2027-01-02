package arcade

import "strings"

const socialGuide = "**绵雪 · 本群搭档**\n\n先用 #捏人 使用 穿上角色。\n\n#角色卡 碰拳 @群友\n#角色卡 击掌 @群友\n#角色卡 牵手 @群友\n#角色卡 绑定 @群友\n#角色卡 碰拳 · 使用已绑定搭档\n#角色卡 解绑\n\n绑定只记录自己的快捷选择，跟随对方当前装扮。\n#角色卡 关闭互动 或 #角色卡 开启互动"

func dollSocial(in Input, cmd, args string, st dollStoreState, key string, u dollUserState) (Result, bool) {
	op, rest := dollSplitHead(args)
	if cmd == "捏人" && op == "拍照" {
		op, rest = dollSplitHead(rest)
		if !snowPair(op) {
			return Result{}, false
		}
	}
	if cmd != "角色卡" && !snowPair(op) {
		return Result{}, false
	}
	reply := func(s string) (Result, bool) { return Result{Text: s}, true }
	save := func(s string) (Result, bool) {
		if !dollSetUser(&st, key, u) {
			return dollFullResult(), true
		}
		return Result{Text: s, State: st}, true
	}
	switch op {
	case "击掌", "牵手", "绑定", "解绑", "碰拳", "互动", "开启互动", "关闭互动":
	default:
		return Result{}, false
	}
	t := in.GroupTarget
	if t.Invalid {
		return reply("请只 @ 一位其他群友，不支持自己、多人或全体成员。")
	}
	if rest != "" {
		if snowPair(op) && t.Member == "" && cmd == "捏人" && !strings.Contains(rest, "@") {
			return Result{}, false
		}
		return reply("请用 QQ 的 @ 选择一位群友，或发送 #角色卡 互动。")
	}
	switch op {
	case "互动":
		status := "开启"
		if u.Private {
			status = "关闭"
		}
		bound := "未绑定"
		if u.Partner != "" {
			bound = "已绑定"
		}
		return reply(socialGuide + "\n\n" + bound + " · 互动" + status)
	case "解绑":
		u.Partner = ""
		return save("已解除本群搭档绑定。")
	case "关闭互动":
		u.Private = true
		return save("已关闭本群角色互动，其他人无法再调用你的角色。")
	case "开启互动":
		u.Private = false
		return save("已开启本群互动。群友仅能使用你的当前装扮合照。")
	}
	if u.Private {
		return reply("互动已关闭。发送 #角色卡 开启互动 后再试。")
	}
	other := u.Partner
	if t.Member != "" {
		other = dollUserKey(t.Member)
	} else if op == "绑定" || other == "" {
		return reply("请用 QQ 的 @ 选择一位群友。若 QQ 未传递成员信息，可用 #捏人 拍照 碰拳 对方外观码。")
	}
	v := st.Users[other]
	partner, ok := dollWorn(v)
	if !ok || v.Private || other == key {
		return reply("搭档当前不可用。请确认对方在本群已用 #捏人 使用 穿上角色并开启互动。")
	}
	if op == "绑定" {
		u.Partner = other
		return save("已绑定本群搭档，自动跟随对方换装。发送 #角色卡 碰拳 即可合照。")
	}
	mine, ok := dollWorn(u)
	if !ok {
		return reply("请先发送 #捏人 使用 穿上自己的角色。")
	}
	r := snowPhoto(mine, op+" "+dollEncode(partner))
	if len(r.PNG) > 0 {
		r.Text = "**绵雪 · " + op + "**\n\n左边是你，右边是搭档。两人均使用当前装扮。"
	}
	return r, true
}
