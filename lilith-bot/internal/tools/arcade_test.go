package tools

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"lilith-bot/internal/config"
	"lilith-bot/internal/model"
	"lilith-bot/internal/outbound"
	"lilith-bot/internal/qq"
	"lilith-bot/internal/store"
)

func arcadeTestJSON(t *testing.T, value any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func arcadeStateKey(id, bot, chat string) string {
	return "arcade:v1:" + strconv.Itoa(len(id)) + ":" + id +
		":" + strconv.Itoa(len(bot)) + ":" + bot + ":" + chat
}

func arcadeTestConv() model.Conversation {
	return model.Conversation{BotID: "b", Kind: model.KindGroup, ID: "g1"}
}

func arcadeTestEnv(cfg config.Config, st *store.Store) *Env {
	conv := arcadeTestConv()
	trig := &model.Inbound{
		BotID: "b", Kind: model.KindGroup, ChatID: "g1", AuthorID: "u1",
		MessageID: "m1", DedupKey: "dedup-1", Content: "#游乐场",
	}
	return &Env{
		BotID: "b", Conv: conv, Trigger: trig, TurnKey: "turn-1", TriggerKey: trig.DedupKey,
		MsgID: trig.MessageID, Store: st, Services: &Services{Config: cfg},
	}
}

func TestArcadeToolRegistrationGatesAndStrictArgs(t *testing.T) {
	root := t.TempDir()
	cfg := config.Defaults()
	cfg.Tools.HotReloadMs = 1
	svc := &Services{Config: cfg, BotRoots: map[string]string{"b": root}, BotToolPatterns: map[string][]string{}}
	reg := NewRegistry(svc, slog.New(slog.NewTextHandler(io.Discard, nil)))
	specs := reg.Specs("b")
	if !hasSpec(specs, "qq_arcade") || !hasSpec(specs, "qq_arcade_image") {
		t.Fatalf("arcade tools missing from defaults: %d", len(specs))
	}

	path := filepath.Join(root, "tools.json")
	if err := os.WriteFile(path, []byte(`{"disabled":["qq_arcade","qq_arcade_image"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if hasSpec(reg.Specs("b"), "qq_arcade") || hasSpec(reg.Specs("b"), "qq_arcade_image") {
		t.Fatal("tools.json did not disable arcade tools")
	}
	env := arcadeTestEnv(cfg, nil)
	if _, err := reg.Execute(context.Background(), "b", env, "qq_arcade", arcadeTestJSON(t, map[string]any{"query": "#游乐场"})); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("disabled arcade tool executed: %v", err)
	}
	_ = os.Remove(path)
	time.Sleep(5 * time.Millisecond)

	svc.Config.Commands.Enabled = false
	if hasSpec(reg.Specs("b"), "qq_arcade") || hasSpec(reg.Specs("b"), "qq_arcade_image") {
		t.Fatal("command-disabled config still offered arcade tools")
	}
	if _, err := reg.Execute(context.Background(), "b", env, "qq_arcade", arcadeTestJSON(t, map[string]any{"query": "#游乐场"})); err == nil {
		t.Fatal("command-disabled config executed arcade tool")
	}
	svc.Config.Commands.Enabled = true

	svc.Config.Mode = "observe"
	if hasSpec(reg.Specs("b"), "qq_arcade") || hasSpec(reg.Specs("b"), "qq_arcade_image") {
		t.Fatal("observe mode still offered arcade tools")
	}
	if _, err := reg.Execute(context.Background(), "b", env, "qq_arcade", arcadeTestJSON(t, map[string]any{"query": "#游乐场"})); err == nil {
		t.Fatal("observe mode executed arcade tool")
	}
	svc.Config.Mode = "agent"

	ambient := arcadeTestEnv(svc.Config, nil)
	ambient.Trigger.Ambient = true
	if _, err := reg.Execute(context.Background(), "b", ambient, "qq_arcade", arcadeTestJSON(t, map[string]any{"query": "#游乐场"})); err == nil || !strings.Contains(err.Error(), "插话") {
		t.Fatalf("ambient arcade tool executed: %v", err)
	}

	badQueries := []string{"", "游乐场", "/游乐场", "#星图\n夜雨", "#星图 很长\n短语"}
	for _, query := range badQueries {
		if _, err := toolArcade(context.Background(), env, arcadeTestJSON(t, map[string]any{"query": query})); err == nil {
			t.Fatalf("invalid query accepted: %q", query)
		}
	}

	extraCases := []map[string]any{
		{"query": "#星图", "target": "g2"},
		{"query": "#街景", "path": "/etc/passwd"},
		{"query": "#游乐场", "chat": "g2"},
		{"query": "#游乐场", "bot": "other"},
		{"query": "#游乐场", "user": "u2"},
		{"query": "#街景", "conv": "b|group|g1"},
		{"query": "#游乐场", "state": map[string]any{"v": 1}},
	}
	for _, args := range extraCases {
		name := "qq_arcade"
		if args["query"] == "#星图" || args["query"] == "#街景" {
			name = "qq_arcade_image"
		}
		if _, err := reg.Execute(context.Background(), "b", env, name, arcadeTestJSON(t, args)); err == nil || !strings.Contains(err.Error(), "不支持的字段") {
			t.Fatalf("%s accepted extra args %v: %v", name, args, err)
		}
	}

	imageBad := []string{
		"#游乐场", "#星图 #鱼缸", "#街景 多余", "#鱼缸 多余", "#造街 书店", "#末班车 状态",
	}
	imageEnv := arcadeTestEnv(svc.Config, nil)
	for _, query := range imageBad {
		if _, err := toolArcadeImage(context.Background(), imageEnv, arcadeTestJSON(t, map[string]any{"query": query})); err == nil {
			t.Fatalf("image tool accepted non-image query %q", query)
		}
	}

	imageGood := []string{
		"#街景", "#鱼缸", "#星图", "#星图 随机", "#像素岛 随机", "#像素岛 @ABCDEFGH",
		"#星图 夜雨", "#像素岛 金昏", "#像素岛 雪夜", "#星图 配方1",
	}
	for _, query := range imageGood {
		if got, err := validArcadeImageQuery(query); err != nil || got != query {
			t.Fatalf("valid image query %q rejected: %q %v", query, got, err)
		}
	}
}

func TestArcadeReadOnlyNoWritesRejectMutationsAndNilRehearsal(t *testing.T) {
	root := t.TempDir()
	cfg := config.Defaults()
	ctx := context.Background()
	st, err := store.Open(filepath.Join(root, "state.db"), "b", store.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	chat := arcadeTestConv().Key()
	bots := "b"
	moduleIDs := []string{"dive", "vault", "reef", "sky", "party", "lantern", "gazette", "meet", "pantry", "roam", "street", "stage", "train"}
	snapshot := map[string]string{}
	for _, id := range moduleIDs {
		raw := []byte(`{"v":1}`)
		if id == "train" {
			raw = []byte(`{"v":1,"s":{"v":1,"p":{"n":3,"f":1,"c":1,"b":7,"tk":5},"x":{"s":123,"p":2,"f":4,"c":3,"b":1,"l":1,"t":[1],"g":0,"o":1,"u":[],"a":1}}}`)
		}
		key := arcadeStateKey(id, bots, chat)
		if err := st.SetKV(ctx, key, raw); err != nil {
			t.Fatal(err)
		}
		snapshot[key] = string(raw)
	}

	env := arcadeTestEnv(cfg, st)
	reads := []string{
		"#游乐场", "#游戏帮助 末班车", "#街报", "#末班车 状态", "#末班车 票夹",
		"#末班车 图鉴", "#末班车 帮助", "#末班车 试跑 123", "#冰箱 番茄 鸡蛋", "#冰箱 1",
		"#星图 夏夜", "#星图 夜雨", "#像素岛 随机", "#鱼缸", "#鱼谱",
		"#深潜 状态", "#擂台 状态", "#灯阵", "#凑局 统计", "#猫旅 查看",
		"#旅册", "#造街 状态", "#片单",
	}
	for _, query := range reads {
		res, err := toolArcade(ctx, env, arcadeTestJSON(t, map[string]any{"query": query}))
		if err != nil {
			t.Fatalf("read-only query %q: %v", query, err)
		}
		if !strings.Contains(res.Text, arcadeReadOnlyNote) {
			t.Fatalf("read-only query %q missing no-action note: %s", query, res.Text)
		}
		if query == "#末班车 试跑 123" {
			if !strings.Contains(res.Text, "试跑") || !strings.Contains(res.Text, "不改动实局") {
				t.Fatalf("trial result not clearly labeled: %s", res.Text)
			}
		}
	}

	writes := []string{
		"#末班车 发车", "#钓鱼 浅滩", "#破译 0123", "#灯阵 11", "#造街 书店",
		"#擂台 发起", "#碰运气 开始", "#凑局 发起 桌游", "#猫旅 出发", "#剧场 开拍", "#深潜 开始",
	}
	for _, query := range writes {
		res, err := toolArcade(ctx, env, arcadeTestJSON(t, map[string]any{"query": query}))
		if err != nil {
			t.Fatalf("write rejection %q returned engine error: %v", query, err)
		}
		if !strings.Contains(res.Text, "写操作不会执行") {
			t.Fatalf("write query %q was not rejected: %s", query, res.Text)
		}
	}

	for key, want := range snapshot {
		var got string
		ok, err := st.GetKV(ctx, key, &got)
		if err != nil || !ok || got != want {
			t.Fatalf("read-only or trial changed state %s: ok=%v got=%q want=%q err=%v", key, ok, got, want, err)
		}
	}

	disabledCfg := cfg
	disabledCfg.Commands.ArcadeDisabled = []string{"train"}
	disabledEnv := arcadeTestEnv(disabledCfg, st)
	res, err := toolArcade(ctx, disabledEnv, arcadeTestJSON(t, map[string]any{"query": "#末班车 状态"}))
	if err != nil || !strings.Contains(res.Text, "暂未开放") {
		t.Fatalf("ArcadeDisabled not applied: %s %v", res.Text, err)
	}
	res, err = toolArcade(ctx, disabledEnv, arcadeTestJSON(t, map[string]any{"query": "#末班车 试跑 123"}))
	if err != nil || !strings.Contains(res.Text, "暂未开放") {
		t.Fatalf("ArcadeDisabled not applied to trial: %s %v", res.Text, err)
	}

	nilEnv := arcadeTestEnv(cfg, nil)
	for _, query := range []string{"#游乐场", "#末班车 状态", "#末班车 试跑 123", "#冰箱 番茄 鸡蛋", "#街景"} {
		res, err = toolArcade(ctx, nilEnv, arcadeTestJSON(t, map[string]any{"query": query}))
		if err != nil {
			t.Fatalf("nil-store rehearsal %q: %v", query, err)
		}
		if !strings.Contains(res.Text, "排练室") {
			t.Fatalf("nil-store rehearsal %q missing rehearsal label: %s", query, res.Text)
		}
	}
}

func arcadeWorldCode(text string) string {
	for i := 0; i < len(text); i++ {
		if text[i] != '@' {
			continue
		}
		j := i + 1
		for j < len(text) {
			c := text[j]
			if (c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') {
				j++
				continue
			}
			break
		}
		if j > i+1 {
			return text[i:j]
		}
	}
	return ""
}

type arcadeQQRequest struct {
	Path string
	Body map[string]any
}

type arcadeQQCapture struct {
	mu         sync.Mutex
	reqs       []arcadeQQRequest
	failUpload bool
	srv        *httptest.Server
}

func newArcadeQQCapture(t *testing.T) *arcadeQQCapture {
	t.Helper()
	c := &arcadeQQCapture{}
	c.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "getAppAccessToken") || r.URL.Path == "/token" {
			_, _ = w.Write([]byte(`{"access_token":"t","expires_in":7200}`))
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		c.mu.Lock()
		c.reqs = append(c.reqs, arcadeQQRequest{Path: r.URL.Path, Body: body})
		fail := c.failUpload
		c.mu.Unlock()
		if fail && strings.HasSuffix(r.URL.Path, "/files") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"err_code":10000,"message":"upload rejected"}`))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/files") {
			_, _ = w.Write([]byte(`{"file_info":"FILEINFO","id":"upload"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"out","message_id":"out"}`))
	}))
	t.Cleanup(c.srv.Close)
	return c
}

