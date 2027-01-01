package arcade

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"lilith-bot/internal/store"
)

func replayStore(t *testing.T) *store.Store {
	t.Helper()
	db, err := store.Open(t.TempDir()+"/replay.db", "replay-bot", store.OpenOptions{})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestRenderReplayCommandsRestoreImage(t *testing.T) {
	ctx := context.Background()
	original := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	for _, command := range []string{"星图", "像素岛", "鱼缸", "街景"} {
		t.Run(command, func(t *testing.T) {
			db := replayStore(t)
			mod := arcadeModule{
				ID:          "render-" + command,
				RenderBound: true,
				Run: func(in Input) Result {
					day := in.Now.In(arcadeShanghai()).Format("2006-01-02")
					return Result{
						Text: "图片\n下一步：继续。",
						PNG:  []byte(command + ":" + day),
					}
				},
			}
			base := Input{
				Command: command, Bot: "bot", Chat: "chat", User: "user",
				Key: "render-key", Now: original,
			}
			first, err := arcadeExecuteModule(ctx, db, mod, base)
			if err != nil {
				t.Fatalf("first execute: %v", err)
			}
			replayIn := base
			replayIn.Now = original.Add(48 * time.Hour)
			replay, err := arcadeExecuteModule(ctx, db, mod, replayIn)
			if err != nil {
				t.Fatalf("replay: %v", err)
			}
			if replay.Text != first.Text || !bytes.Equal(replay.PNG, first.PNG) || replay.State != nil {
				t.Fatalf("replay = %+v, want original image and text", replay)
			}
		})
	}
}

func TestRenderReplayRestoresPNGAtOriginalTime(t *testing.T) {
	ctx := context.Background()
	db := replayStore(t)
	original := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)

	var calls atomic.Int32
	var seenNow time.Time
	var seenState []byte
	mod := arcadeModule{
		ID:          "replay-render",
		Commands:    []string{"星图", "更新"},
		RenderBound: true,
		Run: func(in Input) Result {
			call := calls.Add(1)
			seenNow = in.Now
			seenState = append(seenState[:0], in.State...)
			if in.Command == "更新" {
				return Result{
					Text:  "已更新\n下一步：继续。",
					PNG:   []byte("UPDATE"),
					State: map[string]int{"n": 5},
				}
			}
			var state struct {
				N int `json:"n"`
			}
			if len(in.State) > 0 {
				_ = json.Unmarshal(in.State, &state)
			}
			day := in.Now.In(arcadeShanghai()).Format("2006-01-02")
			out := Result{
				Text: "原图\n下一步：继续。",
				PNG:  []byte(fmt.Sprintf("PNG:%s:%s:%s:%d", in.Command, day, in.Args, state.N)),
			}
			if call == 2 {
				out.State = map[string]int{"n": 99}
			}
			return out
		},
	}
	base := Input{
		Command: "星图", Args: "secret-phrase-321",
		Bot: "bot", Chat: "chat", User: "secret-user-321",
		Key: "render-key", Now: original,
	}
	first, err := arcadeExecuteModule(ctx, db, mod, base)
	if err != nil {
		t.Fatalf("first execute: %v", err)
	}
	key := arcadeStateKey(mod.ID, base.Bot, base.Chat)
	var raw []byte
	if ok, err := db.GetKV(ctx, key, &raw); err != nil || !ok {
		t.Fatalf("load stored envelope: ok=%v err=%v", ok, err)
	}
	if bytes.Contains(raw, first.PNG) || bytes.Contains(raw, []byte(base.Args)) ||
		bytes.Contains(raw, []byte(base.User)) {
		t.Fatalf("envelope stored PNG or user input: %s", raw)
	}
	env, err := arcadeLoadEnvelope(ctx, db, key)
	if err != nil || len(env.Receipts) != 1 {
		t.Fatalf("load envelope: receipts=%d err=%v", len(env.Receipts), err)
	}
	receipt := env.Receipts[0]
	if receipt.At != original.UnixNano() || receipt.PNGDigest != arcadePNGDigest(first.PNG) {
		t.Fatalf("receipt metadata = %+v, want time and PNG digest", receipt)
	}

	arcadeRenderGate <- struct{}{}
	arcadeRenderGate <- struct{}{}
	type replayCall struct {
		res Result
		err error
	}
	done := make(chan replayCall, 1)
	go func() {
		replayIn := base
		replayIn.Now = original.Add(72 * time.Hour)
		res, err := arcadeExecuteModule(ctx, db, mod, replayIn)
		done <- replayCall{res: res, err: err}
	}()
	var got replayCall
	bypassed := false
	select {
	case got = <-done:
		bypassed = true
	case <-time.After(40 * time.Millisecond):
	}
	<-arcadeRenderGate
	<-arcadeRenderGate
	if !bypassed {
		select {
		case got = <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("replay did not finish after releasing render gate")
		}
	}
	if bypassed {
		t.Fatal("replay bypassed render concurrency control")
	}
	if got.err != nil {
		t.Fatalf("replay execute: %v", got.err)
	}
	if got.res.Text != first.Text || !bytes.Equal(got.res.PNG, first.PNG) || got.res.State != nil {
		t.Fatalf("replay = %+v, want original text and PNG", got.res)
	}
	if !seenNow.Equal(original) || seenNow.Location().String() != "Asia/Shanghai" {
		t.Fatalf("replay time = %v, want original time in Shanghai", seenNow)
	}
	if len(seenState) != 0 {
		t.Fatalf("replay state input = %s, want current empty state", seenState)
	}
	env, err = arcadeLoadEnvelope(ctx, db, key)
	if err != nil || len(env.State) != 0 {
		t.Fatalf("replay applied render state: state=%s err=%v", env.State, err)
	}

	if _, err := arcadeExecuteModule(ctx, db, mod, Input{
		Command: "更新", Bot: base.Bot, Chat: base.Chat, User: base.User,
		Key: "update-key", Now: original.Add(1 * time.Hour),
	}); err != nil {
		t.Fatalf("update state: %v", err)
	}
	env, err = arcadeLoadEnvelope(ctx, db, key)
	if err != nil || string(env.State) != `{"n":5}` {
		t.Fatalf("state after update = %s, err=%v", env.State, err)
	}
	updateReceipt := env.Receipts[len(env.Receipts)-1]
	if updateReceipt.At != 0 || updateReceipt.PNGDigest != "" {
		t.Fatalf("non-render receipt stored replay metadata: %+v", updateReceipt)
	}
	before := calls.Load()
	mismatch, err := arcadeExecuteModule(ctx, db, mod, base)
	if err != nil {
		t.Fatalf("mismatched replay: %v", err)
	}
	if mismatch.Text != first.Text || mismatch.PNG != nil || mismatch.State != nil {
		t.Fatalf("mismatched replay = %+v, want original text only", mismatch)
	}
	if calls.Load() != before+1 {
		t.Fatalf("mismatched replay render calls = %d, want %d", calls.Load(), before+1)
	}
}

