package runtime

import (
	"strings"
	"time"

	"lilith-bot/internal/arcade"
	"lilith-bot/internal/config"
	"lilith-bot/internal/model"
	"lilith-bot/internal/outbound"
)

const (
	arcadeImageFailureText = "图片没发出来，回复「#游乐场」重新选一局。"
	arcadeEmptyResultText  = "这局没有返回结果，回复「#游乐场」重新选一局。"
	arcadeEngineErrorText  = "游戏暂时没响应，回复「#游乐场」再试一次。"
)

var arcadeWidthReplacer = strings.NewReplacer(
	"／", "/", "＃", "#",
	"０", "0", "１", "1", "２", "2", "３", "3", "４", "4",
	"５", "5", "６", "6", "７", "7", "８", "8", "９", "9",
)

var arcadeDirectNames = map[string]string{
	"游乐场": "游乐场", "玩游戏": "游乐场", "游戏菜单": "游乐场",
	"游戏帮助": "游戏帮助", "雾港": "雾港", "雾港地图": "雾港地图", "身份卡": "身份卡",
	"深潜": "深潜", "破译": "破译", "钓鱼": "钓鱼", "鱼缸": "鱼缸", "鱼谱": "鱼谱",
	"星图": "星图", "像素岛": "像素岛", "擂台": "擂台", "碰运气": "碰运气",
	"灯阵": "灯阵", "街报": "街报", "凑局": "凑局", "冰箱": "冰箱",
	"猫旅": "猫旅", "旅册": "旅册", "造街": "造街", "街景": "街景",
	"剧场": "剧场", "片单": "片单", "末班车": "末班车",
	"捏人": "捏人", "角色卡": "角色卡",
}

var harborDirectArgs = map[string]bool{
	"启程": true, "入港": true, "扎营": true, "返航": true, "接力": true,
	"修灯": true, "设置": true, "档案": true, "教学": true, "地图": true,
	"身份卡": true, "回顾": true, "帮助": true, "继续": true, "1": true, "2": true,
}

var nightDirectArgs = map[string]bool{
	"开团": true, "加入": true, "出发": true, "1": true, "2": true,
	"助阵": true, "催场": true, "离队": true, "收团": true,
	"战报": true, "教学": true, "帮助": true, "状态": true,
}

// arcadeCanonicalContent normalizes accepted prefixes and a short exact
// whitelist into the canonical #command form. Unmatched chat stays as-is.
func arcadeCanonicalContent(text string) string {
	s := strings.TrimSpace(text)
	for strings.HasPrefix(s, "<@") {
		end := strings.IndexByte(s, '>')
		if end < 0 {
			break
		}
		s = strings.TrimSpace(s[end+1:])
	}
	fields := strings.Fields(arcadeWidthReplacer.Replace(s))
	if len(fields) == 0 {
		return ""
	}
	if fields[0] == "#" || fields[0] == "/" {
		if len(fields) == 1 {
			return fields[0]
		}
		fields = append([]string{fields[0] + fields[1]}, fields[2:]...)
	}
	joined := strings.Join(fields, " ")
	if strings.HasPrefix(joined, "#") || strings.HasPrefix(joined, "/") {
		return joined
	}
	return arcadeDirectWhitelist(fields)
}

func arcadeDirectWhitelist(fields []string) string {
	if len(fields) == 1 {
		if fields[0] == "跑团" {
			return "#跑团"
		}
		if fields[0] == "团况" {
			return "#团况"
		}
		if target, ok := arcadeDirectNames[fields[0]]; ok {
			return "#" + target
		}
		return fields[0]
	}
	if fields[0] == "捏人" || fields[0] == "角色卡" {
		return "#" + strings.Join(fields, " ")
	}
	if fields[0] == "跑团" && nightDirectArgs[fields[1]] {
		return "#" + strings.Join(fields, " ")
	}
	if fields[0] == "雾港" && harborDirectArgs[fields[1]] {
		return "#" + strings.Join(fields, " ")
	}
	return strings.Join(fields, " ")
}

func (a *actor) classifyInbound(in *model.Inbound) command {
	if in == nil || a.m == nil || a.m.cfg == nil {
		return cmdNone
	}
	target := arcadeCanonicalContent(in.Content)
	if arcadeRoleCardRoute(target) && arcadeCommandAllowed(a.m.cfg, in) && arcade.Match(target) {
		return cmdArcade
	}
	if cmd := classify(in.Content, a.m.cfg.Commands.Enabled, a.m.cfg.Rest.IsEnabled()); cmd != cmdNone {
		return cmd
	}
	if !arcadeCommandAllowed(a.m.cfg, in) {
		return cmdNone
	}
	if target != "" && arcade.Match(target) {
		return cmdArcade
	}
	return cmdNone
}

