// Command lilith-bot runs the Go QQ bot or its small operational tools.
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
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"lilith-bot/internal/app"
	"lilith-bot/internal/config"
	"lilith-bot/internal/legacy"
	"lilith-bot/internal/llm"
	"lilith-bot/internal/media"
	"lilith-bot/internal/memory"
	"lilith-bot/internal/qq"
	"lilith-bot/internal/search"
	"lilith-bot/internal/store"
	"lilith-bot/internal/style"
)

const usage = "usage: lilith-bot <run|doctor|style-check|arcade-preview|panels|memory-mcp|memory-refresh|memory-targets|import-legacy|version> [flags]\n" +
	"       lilith-bot config validate [-config path] | panels [-config path] [-scope all|group|c2c] [-apply]"

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "run":
		err = cmdRun(os.Args[2:])
	case "doctor":
		err = cmdDoctor(os.Args[2:])
	case "style-check":
		err = cmdStyleCheck(os.Args[2:])
	case "arcade-preview":
		err = cmdArcadePreview(os.Args[2:])
	case "panels":
		err = cmdPanels(os.Args[2:], os.Stdout)
	case "memory-mcp":
		err = cmdMemoryMCP(os.Args[2:])
	case "memory-refresh":
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		err = cmdMemoryRefresh(ctx, os.Args[2:], os.Stdout)
		stop()
	case "memory-targets":
		err = cmdMemoryTargets(os.Args[2:], os.Stdout)
	case "config":
		err = cmdConfig(os.Args[2:], os.Stdout)
	case "import-legacy":
		err = cmdImportLegacy(os.Args[2:])
	case "version":
		fmt.Println("lilith-bot", app.Version)
		return
	case "-h", "--help", "help":
		fmt.Println("lilith-bot", app.Version, "— Go QQ bot runtime")
		fmt.Println("commands: run | doctor | style-check | arcade-preview | panels | memory-mcp | memory-refresh | memory-targets | config validate | import-legacy | version")
		return
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func cmdImportLegacy(args []string) error {
	fs := flag.NewFlagSet("import-legacy", flag.ContinueOnError)
	cfgPath := fs.String("config", "config.json", "path to config.json")
	botID := fs.String("bot", "", "bot id (required)")
	legacyDir := fs.String("legacy", "", "legacy per-bot workspace dir (the one containing groups/, tools.json, ...)")
	noStickers := fs.Bool("no-stickers", false, "do not copy the legacy sticker library")
	noTools := fs.Bool("no-tools", false, "do not copy legacy tools.json")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *botID == "" || *legacyDir == "" {
		return errors.New("-bot and -legacy are required")
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}
	var found *config.BotConfig
	for i := range cfg.Bots {
		if cfg.Bots[i].ID == *botID {
			found = &cfg.Bots[i]
			break
		}
	}
	if found == nil {
		return fmt.Errorf("unknown bot %q in config", *botID)
	}
	root := filepath.Join(cfg.DataDir, "bots", *botID)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	// Importing while the bot is running would race with the mirror writer.
	lf, err := os.OpenFile(filepath.Join(root, "LOCK"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lf.Close()
	if err := unix.Flock(int(lf.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return fmt.Errorf("bot %s is running; stop it before importing (lock held)", *botID)
	}
	defer unix.Flock(int(lf.Fd()), unix.LOCK_UN)
	mirror := cfg.History.MirrorJSONL == nil || *cfg.History.MirrorJSONL
	st, err := store.Open(filepath.Join(root, "state.db"), *botID, store.OpenOptions{MirrorJSONL: mirror, MirrorRoot: root})
	if err != nil {
		return err
	}
	defer st.Close()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	stats, err := legacy.Import(context.Background(), st, *botID, root, *legacyDir, legacy.Options{Stickers: !*noStickers, Tools: !*noTools}, log)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(stats)
}

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	cfgPath := fs.String("config", "config.json", "path to config.json")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}
	a, err := app.New(cfg)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := a.Start(ctx); err != nil {
		_ = a.Stop(context.Background())
		return err
	}
	<-ctx.Done()
	sctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	if err := a.Stop(sctx); err != nil {
		return err
	}
	return nil
}

func cmdDoctor(args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	cfgPath := fs.String("config", "config.json", "path to config.json")
	live := fs.Bool("live", false, "also call the QQ token endpoint, LLM and SearXNG")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}
	fmt.Println("config:", cfg.Path)
	fmt.Println("mode:", cfg.Mode, "| dataDir:", cfg.DataDir, "| skills:", cfg.SkillsDir)
	fmt.Println("agent model:", cfg.Agent.Model, "| baseURL:", cfg.Agent.BaseURL, "| effort:", cfg.Agent.ReasoningEffort)
	fmt.Println("api key present:", cfg.Agent.APIKey != "" || cfg.Env.Get(cfg.Agent.APIKeyEnv) != "", "(env", cfg.Agent.APIKeyEnv+")")
	fmt.Println("search:", cfg.Search.BaseURL)
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	for _, b := range cfg.Bots {
		if !b.IsEnabled() {
			fmt.Printf("bot %-8s %-8s disabled\n", b.ID, b.Name)
			continue
		}
		fmt.Printf("bot %-8s %-8s appId=%s secretEnv=%s secret=%v intents=%d root=%s\n", b.ID, b.Name, b.AppID, b.SecretEnv,
			cfg.BotSecret(b) != "", cfg.BotIntents(b), filepath.Join(cfg.DataDir, "bots", b.ID))
		persona := b.Persona
		if persona == "" {
			persona = cfg.Persona.Default
		}
		_, perr := os.Stat(filepath.Join(cfg.SkillsDir, persona, "SKILL.md"))
		ttsCfg := cfg.BotTTS(b)
		ttsState := "off"
		if ttsCfg.IsEnabled() {
			if t, err := media.NewTTS(ttsCfg, cfg.Env.Get, quiet); err == nil {
				ttsState = fmt.Sprintf("mode=%s maxChars=%d available=%v", ttsCfg.Mode, t.MaxChars(), t.Available())
			} else {
				ttsState = "error: " + err.Error()
			}
		}
		fmt.Printf("  persona=%s skillFile=%v tts=%s\n", persona, perr == nil, ttsState)
		if cfg.Dragon.IsEnabled() && cfg.Dragon.BotID == b.ID {
			_, serr := os.Stat(cfg.Dragon.ScriptPath)
			_, derr := os.Stat(cfg.Dragon.PackageSrc)
			fmt.Printf("  dragon=designated script=%v package=%v\n", serr == nil, derr == nil)
		}
		if cfg.Bangumi.IsEnabled() {
			_, berr := os.Stat(cfg.Bangumi.DB)
			fmt.Printf("  bangumi db=%v\n", berr == nil)
		}
	}
	if !*live {
		fmt.Println("live checks skipped (pass -live to call endpoints; no secrets are printed)")
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	for _, b := range cfg.Bots {
		if !b.IsEnabled() {
			continue
		}
		auth := qq.NewAuth(cfg.Gateway, b.AppID, cfg.BotSecret(b), quiet)
		if _, err := auth.Token(ctx); err != nil {
			return fmt.Errorf("bot %s token: %w", b.ID, err)
		}
		fmt.Println("qq token ok:", b.ID)
	}
	client := llm.New(cfg.Agent, cfg.AgentAPIKey(config.BotConfig{}), cfg.Agent.Model, quiet)
	comp, err := client.Chat(ctx, llm.Request{Messages: []llm.Message{llm.TextMessage("user", "只回复 ok")}}, "lilith-doctor", nil)
	if err != nil {
		return fmt.Errorf("llm: %w", err)
	}
	fmt.Println("llm ok, reply:", strings.TrimSpace(comp.Content))
	sc := search.New(cfg.Search, "lilith-bot-doctor")
	if sc.Available() {
		res, err := sc.Search(ctx, "qq bot", 1, "general")
		if err != nil {
			return fmt.Errorf("search: %w", err)
		}
		fmt.Println("searxng ok, results:", len(res))
	}
	return nil
}

func cmdStyleCheck(args []string) error {
	fs := flag.NewFlagSet("style-check", flag.ContinueOnError)
	file := fs.String("file", "", "file to check (default stdin)")
	sanitize := fs.Bool("sanitize", false, "also print sanitized text")
	asJSON := fs.Bool("json", false, "JSON output")
	if err := fs.Parse(args); err != nil {
		return err
	}
	var data []byte
	var err error
	if *file != "" {
		data, err = os.ReadFile(*file)
	} else {
		data, err = io.ReadAll(os.Stdin)
	}
	if err != nil {
		return err
	}
	report := style.Check(string(data))
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		return enc.Encode(map[string]any{"report": report, "sanitized": func() string {
			if *sanitize {
				s, _ := style.Sanitize(string(data))
				return s
			}
			return ""
		}()})
	}
	fmt.Print(style.FormatReport(report))
	if *sanitize {
		s, changes := style.Sanitize(string(data))
		fmt.Printf("\n--- sanitized (%d changes) ---\n%s\n", len(changes), s)
	}
	return nil
}

func cmdMemoryMCP(args []string) error {
	fs := flag.NewFlagSet("memory-mcp", flag.ContinueOnError)
	cfgPath := fs.String("config", "config.json", "path to config.json")
	botID := fs.String("bot", "", "bot id (required)")
	conv := fs.String("conv", "", "optional conv_key to restrict this MCP server to one conversation")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *botID == "" {
		return errors.New("-bot is required")
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}
	var found *config.BotConfig
	for i := range cfg.Bots {
		if cfg.Bots[i].ID == *botID {
			found = &cfg.Bots[i]
			break
		}
	}
	if found == nil {
		return fmt.Errorf("unknown bot %q in config", *botID)
	}
	root := filepath.Join(cfg.DataDir, "bots", *botID)
	// stdout is the MCP channel: all logging for this process must go to stderr
	// or be discarded.
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc, err := memory.Open(filepath.Join(root, "memory.db"), *botID, cfg.Memory, log)
	if err != nil {
		return err
	}
	defer svc.Close()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return memory.ServeMCP(ctx, svc, memory.MCPOptions{ConvKey: *conv}, os.Stdin, os.Stdout)
}
