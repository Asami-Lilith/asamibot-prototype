package external

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"lilith-bot/internal/config"
)

func boolPtr(b bool) *bool { return &b }

type fakePluginOptions struct {
	name        string
	dirName     string
	version     string
	command     string
	args        []string
	env         map[string]string
	cwd         string
	inheritEnv  bool
	enabled     *bool
	omitCommand bool
	rawJSON     []byte
}

func testBinary(t *testing.T) string {
	t.Helper()
	exe, err := filepath.Abs(os.Args[0])
	if err == nil {
		if _, statErr := os.Stat(exe); statErr == nil {
			return exe
		}
	}
	if exe2, err2 := os.Executable(); err2 == nil {
		return exe2
	}
	t.Fatalf("cannot resolve the test binary (os.Args[0]=%q, err=%v)", os.Args[0], err)
	return ""
}

func writeFileAtomic(t *testing.T, path string, data []byte) {
	t.Helper()
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		t.Fatalf("create temp for %s: %v", path, err)
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		t.Fatalf("write %s: %v", path, err)
	}
	if err := tmp.Close(); err != nil {
		t.Fatalf("close %s: %v", path, err)
	}
	if err := os.Chmod(name, 0o644); err != nil {
		t.Fatalf("chmod %s: %v", path, err)
	}
	if err := os.Rename(name, path); err != nil {
		t.Fatalf("rename %s: %v", path, err)
	}
}

func writeFakePlugin(t *testing.T, root string, opts fakePluginOptions) string {
	t.Helper()
	dirName := opts.dirName
	if dirName == "" {
		dirName = opts.name
	}
	dir := filepath.Join(root, dirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	data := opts.rawJSON
	if data == nil {
		m := map[string]any{}
		if opts.name != "" {
			m["name"] = opts.name
		}
		version := opts.version
		if version == "" {
			version = "1.0.0"
		}
		m["version"] = version
		if !opts.omitCommand {
			cmd := opts.command
			if cmd == "" {
				cmd = testBinary(t)
			}
			m["command"] = cmd
		}
		args := opts.args
		if args == nil {
			args = []string{"-test.run=^TestFakeMCPHelper$"}
		}
		m["args"] = args
		env := map[string]string{"FAKE_MCP_HELPER": "1"}
		for k, v := range opts.env {
			env[k] = v
		}
		m["env"] = env
		if opts.cwd != "" {
			m["cwd"] = opts.cwd
		}
		m["inheritEnv"] = opts.inheritEnv
		if opts.enabled != nil {
			m["enabled"] = *opts.enabled
		}
		var err error
		data, err = json.MarshalIndent(m, "", "  ")
		if err != nil {
			t.Fatalf("marshal manifest: %v", err)
		}
	}
	writeFileAtomic(t, filepath.Join(dir, "plugin.json"), data)
	return dir
}

func baseCfg(dir string) config.PluginsConfig {
	return config.PluginsConfig{
		Dir:             dir,
		WatchIntervalMs: 60000,
		CallTimeoutMs:   3000,
		StartTimeoutMs:  3000,
		MaxRestarts:     2,
	}
}

func newTestManager(t *testing.T, cfg config.PluginsConfig) *Manager {
	t.Helper()
	m := NewManager(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = m.Close(ctx)
	})
	return m
}

func startTestManager(t *testing.T, cfg config.PluginsConfig) *Manager {
	t.Helper()
	m := newTestManager(t, cfg)
	if err := m.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	return m
}

func argsJSON(args any) (json.RawMessage, error) {
	switch v := args.(type) {
	case nil:
		return nil, nil
	case json.RawMessage:
		return v, nil
	case string:
		return json.RawMessage(v), nil
	default:
		b, err := json.Marshal(v)
		return b, err
	}
}

func callTool(m *Manager, name string, args any) (CallResult, error) {
	raw, err := argsJSON(args)
	if err != nil {
		return CallResult{}, err
	}
	return m.Call(context.Background(), name, raw)
}

func mustCall(t *testing.T, m *Manager, name string, args any) CallResult {
	t.Helper()
	res, err := callTool(m, name, args)
	if err != nil {
		t.Fatalf("Call(%s): %v", name, err)
	}
	return res
}

func pluginPid(t *testing.T, m *Manager, pluginName string) int {
	t.Helper()
	res := mustCall(t, m, QualifiedName(pluginName, "pid"), nil)
	if res.IsError {
		t.Fatalf("pid tool returned isError for %s", pluginName)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(res.Text))
	if err != nil {
		t.Fatalf("pid tool returned %q: %v", res.Text, err)
	}
	return pid
}

func waitFor(t *testing.T, timeout time.Duration, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out after %v waiting for %s", timeout, desc)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func findPlugin(infos []PluginInfo, name string) (PluginInfo, bool) {
	for _, info := range infos {
		if info.Name == name {
			return info, true
		}
	}
	return PluginInfo{}, false
}

func findAvailablePlugin(infos []PluginInfo, name string) (PluginInfo, bool) {
	for _, info := range infos {
		if info.Name == name && info.Available {
			return info, true
		}
	}
	return PluginInfo{}, false
}

