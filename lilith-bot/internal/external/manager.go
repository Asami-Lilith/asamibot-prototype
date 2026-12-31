package external

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"lilith-bot/internal/config"
)

const (
	defaultWatchInterval = 2500 * time.Millisecond
	defaultCallTimeout   = 30 * time.Second
	defaultStartTimeout  = 15 * time.Second
)

// plugin is the mutable state of one discovered plugin directory. The
// directory path is its identity. callMu serializes tool calls and every
// process lifecycle transition for this plugin.
type plugin struct {
	dir string

	callMu sync.Mutex

	mu          sync.Mutex
	name        string
	version     string
	manifest    manifest
	fingerprint string
	valid       bool
	enabled     bool
	removed     bool
	reloading   bool
	restarts    int // consecutive failures since the last successful call/pull
	available   bool
	lastError   string
	tools       []ToolInfo
	client      *mcpClient
}

// Manager discovers and supervises MCP stdio plugins under cfg.Dir.
//
// Lifecycle in brief:
//   - Start performs one synchronous scan (including handshakes, bounded by
//     StartTimeoutMs and its ctx), then returns. A watcher goroutine rescans
//     every WatchIntervalMs using an internal lifecycle context.
//   - Start's ctx only bounds startup handshakes. Close cancels the internal
//     lifecycle context and kills every plugin process.
//   - Calls to the same plugin are serialized; calls to different plugins run
//     concurrently. A call failure (timeout, cancellation, dead process,
//     malformed result) kills the process and restarts it from its manifest,
//     up to MaxRestarts consecutive failures before the plugin is marked
//     unavailable. The watcher retries unavailable plugins; a successful pull
//     or a successful tool call resets the failure counter.
type Manager struct {
	log *slog.Logger

	enabled       bool
	dir           string
	dirSet        bool
	watchInterval time.Duration
	callTimeout   time.Duration
	startTimeout  time.Duration
	maxRestarts   int

	ctx    context.Context
	cancel context.CancelFunc

	scanMu sync.Mutex // serializes scans (Start, watcher, Reload, Close cleanup)

	mu        sync.Mutex
	plugins   map[string]*plugin // keyed by absolute plugin directory
	started   bool
	closed    bool
	watchDone chan struct{}
}

// NewManager builds a plugin manager. cfg.Dir is the plugin root and each
// plugin lives in <cfg.Dir>/<name>/plugin.json. When cfg.Enabled is explicitly
// false every method is an inert no-op (Call returns an error and Plugins is
// empty). Zero-valued durations take their defaults: WatchIntervalMs 2500ms,
// CallTimeoutMs 30000ms, StartTimeoutMs 15000ms. MaxRestarts is used as
// configured (config.Defaults supplies 3); negative values are clamped to 0.
func NewManager(cfg config.PluginsConfig, log *slog.Logger) *Manager {
	if log == nil {
		log = slog.Default()
	}
	m := &Manager{
		log:       log,
		enabled:   cfg.IsEnabled(),
		plugins:   make(map[string]*plugin),
		started:   false,
		watchDone: nil,
	}
	if m.enabled && strings.TrimSpace(cfg.Dir) != "" {
		if abs, err := filepath.Abs(cfg.Dir); err == nil {
			m.dir = filepath.Clean(abs)
			m.dirSet = true
		}
	}
	m.watchInterval = defaultWatchInterval
	if cfg.WatchIntervalMs > 0 {
		m.watchInterval = time.Duration(cfg.WatchIntervalMs) * time.Millisecond
	}
	m.callTimeout = defaultCallTimeout
	if cfg.CallTimeoutMs > 0 {
		m.callTimeout = time.Duration(cfg.CallTimeoutMs) * time.Millisecond
	}
	m.startTimeout = defaultStartTimeout
	if cfg.StartTimeoutMs > 0 {
		m.startTimeout = time.Duration(cfg.StartTimeoutMs) * time.Millisecond
	}
	m.maxRestarts = cfg.MaxRestarts
	if m.maxRestarts < 0 {
		m.maxRestarts = 0
	}
	m.ctx, m.cancel = context.WithCancel(context.Background())
	return m
}

