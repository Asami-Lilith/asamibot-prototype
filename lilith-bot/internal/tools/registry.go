package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ExternalTool / ExternalProvider decouple the registry from the MCP client
// implementation; the app adapts internal/external.Manager to this.
type ExternalTool struct {
	Name        string
	Description string
	InputSchema json.RawMessage
}

type ExternalResult struct {
	Text    string
	IsError bool
}

type ExternalProvider interface {
	Tools() []ExternalTool
	Call(ctx context.Context, name string, args json.RawMessage) (ExternalResult, error)
}

type Registry struct {
	mu       sync.RWMutex
	builtins map[string]Tool
	services *Services
	cfg      ConfigView
	log      *slog.Logger
	ext      ExternalProvider

	cacheMu sync.Mutex
	cache   map[string]botToolsCache
}

type ConfigView struct {
	HotReloadMs int
}

type botToolsCache struct {
	lastCheck time.Time
	modTime   time.Time
	size      int64
	path      string
	sel       selection
}

type selection struct {
	hasFile  bool
	enabled  []string // empty means no explicit allow-list
	disabled []string
}

func NewRegistry(services *Services, log *slog.Logger) *Registry {
	if log == nil {
		log = slog.Default()
	}
	r := &Registry{builtins: map[string]Tool{}, services: services, log: log, cache: map[string]botToolsCache{}}
	if services != nil {
		r.cfg.HotReloadMs = services.Config.Tools.HotReloadMs
		if r.cfg.HotReloadMs <= 0 {
			r.cfg.HotReloadMs = 1500
		}
	}
	r.registerBuiltins()
	return r
}

// SetExternal installs the MCP provider (before serving turns).
func (r *Registry) SetExternal(p ExternalProvider) {
	r.mu.Lock()
	r.ext = p
	r.mu.Unlock()
}

func (r *Registry) register(t Tool) {
	r.mu.Lock()
	r.builtins[t.Name()] = t
	r.mu.Unlock()
}

func (r *Registry) Has(name string) bool {
	r.mu.RLock()
	_, ok := r.builtins[name]
	r.mu.RUnlock()
	return ok
}

func (r *Registry) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.builtins))
	for n := range r.builtins {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func matchPattern(pattern, name string) bool {
	if pattern == "*" || pattern == name {
		return true
	}
	if strings.HasSuffix(pattern, "*") {
		return strings.HasPrefix(name, strings.TrimSuffix(pattern, "*"))
	}
	return false
}

func matchesAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if matchPattern(p, name) {
			return true
		}
	}
	return false
}

// enabled reports whether a tool name is allowed for this bot. Built-ins are
// on by default (unless bot.tools exists); external MCP tools must be
// explicitly listed.
func (r *Registry) enabled(botID, name string, builtin bool) bool {
	sel := r.selection(botID)
	if matchesAny(sel.disabled, name) {
		return false
	}
	// Capability gating: a tool is only offered if this bot actually has the
	// backing service (per-bot TTS mode, per-bot dragon, per-bot media).
	if builtin && r.services != nil {
		ext := r.services.botExtensions(botID)
		switch name {
		case "qq_dragon_image":
			if ext.Dragon == nil {
				return false
			}
		case "qq_send_voice":
			if ext.TTS == nil {
				return false
			}
		case "qq_sticker":
			if ext.Stickers == nil && (ext.Aigengtu == nil || !ext.Aigengtu.Available()) {
				return false
			}
		case "qq_arcade", "qq_arcade_image":
			if !r.services.Config.Commands.Enabled || strings.EqualFold(strings.TrimSpace(r.services.Config.Mode), "observe") {
				return false
			}
		}
	}
	botPatterns := r.botPatterns(botID)
	if len(sel.enabled) > 0 {
		return matchesAny(sel.enabled, name)
	}
	if len(botPatterns) > 0 {
		return matchesAny(botPatterns, name)
	}
	return builtin
}

func (r *Registry) botPatterns(botID string) []string {
	if r.services == nil {
		return nil
	}
	return r.services.BotToolPatterns[botID]
}

type fileSelection struct {
	Enabled  []string `json:"enabled"`
	Disabled []string `json:"disabled"`
}

