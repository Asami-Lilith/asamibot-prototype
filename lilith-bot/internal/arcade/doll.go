package arcade

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"unicode"
)

const (
	dollFieldCount       = 15
	dollLegacyFieldCount = 14
	dollCodeVersion      = "D1"
	dollShapeCodeVersion = "D2"
	dollCodeLen          = 15
	dollShapeCodeLen     = 16
	dollMaxUsers         = 256
	dollChecksumBase     = uint64(36 * 36 * 36 * 36)
	dollAlphabet         = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	dollFullText         = "潮汐衣橱存档席位已满（256人），本次未保存。\n下一步：稍后再试，已有存档可继续使用。"
)

type dollSpec struct {
	Gender, Race, Build, Skin, Hair, Color, Eye, Face int
	Outfit, Dye, Jewel, Pose, Prop, Scene             int
	Shape, Tint                                       int
}

var dollFieldNames = [dollFieldCount]string{
	"性别", "种族", "体型", "肤色", "发型", "发色", "瞳色",
	"表情", "服装", "染色", "饰品", "姿势", "道具", "场景", "脸型",
}

var dollOptionNames = [dollFieldCount][]string{
	{"女", "男", "中性"},
	{"人族", "猫灵", "月兔", "精灵", "海妖", "龙裔"},
	{"标准", "纤细", "健壮"},
	{"浅瓷", "蜜桃", "小麦", "棕褐", "深棕"},
	{"短发", "长发", "双马尾", "高马尾", "波波", "卷发", "编发", "侧辫"},
	{"墨蓝", "银白", "茶棕", "樱粉", "赤铜", "薰衣草", "海绿", "金黄", "冰蓝", "葡萄"},
	{"海蓝", "琥珀", "翠绿", "紫晶", "莓红", "灰银", "金黄", "深棕", "异瞳"},
	{"平静", "笑颜", "眨眼", "坚定", "困倦"},
	{"航海服", "学院装", "魔法袍", "骑士甲", "和风衣", "机工服", "礼裙", "游侠装"},
	{"海军蓝", "绯红", "孔雀绿", "暮紫", "月白", "焦糖", "墨黑", "蔷薇"},
	{"无饰", "星夹", "贝冠", "眼镜", "花簪", "羽饰", "耳坠", "小帽"},
	{"站立", "挥手", "叉腰", "举物", "行礼"},
	{"空手", "提灯", "花束", "法杖", "短剑", "信封"},
	{"黎明", "星夜", "夕照", "雪港", "花庭"},
	{"团子脸", "鹅蛋脸", "桃心脸", "娃娃脸", "瓜子脸"},
}

var dollFieldAliases = [dollFieldCount][]string{
	{"性别", "gender", "sex"},
	{"种族", "race"},
	{"体型", "身材", "build"},
	{"肤色", "肌色", "skin"},
	{"发型", "hair"},
	{"发色", "颜色", "color"},
	{"瞳色", "眼睛", "eye"},
	{"表情", "神情", "face"},
	{"服装", "套装", "outfit"},
	{"染色", "配色", "主色", "dye"},
	{"饰品", "首饰", "配饰", "jewel"},
	{"姿势", "动作", "pose"},
	{"道具", "手持", "prop"},
	{"场景", "背景", "scene"},
	{"脸型", "脸廓", "shape"},
}

func dollRaw(d dollSpec) [dollFieldCount]int {
	return [dollFieldCount]int{
		d.Gender, d.Race, d.Build, d.Skin, d.Hair, d.Color, d.Eye,
		d.Face, d.Outfit, d.Dye, d.Jewel, d.Pose, d.Prop, d.Scene, d.Shape,
	}
}

func dollFromRaw(v [dollFieldCount]int) dollSpec {
	return dollSpec{
		Gender: v[0], Race: v[1], Build: v[2], Skin: v[3],
		Hair: v[4], Color: v[5], Eye: v[6], Face: v[7],
		Outfit: v[8], Dye: v[9], Jewel: v[10], Pose: v[11],
		Prop: v[12], Scene: v[13], Shape: v[14],
	}
}

func dollNormalize(d dollSpec) dollSpec {
	v := dollRaw(d)
	for i := range v {
		n := len(snowChoices[i])
		if v[i] < 0 {
			v[i] = 0
		} else if v[i] >= n {
			v[i] = n - 1
		}
	}
	out := dollFromRaw(v)
	if d.Tint >= 0 && d.Tint < len(snowTints) {
		out.Tint = d.Tint
	}
	return out
}

