// Package tools contains the per-bot tool registry and the built-in QQ tools.
package tools

import (
	"context"
	"encoding/json"

	"lilith-bot/internal/memory"
	"lilith-bot/internal/model"
	"lilith-bot/internal/outbound"
	"lilith-bot/internal/store"
)

// Spec is the OpenAI-facing tool schema.
type Spec struct {
	Name        string
	Description string
	Parameters  json.RawMessage
}

// Result is what a tool returns to the model. Images are local paths that the
// agent may inject into the next vision turn. Sent=true means this tool caused
// at least one QQ message to be delivered.
type Result struct {
	Text    string
	Images  []string
	EndTurn bool
	Sent    bool
}

// Env binds a tool call to the current bot and conversation. Tools must never
// accept a different target from model arguments.
type Env struct {
	BotID      string
	Conv       model.Conversation
	Trigger    *model.Inbound
	TurnKey    string
	TriggerKey string
	MsgID      string
	Sender     *outbound.Sender
	Store      *store.Store
	Memory     *memory.Service
	Services   *Services
}

type Tool interface {
	Name() string
	Description() string
	Parameters() json.RawMessage
	Execute(ctx context.Context, env *Env, args json.RawMessage) (Result, error)
}