func (c *arcadeQQCapture) snapshot() []arcadeQQRequest {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]arcadeQQRequest, len(c.reqs))
	copy(out, c.reqs)
	return out
}

func (c *arcadeQQCapture) setFailUpload(fail bool) {
	c.mu.Lock()
	c.failUpload = fail
	c.mu.Unlock()
}

func TestArcadeImageToolRealPNGQQIdempotencyAndFailure(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	cap := newArcadeQQCapture(t)
	cfg := config.Defaults()
	cfg.Gateway.APIBase = cap.srv.URL
	cfg.Gateway.TokenURL = cap.srv.URL + "/token"
	cfg.Gateway.UserAgent = "arcade-tools-test"
	cfg.Gateway.SendTimeoutMs = 3000
	cfg.Gateway.TokenTimeoutMs = 3000
	lg := slog.New(slog.NewTextHandler(io.Discard, nil))
	st, err := store.Open(filepath.Join(root, "state.db"), "b", store.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := &Services{Config: cfg, BotRoots: map[string]string{"b": root}, BotToolPatterns: map[string][]string{}}
	reg := NewRegistry(svc, lg)
	sender := outbound.New(qq.NewAPI(cfg.Gateway, "app", "secret", lg), st, cfg.Outbound, cfg.Markdown, lg)
	sender.SetRetries(1)
	conv := arcadeTestConv()
	stateKeys := []string{
		arcadeStateKey("sky", "b", conv.Key()),
		arcadeStateKey("street", "b", conv.Key()),
		arcadeStateKey("reef", "b", conv.Key()),
	}
	for _, key := range stateKeys {
		if err := st.SetKV(ctx, key, []byte(`{"v":1}`)); err != nil {
			t.Fatal(err)
		}
	}
	seed := func(msgID, dedup, turn string, nilStore bool) *Env {
		t.Helper()
		if err := st.PassiveSeen(ctx, msgID, conv.Key(), time.Now().Add(time.Hour), 5); err != nil {
			t.Fatal(err)
		}
		trig := &model.Inbound{
			BotID: "b", Kind: model.KindGroup, ChatID: conv.ID, AuthorID: "u1",
			MessageID: msgID, DedupKey: dedup, Content: "#像素岛 随机",
		}
		envStore := st
		if nilStore {
			envStore = nil
		}
		return &Env{
			BotID: "b", Conv: conv, Trigger: trig, TurnKey: turn, TriggerKey: dedup,
			MsgID: msgID, Sender: sender, Store: envStore,
		}
	}
	run := func(env *Env, name string, args map[string]any) (Result, error) {
		return reg.Execute(ctx, "b", env, name, arcadeTestJSON(t, args))
	}

	env1 := seed("m1", "dedup-1", "turn-1", false)
	res1, err := run(env1, "qq_arcade_image", map[string]any{"query": "#像素岛 随机", "final": false})
	if err != nil {
		t.Fatalf("random image send: %v", err)
	}
	if !res1.Sent || res1.EndTurn {
		t.Fatalf("random image result: %+v", res1)
	}
	if !strings.Contains(res1.Text, arcadeImageSentNote) {
		t.Fatalf("image result missing non-operation note: %s", res1.Text)
	}
	share := arcadeWorldCode(res1.Text)
	if share == "" {
		t.Fatalf("image result did not expose share code to model: %s", res1.Text)
	}
	reqs := cap.snapshot()
	if len(reqs) != 2 {
		t.Fatalf("expected upload+message, got %d: %+v", len(reqs), reqs)
	}
	if reqs[0].Path != "/v2/groups/g1/files" || reqs[1].Path != "/v2/groups/g1/messages" {
		t.Fatalf("unexpected fixed-target paths: %q %q", reqs[0].Path, reqs[1].Path)
	}
	if reqs[0].Body["file_type"] != float64(1) || reqs[0].Body["file_name"] != "arcade.png" || reqs[0].Body["srv_send_msg"] != false {
		t.Fatalf("upload metadata: %+v", reqs[0].Body)
	}
	encoded, _ := reqs[0].Body["file_data"].(string)
	imageData, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || !bytes.HasPrefix(imageData, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("uploaded image is not PNG: %v bytes=%d", err, len(imageData))
	}
	imgCfg, err := png.DecodeConfig(bytes.NewReader(imageData))
	if err != nil || imgCfg.Width <= 0 || imgCfg.Height <= 0 {
		t.Fatalf("uploaded PNG invalid: %+v %v", imgCfg, err)
	}
	if reqs[1].Body["msg_type"] != float64(7) || reqs[1].Body["msg_id"] != "m1" {
		t.Fatalf("message body: %+v", reqs[1].Body)
	}
	media, _ := reqs[1].Body["media"].(map[string]any)
	if media["file_info"] != "FILEINFO" {
		t.Fatalf("message media: %+v", reqs[1].Body)
	}

	// Same TriggerKey must reproduce the same random PNG, so Sender's idempotency
	// turns the retry into a duplicate without another QQ request.
	resDup, err := run(env1, "qq_arcade_image", map[string]any{"query": "#像素岛 随机", "final": true})
	if err != nil || !resDup.Sent || !resDup.EndTurn {
		t.Fatalf("idempotent final retry: %+v %v", resDup, err)
	}
	if got := len(cap.snapshot()); got != len(reqs) {
		t.Fatalf("same random retry sent another request: %d -> %d", len(reqs), got)
	}

	envCode := seed("m2", "dedup-2", "turn-2", false)
	resCode, err := run(envCode, "qq_arcade_image", map[string]any{"query": "#像素岛 " + share, "final": false})
	if err != nil || !resCode.Sent {
		t.Fatalf("world code image: %+v %v", resCode, err)
	}
	beforeVariant := len(cap.snapshot())
	envVariant := seed("m3", "dedup-3", "turn-3", false)
	resVariant, err := run(envVariant, "qq_arcade_image", map[string]any{"query": "#像素岛 配方1", "final": false})
	if err != nil || !resVariant.Sent {
		t.Fatalf("recipe image: %+v %v", resVariant, err)
	}
	if got := len(cap.snapshot()); got != beforeVariant+2 {
		t.Fatalf("recipe image did not send upload+message: %d -> %d", beforeVariant, got)
	}

	beforeExtra := len(cap.snapshot())
	envExtra := seed("m-extra", "dedup-extra", "turn-extra", false)
	if _, err := run(envExtra, "qq_arcade_image", map[string]any{
		"query": "#街景", "target": "g2", "path": "/etc/passwd", "final": false,
	}); err == nil {
		t.Fatal("image tool accepted target/path override")
	}
	if got := len(cap.snapshot()); got != beforeExtra {
		t.Fatalf("rejected target/path still sent QQ requests: %d -> %d", beforeExtra, got)
	}

	svc.Config.Commands.ArcadeDisabled = []string{"sky"}
	beforeDisabled := len(cap.snapshot())
	envDisabled := seed("m-disabled", "dedup-disabled", "turn-disabled", false)
	if _, err := run(envDisabled, "qq_arcade_image", map[string]any{"query": "#星图 随机", "final": false}); err == nil {
		t.Fatal("ArcadeDisabled image query succeeded")
	}
	if got := len(cap.snapshot()); got != beforeDisabled {
		t.Fatalf("disabled image query sent QQ requests: %d -> %d", beforeDisabled, got)
	}
	svc.Config.Commands.ArcadeDisabled = nil

	cap.setFailUpload(true)
	beforeFail := len(cap.snapshot())
	envFail := seed("m4", "dedup-4", "turn-4", false)
	if _, err := run(envFail, "qq_arcade_image", map[string]any{"query": "#街景", "final": false}); err == nil {
		t.Fatal("QQ upload failure was swallowed")
	}
	cap.setFailUpload(false)
	failReqs := cap.snapshot()[beforeFail:]
	if len(failReqs) == 0 {
		t.Fatal("failure case never attempted upload")
	}
	for _, req := range failReqs {
		if !strings.HasSuffix(req.Path, "/files") {
			t.Fatalf("upload failure triggered fallback request: %+v", req)
		}
	}

	beforeNoPassive := len(cap.snapshot())
	noPassive := &model.Inbound{
		BotID: "b", Kind: model.KindGroup, ChatID: conv.ID, AuthorID: "u1",
		MessageID: "not-seen", DedupKey: "dedup-no-passive", Content: "#鱼缸",
	}
	envNoPassive := &Env{
		BotID: "b", Conv: conv, Trigger: noPassive, TurnKey: "turn-no-passive",
		TriggerKey: noPassive.DedupKey, MsgID: noPassive.MessageID, Sender: sender, Store: st,
	}
	if _, err := run(envNoPassive, "qq_arcade_image", map[string]any{"query": "#鱼缸"}); err == nil {
		t.Fatal("exhausted passive quota succeeded")
	}
	if got := len(cap.snapshot()); got != beforeNoPassive {
		t.Fatalf("passive failure fell back to active send: %d -> %d", beforeNoPassive, got)
	}

	envNil := seed("m5", "dedup-5", "turn-5", true)
	resNil, err := run(envNil, "qq_arcade_image", map[string]any{"query": "#街景", "final": false})
	if err != nil || !resNil.Sent || !strings.Contains(resNil.Text, "排练室") {
		t.Fatalf("nil-store image rehearsal: %+v %v", resNil, err)
	}

	for _, req := range cap.snapshot() {
		if !strings.HasPrefix(req.Path, "/v2/groups/g1/") {
			t.Fatalf("QQ request escaped current conversation: %s", req.Path)
		}
		if strings.HasSuffix(req.Path, "/messages") {
			if req.Body["msg_id"] == nil || req.Body["msg_type"] != float64(7) {
				t.Fatalf("non-passive or non-image fallback message: %+v", req.Body)
			}
		}
	}
	for _, key := range stateKeys {
		var got string
		ok, err := st.GetKV(ctx, key, &got)
		if err != nil || !ok || got != `{"v":1}` {
			t.Fatalf("image-only tool changed state %s: ok=%v got=%q err=%v", key, ok, got, err)
		}
	}
}
