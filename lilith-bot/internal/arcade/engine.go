// Package arcade contains the lightweight in-bot games. The engine keeps the
// shared protocol independent from individual module implementations.
package arcade

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"hash/fnv"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"lilith-bot/internal/store"
)

type Input struct {
	GroupTarget                         GroupTarget
	Command, Args, Bot, Chat, User, Key string
	Now                                 time.Time
	State                               json.RawMessage
	HarborLinks                         int
	DollCode                            string
	DollOn                              bool
}

type Result struct {
	Text  string
	PNG   []byte
	State any
}

const (
	arcadeEnvelopeVersion = 1
	arcadeMaxInputBytes   = 2048
	arcadeMaxArgsBytes    = 512
	arcadeMaxOutputBytes  = 2048
	arcadeMaxStateBytes   = 96 << 10
	arcadeMaxEnvelopeSize = 128 << 10
	arcadeMaxPNGSize      = 1 << 20
	arcadeMaxReceipts     = 64
	arcadeMaxReceiptBytes = 48 << 10
	arcadeLockStripes     = 64
	arcadeRenderSlots     = 2
)

const (
	arcadePausedText = "游乐场暂停开放。\n下一步：稍后再发送 #游乐场 查看开放情况。"
	arcadeSecondText = "稍后再试。\n下一步：重新发送刚才的指令。"
	arcadeStoreOff   = "游戏存档暂时无法使用，本次操作未保存。\n下一步：稍后重新发送本次指令。"
	arcadeStateLarge = "进度数据超过上限，本次操作未保存。\n下一步：发送 #游乐场 查看可用玩法。"
	arcadeStateBad   = "进度数据无法保存，本次操作未保存。\n下一步：重新发送本次指令。"
	arcadePNGLarge   = "生成图片超过大小上限，本次操作未保存。\n下一步：发送 #游乐场 查看可用玩法。"
	arcadeReplyLarge = "回复内容超过长度上限，本次操作未保存。\n下一步：发送 #游戏帮助 查看简短用法。"
	arcadePanicText  = "玩法暂时卡住了，本次操作未保存。\n下一步：发送 #游乐场 重新选择。"
	arcadeEmptyReply = "没有新的结果。\n下一步：发送 #游戏帮助 查看用法。"
	arcadeImageReply = "图像已生成，可继续发送 #游乐场 查看其他玩法。"
)

type arcadeModule struct {
	ID          string
	Label       string
	Category    string
	Commands    []string
	Summary     string
	Usage       string
	Example     string
	RenderBound bool
	Run         func(Input) Result
}

type arcadeReceipt struct {
	Key       uint64 `json:"k"`
	Text      string `json:"t"`
	At        int64  `json:"a,omitempty"`
	PNGDigest string `json:"h,omitempty"`
}

type arcadeEnvelope struct {
	Version  int             `json:"v"`
	State    json.RawMessage `json:"s,omitempty"`
	Receipts []arcadeReceipt `json:"r,omitempty"`
}

var (
	arcadeLocks      [arcadeLockStripes]sync.Mutex
	arcadeRenderGate = make(chan struct{}, arcadeRenderSlots)
	arcadeErrTooBig  = errors.New("arcade envelope exceeds limit")
)

// seed returns a process-independent hash suitable for deterministic module
// state and anonymous naming. Length prefixes keep split boundaries distinct.
func seed(parts ...string) uint64 {
	h := fnv.New64a()
	for _, part := range parts {
		_, _ = h.Write([]byte(strconv.Itoa(len(part))))
		_, _ = h.Write([]byte{':'})
		_, _ = h.Write([]byte(part))
	}
	return h.Sum64()
}

var (
	arcadeAliasPrefix = []string{
		"青岚", "星河", "松间", "霜月", "云海", "琥珀", "白露", "墨羽",
		"竹影", "晚照", "春山", "秋水", "微雨", "晴川", "疏桐", "归舟",
		"听澜", "拾光", "清和", "远岫", "浮光", "朝雾", "暮云", "星野",
		"月白", "风清", "知夏", "岁寒", "长夜", "初晴", "浅川", "空山",
	}
	arcadeAliasScene = []string{
		"听潮", "观星", "行舟", "采诗", "守夜", "问路", "藏书", "织梦",
		"拾贝", "煮茶", "种花", "修琴", "刻印", "栽松", "追风", "望月",
		"载酒", "抚琴", "题诗", "寄雪", "寻灯", "布阵", "渡川", "登楼",
		"扫云", "引泉", "看海", "候月", "听雨", "临帖", "数星", "折柳",
	}
	arcadeAliasRole = []string{
		"客", "匠", "师", "友", "子", "翁", "生", "君",
		"者", "徒", "侣", "伴", "隐", "游", "吟", "书",
		"墨", "白", "青", "远", "归", "舟", "灯", "星",
		"月", "风", "云", "山", "川", "海", "林", "尘",
	}
)

