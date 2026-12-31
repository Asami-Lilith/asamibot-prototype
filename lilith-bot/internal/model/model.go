// Package model contains the transport-neutral types shared by the QQ edge,
// the persistent store, the runtime and the agent.
package model

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// ChatKind is where a conversation lives.
type ChatKind string

const (
	KindGuildChannel ChatKind = "guild_channel"
	KindGuildDM      ChatKind = "guild_dm"
	KindGroup        ChatKind = "group"
	KindC2C          ChatKind = "c2c"
)

func (k ChatKind) Valid() bool {
	switch k {
	case KindGuildChannel, KindGuildDM, KindGroup, KindC2C:
		return true
	}
	return false
}

// Queue implements the per-message passive reply quota.
func (k ChatKind) PassiveLimit() int {
	if k == KindC2C {
		return 4
	}
	return 5
}

// Window is how long after an inbound message a passive reply is accepted.
func (k ChatKind) Window() time.Duration {
	switch k {
	case KindGuildChannel, KindGuildDM:
		return 5 * time.Minute
	default:
		return 60 * time.Minute
	}
}

// Conversation identifies a chat inside one bot.
type Conversation struct {
	BotID string
	Kind  ChatKind
	ID    string
}

func (c Conversation) Key() string { return c.BotID + "|" + string(c.Kind) + "|" + c.ID }

func (c Conversation) Dir() string {
	sub := "groups"
	if c.Kind == KindC2C || c.Kind == KindGuildDM {
		sub = "users"
	}
	return sub + "/" + SafeSegment(c.ID)
}

// SafeSegment mirrors the legacy workspace path sanitisation but keeps an
// injective enough encoding for the openids QQ actually emits.
func SafeSegment(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
		if b.Len() >= 160 {
			break
		}
	}
	if b.Len() == 0 {
		return "_"
	}
	return b.String()
}

type Attachment struct {
	URL          string `json:"url"`
	Filename     string `json:"filename"`
	ContentType  string `json:"content_type"`
	Size         int64  `json:"size"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	VoiceWAVURL  string `json:"voice_wav_url"`
	ASRReferText string `json:"asr_refer_text"`
}

func (a Attachment) IsImage() bool {
	ct := strings.ToLower(a.ContentType)
	if strings.HasPrefix(ct, "image/") {
		return true
	}
	name := strings.ToLower(a.Filename)
	if name == "" && a.URL != "" {
		name = strings.ToLower(a.URL)
	}
	for _, ext := range []string{".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp"} {
		if strings.HasSuffix(name, ext) {
			return true
		}
	}
	return false
}

type Mention struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	IsYou    bool   `json:"is_you"`
	IsAll    bool   `json:"is_all"`
}

// LocalImage is an inbound image already downloaded into this chat's image
// store. Path is absolute and was validated by media.ImageStore.
type LocalImage struct {
	Ref         string `json:"ref"`
	Path        string `json:"path"`
	ContentType string `json:"content_type,omitempty"`
	Width       int    `json:"width,omitempty"`
	Height      int    `json:"height,omitempty"`
	Bytes       int64  `json:"bytes,omitempty"`
}

// Inbound is one normalised user-visible message.
type Inbound struct {
	BotID       string          `json:"bot_id"`
	EventID     string          `json:"event_id"`
	EventType   string          `json:"event_type"`
	MessageID   string          `json:"message_id"`
	MsgIdx      string          `json:"msg_idx,omitempty"`
	Kind        ChatKind        `json:"kind"`
	ChatID      string          `json:"chat_id"`
	GuildID     string          `json:"guild_id,omitempty"`
	ChannelID   string          `json:"channel_id,omitempty"`
	AuthorID    string          `json:"author_id"`
	AuthorName  string          `json:"author_name,omitempty"`
	Content     string          `json:"content"`
	RawContent  string          `json:"raw_content,omitempty"`
	Timestamp   time.Time       `json:"timestamp"`
	MessageSeq  int64           `json:"message_seq,omitempty"`
	MessageType int             `json:"message_type,omitempty"`
	Attachments []Attachment    `json:"attachments,omitempty"`
	LocalImages []LocalImage    `json:"local_images,omitempty"`
	Mentions    []Mention       `json:"mentions,omitempty"`
	Mentioned   bool            `json:"mentioned"`
	Ambient     bool            `json:"ambient,omitempty"`
	Quoted      string          `json:"quoted,omitempty"`
	ARK         json.RawMessage `json:"ark,omitempty"`
	Raw         json.RawMessage `json:"raw,omitempty"`
	DedupKey    string          `json:"dedup_key"`
	InboxSeq    int64           `json:"inbox_seq,omitempty"`
	ArrivedAt   time.Time       `json:"arrived_at"`
}

// Conversation returns the conversation key for this message.
func (m Inbound) Conversation() Conversation {
	return Conversation{BotID: m.BotID, Kind: m.Kind, ID: m.ChatID}
}

// DisplaySender is used when building LLM history/context lines.
func (m Inbound) DisplaySender() string {
	if m.AuthorName != "" {
		return m.AuthorName
	}
	if m.AuthorID != "" {
		return m.AuthorID
	}
	return "unknown"
}

// DedupKeyForMessage is shared by the gateway and tests.
func DedupKeyForMessage(botID, msgID, msgIdx string) string {
	return fmt.Sprintf("%s|msg:%s:%s", botID, msgID, msgIdx)
}

// HistoryRecord is one persisted conversation message.
type HistoryRecord struct {
	ID       int64           `json:"id"`
	ConvKey  string          `json:"conv_key,omitempty"`
	MsgKey   string          `json:"msg_key"`
	Role     string          `json:"role"` // user | assistant | system
	SenderID string          `json:"sender_id,omitempty"`
	Sender   string          `json:"sender,omitempty"`
	Content  string          `json:"content"`
	Kind     string          `json:"kind,omitempty"` // text | image | voice | card | command | notice
	At       time.Time       `json:"at"`
	Meta     json.RawMessage `json:"meta,omitempty"`
	Outbound bool            `json:"outbound,omitempty"`
}

// ChatInfo is a lightweight list entry for qq_list_chats.
type ChatInfo struct {
	Key      string    `json:"key"`
	BotID    string    `json:"bot_id"`
	Kind     ChatKind  `json:"kind"`
	ChatID   string    `json:"chat_id"`
	Title    string    `json:"title"`
	Messages int64     `json:"messages"`
	LastAt   time.Time `json:"last_at"`
}
