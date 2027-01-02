package arcade

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/color"
	"strings"
	"testing"
	"time"

	"lilith-bot/internal/store"
)

var dollLinkNow = time.Date(2027, 1, 3, 10, 0, 0, 0, time.UTC)

func dollLinkOpen(t *testing.T) *store.Store {
	t.Helper()
	db, err := store.Open(t.TempDir()+"/doll-link.db", "doll-test-bot", store.OpenOptions{})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func dollLinkHandleAt(t *testing.T, db *store.Store, disabled []string, bot, chat, user, key, text string, now time.Time) Result {
	t.Helper()
	res, err := Handle(context.Background(), db, disabled, bot, chat, user, key, text, now)
	if err != nil {
		t.Fatalf("Handle(%q): %v", text, err)
	}
	if strings.TrimSpace(res.Text) == "" {
		t.Fatalf("Handle(%q) returned empty text", text)
	}
	return res
}

func dollLinkHandle(t *testing.T, db *store.Store, disabled []string, bot, chat, user, key, text string) Result {
	return dollLinkHandleAt(t, db, disabled, bot, chat, user, key, text, dollLinkNow)
}

func dollLinkEnv(t *testing.T, db *store.Store, modID, bot, chat string) json.RawMessage {
	t.Helper()
	env, err := arcadeLoadEnvelope(context.Background(), db, arcadeStateKey(modID, bot, chat))
	if err != nil {
		t.Fatalf("load %s envelope: %v", modID, err)
	}
	return append(json.RawMessage(nil), env.State...)
}

func dollLinkNight(t *testing.T, db *store.Store, bot, chat string) *nightState {
	t.Helper()
	st := nightLoad(dollLinkEnv(t, db, "night", bot, chat))
	if st == nil {
		t.Fatalf("missing night state for %s/%s", bot, chat)
	}
	return st
}

func dollLinkSpecA() dollSpec {
	return dollSpec{Gender: 0, Race: 1, Build: 1, Skin: 2, Hair: 2, Color: 3, Eye: 4,
		Face: 1, Outfit: 2, Dye: 1, Jewel: 2, Pose: 1, Prop: 1, Scene: 0}
}

func dollLinkSpecB() dollSpec {
	return dollSpec{Gender: 1, Race: 2, Build: 2, Skin: 3, Hair: 4, Color: 0, Eye: 0,
		Face: 3, Outfit: 3, Dye: 0, Jewel: 1, Pose: 2, Prop: 4, Scene: 3}
}

func dollLinkSpecC() dollSpec {
	return dollSpec{Gender: 2, Race: 4, Build: 0, Skin: 4, Hair: 7, Color: 8, Eye: 7,
		Face: 4, Outfit: 6, Dye: 7, Jewel: 4, Pose: 4, Prop: 3, Scene: 4}
}

func dollLinkWear(t *testing.T, db *store.Store, bot, chat, user string, d dollSpec) string {
	t.Helper()
	code := dollEncode(d)
	res := dollLinkHandle(t, db, nil, bot, chat, user, "", "#捏人 导入 "+code)
	if strings.Contains(res.Text, "无效") {
		t.Fatalf("import rejected %s: %q", code, res.Text)
	}
	res = dollLinkHandle(t, db, nil, bot, chat, user, "", "#捏人 使用")
	if strings.Contains(res.Text, "无效") {
		t.Fatalf("use failed: %q", res.Text)
	}
	raw := dollLinkEnv(t, db, "doll", bot, chat)
	got, ok := dollCurrent(raw, user)
	if !ok || dollEncode(got) != code {
		t.Fatalf("worn code = %q ok=%v, want %q", dollEncode(got), ok, code)
	}
	return code
}

func TestDollLinkRegistryHelpAndDisabled(t *testing.T) {
	db := dollLinkOpen(t)
	help := dollLinkHandle(t, db, nil, "b", "c", "u", "", "#游戏帮助")
	for _, want := range []string{"#捏人 / #角色卡", "像素角色换装"} {
		if !strings.Contains(help.Text, want) {
			t.Fatalf("help missing %q: %q", want, help.Text)
		}
	}
	detail := dollLinkHandle(t, db, nil, "b", "c", "u", "", "#游戏帮助 doll")
	for _, want := range []string{"【潮汐衣橱】", "#捏人", "#角色卡", "外观码"} {
		if !strings.Contains(detail.Text, want) {
			t.Fatalf("doll help missing %q: %q", want, detail.Text)
		}
	}
	for _, text := range []string{"#捏人", "#捏人 选项", "#角色卡"} {
		res := dollLinkHandle(t, db, []string{"doll"}, "b", "c", "u", "", text)
		if !strings.Contains(res.Text, "暂未开放") || len(res.PNG) != 0 {
			t.Fatalf("disabled %q = %q png=%d", text, res.Text, len(res.PNG))
		}
	}
}

func TestDollLinkHarborIdentityCardIsolation(t *testing.T) {
	db := dollLinkOpen(t)
	const bot, chat, user = "bot-h", "chat-h", "harbor-user"
	dollLinkHandle(t, db, nil, bot, chat, user, "join-h", "#雾港 入港 灯师")
	base := dollLinkHandle(t, db, nil, bot, chat, user, "", "#身份卡")
	if len(base.PNG) == 0 {
		t.Fatal("default identity card missing PNG")
	}
	harborBefore := dollLinkEnv(t, db, "harbor", bot, chat)
	dollLinkWear(t, db, bot, chat, user, dollLinkSpecA())
	if !bytes.Equal(harborBefore, dollLinkEnv(t, db, "harbor", bot, chat)) {
		t.Fatal("doll configuration changed harbor state")
	}
	dollBefore := dollLinkEnv(t, db, "doll", bot, chat)
	card := dollLinkHandle(t, db, nil, bot, chat, user, "", "#身份卡")
	if len(card.PNG) == 0 || bytes.Equal(card.PNG, base.PNG) {
		t.Fatal("worn doll did not replace passport portrait")
	}
	if !bytes.Equal(harborBefore, dollLinkEnv(t, db, "harbor", bot, chat)) {
		t.Fatal("identity card changed harbor state")
	}
	if !bytes.Equal(dollBefore, dollLinkEnv(t, db, "doll", bot, chat)) {
		t.Fatal("identity card changed doll state")
	}
	aliasCard := dollLinkHandle(t, db, nil, bot, chat, user, "", "#雾港 身份卡")
	if !bytes.Equal(aliasCard.PNG, card.PNG) {
		t.Fatal("#雾港 身份卡 differs from #身份卡 with same worn doll")
	}
	replay1 := dollLinkHandle(t, db, nil, bot, chat, user, "id-replay", "#身份卡")
	replay2 := dollLinkHandleAt(t, db, nil, bot, chat, user, "id-replay", "#身份卡", dollLinkNow.Add(48*time.Hour))
	if replay1.Text != replay2.Text || !bytes.Equal(replay1.PNG, replay2.PNG) {
		t.Fatal("identity card replay changed across days")
	}
	off := dollLinkHandle(t, db, []string{"doll"}, bot, chat, user, "", "#身份卡")
	offAlias := dollLinkHandle(t, db, []string{"doll"}, bot, chat, user, "", "#雾港 身份卡")
	if !bytes.Equal(off.PNG, base.PNG) || !bytes.Equal(offAlias.PNG, base.PNG) {
		t.Fatal("disabled doll did not restore default portrait")
	}

	const otherUser = "harbor-user-2"
	dollLinkHandle(t, db, nil, bot, chat, otherUser, "join-h2", "#雾港 入港 信使")
	otherBase := dollLinkHandle(t, db, nil, bot, chat, otherUser, "", "#身份卡")
	dollLinkWear(t, db, bot, chat, otherUser, dollLinkSpecB())
	otherDoll := dollLinkHandle(t, db, nil, bot, chat, otherUser, "", "#身份卡")
	if bytes.Equal(otherBase.PNG, otherDoll.PNG) {
		t.Fatal("second user's worn doll was not used")
	}
	if still := dollLinkHandle(t, db, nil, bot, chat, user, "", "#身份卡"); !bytes.Equal(still.PNG, card.PNG) {
		t.Fatal("second user's doll leaked into first user's card")
	}
	const otherChat = "chat-h-other"
	dollLinkHandle(t, db, nil, bot, otherChat, user, "join-other", "#雾港 入港 灯师")
	crossBefore := dollLinkHandle(t, db, nil, bot, otherChat, user, "", "#身份卡")
	dollLinkWear(t, db, bot, otherChat, user, dollLinkSpecC())
	crossAfter := dollLinkHandle(t, db, nil, bot, otherChat, user, "", "#身份卡")
	if bytes.Equal(crossBefore.PNG, crossAfter.PNG) {
		t.Fatal("other group's own worn doll was not applied")
	}
	if orig := dollLinkHandle(t, db, nil, bot, chat, user, "", "#身份卡"); !bytes.Equal(orig.PNG, card.PNG) {
		t.Fatal("other group's doll leaked across groups")
	}
}

func TestDollLinkSnowSpriteBlit(t *testing.T) {
	d := dollLinkSpecA()
	const x, y, w, h = 7, 5, 60, 72
	got := newHarborCanvas(74, 82, color.RGBA{})
	if !harborDollBlit(got, dollEncode(d), x, y, w, h) {
		t.Fatal("cotton sprite blit failed")
	}
	want := newHarborCanvas(74, 82, color.RGBA{})
	sp := snowSprite(d, "")
	if sp == nil {
		t.Fatal("cottonSprite2x returned nil")
	}
	for dy := 0; dy < h; dy++ {
		sy := dy * sp.Bounds().Dy() / h
		for dx := 0; dx < w; dx++ {
			sx := dx * sp.Bounds().Dx() / w
			co := sp.RGBAAt(sx, sy)
			if co.A != 0 {
				want.set(x+dx, y+dy, co)
			}
		}
	}
	for i := range got.px {
		if got.px[i] != want.px[i] {
			t.Fatalf("blit mismatch at (%d,%d): got %v want %v", i%got.w, i/got.w, got.px[i], want.px[i])
		}
	}
}

func TestDollLinkNightCrewSnapshots(t *testing.T) {
	db := dollLinkOpen(t)
	const bot, chat = "bot-n", "chat-n"
	hostA := dollLinkWear(t, db, bot, chat, "host", dollLinkSpecA())
	dollLinkHandle(t, db, nil, bot, chat, "host", "open-n", "#跑团 开团 灯师")
	guestB := dollLinkWear(t, db, bot, chat, "guest", dollLinkSpecB())
	dollLinkHandle(t, db, nil, bot, chat, "guest", "join-n", "#跑团 加入 潜客")
	dollLinkWear(t, db, bot, chat, "host", dollLinkSpecC())

	st := dollLinkNight(t, db, bot, chat)
	if len(st.Members) != 2 || st.Members[0].Doll != hostA || st.Members[1].Doll != guestB {
		t.Fatalf("snapshots = %+v, want host=%s guest=%s", st.Members, hostA, guestB)
	}
	start := dollLinkHandle(t, db, nil, bot, chat, "host", "start-n", "#跑团 出发")
	if len(start.PNG) == 0 {
		t.Fatal("crew photo missing PNG at start")
	}
	started := dollLinkNight(t, db, bot, chat)
	if !bytes.Equal(start.PNG, nightCardWithDoll(*started, true)) {
		t.Fatal("start photo did not render member doll snapshots")
	}
	if bytes.Equal(start.PNG, nightCardWithDoll(*started, false)) {
		t.Fatal("crew photo ignored member doll snapshots")
	}

	var final Result
	for act := 0; act < nightActs; act++ {
		dollLinkHandle(t, db, []string{"doll"}, bot, chat, "host", fmt.Sprintf("vote-h-%d", act), "#跑团 1")
		final = dollLinkHandle(t, db, []string{"doll"}, bot, chat, "guest", fmt.Sprintf("vote-g-%d", act), "#跑团 1")
	}
	if len(final.PNG) == 0 {
		t.Fatal("final crew photo missing PNG")
	}
	done := dollLinkNight(t, db, bot, chat)
	if done.Phase != nightPhaseDone {
		t.Fatalf("night phase = %q, want done", done.Phase)
	}
	if !bytes.Equal(final.PNG, nightCardWithDoll(*done, false)) {
		t.Fatal("disabled doll did not restore default crew photo")
	}
	if bytes.Equal(final.PNG, nightCardWithDoll(*done, true)) {
		t.Fatal("disabled doll still rendered crew snapshots")
	}
	if done.Members[0].Doll != hostA || done.Members[1].Doll != guestB {
		t.Fatal("disabled rendering altered stored snapshots")
	}

	const offChat = "chat-n-off"
	dollLinkWear(t, db, bot, offChat, "host", dollLinkSpecA())
	dollLinkWear(t, db, bot, offChat, "guest", dollLinkSpecB())
	dollLinkHandle(t, db, []string{"doll"}, bot, offChat, "host", "open-off", "#跑团 开团 灯师")
	dollLinkHandle(t, db, []string{"doll"}, bot, offChat, "guest", "join-off", "#跑团 加入 信使")
	offSt := dollLinkNight(t, db, bot, offChat)
	for _, member := range offSt.Members {
		if member.Doll != "" {
			t.Fatalf("disabled doll stored snapshot %q", member.Doll)
		}
	}
	offStart := dollLinkHandle(t, db, []string{"doll"}, bot, offChat, "host", "start-off", "#跑团 出发")
	if !bytes.Equal(offStart.PNG, nightCardWithDoll(*dollLinkNight(t, db, bot, offChat), false)) {
		t.Fatal("disabled start photo was not default")
	}
}

func TestDollLinkPreviewAndReplay(t *testing.T) {
	db := dollLinkOpen(t)
	ctx := context.Background()
	now := dollLinkNow
	const bot, chat, user = "bot-p", "chat-p", "preview-user"

	res, err := Preview(ctx, nil, nil, bot, chat, user, "#捏人", now)
	if err != nil || len(res.PNG) == 0 || !strings.Contains(res.Text, "【排练室】") {
		t.Fatalf("preview #捏人 nil db = %q png=%d err=%v", res.Text, len(res.PNG), err)
	}
	opt, err := Preview(ctx, nil, nil, bot, chat, user, "#捏人 选项", now)
	if err != nil || !strings.Contains(opt.Text, "潮汐衣橱选项") || !strings.Contains(opt.Text, "【排练室】") {
		t.Fatalf("preview options = %q err=%v", opt.Text, err)
	}
	denied, err := Preview(ctx, db, nil, bot, chat, user, "#捏人 随机", now)
	if err != nil || !strings.Contains(denied.Text, "预览只读") {
		t.Fatalf("preview write not denied: %q err=%v", denied.Text, err)
	}
	if len(dollLinkEnv(t, db, "doll", bot, chat)) != 0 {
		t.Fatal("preview wrote doll state")
	}
	read, err := Preview(ctx, db, nil, bot, chat, user, "#捏人", now)
	if err != nil || len(read.PNG) == 0 {
		t.Fatalf("preview read = %q png=%d err=%v", read.Text, len(read.PNG), err)
	}
	card, err := Preview(ctx, db, nil, bot, chat, user, "#角色卡", now)
	if err != nil || len(card.PNG) == 0 {
		t.Fatalf("preview card = %q png=%d err=%v", card.Text, len(card.PNG), err)
	}
	if len(dollLinkEnv(t, db, "doll", bot, chat)) != 0 {
		t.Fatal("preview read commands wrote doll state")
	}

	r1 := dollLinkHandleAt(t, db, nil, bot, chat, user, "card-key", "#角色卡", now)
	r2 := dollLinkHandleAt(t, db, nil, bot, chat, user, "card-key", "#角色卡", now.Add(48*time.Hour))
	if len(r1.PNG) == 0 || r1.Text != r2.Text || !bytes.Equal(r1.PNG, r2.PNG) {
		t.Fatal("doll card replay changed across days")
	}

	const hbot, hchat, huser = "bot-hp", "chat-hp", "harbor-preview"
	dollLinkHandle(t, db, nil, hbot, hchat, huser, "hp-join", "#雾港 入港 灯师")
	dollLinkWear(t, db, hbot, hchat, huser, dollLinkSpecA())
	harborBefore := dollLinkEnv(t, db, "harbor", hbot, hchat)
	dollBefore := dollLinkEnv(t, db, "doll", hbot, hchat)
	previewCard, err := Preview(ctx, db, nil, hbot, hchat, huser, "#身份卡", now)
	normalCard := dollLinkHandle(t, db, nil, hbot, hchat, huser, "", "#身份卡")
	if err != nil || !bytes.Equal(previewCard.PNG, normalCard.PNG) || len(previewCard.PNG) == 0 {
		t.Fatalf("preview identity card mismatch err=%v png=%d/%d", err, len(previewCard.PNG), len(normalCard.PNG))
	}
	if !bytes.Equal(harborBefore, dollLinkEnv(t, db, "harbor", hbot, hchat)) ||
		!bytes.Equal(dollBefore, dollLinkEnv(t, db, "doll", hbot, hchat)) {
		t.Fatal("preview identity card mutated saved state")
	}
}