// alias converts an internal user id into a stable anonymous Chinese name.
func alias(user string) string {
	n := seed("arcade-alias", user)
	prefix := arcadeAliasPrefix[(n>>0)%32]
	scene := arcadeAliasScene[(n>>17)%32]
	role := arcadeAliasRole[(n>>35)%32]
	return prefix + scene + role
}

func arcadeShanghai() *time.Location {
	return time.FixedZone("Asia/Shanghai", 8*60*60)
}

func arcadeNow(now time.Time) time.Time {
	if now.IsZero() {
		now = time.Now()
	}
	return now.In(arcadeShanghai())
}

func arcadeParse(text string) (command, args string, ok bool) {
	trimmed := strings.TrimSpace(text)
	if len(trimmed) < 2 || (trimmed[0] != '#' && trimmed[0] != '/') {
		return "", "", false
	}
	rest := trimmed[1:]
	first, _ := utf8.DecodeRuneInString(rest)
	if first == utf8.RuneError || unicode.IsSpace(first) {
		return "", "", false
	}
	cut := strings.IndexFunc(rest, unicode.IsSpace)
	if cut < 0 {
		return rest, "", true
	}
	return rest[:cut], strings.TrimSpace(rest[cut:]), true
}

func arcadeModuleCommands(mod arcadeModule, command string) bool {
	for _, candidate := range mod.Commands {
		if candidate == command {
			return true
		}
	}
	return false
}

func arcadeStateKey(moduleID, bot, chat string) string {
	return "arcade:v1:" + strconv.Itoa(len(moduleID)) + ":" + moduleID +
		":" + strconv.Itoa(len(bot)) + ":" + bot + ":" + chat
}

func arcadeSessionLock(moduleID, bot, chat string) *sync.Mutex {
	idx := seed("arcade-lock-v1", moduleID, bot, chat) % arcadeLockStripes
	return &arcadeLocks[idx]
}

func arcadeReceiptID(key string) uint64 {
	return seed("arcade-receipt-v1", key)
}

func arcadePNGDigest(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:16])
}

func arcadeValidPNGDigest(digest string) bool {
	if len(digest) != 32 || digest != strings.ToLower(digest) {
		return false
	}
	_, err := hex.DecodeString(digest)
	return err == nil
}

func arcadeRenderReplayCommand(command string) bool {
	switch strings.TrimSpace(command) {
	case "星图", "像素岛", "鱼缸", "街景", "雾港", "身份卡", "雾港地图", "捏人", "角色卡":
		return true
	default:
		return false
	}
}

func arcadeLoadEnvelope(ctx context.Context, db *store.Store, key string) (arcadeEnvelope, error) {
	env := arcadeEnvelope{Version: arcadeEnvelopeVersion}
	var raw []byte
	ok, err := db.GetKV(ctx, key, &raw)
	if err != nil {
		return env, err
	}
	if !ok || len(raw) == 0 || len(raw) > arcadeMaxEnvelopeSize {
		return env, nil
	}
	var decoded arcadeEnvelope
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded.Version != arcadeEnvelopeVersion {
		return env, nil
	}
	if len(decoded.State) > arcadeMaxStateBytes {
		decoded.State = nil
	}
	if len(decoded.State) > 0 {
		if !json.Valid(decoded.State) || bytes.Equal(bytes.TrimSpace(decoded.State), []byte("null")) {
			decoded.State = nil
		}
	}
	decoded.Receipts = arcadeCleanReceipts(decoded.Receipts)
	decoded.Version = arcadeEnvelopeVersion
	return decoded, nil
}

