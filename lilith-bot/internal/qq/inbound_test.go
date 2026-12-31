package qq

import (
	"encoding/json"
	"testing"
	"time"

	"lilith-bot/internal/model"
)

func TestNormalizeInboundGroupAt(t *testing.T) {
	ev := Event{
		Type: "GROUP_AT_MESSAGE_CREATE",
		ID:   "EV-OUTER",
		Seq:  11,
		Data: json.RawMessage(`{
			"id":"ROBOT1.0_msg1",
			"content":" 你好 ",
			"group_openid":"GROUP1",
			"timestamp":"2026-07-21T10:00:00+08:00",
			"message_type":0,
			"author":{"id":"AUTHORHEX","member_openid":"MEMBER1","username":"小明","member_nickname":"明明","bot":false},
			"message_scene":{"source":"default","ext":["msg_idx=REFIDX_1==","auth_token=x"]},
			"attachments":[
				{"url":"https://img.example/1.jpg","filename":"a.jpg","content_type":"image/jpeg","width":10,"height":20,"size":100},
				{"url":"https://img.example/v","content_type":"voice","voice_wav_url":"https://wav.example/v.wav","asr_refer_text":"语音转写"}
			],
			"mentions":[{"id":"OTHER","member_openid":"OTHER1","username":"别人","is_you":false,"scope":"single"}]
		}`),
	}
	in, ok := NormalizeInbound("bot1", "SELF_NUM", "SELF_OPENID", ev)
	if !ok || in == nil {
		t.Fatal("expected an inbound message")
	}
	if in.BotID != "bot1" || in.EventID != "EV-OUTER" || in.EventType != "GROUP_AT_MESSAGE_CREATE" {
		t.Fatalf("identity = %+v", in)
	}
	if in.MessageID != "ROBOT1.0_msg1" || in.MsgIdx != "REFIDX_1==" {
		t.Fatalf("message id/idx = %q/%q", in.MessageID, in.MsgIdx)
	}
	if in.Kind != model.KindGroup || in.ChatID != "GROUP1" {
		t.Fatalf("kind/chat = %v/%q", in.Kind, in.ChatID)
	}
	if in.AuthorID != "MEMBER1" || in.AuthorName != "明明" {
		t.Fatalf("author = %q/%q", in.AuthorID, in.AuthorName)
	}
	if in.Content != "你好" || in.RawContent != " 你好 " {
		t.Fatalf("content = %q raw = %q", in.Content, in.RawContent)
	}
	if !in.Mentioned || in.Ambient {
		t.Fatalf("mentioned/ambient = %v/%v", in.Mentioned, in.Ambient)
	}
	if in.MessageSeq != 0 {
		t.Fatalf("MessageSeq = %d, want 0 (outer s must not leak)", in.MessageSeq)
	}
	wantTS, _ := time.Parse(time.RFC3339, "2026-07-21T10:00:00+08:00")
	if !in.Timestamp.Equal(wantTS) {
		t.Fatalf("Timestamp = %s, want %s", in.Timestamp, wantTS)
	}
	if in.ArrivedAt.IsZero() {
		t.Fatal("ArrivedAt is zero")
	}
	if len(in.Attachments) != 2 {
		t.Fatalf("attachments = %d", len(in.Attachments))
	}
	if in.Attachments[0].URL != "https://img.example/1.jpg" || in.Attachments[0].ContentType != "image/jpeg" ||
		in.Attachments[0].Width != 10 || in.Attachments[0].Height != 20 || in.Attachments[0].Size != 100 {
		t.Fatalf("attachment[0] = %+v", in.Attachments[0])
	}
	if in.Attachments[1].VoiceWAVURL != "https://wav.example/v.wav" || in.Attachments[1].ASRReferText != "语音转写" {
		t.Fatalf("attachment[1] = %+v", in.Attachments[1])
	}
	if len(in.Mentions) != 1 || in.Mentions[0].ID != "OTHER1" || in.Mentions[0].Username != "别人" || in.Mentions[0].IsYou || in.Mentions[0].IsAll {
		t.Fatalf("mentions = %+v", in.Mentions)
	}
	if in.DedupKey != model.DedupKeyForMessage("bot1", "ROBOT1.0_msg1", "REFIDX_1==") {
		t.Fatalf("DedupKey = %q", in.DedupKey)
	}
	key, ok := EventDedupKey("bot1", ev)
	if !ok || key != in.DedupKey {
		t.Fatalf("EventDedupKey = %q/%v, want %q", key, ok, in.DedupKey)
	}
	if len(in.Raw) == 0 {
		t.Fatal("Raw is empty")
	}
}

