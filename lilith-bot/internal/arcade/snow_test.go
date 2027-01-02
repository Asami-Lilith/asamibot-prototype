package arcade

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"image/png"
	"lilith-bot/internal/guide"
	"strings"
	"testing"
)

func TestSnowPhoto(t *testing.T) {
	for _, p := range []string{"坐姿", "回眸 镜像", "背影", "抱熊", "撑伞", "抱膝", "碰拳 " + dollEncode(dollSpec{Hair: 1, Shape: 3})} {
		r := doll(Input{Command: "捏人", Args: "拍照 " + p})
		a, e := png.Decode(bytes.NewReader(r.PNG))
		if e != nil || a.Bounds().Dy() != 600 {
			t.Fatal(p, e)
		}
	}
	for _, p := range []string{"碰拳", "碰拳 abc", "../回眸", "回眸 xxx", "背影 镜像 多余"} {
		if len(snowPhoto(dollSpec{}, p).PNG) != 0 {
			t.Fatal(p)
		}
	}
}

func TestSnowGroupWardrobe(t *testing.T) {
	db := dollLinkOpen(t)
	chat := "group-a"
	run := func(user, cmd, target string) Result {
		r, e := HandleTarget(context.Background(), db, nil, "bot", chat, user, "", cmd, dollLinkNow, GroupTarget{Member: target})
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	run("alice", "#捏人 使用", "")
	bob := "bob-member-open-id"
	trial := run(bob, "/捏人 云髻 唐风襦裙 蝶钗 饰色=海绿", "")
	spec, ok := dollDecode(dollTestCode(t, trial.Text))
	if !ok || spec.Hair != 8 || spec.Outfit != 8 || spec.Jewel != 17 || spec.Tint != 7 {
		t.Fatal(trial.Text)
	}
	if len(run("alice", "#角色卡 碰拳", bob).PNG) > 0 {
		t.Fatal("read a draft")
	}
	run(bob, "#捏人 保存 1", "")
	direct := run("alice", "/角色卡 碰拳", bob)
	if len(direct.PNG) == 0 {
		t.Fatal(direct.Text)
	}
	run("alice", "#角色卡 绑定", bob)
	if !bytes.Equal(run("alice", "#角色卡 碰拳", "").PNG, direct.PNG) {
		t.Fatal("binding")
	}
	run(bob, "#捏人 套装 23", "")
	if !bytes.Equal(run("alice", "#捏人 拍照 碰拳", "").PNG, direct.PNG) {
		t.Fatal("draft leaked")
	}
	run(bob, "#捏人 使用", "")
	if bytes.Equal(run("alice", "#角色卡 碰拳", "").PNG, direct.PNG) {
		t.Fatal("stale")
	}
	run(bob, "#捏人 切换 1", "")
	if !bytes.Equal(run("alice", "#角色卡 碰拳", "").PNG, direct.PNG) {
		t.Fatal("slot lost")
	}
	run(bob, "#角色卡 关闭互动", "")
	if len(run("alice", "#角色卡 碰拳", "").PNG) > 0 {
		t.Fatal("privacy")
	}
	run(bob, "#角色卡 开启互动", "")
	if bytes.Contains(dollLinkEnv(t, db, "doll", "bot", chat), []byte(bob)) {
		t.Fatal("raw member id persisted")
	}
	chat = "group-b"
	run("alice", "#捏人 使用", "")
	if len(run("alice", "#角色卡 碰拳", bob).PNG) > 0 {
		t.Fatal("cross group")
	}
	chat = "group-a"
	run("alice", "#角色卡 解绑", "")
	if len(run("alice", "#角色卡 碰拳", "").PNG) > 0 {
		t.Fatal("unbind")
	}
}
func TestSnowGuideCoverage(t *testing.T) {
	for _, m := range arcadeModules {
		if len(guide.Render(arcadeHelpDetail(m), guide.Default)) == 0 {
			t.Error(m.ID)
		}
	}
	for _, s := range []string{trainHelpText(), harborEntryHelp(), arcadeHelpOverview(arcadeModules), snowHelp} {
		if len(guide.Render(s, guide.Default)) == 0 {
			t.Error("no png", s[:12])
		}
	}
	if len(dollOptionsText()) > arcadeMaxOutputBytes {
		t.Fatal("overflow")
	}
}

func TestSnowDailyAndVisibleParts(t *testing.T) {
	in := dollTestInput(nil, "test", "捏人", "搭配")
	r := doll(in)
	d := dollSpec{}
	for _, line := range strings.Split(r.Text, "\n") {
		if !strings.Contains(line, " / ") {
			continue
		}
		_, choices, _ := strings.Cut(line, "：")
		first, _, _ := strings.Cut(choices, " / ")
		var msg string
		d, msg = dollApplyFields(d, first)
		if msg != "" {
			t.Fatal(msg)
		}
	}
	st := dollStoreState{}
	dollSetUser(&st, dollUserKey(in.User), dollUserState{Draft: dollEncode(d)})
	in.State, _ = json.Marshal(st)
	r = doll(in)
	if !strings.Contains(r.Text, "3/3") || r.State == nil {
		t.Fatal(r.Text)
	}
	in.State = dollTestRaw(t, r)
	if again := doll(in); again.State != nil || !strings.Contains(again.Text, "累计 1") {
		t.Fatal(again.Text)
	}
	for _, field := range []int{4, 8, 10} {
		seen := map[[32]byte]int{}
		for i := 0; i < 24; i++ {
			v := dollRaw(dollSpec{})
			v[field] = i
			h := sha256.Sum256(snowSprite(dollFromRaw(v), "").Pix)
			if prev, ok := seen[h]; ok {
				t.Errorf("%d identical %d / %d", field, prev, i)
			}
			seen[h] = i
		}
	}
}
