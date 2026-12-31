package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lilith-bot/internal/config"
)

func TestPerBotTTSAndDragonGating(t *testing.T) {
	qqSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/users/@me":
			_, _ = w.Write([]byte(`{"id":"self-id","username":"bot"}`))
		case strings.Contains(r.URL.Path, "getAppAccessToken") || r.URL.Path == "/token":
			_, _ = w.Write([]byte(`{"access_token":"tok","expires_in":7200}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer qqSrv.Close()
	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"ok"}}]}`))
	}))
	defer llmSrv.Close()
	dir := t.TempDir()
	envFile := filepath.Join(dir, "test.env")
	if err := os.WriteFile(envFile, []byte("QQ_TEST_SECRET=secret\nQQ_GM_SECRET=secret\nTEST_AI_KEY=k\nMIMO_API_KEY=m\nMIMO_TTS_BASE_URL=http://127.0.0.1:1/v1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "dragon-gen.py")
	if err := os.WriteFile(script, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfgMap := map[string]any{
		"mode": "agent", "dataDir": "data", "envFile": "test.env", "skillsDir": "skills",
		"bots": []any{
			map[string]any{"id": "lili", "name": "Lili", "appId": "1", "secretEnv": "QQ_TEST_SECRET"},
			map[string]any{"id": "gm", "name": "GM", "appId": "2", "secretEnv": "QQ_GM_SECRET", "persona": "zhao-yuxuan",
				"tts": map[string]any{"enabled": true, "mode": "design", "model": "mimo-v2.5-tts-voicedesign", "voiceDesign": "二十岁出头的男性", "maxChars": 200, "apiKeyEnv": "MIMO_API_KEY", "singing": map[string]any{"enabled": true, "defaultVoice": "冰糖"}}},
		},
		"agent":   map[string]any{"baseURL": llmSrv.URL, "apiKeyEnv": "TEST_AI_KEY", "model": "fake-chat", "stream": false, "retryMax": 0},
		"gateway": map[string]any{"apiBase": qqSrv.URL, "tokenURL": qqSrv.URL + "/token", "userAgent": "app-test", "sendTimeoutMs": 3000, "tokenTimeoutMs": 3000},
		"tts":     map[string]any{"enabled": false, "mode": "clone", "apiKeyEnv": "MIMO_API_KEY", "baseUrl": "http://127.0.0.1:1/v1", "maxChars": 800},
		"dragon":  map[string]any{"enabled": true, "botId": "gm", "pythonPath": "/bin/sh", "scriptPath": script, "packageSrc": dir, "timeoutMs": 5000},
		"plugins": map[string]any{"enabled": false}, "admin": map[string]any{"enabled": false},
	}
	raw, _ := json.Marshal(cfgMap)
	cfgPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(cfgPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	a, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = a.Stop(sctx)
	}()
	// GM has its own design-mode TTS extension; LILI has none (global off).
	if a.bots["gm"].bundle.Runner.PersonaFor["gm"] != "zhao-yuxuan" || a.bots["lili"].bundle.Runner.PersonaFor["lili"] == "zhao-yuxuan" {
		t.Fatalf("per-bot persona mapping: %+v / %+v", a.bots["gm"].bundle.Runner.PersonaFor, a.bots["lili"].bundle.Runner.PersonaFor)
	}
	gmExt := a.extByBot["gm"]
	liliExt := a.extByBot["lili"]
	if gmExt.TTS == nil || gmExt.TTS.Mode() != "design" || gmExt.TTS.MaxChars() != 200 {
		t.Fatalf("gm tts ext: %+v", gmExt.TTS)
	}
	if liliExt.TTS != nil {
		t.Fatalf("lili got tts despite global disabled: %+v", liliExt.TTS)
	}
	if gmExt.Dragon == nil || liliExt.Dragon != nil {
		t.Fatalf("dragon gating gm=%v lili=%v", gmExt.Dragon != nil, liliExt.Dragon != nil)
	}
	specNames := func(bot string) map[string]bool {
		m := map[string]bool{}
		for _, s := range a.registry.Specs(bot) {
			m[s.Name] = true
		}
		return m
	}
	gmSpecs, liliSpecs := specNames("gm"), specNames("lili")
	if !gmSpecs["qq_send_voice"] || liliSpecs["qq_send_voice"] {
		t.Fatalf("voice tool availability: gm=%v lili=%v", gmSpecs["qq_send_voice"], liliSpecs["qq_send_voice"])
	}
	if !gmSpecs["qq_dragon_image"] || liliSpecs["qq_dragon_image"] {
		t.Fatalf("dragon tool availability: gm=%v lili=%v", gmSpecs["qq_dragon_image"], liliSpecs["qq_dragon_image"])
	}
	if gmSpecs["qq_bangumi_random"] {
		t.Fatal("bangumi enabled unexpectedly")
	}
}

func TestNewWiringHealthMetricsLockAndStop(t *testing.T) {
	qqSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/users/@me" {
			_, _ = w.Write([]byte(`{"id":"self-id","username":"Lilith"}`))
			return
		}
		if strings.Contains(r.URL.Path, "getAppAccessToken") || r.URL.Path == "/token" {
			_, _ = w.Write([]byte(`{"access_token":"tok","expires_in":7200}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer qqSrv.Close()
	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"ok"}}]}`))
	}))
	defer llmSrv.Close()

	dir := t.TempDir()
	envFile := filepath.Join(dir, "test.env")
	if err := os.WriteFile(envFile, []byte("QQ_TEST_SECRET=secret\nTEST_AI_KEY=k\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfgJSON := `{
	  "mode":"agent","dataDir":"data","envFile":"test.env","skillsDir":"skills",
	  "bots":[{"id":"lili","name":"Lili","appId":"123","secretEnv":"QQ_TEST_SECRET"}],
	  "agent":{"baseURL":"` + llmSrv.URL + `","apiKeyEnv":"TEST_AI_KEY","model":"fake-chat","stream":false,"retryMax":0},
	  "gateway":{"apiBase":"` + qqSrv.URL + `","tokenURL":"` + qqSrv.URL + `/token","userAgent":"app-test"},
	  "plugins":{"enabled":false},"admin":{"listen":"127.0.0.1:0"}
	}`
	cfgPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(cfgPath, []byte(cfgJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	a, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	// Per-bot tools.json is created with the compatible legacy shape.
	root := filepath.Join(cfg.DataDir, "bots", "lili")
	if b, err := os.ReadFile(filepath.Join(root, "tools.json")); err != nil || !strings.Contains(string(b), `"disabled"`) {
		t.Fatalf("tools.json: %q %v", b, err)
	}
	if len(a.botOrder) != 1 || a.bots["lili"].sender == nil || a.bots["lili"].memory == nil || a.bots["lili"].gateway == nil {
		t.Fatalf("wiring incomplete: %+v", a.botOrder)
	}
	if a.bots["lili"].bundleSelfID != "self-id" {
		t.Fatalf("self id not fetched: %q", a.bots["lili"].bundleSelfID)
	}
	if a.bots["lili"].updater == nil {
		t.Fatal("memory updater not wired")
	}
	// Second instance on the same bot data dir must be refused by the flock.
	if a2, err := New(cfg); err == nil {
		_ = a2.Stop(context.Background())
		t.Fatal("second instance acquired the same bot lock")
	}
	// /healthz is 200 even before a gateway is ready; /readyz is 503.
	rec := httptest.NewRecorder()
	a.handleHealth(true)(rec, httptest.NewRequest("GET", "/healthz", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "ok") || !strings.Contains(rec.Body.String(), `"ready":false`) {
		t.Fatalf("healthz: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	a.handleHealth(false)(rec, httptest.NewRequest("GET", "/readyz", nil))
	if rec.Code != 503 {
		t.Fatalf("readyz before ready: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	a.handleMetrics(rec, httptest.NewRequest("GET", "/metrics", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "lilith_uptime_seconds") {
		t.Fatalf("metrics: %d", rec.Code)
	}
	// No secrets in health output.
	if strings.Contains(rec.Body.String(), "secret") {
		t.Fatal("health/metrics output leaked secret")
	}
	sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.Stop(sctx); err != nil {
		t.Fatalf("stop: %v", err)
	}
	// After a clean stop the lock is released, so a new instance can open.
	a3, err := New(cfg)
	if err != nil {
		t.Fatalf("relock after stop: %v", err)
	}
	_ = a3.Stop(context.Background())
}