func dollBase36(v uint64, width int) string {
	out := make([]byte, width)
	for i := width - 1; i >= 0; i-- {
		out[i] = dollAlphabet[v%36]
		v /= 36
	}
	return string(out)
}

func dollParseBase36(s string) (uint64, bool) {
	if s == "" {
		return 0, false
	}
	var v uint64
	for i := 0; i < len(s); i++ {
		ch := s[i]
		var digit byte
		switch {
		case ch >= '0' && ch <= '9':
			digit = ch - '0'
		case ch >= 'A' && ch <= 'Z':
			digit = ch - 'A' + 10
		case ch >= 'a' && ch <= 'z':
			digit = ch - 'a' + 10
		default:
			return 0, false
		}
		if v > (^uint64(0)-uint64(digit))/36 {
			return 0, false
		}
		v = v*36 + uint64(digit)
	}
	return v, true
}

func dollChecksum(payload string) string {
	n := seed("doll-code-v1", dollCodeVersion, payload) % dollChecksumBase
	return dollBase36(n, 4)
}

func dollEncode(d dollSpec) string {
	d = dollNormalize(d)
	v := dollRaw(d)
	if d.Hair >= 8 || d.Outfit >= 8 || d.Jewel >= 8 || d.Tint != 0 {
		var b strings.Builder
		for _, x := range v {
			b.WriteByte(dollAlphabet[x])
		}
		b.WriteByte(dollAlphabet[d.Tint])
		return "D3-" + b.String() + "-" + dollChecksum("D3"+b.String())
	}
	version, fields := dollCodeVersion, dollLegacyFieldCount
	if v[14] != 0 {
		version, fields = dollShapeCodeVersion, dollFieldCount
	}
	var n uint64
	for i := 0; i < fields; i++ {
		n = n*uint64(len(dollOptionNames[i])) + uint64(v[i])
	}
	width := 7
	if version == dollShapeCodeVersion {
		width = 8
	}
	payload := dollBase36(n, width)
	return version + "-" + payload + "-" + dollChecksum(payload)
}

func dollDecode(code string) (dollSpec, bool) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if len(code) == 24 && strings.HasPrefix(code, "D3-") && code[19] == '-' && dollChecksum("D3"+code[3:19]) == code[20:] {
		var v [dollFieldCount]int
		for i := range v {
			v[i] = strings.IndexByte(dollAlphabet, code[3+i])
			if v[i] < 0 || v[i] >= len(snowChoices[i]) {
				return dollSpec{}, false
			}
		}
		d := dollFromRaw(v)
		d.Tint = strings.IndexByte(dollAlphabet, code[18])
		return d, dollEncode(d) == code
	}
	fields := dollFieldCount
	var payload, check string
	switch {
	case len(code) == dollCodeLen && strings.HasPrefix(code, dollCodeVersion+"-") && code[10] == '-':
		fields = dollLegacyFieldCount
		payload, check = code[3:10], code[11:15]
	case len(code) == dollShapeCodeLen && strings.HasPrefix(code, dollShapeCodeVersion+"-") && code[11] == '-':
		fields = dollFieldCount
		payload, check = code[3:11], code[12:16]
	default:
		return dollSpec{}, false
	}
	if dollChecksum(payload) != check {
		return dollSpec{}, false
	}
	n, ok := dollParseBase36(payload)
	if !ok {
		return dollSpec{}, false
	}
	var v [dollFieldCount]int
	for i := fields - 1; i >= 0; i-- {
		base := uint64(len(dollOptionNames[i]))
		v[i] = int(n % base)
		n /= base
	}
	if n != 0 {
		return dollSpec{}, false
	}
	return dollFromRaw(v), true
}

func dollNames(d dollSpec) []string {
	d = dollNormalize(d)
	v := dollRaw(d)
	out := make([]string, dollFieldCount)
	for i := range out {
		out[i] = snowChoices[i][v[i]]
	}
	if d.Tint != 0 {
		out = append(out, snowTints[d.Tint])
	}
	return out
}

type dollUserState struct {
	LastWin string    `json:"w,omitempty"`
	Wins    int       `json:"n,omitempty"`
	Partner string    `json:"p,omitempty"`
	Private bool      `json:"x,omitempty"`
	Draft   string    `json:"d,omitempty"`
	Current string    `json:"c,omitempty"`
	Slots   [3]string `json:"s,omitempty"`
}

