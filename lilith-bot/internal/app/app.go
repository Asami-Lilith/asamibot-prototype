// Package app wires the bot runtime: config, logging, stores, QQ API/gateway,
// tools, memory, agent runners, per-conversation actors and admin endpoints.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"lilith-bot/internal/agent"
	"lilith-bot/internal/config"
	"lilith-bot/internal/external"
	"lilith-bot/internal/llm"
	"lilith-bot/internal/logging"
	"lilith-bot/internal/memory"
	"lilith-bot/internal/metrics"
	"lilith-bot/internal/outbound"
	"lilith-bot/internal/qq"
	"lilith-bot/internal/runtime"
	"lilith-bot/internal/safefetch"
	"lilith-bot/internal/search"
	"lilith-bot/internal/store"
	"lilith-bot/internal/tools"
)

const Version = "0.10.1"

type botRuntime struct {
	cfg          config.BotConfig
	root         string
	store        *store.Store
	api          *qq.API
	auth         *qq.Auth
	gateway      *qq.Gateway
	bundle       *runtime.BotBundle
	memory       *memory.Service
	updater      *memory.Updater
	lock         *fileLock
	sender       *outbound.Sender
	bundleSelfID string
}

type App struct {
	cfg     *config.Loaded
	logs    *logging.Bundle
	log     *slog.Logger
	started time.Time

	ctx    context.Context
	cancel context.CancelFunc

	bots     map[string]*botRuntime
	botOrder []string
	manager  *runtime.Manager
	registry *tools.Registry
	services *tools.Services
	search   *search.Client
	fetcher  *safefetch.Client
	persona  *agent.PersonaLoader
	mu       sync.Mutex
	gwWg     sync.WaitGroup
	admin    *http.Server
	adminMu  sync.Mutex
	extras   []func()
	extByBot map[string]tools.BotExtensions
	roleLast map[string]time.Time
	roleMu   sync.Mutex
	ext      *external.Manager
	extReady bool
	stopOnce sync.Once
}