func TestNormalizeInboundGroupFullMentionMatrix(t *testing.T) {
	baseAuthor := `"author":{"id":"A","member_openid":"U1","username":"u","bot":false}`
	cases := []struct {
		name          string
		content       string
		mentions      string
		wantMentioned bool
		wantAmbient   bool
		wantContent   string
		wantMentions  int
	}{
		{name: "mentions is_you", content: "hello", mentions: `"mentions":[{"id":"SELF_NUM","member_openid":"SELF_OPENID","username":"bot","is_you":true,"scope":"single"}]`, wantMentioned: true, wantAmbient: false, wantContent: "hello", wantMentions: 1},
		{name: "content self openid with bang", content: "<@!SELF_OPENID> ping", mentions: `"mentions":[]`, wantMentioned: true, wantAmbient: false, wantContent: "ping", wantMentions: 0},
		{name: "content self openid without bang", content: "<@SELF_OPENID> ping", mentions: `"mentions":[]`, wantMentioned: true, wantAmbient: false, wantContent: "ping", wantMentions: 0},
		{name: "foreign mention only", content: "hello <@!FOREIGN>", mentions: `"mentions":[{"id":"F1","member_openid":"FOREIGN","username":"f","is_you":false,"scope":"single"}]`, wantMentioned: false, wantAmbient: true, wantContent: "hello", wantMentions: 1},
		{name: "at all only", content: "<@all> 通知", mentions: `"mentions":[]`, wantMentioned: false, wantAmbient: true, wantContent: "通知", wantMentions: 0},
		{name: "at all plus bot", content: "<@all> <@!SELF_OPENID> hi", mentions: `"mentions":[]`, wantMentioned: true, wantAmbient: false, wantContent: "hi", wantMentions: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := `{"id":"M2","content":` + mustQuote(tc.content) + `,"group_openid":"G",` + baseAuthor + `,` + tc.mentions + `,"timestamp":"2026-07-21T10:01:00+08:00"}`
			in, ok := NormalizeInbound("bot1", "SELF_NUM", "SELF_OPENID", Event{
				Type: "GROUP_MESSAGE_CREATE", ID: "EV", Seq: 4, Data: json.RawMessage(data),
			})
			if !ok || in == nil {
				t.Fatal("expected inbound")
			}
			if in.Mentioned != tc.wantMentioned || in.Ambient != tc.wantAmbient {
				t.Fatalf("mentioned/ambient = %v/%v, want %v/%v (mentions=%+v)", in.Mentioned, in.Ambient, tc.wantMentioned, tc.wantAmbient, in.Mentions)
			}
			if in.Content != tc.wantContent {
				t.Fatalf("content = %q, want %q", in.Content, tc.wantContent)
			}
			switch tc.name {
			case "mentions is_you":
				if len(in.Mentions) != 1 || !in.Mentions[0].IsYou || in.Mentions[0].ID != "SELF_OPENID" {
					t.Fatalf("mentions = %+v", in.Mentions)
				}
			case "foreign mention only":
				if len(in.Mentions) != 1 || in.Mentions[0].ID != "FOREIGN" || in.Mentions[0].Username != "f" {
					t.Fatalf("mentions = %+v", in.Mentions)
				}
			case "at all only":
				if len(in.Mentions) != 1 || !in.Mentions[0].IsAll || in.Mentions[0].ID != "all" {
					t.Fatalf("mentions = %+v", in.Mentions)
				}
			case "at all plus bot":
				foundAll := false
				for _, m := range in.Mentions {
					if m.IsAll {
						foundAll = true
					}
				}
				if !foundAll {
					t.Fatalf("@all semantics lost: %+v", in.Mentions)
				}
			default:
				if len(in.Mentions) != tc.wantMentions {
					t.Fatalf("mentions = %+v", in.Mentions)
				}
			}
			if in.DedupKey != model.DedupKeyForMessage("bot1", "M2", "") {
				t.Fatalf("DedupKey = %q", in.DedupKey)
			}
		})
	}
}

func mustQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestNormalizeInboundC2C(t *testing.T) {
	ev := Event{
		Type: "C2C_MESSAGE_CREATE", ID: "EV-C", Seq: 9,
		Data: json.RawMessage(`{
			"id":"CM1",
			"content":"hello",
			"timestamp":"2026-07-21T10:05:00+08:00",
			"message_type":0,
			"author":{"id":"U1","user_openid":"U1","username":"alice","bot":false},
			"message_scene":{"ext":["msg_idx=REFIDX_C=="]},
			"attachments":[{"url":"https://img.example/c.png","filename":"c.png","content_type":"image/png","width":5,"height":6,"size":7}]
		}`),
	}
	in, ok := NormalizeInbound("bot1", "SELF_NUM", "SELF_OPENID", ev)
	if !ok || in == nil {
		t.Fatal("expected inbound")
	}
	if in.Kind != model.KindC2C || in.ChatID != "U1" {
		t.Fatalf("kind/chat = %v/%q", in.Kind, in.ChatID)
	}
	if in.AuthorID != "U1" || in.AuthorName != "alice" {
		t.Fatalf("author = %q/%q", in.AuthorID, in.AuthorName)
	}
	if !in.Mentioned || in.Ambient {
		t.Fatalf("mentioned/ambient = %v/%v", in.Mentioned, in.Ambient)
	}
	if in.MessageID != "CM1" || in.MsgIdx != "REFIDX_C==" {
		t.Fatalf("id/idx = %q/%q", in.MessageID, in.MsgIdx)
	}
	if in.Content != "hello" || len(in.Attachments) != 1 || !in.Attachments[0].IsImage() {
		t.Fatalf("content/attachments = %q/%+v", in.Content, in.Attachments)
	}
	if in.MessageSeq != 0 {
		t.Fatalf("MessageSeq leaked event seq: %d", in.MessageSeq)
	}
	if in.DedupKey != model.DedupKeyForMessage("bot1", "CM1", "REFIDX_C==") {
		t.Fatalf("DedupKey = %q", in.DedupKey)
	}
}