type dollStoreState struct {
	Version int                      `json:"v"`
	Users   map[string]dollUserState `json:"u,omitempty"`
}

func dollUserKey(user string) string {
	sum := sha256.Sum256([]byte("doll-user-v1\x00" + user))
	return hex.EncodeToString(sum[:16])
}

func dollValidUserKey(key string) bool {
	if len(key) != 32 {
		return false
	}
	for i := 0; i < len(key); i++ {
		ch := key[i]
		if (ch < '0' || ch > '9') && (ch < 'a' || ch > 'f') {
			return false
		}
	}
	return true
}

func dollCleanCode(code string) string {
	d, ok := dollDecode(code)
	if !ok {
		return ""
	}
	return dollEncode(d)
}

func dollCleanUser(u dollUserState) dollUserState {
	out := dollUserState{
		Draft:   dollCleanCode(u.Draft),
		Current: dollCleanCode(u.Current),
	}
	out.Private = u.Private
	if len(u.LastWin) == 10 && u.Wins > 0 {
		out.LastWin = u.LastWin
		out.Wins = u.Wins
	}
	if dollValidUserKey(u.Partner) {
		out.Partner = u.Partner
	}
	for i := range out.Slots {
		out.Slots[i] = dollCleanCode(u.Slots[i])
	}
	return out
}

func dollUserEmpty(u dollUserState) bool {
	return !u.Private && u.Partner == "" && u.Draft == "" && u.Current == "" &&
		u.Slots[0] == "" && u.Slots[1] == "" && u.Slots[2] == ""
}

func dollReadStore(raw []byte) dollStoreState {
	out := dollStoreState{Version: 1, Users: make(map[string]dollUserState)}
	if len(raw) == 0 || strings.TrimSpace(string(raw)) == "null" {
		return out
	}
	var in dollStoreState
	if json.Unmarshal(raw, &in) != nil || in.Version != 1 {
		return out
	}
	for key, value := range in.Users {
		if !dollValidUserKey(key) {
			continue
		}
		clean := dollCleanUser(value)
		if !dollUserEmpty(clean) {
			out.Users[key] = clean
		}
	}
	return out
}

func dollSetUser(st *dollStoreState, key string, u dollUserState) bool {
	if st.Version != 1 {
		st.Version = 1
	}
	u = dollCleanUser(u)
	if dollUserEmpty(u) {
		delete(st.Users, key)
		return true
	}
	if st.Users == nil {
		st.Users = make(map[string]dollUserState)
	}
	if _, exists := st.Users[key]; exists {
		st.Users[key] = u
		return true
	}
	if len(st.Users) >= dollMaxUsers {
		return false
	}
	st.Users[key] = u
	return true
}

func dollDraft(u dollUserState) dollSpec {
	d, ok := dollDecode(u.Draft)
	if ok {
		return d
	}
	return dollSpec{}
}

func dollWorn(u dollUserState) (dollSpec, bool) {
	d, ok := dollDecode(u.Current)
	return d, ok
}

func dollCurrent(raw json.RawMessage, user string) (dollSpec, bool) {
	st := dollReadStore(raw)
	u, ok := st.Users[dollUserKey(user)]
	if !ok {
		return dollSpec{}, false
	}
	return dollWorn(u)
}

func dollRandom(in Input, base dollSpec) dollSpec {
	stamp := arcadeNow(in.Now).UnixNano()
	r := seed("doll-random-v1", in.User, strconv.FormatInt(stamp, 10),
		in.Bot, in.Chat, in.Key, in.Args, dollEncode(base))
	if r == 0 {
		r = 0x9e3779b97f4a7c15
	}
	v := dollRaw(dollSpec{})
	for i := range v {
		r ^= r >> 12
		r ^= r << 25
		r ^= r >> 27
		v[i] = int((r * 2685821657736338717) % uint64(len(snowChoices[i])))
	}
	d := dollFromRaw(v)
	if d == dollNormalize(base) {
		v[0] = (v[0] + 1) % len(snowChoices[0])
		d = dollFromRaw(v)
	}
	return d
}

func dollFieldIndex(token string) int {
	token = strings.ToLower(strings.TrimSpace(token))
	for i := range dollFieldAliases {
		for _, alias := range dollFieldAliases[i] {
			if strings.ToLower(alias) == token {
				return i
			}
		}
	}
	return -1
}

func dollValueIndex(field int, token string) int {
	token = strings.TrimSpace(token)
	for i, name := range snowChoices[field] {
		if name == token {
			return i
		}
	}
	n, err := strconv.Atoi(token)
	if err == nil && n >= 0 && n < len(snowChoices[field]) {
		return n
	}
	return -1
}

