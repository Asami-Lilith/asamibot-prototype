package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"lilith-bot/internal/arcade"
	"lilith-bot/internal/config"
	"lilith-bot/internal/model"
	"lilith-bot/internal/qq"
)

type privateEvent struct {
	ID      string
	Content string
	User    string
}

func (h *rtHarness) sendPrivate(ev privateEvent) error {
	if ev.User == "" {
		ev.User = "u-private"
	}
	if ev.ID == "" {
		ev.ID = "p-" + ev.User
	}
	data := map[string]any{
		"id": ev.ID, "content": ev.Content,
		"author":    map[string]any{"user_openid": ev.User, "username": "Private"},
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	}
	raw, _ := json.Marshal(data)
	return h.manager.HandleGateway(context.Background(), "b", qq.Event{
		Type: "C2C_MESSAGE_CREATE", ID: "evt-" + ev.ID, Data: raw,
	})
}

func arcadeFixtureLayout(t *testing.T, h *rtHarness, command string) (string, string) {
	t.Helper()
	res, err := arcade.Handle(context.Background(), h.store, nil, "fixture-bot", "fixture-chat", "fixture-user", "fixture-key", command, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return arcadeLayout(res.Text)
}

func TestArcadeAliasNormalizationAndDirectWhitelist(t *testing.T) {
	cfg := &config.Loaded{Config: config.Defaults()}
	a := &actor{m: &Manager{cfg: cfg}}
	accepted := []string{
		"<@!self-openid> /雾港",
		"<@!self-openid> #雾港",
		"／雾港", "＃雾港", "／　雾港　", "＃   游乐场",
		"雾港", "雾港 启程", "玩游戏", "游戏菜单", "身份卡",
		"跑团", "团况", "跑团 开团 灯师", "跑团 状态",
		"#跑团 出发", "／  团况", "＃   跑团   加入   潜客",
	}
	for _, content := range accepted {
		in := &model.Inbound{Content: content}
		if got := a.classifyInbound(in); got != cmdArcade {
			t.Fatalf("classify %q = %v, want cmdArcade", content, got)
		}
	}
	normal := []string{
		"雾港外传", "跑团吗", "我想玩游戏", "雾港 今晚吃什么",
		"游戏菜单推荐", "身份卡丢了", "/雾港外传", "#不存在的玩法",
		"@someone 雾港", "今天普通聊天",
	}
	for _, content := range normal {
		in := &model.Inbound{Content: content}
		if got := a.classifyInbound(in); got != cmdNone {
			t.Fatalf("ordinary chat %q classified as %v", content, got)
		}
	}
	if got := a.classifyInbound(&model.Inbound{Content: "继续"}); got != cmdContinue {
		t.Fatalf("plain continue = %v, want cmdContinue", got)
	}
	if got := a.classifyInbound(&model.Inbound{Content: "#跑团", Ambient: true}); got != cmdNone {
		t.Fatalf("ambient night command classified as %v", got)
	}
	cfg.Mode = "observe"
	if got := a.classifyInbound(&model.Inbound{Content: "雾港"}); got != cmdNone {
		t.Fatalf("observe mode classified whitelist alias as %v", got)
	}
	cfg.Mode = "agent"
	cfg.Commands.Enabled = false
	if got := a.classifyInbound(&model.Inbound{Content: "#跑团"}); got != cmdNone {
		t.Fatalf("disabled commands classified night command as %v", got)
	}
}

func TestArcadeMarkdownEnabledDisabledPrivateAndChatSafety(t *testing.T) {
	h := newRtHarness(t, "agent", nil)
	h.start(t)
	wantMD, wantPlain := arcadeFixtureLayout(t, h, "#游乐场")
	if !strings.HasPrefix(wantMD, "**游乐场**\n") || !strings.HasSuffix(wantMD, "**下一步：** #游戏帮助 模块名 看详细用法。") {
		t.Fatalf("menu layout is incomplete: %q", wantMD)
	}
	if !strings.HasPrefix(wantPlain, "【游乐场】\n") || !strings.HasSuffix(wantPlain, "下一步：#游戏帮助 模块名 看详细用法。") {
		t.Fatalf("plain menu layout is incomplete: %q", wantPlain)
	}
	if err := h.sendGroup(groupEvent{
		ID: "md-group", Content: "<@!self-openid> ／   游乐场",
		User: "SECRET-MD-USER", Group: "g-md",
	}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "enabled markdown menu", func() bool {
		return len(h.qqMessageRequests()) >= 1
	})
	req := h.qqMessageRequests()[0]
	if req["msg_type"].(float64) != 2 {
		t.Fatalf("enabled markdown msg_type: %+v", req)
	}
	mdBody, ok := req["markdown"].(map[string]any)
	if !ok || qqText(req) == "" || mdBody["content"] != qqText(req) {
		t.Fatalf("enabled markdown body: %+v", req)
	}
	if got := qqText(req); got != wantMD {
		t.Fatalf("enabled markdown truncated or changed: got %d runes, want %d", len([]rune(got)), len([]rune(wantMD)))
	}
	if _, ok := req["content"]; ok {
		t.Fatalf("markdown request unexpectedly has plain content: %+v", req)
	}
	for i, content := range []string{"<@!self-openid> /雾港", "<@!self-openid> #雾港"} {
		before := len(h.qqMessageRequests())
		if err := h.sendGroup(groupEvent{
			ID: "md-harbor-" + string(rune('a'+i)), Content: content,
			User: "SECRET-MD-USER", Group: "g-md",
		}); err != nil {
			t.Fatal(err)
		}
		waitFor(t, 3*time.Second, "at-prefixed harbor alias", func() bool {
			return len(h.qqMessageRequests()) > before
		})
		harborReq := h.qqMessageRequests()[before]
		if harborReq["msg_type"].(float64) != 2 || !strings.Contains(qqText(harborReq), "雾港") {
			t.Fatalf("harbor alias %q: %+v", content, harborReq)
		}
	}

	beforePrivate := len(h.qqMessageRequests())
	if err := h.sendPrivate(privateEvent{ID: "md-private", Content: "游戏菜单", User: "SECRET-PRIVATE"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "private menu reply", func() bool {
		return len(h.qqMessageRequests()) > beforePrivate
	})
	privateReq := h.qqMessageRequests()[beforePrivate]
	if privateReq["msg_type"].(float64) != 2 || qqText(privateReq) != wantMD {
		t.Fatalf("private markdown menu: %+v", privateReq)
	}

	disabled := false
	plain := newRtHarness(t, "agent", nil)
	plain.cfg.Markdown.Enabled = &disabled
	plain.start(t)
	if err := plain.sendGroup(groupEvent{
		ID: "plain-group", Content: "玩游戏", User: "SECRET-PLAIN", Group: "g-plain",
	}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "disabled markdown menu", func() bool {
		return len(plain.qqMessageRequests()) >= 1
	})
	plainReq := plain.qqMessageRequests()[0]
	if plainReq["msg_type"].(float64) != 0 {
		t.Fatalf("disabled markdown msg_type: %+v", plainReq)
	}
	content, _ := plainReq["content"].(string)
	if content != wantPlain {
		t.Fatalf("disabled plain truncated or changed: got %d runes, want %d", len([]rune(content)), len([]rune(wantPlain)))
	}
	if _, ok := plainReq["markdown"]; ok {
		t.Fatalf("plain request unexpectedly has markdown: %+v", plainReq)
	}

	if err := plain.sendGroup(groupEvent{
		ID: "plain-chat", Content: "我想玩游戏", User: "SECRET-PLAIN", Group: "g-plain",
	}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "ordinary chat falls through", func() bool {
		return len(plain.llmRequests()) == 1 && len(plain.qqMessageRequests()) >= 2
	})
	if n := len(h.llmRequests()); n != 0 {
		t.Fatalf("alias/menu called LLM %d times", n)
	}
}

func TestArcadeMarkdownRejectionFallsBackToPlainSamePassiveSeq(t *testing.T) {
	h := newRtHarness(t, "agent", nil)
	wantMD, wantPlain := arcadeFixtureLayout(t, h, "#游乐场")
	h.setQQHook(func(path string, body map[string]any) (int, string, bool) {
		if !strings.HasSuffix(path, "/messages") {
			return 0, "", false
		}
		h.addQQPath(path, body)
		if mt, _ := body["msg_type"].(float64); mt == 2 {
			return http.StatusBadRequest, `{"err_code":40034011,"message":"invalid markdown"}`, true
		}
		return http.StatusOK, `{"id":"qq-msg"}`, true
	})
	h.start(t)
	ev := groupEvent{
		ID: "md-fallback", Content: "#游乐场", User: "SECRET-FALLBACK-USER", Group: "g-fallback",
	}
	if err := h.sendGroup(ev); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "markdown fallback reply", func() bool {
		return len(h.qqMessageRequests()) >= 2
	})
	reqs := h.qqMessageRequests()
	if len(reqs) != 2 {
		t.Fatalf("markdown fallback request count: %+v", reqs)
	}
	if reqs[0]["msg_type"].(float64) != 2 || reqs[1]["msg_type"].(float64) != 0 {
		t.Fatalf("markdown fallback types: %+v", reqs)
	}
	if reqs[0]["msg_id"] != reqs[1]["msg_id"] || reqs[0]["msg_seq"].(float64) != 1 || reqs[1]["msg_seq"].(float64) != 1 {
		t.Fatalf("markdown fallback changed passive route: %+v %+v", reqs[0], reqs[1])
	}
	md, plain := qqText(reqs[0]), qqText(reqs[1])
	if md != wantMD || plain != wantPlain || md == plain {
		t.Fatalf("markdown fallback truncated or changed: md=%d/%d plain=%d/%d",
			len([]rune(md)), len([]rune(wantMD)), len([]rune(plain)), len([]rune(wantPlain)))
	}
	if err := h.sendGroup(ev); err != nil {
		t.Fatal(err)
	}
	time.Sleep(120 * time.Millisecond)
	if len(h.qqMessageRequests()) != 2 || len(h.llmRequests()) != 0 {
		t.Fatalf("markdown fallback duplicated: qq=%d llm=%d", len(h.qqMessageRequests()), len(h.llmRequests()))
	}
}

func TestArcadeHandledLogIsPrivacySafe(t *testing.T) {
	h := newRtHarness(t, "agent", nil)
	var logs bytes.Buffer
	h.manager.log = slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))
	h.start(t)
	if err := h.sendGroup(groupEvent{
		ID: "log-menu", Content: "＃游乐场", User: "SECRET-LOG-USER", Group: "SECRET-LOG-GROUP",
	}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, "logged text reply", func() bool {
		return len(h.qqMessageRequests()) >= 1
	})
	if err := h.sendGroup(groupEvent{
		ID: "log-image", Content: "#像素岛 潮声测试",
		User: "SECRET-LOG-USER", Group: "SECRET-LOG-GROUP",
	}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "logged image reply", func() bool {
		return len(h.qqMessageRequests()) >= 3
	})

	seenFalse, seenTrue := false, false
	allowed := map[string]bool{"time": true, "level": true, "msg": true, "bot": true, "kind": true, "image": true}
	for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		var entry map[string]any
		if json.Unmarshal([]byte(line), &entry) != nil || entry["msg"] != "runtime.arcade.handled" {
			continue
		}
		for key := range entry {
			if !allowed[key] {
				t.Fatalf("unexpected handled log field %q: %s", key, line)
			}
		}
		if entry["bot"] != "b" || entry["kind"] != "group" {
			t.Fatalf("handled log routing fields: %s", line)
		}
		switch entry["image"] {
		case false:
			seenFalse = true
		case true:
			seenTrue = true
		default:
			t.Fatalf("handled log image field: %s", line)
		}
	}
	if !seenFalse || !seenTrue {
		t.Fatalf("handled log image coverage false=%v true=%v logs=%s", seenFalse, seenTrue, logs.String())
	}
	if strings.Contains(logs.String(), "SECRET-LOG") || strings.Contains(logs.String(), "游乐场") ||
		strings.Contains(logs.String(), "像素岛") || strings.Contains(logs.String(), "log-menu") ||
		strings.Contains(logs.String(), "log-image") {
		t.Fatalf("handled log leaked content or ids: %s", logs.String())
	}
}