func TestLegacyAndNonRenderReplayStayTextOnly(t *testing.T) {
	ctx := context.Background()

	t.Run("legacy receipt", func(t *testing.T) {
		db := replayStore(t)
		var calls atomic.Int32
		mod := arcadeModule{
			ID:          "legacy",
			RenderBound: true,
			Run: func(in Input) Result {
				calls.Add(1)
				return Result{Text: "新图\n下一步：继续。", PNG: []byte("PNG")}
			},
		}
		key := arcadeStateKey(mod.ID, "bot", "chat")
		raw, err := json.Marshal(arcadeEnvelope{
			Version: arcadeEnvelopeVersion,
			Receipts: []arcadeReceipt{{
				Key: arcadeReceiptID("legacy-key"), Text: "旧回执\n下一步：继续。",
			}},
		})
		if err != nil {
			t.Fatalf("marshal legacy envelope: %v", err)
		}
		if err := db.SetKV(ctx, key, raw); err != nil {
			t.Fatalf("store legacy envelope: %v", err)
		}
		res, err := arcadeExecuteModule(ctx, db, mod, Input{
			Command: "星图", Bot: "bot", Chat: "chat", Key: "legacy-key",
			Now: time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC),
		})
		if err != nil {
			t.Fatalf("legacy replay: %v", err)
		}
		if res.Text != "旧回执\n下一步：继续。" || res.PNG != nil || res.State != nil || calls.Load() != 0 {
			t.Fatalf("legacy replay = %+v calls=%d, want stored text only", res, calls.Load())
		}
	})

	t.Run("mutating command", func(t *testing.T) {
		db := replayStore(t)
		var calls atomic.Int32
		mod := arcadeModule{
			ID:          "reef-like",
			RenderBound: true,
			Run: func(in Input) Result {
				calls.Add(1)
				return Result{
					Text: "钓鱼成功\n下一步：继续。", PNG: []byte("PNG"),
					State: map[string]int{"n": 1},
				}
			},
		}
		in := Input{
			Command: "钓鱼", Bot: "bot", Chat: "chat", User: "user",
			Key: "mutate-key", Now: time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC),
		}
		first, err := arcadeExecuteModule(ctx, db, mod, in)
		if err != nil {
			t.Fatalf("first execute: %v", err)
		}
		env, err := arcadeLoadEnvelope(ctx, db, arcadeStateKey(mod.ID, in.Bot, in.Chat))
		if err != nil || len(env.Receipts) != 1 {
			t.Fatalf("load envelope: receipts=%d err=%v", len(env.Receipts), err)
		}
		if r := env.Receipts[0]; r.At != 0 || r.PNGDigest != "" {
			t.Fatalf("mutating receipt stored replay metadata: %+v", r)
		}
		replay, err := arcadeExecuteModule(ctx, db, mod, in)
		if err != nil {
			t.Fatalf("mutating replay: %v", err)
		}
		if replay.Text != first.Text || replay.PNG != nil || replay.State != nil || calls.Load() != 1 {
			t.Fatalf("mutating replay = %+v calls=%d, want stored text only", replay, calls.Load())
		}
	})
}