// Start scans the plugin root once synchronously and then returns, leaving a
// background watcher running. Plugin-specific failures and scan errors never
// fail Start (scan errors are logged and retried by the watcher); plugin
// failures are reported through Plugins(). LastError. Start only returns an
// error for manager misconfiguration: a closed manager or an empty plugins
// directory. Start is idempotent; calling it after Close returns an error.
//
// ctx only bounds the initial handshakes: cancelling it afterwards does not
// affect running plugins. A cancelled ctx for the initial scan simply leaves
// the scan incomplete; the watcher picks plugins up on its next tick.
func (m *Manager) Start(ctx context.Context) error {
	if !m.enabled {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return errors.New("external: manager closed")
	}
	if m.started {
		m.mu.Unlock()
		return nil
	}
	if !m.dirSet {
		m.mu.Unlock()
		return errors.New("external: plugins dir is empty")
	}
	m.started = true
	done := make(chan struct{})
	m.watchDone = done
	m.mu.Unlock()

	if err := m.scan(ctx); err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		m.log.Warn("external.scan_failed", "dir", m.dir, "err", err)
	}

	go func() {
		defer close(done)
		m.watch()
	}()
	return nil
}

func (m *Manager) watch() {
	t := time.NewTicker(m.watchInterval)
	defer t.Stop()
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-t.C:
			if err := m.scan(m.ctx); err != nil && m.ctx.Err() == nil {
				m.log.Warn("external.scan_failed", "dir", m.dir, "err", err)
			}
		}
	}
}

// Reload forces a synchronous rescan using ctx for handshakes. New plugins are
// started, changed manifests reloaded, removed plugins unloaded and
// unavailable plugins retried. It returns an error when the manager is closed,
// not started, or ctx is cancelled before the scan completes.
func (m *Manager) Reload(ctx context.Context) error {
	if !m.enabled {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	m.mu.Lock()
	started, closed := m.started, m.closed
	m.mu.Unlock()
	if closed {
		return errors.New("external: manager closed")
	}
	if !started {
		return errors.New("external: manager not started")
	}
	return m.scan(ctx)
}

// Plugins returns a deep-copied snapshot of all discovered plugins sorted by
// name then directory. Unavailable, disabled and invalid entries are included;
// consumers must check Available and should skip entries whose LastError
// explains a duplicate name. After Close the snapshot is empty.
func (m *Manager) Plugins() []PluginInfo {
	if !m.enabled {
		return nil
	}
	m.mu.Lock()
	list := make([]*plugin, 0, len(m.plugins))
	for _, p := range m.plugins {
		list = append(list, p)
	}
	m.mu.Unlock()

	out := make([]PluginInfo, 0, len(list))
	for _, p := range list {
		p.mu.Lock()
		if p.removed {
			p.mu.Unlock()
			continue
		}
		info := PluginInfo{
			Name:      p.name,
			Version:   p.version,
			Dir:       p.dir,
			LastError: p.lastError,
			Available: p.available && p.valid && p.client != nil && p.client.isAlive(),
		}
		if len(p.tools) > 0 {
			info.Tools = make([]ToolInfo, len(p.tools))
			for i, t := range p.tools {
				info.Tools[i] = ToolInfo{
					Name:        t.Name,
					Description: t.Description,
					InputSchema: cloneRaw(t.InputSchema),
				}
			}
		}
		p.mu.Unlock()
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Dir < out[j].Dir
	})
	return out
}