func TestNormalizeInboundGuildChannel(t *testing.T) {
	t.Run("AT_MESSAGE_CREATE", func(t *testing.T) {
		ev := Event{
			Type: "AT_MESSAGE_CREATE", ID: "EV-AT", Seq: 12,
			Data: json.RawMessage(`{
				"id":"GM1",
				"content":"<@!SELF_NUM> /今日天气",
				"channel_id":"C1",
				"guild_id":"G1",
				"timestamp":"2026-07-21T11:00:00+08:00",
				"seq":101,
				"message_type":0,
				"author":{"id":"U2","username":"bob"},
				"member":{"nick":"鲍勃"}
			}`),
		}
		in, ok := NormalizeInbound("bot1", "SELF_NUM", "SELF_OPENID", ev)
		if !ok || in == nil {
			t.Fatal("expected inbound")
		}
		if in.Kind != model.KindGuildChannel || in.ChatID != "C1" || in.ChannelID != "C1" || in.GuildID != "G1" {
			t.Fatalf("routing = kind %v chat %q channel %q guild %q", in.Kind, in.ChatID, in.ChannelID, in.GuildID)
		}
		if in.AuthorID != "U2" || in.AuthorName != "鲍勃" {
			t.Fatalf("author = %q/%q", in.AuthorID, in.AuthorName)
		}
		if !in.Mentioned || in.Ambient {
			t.Fatalf("mentioned/ambient = %v/%v", in.Mentioned, in.Ambient)
		}
		if in.Content != "/今日天气" {
			t.Fatalf("content = %q", in.Content)
		}
		if in.MessageSeq != 101 {
			t.Fatalf("MessageSeq = %d, want 101", in.MessageSeq)
		}
		if in.DedupKey != model.DedupKeyForMessage("bot1", "GM1", "") {
			t.Fatalf("DedupKey = %q", in.DedupKey)
		}
	})
	t.Run("MESSAGE_CREATE full mention by self id", func(t *testing.T) {
		ev := Event{
			Type: "MESSAGE_CREATE", ID: "EV-M",
			Data: json.RawMessage(`{
				"id":"GM2","content":"<@!SELF_NUM> yo","channel_id":"C1","guild_id":"G1",
				"author":{"id":"U3","username":"u"},"member":{"nick":""}
			}`),
		}
		in, ok := NormalizeInbound("bot1", "SELF_NUM", "SELF_OPENID", ev)
		if !ok || !in.Mentioned || in.Ambient {
			t.Fatalf("mentioned/ambient = %v/%v", in.Mentioned, in.Ambient)
		}
		if in.AuthorName != "u" || in.Content != "yo" {
			t.Fatalf("author/content = %q/%q", in.AuthorName, in.Content)
		}
	})
	t.Run("MESSAGE_CREATE full mention by self openid", func(t *testing.T) {
		ev := Event{
			Type: "MESSAGE_CREATE", ID: "EV-M2",
			Data: json.RawMessage(`{
				"id":"GM2b","content":"<@SELF_OPENID> yo","channel_id":"C1","guild_id":"G1",
				"author":{"id":"U3","username":"u"}
			}`),
		}
		in, ok := NormalizeInbound("bot1", "SELF_NUM", "SELF_OPENID", ev)
		if !ok || !in.Mentioned || in.Ambient {
			t.Fatalf("mentioned/ambient = %v/%v", in.Mentioned, in.Ambient)
		}
	})
	t.Run("MESSAGE_CREATE ambient", func(t *testing.T) {
		ev := Event{
			Type: "MESSAGE_CREATE", ID: "EV-M3",
			Data: json.RawMessage(`{
				"id":"GM3","content":"chat","channel_id":"C2","guild_id":"G1",
				"author":{"id":"U3","username":"u"}
			}`),
		}
		in, ok := NormalizeInbound("bot1", "SELF_NUM", "SELF_OPENID", ev)
		if !ok || in.Mentioned || !in.Ambient {
			t.Fatalf("mentioned/ambient = %v/%v", in.Mentioned, in.Ambient)
		}
		if in.Content != "chat" || in.ChatID != "C2" {
			t.Fatalf("content/chat = %q/%q", in.Content, in.ChatID)
		}
	})
}

func TestNormalizeInboundDirectMessage(t *testing.T) {
	ev := Event{
		Type: "DIRECT_MESSAGE_CREATE", ID: "EV-DM", Seq: 8,
		Data: json.RawMessage(`{
			"id":"DM1","content":"hi","guild_id":"DMG1","channel_id":"DMC1",
			"timestamp":"2026-07-21T12:00:00+08:00","seq":5,
			"author":{"id":"U4","username":"carol"},"member":{"nick":"卡罗尔"}
		}`),
	}
	in, ok := NormalizeInbound("bot1", "SELF_NUM", "SELF_OPENID", ev)
	if !ok || in == nil {
		t.Fatal("expected inbound")
	}
	if in.Kind != model.KindGuildDM || in.ChatID != "DMG1" || in.GuildID != "DMG1" || in.ChannelID != "DMC1" {
		t.Fatalf("routing = kind %v chat %q guild %q channel %q", in.Kind, in.ChatID, in.GuildID, in.ChannelID)
	}
	if in.AuthorID != "U4" || in.AuthorName != "卡罗尔" {
		t.Fatalf("author = %q/%q", in.AuthorID, in.AuthorName)
	}
	if !in.Mentioned || in.Ambient {
		t.Fatalf("mentioned/ambient = %v/%v", in.Mentioned, in.Ambient)
	}
	if in.MessageSeq != 5 {
		t.Fatalf("MessageSeq = %d", in.MessageSeq)
	}

	t.Run("fallback to channel_id", func(t *testing.T) {
		ev := Event{
			Type: "DIRECT_MESSAGE_CREATE", ID: "EV-DM2",
			Data: json.RawMessage(`{"id":"DM2","content":"hi","channel_id":"DMC2","author":{"id":"U5","username":"d"}}`),
		}
		in, ok := NormalizeInbound("bot1", "SELF_NUM", "SELF_OPENID", ev)
		if !ok || in.ChatID != "DMC2" || in.GuildID != "" || in.ChannelID != "DMC2" {
			t.Fatalf("routing = %+v", in)
		}
	})
}