// New builds the app (opens stores, acquires locks). Call Start to run.
func New(cfg *config.Loaded) (*App, error) {
	logs, err := logging.New(cfg.Logging)
	if err != nil {
		return nil, err
	}
	a := &App{cfg: cfg, logs: logs, log: logs.Logger, started: time.Now(), bots: map[string]*botRuntime{},
		extByBot: map[string]tools.BotExtensions{}, roleLast: map[string]time.Time{}}
	ua := cfg.Gateway.UserAgent
	if ua == "" {
		ua = "lilith-bot/1.0"
	}
	a.fetcher = safefetch.New(ua)
	a.search = search.New(cfg.Search, ua)
	a.persona = agent.NewPersonaLoader(cfg.SkillsDir, cfg.Persona.MaxChars)
	a.services = &tools.Services{Config: cfg.Config, Search: a.search, Fetcher: a.fetcher,
		BotRoots: map[string]string{}, BotToolPatterns: map[string][]string{}}

	// One shared logger-backed context for construction.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, bc := range cfg.Bots {
		if !bc.IsEnabled() {
			a.log.Info("app.bot.disabled", "bot", bc.ID)
			continue
		}
		root := filepath.Join(cfg.DataDir, "bots", bc.ID)
		if err := os.MkdirAll(root, 0o755); err != nil {
			a.closeOnError()
			return nil, err
		}
		lock, err := acquireLock(root)
		if err != nil {
			a.closeOnError()
			return nil, fmt.Errorf("bot %s: %w", bc.ID, err)
		}
		mirror := cfg.History.MirrorJSONL == nil || *cfg.History.MirrorJSONL
		st, err := store.Open(filepath.Join(root, "state.db"), bc.ID, store.OpenOptions{MirrorJSONL: mirror, MirrorRoot: root})
		if err != nil {
			lock.Release()
			a.closeOnError()
			return nil, fmt.Errorf("bot %s store: %w", bc.ID, err)
		}
		// Ensure a default tools.json exists without overwriting user edits.
		toolsPath := filepath.Join(root, "tools.json")
		if _, err := os.Stat(toolsPath); errors.Is(err, os.ErrNotExist) {
			_ = os.WriteFile(toolsPath, []byte("{\n  \"disabled\": []\n}\n"), 0o644)
		}
		secret := cfg.BotSecret(bc)
		auth := qq.NewAuth(cfg.Gateway, bc.AppID, secret, a.log)
		api := qq.NewAPIWithAuth(cfg.Gateway, auth, a.log)
		b := &botRuntime{cfg: bc, root: root, store: st, api: api, auth: auth, lock: lock}
		// Identity fetch is best-effort; normalization falls back to env ids.
		if self, err := api.GetSelf(ctx); err == nil {
			b.bundleSelfID = self.ID
		} else {
			a.log.Warn("app.self.fetch_failed", "bot", bc.ID, "err", err)
		}
		selfOpen := cfg.BotOpenID(bc)
		a.services.BotRoots[bc.ID] = root
		a.services.BotToolPatterns[bc.ID] = bc.Tools
		// Memory.
		if cfg.Memory.IsEnabled() {
			ms, err := memory.Open(filepath.Join(root, "memory.db"), bc.ID, cfg.Memory, a.log)
			if err != nil {
				b.close()
				a.closeOnError()
				return nil, fmt.Errorf("bot %s memory: %w", bc.ID, err)
			}
			b.memory = ms
		}
		a.bots[bc.ID] = b
		a.botOrder = append(a.botOrder, bc.ID)
		a.log.Info("app.bot.opened", "bot", bc.ID, "root", root, "app_id", bc.AppID, "self_id", b.bundleSelfID, "self_openid_set", selfOpen != "")
	}
	// Runner & sender per bot.
	for _, id := range a.botOrder {
		b := a.bots[id]
		b.sender = outbound.New(b.api, b.store, cfg.Outbound, cfg.Markdown, a.log)
	}
	// Shared extension services (media/external) are constructed after bots
	// exist because they need per-bot roots.
	if err := a.setupExtensions(ctx); err != nil {
		a.closeOnError()
		return nil, err
	}
	a.registry = tools.NewRegistry(a.services, a.log)
	if a.ext != nil {
		a.registry.SetExternal(externalAdapter{m: a.ext})
	}
	// Style guard client (optional).
	var guard *styleGuard
	if cfg.Style.IsEnabled() {
		guard = &styleGuard{cfg: cfg.Style, log: a.log}
		if cfg.Style.IsRewrite() {
			sc := cfg.Agent
			sc.ReasoningEffort = "low"
			sc.MaxTokens = 2000
			off := false
			sc.Stream = &off
			sc.RetryMax = 1
			guard.client = llm.New(sc, cfg.AgentAPIKey(config.BotConfig{}), sc.Model, a.log)
		}
	}
	defaultClient := llm.New(cfg.Agent, cfg.AgentAPIKey(config.BotConfig{}), cfg.Agent.Model, a.log)
	a.manager = runtime.NewManager(cfg, a.log)
	a.manager.IngestImages = a.ingestImages
	a.manager.RoleCommand = a.roleCommand
	personaFor := map[string]string{}
	for _, id := range a.botOrder {
		b := a.bots[id]
		bc := b.cfg
		personaFor[id] = bc.Persona
		client := defaultClient
		if bc.Model != cfg.Agent.Model || bc.Reasoning != "" && bc.Reasoning != cfg.Agent.ReasoningEffort || bc.MaxTokens > 0 {
			ac := cfg.Agent
			if bc.Model != "" {
				ac.Model = bc.Model
			}
			if bc.Reasoning != "" {
				ac.ReasoningEffort = bc.Reasoning
			}
			if bc.MaxTokens > 0 {
				ac.MaxTokens = bc.MaxTokens
			}
			client = llm.New(ac, cfg.AgentAPIKey(bc), ac.Model, a.log)
		}
		runner := agent.NewRunner(defaultClient, b.store, b.sender, a.registry, a.persona, personaFor, cfg.Agent, cfg.History, a.log)
		if client != defaultClient {
			runner.Clients[id] = client
		}
		runner.Memory = b.memory
		if guard != nil {
			runner.Style = guard
		}
		// Background memory extractor.
		if b.memory != nil && cfg.Memory.IsAutoUpdate() && cfg.Memory.IsEnabled() {
			uc := cfg.Agent
			uc.Model = bc.Model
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
			mc := llm.New(uc, cfg.AgentAPIKey(bc), uc.Model, a.log)
			b.updater = memory.NewUpdater(b.memory, mc, a.log)
			runner.MemoryUpdater = b.updater
		}
		b.bundle = &runtime.BotBundle{ID: bc.ID, Name: bc.Name, Cfg: bc, Store: b.store, API: b.api, Sender: b.sender,
			Runner: runner, SelfID: b.bundleSelfID, SelfOpenID: selfOpenID(cfg, bc)}
		a.manager.AddBot(b.bundle)
		b.gateway = qq.NewGateway(cfg.Gateway, b.auth, bc.AppID, cfg.BotIntents(bc), a.log)
		b.gateway.Handler = func(ctx context.Context, ev qq.Event) error {
			return a.manager.HandleGateway(ctx, id, ev)
		}
		b.gateway.OnReady = func(session string) {
			a.log.Info("gateway.ready", "bot", id, "session", session)
		}
		b.gateway.OnError = func(err error) {
			a.log.Warn("gateway.error", "bot", id, "err", err)
		}
	}
	return a, nil
}