// Call invokes the tool qualifiedName (mcp.<plugin>.<tool>) with a JSON object
// args. Calls to one plugin are serialized; different plugins run
// concurrently. Each call is bounded by cfg.CallTimeoutMs (default 30s) and by
// ctx. On timeout, cancellation, dead process or malformed result the plugin
// process is killed and restarted from its manifest and an error is returned;
// the call is never retried automatically. A tool-level isError result is
// returned as CallResult.IsError with a nil error.
func (m *Manager) Call(ctx context.Context, qualifiedName string, args json.RawMessage) (CallResult, error) {
	if !m.enabled {
		return CallResult{}, errors.New("external: plugins are disabled")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	pluginName, toolName, err := splitQualifiedName(qualifiedName)
	if err != nil {
		return CallResult{}, err
	}
	argRaw, err := normalizeArguments(args)
	if err != nil {
		return CallResult{}, fmt.Errorf("external: tool %q: %w", qualifiedName, err)
	}
	if err := ctx.Err(); err != nil {
		return CallResult{}, fmt.Errorf("external: tool %q: %w", qualifiedName, err)
	}

	p := m.lookupPlugin(pluginName)
	if p == nil {
		return CallResult{}, fmt.Errorf("external: %w: %q", ErrUnknownTool, qualifiedName)
	}

	p.callMu.Lock()
	defer p.callMu.Unlock()

	// The call may have waited behind another call on this plugin. If its
	// context expired while queued, do not send the request at all (and do not
	// restart a healthy process for a call that never happened).
	if err := ctx.Err(); err != nil {
		return CallResult{}, fmt.Errorf("external: tool %q: %w", qualifiedName, err)
	}

	p.mu.Lock()
	name := p.name
	valid := p.valid
	enabled := p.enabled
	removed := p.removed
	avail := p.available
	cl := p.client
	lastErr := p.lastError
	fingerprint := p.fingerprint
	known := false
	for _, t := range p.tools {
		if t.Name == toolName {
			known = true
			break
		}
	}
	p.mu.Unlock()

	if removed || !valid || m.ctx.Err() != nil || m.isClosed() {
		return CallResult{}, fmt.Errorf("external: plugin %q is not running", name)
	}
	if !enabled {
		return CallResult{}, fmt.Errorf("external: plugin %q is disabled", name)
	}
	if cl == nil || !avail {
		if lastErr != "" {
			return CallResult{}, fmt.Errorf("external: plugin %q is unavailable: %s", name, lastErr)
		}
		return CallResult{}, fmt.Errorf("external: plugin %q is unavailable", name)
	}
	if !known {
		return CallResult{}, fmt.Errorf("external: %w: %q", ErrUnknownTool, qualifiedName)
	}
	if !cl.isAlive() {
		// The process died while idle: handle it like a crash.
		return CallResult{}, m.handleCallFailure(p, cl, fingerprint, toolName, errors.New("plugin process is not running"), ctx, ctx)
	}

	callCtx, cancel := context.WithTimeout(ctx, m.callTimeout)
	defer cancel()
	stop := context.AfterFunc(m.ctx, cancel)
	defer stop()

	raw, err := cl.request(callCtx, "tools/call", map[string]any{
		"name":      toolName,
		"arguments": argRaw,
	})
	if err != nil {
		var rpcErr *RPCError
		if errors.As(err, &rpcErr) {
			// A JSON-RPC error means the server is alive; the call itself
			// failed. Do not restart the process for it.
			return CallResult{}, fmt.Errorf("external: plugin %q tool %q: %w", name, toolName, rpcErr)
		}
		return CallResult{}, m.handleCallFailure(p, cl, fingerprint, toolName, err, ctx, callCtx)
	}
	res, perr := parseCallResult(raw)
	if perr != nil {
		return CallResult{}, m.handleCallFailure(p, cl, fingerprint, toolName, perr, ctx, callCtx)
	}
	p.mu.Lock()
	if p.client == cl {
		p.restarts = 0
		p.lastError = ""
	}
	p.mu.Unlock()
	return res, nil
}

func (m *Manager) lookupPlugin(name string) *plugin {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.plugins {
		p.mu.Lock()
		match := p.valid && !p.removed && p.name == name
		p.mu.Unlock()
		if match {
			return p
		}
	}
	return nil
}

func splitQualifiedName(name string) (string, string, error) {
	rest, ok := strings.CutPrefix(name, ToolPrefix)
	if !ok || rest == "" {
		return "", "", fmt.Errorf("external: %w: %q (expected mcp.<plugin>.<tool>)", ErrUnknownTool, name)
	}
	pluginName, toolName, ok := strings.Cut(rest, ".")
	if !ok || pluginName == "" || toolName == "" {
		return "", "", fmt.Errorf("external: %w: %q (expected mcp.<plugin>.<tool>)", ErrUnknownTool, name)
	}
	return pluginName, toolName, nil
}

func normalizeArguments(args json.RawMessage) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(args)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return json.RawMessage(`{}`), nil
	}
	if !json.Valid(trimmed) {
		return nil, errors.New("arguments are not valid JSON")
	}
	if trimmed[0] != '{' {
		return nil, errors.New("arguments must be a JSON object")
	}
	return append(json.RawMessage(nil), trimmed...), nil
}