func TestStreetViewReplaysPNGWithoutChangingState(t *testing.T) {
	ctx := context.Background()
	db := replayStore(t)
	original := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	const bot, chat, user = "bot-street-replay", "chat-street-replay", "user-street-replay"

	create, err := Handle(ctx, db, nil, bot, chat, user, "street-seed", "#造街 书店", original)
	if err != nil || strings.Contains(create.Text, "没认出") || strings.Contains(create.Text, "暂未开放") {
		t.Fatalf("seed street shop = %+v err=%v", create, err)
	}
	stateKey := arcadeStateKey("street", bot, chat)
	envBefore, err := arcadeLoadEnvelope(ctx, db, stateKey)
	if err != nil || len(envBefore.State) == 0 {
		t.Fatalf("load street state before view: state=%s err=%v", envBefore.State, err)
	}

	first, err := Handle(ctx, db, nil, bot, chat, user, "street-view-key", "#街景", original)
	if err != nil || len(first.PNG) == 0 || first.State != nil {
		t.Fatalf("first street view = %+v err=%v, want PNG and no module state", first, err)
	}
	envAfterView, err := arcadeLoadEnvelope(ctx, db, stateKey)
	if err != nil || !bytes.Equal(envAfterView.State, envBefore.State) {
		t.Fatalf("street view mutated module state: before=%s after=%s err=%v",
			envBefore.State, envAfterView.State, err)
	}

	replay, err := Handle(ctx, db, nil, bot, chat, user, "street-view-key", "#街景", original.Add(48*time.Hour))
	if err != nil || replay.Text != first.Text || replay.State != nil || !bytes.Equal(replay.PNG, first.PNG) {
		t.Fatalf("street view replay = %+v err=%v, want original PNG and text", replay, err)
	}
	envAfterReplay, err := arcadeLoadEnvelope(ctx, db, stateKey)
	if err != nil || !bytes.Equal(envAfterReplay.State, envBefore.State) {
		t.Fatalf("street view replay mutated module state: before=%s after=%s err=%v",
			envBefore.State, envAfterReplay.State, err)
	}
}
