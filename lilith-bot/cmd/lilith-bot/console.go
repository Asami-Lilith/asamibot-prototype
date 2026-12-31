package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"lilith-bot/internal/config"
	"lilith-bot/internal/llm"
	"lilith-bot/internal/memory"
	"lilith-bot/internal/model"
	"lilith-bot/internal/store"
)

const (
	memoryRefreshMinLimit = 4
	memoryRefreshMaxLimit = 1000
)

func cmdConfig(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("config requires a subcommand: validate")
	}
	switch args[0] {
	case "validate":
		return cmdConfigValidate(args[1:], stdout)
	default:
		return fmt.Errorf("unknown config subcommand %q", args[0])
	}
}

// cmdConfigValidate loads the candidate config through the same defaults,
// path, env and validation pipeline used by run. It prints no config values.
func cmdConfigValidate(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("config validate", flag.ContinueOnError)
	cfgPath := fs.String("config", "config.json", "path to candidate config.json")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	if _, err := config.Load(*cfgPath); err != nil {
		return err
	}
	_, err := fmt.Fprintln(stdout, "config ok")
	return err
}

type memoryRefreshUpdated struct {
	Status   string `json:"status"`
	Bot      string `json:"bot"`
	Conv     string `json:"conv"`
	Messages int    `json:"messages"`
	Users    int    `json:"users"`
	Cards    int    `json:"cards"`
}

type memoryRefreshSkipped struct {
	Status   string `json:"status"`
	Bot      string `json:"bot"`
	Conv     string `json:"conv"`
	Reason   string `json:"reason"`
	Messages int    `json:"messages"`
}

func cmdMemoryRefresh(ctx context.Context, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("memory-refresh", flag.ContinueOnError)
	cfgPath := fs.String("config", "config.json", "path to config.json")
	botID := fs.String("bot", "", "bot id (required)")
	conv := fs.String("conv", "", "full conversation key <bot>|<kind>|<chat id> (required)")
	limitFlag := fs.Int("limit", 0, "recent messages to read (0 uses memory.updateRecentMessages; 4..1000)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	if *botID == "" {
		return errors.New("-bot is required")
	}
	if *conv == "" {
		return errors.New("-conv is required")
	}
	if err := validateRefreshConv(*conv, *botID); err != nil {
		return err
	}
	// Reject a bad explicit -limit before touching config or databases.
	if *limitFlag != 0 {
		if _, err := resolveRecentLimit(*limitFlag, 0); err != nil {
			return err
		}
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}
	bot, ok := findBot(cfg, *botID)
	if !ok {
		return fmt.Errorf("unknown bot %q in config", *botID)
	}
	if !cfg.Memory.IsEnabled() {
		return fmt.Errorf("memory is disabled for bot %q (memory.enabled is false)", bot.ID)
	}
	limit, err := resolveRecentLimit(*limitFlag, cfg.Memory.UpdateRecentMessages)
	if err != nil {
		return err
	}
	root := filepath.Join(cfg.DataDir, "bots", bot.ID)
	st, available, err := openExistingStore(filepath.Join(root, "state.db"), bot.ID)
	if err != nil {
		return fmt.Errorf("bot %s: open state.db: %w", bot.ID, err)
	}
	if !available {
		return fmt.Errorf("bot %s: state.db does not exist (start the bot once or check dataDir)", bot.ID)
	}
	readCtx, cancelRead := context.WithTimeout(ctx, 5*time.Second)
	recent, err := st.RecentHistory(readCtx, *conv, limit)
	cancelRead()
	if cerr := st.Close(); err == nil && cerr != nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("bot %s: read recent history for %s: %w", bot.ID, *conv, err)
	}
	job, reason, ok := memory.BuildUpdateJob(*conv, recent)
	if !ok {
		// Skipped before memory.db is opened, so a skip has no side effects.
		return writeJSON(stdout, memoryRefreshSkipped{
			Status: "skipped", Bot: bot.ID, Conv: *conv, Reason: reason, Messages: 0,
		})
	}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc, err := memory.Open(filepath.Join(root, "memory.db"), bot.ID, cfg.Memory, quiet)
	if err != nil {
		return fmt.Errorf("bot %s: open memory.db: %w", bot.ID, err)
	}
	defer svc.Close()
	uc := memoryUpdateAgentConfig(cfg, bot)
	client := llm.New(uc, cfg.AgentAPIKey(bot), uc.Model, quiet)
	updater := memory.NewUpdater(svc, client, quiet)
	timeout := time.Duration(cfg.Memory.UpdateTimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	refreshCtx, cancelRefresh := context.WithTimeout(ctx, timeout)
	defer cancelRefresh()
	// Refresh bypasses memory.autoUpdate: a manual refresh is explicitly
	// requested, while the enable/auto gates for Process are unchanged.
	if err := updater.Refresh(refreshCtx, job); err != nil {
		return fmt.Errorf("memory refresh failed for bot %s conv %s: %w", bot.ID, *conv, err)
	}
	cards, err := svc.List(ctx, *conv, false)
	if err != nil {
		return fmt.Errorf("bot %s: list memory cards: %w", bot.ID, err)
	}
	return writeJSON(stdout, memoryRefreshUpdated{
		Status: "updated", Bot: bot.ID, Conv: *conv,
		Messages: len(job.SourceMsgIDs), Users: len(job.AllowedUsers), Cards: len(cards),
	})
}