// startFailure carries both a loggable reason and a fuller detail (reason plus
// stderr tail) recorded in PluginInfo.LastError.
type startFailure struct {
	reason string
	detail string
}

func (e *startFailure) Error() string { return e.detail }

// launch validates the manifest's executable/cwd, starts the process and runs
// the MCP handshake. parent bounds the whole operation via StartTimeoutMs.
func (m *Manager) launch(man manifest, dir string, parent context.Context) (*mcpClient, []ToolInfo, *startFailure) {
	if err := parent.Err(); err != nil {
		return nil, nil, &startFailure{reason: err.Error(), detail: err.Error()}
	}
	sctx, cancel := context.WithTimeout(parent, m.startTimeout)
	defer cancel()
	spec, err := buildLaunchSpec(dir, man)
	if err != nil {
		return nil, nil, &startFailure{reason: err.Error(), detail: err.Error()}
	}
	cl, err := startMCPClient(man.Name, spec, m.log)
	if err != nil {
		return nil, nil, &startFailure{reason: err.Error(), detail: err.Error()}
	}
	tools, err := cl.handshake(sctx)
	if err != nil {
		cl.terminate()
		reason := err.Error()
		return nil, nil, &startFailure{reason: reason, detail: withStderr(reason, cl.stderrTail())}
	}
	return cl, tools, nil
}

// startAndRecord starts the process and records the outcome in p. The caller
// must hold p.callMu. On success the plugin becomes available and its failure
// counter resets. On failure it becomes unavailable; retry=true counts the
// failed start as another consecutive failure.
func (m *Manager) startAndRecord(p *plugin, man manifest, parent context.Context, retry bool) {
	cl, tools, fail := m.launch(man, p.dir, parent)
	if fail != nil {
		p.mu.Lock()
		p.available = false
		p.tools = nil
		p.lastError = fail.detail
		if retry {
			p.restarts++
		}
		p.mu.Unlock()
		m.log.Warn("external.plugin.start_failed", "plugin", man.Name, "dir", p.dir, "err", fail.reason)
		return
	}
	p.mu.Lock()
	if p.removed || p.reloading || parent.Err() != nil {
		p.mu.Unlock()
		cl.terminate()
		return
	}
	p.client = cl
	p.tools = tools
	p.available = true
	p.lastError = ""
	p.restarts = 0
	p.mu.Unlock()
	m.log.Info("external.plugin.started", "plugin", man.Name, "version", man.Version, "dir", p.dir, "tools", len(tools))
}

// applyCandidate replaces a plugin's applied manifest (new or changed) and
// starts its process when valid and enabled. The caller holds p.callMu.
func (m *Manager) applyCandidate(p *plugin, cand *candidate, scanCtx context.Context) {
	p.mu.Lock()
	old := p.client
	p.client = nil
	p.available = false
	p.tools = nil
	p.name = cand.name
	p.version = cand.version
	p.manifest = cand.manifest
	p.fingerprint = cand.fingerprint
	p.valid = cand.valid
	p.enabled = cand.valid && cand.manifest.isEnabled()
	p.removed = false
	p.reloading = false
	p.restarts = 0
	p.lastError = cand.errText
	p.mu.Unlock()
	if old != nil {
		old.terminate()
	}
	if !cand.valid {
		m.log.Warn("external.plugin.invalid", "dir", cand.dir, "plugin", cand.name, "err", cand.errText)
		return
	}
	if !cand.manifest.isEnabled() {
		m.log.Info("external.plugin.disabled", "plugin", cand.name, "dir", cand.dir)
		return
	}
	m.startAndRecord(p, cand.manifest, scanCtx, false)
}