// helpers accessing unexported fields through botRuntime extension below.

// The self-id is stored on botRuntime in app_ext.go via embedded struct.
// (Defined in app_ext to keep this file readable.)

func selfOpenID(cfg *config.Loaded, b config.BotConfig) string {
	if b.OpenIDEnv != "" {
		return cfg.Env.Get(b.OpenIDEnv)
	}
	return cfg.Env.Get("BOT_OPENID")
}

// Start launches admin, recovery, memory workers and gateways.
func (a *App) Start(ctx context.Context) error {
	a.ctx, a.cancel = context.WithCancel(ctx)
	// Memory updaters first so recovered turns can enqueue immediately.
	for _, id := range a.botOrder {
		if a.bots[id].updater != nil {
			a.bots[id].updater.Start(a.ctx)
		}
	}
	if err := a.manager.Start(a.ctx); err != nil {
		a.cancel()
		return err
	}
	go a.maintenanceLoop(a.ctx)
	if a.cfg.Admin.IsEnabled() {
		if err := a.startAdmin(); err != nil {
			a.cancel()
			return err
		}
	}
	for _, id := range a.botOrder {
		b := a.bots[id]
		a.gwWg.Add(1)
		go func(b *botRuntime, id string) {
			defer a.gwWg.Done()
			// The manager and gateway share the app context; shutdown cancels
			// both. A permanent gateway error is logged and reflected in
			// /readyz, other bots keep running.
			if err := b.gateway.Run(a.ctx); err != nil && a.ctx.Err() == nil {
				a.log.Error("gateway.stopped", "bot", id, "err", err)
			}
		}(b, id)
	}
	a.log.Info("app.started", "version", Version, "mode", a.cfg.Mode, "bots", len(a.botOrder))
	return nil
}

// Wait blocks until the context is cancelled.
func (a *App) Wait(ctx context.Context) error {
	<-ctx.Done()
	return nil
}

func (a *App) closeOnError() {
	for _, id := range a.botOrder {
		if b, ok := a.bots[id]; ok {
			b.close()
		}
	}
	a.runExtras()
	if a.logs != nil {
		_ = a.logs.Close()
	}
}

func (b *botRuntime) close() {
	if b.store != nil {
		_ = b.store.Close()
	}
	if b.memory != nil {
		_ = b.memory.Close()
	}
	if b.lock != nil {
		b.lock.Release()
	}
}