// memoryUpdateAgentConfig mirrors the updater LLM settings built in
// internal/app/app.go for the background memory worker, so a manual refresh
// sends the same model/effort/token/timeout/retry shape.
func memoryUpdateAgentConfig(cfg *config.Loaded, bot config.BotConfig) config.AgentConfig {
	uc := cfg.Agent
	uc.Model = bot.Model
	if uc.Model == "" {
		uc.Model = cfg.Agent.Model
	}
	if cfg.Memory.UpdateModel != "" {
		uc.Model = cfg.Memory.UpdateModel
	}
	if cfg.Memory.UpdateReasoningEffort != "" {
		uc.ReasoningEffort = cfg.Memory.UpdateReasoningEffort
	}
	if cfg.Memory.UpdateMaxTokens > 0 {
		uc.MaxTokens = cfg.Memory.UpdateMaxTokens
	}
	uc.TimeoutMs = cfg.Memory.UpdateTimeoutMs
	uc.RequestTimeoutMs = cfg.Memory.UpdateTimeoutMs
	uc.RetryMax = 1
	off := false
	uc.Stream = &off
	return uc
}

func resolveRecentLimit(flagLimit, cfgLimit int) (int, error) {
	if flagLimit != 0 {
		if flagLimit < memoryRefreshMinLimit || flagLimit > memoryRefreshMaxLimit {
			return 0, fmt.Errorf("-limit must be 0 (use memory.updateRecentMessages) or between %d and %d (got %d)",
				memoryRefreshMinLimit, memoryRefreshMaxLimit, flagLimit)
		}
		return flagLimit, nil
	}
	if cfgLimit <= 0 {
		cfgLimit = 24
	}
	if cfgLimit < memoryRefreshMinLimit || cfgLimit > memoryRefreshMaxLimit {
		return 0, fmt.Errorf("memory.updateRecentMessages must be between %d and %d (got %d)",
			memoryRefreshMinLimit, memoryRefreshMaxLimit, cfgLimit)
	}
	return cfgLimit, nil
}

func validateRefreshConv(conv, botID string) error {
	parts := strings.SplitN(conv, "|", 3)
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return errors.New("-conv must be a full conversation key: <bot>|<kind>|<chat id>")
	}
	if parts[0] != botID {
		return fmt.Errorf("-conv belongs to bot %q, not -bot %q", parts[0], botID)
	}
	return nil
}

type memoryTargetsOutput struct {
	Bots []memoryTargetBot `json:"bots"`
}

type memoryTargetBot struct {
	ID        string              `json:"id"`
	Name      string              `json:"name"`
	Enabled   bool                `json:"enabled"`
	Available bool                `json:"available"`
	Groups    []memoryTargetGroup `json:"groups"`
}

type memoryTargetGroup struct {
	Key      string `json:"key"`
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	Messages int64  `json:"messages"`
	LastAt   string `json:"lastAt"`
}

func cmdMemoryTargets(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("memory-targets", flag.ContinueOnError)
	cfgPath := fs.String("config", "config.json", "path to config.json")
	botID := fs.String("bot", "", "only list this bot id (default: all configured bots)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}
	bots := cfg.Bots
	if *botID != "" {
		bot, ok := findBot(cfg, *botID)
		if !ok {
			return fmt.Errorf("unknown bot %q in config", *botID)
		}
		bots = []config.BotConfig{bot}
	}
	out := memoryTargetsOutput{Bots: make([]memoryTargetBot, 0, len(bots))}
	for _, b := range bots {
		entry := memoryTargetBot{
			ID: b.ID, Name: b.Name, Enabled: b.IsEnabled(),
			Groups: make([]memoryTargetGroup, 0),
		}
		root := filepath.Join(cfg.DataDir, "bots", b.ID)
		st, available, err := openExistingStore(filepath.Join(root, "state.db"), b.ID)
		if err != nil {
			return fmt.Errorf("bot %s: open state.db: %w", b.ID, err)
		}
		if !available {
			out.Bots = append(out.Bots, entry)
			continue
		}
		readCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		chats, err := st.ListChats(readCtx)
		cancel()
		if cerr := st.Close(); err == nil && cerr != nil {
			err = cerr
		}
		if err != nil {
			return fmt.Errorf("bot %s: list chats: %w", b.ID, err)
		}
		entry.Available = true
		for _, c := range chats {
			// ListChats orders by last_at DESC; filtering keeps that order.
			if c.Kind != model.KindGroup && c.Kind != model.KindGuildChannel {
				continue
			}
			entry.Groups = append(entry.Groups, memoryTargetGroup{
				Key: c.Key, Kind: string(c.Kind), Title: c.Title, Messages: c.Messages, LastAt: formatLastAt(c.LastAt),
			})
		}
		out.Bots = append(out.Bots, entry)
	}
	return writeJSON(stdout, out)
}

func findBot(cfg *config.Loaded, id string) (config.BotConfig, bool) {
	for _, b := range cfg.Bots {
		if b.ID == id {
			return b, true
		}
	}
	return config.BotConfig{}, false
}

// openExistingStore opens an existing state.db without creating one, without
// mirroring history JSONL and without taking the bot LOCK. Callers only issue
// reads. store.Open itself still runs its idempotent schema setup and may
// create SQLite WAL/SHM sidecar files, which running bots also use.
func openExistingStore(path, botID string) (*store.Store, bool, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, false, errors.New("state.db is not a regular file")
	}
	st, err := store.Open(path, botID, store.OpenOptions{MirrorJSONL: false})
	if err != nil {
		return nil, false, err
	}
	return st, true, nil
}

func formatLastAt(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}