// beginReload aborts any in-flight call on p's current process so that a
// changed manifest can be applied promptly. The caller holds no p.callMu.
func (m *Manager) beginReload(p *plugin) {
	p.mu.Lock()
	p.reloading = true
	cl := p.client
	p.mu.Unlock()
	if cl != nil {
		cl.terminate()
	}
}

// retryStart retries an unavailable or dead plugin whose manifest fingerprint
// is unchanged. The caller holds p.callMu.
func (m *Manager) retryStart(p *plugin, cand *candidate, scanCtx context.Context) {
	p.mu.Lock()
	if p.removed || p.reloading || p.fingerprint != cand.fingerprint {
		p.mu.Unlock()
		return
	}
	if !cand.valid || !cand.manifest.isEnabled() {
		p.mu.Unlock()
		return
	}
	if p.available && p.client != nil && p.client.isAlive() {
		p.mu.Unlock()
		return
	}
	old := p.client
	p.client = nil
	p.available = false
	p.mu.Unlock()
	if old != nil {
		old.terminate()
	}
	m.startAndRecord(p, cand.manifest, scanCtx, true)
}

func (m *Manager) removePlugin(p *plugin) {
	m.mu.Lock()
	if m.plugins[p.dir] == p {
		delete(m.plugins, p.dir)
	}
	m.mu.Unlock()
	p.mu.Lock()
	p.removed = true
	p.reloading = false
	cl := p.client
	name := p.name
	p.mu.Unlock()
	if cl != nil {
		cl.terminate()
	}
	p.callMu.Lock()
	p.mu.Lock()
	cl = p.client
	p.client = nil
	p.available = false
	p.tools = nil
	p.mu.Unlock()
	if cl != nil {
		cl.terminate()
	}
	p.callMu.Unlock()
	m.log.Info("external.plugin.removed", "plugin", name, "dir", p.dir)
}

// scan reads the plugin root and reconciles the running set with the
// manifests on disk. It is serialized by scanMu.
func (m *Manager) scan(ctx context.Context) error {
	m.scanMu.Lock()
	defer m.scanMu.Unlock()

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return context.Canceled
	}
	base := m.ctx
	m.mu.Unlock()
	if base.Err() != nil {
		return base.Err()
	}
	if ctx == nil {
		ctx = context.Background()
	}
	scanCtx, cancel := context.WithCancel(base)
	defer cancel()
	stop := context.AfterFunc(ctx, cancel)
	defer stop()
	if scanCtx.Err() != nil {
		return scanCtx.Err()
	}

	cands, err := m.loadCandidates()
	if err != nil {
		return err
	}
	byDir := make(map[string]*candidate, len(cands))
	for i := range cands {
		byDir[cands[i].dir] = &cands[i]
	}

	m.mu.Lock()
	existing := make(map[string]*plugin, len(m.plugins))
	for dir, p := range m.plugins {
		existing[dir] = p
	}
	m.mu.Unlock()

	// Removed directories (or removed plugin.json) are unloaded first.
	for dir, p := range existing {
		if _, ok := byDir[dir]; !ok {
			m.removePlugin(p)
		}
	}

	for i := range cands {
		if scanCtx.Err() != nil {
			return scanCtx.Err()
		}
		cand := &cands[i]
		p := existing[cand.dir]
		if p == nil {
			p = &plugin{dir: cand.dir}
			m.mu.Lock()
			if m.closed {
				m.mu.Unlock()
				return context.Canceled
			}
			m.plugins[cand.dir] = p
			m.mu.Unlock()
			p.callMu.Lock()
			m.applyCandidate(p, cand, scanCtx)
			p.callMu.Unlock()
			continue
		}

		p.mu.Lock()
		same := p.fingerprint == cand.fingerprint
		avail := p.available
		cl := p.client
		removed := p.removed
		p.mu.Unlock()
		if removed {
			continue
		}
		if !same {
			m.beginReload(p)
			p.callMu.Lock()
			// Always apply the new manifest state, even if the scan context
			// expired while waiting: applyCandidate clears the reloading flag
			// and skips spawning when scanCtx is already cancelled.
			m.applyCandidate(p, cand, scanCtx)
			p.callMu.Unlock()
			continue
		}
		if avail && cl != nil && cl.isAlive() {
			continue
		}
		if !cand.valid || !cand.manifest.isEnabled() {
			continue
		}
		p.callMu.Lock()
		m.retryStart(p, cand, scanCtx)
		p.callMu.Unlock()
	}
	return scanCtx.Err()
}

