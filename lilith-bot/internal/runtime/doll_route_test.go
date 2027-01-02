package runtime

import (
	"testing"

	"lilith-bot/internal/config"
	"lilith-bot/internal/model"
)

func TestDollRoutePriorityAndAliases(t *testing.T) {
	cfg := &config.Loaded{Config: config.Defaults()}
	a := &actor{m: &Manager{cfg: cfg}}

	arcadeCases := []string{
		"#角色卡", "/角色卡", "#角色卡 查询", "<@!self-openid> /角色卡",
		"#捏人", "/捏人", "#捏人 随机", "/捏人 拍照 回眸", "/捏人 选项",
	}
	for _, raw := range []string{"捏人", "捏人 拍照", "角色卡", "/#捏人", "//捏人", "##捏人", "＃捏人", "聊聊 /捏人"} {
		if a.classifyInbound(&model.Inbound{Content: raw}) == cmdArcade {
			t.Fatalf("unexpected game: %s", raw)
		}
	}
	for _, content := range arcadeCases {
		if got := a.classifyInbound(&model.Inbound{Content: content}); got != cmdArcade {
			t.Fatalf("classify %q = %v, want cmdArcade", content, got)
		}
	}

	legacyCases := []string{"#角色", "/角色", "#角色 查询", "/抽卡", "#角色卡牌"}
	for _, content := range legacyCases {
		if got := a.classifyInbound(&model.Inbound{Content: content}); got != cmdRole {
			t.Fatalf("classify %q = %v, want cmdRole", content, got)
		}
	}
	if got := a.classifyInbound(&model.Inbound{Content: "角色卡牌"}); got != cmdNone {
		t.Fatalf("ordinary role-card text classified as %v", got)
	}
	if got := a.classifyInbound(&model.Inbound{Content: "#角色卡", Ambient: true}); got == cmdArcade {
		t.Fatalf("ambient role-card classified as arcade: %v", got)
	}

	cfg.Mode = "observe"
	if got := a.classifyInbound(&model.Inbound{Content: "#角色卡"}); got == cmdArcade {
		t.Fatalf("observe mode classified role-card as arcade: %v", got)
	}
	cfg.Mode = "agent"
	cfg.Commands.Enabled = false
	for _, content := range []string{"#角色卡", "#捏人"} {
		if got := a.classifyInbound(&model.Inbound{Content: content}); got != cmdNone {
			t.Fatalf("disabled commands classified %q as %v", content, got)
		}
	}
}

func TestArcadeGroupTarget(t *testing.T) {
	in := &model.Inbound{Kind: model.KindGroup, AuthorID: "alice", Mentions: []model.Mention{{IsYou: true, ID: "bot"}, {ID: "bob"}}}
	if got := arcadeGroupTarget(in); got.Member != "bob" || got.Invalid {
		t.Fatal(got)
	}
	for _, bad := range []model.Mention{{ID: "c"}, {IsAll: true}, {ID: "alice"}, {}} {
		in.Mentions = append(in.Mentions[:2], bad)
		if !arcadeGroupTarget(in).Invalid {
			t.Fatal(bad)
		}
	}
	in.Kind = model.KindC2C
	if arcadeGroupTarget(in).Member != "" {
		t.Fatal("private")
	}
}
