package arcade

import (
	"context"
	crand "crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"lilith-bot/internal/store"
)

const (
	previewTrialUser    = "preview-train-trial-fixed-user"
	previewTrialDefault = "123"
	previewTrialMaxStep = 10
	previewMaxTextBytes = 1599
	previewBadQueryText = "预览只接受 # 开头的普通玩家查询。\n下一步：发送 #游乐场 查看可用玩法。"
	previewDeniedText   = "预览只读，写操作不会执行。\n下一步：发送 #游戏帮助 查看可用查询，或直接进入游戏操作。"
	previewNilNote      = "【排练室】未连接真实存档，以下为静态示例。"
	previewNilImageNote = "【排练室】未连接真实存档，以下仅为演示出图。"
	previewNilFoodNote  = "【排练室】未连接真实存档，以下仅为菜谱演示。"
)

// Preview is the read-only rehearsal entry with no event key.
func Preview(ctx context.Context, db *store.Store, disabled []string, bot, chat, user, query string, now time.Time) (Result, error) {
	return PreviewWithKey(ctx, db, disabled, bot, chat, user, "", query, now)
}

// PreviewWithKey shares the read-only path and passes key to image renders.
func PreviewWithKey(ctx context.Context, db *store.Store, disabled []string, bot, chat, user, key, query string, now time.Time) (Result, error) {
	return previewRun(ctx, db, disabled, bot, chat, user, key, query, now)
}

func previewRun(ctx context.Context, db *store.Store, disabled []string, bot, chat, user, key, query string, now time.Time) (Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	trimmed := strings.TrimSpace(query)
	if len(query) > arcadeMaxInputBytes {
		return previewClean(Result{Text: arcadeTooLongText}, ""), nil
	}
	if !strings.HasPrefix(trimmed, "#") {
		return previewClean(Result{Text: previewBadQueryText}, ""), nil
	}
	command, args, ok := arcadeParse(trimmed)
	if !ok {
		return previewClean(Result{Text: arcadeUnknownText}, ""), nil
	}
	if len(args) > arcadeMaxArgsBytes {
		return previewClean(Result{Text: arcadeArgsLongText}, ""), nil
	}
	blocked := arcadeParseDisabled(disabled)
	if command == arcadeMenuCommand || command == arcadeHelpCommand {
		return previewMenuHelp(blocked, command, args, db), nil
	}
	mod, found := arcadeFindCommand(command)
	if !found {
		return previewClean(Result{Text: arcadeUnknownText}, ""), nil
	}
	if arcadeModuleBlocked(blocked, mod) {
		return previewClean(Result{Text: arcadeModuleDisabled(mod)}, ""), nil
	}
	return previewDispatch(ctx, db, blocked, mod, command, args, bot, chat, user, key, now)
}

func previewMenuHelp(blocked arcadeDisabledSet, command, args string, db *store.Store) Result {
	if blocked.all {
		return previewClean(Result{Text: arcadePausedText}, "")
	}
	note := ""
	if db == nil {
		note = previewNilNote
	}
	if command == arcadeMenuCommand {
		if args != "" {
			return previewClean(Result{Text: arcadeMenuExtra}, note)
		}
		mods := arcadeEnabledModules(blocked)
		if len(mods) == 0 {
			return previewClean(Result{Text: arcadePausedText}, "")
		}
		return previewClean(Result{Text: arcadeMenuText(mods)}, note)
	}
	if args == "" {
		mods := arcadeEnabledModules(blocked)
		if len(mods) == 0 {
			return previewClean(Result{Text: arcadePausedText}, "")
		}
		return previewClean(Result{Text: arcadeHelpOverview(mods)}, note)
	}
	mod, found := arcadeFindModule(args)
	if !found {
		return previewClean(Result{Text: arcadeHelpUnknown}, note)
	}
	if arcadeModuleBlocked(blocked, mod) {
		return previewClean(Result{Text: arcadeModuleDisabled(mod)}, "")
	}
	return previewClean(Result{Text: arcadeHelpDetail(mod)}, note)
}

func previewLoadState(ctx context.Context, db *store.Store, mod arcadeModule, bot, chat string) (json.RawMessage, error) {
	if db == nil {
		return nil, nil
	}
	env, err := arcadeLoadEnvelope(ctx, db, arcadeStateKey(mod.ID, bot, chat))
	if err != nil {
		return nil, err
	}
	if len(env.State) == 0 {
		return nil, nil
	}
	return append(json.RawMessage(nil), env.State...), nil
}