func arcadeCleanReceipts(raw []arcadeReceipt) []arcadeReceipt {
	if len(raw) == 0 {
		return nil
	}
	maxItems := len(raw)
	if maxItems > arcadeMaxReceipts {
		maxItems = arcadeMaxReceipts
	}
	seen := make(map[uint64]struct{}, maxItems)
	out := make([]arcadeReceipt, 0, maxItems)
	used := 0
	for i := len(raw) - 1; i >= 0 && len(out) < arcadeMaxReceipts; i-- {
		r := raw[i]
		if r.Key == 0 || r.Text == "" || len(r.Text) > arcadeMaxOutputBytes {
			continue
		}
		if r.At == 0 || !arcadeValidPNGDigest(r.PNGDigest) {
			r.At = 0
			r.PNGDigest = ""
		}
		if _, duplicate := seen[r.Key]; duplicate {
			continue
		}
		if used+len(r.Text) > arcadeMaxReceiptBytes {
			continue
		}
		seen[r.Key] = struct{}{}
		used += len(r.Text)
		out = append(out, r)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func arcadeTrimReceipts(list []arcadeReceipt) []arcadeReceipt {
	if len(list) > arcadeMaxReceipts {
		list = list[len(list)-arcadeMaxReceipts:]
	}
	total := 0
	start := 0
	for i := len(list) - 1; i >= 0; i-- {
		total += len(list[i].Text)
		if total > arcadeMaxReceiptBytes || len(list)-i > arcadeMaxReceipts {
			start = i + 1
			break
		}
	}
	if start > 0 {
		list = list[start:]
	}
	return list
}

func arcadeReplay(env arcadeEnvelope, key string) (arcadeReceipt, bool) {
	if key == "" {
		return arcadeReceipt{}, false
	}
	id := arcadeReceiptID(key)
	for i := len(env.Receipts) - 1; i >= 0; i-- {
		if env.Receipts[i].Key == id && env.Receipts[i].Text != "" {
			return env.Receipts[i], true
		}
	}
	return arcadeReceipt{}, false
}

func arcadeSaveEnvelope(ctx context.Context, db *store.Store, key string, env arcadeEnvelope) error {
	env.Version = arcadeEnvelopeVersion
	env.Receipts = arcadeTrimReceipts(env.Receipts)
	payload, err := json.Marshal(env)
	if err != nil {
		return err
	}
	for len(payload) > arcadeMaxEnvelopeSize && len(env.Receipts) > 0 {
		env.Receipts = env.Receipts[1:]
		payload, err = json.Marshal(env)
		if err != nil {
			return err
		}
	}
	if len(payload) > arcadeMaxEnvelopeSize {
		return arcadeErrTooBig
	}
	return db.SetKV(ctx, key, payload)
}

func arcadeInvoke(ctx context.Context, mod arcadeModule, in Input) (res Result, err error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if mod.RenderBound {
		select {
		case arcadeRenderGate <- struct{}{}:
			defer func() { <-arcadeRenderGate }()
		case <-ctx.Done():
			return Result{}, ctx.Err()
		}
	}
	defer func() {
		if recover() != nil {
			res = Result{Text: arcadePanicText}
			err = nil
		}
	}()
	if mod.Run == nil {
		return Result{Text: arcadeSecondText}, nil
	}
	return mod.Run(in), nil
}

func arcadeExecuteModule(ctx context.Context, db *store.Store, mod arcadeModule, in Input) (Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	in.Now = arcadeNow(in.Now)
	in.Command = strings.TrimSpace(in.Command)
	in.Args = strings.TrimSpace(in.Args)
	if db == nil {
		return Result{Text: arcadeStoreOff}, nil
	}

	lock := arcadeSessionLock(mod.ID, in.Bot, in.Chat)
	lock.Lock()
	defer lock.Unlock()

	key := arcadeStateKey(mod.ID, in.Bot, in.Chat)
	env, err := arcadeLoadEnvelope(ctx, db, key)
	if err != nil {
		return Result{}, err
	}
	if receipt, replay := arcadeReplay(env, in.Key); replay {
		if mod.RenderBound && arcadeRenderReplayCommand(in.Command) &&
			receipt.At != 0 && receipt.PNGDigest != "" {
			replayIn := in
			replayIn.State = append(json.RawMessage(nil), env.State...)
			replayIn.Now = arcadeNow(time.Unix(0, receipt.At))
			rendered, renderErr := arcadeInvoke(ctx, mod, replayIn)
			if renderErr == nil && len(rendered.PNG) > 0 &&
				arcadePNGDigest(rendered.PNG) == receipt.PNGDigest {
				return Result{Text: receipt.Text, PNG: rendered.PNG}, nil
			}
		}
		return Result{Text: receipt.Text}, nil
	}

	moduleIn := in
	moduleIn.State = append(json.RawMessage(nil), env.State...)
	res, err := arcadeInvoke(ctx, mod, moduleIn)
	if err != nil {
		return Result{}, err
	}
	res.Text = strings.TrimSpace(strings.ToValidUTF8(res.Text, ""))
	if res.Text == "" {
		if len(res.PNG) > 0 {
			res.Text = arcadeImageReply
		} else {
			res.Text = arcadeEmptyReply
		}
	}
	if len(res.Text) > arcadeMaxOutputBytes {
		return Result{Text: arcadeReplyLarge}, nil
	}
	if len(res.PNG) > arcadeMaxPNGSize {
		return Result{Text: arcadePNGLarge}, nil
	}

	next := env
	if res.State != nil {
		encoded, marshalErr := json.Marshal(res.State)
		if marshalErr != nil {
			return Result{Text: arcadeStateBad}, nil
		}
		if len(encoded) > arcadeMaxStateBytes {
			return Result{Text: arcadeStateLarge}, nil
		}
		next.State = encoded
	}
	if in.Key != "" {
		receipt := arcadeReceipt{Key: arcadeReceiptID(in.Key), Text: res.Text}
		if mod.RenderBound && arcadeRenderReplayCommand(in.Command) && len(res.PNG) > 0 {
			receipt.At = in.Now.UnixNano()
			receipt.PNGDigest = arcadePNGDigest(res.PNG)
		}
		next.Receipts = append(next.Receipts, receipt)
		next.Receipts = arcadeTrimReceipts(next.Receipts)
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if err := arcadeSaveEnvelope(ctx, db, key, next); err != nil {
		if errors.Is(err, arcadeErrTooBig) {
			return Result{Text: arcadeStateLarge}, nil
		}
		return Result{}, err
	}
	return res, nil
}