func TestNormalizeInboundFiltersAndMalformed(t *testing.T) {
	baseGroup := func(author string) string {
		return `{"id":"M1","content":"hi","group_openid":"G","author":` + author + `}`
	}
	cases := []struct {
		name string
		ev   Event
	}{
		{name: "group bot author", ev: Event{Type: "GROUP_AT_MESSAGE_CREATE", Data: json.RawMessage(baseGroup(`{"id":"A","member_openid":"A","bot":true}`))}},
		{name: "group self openid", ev: Event{Type: "GROUP_AT_MESSAGE_CREATE", Data: json.RawMessage(baseGroup(`{"id":"A","member_openid":"SELF_OPENID","bot":false}`))}},
		{name: "group self id", ev: Event{Type: "GROUP_AT_MESSAGE_CREATE", Data: json.RawMessage(baseGroup(`{"id":"SELF_NUM","member_openid":"OTHER","bot":false}`))}},
		{name: "group self openid as author id", ev: Event{Type: "GROUP_AT_MESSAGE_CREATE", Data: json.RawMessage(baseGroup(`{"id":"SELF_OPENID","member_openid":"OTHER","bot":false}`))}},
		{name: "c2c self openid", ev: Event{Type: "C2C_MESSAGE_CREATE", Data: json.RawMessage(`{"id":"C1","content":"hi","author":{"id":"SELF_OPENID","user_openid":"SELF_OPENID","bot":false}}`)}},
		{name: "c2c self id fallback", ev: Event{Type: "C2C_MESSAGE_CREATE", Data: json.RawMessage(`{"id":"C2","content":"hi","author":{"id":"SELF_NUM","bot":false}}`)}},
		{name: "guild self id", ev: Event{Type: "MESSAGE_CREATE", Data: json.RawMessage(`{"id":"G1","content":"hi","channel_id":"C1","guild_id":"G","author":{"id":"SELF_NUM"}}`)}},
		{name: "direct bot author", ev: Event{Type: "DIRECT_MESSAGE_CREATE", Data: json.RawMessage(`{"id":"D1","content":"hi","guild_id":"GD","author":{"id":"A","bot":true}}`)}},
		{name: "direct self id", ev: Event{Type: "DIRECT_MESSAGE_CREATE", Data: json.RawMessage(`{"id":"D2","content":"hi","guild_id":"GD","author":{"id":"SELF_NUM","bot":false}}`)}},
		{name: "unknown type", ev: Event{Type: "INTERACTION_CREATE", Data: json.RawMessage(`{"id":"I1"}`)}},
		{name: "non-message type", ev: Event{Type: "GROUP_ADD_ROBOT", ID: "EV", Data: json.RawMessage(`{"group_openid":"G"}`)}},
		{name: "missing message id", ev: Event{Type: "GROUP_AT_MESSAGE_CREATE", Data: json.RawMessage(`{"content":"hi","group_openid":"G","author":{"id":"A","member_openid":"U1"}}`)}},
		{name: "malformed JSON", ev: Event{Type: "GROUP_AT_MESSAGE_CREATE", Data: json.RawMessage(`{"id":`)}},
		{name: "nil data", ev: Event{Type: "GROUP_AT_MESSAGE_CREATE"}},
		{name: "missing chat id", ev: Event{Type: "GROUP_AT_MESSAGE_CREATE", Data: json.RawMessage(`{"id":"M1","content":"hi","author":{"id":"A","member_openid":"U1"}}`)}},
		{name: "missing channel id", ev: Event{Type: "AT_MESSAGE_CREATE", Data: json.RawMessage(`{"id":"M1","content":"hi","guild_id":"G","author":{"id":"A"}}`)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if in, ok := NormalizeInbound("bot1", "SELF_NUM", "SELF_OPENID", tc.ev); ok || in != nil {
				t.Fatalf("expected filtered event, got %+v", in)
			}
		})
	}

	t.Run("empty content with image is kept", func(t *testing.T) {
		ev := Event{
			Type: "GROUP_AT_MESSAGE_CREATE",
			Data: json.RawMessage(`{"id":"MIMG","content":"","group_openid":"G","author":{"id":"A","member_openid":"U1"},"attachments":[{"url":"https://img","content_type":"image/png"}]}`),
		}
		in, ok := NormalizeInbound("bot1", "SELF_NUM", "SELF_OPENID", ev)
		if !ok || in == nil {
			t.Fatal("image-only message was dropped")
		}
		if in.Content != "" || len(in.Attachments) != 1 {
			t.Fatalf("content=%q attachments=%d", in.Content, len(in.Attachments))
		}
	})

	t.Run("legacy group_id chat fallback", func(t *testing.T) {
		ev := Event{
			Type: "GROUP_AT_MESSAGE_CREATE",
			Data: json.RawMessage(`{"id":"MLEGACY","content":"hi","group_id":"OLDG","author":{"id":"A","member_openid":"U1"}}`),
		}
		in, ok := NormalizeInbound("bot1", "SELF_NUM", "SELF_OPENID", ev)
		if !ok || in.ChatID != "OLDG" {
			t.Fatalf("chat = %+v", in)
		}
	})
}

