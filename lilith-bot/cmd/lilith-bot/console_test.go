package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"lilith-bot/internal/config"
	"lilith-bot/internal/store"
)

func testBot(id, name string, enabled bool) map[string]any {
	return map[string]any{
		"id": id, "name": name, "appId": "test-app-" + id, "secret": "test-secret", "enabled": enabled,
	}
}

func testMemoryConfig(enabled, autoUpdate bool) map[string]any {
	return map[string]any{"enabled": enabled, "autoUpdate": autoUpdate}
}

func writeConsoleTestConfig(t *testing.T, dir, baseURL string, bots []map[string]any, memory map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"mode":    "agent",
		"dataDir": filepath.Join(dir, "data"),
		"envFile": "./does-not-exist.env",
		"agent": map[string]any{
			"baseURL": baseURL, "apiKey": "test-api-key", "model": "test-model",
		},
		"bots":   bots,
		"memory": memory,
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func seedStateStore(t *testing.T, statePath, botID string, msgs ...store.Message) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(statePath), 0o755); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(statePath, botID, store.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	for _, m := range msgs {
		if m.ConvKey == "" || m.MsgKey == "" {
			t.Fatalf("seed message needs conv and msg key: %+v", m)
		}
		if m.Role == "" {
			m.Role = "user"
		}
		if m.At.IsZero() {
			m.At = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		}
		if _, _, err := st.AppendHistory(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
}

func TestConfigValidateSuccessAndFailure(t *testing.T) {
	dir := t.TempDir()
	good := writeConsoleTestConfig(t, dir, "https://example.invalid/v1",
		[]map[string]any{testBot("lili", "莉莉丝", true)}, testMemoryConfig(true, false))
	var out bytes.Buffer
	if err := cmdConfigValidate([]string{"-config", good}, &out); err != nil {
		t.Fatalf("valid config: %v", err)
	}
	if out.String() != "config ok\n" {
		t.Fatalf("stdout = %q, want %q", out.String(), "config ok\n")
	}

	out.Reset()
	if err := cmdConfig([]string{"validate", "-config", good}, &out); err != nil || out.String() != "config ok\n" {
		t.Fatalf("config validate dispatch: err=%v stdout=%q", err, out.String())
	}

	badDir := t.TempDir()
	badRaw, err := json.Marshal(map[string]any{
		"mode":    "invalid-mode",
		"dataDir": "./data",
		"envFile": "./missing.env",
		"agent":   map[string]any{"baseURL": "https://example.invalid/v1", "apiKey": "test-api-key", "model": "test-model"},
		"bots":    []map[string]any{testBot("lili", "莉莉丝", true)},
	})
	if err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(badDir, "bad.json")
	if err := os.WriteFile(bad, badRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := cmdConfigValidate([]string{"-config", bad}, &out); err == nil {
		t.Fatal("semantically invalid config was accepted")
	}
	if out.Len() != 0 {
		t.Fatalf("validation failure wrote stdout: %q", out.String())
	}

	malformed := filepath.Join(badDir, "malformed.json")
	if err := os.WriteFile(malformed, []byte(`{"mode":"agent",`), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := cmdConfigValidate([]string{"-config", malformed}, &out); err == nil {
		t.Fatal("malformed config was accepted")
	}
	if out.Len() != 0 {
		t.Fatalf("malformed config wrote stdout: %q", out.String())
	}

	out.Reset()
	if err := cmdConfig([]string{"unknown"}, &out); err == nil {
		t.Fatal("unknown config subcommand was accepted")
	}
	if out.Len() != 0 {
		t.Fatalf("unknown subcommand wrote stdout: %q", out.String())
	}
}

func TestResolveRecentLimit(t *testing.T) {
	cases := []struct {
		name    string
		flag    int
		cfg     int
		want    int
		wantErr bool
	}{
		{name: "default from config", flag: 0, cfg: 24, want: 24},
		{name: "default fallback", flag: 0, cfg: 0, want: 24},
		{name: "lower bound", flag: 4, cfg: 24, want: 4},
		{name: "inside", flag: 5, cfg: 24, want: 5},
		{name: "upper bound", flag: 1000, cfg: 24, want: 1000},
		{name: "flag overrides config", flag: 48, cfg: 24, want: 48},
		{name: "flag below lower bound", flag: 3, cfg: 24, wantErr: true},
		{name: "flag negative", flag: -1, cfg: 24, wantErr: true},
		{name: "flag above upper bound", flag: 1001, cfg: 24, wantErr: true},
		{name: "config below lower bound", flag: 0, cfg: 3, wantErr: true},
		{name: "config above upper bound", flag: 0, cfg: 1001, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolveRecentLimit(tc.flag, tc.cfg)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("resolveRecentLimit(%d, %d) = %d, want error", tc.flag, tc.cfg, got)
				}
				if !strings.Contains(err.Error(), "4") || !strings.Contains(err.Error(), "1000") {
					t.Fatalf("limit error is not explicit about the bounds: %v", err)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("resolveRecentLimit(%d, %d) = %d, %v; want %d", tc.flag, tc.cfg, got, err, tc.want)
			}
		})
	}
}

func TestMemoryUpdateAgentConfigMatchesAppSettings(t *testing.T) {
	dir := t.TempDir()
	const baseURL = "https://example.invalid/v1"
	path := writeConsoleTestConfig(t, dir, baseURL,
		[]map[string]any{testBot("lili", "莉莉丝", true)},
		map[string]any{
			"enabled": true, "autoUpdate": false,
			"updateModel": "memory-model", "updateReasoningEffort": "low",
			"updateMaxTokens": 1600, "updateTimeoutMs": 12345, "updateRecentMessages": 31,
		})
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	bot, ok := findBot(cfg, "lili")
	if !ok {
		t.Fatal("configured bot not found")
	}
	uc := memoryUpdateAgentConfig(cfg, bot)
	if uc.Model != "memory-model" {
		t.Fatalf("model = %q, want memory.updateModel", uc.Model)
	}
	if uc.ReasoningEffort != "low" || uc.MaxTokens != 1600 {
		t.Fatalf("reasoning/max tokens = %q/%d", uc.ReasoningEffort, uc.MaxTokens)
	}
	if uc.TimeoutMs != 12345 || uc.RequestTimeoutMs != 12345 {
		t.Fatalf("timeouts = %d/%d, want memory.updateTimeoutMs", uc.TimeoutMs, uc.RequestTimeoutMs)
	}
	if uc.RetryMax != 1 {
		t.Fatalf("retryMax = %d, want 1", uc.RetryMax)
	}
	if uc.Stream == nil || *uc.Stream {
		t.Fatal("updater must use non-streaming requests")
	}
	if uc.BaseURL != baseURL {
		t.Fatalf("baseURL = %q, want %q", uc.BaseURL, baseURL)
	}
	if got := cfg.AgentAPIKey(bot); got != "test-api-key" {
		t.Fatalf("api key source did not resolve the configured key")
	}

	// Without memory.updateModel the bot's model override wins over agent.model.
	cfg.Memory.UpdateModel = ""
	cfg.Bots[0].Model = "bot-model"
	if uc := memoryUpdateAgentConfig(cfg, cfg.Bots[0]); uc.Model != "bot-model" {
		t.Fatalf("bot model override = %q, want bot-model", uc.Model)
	}
	cfg.Bots[0].Model = ""
	if uc := memoryUpdateAgentConfig(cfg, cfg.Bots[0]); uc.Model != cfg.Agent.Model {
		t.Fatalf("empty bot model = %q, want agent.model %q", uc.Model, cfg.Agent.Model)
	}
}

func TestFormatLastAt(t *testing.T) {
	if got := formatLastAt(time.Time{}); got != "" {
		t.Fatalf("zero lastAt = %q, want empty", got)
	}
	at := time.Date(2026, 2, 3, 4, 5, 6, 0, time.FixedZone("CST", 8*3600))
	if got := formatLastAt(at); got != "2026-02-02T20:05:06Z" {
		t.Fatalf("lastAt = %q, want UTC RFC3339", got)
	}
}

func TestMemoryRefreshSuccessBypassesAutoUpdate(t *testing.T) {
	var calls atomic.Int32
	const llmResponse = `{"operations":[{"scope":"chat","content":"本群周五晚上开黑。"}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if got := r.Header.Get("Authorization"); got != "Bearer test-api-key" {
			t.Errorf("Authorization header = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
			"finish_reason": "stop",
			"message":       map[string]any{"role": "assistant", "content": llmResponse},
		}}})
	}))
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	cfgPath := writeConsoleTestConfig(t, dir, srv.URL,
		[]map[string]any{testBot("lili", "莉莉丝", true)}, testMemoryConfig(true, false))
	const conv = "lili|group|test-group"
	statePath := filepath.Join(dir, "data", "bots", "lili", "state.db")
	seedStateStore(t, statePath, "lili",
		store.Message{
			ConvKey: conv, MsgKey: "m-1", Role: "user", SenderID: "test-user-1", Sender: "测试成员",
			Content: "今天大家约好周五晚上一起开黑，记得来哦。",
			At:      time.Date(2026, 1, 1, 0, 0, 1, 0, time.UTC),
		},
		store.Message{
			ConvKey: conv, MsgKey: "m-2", Role: "assistant", Sender: "bot", Content: "好的，我记住啦。",
			At: time.Date(2026, 1, 1, 0, 0, 2, 0, time.UTC),
		},
	)

	var out bytes.Buffer
	if err := cmdMemoryRefresh(context.Background(),
		[]string{"-config", cfgPath, "-bot", "lili", "-conv", conv}, &out); err != nil {
		t.Fatalf("memory-refresh: %v", err)
	}
	const want = `{"status":"updated","bot":"lili","conv":"lili|group|test-group","messages":2,"users":1,"cards":1}` + "\n"
	if out.String() != want {
		t.Fatalf("stdout = %q, want %q", out.String(), want)
	}
	if calls.Load() != 1 {
		t.Fatalf("LLM calls = %d, want 1", calls.Load())
	}
	var parsed map[string]any
	if err := json.Unmarshal(out.Bytes(), &parsed); err != nil {
		t.Fatalf("stdout is not a single JSON object: %v (%q)", err, out.String())
	}
	if parsed["status"] != "updated" || parsed["cards"] != float64(1) {
		t.Fatalf("parsed result = %v", parsed)
	}
}

func TestMemoryRefreshSkippedDoesNotCallLLM(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	cfgPath := writeConsoleTestConfig(t, dir, srv.URL,
		[]map[string]any{testBot("lili", "莉莉丝", true)}, testMemoryConfig(true, false))
	const conv = "lili|group|test-group"
	statePath := filepath.Join(dir, "data", "bots", "lili", "state.db")
	seedStateStore(t, statePath, "lili",
		store.Message{ConvKey: conv, MsgKey: "m-1", Role: "user", SenderID: "u1", Content: "hi"},
		store.Message{ConvKey: conv, MsgKey: "m-2", Role: "assistant", Sender: "bot", Content: "ok"},
	)

	var out bytes.Buffer
	if err := cmdMemoryRefresh(context.Background(),
		[]string{"-config", cfgPath, "-bot", "lili", "-conv", conv}, &out); err != nil {
		t.Fatalf("memory-refresh: %v", err)
	}
	const want = `{"status":"skipped","bot":"lili","conv":"lili|group|test-group","reason":"not_enough_recent_messages","messages":0}` + "\n"
	if out.String() != want {
		t.Fatalf("stdout = %q, want %q", out.String(), want)
	}
	if calls.Load() != 0 {
		t.Fatalf("skipped refresh called the LLM: %d calls", calls.Load())
	}
	if _, err := os.Stat(filepath.Join(dir, "data", "bots", "lili", "memory.db")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("skipped refresh must not create memory.db: %v", err)
	}
}

func newRefreshFixture(t *testing.T, enabled, seed bool, baseURL string) (dir, cfgPath, conv, statePath string) {
	t.Helper()
	dir = t.TempDir()
	cfgPath = writeConsoleTestConfig(t, dir, baseURL,
		[]map[string]any{testBot("lili", "莉莉丝", true)}, testMemoryConfig(enabled, false))
	conv = "lili|group|test-group"
	statePath = filepath.Join(dir, "data", "bots", "lili", "state.db")
	if seed {
		seedStateStore(t, statePath, "lili", store.Message{
			ConvKey: conv, MsgKey: "m-1", Role: "user", SenderID: "test-user-1", Sender: "测试成员",
			Content: strings.Repeat("这是一条足够长的测试消息。", 4),
		})
	}
	return
}

func assertRefreshError(t *testing.T, out *bytes.Buffer, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected an error containing %q, got nil", want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %q, want substring %q", err.Error(), want)
	}
	if out.Len() != 0 {
		t.Fatalf("error case wrote stdout: %q", out.String())
	}
}

func TestMemoryRefreshErrors(t *testing.T) {
	t.Run("missing bot flag", func(t *testing.T) {
		_, cfgPath, conv, _ := newRefreshFixture(t, true, true, "https://example.invalid/v1")
		var out bytes.Buffer
		err := cmdMemoryRefresh(context.Background(), []string{"-config", cfgPath, "-conv", conv}, &out)
		assertRefreshError(t, &out, err, "-bot is required")
	})
	t.Run("missing conv flag", func(t *testing.T) {
		_, cfgPath, _, _ := newRefreshFixture(t, true, true, "https://example.invalid/v1")
		var out bytes.Buffer
		err := cmdMemoryRefresh(context.Background(), []string{"-config", cfgPath, "-bot", "lili"}, &out)
		assertRefreshError(t, &out, err, "-conv is required")
	})
	t.Run("malformed conv key", func(t *testing.T) {
		_, cfgPath, _, _ := newRefreshFixture(t, true, true, "https://example.invalid/v1")
		var out bytes.Buffer
		err := cmdMemoryRefresh(context.Background(), []string{"-config", cfgPath, "-bot", "lili", "-conv", "lili|group"}, &out)
		assertRefreshError(t, &out, err, "full conversation key")
	})
	t.Run("conv belongs to another bot", func(t *testing.T) {
		_, cfgPath, _, _ := newRefreshFixture(t, true, true, "https://example.invalid/v1")
		var out bytes.Buffer
		err := cmdMemoryRefresh(context.Background(), []string{"-config", cfgPath, "-bot", "lili", "-conv", "other|group|test-group"}, &out)
		assertRefreshError(t, &out, err, "belongs to bot")
	})
	t.Run("limit below lower bound", func(t *testing.T) {
		_, cfgPath, conv, _ := newRefreshFixture(t, true, true, "https://example.invalid/v1")
		var out bytes.Buffer
		err := cmdMemoryRefresh(context.Background(), []string{"-config", cfgPath, "-bot", "lili", "-conv", conv, "-limit", "3"}, &out)
		assertRefreshError(t, &out, err, "between 4 and 1000")
	})
	t.Run("limit above upper bound", func(t *testing.T) {
		_, cfgPath, conv, _ := newRefreshFixture(t, true, true, "https://example.invalid/v1")
		var out bytes.Buffer
		err := cmdMemoryRefresh(context.Background(), []string{"-config", cfgPath, "-bot", "lili", "-conv", conv, "-limit", "1001"}, &out)
		assertRefreshError(t, &out, err, "between 4 and 1000")
	})
	t.Run("unknown bot", func(t *testing.T) {
		_, cfgPath, _, _ := newRefreshFixture(t, true, true, "https://example.invalid/v1")
		var out bytes.Buffer
		err := cmdMemoryRefresh(context.Background(), []string{"-config", cfgPath, "-bot", "ghost", "-conv", "ghost|group|test-group"}, &out)
		assertRefreshError(t, &out, err, "unknown bot")
	})
	t.Run("memory disabled", func(t *testing.T) {
		dir, cfgPath, conv, _ := newRefreshFixture(t, false, true, "https://example.invalid/v1")
		var out bytes.Buffer
		err := cmdMemoryRefresh(context.Background(), []string{"-config", cfgPath, "-bot", "lili", "-conv", conv}, &out)
		assertRefreshError(t, &out, err, "memory is disabled")
		if _, err := os.Stat(filepath.Join(dir, "data", "bots", "lili", "memory.db")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("disabled memory refresh created memory.db: %v", err)
		}
	})
	t.Run("state db missing", func(t *testing.T) {
		dir, cfgPath, conv, statePath := newRefreshFixture(t, true, false, "https://example.invalid/v1")
		var out bytes.Buffer
		err := cmdMemoryRefresh(context.Background(), []string{"-config", cfgPath, "-bot", "lili", "-conv", conv}, &out)
		assertRefreshError(t, &out, err, "state.db does not exist")
		if _, err := os.Stat(statePath); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("missing state.db was created: %v", err)
		}
		if _, err := os.Stat(filepath.Join(dir, "data", "bots", "lili", "memory.db")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("missing state.db refresh created memory.db: %v", err)
		}
	})
	t.Run("llm failure writes no json", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
				"finish_reason": "stop",
				"message":       map[string]any{"role": "assistant", "content": "not json"},
			}}})
		}))
		t.Cleanup(srv.Close)
		_, cfgPath, conv, _ := newRefreshFixture(t, true, true, srv.URL)
		var out bytes.Buffer
		err := cmdMemoryRefresh(context.Background(), []string{"-config", cfgPath, "-bot", "lili", "-conv", conv}, &out)
		assertRefreshError(t, &out, err, "memory refresh failed")
	})
}

func TestMemoryTargetsFiltersAndSortsGroups(t *testing.T) {
	dir := t.TempDir()
	cfgPath := writeConsoleTestConfig(t, dir, "https://example.invalid/v1",
		[]map[string]any{
			testBot("lili", "莉莉丝", true),
			testBot("mira", "米拉", false),
			testBot("ghost", "幽灵", true),
		},
		testMemoryConfig(true, false),
	)
	dataDir := filepath.Join(dir, "data")
	statePath := filepath.Join(dataDir, "bots", "lili", "state.db")
	t0 := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	const (
		convGroup   = "lili|group|test-group-a"
		convChannel = "lili|guild_channel|test-channel"
		convC2C     = "lili|c2c|test-dm"
		convGuildDM = "lili|guild_dm|test-gdm"
	)
	seedStateStore(t, statePath, "lili",
		store.Message{ConvKey: convGroup, MsgKey: "group-1", Role: "user", SenderID: "test-member-a", Sender: "成员甲", Content: "群聊的第一条消息", At: t0.Add(5 * time.Second)},
		store.Message{ConvKey: convChannel, MsgKey: "channel-1", Role: "user", SenderID: "test-member-b", Sender: "成员乙", Content: "频道第一条消息", At: t0.Add(6 * time.Second)},
		store.Message{ConvKey: convChannel, MsgKey: "channel-2", Role: "assistant", Sender: "bot", Content: "频道回复", At: t0.Add(7 * time.Second)},
		store.Message{ConvKey: convGuildDM, MsgKey: "gdm-1", Role: "user", SenderID: "test-member-c", Sender: "成员丙", Content: "频道私信消息", At: t0.Add(8 * time.Second)},
		store.Message{ConvKey: convC2C, MsgKey: "c2c-1", Role: "user", SenderID: "test-member-d", Sender: "成员丁", Content: "私聊消息", At: t0.Add(9 * time.Second)},
	)

	var out bytes.Buffer
	if err := cmdMemoryTargets([]string{"-config", cfgPath}, &out); err != nil {
		t.Fatalf("memory-targets: %v", err)
	}
	var got memoryTargetsOutput
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("stdout is not a single JSON object: %v (%q)", err, out.String())
	}
	byID := map[string]memoryTargetBot{}
	for _, b := range got.Bots {
		byID[b.ID] = b
	}
	if len(got.Bots) != 3 {
		t.Fatalf("bots = %d, want 3 (all configured bots)", len(got.Bots))
	}
	lili := byID["lili"]
	if !lili.Enabled || !lili.Available {
		t.Fatalf("lili flags = enabled:%v available:%v", lili.Enabled, lili.Available)
	}
	wantGroups := []memoryTargetGroup{
		{Key: convChannel, Kind: "guild_channel", Title: "频道第一条消息", Messages: 2, LastAt: "2026-01-02T03:04:12Z"},
		{Key: convGroup, Kind: "group", Title: "群聊的第一条消息", Messages: 1, LastAt: "2026-01-02T03:04:10Z"},
	}
	if !reflect.DeepEqual(lili.Groups, wantGroups) {
		t.Fatalf("lili groups = %#v, want %#v", lili.Groups, wantGroups)
	}
	mira := byID["mira"]
	if mira.Enabled || mira.Available {
		t.Fatalf("mira flags = enabled:%v available:%v, want false/false", mira.Enabled, mira.Available)
	}
	if len(mira.Groups) != 0 || mira.Groups == nil {
		t.Fatalf("mira groups = %#v, want a non-null empty array", mira.Groups)
	}
	ghost := byID["ghost"]
	if !ghost.Enabled || ghost.Available {
		t.Fatalf("ghost flags = enabled:%v available:%v, want true/false", ghost.Enabled, ghost.Available)
	}
	if len(ghost.Groups) != 0 || ghost.Groups == nil {
		t.Fatalf("ghost groups = %#v, want a non-null empty array", ghost.Groups)
	}
	if strings.Contains(out.String(), `"groups":null`) {
		t.Fatalf("stdout contains null groups: %s", out.String())
	}
	if n := strings.Count(out.String(), `"groups":[]`); n != 2 {
		t.Fatalf("empty groups arrays = %d, want 2: %s", n, out.String())
	}

	// No app credentials, api keys, env values or sender ids in the output.
	var raw struct {
		Bots []map[string]json.RawMessage `json:"bots"`
	}
	if err := json.Unmarshal(out.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"test-secret", "test-api-key", "example.invalid"} {
		if strings.Contains(out.String(), secret) {
			t.Fatalf("stdout leaked %q: %s", secret, out.String())
		}
	}
	for _, sender := range []string{"test-member-a", "test-member-b", "test-member-c", "test-member-d"} {
		if strings.Contains(out.String(), sender) {
			t.Fatalf("stdout leaked sender id %q: %s", sender, out.String())
		}
	}
	wantBotFields := []string{"id", "name", "enabled", "available", "groups"}
	for i, bot := range raw.Bots {
		if len(bot) != len(wantBotFields) {
			t.Fatalf("bot[%d] has %d fields, want only %v: %v", i, len(bot), wantBotFields, bot)
		}
		for _, field := range wantBotFields {
			if _, ok := bot[field]; !ok {
				t.Fatalf("bot[%d] is missing field %q", i, field)
			}
		}
	}
	var liliGroupsRaw json.RawMessage
	for _, bot := range raw.Bots {
		var id string
		if err := json.Unmarshal(bot["id"], &id); err != nil {
			t.Fatal(err)
		}
		if id == "lili" {
			liliGroupsRaw = bot["groups"]
		}
	}
	var groups []map[string]json.RawMessage
	if err := json.Unmarshal(liliGroupsRaw, &groups); err != nil {
		t.Fatalf("lili groups are not an array: %v", err)
	}
	wantGroupFields := []string{"key", "kind", "title", "messages", "lastAt"}
	for _, group := range groups {
		if len(group) != len(wantGroupFields) {
			t.Fatalf("group has %d fields, want only %v: %v", len(group), wantGroupFields, group)
		}
		for _, field := range wantGroupFields {
			if _, ok := group[field]; !ok {
				t.Fatalf("group is missing field %q: %v", field, group)
			}
		}
	}

	if _, err := os.Stat(filepath.Join(dataDir, "bots", "mira", "state.db")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("memory-targets created mira state.db: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "bots", "ghost", "state.db")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("memory-targets created ghost state.db: %v", err)
	}

	var one bytes.Buffer
	if err := cmdMemoryTargets([]string{"-config", cfgPath, "-bot", "lili"}, &one); err != nil {
		t.Fatalf("memory-targets -bot lili: %v", err)
	}
	var gotOne memoryTargetsOutput
	if err := json.Unmarshal(one.Bytes(), &gotOne); err != nil {
		t.Fatalf("-bot output is not JSON: %v", err)
	}
	if len(gotOne.Bots) != 1 || gotOne.Bots[0].ID != "lili" || len(gotOne.Bots[0].Groups) != 2 {
		t.Fatalf("-bot lili output = %+v", gotOne)
	}

	out.Reset()
	err := cmdMemoryTargets([]string{"-config", cfgPath, "-bot", "unknown"}, &out)
	if err == nil || !strings.Contains(err.Error(), "unknown bot") {
		t.Fatalf("unknown -bot error = %v, want unknown bot", err)
	}
	if out.Len() != 0 {
		t.Fatalf("unknown -bot wrote stdout: %q", out.String())
	}
}
