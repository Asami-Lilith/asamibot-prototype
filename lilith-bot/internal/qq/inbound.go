package qq

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"lilith-bot/internal/model"
)

var messageEventTypes = map[string]bool{
	"GROUP_AT_MESSAGE_CREATE": true,
	"GROUP_MESSAGE_CREATE":    true,
	"C2C_MESSAGE_CREATE":      true,
	"AT_MESSAGE_CREATE":       true,
	"MESSAGE_CREATE":          true,
	"DIRECT_MESSAGE_CREATE":   true,
}

// IsMessageEvent reports whether an event type carries a user-visible message.
func IsMessageEvent(typ string) bool { return messageEventTypes[typ] }

type eventAuthor struct {
	ID             string `json:"id"`
	Username       string `json:"username"`
	MemberOpenID   string `json:"member_openid"`
	UserOpenID     string `json:"user_openid"`
	MemberNickname string `json:"member_nickname"`
	Bot            bool   `json:"bot"`
}

type eventMember struct {
	Nick string `json:"nick"`
}

type eventMention struct {
	ID           string `json:"id"`
	Username     string `json:"username"`
	MemberOpenID string `json:"member_openid"`
	UserOpenID   string `json:"user_openid"`
	IsYou        bool   `json:"is_you"`
	Scope        string `json:"scope"`
}

type eventMessageScene struct {
	Source string   `json:"source"`
	Ext    []string `json:"ext"`
}

type eventMsgElement struct {
	Content     string `json:"content"`
	MessageType int    `json:"message_type"`
}

// messageData is the common shape of the six message events. Fields not used
// by a given event type stay empty.
type messageData struct {
	ID           string             `json:"id"`
	Content      string             `json:"content"`
	GroupOpenID  string             `json:"group_openid"`
	GroupID      string             `json:"group_id"`
	ChannelID    string             `json:"channel_id"`
	GuildID      string             `json:"guild_id"`
	Timestamp    string             `json:"timestamp"`
	MessageType  int                `json:"message_type"`
	Seq          int64              `json:"seq"`
	MsgIdx       string             `json:"msg_idx"`
	Author       *eventAuthor       `json:"author"`
	Member       *eventMember       `json:"member"`
	Attachments  []model.Attachment `json:"attachments"`
	Mentions     []eventMention     `json:"mentions"`
	MessageScene *eventMessageScene `json:"message_scene"`
	MsgElements  []eventMsgElement  `json:"msg_elements"`
	ArkData      json.RawMessage    `json:"ark_data"`
}