func TestEventDedupKey(t *testing.T) {
	msgData := json.RawMessage(`{"id":"M1","author":{"id":"U1","user_openid":"U1","bot":false},"message_scene":{"ext":["auth_token=x","msg_idx=REFX"]}}`)
	ev1 := Event{Type: "C2C_MESSAGE_CREATE", ID: "OUTER-1", Data: msgData}
	ev2 := Event{Type: "C2C_MESSAGE_CREATE", ID: "OUTER-2", Data: msgData}
	k1, ok1 := EventDedupKey("bot1", ev1)
	k2, ok2 := EventDedupKey("bot1", ev2)
	if !ok1 || !ok2 || k1 != k2 || k1 != "bot1|msg:M1:REFX" {
		t.Fatalf("keys = %q/%v and %q/%v", k1, ok1, k2, ok2)
	}

	evIdx := Event{Type: "C2C_MESSAGE_CREATE", Data: json.RawMessage(`{"id":"M1","msg_idx":"IDXFIELD","message_scene":{"ext":["msg_idx=REFX"]}}`)}
	if k, ok := EventDedupKey("bot1", evIdx); !ok || k != "bot1|msg:M1:IDXFIELD" {
		t.Fatalf("d.msg_idx should take precedence: %q/%v", k, ok)
	}
	evOtherIdx := Event{Type: "C2C_MESSAGE_CREATE", Data: json.RawMessage(`{"id":"M1","message_scene":{"ext":["msg_idx=REFY"]}}`)}
	if k, ok := EventDedupKey("bot1", evOtherIdx); !ok || k == k1 || k != "bot1|msg:M1:REFY" {
		t.Fatalf("different msg_idx key = %q/%v", k, ok)
	}

	if k, ok := EventDedupKey("bot1", Event{Type: "C2C_MESSAGE_CREATE", Data: json.RawMessage(`{"content":"hi"}`)}); ok || k != "" {
		t.Fatalf("missing message id key = %q/%v", k, ok)
	}

	if k, ok := EventDedupKey("bot1", Event{Type: "INTERACTION_CREATE", ID: "EV9"}); !ok || k != "bot1|evt:INTERACTION_CREATE:EV9" {
		t.Fatalf("non-message key = %q/%v", k, ok)
	}
	if k, ok := EventDedupKey("bot1", Event{Type: "GROUP_ADD_ROBOT"}); ok || k != "" {
		t.Fatalf("event without id key = %q/%v", k, ok)
	}
	if k, ok := EventDedupKey("bot1", Event{Type: "INTERACTION_CREATE", ID: "EV10"}); !ok || k != "bot1|evt:INTERACTION_CREATE:EV10" {
		t.Fatalf("non-message key = %q/%v", k, ok)
	}

	in, ok := NormalizeInbound("bot1", "SELF_NUM", "SELF_OPENID", ev1)
	if !ok || in.DedupKey != k1 || in.MsgIdx != "REFX" {
		t.Fatalf("NormalizeInbound key/idx = %+v", in)
	}
}