// loadCandidates reads <dir>/*/plugin.json, validates manifests and resolves
// duplicate plugin names. It does not touch the running plugin set.
func (m *Manager) loadCandidates() ([]candidate, error) {
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read plugins dir %s: %w", m.dir, err)
	}
	cands := make([]candidate, 0, len(entries))
	for _, entry := range entries {
		dir := filepath.Join(m.dir, entry.Name())
		st, statErr := os.Stat(dir)
		if statErr != nil || !st.IsDir() {
			continue
		}
		raw, readErr := os.ReadFile(filepath.Join(dir, "plugin.json"))
		if readErr != nil {
			if errors.Is(readErr, fs.ErrNotExist) {
				continue
			}
			cands = append(cands, invalidCandidate(dir, entry.Name(), fmt.Sprintf("read plugin.json: %v", readErr)))
			continue
		}
		cands = append(cands, buildCandidate(dir, raw))
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].dir < cands[j].dir })
	m.resolveDuplicateNames(cands)
	return cands, nil
}

// resolveDuplicateNames keeps exactly one valid candidate per plugin name: an
// already-applied valid plugin with that name wins; otherwise the
// lexicographically smallest directory wins. Losers become invalid entries.
func (m *Manager) resolveDuplicateNames(cands []candidate) {
	byName := make(map[string][]int)
	for i := range cands {
		if cands[i].valid {
			byName[cands[i].manifest.Name] = append(byName[cands[i].manifest.Name], i)
		}
	}
	if len(byName) == 0 {
		return
	}
	m.mu.Lock()
	existingDirName := make(map[string]string)
	for dir, p := range m.plugins {
		p.mu.Lock()
		if p.valid && !p.removed {
			existingDirName[dir] = p.name
		}
		p.mu.Unlock()
	}
	m.mu.Unlock()

	for name, idxs := range byName {
		if len(idxs) < 2 {
			continue
		}
		winner := idxs[0]
		for _, i := range idxs {
			if existingDirName[cands[i].dir] == name {
				winner = i
				break
			}
		}
		for _, i := range idxs {
			if i == winner {
				continue
			}
			cands[i].valid = false
			cands[i].errText = fmt.Sprintf("duplicate plugin name %q (already provided by %s)", name, cands[winner].dir)
			cands[i].fingerprint = cands[i].rawHash + "\x00invalid:" + cands[i].errText
		}
	}
}