func TestManagerDisabledIsNoop(t *testing.T) {
	root := t.TempDir()
	writeFakePlugin(t, root, fakePluginOptions{name: "alpha"})
	m := NewManager(config.PluginsConfig{
		Enabled:         boolPtr(false),
		Dir:             root,
		WatchIntervalMs: 10,
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := context.Background()
	if err := m.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	time.Sleep(60 * time.Millisecond)
	if got := m.Plugins(); len(got) != 0 {
		t.Fatalf("Plugins() = %+v, want empty", got)
	}
	if _, err := m.Call(ctx, "mcp.alpha.echo", json.RawMessage(`{"text":"x"}`)); err == nil {
		t.Fatal("Call succeeded on a disabled manager")
	}
	if err := m.Reload(ctx); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if err := m.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := m.Close(ctx); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

func TestLoadToolsAndCall(t *testing.T) {
	root := t.TempDir()
	writeFakePlugin(t, root, fakePluginOptions{
		name:    "alpha",
		version: "1.2.3",
		env:     map[string]string{"FAKE_PAGES": "3"},
	})
	m := startTestManager(t, baseCfg(root))

	infos := m.Plugins()
	if len(infos) != 1 {
		t.Fatalf("Plugins() len = %d, want 1: %+v", len(infos), infos)
	}
	info := infos[0]
	if info.Name != "alpha" || info.Version != "1.2.3" || info.Dir != filepath.Join(root, "alpha") {
		t.Fatalf("unexpected plugin identity: %+v", info)
	}
	if !info.Available || info.LastError != "" {
		t.Fatalf("plugin should be available without error: %+v", info)
	}
	if len(info.Tools) != len(fakeTools) {
		t.Fatalf("tools/list pagination incomplete: got %d tools, want %d", len(info.Tools), len(fakeTools))
	}
	seen := make(map[string]ToolInfo, len(info.Tools))
	for _, tool := range info.Tools {
		seen[tool.Name] = tool
		if len(tool.InputSchema) == 0 || !json.Valid(tool.InputSchema) {
			t.Errorf("tool %s has invalid inputSchema %q", tool.Name, tool.InputSchema)
		}
	}
	for _, want := range []string{"echo", "multi", "crash", "askclient", "rpcerror", "huge"} {
		if _, ok := seen[want]; !ok {
			t.Errorf("tool %s missing (pagination may have stopped early)", want)
		}
	}
	if _, ok := seen["mcp.alpha.echo"]; ok {
		t.Fatal("PluginInfo.Tools must carry plugin-local tool names, not qualified names")
	}
	if seen["echo"].Description != "echo text back" {
		t.Errorf("echo description = %q", seen["echo"].Description)
	}

	// type=text
	res := mustCall(t, m, "mcp.alpha.echo", map[string]string{"text": "hi"})
	if res.IsError || res.Text != "echo:hi" || len(res.Images) != 0 || res.Structured != nil {
		t.Fatalf("echo result = %+v", res)
	}
	// nil args are sent as {}
	res = mustCall(t, m, "mcp.alpha.echo", nil)
	if res.Text != "echo:" {
		t.Fatalf("echo with nil args = %+v", res)
	}
	// missing args are sent as {}
	res = mustCall(t, m, "mcp.alpha.echo", json.RawMessage(`{"text":"x"}`))
	if res.Text != "echo:x" {
		t.Fatalf("echo result = %+v", res)
	}
	if _, err := callTool(m, "mcp.alpha.echo", json.RawMessage(`{"text":`)); err == nil {
		t.Fatal("invalid JSON arguments were accepted")
	}
	if _, err := callTool(m, "mcp.alpha.echo", json.RawMessage(`["text"]`)); err == nil {
		t.Fatal("non-object arguments were accepted")
	}

	// tool-level isError is not a transport error
	res = mustCall(t, m, "mcp.alpha.fail", nil)
	if !res.IsError || res.Text != "boom" {
		t.Fatalf("fail result = %+v", res)
	}

	// text + image + resource + structuredContent
	res = mustCall(t, m, "mcp.alpha.multi", nil)
	if res.IsError {
		t.Fatalf("multi returned isError: %+v", res)
	}
	if res.Text != "first\nsecond\nresource-text" {
		t.Errorf("multi text = %q", res.Text)
	}
	wantImages := []string{"data:image/png;base64,aGVsbG8=", "data:image/gif;base64,R0lG"}
	if len(res.Images) != len(wantImages) || res.Images[0] != wantImages[0] || res.Images[1] != wantImages[1] {
		t.Errorf("multi images = %v, want %v", res.Images, wantImages)
	}
	var structured map[string]any
	if err := json.Unmarshal(res.Structured, &structured); err != nil {
		t.Fatalf("structuredContent is not valid JSON: %v (%q)", err, res.Structured)
	}
	if structured["answer"] != float64(42) {
		t.Errorf("structuredContent = %v", structured)
	}

	pidBefore := pluginPid(t, m, "alpha")
	if pidAgain := pluginPid(t, m, "alpha"); pidAgain != pidBefore {
		t.Fatalf("idle plugin restarted unexpectedly: %d -> %d", pidBefore, pidAgain)
	}

	// A server->client request must receive -32601.
	res = mustCall(t, m, "mcp.alpha.askclient", nil)
	if res.Text != "client-code:-32601" {
		t.Fatalf("server request reply = %q, want client-code:-32601", res.Text)
	}
	// Server notifications are ignored/logged without breaking the response.
	res = mustCall(t, m, "mcp.alpha.notify", nil)
	if res.Text != "notified" {
		t.Fatalf("notify result = %q", res.Text)
	}
	// A non-protocol stdout line is skipped rather than treated as a response.
	res = mustCall(t, m, "mcp.alpha.noise", nil)
	if res.Text != "noise-ok" {
		t.Fatalf("noise result = %q", res.Text)
	}
	// A response carrying an unrelated id is ignored; the matching one wins.
	res = mustCall(t, m, "mcp.alpha.bogus", nil)
	if res.Text != "right-id" {
		t.Fatalf("bogus-id response handling = %q, want right-id", res.Text)
	}

	// A JSON-RPC error from a live server is returned as an error and does not
	// restart the process.
	if _, err := callTool(m, "mcp.alpha.rpcerror", nil); err == nil || !strings.Contains(err.Error(), "-32000") {
		t.Fatalf("rpcerror err = %v, want JSON-RPC error -32000", err)
	}
	if pidAfter := pluginPid(t, m, "alpha"); pidAfter != pidBefore {
		t.Fatalf("JSON-RPC error restarted the plugin: %d -> %d", pidBefore, pidAfter)
	}

	for _, name := range []string{"mcp.alpha.nope", "mcp.nope.echo", "alpha.echo", "mcp.alpha", "mcp..echo"} {
		if _, err := callTool(m, name, nil); !errors.Is(err, ErrUnknownTool) {
			t.Errorf("Call(%q) err = %v, want ErrUnknownTool", name, err)
		}
	}

	// Plugins() returns deep copies.
	snapshot := m.Plugins()
	snapshot[0].Name = "mutated"
	snapshot[0].Version = "mutated"
	snapshot[0].Tools[0].Name = "mutated"
	snapshot[0].Tools[0].InputSchema[0] = 'X'
	fresh := m.Plugins()
	if fresh[0].Name != "alpha" || fresh[0].Version != "1.2.3" || fresh[0].Tools[0].Name != "echo" || fresh[0].Tools[0].InputSchema[0] != '{' {
		t.Fatalf("Plugins() snapshot is not a deep copy: %+v", fresh[0])
	}
}

func TestCallTimeoutKillsAndRestarts(t *testing.T) {
	root := t.TempDir()
	writeFakePlugin(t, root, fakePluginOptions{name: "alpha"})
	cfg := baseCfg(root)
	cfg.CallTimeoutMs = 150
	m := startTestManager(t, cfg)

	pidBefore := pluginPid(t, m, "alpha")
	start := time.Now()
	_, err := callTool(m, "mcp.alpha.hang", map[string]int{"ms": 60000})
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("hang call succeeded")
	}
	if !strings.Contains(err.Error(), "timeout") {
		t.Fatalf("error = %v, want timeout", err)
	}
	if elapsed < 100*time.Millisecond || elapsed > 2*time.Second {
		t.Fatalf("timeout took %v, want roughly 150ms", elapsed)
	}
	info, ok := findPlugin(m.Plugins(), "alpha")
	if !ok || !info.Available {
		t.Fatalf("plugin should have restarted after timeout: %+v", info)
	}
	if !strings.Contains(info.LastError, "timeout") {
		t.Fatalf("LastError = %q, want timeout", info.LastError)
	}
	if len(info.Tools) != len(fakeTools) {
		t.Fatalf("restarted plugin has %d tools, want %d", len(info.Tools), len(fakeTools))
	}
	if processAlive(pidBefore) {
		t.Fatalf("old process %d still alive after timeout", pidBefore)
	}
	pidAfter := pluginPid(t, m, "alpha")
	if pidAfter == pidBefore {
		t.Fatalf("pid unchanged (%d): process was not restarted", pidAfter)
	}
	info, _ = findPlugin(m.Plugins(), "alpha")
	if info.LastError != "" {
		t.Fatalf("LastError after a successful call = %q, want empty", info.LastError)
	}
	if !info.Available || len(info.Tools) != len(fakeTools) {
		t.Fatalf("plugin unhealthy after successful call: %+v", info)
	}
	if res := mustCall(t, m, "mcp.alpha.echo", map[string]string{"text": "alive"}); res.Text != "echo:alive" {
		t.Fatalf("echo after restart = %+v", res)
	}
}

func TestCallContextCancelKillsAndRestarts(t *testing.T) {
	root := t.TempDir()
	writeFakePlugin(t, root, fakePluginOptions{name: "alpha"})
	cfg := baseCfg(root)
	cfg.CallTimeoutMs = 5000
	m := startTestManager(t, cfg)

	pidBefore := pluginPid(t, m, "alpha")

	// An already-cancelled context fails before sending and does not restart.
	pre, cancelPre := context.WithCancel(context.Background())
	cancelPre()
	if _, err := m.Call(pre, "mcp.alpha.hang", json.RawMessage(`{}`)); err == nil {
		t.Fatal("pre-cancelled call succeeded")
	}
	if pid := pluginPid(t, m, "alpha"); pid != pidBefore {
		t.Fatalf("pre-cancelled call restarted the plugin: %d -> %d", pidBefore, pid)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := m.Call(ctx, "mcp.alpha.hang", json.RawMessage(`{}`))
		done <- err
	}()
	time.Sleep(80 * time.Millisecond)
	cancelStart := time.Now()
	cancel()
	var err error
	select {
	case err = <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("cancelled call did not return")
	}
	if err == nil {
		t.Fatal("cancelled call succeeded")
	}
	if !strings.Contains(err.Error(), "canceled") {
		t.Fatalf("error = %v, want canceled", err)
	}
	if time.Since(cancelStart) > 2*time.Second {
		t.Fatalf("cancellation took %v", time.Since(cancelStart))
	}
	info, _ := findPlugin(m.Plugins(), "alpha")
	if !info.Available || !strings.Contains(info.LastError, "canceled") {
		t.Fatalf("info after cancel = %+v, want restarted with canceled LastError", info)
	}
	if processAlive(pidBefore) {
		t.Fatalf("old process %d still alive after cancel", pidBefore)
	}
	pidAfter := pluginPid(t, m, "alpha")
	if pidAfter == pidBefore {
		t.Fatalf("pid unchanged after cancel: %d", pidAfter)
	}
}

func TestCrashRestartsAndStderrTail(t *testing.T) {
	root := t.TempDir()
	writeFakePlugin(t, root, fakePluginOptions{name: "alpha"})
	m := startTestManager(t, baseCfg(root))

	pidBefore := pluginPid(t, m, "alpha")
	_, err := callTool(m, "mcp.alpha.crash", nil)
	if err == nil {
		t.Fatal("crash call succeeded")
	}
	if !strings.Contains(err.Error(), "crash") {
		t.Fatalf("error = %v, want mention of the crash tool", err)
	}
	info, ok := findPlugin(m.Plugins(), "alpha")
	if !ok || !info.Available {
		t.Fatalf("plugin should be available after the crash restart: %+v", info)
	}
	if !strings.Contains(info.LastError, "fake-crash-stderr") {
		t.Fatalf("LastError = %q, want the stderr tail", info.LastError)
	}
	if len(info.Tools) != len(fakeTools) {
		t.Fatalf("restarted plugin has %d tools, want %d", len(info.Tools), len(fakeTools))
	}
	if processAlive(pidBefore) {
		t.Fatalf("crashed process %d still alive", pidBefore)
	}
	pidAfter := pluginPid(t, m, "alpha")
	if pidAfter == pidBefore {
		t.Fatalf("pid unchanged after crash: %d", pidAfter)
	}

	// The stderr buffer keeps only the last 8 KiB.
	longMsg := "BEGIN" + strings.Repeat("x", 20000) + "END"
	if _, err := callTool(m, "mcp.alpha.crash", map[string]string{"msg": longMsg}); err == nil {
		t.Fatal("second crash call succeeded")
	}
	info, _ = findPlugin(m.Plugins(), "alpha")
	if !info.Available {
		t.Fatalf("plugin should still be available after the second failure: %+v", info)
	}
	if !strings.Contains(info.LastError, "END") {
		t.Fatalf("LastError missing the END marker")
	}
	if strings.Contains(info.LastError, "BEGIN") {
		t.Fatalf("LastError contains bytes older than the 8 KiB tail (len=%d)", len(info.LastError))
	}
	if len(info.LastError) > stderrTailBytes+1024 {
		t.Fatalf("LastError is %d bytes, want at most about %d", len(info.LastError), stderrTailBytes+1024)
	}
}

func TestMaxRestartsMarksUnavailableAndReloadResets(t *testing.T) {
	root := t.TempDir()
	writeFakePlugin(t, root, fakePluginOptions{name: "alpha"})
	cfg := baseCfg(root)
	cfg.MaxRestarts = 2
	m := startTestManager(t, cfg)
	ctx := context.Background()

	crash := func() error {
		t.Helper()
		_, err := callTool(m, "mcp.alpha.crash", nil)
		if err == nil {
			t.Fatal("crash call unexpectedly succeeded")
		}
		return err
	}

	// One restart per failure; a third consecutive failure has no budget left.
	crash()
	crash()
	third := crash()
	if !strings.Contains(third.Error(), "unavailable") {
		t.Fatalf("third failure error = %v, want unavailable", third)
	}
	info, ok := findPlugin(m.Plugins(), "alpha")
	if !ok {
		t.Fatal("unavailable plugin missing from Plugins()")
	}
	if info.Available {
		t.Fatalf("plugin should be unavailable: %+v", info)
	}
	if len(info.Tools) != 0 {
		t.Fatalf("unavailable plugin still advertises %d tools", len(info.Tools))
	}
	if !strings.Contains(info.LastError, "unavailable") || !strings.Contains(info.LastError, "fake-crash-stderr") {
		t.Fatalf("LastError = %q, want unavailable and stderr tail", info.LastError)
	}
	// Calls are refused while unavailable.
	if _, err := callTool(m, "mcp.alpha.pid", nil); err == nil || !strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("call while unavailable: err = %v, want unavailable error", err)
	}

	// A scan that successfully pulls the plugin resets the counter.
	if err := m.Reload(ctx); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	info, ok = findPlugin(m.Plugins(), "alpha")
	if !ok || !info.Available || len(info.Tools) != len(fakeTools) || info.LastError != "" {
		t.Fatalf("plugin not reset by Reload: %+v", info)
	}
	firstPid := pluginPid(t, m, "alpha")

	// A successful call resets the consecutive-failure counter.
	crash()
	crash()
	_ = pluginPid(t, m, "alpha") // resets
	crash()
	crash()
	last := crash()
	if !strings.Contains(last.Error(), "unavailable") {
		t.Fatalf("failure after reset + two restarts = %v, want unavailable", last)
	}
	info, _ = findPlugin(m.Plugins(), "alpha")
	if info.Available {
		t.Fatalf("plugin should be unavailable again: %+v", info)
	}
	if err := m.Reload(ctx); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	pidAfter := pluginPid(t, m, "alpha")
	if pidAfter == firstPid {
		t.Fatalf("expected a fresh process after the second Reload")
	}
}

func TestEnvironmentIsolation(t *testing.T) {
	t.Setenv("TEST_SECRET", "parent-secret-value")
	t.Setenv("MY_TOKEN", "parent-token-value")
	t.Setenv("some_password", "parent-pw-value")
	t.Setenv("API_KEY", "parent-key-value")
	t.Setenv("EXTRA_COOKIE", "parent-cookie-value")
	t.Setenv("INHERIT_MARKER", "inherited-value")

	root := t.TempDir()
	writeFakePlugin(t, root, fakePluginOptions{
		name: "iso",
		env:  map[string]string{"MANIFEST_VALUE": "manifest-iso", "MANIFEST_TOKEN": "explicit-token"},
	})
	writeFakePlugin(t, root, fakePluginOptions{
		name:       "inh",
		env:        map[string]string{"MANIFEST_VALUE": "manifest-inh", "MANIFEST_TOKEN": "explicit-token-2"},
		inheritEnv: true,
	})
	m := startTestManager(t, baseCfg(root))

	dumpEnv := func(pluginName string) map[string]string {
		t.Helper()
		res := mustCall(t, m, QualifiedName(pluginName, "env"), nil)
		if res.IsError {
			t.Fatalf("env tool returned isError for %s: %+v", pluginName, res)
		}
		out := make(map[string]string)
		for _, line := range strings.Split(res.Text, "\n") {
			if k, v, ok := strings.Cut(line, "="); ok {
				out[k] = v
			}
		}
		return out
	}

	iso := dumpEnv("iso")
	for _, k := range []string{"PATH", "HOME", "LANG", "TMPDIR", "MANIFEST_VALUE", "MANIFEST_TOKEN", "FAKE_MCP_HELPER"} {
		if _, ok := iso[k]; !ok {
			t.Errorf("isolated env missing %s; keys=%v", k, mapKeys(iso))
		}
	}
	if iso["MANIFEST_VALUE"] != "manifest-iso" {
		t.Errorf("isolated MANIFEST_VALUE = %q", iso["MANIFEST_VALUE"])
	}
	if iso["MANIFEST_TOKEN"] != "explicit-token" {
		t.Errorf("isolated MANIFEST_TOKEN = %q, want explicit manifest value", iso["MANIFEST_TOKEN"])
	}
	for _, k := range []string{"TEST_SECRET", "MY_TOKEN", "some_password", "API_KEY", "EXTRA_COOKIE", "INHERIT_MARKER"} {
		if v, ok := iso[k]; ok {
			t.Errorf("isolated env unexpectedly contains %s=%q", k, v)
		}
	}
	if len(iso) != 7 {
		t.Errorf("isolated env has %d variables, want exactly 4 minimal + 3 manifest: %v", len(iso), mapKeys(iso))
	}

	inh := dumpEnv("inh")
	for _, k := range []string{"PATH", "HOME", "LANG", "TMPDIR", "MANIFEST_VALUE", "MANIFEST_TOKEN", "FAKE_MCP_HELPER", "INHERIT_MARKER"} {
		if _, ok := inh[k]; !ok {
			t.Errorf("inherited env missing %s; keys=%v", k, mapKeys(inh))
		}
	}
	if inh["INHERIT_MARKER"] != "inherited-value" {
		t.Errorf("inherited INHERIT_MARKER = %q, want inherited-value", inh["INHERIT_MARKER"])
	}
	if inh["MANIFEST_TOKEN"] != "explicit-token-2" {
		t.Errorf("inherited MANIFEST_TOKEN = %q, want explicit manifest value", inh["MANIFEST_TOKEN"])
	}
	for _, k := range []string{"TEST_SECRET", "MY_TOKEN", "some_password", "API_KEY", "EXTRA_COOKIE"} {
		if v, ok := inh[k]; ok {
			t.Errorf("inherited env leaked %s=%q", k, v)
		}
	}
	for k, v := range inh {
		for _, leak := range []string{"parent-secret-value", "parent-token-value", "parent-pw-value", "parent-key-value", "parent-cookie-value"} {
			if v == leak {
				t.Errorf("inherited env %s leaked a sensitive value", k)
			}
		}
	}
}

func mapKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func TestManifestValidationAndDuplicates(t *testing.T) {
	root := t.TempDir()
	writeFakePlugin(t, root, fakePluginOptions{name: "good"})
	writeFakePlugin(t, root, fakePluginOptions{name: "Bad Name", dirName: "badname"})
	writeFakePlugin(t, root, fakePluginOptions{name: "nocmd", omitCommand: true})
	writeFakePlugin(t, root, fakePluginOptions{name: "noexec", command: "tool.sh"})
	if err := os.WriteFile(filepath.Join(root, "noexec", "tool.sh"), []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeFakePlugin(t, root, fakePluginOptions{name: "escape", command: "../outside"})
	writeFakePlugin(t, root, fakePluginOptions{name: "badjson", dirName: "badjson", rawJSON: []byte("{not json")})
	writeFakePlugin(t, root, fakePluginOptions{name: "badcwd", cwd: "does-not-exist"})
	writeFakePlugin(t, root, fakePluginOptions{name: "disabled", enabled: boolPtr(false)})
	writeFakePlugin(t, root, fakePluginOptions{name: "dup", dirName: "dup_a"})
	writeFakePlugin(t, root, fakePluginOptions{name: "dup", dirName: "dup_b"})
	if err := os.MkdirAll(filepath.Join(root, "nomanifest"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notadir"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	m := startTestManager(t, baseCfg(root))
	infos := m.Plugins()
	if len(infos) != 10 {
		t.Fatalf("Plugins() len = %d, want 10: %+v", len(infos), infos)
	}
	byDir := make(map[string]PluginInfo, len(infos))
	for _, info := range infos {
		byDir[filepath.Base(info.Dir)] = info
	}
	checkInvalid := func(dirName, wantErr string) {
		t.Helper()
		info, ok := byDir[dirName]
		if !ok {
			t.Errorf("missing plugin entry for %s", dirName)
			return
		}
		if info.Available {
			t.Errorf("%s unexpectedly available: %+v", dirName, info)
		}
		if len(info.Tools) != 0 {
			t.Errorf("%s unexpectedly advertises %d tools", dirName, len(info.Tools))
		}
		if info.LastError == "" || !strings.Contains(info.LastError, wantErr) {
			t.Errorf("%s LastError = %q, want substring %q", dirName, info.LastError, wantErr)
		}
	}
	checkInvalid("badname", "name")
	checkInvalid("nocmd", "command")
	checkInvalid("noexec", "not executable")
	checkInvalid("escape", "command")
	checkInvalid("badjson", "parse")
	checkInvalid("badcwd", "cwd")
	checkInvalid("dup_b", "duplicate plugin name")

	disabled, ok := byDir["disabled"]
	if !ok {
		t.Fatal("disabled plugin missing from Plugins()")
	}
	if disabled.Available || len(disabled.Tools) != 0 || disabled.LastError != "" {
		t.Errorf("disabled plugin info = %+v, want unavailable with no error", disabled)
	}

	good, ok := byDir["good"]
	if !ok || !good.Available || good.Name != "good" || good.LastError != "" || len(good.Tools) != len(fakeTools) {
		t.Fatalf("good plugin info = %+v", good)
	}
	dupA, ok := byDir["dup_a"]
	if !ok || !dupA.Available || dupA.Name != "dup" || len(dupA.Tools) != len(fakeTools) {
		t.Fatalf("dup_a should be the winning duplicate: %+v", dupA)
	}
	availableDup := 0
	for _, info := range infos {
		if info.Name == "dup" && info.Available {
			availableDup++
		}
	}
	if availableDup != 1 {
		t.Fatalf("available plugins named dup = %d, want 1", availableDup)
	}

	if res := mustCall(t, m, "mcp.good.echo", map[string]string{"text": "ok"}); res.Text != "echo:ok" {
		t.Fatalf("good echo = %+v", res)
	}
	if res := mustCall(t, m, "mcp.dup.echo", map[string]string{"text": "d"}); res.Text != "echo:d" {
		t.Fatalf("dup echo = %+v", res)
	}
	if _, err := callTool(m, "mcp.disabled.echo", nil); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("disabled call err = %v, want disabled error", err)
	}
	if _, err := callTool(m, "mcp.badname.echo", nil); !errors.Is(err, ErrUnknownTool) {
		t.Fatalf("invalid plugin call err = %v, want ErrUnknownTool", err)
	}
}

func TestWatcherHotAddReloadRemove(t *testing.T) {
	root := t.TempDir()
	cfg := baseCfg(root)
	cfg.WatchIntervalMs = 25
	m := startTestManager(t, cfg)
	if len(m.Plugins()) != 0 {
		t.Fatalf("expected no plugins initially: %+v", m.Plugins())
	}

	// Hot add.
	writeFakePlugin(t, root, fakePluginOptions{name: "hot", version: "1.0.0"})
	waitFor(t, 5*time.Second, "hot plugin to load", func() bool {
		info, ok := findAvailablePlugin(m.Plugins(), "hot")
		return ok && info.Version == "1.0.0" && len(info.Tools) == len(fakeTools)
	})
	pid1 := pluginPid(t, m, "hot")
	if res := mustCall(t, m, "mcp.hot.echo", map[string]string{"text": "v1"}); res.Text != "echo:v1" {
		t.Fatalf("hot echo = %+v", res)
	}

	// Hot reload on manifest change.
	writeFakePlugin(t, root, fakePluginOptions{name: "hot", version: "2.0.0"})
	waitFor(t, 5*time.Second, "hot plugin to reload to version 2.0.0", func() bool {
		info, ok := findAvailablePlugin(m.Plugins(), "hot")
		return ok && info.Version == "2.0.0" && len(info.Tools) == len(fakeTools)
	})
	waitFor(t, 3*time.Second, "old hot process to exit", func() bool { return !processAlive(pid1) })
	pid2 := pluginPid(t, m, "hot")
	if pid2 == pid1 {
		t.Fatalf("manifest reload did not restart the process (pid %d)", pid2)
	}
	if res := mustCall(t, m, "mcp.hot.echo", map[string]string{"text": "v2"}); res.Text != "echo:v2" {
		t.Fatalf("hot echo after reload = %+v", res)
	}

	// Hot remove.
	if err := os.RemoveAll(filepath.Join(root, "hot")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "hot plugin to unload and exit", func() bool {
		_, ok := findPlugin(m.Plugins(), "hot")
		return !ok && !processAlive(pid2)
	})
	if _, err := callTool(m, "mcp.hot.echo", nil); !errors.Is(err, ErrUnknownTool) {
		t.Fatalf("call after removal err = %v, want ErrUnknownTool", err)
	}

	// Hot add another plugin after the unload.
	writeFakePlugin(t, root, fakePluginOptions{name: "later", version: "3.0.0"})
	waitFor(t, 5*time.Second, "later plugin to load", func() bool {
		info, ok := findAvailablePlugin(m.Plugins(), "later")
		return ok && info.Version == "3.0.0" && len(info.Tools) == len(fakeTools)
	})
	pidLater := pluginPid(t, m, "later")
	if res := mustCall(t, m, "mcp.later.echo", map[string]string{"text": "late"}); res.Text != "echo:late" {
		t.Fatalf("later echo = %+v", res)
	}

	if err := m.Close(context.Background()); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if processAlive(pidLater) {
		t.Fatalf("process %d still alive after Close", pidLater)
	}
	if got := m.Plugins(); len(got) != 0 {
		t.Fatalf("Plugins() after Close = %+v, want empty", got)
	}
}

func TestReload(t *testing.T) {
	root := t.TempDir()
	m := newTestManager(t, baseCfg(root))
	ctx := context.Background()
	if err := m.Reload(ctx); err == nil {
		t.Fatal("Reload before Start should fail")
	}
	if err := m.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if len(m.Plugins()) != 0 {
		t.Fatalf("expected empty plugin set: %+v", m.Plugins())
	}

	writeFakePlugin(t, root, fakePluginOptions{name: "manual", version: "1.0.0"})
	// The watcher sleeps for 60s, so nothing is loaded before Reload.
	if _, ok := findPlugin(m.Plugins(), "manual"); ok {
		t.Fatal("plugin loaded without a scan")
	}
	if err := m.Reload(ctx); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	info, ok := findAvailablePlugin(m.Plugins(), "manual")
	if !ok || info.Version != "1.0.0" || len(info.Tools) != len(fakeTools) {
		t.Fatalf("manual plugin after Reload = %+v", info)
	}
	pid1 := pluginPid(t, m, "manual")

	writeFakePlugin(t, root, fakePluginOptions{name: "manual", version: "1.1.0"})
	if err := m.Reload(ctx); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	info, ok = findAvailablePlugin(m.Plugins(), "manual")
	if !ok || info.Version != "1.1.0" {
		t.Fatalf("manual plugin after manifest change = %+v", info)
	}
	pid2 := pluginPid(t, m, "manual")
	if pid2 == pid1 {
		t.Fatalf("manifest change did not restart the process (pid %d)", pid2)
	}
	if processAlive(pid1) {
		t.Fatalf("previous process %d still alive after Reload", pid1)
	}

	if err := os.RemoveAll(filepath.Join(root, "manual")); err != nil {
		t.Fatal(err)
	}
	if err := m.Reload(ctx); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if _, ok := findPlugin(m.Plugins(), "manual"); ok {
		t.Fatal("plugin still listed after directory removal")
	}
	if processAlive(pid2) {
		t.Fatalf("process %d still alive after Reload unloaded it", pid2)
	}

	if err := m.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := m.Reload(ctx); err == nil {
		t.Fatal("Reload after Close should fail")
	}
	if err := m.Start(ctx); err == nil {
		t.Fatal("Start after Close should fail")
	}
}

func TestConcurrentCallsAreSerialized(t *testing.T) {
	root := t.TempDir()
	writeFakePlugin(t, root, fakePluginOptions{name: "alpha"})
	m := startTestManager(t, baseCfg(root))

	type interval struct {
		id    string
		start int64
		end   int64
	}
	results := make(chan interval, 2)
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for _, id := range []string{"a", "b"} {
		id := id
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := callTool(m, "mcp.alpha.sleep", map[string]any{"id": id, "ms": 150})
			if err != nil {
				errs <- err
				return
			}
			var got struct {
				ID    string `json:"id"`
				Start int64  `json:"start"`
				End   int64  `json:"end"`
			}
			if err := json.Unmarshal([]byte(res.Text), &got); err != nil {
				errs <- err
				return
			}
			results <- interval{id: got.ID, start: got.Start, end: got.End}
		}()
	}
	wg.Wait()
	close(errs)
	close(results)
	for err := range errs {
		t.Fatalf("concurrent call failed: %v", err)
	}
	list := make([]interval, 0, 2)
	for r := range results {
		list = append(list, r)
	}
	if len(list) != 2 {
		t.Fatalf("got %d results, want 2", len(list))
	}
	sort.Slice(list, func(i, j int) bool { return list[i].start < list[j].start })
	if list[0].id == list[1].id {
		t.Fatalf("results are not from both calls: %+v", list)
	}
	if list[0].end > list[1].start {
		t.Fatalf("same-plugin calls overlapped: first=%+v second=%+v", list[0], list[1])
	}
	if list[0].end-list[0].start < int64(100*time.Millisecond) {
		t.Fatalf("server timing looks wrong: %+v", list[0])
	}
}

func TestQueuedCallHonoursCancelledContext(t *testing.T) {
	root := t.TempDir()
	writeFakePlugin(t, root, fakePluginOptions{name: "alpha"})
	cfg := baseCfg(root)
	cfg.CallTimeoutMs = 5000
	m := startTestManager(t, cfg)

	// Call A blocks inside the server and holds the per-plugin call lock.
	ctxA, cancelA := context.WithCancel(context.Background())
	defer cancelA()
	doneA := make(chan error, 1)
	go func() {
		_, err := m.Call(ctxA, "mcp.alpha.hang", json.RawMessage(`{}`))
		doneA <- err
	}()
	time.Sleep(80 * time.Millisecond)

	// Call B queues behind A and its context expires while waiting.
	ctxB, cancelB := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancelB()
	doneB := make(chan error, 1)
	go func() {
		_, err := m.Call(ctxB, "mcp.alpha.crash", nil)
		doneB <- err
	}()
	time.Sleep(150 * time.Millisecond)
	cancelA()

	select {
	case err := <-doneA:
		if err == nil {
			t.Fatal("hang call succeeded")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("hang call did not return after cancellation")
	}
	var errB error
	select {
	case errB = <-doneB:
	case <-time.After(3 * time.Second):
		t.Fatal("queued call did not return")
	}
	if !errors.Is(errB, context.DeadlineExceeded) {
		t.Fatalf("queued call error = %v, want context.DeadlineExceeded", errB)
	}
	// B must not have sent tools/call after its context expired: the crash tool
	// never ran, so its stderr marker is absent and the restarted process is
	// healthy.
	info, _ := findPlugin(m.Plugins(), "alpha")
	if !info.Available {
		t.Fatalf("plugin should be available after A's cancel-triggered restart: %+v", info)
	}
	if strings.Contains(info.LastError, "fake-crash-stderr") {
		t.Fatalf("queued call executed after its context was cancelled: LastError = %q", info.LastError)
	}
	if res := mustCall(t, m, "mcp.alpha.echo", map[string]string{"text": "after"}); res.Text != "echo:after" {
		t.Fatalf("echo after queued cancellation = %+v", res)
	}
}

func TestCallTextTruncation(t *testing.T) {
	root := t.TempDir()
	writeFakePlugin(t, root, fakePluginOptions{name: "alpha"})
	m := startTestManager(t, baseCfg(root))

	res := mustCall(t, m, "mcp.alpha.big", map[string]string{"mode": "x"})
	if len(res.Text) != maxCallTextBytes {
		t.Fatalf("len(Text) = %d, want %d", len(res.Text), maxCallTextBytes)
	}
	if strings.Trim(res.Text, "x") != "" {
		t.Fatal("truncated text contains unexpected characters")
	}

	res = mustCall(t, m, "mcp.alpha.big", map[string]string{"mode": "utf8"})
	if len(res.Text) > maxCallTextBytes {
		t.Fatalf("len(Text) = %d > %d", len(res.Text), maxCallTextBytes)
	}
	if !utf8.ValidString(res.Text) {
		t.Fatal("truncated text is not valid UTF-8")
	}
	// 256 KiB is even, so the 2-byte runes fill the limit exactly.
	if len(res.Text) != maxCallTextBytes {
		t.Fatalf("len(utf8 Text) = %d, want %d", len(res.Text), maxCallTextBytes)
	}
	if strings.Trim(res.Text, "é") != "" {
		t.Fatal("utf8 text was corrupted")
	}
}

func TestTruncateUTF8(t *testing.T) {
	if got := truncateUTF8("中中", 4); got != "中" {
		t.Fatalf("truncateUTF8(中中, 4) = %q, want 中", got)
	}
	if got := truncateUTF8("abc", 10); got != "abc" {
		t.Fatalf("truncateUTF8(abc, 10) = %q", got)
	}
	if got := truncateUTF8("é", 1); got != "" {
		t.Fatalf("truncateUTF8(é, 1) = %q, want empty", got)
	}
}

func TestReadBoundedLine(t *testing.T) {
	input := "12345678\n123456789\nabc\n" + strings.Repeat("z", 20) + "\nend\n"
	r := bufio.NewReaderSize(strings.NewReader(input), 4)
	var got []string
	oversized := 0
	for {
		line, over, err := readBoundedLine(r, 8)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("readBoundedLine: %v", err)
		}
		if over {
			oversized++
			continue
		}
		got = append(got, string(line))
	}
	if want := []string{"12345678", "abc", "end"}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("lines = %v, want %v", got, want)
	}
	if oversized != 2 {
		t.Fatalf("oversized lines = %d, want 2", oversized)
	}
}

func TestOversizedStdoutLineRestarts(t *testing.T) {
	root := t.TempDir()
	writeFakePlugin(t, root, fakePluginOptions{name: "alpha"})
	cfg := baseCfg(root)
	cfg.CallTimeoutMs = 250
	m := startTestManager(t, cfg)

	pid1 := pluginPid(t, m, "alpha")
	_, err := callTool(m, "mcp.alpha.huge", nil)
	if err == nil {
		t.Fatal("huge call succeeded despite a >4 MiB response line")
	}
	if !strings.Contains(err.Error(), "timeout") {
		t.Fatalf("error = %v, want timeout", err)
	}
	info, _ := findPlugin(m.Plugins(), "alpha")
	if !info.Available {
		t.Fatalf("plugin should have restarted after the dropped line: %+v", info)
	}
	if processAlive(pid1) {
		t.Fatalf("old process %d still alive", pid1)
	}
	pid2 := pluginPid(t, m, "alpha")
	if pid2 == pid1 {
		t.Fatalf("pid unchanged after the oversized line: %d", pid2)
	}
}

func TestStartContextDoesNotBoundLifecycle(t *testing.T) {
	root := t.TempDir()
	writeFakePlugin(t, root, fakePluginOptions{name: "alpha"})
	cfg := baseCfg(root)
	cfg.WatchIntervalMs = 25
	m := newTestManager(t, cfg)
	ctx, cancel := context.WithCancel(context.Background())
	if err := m.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	cancel() // must not stop the plugin processes or the watcher
	if res := mustCall(t, m, "mcp.alpha.echo", map[string]string{"text": "still"}); res.Text != "echo:still" {
		t.Fatalf("echo after Start ctx cancellation = %+v", res)
	}
	writeFakePlugin(t, root, fakePluginOptions{name: "late"})
	waitFor(t, 5*time.Second, "watcher to load a plugin after the Start ctx was cancelled", func() bool {
		info, ok := findAvailablePlugin(m.Plugins(), "late")
		return ok && len(info.Tools) == len(fakeTools)
	})
}

func TestStartWithCancelledContext(t *testing.T) {
	root := t.TempDir()
	writeFakePlugin(t, root, fakePluginOptions{name: "alpha"})
	cfg := baseCfg(root)
	cfg.WatchIntervalMs = 25
	m := newTestManager(t, cfg)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := m.Start(ctx); err != nil {
		t.Fatalf("Start with a cancelled ctx: %v", err)
	}
	// Starting is not fatal; the watcher (on the internal lifecycle ctx)
	// picks the plugin up.
	waitFor(t, 5*time.Second, "watcher to load the plugin after a cancelled startup", func() bool {
		info, ok := findAvailablePlugin(m.Plugins(), "alpha")
		return ok && len(info.Tools) == len(fakeTools)
	})
	if res := mustCall(t, m, "mcp.alpha.echo", map[string]string{"text": "ok"}); res.Text != "echo:ok" {
		t.Fatalf("echo after cancelled startup = %+v", res)
	}
}

func TestStartHandshakeTimeout(t *testing.T) {
	root := t.TempDir()
	pidFile := filepath.Join(t.TempDir(), "helper.pid")
	writeFakePlugin(t, root, fakePluginOptions{
		name: "slow",
		env:  map[string]string{"FAKE_INIT_DELAY_MS": "1000", "FAKE_PIDFILE": pidFile},
	})
	cfg := baseCfg(root)
	cfg.StartTimeoutMs = 80
	m := newTestManager(t, cfg)

	start := time.Now()
	if err := m.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("Start took %v; the handshake timeout was not enforced", elapsed)
	}
	info, ok := findPlugin(m.Plugins(), "slow")
	if !ok {
		t.Fatal("slow plugin missing from Plugins()")
	}
	if info.Available {
		t.Fatalf("slow plugin should be unavailable: %+v", info)
	}
	if !strings.Contains(info.LastError, "initialize") || !strings.Contains(info.LastError, "deadline") {
		t.Fatalf("LastError = %q, want initialize deadline", info.LastError)
	}

	var pid int
	waitFor(t, 2*time.Second, "helper pid file", func() bool {
		data, err := os.ReadFile(pidFile)
		if err != nil {
			return false
		}
		n, err := strconv.Atoi(strings.TrimSpace(string(data)))
		if err != nil {
			return false
		}
		pid = n
		return true
	})
	waitFor(t, 2*time.Second, "timed-out handshake process to exit", func() bool { return !processAlive(pid) })
}