func (d messageData) msgIdx() string {
	if d.MsgIdx != "" {
		return d.MsgIdx
	}
	if d.MessageScene != nil {
		for _, kv := range d.MessageScene.Ext {
			if strings.HasPrefix(kv, "msg_idx=") {
				return strings.TrimPrefix(kv, "msg_idx=")
			}
		}
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func dedupKeyForMessageData(botID string, d *messageData) (string, bool) {
	if d.ID == "" {
		return "", false
	}
	return model.DedupKeyForMessage(botID, d.ID, d.msgIdx()), true
}

// EventDedupKey returns the durable idempotency key for an event. Message
// events use bot|msg:<message id>:<msg_idx>; every other event uses the outer
// event id. The bool is false when the necessary id is absent.
func EventDedupKey(botID string, ev Event) (string, bool) {
	if IsMessageEvent(ev.Type) {
		var d messageData
		if len(ev.Data) == 0 || json.Unmarshal(ev.Data, &d) != nil {
			return "", false
		}
		return dedupKeyForMessageData(botID, &d)
	}
	if ev.ID == "" {
		return "", false
	}
	return fmt.Sprintf("%s|evt:%s:%s", botID, ev.Type, ev.ID), true
}

var mentionMarkupRE = regexp.MustCompile(`<@!?([^>\s]+)>`)

func cleanMentionMarkup(content string) string {
	return strings.TrimSpace(mentionMarkupRE.ReplaceAllString(content, ""))
}

func contentMentionsOneOf(content string, ids ...string) bool {
	for _, id := range ids {
		if id == "" {
			continue
		}
		if strings.Contains(content, "<@"+id+">") || strings.Contains(content, "<@!"+id+">") {
			return true
		}
	}
	return false
}

func mentionedIsYou(raw []eventMention) bool {
	for _, m := range raw {
		if m.IsYou {
			return true
		}
	}
	return false
}

func mapMentions(raw []eventMention, rawContent string) []model.Mention {
	if len(raw) == 0 {
		if strings.Contains(rawContent, "<@all>") || strings.Contains(rawContent, "<@!all>") {
			return []model.Mention{{ID: "all", IsAll: true}}
		}
		return nil
	}
	out := make([]model.Mention, 0, len(raw))
	hasAll := false
	for _, m := range raw {
		id := firstNonEmpty(m.MemberOpenID, m.ID, m.UserOpenID)
		isAll := strings.EqualFold(m.Scope, "all") || strings.EqualFold(id, "all") || strings.EqualFold(m.MemberOpenID, "all")
		if isAll {
			hasAll = true
		}
		out = append(out, model.Mention{
			ID:       id,
			Username: m.Username,
			IsYou:    m.IsYou,
			IsAll:    isAll,
		})
	}
	if !hasAll && (strings.Contains(rawContent, "<@all>") || strings.Contains(rawContent, "<@!all>")) {
		out = append(out, model.Mention{ID: "all", IsAll: true})
	}
	return out
}

func authorIsSelf(a eventAuthor, selfID, selfOpenID string) bool {
	if a.Bot {
		return true
	}
	for _, id := range []string{a.ID, a.MemberOpenID, a.UserOpenID} {
		if id == "" {
			continue
		}
		if (selfID != "" && id == selfID) || (selfOpenID != "" && id == selfOpenID) {
			return true
		}
	}
	return false
}

// NormalizeInbound turns a gateway message event into the transport-neutral
// model.Inbound. It returns false for non-message events, malformed events,
// bot-authored/own messages, and events without a usable chat or message id.
func NormalizeInbound(botID, selfID, selfOpenID string, ev Event) (*model.Inbound, bool) {
	if !IsMessageEvent(ev.Type) || len(ev.Data) == 0 {
		return nil, false
	}
	var d messageData
	if err := json.Unmarshal(ev.Data, &d); err != nil {
		return nil, false
	}
	if d.ID == "" {
		return nil, false
	}
	var a eventAuthor
	if d.Author != nil {
		a = *d.Author
	}
	if authorIsSelf(a, selfID, selfOpenID) {
		return nil, false
	}

	key, ok := dedupKeyForMessageData(botID, &d)
	if !ok {
		return nil, false
	}

	var kind model.ChatKind
	var chatID, guildID, channelID, authorID, authorName string
	switch ev.Type {
	case "GROUP_AT_MESSAGE_CREATE", "GROUP_MESSAGE_CREATE":
		kind = model.KindGroup
		chatID = firstNonEmpty(d.GroupOpenID, d.GroupID)
		authorID = firstNonEmpty(a.MemberOpenID, a.ID)
		authorName = firstNonEmpty(a.MemberNickname, a.Username)

	case "C2C_MESSAGE_CREATE":
		kind = model.KindC2C
		chatID = firstNonEmpty(a.UserOpenID, a.ID)
		authorID = firstNonEmpty(a.UserOpenID, a.ID)
		authorName = a.Username

	case "AT_MESSAGE_CREATE", "MESSAGE_CREATE":
		kind = model.KindGuildChannel
		channelID = d.ChannelID
		guildID = d.GuildID
		chatID = d.ChannelID
		authorID = a.ID
		authorName = a.Username
		if d.Member != nil && d.Member.Nick != "" {
			authorName = d.Member.Nick
		}

	case "DIRECT_MESSAGE_CREATE":
		kind = model.KindGuildDM
		guildID = d.GuildID
		channelID = d.ChannelID
		chatID = firstNonEmpty(d.GuildID, d.ChannelID)
		authorID = a.ID
		authorName = a.Username
		if d.Member != nil && d.Member.Nick != "" {
			authorName = d.Member.Nick
		}

	default:
		return nil, false
	}
	if chatID == "" {
		return nil, false
	}

	for i, m := range d.Mentions {
		for _, id := range []string{m.ID, m.MemberOpenID, m.UserOpenID} {
			if id != "" && (id == selfID || id == selfOpenID) {
				d.Mentions[i].IsYou = true
			}
		}
	}
	mentioned := false
	switch ev.Type {
	case "GROUP_AT_MESSAGE_CREATE", "C2C_MESSAGE_CREATE", "AT_MESSAGE_CREATE", "DIRECT_MESSAGE_CREATE":
		mentioned = true
	case "GROUP_MESSAGE_CREATE":
		mentioned = mentionedIsYou(d.Mentions) || contentMentionsOneOf(d.Content, selfOpenID)
	case "MESSAGE_CREATE":
		mentioned = mentionedIsYou(d.Mentions) || contentMentionsOneOf(d.Content, selfID, selfOpenID)
	}
	ambient := (ev.Type == "GROUP_MESSAGE_CREATE" || ev.Type == "MESSAGE_CREATE") && !mentioned

	arrived := time.Now()
	ts := arrived
	if d.Timestamp != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, d.Timestamp); err == nil {
			ts = parsed
		} else if parsed, err := time.Parse(time.RFC3339, d.Timestamp); err == nil {
			ts = parsed
		}
	}

	var quoted strings.Builder
	for _, el := range d.MsgElements {
		if strings.TrimSpace(el.Content) == "" {
			continue
		}
		if quoted.Len() > 0 {
			quoted.WriteString("\n\n")
		}
		quoted.WriteString(el.Content)
	}

	raw := make(json.RawMessage, len(ev.Data))
	copy(raw, ev.Data)

	var ark json.RawMessage
	if len(d.ArkData) > 0 && strings.TrimSpace(string(d.ArkData)) != "null" {
		ark = make(json.RawMessage, len(d.ArkData))
		copy(ark, d.ArkData)
	}

	var attachments []model.Attachment
	if len(d.Attachments) > 0 {
		attachments = append(attachments, d.Attachments...)
	}

	msgIdx := d.msgIdx()
	in := &model.Inbound{
		BotID:       botID,
		EventID:     ev.ID,
		EventType:   ev.Type,
		MessageID:   d.ID,
		MsgIdx:      msgIdx,
		Kind:        kind,
		ChatID:      chatID,
		GuildID:     guildID,
		ChannelID:   channelID,
		AuthorID:    authorID,
		AuthorName:  authorName,
		Content:     cleanMentionMarkup(d.Content),
		RawContent:  d.Content,
		Timestamp:   ts,
		MessageSeq:  d.Seq,
		MessageType: d.MessageType,
		Attachments: attachments,
		Mentions:    mapMentions(d.Mentions, d.Content),
		Mentioned:   mentioned,
		Ambient:     ambient,
		Quoted:      quoted.String(),
		ARK:         ark,
		Raw:         raw,
		DedupKey:    key,
		ArrivedAt:   arrived,
	}
	return in, true
}