func dollTokens(raw string) []string {
	return strings.FieldsFunc(raw, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(",，;；、|/", r)
	})
}

func dollPrefixField(token string) (int, int) {
	lower := strings.ToLower(token)
	bestField, bestValue, bestLen := -1, -1, 0
	for field := range dollFieldAliases {
		for _, alias := range dollFieldAliases[field] {
			lowAlias := strings.ToLower(alias)
			if len(lowAlias) >= len(lower) || len(lowAlias) <= bestLen ||
				!strings.HasPrefix(lower, lowAlias) {
				continue
			}
			rest := token[len(alias):]
			if value := dollValueIndex(field, rest); value >= 0 {
				bestField, bestValue, bestLen = field, value, len(lowAlias)
			}
		}
	}
	return bestField, bestValue
}

func dollConsumeValue(tokens []string, pos int) (string, int) {
	if pos >= len(tokens) {
		return "", pos
	}
	tok := tokens[pos]
	if tok == "=" || tok == ":" {
		return dollConsumeValue(tokens, pos+1)
	}
	if len(tok) > 1 && (tok[0] == '=' || tok[0] == ':') {
		return strings.TrimSpace(tok[1:]), pos + 1
	}
	return tok, pos + 1
}

func dollApplyFields(cur dollSpec, raw string) (dollSpec, string) {
	raw = strings.NewReplacer("＝", "=", "：", ":").Replace(raw)
	tokens := dollTokens(raw)
	if len(tokens) == 0 {
		return cur, "请输入字段或选项。\n下一步：发送 #捏人 选项 查看可用内容。"
	}
	tint := cur.Tint
	v := dollRaw(dollNormalize(cur))
	bad := func(tok string) (dollSpec, string) {
		return cur, "无法识别“" + tok + "”。\n下一步：发送 #捏人 选项 查看字段与取值。"
	}
	for i := 0; i < len(tokens); {
		tok := strings.TrimSpace(tokens[i])
		if tok == "" {
			i++
			continue
		}
		if strings.HasPrefix(tok, "饰色") {
			value := strings.TrimLeft(strings.TrimPrefix(tok, "饰色"), "=:")
			i++
			if value == "" {
				value, i = dollConsumeValue(tokens, i)
			}
			tint = -1
			for j, name := range snowTints {
				if name == value || strconv.Itoa(j) == value {
					tint = j
					break
				}
			}
			if tint < 0 {
				return bad(tok)
			}
			continue
		}
		if idx := strings.IndexAny(tok, "=:"); idx >= 0 {
			key, value := strings.TrimSpace(tok[:idx]), strings.TrimSpace(tok[idx+1:])
			field := dollFieldIndex(key)
			if field < 0 {
				return bad(tok)
			}
			if value == "" {
				value, i = dollConsumeValue(tokens, i+1)
				if value == "" {
					return bad(tok)
				}
			} else {
				i++
			}
			valueIndex := dollValueIndex(field, value)
			if valueIndex < 0 {
				return bad(value)
			}
			v[field] = valueIndex
			continue
		}
		if field := dollFieldIndex(tok); field >= 0 {
			value, next := dollConsumeValue(tokens, i+1)
			if value == "" {
				return bad(tok)
			}
			valueIndex := dollValueIndex(field, value)
			if valueIndex < 0 {
				return bad(value)
			}
			v[field] = valueIndex
			i = next
			continue
		}
		if field, value := dollPrefixField(tok); field >= 0 {
			v[field] = value
			i++
			continue
		}
		matched := -1
		for field := range snowChoices {
			if dollValueIndex(field, tok) >= 0 {
				matched = field
				break
			}
		}
		if matched < 0 {
			return bad(tok)
		}
		v[matched] = dollValueIndex(matched, tok)
		i++
	}
	next := dollFromRaw(v)
	next.Tint = tint
	return next, ""
}

func dollOptionsText() string {
	var b strings.Builder
	b.WriteString("潮汐衣橱选项\n")
	for i, name := range dollFieldNames {
		b.WriteString(name)
		b.WriteString("：")
		for j, option := range snowChoices[i] {
			if j > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(strconv.Itoa(j))
			b.WriteString(option)
		}
		b.WriteByte('\n')
	}
	b.WriteString("饰色：" + strings.Join(snowTints, " ") + "\n")
	b.WriteString("用法：#捏人 性别=女 长发 樱粉，或 #捏人 导入 外观码")
	return b.String()
}

