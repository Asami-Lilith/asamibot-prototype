package arcade

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"lilith-bot/internal/store"
)

func dollTestInput(state json.RawMessage, user, command, args string) Input {
	return Input{
		Command: command,
		Args:    args,
		Bot:     "test-bot",
		Chat:    "test-chat",
		User:    user,
		Key:     "key-" + user + "-" + args,
		Now:     time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC),
		State:   state,
	}
}

func dollTestRaw(t *testing.T, res Result) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(res.State)
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	return raw
}

func dollTestCode(t *testing.T, text string) string {
	t.Helper()
	const marker = "外观码："
	at := strings.Index(text, marker)
	if at < 0 {
		t.Fatalf("reply lacks code: %q", text)
	}
	line := strings.SplitN(text[at+len(marker):], "\n", 2)[0]
	code := strings.TrimSpace(line)
	if _, ok := dollDecode(code); !ok {
		t.Fatalf("reply code does not decode: %q", code)
	}
	return code
}

func TestDollTablesAndNames(t *testing.T) {
	counts := []int{3, 6, 3, 5, 8, 10, 9, 5, 8, 8, 8, 5, 6, 5, 5}
	if len(dollOptionNames) != dollFieldCount || len(dollFieldNames) != dollFieldCount {
		t.Fatalf("field table size = %d/%d", len(dollOptionNames), len(dollFieldNames))
	}
	for i, want := range counts {
		if len(dollOptionNames[i]) != want {
			t.Fatalf("field %d count = %d, want %d", i, len(dollOptionNames[i]), want)
		}
	}
	first := dollNames(dollSpec{})
	wantFirst := []string{
		"女", "人族", "标准", "浅瓷", "短发", "墨蓝", "海蓝",
		"平静", "航海服", "海军蓝", "无饰", "站立", "空手", "黎明", "团子脸",
	}
	if strings.Join(first, "|") != strings.Join(wantFirst, "|") {
		t.Fatalf("default names = %v", first)
	}
	last := dollNames(dollSpec{2, 5, 2, 4, 7, 9, 8, 4, 7, 7, 7, 4, 5, 4, 4, 0})
	wantLast := []string{
		"中性", "龙裔", "健壮", "深棕", "侧辫", "葡萄", "异瞳",
		"困倦", "游侠装", "蔷薇", "小帽", "行礼", "信封", "花庭", "瓜子脸",
	}
	if strings.Join(last, "|") != strings.Join(wantLast, "|") {
		t.Fatalf("last names = %v", last)
	}
}

func TestDollEncodeDecode(t *testing.T) {
	codes := make(map[string]struct{})
	defaultCode := dollEncode(dollSpec{})
	if defaultCode != "D1-0000000-"+dollChecksum("0000000") {
		t.Fatalf("default legacy code = %q", defaultCode)
	}
	shapeCode := dollEncode(dollSpec{Shape: 1})
	if len(shapeCode) != dollShapeCodeLen || !strings.HasPrefix(shapeCode, dollShapeCodeVersion+"-") ||
		shapeCode[11] != '-' || shapeCode[12:] != dollChecksum(shapeCode[3:11]) {
		t.Fatalf("shape D2 code = %q", shapeCode)
	}
	for field := 0; field < dollFieldCount; field++ {
		for value := range dollOptionNames[field] {
			var raw [dollFieldCount]int
			raw[field] = value
			spec := dollFromRaw(raw)
			code := dollEncode(spec)
			wantVersion, wantLen := dollCodeVersion, dollCodeLen
			if value != 0 && field == 14 {
				wantVersion, wantLen = dollShapeCodeVersion, dollShapeCodeLen
			}
			if len(code) != wantLen || !strings.HasPrefix(code, wantVersion+"-") {
				t.Fatalf("unexpected code format: %q", code)
			}
			if wantVersion == dollShapeCodeVersion && (code[11] != '-' || len(code[3:11]) != 8) {
				t.Fatalf("unexpected D2 layout: %q", code)
			}
			if spec != (dollSpec{}) {
				if _, ok := codes[code]; ok {
					t.Fatalf("duplicate code: %q", code)
				}
				codes[code] = struct{}{}
			}
			got, ok := dollDecode(code)
			if !ok || got != spec {
				t.Fatalf("round trip %v => %q => %v, ok=%v", spec, code, got, ok)
			}
			lower, ok := dollDecode(strings.ToLower("  " + code + "  "))
			if !ok || lower != spec {
				t.Fatalf("normalized decode failed for %q", code)
			}
		}
	}

	maxSpec := dollSpec{2, 5, 2, 4, 7, 9, 8, 4, 7, 7, 7, 4, 5, 4, 4, 0}
	code := dollEncode(maxSpec)
	if len(code) != dollShapeCodeLen || !strings.HasPrefix(code, dollShapeCodeVersion+"-") {
		t.Fatalf("max shape code = %q, want D2 16 chars", code)
	}
	got, ok := dollDecode(code)
	if !ok || got != maxSpec {
		t.Fatalf("max round trip = %v, ok=%v", got, ok)
	}
	badSpec := dollSpec{-9, 99, -1, 9, -3, 20, 99, -1, 8, 8, 8, 99, -5, 5, 99, 0}
	if dollEncode(badSpec) != dollEncode(dollNormalize(badSpec)) {
		t.Fatal("encode did not normalize out-of-range fields")
	}

	legacyCode := dollEncode(dollSpec{2, 5, 2, 4, 7, 9, 8, 4, 7, 7, 7, 4, 5, 4, 0, 0})
	if len(legacyCode) != dollCodeLen || !strings.HasPrefix(legacyCode, dollCodeVersion+"-") {
		t.Fatalf("legacy max code changed: %q", legacyCode)
	}
	badCodes := []string{
		"", "D1", "D2", code[:len(code)-1], code + "0",
		"X" + code[1:], code[:3] + "Z" + code[4:], code[:len(code)-1] + "0",
		legacyCode[:len(legacyCode)-1] + "0",
	}
	if strings.HasSuffix(code, "0") {
		badCodes[len(badCodes)-2] = code[:len(code)-1] + "1"
	}
	if strings.HasSuffix(legacyCode, "0") {
		badCodes[len(badCodes)-1] = legacyCode[:len(legacyCode)-1] + "1"
	}
	for _, bad := range badCodes {
		if _, ok := dollDecode(bad); ok {
			t.Fatalf("corrupt code accepted: %q", bad)
		}
	}
}