func previewInvoke(ctx context.Context, mod arcadeModule, in Input) (Result, error) {
	res, err := arcadeInvoke(ctx, mod, in)
	if err != nil {
		return Result{}, err
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	return previewClean(res, ""), nil
}

func previewClean(res Result, note string) Result {
	if len(res.PNG) > arcadeMaxPNGSize {
		res.PNG = nil
		res.Text = "生成图片超过大小上限，预览未返回。\n下一步：缩短短语或改用其他只读查询。"
	}
	text := strings.TrimSpace(strings.ToValidUTF8(res.Text, ""))
	if text == "" {
		if len(res.PNG) > 0 {
			text = arcadeImageReply
		} else {
			text = arcadeEmptyReply
		}
	}
	note = strings.TrimSpace(note)
	if note != "" {
		budget := previewMaxTextBytes - len(note) - 1
		if budget < 0 {
			note = previewTrimText(note, previewMaxTextBytes)
			budget = 0
		}
		if len(text) > budget {
			text = previewTrimText(text, budget)
		}
		if text == "" {
			text = note
		} else {
			text = note + "\n" + text
		}
	} else if len(text) > previewMaxTextBytes {
		text = previewTrimText(text, previewMaxTextBytes)
	}
	return Result{Text: text, PNG: res.PNG}
}

func previewTrimText(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	text = strings.ToValidUTF8(text, "")
	if len(text) <= limit {
		return text
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return strings.TrimRight(text[:cut], " \t\r\n")
}

type previewAccess int

const (
	previewDeny previewAccess = iota
	previewReadState
	previewStaticRule
)

func previewHasWord(word string, choices ...string) bool {
	for _, choice := range choices {
		if word == choice {
			return true
		}
	}
	return false
}

func previewDispatch(ctx context.Context, db *store.Store, blocked arcadeDisabledSet, mod arcadeModule, command, args, bot, chat, user, key string, now time.Time) (Result, error) {
	in := Input{
		Command: command, Args: strings.TrimSpace(args),
		Bot: bot, Chat: chat, User: user,
		Now: arcadeNow(now),
	}
	if mod.ID == "harbor" || mod.ID == "night" {
		in = dollResolveInput(ctx, db, blocked, in)
	}
	fields := strings.Fields(args)
	switch command {
	case "街报":
		return previewGazette(ctx, db, blocked, mod, in, fields)
	case "末班车":
		return previewTrain(ctx, db, mod, in, fields)
	case "星图", "像素岛":
		return previewSky(ctx, db, mod, in, key)
	case "冰箱":
		res, err := previewInvoke(ctx, mod, in)
		if err != nil {
			return Result{}, err
		}
		if db == nil {
			return previewClean(res, previewNilFoodNote), nil
		}
		return res, nil
	case "街景":
		if len(fields) != 0 {
			return previewClean(Result{Text: previewDeniedText}, ""), nil
		}
		return previewStreet(ctx, db, mod, in, key)
	case "鱼缸", "鱼谱":
		if len(fields) != 0 {
			return previewClean(Result{Text: previewDeniedText}, ""), nil
		}
		return previewRunRead(ctx, db, mod, in)
	}
	switch previewWhitelist(command, fields) {
	case previewReadState:
		return previewRunRead(ctx, db, mod, in)
	case previewStaticRule:
		return previewRunStatic(ctx, db, mod, in)
	default:
		return previewClean(Result{Text: previewDeniedText}, ""), nil
	}
}

func previewWhitelist(command string, fields []string) previewAccess {
	word := ""
	if len(fields) > 0 {
		word = fields[0]
	}
	switch command {
	case "深潜":
		if len(fields) == 1 && previewHasWord(word, "状态", "查看", "情况", "st") {
			return previewReadState
		}
		if len(fields) == 1 && previewHasWord(word, "帮助", "说明", "玩法", "help", "?") {
			return previewStaticRule
		}
	case "破译":
		if len(fields) == 0 {
			return previewReadState
		}
		if len(fields) == 1 && previewHasWord(word, "规则", "帮助") {
			return previewStaticRule
		}
	case "剧场":
		if len(fields) == 0 {
			return previewReadState
		}
	case "擂台":
		if len(fields) == 1 && previewHasWord(word, "状态", "查看", "看") {
			return previewReadState
		}
		if len(fields) == 1 && previewHasWord(word, "规则", "帮助", "玩法", "?") {
			return previewStaticRule
		}
	case "碰运气":
		if len(fields) == 1 && previewHasWord(word, "状态", "查看", "榜", "排行", "榜单", "成绩") {
			return previewReadState
		}
		if len(fields) == 1 && previewHasWord(word, "规则", "帮助", "玩法", "?") {
			return previewStaticRule
		}
	case "灯阵":
		if len(fields) == 0 {
			return previewReadState
		}
		if len(fields) == 1 && previewHasWord(word, "规则", "帮助") {
			return previewStaticRule
		}
	case "凑局":
		if len(fields) == 1 && word == "统计" {
			return previewReadState
		}
		if len(fields) == 0 || (len(fields) == 1 && previewHasWord(word, "帮助", "说明", "怎么玩")) {
			return previewStaticRule
		}
	case "猫旅":
		if len(fields) == 0 || (len(fields) == 1 && word == "查看") {
			return previewReadState
		}
	case "旅册":
		if len(fields) == 0 || (len(fields) == 1 && word == "翻收藏") {
			return previewReadState
		}
	case "造街":
		if len(fields) == 1 && word == "状态" {
			return previewReadState
		}
		if len(fields) == 0 || (len(fields) == 1 && previewHasWord(word, "帮助", "玩法")) {
			return previewStaticRule
		}
	case "雾港":
		if len(fields) == 0 {
			return previewReadState
		}
		if len(fields) == 1 && previewHasWord(word, "档案", "地图", "身份卡", "回顾", "继续") {
			return previewReadState
		}
		if len(fields) == 1 && previewHasWord(word, "教学", "帮助") {
			return previewStaticRule
		}
	case "身份卡", "雾港地图", "继续":
		if len(fields) == 0 {
			return previewReadState
		}
	case "捏人":
		if len(fields) == 0 {
			return previewReadState
		}
		if len(fields) == 1 && previewHasWord(word, "选项", "options", "帮助", "help") {
			return previewStaticRule
		}
	case "角色卡":
		if len(fields) == 0 {
			return previewReadState
		}
	case "团况":
		if len(fields) == 0 {
			return previewReadState
		}
	case "跑团":
		if len(fields) == 0 || (len(fields) == 1 && previewHasWord(word, "状态", "战报")) {
			return previewReadState
		}
		if len(fields) == 1 && previewHasWord(word, "教学", "帮助") {
			return previewStaticRule
		}
	case "片单":
		if len(fields) == 0 {
			return previewReadState
		}
		if len(fields) == 1 && len(word) == 1 && word[0] >= '1' && word[0] <= '6' {
			return previewReadState
		}
	}
	return previewDeny
}

func previewRunRead(ctx context.Context, db *store.Store, mod arcadeModule, in Input) (Result, error) {
	raw, err := previewLoadState(ctx, db, mod, in.Bot, in.Chat)
	if err != nil {
		return Result{}, err
	}
	in.State = raw
	res, err := previewInvoke(ctx, mod, in)
	if err != nil {
		return Result{}, err
	}
	if db == nil {
		return previewClean(res, previewNilNote), nil
	}
	return res, nil
}

func previewRunStatic(ctx context.Context, db *store.Store, mod arcadeModule, in Input) (Result, error) {
	in.State = nil
	res, err := previewInvoke(ctx, mod, in)
	if err != nil {
		return Result{}, err
	}
	if db == nil {
		return previewClean(res, previewNilNote), nil
	}
	return res, nil
}

func previewGazette(ctx context.Context, db *store.Store, blocked arcadeDisabledSet, mod arcadeModule, in Input, fields []string) (Result, error) {
	if len(fields) != 0 {
		return previewClean(Result{Text: previewDeniedText}, ""), nil
	}
	if db == nil {
		res, err := previewInvoke(ctx, mod, in)
		if err != nil {
			return Result{}, err
		}
		return previewClean(res, previewNilNote), nil
	}
	res, err := arcadeGazette(ctx, db, blocked, in)
	if err != nil {
		return Result{}, err
	}
	return previewClean(res, ""), nil
}

func previewTrain(ctx context.Context, db *store.Store, mod arcadeModule, in Input, fields []string) (Result, error) {
	word := ""
	if len(fields) > 0 {
		word = fields[0]
	}
	if len(fields) == 0 || (len(fields) == 1 && previewHasWord(word, "状态", "票夹", "图鉴")) {
		return previewRunRead(ctx, db, mod, in)
	}
	if len(fields) == 1 && word == "帮助" {
		return previewRunStatic(ctx, db, mod, in)
	}
	if len(fields) >= 1 && word == "试跑" {
		seq, ok := previewTrialSequence(fields[1:])
		if !ok {
			return previewClean(Result{Text: "试跑只接受 1 到 3 组成的 1 至 10 位顺序，如 #末班车 试跑 123。\n下一步：修正顺序后再试；试跑不会影响实局。"}, ""), nil
		}
		return previewTrainTrial(ctx, mod, in.Bot, in.Chat, in.Now, seq)
	}
	return previewClean(Result{Text: previewDeniedText}, ""), nil
}

func previewTrialSequence(tail []string) (string, bool) {
	if len(tail) == 0 {
		return previewTrialDefault, true
	}
	if len(tail) != 1 {
		return "", false
	}
	seq := tail[0]
	if len(seq) < 1 || len(seq) > previewTrialMaxStep {
		return "", false
	}
	for _, r := range seq {
		if r < '1' || r > '3' {
			return "", false
		}
	}
	return seq, true
}

func previewTrainTrial(ctx context.Context, mod arcadeModule, bot, chat string, now time.Time, seq string) (Result, error) {
	base := Input{
		Command: "末班车", Args: "每日",
		Bot: bot, Chat: chat, User: previewTrialUser,
		Now: arcadeNow(now),
	}
	res, err := arcadeInvoke(ctx, mod, base)
	if err != nil {
		return Result{}, err
	}
	raw, err := previewStateBytes(res.State)
	if err != nil {
		return Result{}, err
	}
	active := previewTrainActive(raw)
	lastText := res.Text
	steps := 0
	for _, step := range seq {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		if !active {
			break
		}
		next := base
		next.Args = string(step)
		next.State = append(json.RawMessage(nil), raw...)
		res, err = arcadeInvoke(ctx, mod, next)
		if err != nil {
			return Result{}, err
		}
		steps++
		lastText = res.Text
		raw, err = previewStateBytes(res.State)
		if err != nil {
			return Result{}, err
		}
		active = previewTrainActive(raw)
	}
	header := "【排练室·末班车试跑】今日同图｜顺序 " + seq +
		"｜仅按今日种子在内存模拟，不读取也不改动实局。"
	if steps < len(seq) {
		header += "\n模拟在第" + strconv.Itoa(steps) + "步后提前结束。"
	}
	suffix := "\n下一步：试跑不落盘；正式游玩请发送 #末班车 每日。"
	body := previewStripNext(lastText)
	budget := previewMaxTextBytes - len(header) - len(suffix) - 1
	if budget < 0 {
		budget = 0
	}
	if len(body) > budget {
		body = previewTrimText(body, budget)
	}
	text := header + "\n" + body + suffix
	return previewClean(Result{Text: text}, ""), nil
}

func previewStateBytes(value any) (json.RawMessage, error) {
	if value == nil {
		return nil, nil
	}
	if raw, ok := value.(json.RawMessage); ok {
		return append(json.RawMessage(nil), raw...), nil
	}
	raw, err := json.Marshal(value)
	return json.RawMessage(raw), err
}

func previewTrainActive(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var state trainState
	if err := json.Unmarshal(raw, &state); err != nil {
		return false
	}
	return state.Active != nil
}

func previewStripNext(text string) string {
	lines := strings.Split(strings.ToValidUTF8(text, ""), "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.Contains(line, "下一步：") || strings.HasPrefix(line, "不确定时发送") {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

func previewSky(ctx context.Context, db *store.Store, mod arcadeModule, in Input, key string) (Result, error) {
	renderKey := key
	if renderKey == "" {
		renderKey = previewNewKey()
	}
	in.Key = renderKey
	res, err := previewInvoke(ctx, mod, in)
	if err != nil {
		return Result{}, err
	}
	if db == nil {
		return previewClean(res, previewNilImageNote), nil
	}
	return res, nil
}

func previewNewKey() string {
	var raw [16]byte
	if _, err := crand.Read(raw[:]); err == nil {
		return hex.EncodeToString(raw[:])
	}
	sum := sha256.Sum256([]byte(strconv.FormatInt(time.Now().UnixNano(), 10)))
	return hex.EncodeToString(sum[:16])
}

func previewStreet(ctx context.Context, db *store.Store, mod arcadeModule, in Input, key string) (Result, error) {
	raw, err := previewLoadState(ctx, db, mod, in.Bot, in.Chat)
	if err != nil {
		return Result{}, err
	}
	if key == "" {
		key = previewNewKey()
	}
	in.Key = key
	in.State = raw
	res, err := previewInvoke(ctx, mod, in)
	if err != nil {
		return Result{}, err
	}
	if db == nil {
		return previewClean(res, previewNilImageNote), nil
	}
	return res, nil
}