func dollHelpText() string {
	return strings.Join([]string{
		"绵雪 · 潮汐衣橱",
		"#捏人 云髻 唐风襦裙 蝶钗：试穿整套搭配",
		"#捏人 饰色=海绿：单独给饰品染色",
		"#捏人：查看草稿",
		"#捏人 猫糖：试穿樱粉猫灵学院装",
		"#捏人 奶樱：试穿樱粉波波学院装",
		"#捏人 搭配：本群每日主题，#捏人 套装 9 试穿",
		"#捏人 棉糖：旧版草稿预览",
		"#角色卡 互动：绑定搭档、碰拳与隐私设置",
		"#捏人 拍照：绵雪姿势与双人合照",
		"#捏人 星屑：精装查看当前草稿",
		"#捏人 随机：随机换装并自动存草稿",
		"#捏人 选项：查看字段与取值",
		"#捏人 性别=女 长发 樱粉：修改多项",
		"#捏人 导入 外观码：支持 D1、D2 和 D3",
		"#捏人 使用：把草稿设为当前",
		"#捏人 保存 1-3：存入槽位并穿上",
		"#捏人 切换 1-3：载入槽位并穿上",
		"#角色卡：查看当前角色卡",
	}, "\n")
}

func dollSplitHead(args string) (string, string) {
	args = strings.TrimSpace(args)
	for i, r := range args {
		if unicode.IsSpace(r) {
			return args[:i], strings.TrimSpace(args[i:])
		}
	}
	return args, ""
}

func dollSlotIndex(rest string) (int, bool) {
	rest = strings.TrimSpace(rest)
	if len(rest) != 1 || rest[0] < '1' || rest[0] > '3' {
		return 0, false
	}
	return int(rest[0] - '1'), true
}

func dollCardResult(d dollSpec, st dollStoreState, note string) Result {
	code := dollEncode(d)
	text := note + "\n" + strings.Join(dollNames(d), "·") +
		"\n外观码：" + code +
		"\n下一步：发送 #捏人 选项 查看字段，或 #捏人 使用 设为当前。\n#角色卡 互动 · 同群碰拳与绑定"
	return Result{Text: text, PNG: snowCard(d), State: st}
}

func dollFullResult() Result {
	return Result{Text: dollFullText}
}

func dollAtCapacity(st dollStoreState, key string) bool {
	_, exists := st.Users[key]
	return !exists && len(st.Users) >= dollMaxUsers
}

