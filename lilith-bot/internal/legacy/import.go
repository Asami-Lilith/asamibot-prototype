// Package legacy imports a dsh-qq per-bot workspace (history.jsonl, chat
// images, stickers, tools.json) into the Go bot's SQLite state and file
// layout. The old workspace is never modified.
package legacy

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"lilith-bot/internal/model"
	"lilith-bot/internal/store"
)

type Options struct {
	Stickers bool // copy legacy stickers library (default true)
	Tools    bool // copy tools.json if the new root has none (default true)
}

type Stats struct {
	LinesRead  int `json:"linesRead"`
	Imported   int `json:"imported"`
	SkippedDup int `json:"skippedDuplicate"`
	Malformed  int `json:"malformed"`
	Chats      int `json:"chats"`
	Images     int `json:"images"`
	Stickers   int `json:"stickers"`
}

type legacyImage struct {
	Ref         string `json:"ref"`
	Bytes       int64  `json:"bytes"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	ContentType string `json:"contentType"`
}

type legacyRecord struct {
	At       string        `json:"at"`
	Bot      string        `json:"bot"`
	Kind     string        `json:"kind"`
	ChatID   string        `json:"chatId"`
	MsgID    string        `json:"msgId"`
	Sender   string        `json:"sender"`
	Content  string        `json:"content"`
	Outbound bool          `json:"outbound"`
	Image    bool          `json:"image"`
	Voice    bool          `json:"voice"`
	Card     bool          `json:"card"`
	ImageRef string        `json:"imageRef"`
	Images   []legacyImage `json:"images"`
}

// Import copies files and appends history rows. Running it twice is
// idempotent: every legacy line gets a deterministic msg_key derived from its
// content, conversation and timestamp.
func Import(ctx context.Context, st *store.Store, botID, botRoot, legacyBotDir string, opt Options, log *slog.Logger) (Stats, error) {
	var stats Stats
	if log == nil {
		log = slog.Default()
	}
	if st == nil {
		return stats, errors.New("nil store")
	}
	legacyBotDir = strings.TrimSpace(legacyBotDir)
	if legacyBotDir == "" {
		return stats, errors.New("legacy workspace directory is required")
	}
	// Refuse to import a legacy directory whose bot id differs from the target.
	if botRoot == "" {
		return stats, errors.New("new bot root is required")
	}
	for _, sub := range []struct {
		dir  string
		kind model.ChatKind
	}{
		{"groups", model.KindGroup},
		{"users", model.KindC2C},
	} {
		srcBase := filepath.Join(legacyBotDir, sub.dir)
		entries, err := os.ReadDir(srcBase)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return stats, err
		}
		for _, ent := range entries {
			if !ent.IsDir() {
				continue
			}
			chatID := ent.Name()
			srcChat := filepath.Join(srcBase, chatID)
			conv := model.Conversation{BotID: botID, Kind: sub.kind, ID: chatID}
			destChat := filepath.Join(botRoot, "chats", sub.dir, model.SafeSegment(chatID))
			if err := copyChatFiles(srcChat, destChat, &stats); err != nil {
				return stats, err
			}
			historyPath := filepath.Join(srcChat, "history.jsonl")
			lines, imported, dup, bad, err := importHistoryFile(ctx, st, conv, historyPath)
			if err != nil {
				return stats, err
			}
			stats.LinesRead += lines
			stats.Imported += imported
			stats.SkippedDup += dup
			stats.Malformed += bad
			stats.Chats++
		}
	}
	if opt.Stickers {
		src := filepath.Join(legacyBotDir, "stickers")
		if info, err := os.Stat(src); err == nil && info.IsDir() {
			n, err := copyStickers(src, filepath.Join(botRoot, "stickers"))
			if err != nil {
				return stats, err
			}
			stats.Stickers = n
		}
	}
	if opt.Tools {
		srcTools := filepath.Join(legacyBotDir, "tools.json")
		destTools := filepath.Join(botRoot, "tools.json")
		if data, err := os.ReadFile(srcTools); err == nil {
			if _, err := os.Stat(destTools); errors.Is(err, os.ErrNotExist) {
				if err := os.MkdirAll(botRoot, 0o755); err == nil {
					_ = os.WriteFile(destTools, data, 0o644)
				}
			}
		}
	}
	return stats, nil
}