func TestDollApplyFields(t *testing.T) {
	cases := []struct {
		args string
		want dollSpec
	}{
		{
			"性别=男 种族=猫灵 体型 纤细 肤色：深棕 发型双马尾 发色=薰衣草 瞳色=异瞳 表情 眨眼 服装=骑士甲 染色=暮紫 饰品：贝冠 姿势=行礼 道具=信封 场景=雪港",
			dollSpec{1, 1, 1, 4, 2, 5, 8, 2, 3, 3, 2, 4, 5, 3, 0, 0},
		},
		{
			"中性 月兔 健壮 小麦 卷发 冰蓝 紫晶 困倦 游侠装 蔷薇 小帽 举物 短剑 花庭",
			dollSpec{2, 2, 2, 2, 5, 8, 3, 4, 7, 7, 7, 3, 4, 4, 0, 0},
		},
		{
			"女,猫灵、长发/樱粉",
			dollSpec{0, 1, 0, 0, 1, 3, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
		},
		{
			"gender=2 build=1 eye=3 scene2 hair=7",
			dollSpec{2, 0, 1, 0, 7, 0, 3, 0, 0, 0, 0, 0, 0, 2, 0, 0},
		},
		{
			"脸型 鹅蛋脸 表情=笑颜",
			dollSpec{Face: 1, Shape: 1},
		},
		{
			"表情 困倦 脸型=桃心脸",
			dollSpec{Face: 4, Shape: 2},
		},
	}
	for _, tc := range cases {
		got, msg := dollApplyFields(dollSpec{}, tc.args)
		if msg != "" {
			t.Fatalf("apply %q: %s", tc.args, msg)
		}
		if got != tc.want {
			t.Fatalf("apply %q = %v, want %v", tc.args, got, tc.want)
		}
	}
	base := dollSpec{1, 2, 0, 1, 3, 4, 5, 0, 1, 2, 3, 4, 5, 1, 0, 0}
	for _, args := range []string{"不存在", "性别 不存在", "性别 种族", "=女"} {
		got, msg := dollApplyFields(base, args)
		if msg == "" || got != base {
			t.Fatalf("invalid %q returned %v, msg=%q", args, got, msg)
		}
	}
	options := dollOptionsText()
	if len(options) > arcadeMaxOutputBytes {
		t.Fatalf("options too large: %d", len(options))
	}
	for _, field := range dollFieldNames {
		if !strings.Contains(options, field) {
			t.Fatalf("options missing field %q", field)
		}
	}
	if len(dollHelpText()) > arcadeMaxOutputBytes {
		t.Fatalf("help too large: %d", len(dollHelpText()))
	}
}

func TestDollStatePrivacyAndLimit(t *testing.T) {
	user := "raw-user-secret"
	res := doll(dollTestInput(nil, user, "#捏人", "性别=男 发色=樱粉"))
	if len(res.PNG) == 0 || len(res.Text) > arcadeMaxOutputBytes {
		t.Fatalf("edit reply invalid: png=%d text=%d", len(res.PNG), len(res.Text))
	}
	raw := dollTestRaw(t, res)
	if strings.Contains(string(raw), user) {
		t.Fatalf("raw user leaked into state: %s", raw)
	}
	if _, ok := dollCurrent(raw, user); ok {
		t.Fatal("draft edit changed current without use")
	}
	if _, ok := dollCurrent(raw, "another-user"); ok {
		t.Fatal("state leaked across users")
	}

	res = doll(dollTestInput(raw, user, "#捏人", "使用"))
	raw = dollTestRaw(t, res)
	want := dollSpec{1, 0, 0, 0, 0, 3, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	got, ok := dollCurrent(raw, user)
	if !ok || got != want {
		t.Fatalf("current = %v, ok=%v, want %v", got, ok, want)
	}
	if _, ok := dollCurrent(raw, user+"x"); ok {
		t.Fatal("current leaked to another user")
	}
	var stored dollStoreState
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatalf("decode stored state: %v", err)
	}
	u := stored.Users[dollUserKey(user)]
	if u.Draft == "" || u.Current == "" || u.Draft != u.Current {
		t.Fatalf("stored codes invalid: %+v", u)
	}
	if strings.Contains(string(raw), "樱粉") || u.Draft != dollEncode(want) {
		t.Fatalf("state stored non-code data: %s", raw)
	}

	overflow := dollStoreState{Version: 1, Users: make(map[string]dollUserState)}
	code := dollEncode(want)
	for i := 0; i < dollMaxUsers-1; i++ {
		key := dollUserKey("overflow-user-" + strconv.Itoa(i))
		if !dollSetUser(&overflow, key, dollUserState{
			Draft: code, Current: code,
			Slots: [3]string{code, code, code},
		}) {
			t.Fatalf("unexpected rejection before capacity at %d", i)
		}
	}
	if len(overflow.Users) != dollMaxUsers-1 {
		t.Fatalf("users before cap = %d", len(overflow.Users))
	}
	newest := dollUserKey("overflow-user-" + strconv.Itoa(dollMaxUsers-1))
	if !dollSetUser(&overflow, newest, dollUserState{
		Draft: code, Current: code,
		Slots: [3]string{code, code, code},
	}) || len(overflow.Users) != dollMaxUsers {
		t.Fatalf("256th user not accepted: len=%d", len(overflow.Users))
	}
	encoded, err := json.Marshal(overflow)
	if err != nil {
		t.Fatalf("marshal full state: %v", err)
	}
	extra := dollUserKey("overflow-user-extra")
	if dollSetUser(&overflow, extra, dollUserState{Draft: code}) {
		t.Fatal("new user accepted over capacity")
	}
	after, err := json.Marshal(overflow)
	if err != nil {
		t.Fatalf("marshal after rejection: %v", err)
	}
	if string(encoded) != string(after) {
		t.Fatal("rejected user changed existing state")
	}
	if _, ok := overflow.Users[extra]; ok {
		t.Fatal("rejected user was stored")
	}
	if len(encoded) > arcadeMaxStateBytes {
		t.Fatalf("capped state too large: %d", len(encoded))
	}
	if st := dollReadStore([]byte(`{"v":1,"u":{"bad-key":{"d":"` + code + `"}}}`)); len(st.Users) != 0 {
		t.Fatal("invalid anonymous key accepted")
	}
	if st := dollReadStore([]byte(`{"v":1,"u":{"` + newest + `":{"d":"bad","s":["bad","",""]}}}`)); len(st.Users) != 0 {
		t.Fatal("invalid code accepted from stored state")
	}
}

func TestDollCommandFlow(t *testing.T) {
	user := "flow-user"
	res := doll(dollTestInput(nil, user, "#捏人", ""))
	if len(res.PNG) == 0 || dollTestCode(t, res.Text) != dollEncode(dollSpec{}) {
		t.Fatalf("initial draft card invalid: %q", res.Text)
	}
	if string(res.PNG) != string(snowCard(dollSpec{})) {
		t.Fatal("initial draft did not use snow card")
	}
	raw := dollTestRaw(t, res)
	card := doll(dollTestInput(raw, user, "#角色卡", ""))
	if len(card.PNG) == 0 || len(card.Text) > arcadeMaxOutputBytes {
		t.Fatalf("initial character card invalid: png=%d", len(card.PNG))
	}
	if string(card.PNG) != string(snowCard(dollSpec{})) {
		t.Fatal("character card did not use snow card")
	}

	randomRes := doll(dollTestInput(raw, user, "#捏人", "随机"))
	if len(randomRes.PNG) == 0 {
		t.Fatal("random reply lacks card image")
	}
	raw = dollTestRaw(t, randomRes)
	var store dollStoreState
	if err := json.Unmarshal(raw, &store); err != nil {
		t.Fatalf("decode random state: %v", err)
	}
	u := store.Users[dollUserKey(user)]
	randomSpec, ok := dollDecode(u.Draft)
	if !ok || randomSpec == (dollSpec{}) || u.Current != "" {
		t.Fatalf("random draft invalid: %+v, spec=%v", u, randomSpec)
	}

	args := "性别=女 种族=人族 体型=标准 肤色=浅瓷 发型=双马尾 发色=樱粉 瞳色=翠绿 表情=笑颜 服装=礼裙 染色=绯红 饰品=星夹 姿势=挥手 道具=花束 场景=花庭 脸型=团子脸"
	res = doll(dollTestInput(raw, user, "#捏人", args))
	wantOne := dollSpec{0, 0, 0, 0, 2, 3, 2, 1, 6, 1, 1, 1, 2, 4, 0, 0}
	raw = dollTestRaw(t, res)
	u = mustDollStore(t, raw).Users[dollUserKey(user)]
	got, _ := dollDecode(u.Draft)
	if got != wantOne || u.Current != "" || len(res.PNG) == 0 {
		t.Fatalf("field edit = %v, state=%+v", got, u)
	}

	res = doll(dollTestInput(raw, user, "#捏人", "保存 1"))
	raw = dollTestRaw(t, res)
	u = mustDollStore(t, raw).Users[dollUserKey(user)]
	codeOne := dollEncode(wantOne)
	if u.Draft != codeOne || u.Current != codeOne || u.Slots[0] != codeOne {
		t.Fatalf("save slot 1 state = %+v", u)
	}
	if current, ok := dollCurrent(raw, user); !ok || current != wantOne {
		t.Fatalf("current after save 1 = %v, ok=%v", current, ok)
	}
	if !strings.Contains(res.Text, "槽位 1") || len(res.PNG) == 0 {
		t.Fatalf("save 1 reply invalid: %q", res.Text)
	}

	res = doll(dollTestInput(raw, user, "#捏人", "性别=男 场景=雪港"))
	raw = dollTestRaw(t, res)
	u = mustDollStore(t, raw).Users[dollUserKey(user)]
	if u.Current != codeOne || u.Draft == codeOne || u.Slots[0] != codeOne {
		t.Fatalf("draft edit changed current or slot: %+v", u)
	}
	wantTwo := wantOne
	wantTwo.Gender = 1
	wantTwo.Scene = 3
	if got, _ := dollDecode(u.Draft); got != wantTwo {
		t.Fatalf("draft edit = %v, want %v", got, wantTwo)
	}

	res = doll(dollTestInput(raw, user, "#捏人", "使用"))
	raw = dollTestRaw(t, res)
	u = mustDollStore(t, raw).Users[dollUserKey(user)]
	got, _ = dollDecode(u.Current)
	if got.Gender != 1 || got.Scene != 3 || got.Color != 3 {
		t.Fatalf("use did not update current: %v", got)
	}
	if _, ok := dollCurrent(raw, user); !ok {
		t.Fatal("dollCurrent failed after use")
	}

	res = doll(dollTestInput(raw, user, "#捏人", "保存2"))
	raw = dollTestRaw(t, res)
	u = mustDollStore(t, raw).Users[dollUserKey(user)]
	codeTwo := u.Current
	if codeTwo == "" || u.Slots[1] != codeTwo {
		t.Fatalf("save 2 state = %+v", u)
	}
	res = doll(dollTestInput(raw, user, "#捏人", "发色=葡萄"))
	raw = dollTestRaw(t, res)
	u = mustDollStore(t, raw).Users[dollUserKey(user)]
	if u.Current != codeTwo {
		t.Fatal("auto-save draft replaced current")
	}
	card = doll(dollTestInput(raw, user, "#角色卡", ""))
	if dollTestCode(t, card.Text) != codeTwo {
		t.Fatalf("character card uses draft instead of current: %q", card.Text)
	}

	importRes := doll(dollTestInput(raw, user, "#捏人", "导入 "+strings.ToLower(dollEncode(randomSpec))))
	raw = dollTestRaw(t, importRes)
	u = mustDollStore(t, raw).Users[dollUserKey(user)]
	if got, _ := dollDecode(u.Draft); got != randomSpec || u.Current != codeTwo {
		t.Fatalf("import draft=%v state=%+v", got, u)
	}
	if len(importRes.PNG) == 0 {
		t.Fatal("import reply lacks image")
	}
	badCheck := dollEncode(randomSpec)
	replacement := "0"
	if strings.HasSuffix(badCheck, replacement) {
		replacement = "1"
	}
	badCheck = badCheck[:len(badCheck)-1] + replacement
	for _, bad := range []string{"导入 D1-BAD", "导入 " + badCheck} {
		badRes := doll(dollTestInput(raw, user, "#捏人", bad))
		if badRes.State != nil || badRes.PNG != nil {
			t.Fatalf("invalid import mutated state: %+v", badRes)
		}
	}

	res = doll(dollTestInput(raw, user, "#捏人", "切换 1"))
	raw = dollTestRaw(t, res)
	u = mustDollStore(t, raw).Users[dollUserKey(user)]
	if u.Draft != codeOne || u.Current != codeOne {
		t.Fatalf("switch 1 state = %+v", u)
	}
	if len(res.PNG) == 0 {
		t.Fatal("switch reply lacks image")
	}
	empty := doll(dollTestInput(raw, user, "#捏人", "切换 3"))
	if empty.State != nil || !strings.Contains(empty.Text, "为空") {
		t.Fatalf("empty slot reply = %+v", empty)
	}

	invalid := doll(dollTestInput(raw, user, "#捏人", "不存在"))
	if invalid.State != nil || invalid.PNG != nil {
		t.Fatalf("invalid edit mutated state: %+v", invalid)
	}
	for _, badSlot := range []string{"保存 4", "切换 0", "保存", "切换2x"} {
		got := doll(dollTestInput(raw, user, "#捏人", badSlot))
		if got.State != nil || got.PNG != nil {
			t.Fatalf("bad slot %q mutated state: %+v", badSlot, got)
		}
	}
	for _, cmd := range []string{"选项", "帮助"} {
		got := doll(dollTestInput(raw, user, "#捏人", cmd))
		if got.PNG != nil || got.Text == "" || len(got.Text) > arcadeMaxOutputBytes {
			t.Fatalf("%s reply invalid", cmd)
		}
	}
}

func TestDollShapeEncodingAndSlots(t *testing.T) {
	const user, legacyCode = "shape-user", "D1-2TXP33Z-FSPF"
	legacy, ok := dollDecode(legacyCode)
	if !ok || legacy.Shape != 0 {
		t.Fatalf("legacy decode = %+v, ok=%v", legacy, ok)
	}
	res := doll(dollTestInput(nil, user, "#捏人", "导入 "+legacyCode))
	raw := dollTestRaw(t, res)
	u := mustDollStore(t, raw).Users[dollUserKey(user)]
	if u.Draft != legacyCode || u.Current != "" || len(res.PNG) == 0 {
		t.Fatalf("legacy import state = %+v", u)
	}

	want := legacy
	want.Shape, want.Face = 4, 4
	res = doll(dollTestInput(raw, user, "#捏人", "脸型 瓜子脸 表情 困倦"))
	raw = dollTestRaw(t, res)
	u = mustDollStore(t, raw).Users[dollUserKey(user)]
	wantCode := dollEncode(want)
	if u.Draft != wantCode || !strings.HasPrefix(u.Draft, "D2-") || len(u.Draft) != 16 {
		t.Fatalf("D2 draft = %q, want %q", u.Draft, wantCode)
	}
	if got, ok := dollDecode(u.Draft); !ok || got != want {
		t.Fatalf("D2 decode = %+v, ok=%v, want %+v", got, ok, want)
	}
	if u.Current != "" || u.Slots[0] != "" || u.Slots[1] != "" {
		t.Fatalf("edit changed current or slots: %+v", u)
	}

	res = doll(dollTestInput(raw, user, "#捏人", "服装=骑士甲"))
	raw = dollTestRaw(t, res)
	u = mustDollStore(t, raw).Users[dollUserKey(user)]
	clothes, ok := dollDecode(u.Draft)
	if !ok || clothes.Shape != 4 || clothes.Face != 4 || clothes.Outfit != 3 {
		t.Fatalf("outfit edit changed shape/face: %+v, ok=%v", clothes, ok)
	}
	want.Outfit = 3
	wantCode = dollEncode(want)

	res = doll(dollTestInput(raw, user, "#捏人", "使用"))
	raw = dollTestRaw(t, res)
	u = mustDollStore(t, raw).Users[dollUserKey(user)]
	if u.Current != wantCode || u.Slots[1] != "" {
		t.Fatalf("use state = %+v", u)
	}
	res = doll(dollTestInput(raw, user, "#捏人", "保存 2"))
	raw = dollTestRaw(t, res)
	u = mustDollStore(t, raw).Users[dollUserKey(user)]
	if u.Current != wantCode || u.Slots[1] != wantCode {
		t.Fatalf("save slot 2 state = %+v", u)
	}

	res = doll(dollTestInput(raw, user, "#捏人", "脸型=团子脸"))
	raw = dollTestRaw(t, res)
	u = mustDollStore(t, raw).Users[dollUserKey(user)]
	d1Spec := want
	d1Spec.Shape = 0
	if u.Draft != dollEncode(d1Spec) || !strings.HasPrefix(u.Draft, "D1-") {
		t.Fatalf("shape zero draft = %q, want D1 %q", u.Draft, dollEncode(d1Spec))
	}
	if u.Current != wantCode || u.Slots[1] != wantCode {
		t.Fatalf("draft edit changed current or slot: %+v", u)
	}

	res = doll(dollTestInput(raw, user, "#捏人", "切换 2"))
	raw = dollTestRaw(t, res)
	u = mustDollStore(t, raw).Users[dollUserKey(user)]
	if u.Draft != wantCode || u.Current != wantCode || u.Slots[1] != wantCode {
		t.Fatalf("switch slot 2 state = %+v", u)
	}
	if got, ok := dollCurrent(raw, user); !ok || got != want {
		t.Fatalf("current after switch = %+v, ok=%v", got, ok)
	}

	res = doll(dollTestInput(raw, user, "#捏人", "导入 "+legacyCode))
	raw = dollTestRaw(t, res)
	u = mustDollStore(t, raw).Users[dollUserKey(user)]
	if u.Draft != legacyCode || u.Current != wantCode {
		t.Fatalf("legacy re-import state = %+v", u)
	}

	res = doll(dollTestInput(raw, user, "#捏人", "导入 "+wantCode))
	raw = dollTestRaw(t, res)
	u = mustDollStore(t, raw).Users[dollUserKey(user)]
	if u.Draft != wantCode || u.Current != wantCode {
		t.Fatalf("D2 import state = %+v", u)
	}
	if got, ok := dollDecode(u.Draft); !ok || got.Shape != 4 || got.Face != 4 {
		t.Fatalf("D2 import lost shape/face: %+v, ok=%v", got, ok)
	}
	res = doll(dollTestInput(raw, user, "#捏人", "保存 1"))
	raw = dollTestRaw(t, res)
	u = mustDollStore(t, raw).Users[dollUserKey(user)]
	if u.Draft != wantCode || u.Current != wantCode || u.Slots[0] != wantCode {
		t.Fatalf("D2 save slot 1 state = %+v", u)
	}
	res = doll(dollTestInput(raw, user, "#捏人", "切换 1"))
	raw = dollTestRaw(t, res)
	u = mustDollStore(t, raw).Users[dollUserKey(user)]
	if u.Draft != wantCode || u.Current != wantCode || u.Slots[0] != wantCode {
		t.Fatalf("D2 switch slot 1 state = %+v", u)
	}
	if got, ok := dollCurrent(raw, user); !ok || got != want {
		t.Fatalf("D2 current after switch = %+v, ok=%v", got, ok)
	}
}

func TestDollCapacityRejectsNewAndKeepsOld(t *testing.T) {
	baseCode := dollEncode(dollSpec{})
	baseState := dollUserState{
		Draft: baseCode, Current: baseCode,
		Slots: [3]string{baseCode, "", ""},
	}
	full := dollStoreState{Version: 1, Users: make(map[string]dollUserState)}
	for i := 0; i < dollMaxUsers-1; i++ {
		key := dollUserKey("existing-user-" + strconv.Itoa(i))
		if !dollSetUser(&full, key, baseState) {
			t.Fatalf("failed to seed user %d", i)
		}
	}
	rawBeforeFull, err := json.Marshal(full)
	if err != nil {
		t.Fatalf("marshal state before full: %v", err)
	}

	newUser := "new-user-before-full"
	res := doll(dollTestInput(rawBeforeFull, newUser, "#捏人", "性别=男 发色=樱粉"))
	if res.State == nil || len(res.PNG) == 0 {
		t.Fatalf("new user before full was rejected: %+v", res)
	}
	rawFull := dollTestRaw(t, res)
	storedFull := mustDollStore(t, rawFull)
	if len(storedFull.Users) != dollMaxUsers {
		t.Fatalf("users after 256th = %d", len(storedFull.Users))
	}
	newKey := dollUserKey(newUser)
	if _, ok := storedFull.Users[newKey]; !ok {
		t.Fatal("256th user missing")
	}
	for key, old := range full.Users {
		if storedFull.Users[key] != old {
			t.Fatalf("256th insert altered old user %s", key)
		}
	}
	if _, ok := dollCurrent(rawFull, newUser); ok {
		t.Fatal("draft edit changed current for new user")
	}

	beforeReject, err := json.Marshal(storedFull)
	if err != nil {
		t.Fatalf("snapshot full state: %v", err)
	}
	blocked := "blocked-new-user"
	commands := []struct{ command, args string }{
		{"#捏人", ""},
		{"#捏人", "性别=女 场景=雪港"},
		{"#捏人", "脸型=鹅蛋脸"},
		{"#捏人", "随机"},
		{"#捏人", "猫糖"},
		{"#捏人", "奶樱"},
		{"#捏人", "使用"},
		{"#捏人", "保存 1"},
		{"#捏人", "切换 1"},
		{"#捏人", "导入 " + dollEncode(dollSpec{Race: 2, Scene: 4})},
		{"#角色卡", ""},
	}
	for _, tc := range commands {
		got := doll(dollTestInput(rawFull, blocked, tc.command, tc.args))
		if got.State != nil || got.PNG != nil || got.Text != dollFullText ||
			!strings.Contains(got.Text, "已满") || !strings.Contains(got.Text, "未保存") {
			t.Fatalf("full rejection for %q/%q = %+v", tc.command, tc.args, got)
		}
	}
	afterReject, err := json.Marshal(mustDollStore(t, rawFull))
	if err != nil {
		t.Fatalf("snapshot rejected state: %v", err)
	}
	if string(beforeReject) != string(afterReject) {
		t.Fatal("rejected new users altered stored state")
	}
	if _, ok := storedFull.Users[dollUserKey(blocked)]; ok {
		t.Fatal("blocked user exists in full store")
	}
	for _, args := range []string{"选项", "帮助", "星屑"} {
		got := doll(dollTestInput(rawFull, blocked, "#捏人", args))
		if got.Text == "" || got.Text == dollFullText || len(got.Text) > arcadeMaxOutputBytes {
			t.Fatalf("read-only %s failed at capacity: %+v", args, got)
		}
	}

	oldUser := "existing-user-0"
	read := doll(dollTestInput(rawFull, oldUser, "#角色卡", ""))
	if len(read.PNG) == 0 || dollTestCode(t, read.Text) != baseCode {
		t.Fatalf("existing user read failed: %+v", read)
	}
	edit := doll(dollTestInput(rawFull, oldUser, "#捏人", "性别=男 发色=樱粉"))
	if edit.State == nil || len(edit.PNG) == 0 {
		t.Fatalf("existing user edit failed: %+v", edit)
	}
	rawAfterEdit := dollTestRaw(t, edit)
	storedAfterEdit := mustDollStore(t, rawAfterEdit)
	if len(storedAfterEdit.Users) != dollMaxUsers {
		t.Fatalf("users after old edit = %d", len(storedAfterEdit.Users))
	}
	oldKey := dollUserKey(oldUser)
	if storedAfterEdit.Users[oldKey] == storedFull.Users[oldKey] {
		t.Fatal("old user draft edit did not persist")
	}
	for key, old := range storedFull.Users {
		if key != oldKey && storedAfterEdit.Users[key] != old {
			t.Fatalf("old user edit altered another record %s", key)
		}
	}
	if _, ok := storedAfterEdit.Users[dollUserKey(blocked)]; ok {
		t.Fatal("blocked user appeared after old user edit")
	}

	save := doll(dollTestInput(rawAfterEdit, oldUser, "#捏人", "保存 2"))
	if save.State == nil || len(save.PNG) == 0 {
		t.Fatalf("existing user save failed: %+v", save)
	}
	rawAfterSave := dollTestRaw(t, save)
	storedAfterSave := mustDollStore(t, rawAfterSave)
	want := dollSpec{Gender: 1, Color: 3}
	if got, ok := dollCurrent(rawAfterSave, oldUser); !ok || got != want {
		t.Fatalf("old user current after save = %v, ok=%v", got, ok)
	}
	updatedOld := storedAfterSave.Users[oldKey]
	code := dollEncode(want)
	if updatedOld.Current != code || updatedOld.Slots[1] != code {
		t.Fatalf("old user save state = %+v", updatedOld)
	}
	for key, old := range storedAfterEdit.Users {
		if key != oldKey && storedAfterSave.Users[key] != old {
			t.Fatalf("old user save altered another record %s", key)
		}
	}

	extended := dollStoreState{Version: 1, Users: make(map[string]dollUserState)}
	for i := 0; i < dollMaxUsers+2; i++ {
		key := dollUserKey("loaded-existing-" + strconv.Itoa(i))
		extended.Users[key] = baseState
	}
	rawExtended, err := json.Marshal(extended)
	if err != nil {
		t.Fatalf("marshal extended state: %v", err)
	}
	if loaded := dollReadStore(rawExtended); len(loaded.Users) != dollMaxUsers+2 {
		t.Fatalf("read trimmed existing records to %d", len(loaded.Users))
	}
}

func TestDollReplayDoesNotOverwrite(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(t.TempDir()+"/doll-replay.db", "doll-replay-bot", store.OpenOptions{})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = db.Close() }()

	mod := arcadeModule{
		ID:          "doll",
		Label:       "潮汐衣橱",
		Commands:    []string{"捏人", "角色卡"},
		RenderBound: true,
		Run:         doll,
	}
	firstIn := Input{
		Command: "捏人",
		Args:    "性别=男 发色=樱粉",
		Bot:     "bot-replay",
		Chat:    "chat-replay",
		User:    "user-replay",
		Key:     "message-1",
		Now:     time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC),
	}
	first, err := arcadeExecuteModule(ctx, db, mod, firstIn)
	if err != nil {
		t.Fatalf("first execute: %v", err)
	}
	if len(first.PNG) == 0 || first.State == nil {
		t.Fatalf("first result invalid: png=%d state=%v", len(first.PNG), first.State)
	}
	stateKey := arcadeStateKey(mod.ID, firstIn.Bot, firstIn.Chat)
	envFirst, err := arcadeLoadEnvelope(ctx, db, stateKey)
	if err != nil {
		t.Fatalf("load first envelope: %v", err)
	}
	var storeFirst dollStoreState
	if err := json.Unmarshal(envFirst.State, &storeFirst); err != nil {
		t.Fatalf("decode first state: %v", err)
	}
	wantFirst := dollSpec{Gender: 1, Color: 3}
	if got, ok := dollDecode(storeFirst.Users[dollUserKey(firstIn.User)].Draft); !ok || got != wantFirst {
		t.Fatalf("first draft = %v, ok=%v", got, ok)
	}

	secondIn := firstIn
	secondIn.Args = "性别=女 发色=葡萄"
	secondIn.Key = "message-2"
	if _, err := arcadeExecuteModule(ctx, db, mod, secondIn); err != nil {
		t.Fatalf("second execute: %v", err)
	}
	envBeforeReplay, err := arcadeLoadEnvelope(ctx, db, stateKey)
	if err != nil {
		t.Fatalf("load envelope before replay: %v", err)
	}
	wantSecond := dollSpec{Gender: 0, Color: 9}
	var storeBefore dollStoreState
	if err := json.Unmarshal(envBeforeReplay.State, &storeBefore); err != nil {
		t.Fatalf("decode state before replay: %v", err)
	}
	if got, ok := dollDecode(storeBefore.Users[dollUserKey(firstIn.User)].Draft); !ok || got != wantSecond {
		t.Fatalf("second draft = %v, ok=%v", got, ok)
	}
	beforeState := append(json.RawMessage(nil), envBeforeReplay.State...)
	beforeReceipts := len(envBeforeReplay.Receipts)

	replay, err := arcadeExecuteModule(ctx, db, mod, firstIn)
	if err != nil {
		t.Fatalf("replay execute: %v", err)
	}
	if replay.Text != first.Text || replay.State != nil {
		t.Fatalf("replay result invalid: text=%q png=%d state=%v",
			replay.Text, len(replay.PNG), replay.State)
	}
	envAfterReplay, err := arcadeLoadEnvelope(ctx, db, stateKey)
	if err != nil {
		t.Fatalf("load envelope after replay: %v", err)
	}
	if string(envAfterReplay.State) != string(beforeState) {
		t.Fatalf("replay overwrote state: before=%s after=%s", beforeState, envAfterReplay.State)
	}
	if len(envAfterReplay.Receipts) != beforeReceipts {
		t.Fatalf("replay changed receipts: before=%d after=%d", beforeReceipts, len(envAfterReplay.Receipts))
	}
	var storeAfter dollStoreState
	if err := json.Unmarshal(envAfterReplay.State, &storeAfter); err != nil {
		t.Fatalf("decode state after replay: %v", err)
	}
	if got, ok := dollDecode(storeAfter.Users[dollUserKey(firstIn.User)].Draft); !ok || got != wantSecond {
		t.Fatalf("replay reverted draft to %v, ok=%v", got, ok)
	}
}

func mustDollStore(t *testing.T, raw json.RawMessage) dollStoreState {
	t.Helper()
	var st dollStoreState
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatalf("decode state: %v", err)
	}
	return st
}