// handleCallFailure records a failed tool call, kills the process and restarts
// it when the restart budget allows. The caller holds p.callMu.
func (m *Manager) handleCallFailure(p *plugin, cl *mcpClient, fingerprint, toolName string, callErr error, callerCtx, callCtx context.Context) error {
	reason := fmt.Sprintf("tool %q: %s", toolName, callErr.Error())
	closing := m.ctx.Err() != nil || m.isClosed()
	switch {
	case closing:
		reason = fmt.Sprintf("tool %q: canceled: manager closed", toolName)
	case callerCtx.Err() != nil:
		reason = fmt.Sprintf("tool %q: canceled: %v", toolName, callerCtx.Err())
	case callCtx.Err() == context.DeadlineExceeded:
		reason = fmt.Sprintf("tool %q: timeout after %s", toolName, m.callTimeout)
	}

	// Kill first so the stderr reader has drained every byte before the tail
	// is captured.
	cl.terminate()
	detail := withStderr(reason, cl.stderrTail())

	p.mu.Lock()
	if p.client == cl {
		p.client = nil
	}
	p.available = false
	name := p.name
	removed := p.removed
	reloading := p.reloading
	restarts := p.restarts
	man := p.manifest
	if closing || removed || reloading {
		p.tools = nil
		p.lastError = detail
		p.mu.Unlock()
		if !closing && !removed {
			m.log.Debug("external.plugin.reloaded_during_call", "plugin", name)
		}
		return fmt.Errorf("external: plugin %q call failed: %s", name, reason)
	}
	if restarts >= m.maxRestarts {
		p.restarts = restarts + 1
		p.tools = nil
		p.lastError = fmt.Sprintf("%s (unavailable after %d consecutive failures)", detail, restarts+1)
		p.mu.Unlock()
		m.log.Warn("external.plugin.unavailable", "plugin", name, "restarts", restarts, "reason", reason)
		return fmt.Errorf("external: plugin %q is unavailable after %d consecutive failures: %s", name, restarts+1, reason)
	}
	p.restarts = restarts + 1
	p.mu.Unlock()

	sctx, cancel := context.WithTimeout(m.ctx, m.startTimeout)
	newCl, tools, fail := m.launch(man, p.dir, sctx)
	cancel()
	if fail != nil {
		p.mu.Lock()
		p.available = false
		p.tools = nil
		p.lastError = detail + "; restart failed: " + fail.detail
		p.mu.Unlock()
		m.log.Warn("external.plugin.restart_failed", "plugin", name, "reason", reason, "err", fail.reason)
		return fmt.Errorf("external: plugin %q call failed: %s; restart failed: %s", name, reason, fail.reason)
	}
	p.mu.Lock()
	if p.removed || p.reloading || m.ctx.Err() != nil || p.fingerprint != fingerprint {
		p.mu.Unlock()
		newCl.terminate()
		return fmt.Errorf("external: plugin %q call failed: %s", name, reason)
	}
	p.client = newCl
	p.tools = tools
	p.available = true
	p.lastError = detail
	p.mu.Unlock()
	m.log.Info("external.plugin.restarted", "plugin", name, "tools", len(tools))
	return fmt.Errorf("external: plugin %q call failed: %s (plugin restarted)", name, reason)
}

// Close stops the watcher, kills and reaps every plugin process and releases
// their pipes. It is idempotent. ctx bounds the wait for the watcher; the
// cleanup itself is bounded by the internal lifecycle cancellation.
func (m *Manager) Close(ctx context.Context) error {
	if !m.enabled {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	m.closed = true
	cancel := m.cancel
	watchDone := m.watchDone
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}

	var cerr error
	if watchDone != nil {
		select {
		case <-watchDone:
		case <-ctx.Done():
			cerr = ctx.Err()
		}
	}

	// Holding scanMu guarantees no scan can add or start a process while the
	// running set is being torn down. Scans use the cancelled lifecycle ctx,
	// so they finish promptly.
	m.scanMu.Lock()
	defer m.scanMu.Unlock()

	m.mu.Lock()
	list := make([]*plugin, 0, len(m.plugins))
	for _, p := range m.plugins {
		list = append(list, p)
	}
	m.mu.Unlock()

	for _, p := range list {
		p.mu.Lock()
		p.removed = true
		p.reloading = false
		cl := p.client
		name := p.name
		p.mu.Unlock()
		if cl != nil {
			cl.terminate()
		}
		// Unblock and wait for an in-flight Call, then detach any process it
		// may have started before observing the removal.
		p.callMu.Lock()
		p.mu.Lock()
		cl = p.client
		p.client = nil
		p.available = false
		p.tools = nil
		p.mu.Unlock()
		if cl != nil {
			cl.terminate()
		}
		p.callMu.Unlock()
		m.log.Info("external.plugin.stopped", "plugin", name, "dir", p.dir)
	}
	return cerr
}

func (m *Manager) isClosed() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.closed
}