func TestCloseKillsProcessesAndCancelsCalls(t *testing.T) {
	root := t.TempDir()
	writeFakePlugin(t, root, fakePluginOptions{name: "alpha"})
	writeFakePlugin(t, root, fakePluginOptions{name: "beta"})
	cfg := baseCfg(root)
	cfg.CallTimeoutMs = 10000
	m := newTestManager(t, cfg)
	if err := m.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	pidA := pluginPid(t, m, "alpha")
	pidB := pluginPid(t, m, "beta")

	done := make(chan error, 1)
	go func() {
		_, err := callTool(m, "mcp.alpha.hang", nil)
		done <- err
	}()
	time.Sleep(80 * time.Millisecond)
	closeStart := time.Now()
	if err := m.Close(context.Background()); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if elapsed := time.Since(closeStart); elapsed > 3*time.Second {
		t.Fatalf("Close took %v", elapsed)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("in-flight call succeeded across Close")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("in-flight call did not return after Close")
	}
	for _, pid := range []int{pidA, pidB} {
		if processAlive(pid) {
			t.Errorf("process %d still alive after Close", pid)
		}
	}
	if infos := m.Plugins(); len(infos) != 0 {
		t.Errorf("Plugins() after Close = %+v, want empty", infos)
	}
	if _, err := callTool(m, "mcp.alpha.pid", nil); err == nil {
		t.Fatal("Call succeeded after Close")
	}
	if err := m.Close(context.Background()); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if err := m.Start(context.Background()); err == nil {
		t.Fatal("Start after Close should fail")
	}
}