func doll(in Input) Result {
	args := strings.TrimSpace(in.Args)
	cmd := strings.TrimLeft(strings.TrimSpace(in.Command), "#/")
	if head, rest := dollSplitHead(cmd); head != "" && rest != "" && args == "" {
		cmd, args = head, rest
	}
	st := dollReadStore(in.State)
	key := dollUserKey(in.User)
	u := st.Users[key]
	draft := dollDraft(u)

	if res, ok := dollSocial(in, cmd, args, st, key, u); ok {
		return res
	}
	if cmd == "角色卡" {
		if dollAtCapacity(st, key) {
			return dollFullResult()
		}
		if worn, ok := dollWorn(u); ok {
			return dollCardResult(worn, st, "绵雪 · 当前装扮")
		}
		if u.Draft == "" {
			u.Draft = dollEncode(draft)
			if !dollSetUser(&st, key, u) {
				return dollFullResult()
			}
		}
		return dollCardResult(draft, st, "绵雪 · 当前草稿")
	}

	head, rest := dollSplitHead(args)
	if head == "" {
		if u.Draft == "" {
			u.Draft = dollEncode(draft)
			if !dollSetUser(&st, key, u) {
				return dollFullResult()
			}
		}
		return dollCardResult(draft, st, "绵雪 · 当前草稿")
	}
	if head == "搭配" || head == "套装" {
		return snowTheme(in, head, rest, st, key, u)
	}
	if head == "帮助" || head == "help" {
		return Result{Text: dollHelpText()}
	}
	if head == "选项" || head == "options" {
		return Result{Text: dollOptionsText()}
	}
	if head == "棉糖" && rest == "" {
		return Result{Text: "棉糖 · 草稿预览", PNG: cottonCard(snowLegacy(draft))}
	}
	if head == "拍照" {
		return snowPhoto(draft, rest)
	}
	if head == "星屑" {
		if rest != "" {
			return Result{Text: "用法：#捏人 星屑"}
		}
		code := dollEncode(draft)
		text := "潮汐衣橱 · 星屑精装草稿\n" + strings.Join(dollNames(draft), "·") +
			"\n外观码：" + code +
			"\n下一步：发送 #捏人 选项 查看字段，或 #捏人 使用 设为当前。"
		return Result{Text: text, PNG: dollCard(snowLegacy(draft))}
	}
	if dollAtCapacity(st, key) {
		return dollFullResult()
	}
	if head == "猫糖" || head == "奶樱" {
		if rest != "" {
			return Result{Text: "用法：#捏人 " + head}
		}
		next := dollSpec{0, 1, 0, 0, 0, 3, 0, 0, 1, 7, 0, 0, 0, 0, 0, 0}
		if head == "奶樱" {
			next = dollSpec{0, 0, 0, 0, 4, 3, 0, 0, 1, 6, 1, 0, 0, 0, 0, 0}
		}
		u.Draft = dollEncode(next)
		if !dollSetUser(&st, key, u) {
			return dollFullResult()
		}
		return dollCardResult(next, st, "潮汐衣橱 · 已试穿「"+head+"」预设到草稿")
	}
	if head == "随机" || head == "random" {
		next := dollRandom(in, draft)
		u.Draft = dollEncode(next)
		if !dollSetUser(&st, key, u) {
			return dollFullResult()
		}
		return dollCardResult(next, st, "潮汐衣橱 · 随机草稿已自动保存")
	}
	if strings.HasPrefix(args, "导入") || head == "import" {
		code := strings.TrimSpace(strings.TrimPrefix(args, "导入"))
		if head == "import" {
			code = rest
		}
		next, ok := dollDecode(code)
		if !ok {
			return Result{Text: "外观码无效或校验失败。\n下一步：核对完整外观码后发送 #捏人 导入 外观码。"}
		}
		u.Draft = dollEncode(next)
		if !dollSetUser(&st, key, u) {
			return dollFullResult()
		}
		return dollCardResult(next, st, "潮汐衣橱 · 已导入草稿")
	}
	if head == "使用" || head == "use" {
		if rest != "" {
			return Result{Text: "用法：#捏人 使用"}
		}
		code := dollEncode(draft)
		u.Draft = code
		u.Current = code
		if !dollSetUser(&st, key, u) {
			return dollFullResult()
		}
		return dollCardResult(draft, st, "潮汐衣橱 · 已设为当前")
	}
	if strings.HasPrefix(args, "保存") || head == "save" {
		slotText := strings.TrimSpace(strings.TrimPrefix(args, "保存"))
		if head == "save" {
			slotText = rest
		}
		slot, ok := dollSlotIndex(slotText)
		if !ok {
			return Result{Text: "槽位须为 1-3。\n下一步：发送 #捏人 保存 1。"}
		}
		code := dollEncode(draft)
		u.Draft = code
		u.Slots[slot] = code
		u.Current = code
		if !dollSetUser(&st, key, u) {
			return dollFullResult()
		}
		note := "潮汐衣橱 · 已保存并穿上槽位 " + strconv.Itoa(slot+1)
		return dollCardResult(draft, st, note)
	}
	if strings.HasPrefix(args, "切换") || head == "switch" {
		slotText := strings.TrimSpace(strings.TrimPrefix(args, "切换"))
		if head == "switch" {
			slotText = rest
		}
		slot, ok := dollSlotIndex(slotText)
		if !ok {
			return Result{Text: "槽位须为 1-3。\n下一步：发送 #捏人 切换 1。"}
		}
		code := dollCleanCode(u.Slots[slot])
		next, valid := dollDecode(code)
		if !valid {
			return Result{Text: "槽位 " + strconv.Itoa(slot+1) +
				" 为空。\n下一步：先发送 #捏人 保存 " + strconv.Itoa(slot+1) + "。"}
		}
		u.Draft = code
		u.Current = code
		if !dollSetUser(&st, key, u) {
			return dollFullResult()
		}
		note := "潮汐衣橱 · 已切换并穿上槽位 " + strconv.Itoa(slot+1)
		return dollCardResult(next, st, note)
	}

	next, message := dollApplyFields(draft, args)
	if message != "" {
		return Result{Text: message}
	}
	u.Draft = dollEncode(next)
	if !dollSetUser(&st, key, u) {
		return dollFullResult()
	}
	return dollCardResult(next, st, "潮汐衣橱 · 已自动保存草稿")
}