func TestIsMessageEvent(t *testing.T) {
	messageTypes := []string{
		"GROUP_AT_MESSAGE_CREATE", "GROUP_MESSAGE_CREATE", "C2C_MESSAGE_CREATE",
		"AT_MESSAGE_CREATE", "MESSAGE_CREATE", "DIRECT_MESSAGE_CREATE",
	}
	for _, typ := range messageTypes {
		if !IsMessageEvent(typ) {
			t.Errorf("IsMessageEvent(%q) = false", typ)
		}
	}
	for _, typ := range []string{"READY", "RESUMED", "INTERACTION_CREATE", "GROUP_ADD_ROBOT", "FRIEND_ADD", ""} {
		if IsMessageEvent(typ) {
			t.Errorf("IsMessageEvent(%q) = true", typ)
		}
	}
}

func TestNormalizeInboundTimestampQuotedARK(t *testing.T) {
	ev := Event{
		Type: "C2C_MESSAGE_CREATE", ID: "EV-Q",
		Data: json.RawMessage(`{
			"id":"Q1",
			"content":"回复",
			"message_type":103,
			"message_scene":{"ext":["msg_idx=REFQ"]},
			"author":{"id":"U1","user_openid":"U1","username":"u"},
			"msg_elements":[
				{"message_type":103,"content":"被引用一"},
				{"message_type":103,"content":"被引用二"}
			],
			"ark_data":{"ark_type":"miniapp","fields":{"title":"x"}},
			"timestamp":"not-rfc3339"
		}`),
	}
	in, ok := NormalizeInbound("bot1", "SELF_NUM", "SELF_OPENID", ev)
	if !ok || in == nil {
		t.Fatal("expected inbound")
	}
	if in.MessageType != 103 || in.Quoted != "被引用一\n\n被引用二" {
		t.Fatalf("message_type/quoted = %d/%q", in.MessageType, in.Quoted)
	}
	if !in.Timestamp.Equal(in.ArrivedAt) || in.Timestamp.IsZero() {
		t.Fatalf("bad timestamp should fall back to ArrivedAt: %v vs %v", in.Timestamp, in.ArrivedAt)
	}
	var ark map[string]any
	if err := json.Unmarshal(in.ARK, &ark); err != nil || ark["ark_type"] != "miniapp" {
		t.Fatalf("ARK = %s (%v)", in.ARK, err)
	}
	if in.DedupKey != "bot1|msg:Q1:REFQ" {
		t.Fatalf("DedupKey = %q", in.DedupKey)
	}
	if string(in.Raw) != string(ev.Data) {
		t.Fatal("Raw does not preserve the original d payload")
	}
	if in.GuildID != "" {
		t.Fatalf("unexpected guild id for C2C: %q", in.GuildID)
	}
}
