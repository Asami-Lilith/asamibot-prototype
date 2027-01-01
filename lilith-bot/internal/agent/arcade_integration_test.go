package agent

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"lilith-bot/internal/llm"
	"lilith-bot/internal/model"
)

func worldCodeFrom(text string) string {
	i := strings.Index(text, "@")
	if i < 0 {
		return ""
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
	if j-i-1 != 8 {
		return ""
	}
	return text[i:j]
}

func toolTexts(req fakeLLMReq, tool string) []string {
	var out []string
	ids := map[string]bool{}
	for _, m := range req.Messages {
		if m.Role != "assistant" {
			continue
		}
		for _, tc := range m.ToolCalls {
			if tc.Function.Name == tool {
				ids[tc.ID] = true
			}
		}
	}
	for _, m := range req.Messages {
		if m.Role == "tool" && ids[m.ToolCallID] {
			if s, ok := m.Content.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

func TestArcadeAgentToolQueryAndPassiveImageReachUser(t *testing.T) {
	var share string
	var h *harness
	h = newHarness(t, func(w http.ResponseWriter, r *http.Request, req fakeLLMReq, n int) {
		switch n {
		case 1:
			writeJSON(w, "", []llm.ToolCall{toolCall("c1", "qq_arcade", `{"query":"#末班车 状态"}`)})
		case 2:
			texts := toolTexts(req, "qq_arcade")
			if len(texts) != 1 || !strings.Contains(texts[0], "只读查询") {
				t.Errorf("qq_arcade tool result: %v", texts)
			}
			writeJSON(w, "", []llm.ToolCall{
				toolCall("c2", "qq_arcade", `{"query":"#街景"}`),
				toolCall("c3", "qq_arcade", `{"query":"#星图 随机"}`),
			})
		case 3:
			texts := toolTexts(req, "qq_arcade")
			if len(texts) != 3 {
				t.Fatalf("qq_arcade tool result count: %d", len(texts))
			}
			if strings.Contains(texts[1], "画好了") || !strings.Contains(texts[1], "未发送程序图") ||
				!strings.Contains(texts[1], "qq_arcade_image") {
				t.Errorf("street text query still implies an image was sent: %s", texts[1])
			}
			if strings.Contains(texts[2], "画面已有") || !strings.Contains(texts[2], "观景") ||
				!strings.Contains(texts[2], "qq_arcade_image") {
				t.Errorf("sky text query still implies an image was sent: %s", texts[2])
			}
			if got := len(h.qq.requests()); got != 0 {
				t.Fatalf("read-only text query sent %d QQ requests", got)
			}
			writeJSON(w, "", []llm.ToolCall{toolCall("c4", "qq_arcade_image", `{"query":"#像素岛 随机","final":false}`)})
		case 4:
			texts := toolTexts(req, "qq_arcade_image")
			if len(texts) != 1 {
				t.Fatalf("qq_arcade_image tool result count: %d", len(texts))
			}
			if !strings.Contains(texts[0], "程序图已发送到当前会话") {
				t.Fatalf("missing sent note: %s", texts[0])
			}
			share = worldCodeFrom(texts[0])
			if share == "" {
				t.Fatalf("missing world share code: %s", texts[0])
			}
			writeJSON(w, "这是你的像素岛，世界码 "+share+"，想看别的随时说。", nil)
		default:
			t.Errorf("unexpected extra LLM step %d", n)
		}
	})

	ctx := context.Background()
	conv := conversation(model.KindGroup, "g1")
	streetKey := "arcade:v1:6:street:1:b:" + conv.Key()
	if err := h.store.SetKV(ctx, streetKey, []byte(`{"v":1,"s":[{"u":7,"k":0,"l":0,"g":0,"e":0}]}`)); err != nil {
		t.Fatal(err)
	}
	in := h.seedInbound(conv, "m1", "给我看看今天的像素岛")
	res, err := h.runner.Run(ctx, &Turn{BotID: "b", Conv: conv, Current: []*model.Inbound{in},
		TriggerKey: in.DedupKey, MsgID: in.MessageID, TurnKey: "g1|batch:arcade"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Steps != 4 || res.ToolCalls != 4 || !res.FinalSent {
		t.Fatalf("result: %+v", res)
	}
	sys, _ := h.llm.requests()[0].Messages[0].Content.(string)
	if !strings.Contains(sys, "qq_arcade_image") || !strings.Contains(sys, "qq_arcade") {
		t.Fatalf("system prompt missing arcade guidance")
	}
	reqs := h.qq.requests()
	if len(reqs) != 3 {
		t.Fatalf("expected upload + image + final text, got %d: %+v", len(reqs), reqs)
	}
	if reqs[0]["file_name"] != "arcade.png" || reqs[0]["file_type"] != float64(1) {
		t.Fatalf("upload metadata: %v", reqs[0]["file_name"])
	}
	if reqs[1]["msg_type"] != float64(7) || reqs[1]["msg_id"] != "m1" || reqs[1]["msg_seq"] != float64(1) {
		t.Fatalf("image message: %v %v %v", reqs[1]["msg_type"], reqs[1]["msg_id"], reqs[1]["msg_seq"])
	}
	if got, _ := reqs[2]["content"].(string); !strings.Contains(got, share) || reqs[2]["msg_id"] != "m1" || reqs[2]["msg_seq"] != float64(2) {
		t.Fatalf("final text did not reach user: %q", got)
	}
}

func TestArcadeMixedBatchBindsNonAmbientTrigger(t *testing.T) {
	var share string
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request, req fakeLLMReq, n int) {
		switch n {
		case 1:
			writeJSON(w, "", []llm.ToolCall{toolCall("c1", "qq_arcade_image", `{"query":"#像素岛 随机","final":false}`)})
		case 2:
			texts := toolTexts(req, "qq_arcade_image")
			if len(texts) != 1 || strings.Contains(texts[0], "工具执行失败") {
				t.Errorf("mixed batch image tool result: %v", texts)
			} else {
				share = worldCodeFrom(texts[0])
			}
			if share == "" {
				t.Errorf("mixed batch missing world share code: %v", texts)
			}
			writeJSON(w, "图发好了，世界码 "+share+"。", nil)
		default:
			t.Errorf("unexpected extra LLM step %d", n)
		}
	})
	ctx := context.Background()
	conv := conversation(model.KindGroup, "g2")
	ask := h.seedInbound(conv, "m20", "给我看看像素岛")
	ambient := &model.Inbound{BotID: "b", Kind: conv.Kind, ChatID: conv.ID, MessageID: "m21", DedupKey: "b|msg:m21:",
		AuthorID: "u2", AuthorName: "Bob", Content: "今天好热", Ambient: true, Timestamp: ask.Timestamp, ArrivedAt: ask.ArrivedAt}
	h.seedHistory(ambient)
	res, err := h.runner.Run(ctx, &Turn{BotID: "b", Conv: conv, Ambient: false, Current: []*model.Inbound{ask, ambient},
		TriggerKey: ambient.DedupKey, MsgID: ambient.MessageID, TurnKey: conv.Key() + "|batch:mixed"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Steps != 2 || res.ToolCalls != 1 || !res.FinalSent {
		t.Fatalf("result: %+v", res)
	}
	reqs := h.qq.requests()
	if len(reqs) != 3 {
		t.Fatalf("expected upload + image + final text, got %d: %+v", len(reqs), reqs)
	}
	if reqs[1]["msg_type"] != float64(7) || reqs[1]["msg_id"] != "m20" || reqs[1]["msg_seq"] != float64(1) {
		t.Fatalf("image routed to wrong trigger: %v %v %v", reqs[1]["msg_type"], reqs[1]["msg_id"], reqs[1]["msg_seq"])
	}
	if got, _ := reqs[2]["content"].(string); !strings.Contains(got, share) {
		t.Fatalf("final text did not reach user: %q", got)
	}
}

func TestArcadePureAmbientRejected(t *testing.T) {
	var toolErr string
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request, req fakeLLMReq, n int) {
		switch n {
		case 1:
			writeJSON(w, "", []llm.ToolCall{toolCall("c1", "qq_arcade_image", `{"query":"#街景","final":false}`)})
		case 2:
			texts := toolTexts(req, "qq_arcade_image")
			if len(texts) != 1 {
				t.Errorf("pure ambient tool result count: %d", len(texts))
			} else {
				toolErr = texts[0]
			}
			writeJSON(w, "不想说话。", nil)
		default:
			t.Errorf("unexpected extra LLM step %d", n)
		}
	})
	ctx := context.Background()
	conv := conversation(model.KindGroup, "g3")
	ambient := &model.Inbound{BotID: "b", Kind: conv.Kind, ChatID: conv.ID, MessageID: "m30", DedupKey: "b|msg:m30:",
		AuthorID: "u2", AuthorName: "Bob", Content: "随便聊聊", Ambient: true, Timestamp: time.Now(), ArrivedAt: time.Now()}
	h.seedHistory(ambient)
	res, err := h.runner.Run(ctx, &Turn{BotID: "b", Conv: conv, Ambient: true, Current: []*model.Inbound{ambient},
		TriggerKey: ambient.DedupKey, MsgID: ambient.MessageID, TurnKey: conv.Key() + "|batch:ambient"})
	if err != nil {
		t.Fatal(err)
	}
	if res.FinalSent || len(h.qq.requests()) != 0 {
		t.Fatalf("pure ambient arcade call sent output: %+v %v", res, h.qq.requests())
	}
	if !strings.Contains(toolErr, "插话消息不能使用游乐场工具") {
		t.Fatalf("pure ambient tool result: %q", toolErr)
	}
}

func TestArcadeSteerKeepsTriggerAndTurnKey(t *testing.T) {
	var share string
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request, req fakeLLMReq, n int) {
		switch n {
		case 1:
			writeJSON(w, "", []llm.ToolCall{toolCall("c1", "qq_arcade_image", `{"query":"#像素岛 随机","final":false}`)})
		case 2:
			texts := toolTexts(req, "qq_arcade_image")
			if len(texts) != 1 || strings.Contains(texts[0], "工具执行失败") {
				t.Errorf("first image tool result: %v", texts)
			} else {
				share = worldCodeFrom(texts[0])
			}
			if share == "" {
				t.Errorf("first image missing world share code: %v", texts)
			}
			writeJSON(w, "", []llm.ToolCall{toolCall("c2", "qq_arcade_image", `{"query":"#像素岛 随机","final":false}`)})
		case 3:
			texts := toolTexts(req, "qq_arcade_image")
			if len(texts) != 2 {
				t.Errorf("second image tool result count: %d", len(texts))
			} else {
				if strings.Contains(texts[1], "工具执行失败") {
					t.Errorf("second image tool result: %s", texts[1])
				}
				if got := worldCodeFrom(texts[1]); got != share {
					t.Errorf("steer changed render key: first=%q second=%q", share, got)
				}
			}
			writeJSON(w, "图发好了，世界码 "+share+"。", nil)
		default:
			t.Errorf("unexpected extra LLM step %d", n)
		}
	})
	ctx := context.Background()
	conv := conversation(model.KindGroup, "g4")
	ask := h.seedInbound(conv, "m40", "给我看看像素岛")
	if err := h.store.PassiveSeen(ctx, "m41", conv.Key(), time.Now().Add(time.Hour), 5); err != nil {
		t.Fatal(err)
	}
	if err := h.store.PassiveSeen(ctx, "m42", conv.Key(), time.Now().Add(time.Hour), 5); err != nil {
		t.Fatal(err)
	}
	ambientSteer := &model.Inbound{BotID: "b", Kind: conv.Kind, ChatID: conv.ID, MessageID: "m41", DedupKey: "b|msg:m41:",
		AuthorID: "u2", AuthorName: "Bob", Content: "插一句", Ambient: true, Timestamp: ask.Timestamp, ArrivedAt: ask.ArrivedAt}
	otherSteer := &model.Inbound{BotID: "b", Kind: conv.Kind, ChatID: conv.ID, MessageID: "m42", DedupKey: "b|msg:m42:",
		AuthorID: "u3", AuthorName: "Carol", Content: "我也想看", Timestamp: ask.Timestamp, ArrivedAt: ask.ArrivedAt}
	drained := false
	steer := func() []*model.Inbound {
		if drained {
			return nil
		}
		drained = true
		return []*model.Inbound{ambientSteer, otherSteer}
	}
	res, err := h.runner.Run(ctx, &Turn{BotID: "b", Conv: conv, Current: []*model.Inbound{ask},
		TriggerKey: ask.DedupKey, MsgID: ask.MessageID, TurnKey: conv.Key() + "|batch:steer", Steer: steer})
	if err != nil {
		t.Fatal(err)
	}
	if res.Steps != 3 || res.ToolCalls != 2 || !res.FinalSent {
		t.Fatalf("result: %+v", res)
	}
	reqs := h.qq.requests()
	if len(reqs) != 3 {
		t.Fatalf("expected upload + image + final text, got %d: %+v", len(reqs), reqs)
	}
	if reqs[0]["file_name"] != "arcade.png" || reqs[1]["msg_type"] != float64(7) ||
		reqs[1]["msg_id"] != "m40" || reqs[1]["msg_seq"] != float64(1) {
		t.Fatalf("image escaped initial trigger or duplicated: %v %v %v", reqs[1]["msg_type"], reqs[1]["msg_id"], reqs[1]["msg_seq"])
	}
	if got, _ := reqs[2]["content"].(string); !strings.Contains(got, share) {
		t.Fatalf("final text did not reach user: %q", got)
	}
}