func (r *Registry) selection(botID string) selection {
	if r.services == nil {
		return selection{}
	}
	root := r.services.BotRoots[botID]
	if root == "" {
		return selection{}
	}
	path := filepath.Join(root, "tools.json")
	r.cacheMu.Lock()
	defer r.cacheMu.Unlock()
	c, ok := r.cache[botID]
	now := time.Now()
	if ok && c.path == path && now.Sub(c.lastCheck) < time.Duration(r.cfg.HotReloadMs)*time.Millisecond {
		return c.sel
	}
	if !ok || c.path != path {
		c = botToolsCache{path: path, lastCheck: now}
	}
	st, err := os.Stat(path)
	if err != nil {
		c.lastCheck = now
		c.modTime = time.Time{}
		c.size = 0
		c.sel = selection{hasFile: false}
		r.cache[botID] = c
		return c.sel
	}
	if c.sel.hasFile && st.ModTime().Equal(c.modTime) && st.Size() == c.size {
		c.lastCheck = now
		r.cache[botID] = c
		return c.sel
	}
	data, err := os.ReadFile(path)
	if err != nil {
		r.log.Warn("tools.file.read_failed", "bot", botID, "err", err)
		c.lastCheck = now
		r.cache[botID] = c
		return c.sel
	}
	var fs fileSelection
	if err := json.Unmarshal(data, &fs); err != nil {
		r.log.Warn("tools.file.parse_failed", "bot", botID, "err", err)
		c.lastCheck = now
		c.modTime = st.ModTime()
		c.size = st.Size()
		r.cache[botID] = c
		return c.sel
	}
	c.modTime, c.size, c.lastCheck = st.ModTime(), st.Size(), now
	c.sel = selection{hasFile: true, enabled: fs.Enabled, disabled: fs.Disabled}
	r.cache[botID] = c
	r.log.Info("tools.file.loaded", "bot", botID, "enabled", fs.Enabled, "disabled", fs.Disabled)
	return c.sel
}

func (r *Registry) externalTools() []ExternalTool {
	r.mu.RLock()
	ext := r.ext
	r.mu.RUnlock()
	if ext == nil {
		return nil
	}
	out := ext.Tools()
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Specs returns the OpenAI-facing tool schemas for one bot, sorted by name.
func (r *Registry) Specs(botID string) []Spec {
	r.mu.RLock()
	names := make([]string, 0, len(r.builtins))
	tools := make(map[string]Tool, len(r.builtins))
	for n, t := range r.builtins {
		names = append(names, n)
		tools[n] = t
	}
	r.mu.RUnlock()
	sort.Strings(names)
	var out []Spec
	for _, n := range names {
		if !r.enabled(botID, n, true) {
			continue
		}
		t := tools[n]
		out = append(out, Spec{Name: t.Name(), Description: t.Description(), Parameters: t.Parameters()})
	}
	for _, et := range r.externalTools() {
		if !r.enabled(botID, et.Name, false) {
			continue
		}
		schema := et.InputSchema
		if len(schema) == 0 {
			schema = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		out = append(out, Spec{Name: et.Name, Description: et.Description, Parameters: schema})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (r *Registry) Execute(ctx context.Context, botID string, env *Env, name string, args json.RawMessage) (Result, error) {
	r.mu.RLock()
	t, ok := r.builtins[name]
	ext := r.ext
	r.mu.RUnlock()
	if ok {
		if !r.enabled(botID, name, true) {
			return Result{}, fmt.Errorf("tool %q is disabled for bot %q", name, botID)
		}
		if env == nil {
			return Result{}, errors.New("nil tool env")
		}
		if env.Services == nil {
			env.Services = r.services
		}
		return t.Execute(ctx, env, args)
	}
	if ext != nil && strings.HasPrefix(name, "mcp.") {
		if !r.enabled(botID, name, false) {
			return Result{}, fmt.Errorf("tool %q is disabled for bot %q", name, botID)
		}
		res, err := ext.Call(ctx, name, args)
		if err != nil {
			return Result{}, err
		}
		text := res.Text
		if res.IsError && !strings.HasPrefix(text, "工具") {
			text = "工具返回错误：" + text
		}
		return Result{Text: text}, nil
	}
	return Result{}, fmt.Errorf("unknown tool %q", name)
}

// helpers for built-ins

func decodeArgs(raw json.RawMessage, dst any) error {
	if len(strings.TrimSpace(string(raw))) == 0 {
		raw = json.RawMessage(`{}`)
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("参数不是合法 JSON: %w", err)
	}
	return nil
}

func schema(s string) json.RawMessage { return json.RawMessage(s) }