// Stop is graceful and idempotent.
func (a *App) Stop(ctx context.Context) error {
	var firstErr error
	a.stopOnce.Do(func() {
		firstErr = a.stop(ctx)
	})
	return firstErr
}

func (a *App) stop(ctx context.Context) error {
	var errs []error
	if a.cancel != nil {
		a.cancel()
	}
	a.adminMu.Lock()
	srv := a.admin
	a.adminMu.Unlock()
	if srv != nil {
		sctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		if err := srv.Shutdown(sctx); err != nil {
			errs = append(errs, err)
		}
		cancel()
	}
	done := make(chan struct{})
	go func() { a.gwWg.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
		errs = append(errs, ctx.Err())
	}
	if a.manager != nil {
		if err := a.manager.Stop(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	for _, id := range a.botOrder {
		b := a.bots[id]
		if b.updater != nil {
			b.updater.Close()
		}
	}
	a.runExtras()
	for _, ext := range a.extByBot {
		if ext.Bangumi != nil {
			_ = ext.Bangumi.Close()
		}
	}
	for _, id := range a.botOrder {
		a.bots[id].close()
	}
	if a.logs != nil {
		_ = a.logs.Close()
	}
	return errors.Join(errs...)
}

func (a *App) runExtras() {
	for _, fn := range a.extras {
		fn()
	}
	a.extras = nil
}

// ---------------------------------------------------------------------------
// admin HTTP

func (a *App) startAdmin() error {
	listen := a.cfg.Admin.Listen
	if listen == "" {
		listen = "127.0.0.1:15420"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", a.handleHealth(true))
	mux.HandleFunc("/readyz", a.handleHealth(false))
	mux.HandleFunc("/metrics", a.handleMetrics)
	if a.cfg.Admin.IsPprof() {
		mux.HandleFunc("/debug/pprof/", pprof.Index)
		mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
		mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
		mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
		mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	}
	srv := &http.Server{Addr: listen, Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	ln, err := newListener(listen)
	if err != nil {
		return fmt.Errorf("admin listen %s: %w", listen, err)
	}
	a.adminMu.Lock()
	a.admin = srv
	a.adminMu.Unlock()
	go func() {
		a.log.Info("admin.listening", "addr", listen)
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			a.log.Error("admin.serve", "err", err)
		}
	}()
	return nil
}

func (a *App) handleHealth(always bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		bots := map[string]any{}
		allReady := true
		for _, id := range a.botOrder {
			b := a.bots[id]
			ready, lastSeq, reconnects := b.gateway.Status()
			if !b.gateway.IsReady() {
				allReady = false
			}
			var counts map[string]int64
			if st, err := b.store.Stats(r.Context()); err == nil {
				counts = st
			}
			bots[id] = map[string]any{"ready": ready || b.gateway.IsReady(), "last_seq": lastSeq, "reconnects": reconnects,
				"intents": a.cfg.BotIntents(b.cfg), "inbox": counts["inbox"], "history": counts["history"], "chat": counts["chats"]}
		}
		status := http.StatusOK
		state := "ok"
		if !always && !allReady {
			status = http.StatusServiceUnavailable
			state = "not_ready"
		}
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": state, "version": Version, "mode": a.cfg.Mode,
			"uptime_seconds": int(time.Since(a.started).Seconds()), "bots": bots,
			"log_dropped": a.logs.Dropped()})
	}
}

func (a *App) handleMetrics(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	var sb strings.Builder
	metrics.WritePrometheus(&sb)
	fmt.Fprintf(&sb, "lilith_log_dropped_total %d\n", a.logs.Dropped())
	fmt.Fprintf(&sb, "lilith_uptime_seconds %d\n", int(time.Since(a.started).Seconds()))
	_, _ = w.Write([]byte(sb.String()))
}

// Ready reports whether every enabled bot's gateway is ready.
func (a *App) Ready() bool {
	if len(a.botOrder) == 0 {
		return false
	}
	for _, id := range a.botOrder {
		if !a.bots[id].gateway.IsReady() {
			return false
		}
	}
	return true
}