func arcadeRoleCardRoute(target string) bool {
	return target == "#角色卡" || strings.HasPrefix(target, "#角色卡 ") ||
		target == "/角色卡" || strings.HasPrefix(target, "/角色卡 ")
}

func arcadeCommandAllowed(cfg *config.Loaded, in *model.Inbound) bool {
	if cfg == nil || in == nil || !cfg.Commands.Enabled || cfg.Mode == "observe" || in.Ambient {
		return false
	}
	return strings.TrimSpace(in.Content) != ""
}

func (a *actor) handleArcade(it *item) {
	if a == nil || it == nil || it.in == nil || a.m == nil || a.m.cfg == nil || a.b == nil || a.b.Store == nil || a.b.Sender == nil {
		if a != nil && a.m != nil && a.m.log != nil {
			bot := ""
			if a.b != nil {
				bot = a.b.ID
			}
			a.m.log.Error("runtime.arcade.unavailable", "bot", bot)
		}
		return
	}
	in := it.in
	disabled := append([]string(nil), a.m.cfg.Commands.ArcadeDisabled...)
	target := arcadeCanonicalContent(in.Content)
	res, err := arcade.Handle(a.ctx, a.b.Store, disabled, a.b.ID, a.conv.Key(), in.AuthorID, in.DedupKey, target, time.Now())
	if err != nil {
		a.m.log.Warn("runtime.arcade.failed", "bot", a.b.ID, "conv", a.conv.Key(), "key", in.DedupKey, "err", err)
		if sendErr := a.sendArcadeText(in, arcadeEngineErrorText); sendErr != nil {
			a.m.log.Warn("runtime.arcade.error_reply_failed", "bot", a.b.ID, "conv", a.conv.Key(), "err", sendErr)
		}
		return
	}
	a.m.log.Info("runtime.arcade.handled", "bot", a.b.ID, "kind", string(a.conv.Kind), "image", len(res.PNG) > 0)
	a.sendArcadeResult(in, res)
}

func (a *actor) sendArcadeResult(in *model.Inbound, res arcade.Result) {
	text := strings.TrimSpace(res.Text)
	if len(res.PNG) == 0 {
		if text == "" {
			text = arcadeEmptyResultText
		}
		if err := a.sendArcadeText(in, text); err != nil {
			a.m.log.Warn("runtime.arcade.text_failed", "bot", a.b.ID, "conv", a.conv.Key(), "err", err)
		}
		return
	}

	turnKey := arcadeTurnKey(a.conv, in.DedupKey)
	_, err := a.b.Sender.Send(a.ctx, a.conv, outbound.Payload{
		TurnKey:          turnKey,
		TriggerKey:       in.DedupKey,
		MsgID:            in.MessageID,
		Final:            text == "",
		PassiveOnly:      true,
		ImageData:        res.PNG,
		ImageName:        "arcade.png",
		ImageContentType: "image/png",
		ForceText:        true,
	})
	if err != nil {
		a.m.log.Warn("runtime.arcade.image_failed", "bot", a.b.ID, "conv", a.conv.Key(), "err", err)
		fallback := text
		if fallback == "" {
			fallback = arcadeImageFailureText
		}
		if sendErr := a.sendArcadeText(in, fallback); sendErr != nil {
			a.m.log.Warn("runtime.arcade.fallback_failed", "bot", a.b.ID, "conv", a.conv.Key(), "err", sendErr)
		}
		return
	}
	if text == "" {
		return
	}
	if err := a.sendArcadeText(in, text); err != nil {
		a.m.log.Warn("runtime.arcade.text_failed", "bot", a.b.ID, "conv", a.conv.Key(), "err", err)
	}
}

func (a *actor) sendArcadeText(in *model.Inbound, text string) error {
	md, plain := arcadeLayout(text)
	if strings.TrimSpace(plain) == "" {
		plain = text
	}
	if strings.TrimSpace(md) == "" {
		md = plain
	}
	payload := outbound.Payload{
		TurnKey:     arcadeTurnKey(a.conv, in.DedupKey),
		TriggerKey:  in.DedupKey,
		MsgID:       in.MessageID,
		Final:       true,
		PassiveOnly: true,
		Text:        plain,
		ForceText:   true,
	}
	if a.m.cfg != nil && a.m.cfg.Markdown.IsEnabled() {
		payload.Text = md
		payload.PlainText = plain
		payload.ForceMarkdown = true
		payload.ForceText = false
	}
	_, err := a.b.Sender.Send(a.ctx, a.conv, payload)
	return err
}

func arcadeTurnKey(conv model.Conversation, dedupKey string) string {
	return conv.Key() + "|arcade:" + dedupKey
}
