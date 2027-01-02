package runtime

import (
	"strings"
	"time"

	"lilith-bot/internal/arcade"
	"lilith-bot/internal/config"
	"lilith-bot/internal/guide"
	"lilith-bot/internal/model"
	"lilith-bot/internal/outbound"
)

const (
	arcadeImageFailureText = "图片没发出来，回复「#游乐场」重新选一局。"
	arcadeEmptyResultText  = "这局没有返回结果，回复「#游乐场」重新选一局。"
	arcadeEngineErrorText  = "游戏暂时没响应，回复「#游乐场」再试一次。"
)

var arcadeWidthReplacer = strings.NewReplacer(
	"０", "0", "１", "1", "２", "2", "３", "3", "４", "4",
	"５", "5", "６", "6", "７", "7", "８", "8", "９", "9",
)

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
	res, err := arcade.HandleTarget(a.ctx, a.b.Store, disabled, a.b.ID, a.conv.Key(), in.AuthorID, in.DedupKey, target, time.Now(), arcadeGroupTarget(in))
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
	sheet := false
	if len(res.PNG) == 0 && in != nil && isGuideRequest(arcadeCanonicalContent(in.Content)) {
		res.PNG = guide.Render(text, guide.Default)
		sheet = len(res.PNG) > 0
	}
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
		Final:            sheet || text == "",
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
	if sheet || text == "" {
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

func arcadeGroupTarget(in *model.Inbound) arcade.GroupTarget {
	var target arcade.GroupTarget
	if in.Kind != model.KindGroup {
		return target
	}
	for _, m := range in.Mentions {
		if m.IsYou {
			continue
		}
		if m.IsAll || m.ID == "" || m.ID == in.AuthorID || target.Member != "" && target.Member != m.ID {
			return arcade.GroupTarget{Invalid: true}
		}
		target.Member = m.ID
	}
	return target
}

func isGuideRequest(s string) bool {
	f := strings.Fields(strings.TrimLeft(s, "/#"))
	if len(f) == 0 {
		return false
	}
	if f[0] == "游戏帮助" {
		return true
	}
	if len(f) != 2 {
		return false
	}
	switch f[1] {
	case "帮助", "help", "教学", "规则", "选项", "互动", "拍照", "搭配":
		return true
	}
	return false
}