func TestStartWithoutDirFails(t *testing.T) {
	m := NewManager(config.PluginsConfig{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := m.Start(context.Background()); err == nil {
		t.Fatal("Start without plugins.dir succeeded")
	}
	if got := m.Plugins(); len(got) != 0 {
		t.Fatalf("Plugins() without a dir = %+v, want empty", got)
	}
	if err := m.Close(context.Background()); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestCallRestartsProcessKilledWhileIdle(t *testing.T) {
	root := t.TempDir()
	writeFakePlugin(t, root, fakePluginOptions{name: "alpha"})
	// The watcher sleeps for 60s, so the Call path has to notice the death.
	m := startTestManager(t, baseCfg(root))

	pid1 := pluginPid(t, m, "alpha")
	if err := killProcess(pid1); err != nil {
		t.Skipf("cannot kill processes on this platform: %v", err)
	}
	waitFor(t, 3*time.Second, "killed process to be reaped", func() bool { return !processAlive(pid1) })

	// The first call fails; the process must be restarted for it.
	if _, err := callTool(m, "mcp.alpha.echo", map[string]string{"text": "x"}); err == nil {
		t.Fatal("call succeeded even though the plugin process had been killed")
	}
	info, ok := findAvailablePlugin(m.Plugins(), "alpha")
	if !ok || len(info.Tools) != len(fakeTools) {
		t.Fatalf("plugin was not restarted after an idle kill: %+v", info)
	}
	pid2 := pluginPid(t, m, "alpha")
	if pid2 == pid1 {
		t.Fatalf("pid unchanged after an idle kill: %d", pid2)
	}
	if res := mustCall(t, m, "mcp.alpha.echo", map[string]string{"text": "back"}); res.Text != "echo:back" {
		t.Fatalf("echo after restart = %+v", res)
	}
}

func TestZeroMaxRestartsMarksUnavailableOnFirstFailure(t *testing.T) {
	root := t.TempDir()
	writeFakePlugin(t, root, fakePluginOptions{name: "alpha"})
	cfg := baseCfg(root)
	cfg.MaxRestarts = 0
	m := startTestManager(t, cfg)

	pid := pluginPid(t, m, "alpha")
	_, err := callTool(m, "mcp.alpha.crash", nil)
	if err == nil {
		t.Fatal("crash call succeeded")
	}
	if !strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("error = %v, want unavailable with MaxRestarts=0", err)
	}
	info, ok := findPlugin(m.Plugins(), "alpha")
	if !ok || info.Available {
		t.Fatalf("plugin should be unavailable without restart budget: %+v", info)
	}
	if len(info.Tools) != 0 {
		t.Fatalf("unavailable plugin still advertises %d tools", len(info.Tools))
	}
	if processAlive(pid) {
		t.Fatalf("crashed process %d still alive", pid)
	}
	// The watcher (here a manual Reload) retries and resets the plugin.
	if err := m.Reload(context.Background()); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if info, ok := findAvailablePlugin(m.Plugins(), "alpha"); !ok || len(info.Tools) != len(fakeTools) {
		t.Fatalf("plugin not reset by Reload: %+v", info)
	}
}
