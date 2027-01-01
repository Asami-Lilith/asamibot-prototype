package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBotTTSOverride(t *testing.T) {
	c := Defaults()
	c.TTS.Enabled = boolPtr(true)
	c.TTS.Mode = "clone"
	c.TTS.MaxChars = 800
	c.TTS.RefAudioPath = "/ref/lili.wav"
	// Set the nested singing pointer too: unmarshalling a per-bot override into
	// an existing non-nil pointer would otherwise mutate this global value.
	c.TTS.Singing.Enabled = boolPtr(true)
	c.TTS.Singing.DefaultVoice = "冰糖"
	l := &Loaded{Config: c, Env: &Env{File: map[string]string{}}}
	base := l.BotTTS(BotConfig{ID: "lili"})
	if base.Mode != "clone" || base.MaxChars != 800 || !base.IsEnabled() {
		t.Fatalf("base tts: %+v", base)
	}
	gm := l.BotTTS(BotConfig{ID: "gm", TTS: json.RawMessage(`{"enabled":true,"mode":"design","model":"mimo-v2.5-tts-voicedesign","voiceDesign":"二十岁出头的男性","maxChars":200,"timeoutMs":120000,"singing":{"enabled":true,"defaultVoice":"冰糖"}}`)})
	if gm.Mode != "design" || gm.MaxChars != 200 || gm.VoiceDesign == "" || gm.Model != "mimo-v2.5-tts-voicedesign" {
		t.Fatalf("gm tts override: %+v", gm)
	}
	if gm.BaseURL == "" || gm.APIKeyEnv == "" || gm.Singing.Enabled == nil || !*gm.Singing.Enabled || gm.Singing.DefaultVoice != "冰糖" {
		t.Fatalf("gm tts inherited fields/ singing: %+v", gm)
	}
	// A per-bot singing.enabled=false must not flip the global nested pointer.
	if l.TTS.Singing.Enabled == nil || !*l.TTS.Singing.Enabled {
		t.Fatal("global singing.enabled mutated by bot override")
	}
	quiet := l.BotTTS(BotConfig{ID: "gm2", TTS: json.RawMessage(`{"singing":{"enabled":false,"defaultVoice":"茉莉"}}`)})
	if quiet.Singing.Enabled == nil || *quiet.Singing.Enabled || quiet.Singing.DefaultVoice != "茉莉" {
		t.Fatalf("gm2 singing override: %+v", quiet.Singing)
	}
	if l.TTS.Singing.Enabled == nil || !*l.TTS.Singing.Enabled || l.TTS.Singing.DefaultVoice != "冰糖" {
		t.Fatalf("global singing mutated by second override: %+v", l.TTS.Singing)
	}
	// A bot override with enabled=false disables only that bot.
	off := l.BotTTS(BotConfig{ID: "x", TTS: json.RawMessage(`{"enabled":false}`)})
	if off.IsEnabled() {
		t.Fatal("per-bot tts disable ignored")
	}
	if !base.IsEnabled() {
		t.Fatal("global tts mutated by bot override")
	}
}

func TestInvalidPerBotTTSRejected(t *testing.T) {
	l := &Loaded{Config: Defaults()}
	l.Bots = []BotConfig{{ID: "gm", AppID: "1", SecretEnv: "QQ_GM_SECRET", TTS: json.RawMessage(`{"enabled":true,"maxChars":"200"}`)}}
	l.Agent.APIKeyEnv = "TEST_AI_KEY_X"
	l.Env = &Env{File: map[string]string{"QQ_GM_SECRET": "s", "TEST_AI_KEY_X": "k"}}
	if err := l.Validate(); err == nil || !strings.Contains(err.Error(), "invalid tts override") {
		t.Fatalf("invalid per-bot tts accepted: %v", err)
	}
	// null/absent overrides are valid.
	l.Bots[0].TTS = json.RawMessage(`null`)
	if err := l.Validate(); err != nil {
		t.Fatalf("null tts override rejected: %v", err)
	}
}

func boolPtr(b bool) *bool { return &b }

func TestParseEnvFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, ".env")
	if err := os.WriteFile(p, []byte("# comment\nexport A=1\nB = \"two words\"\nC='single'\nEMPTY=\nBAD LINE\nD=abc=def\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := ParseEnvFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if m["A"] != "1" || m["B"] != "two words" || m["C"] != "single" || m["D"] != "abc=def" || m["EMPTY"] != "" {
		t.Fatalf("env parse: %#v", m)
	}
	if _, ok := m["BAD LINE"]; ok {
		t.Fatal("malformed line accepted")
	}
}

func TestLoadDefaultsEnvOverrideAndValidation(t *testing.T) {
	dir := t.TempDir()
	envFile := filepath.Join(dir, "test.env")
	if err := os.WriteFile(envFile, []byte("QQ_TEST_SECRET=from-file\nTEST_AI_KEY=file-key\nBOT_OPENID=openid-1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_AI_KEY", "process-key") // process env must win over .env
	cfgJSON := `{
	  "mode":"agent","dataDir":"data","envFile":"test.env","skillsDir":"skills",
	  "bots":[{"id":"lili","name":"Lili","appId":"123","secretEnv":"QQ_TEST_SECRET"}],
	  "agent":{"baseURL":"http://127.0.0.1:9999/v1","apiKeyEnv":"TEST_AI_KEY","model":"m"},
	  "pluginTest":{"ignored":true}
	}`
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(cfgJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if l.DataDir != filepath.Join(dir, "data") || l.SkillsDir != filepath.Join(dir, "skills") {
		t.Fatalf("paths not resolved relative to config: %s %s", l.DataDir, l.SkillsDir)
	}
	if l.Env.Get("TEST_AI_KEY") != "process-key" {
		t.Fatalf("process env did not win: %q", l.Env.Get("TEST_AI_KEY"))
	}
	if l.BotSecret(l.Bots[0]) != "from-file" {
		t.Fatal("bot secret not read from envFile")
	}
	if l.AgentAPIKey(l.Bots[0]) != "process-key" {
		t.Fatal("agent key not resolved")
	}
	if l.BotOpenID(l.Bots[0]) != "openid-1" {
		t.Fatalf("bot openid: %q", l.BotOpenID(l.Bots[0]))
	}
	// Defaults survive a partial config.
	if l.Agent.MaxSteps != 8 || l.Agent.MaxTokens != 5000 || l.Agent.ReasoningEffort != "high" || l.Agent.BaseURL != "http://127.0.0.1:9999/v1" {
		t.Fatalf("agent defaults: %+v", l.Agent)
	}
	if l.History.InjectMaxChars != 180000 || l.Images.MaxBytesPerChat != 100*1024*1024 || l.Outbound.MaxChunks != 5 {
		t.Fatal("operational defaults missing")
	}
	if !l.Memory.IsEnabled() || !l.Memory.IsAutoUpdate() || !l.Style.IsLint() || l.Style.IsRewrite() {
		t.Fatalf("memory/style defaults: %+v %+v", l.Memory, l.Style)
	}
	// Intents include group/c2c + public guild messages, not privileged ones.
	in := l.BotIntents(l.Bots[0])
	if in&(1<<25) == 0 || in&(1<<30) == 0 || in&(1<<12) != 0 || in&(1<<9) != 0 {
		t.Fatalf("default intents: %d", in)
	}
	l.Gateway.GuildDM = true
	if l.BotIntents(l.Bots[0])&(1<<12) == 0 {
		t.Fatal("guild DM intent not added")
	}
	// Unknown JSON keys are ignored, malformed JSON rejected, invalid values
	// rejected.
	if err := os.WriteFile(path, []byte(`{"mode":"bogus"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("invalid mode accepted")
	}
	if err := os.WriteFile(path, []byte(`{`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("malformed JSON accepted")
	}
}

func TestSecretMissingAndSingleBotEnvDefault(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	envFile := filepath.Join(dir, "e.env")
	_ = os.WriteFile(envFile, []byte(""), 0o600)
	_ = os.WriteFile(path, []byte(`{"mode":"agent","envFile":"`+envFile+`","agent":{"baseURL":"http://x/v1","apiKeyEnv":"NOPE"},"bots":[{"id":"a","appId":"1","secretEnv":"MISSING"}]}`), 0o600)
	if _, err := Load(path); err == nil {
		t.Fatal("missing secret and API key accepted")
	}
	// Zero-config single bot from QQ_BOT_APP_ID.
	t.Setenv("QQ_BOT_APP_ID", "42")
	t.Setenv("QQ_BOT_SECRET", "s")
	t.Setenv("OPENCODE_API_KEY", "k")
	defaults := Defaults()
	defaults.EnvFile = envFile
	l := &Loaded{Config: defaults, BaseDir: dir}
	l.Env = &Env{File: map[string]string{}}
	// simulate resolve() via Load on an empty object with explicit envFile
	_ = os.WriteFile(path, []byte(`{"envFile":"`+envFile+`"}`), 0o600)
	// envFile empty content: process env supplies the values.
	l2, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(l2.Bots) != 1 || l2.Bots[0].AppID != "42" || l2.BotSecret(l2.Bots[0]) != "s" || l2.BotSecret(l2.Bots[0]) != "s" {
		t.Fatalf("zero-config bot: %+v", l2.Bots)
	}
}

func TestDragonRequiresConfiguredBot(t *testing.T) {
	mk := func(botID string) *Loaded {
		c := Defaults()
		c.Bots = []BotConfig{{ID: "gm", AppID: "1", SecretEnv: "QQ_GM_SECRET"}, {ID: "lili", AppID: "2", SecretEnv: "QQ_LILI_SECRET"}}
		c.Agent.APIKeyEnv = "OPENCODE_API_KEY"
		c.Dragon = DragonConfig{Enabled: boolPtr(true), BotID: botID}
		return &Loaded{Config: c, Env: &Env{File: map[string]string{"QQ_GM_SECRET": "s", "QQ_LILI_SECRET": "s", "OPENCODE_API_KEY": "k"}}}
	}
	if err := mk("").Validate(); err == nil || !strings.Contains(err.Error(), "dragon.botId") {
		t.Fatalf("empty dragon.botId accepted: %v", err)
	}
	if err := mk("nobody").Validate(); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("unknown dragon.botId accepted: %v", err)
	}
	if err := mk("gm").Validate(); err != nil {
		t.Fatalf("valid dragon.botId rejected: %v", err)
	}
}

func TestCommandsArcadeDisabledConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	envFile := filepath.Join(dir, "empty.env")
	if err := os.WriteFile(envFile, []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QQ_BOT_APP_ID", "42")
	t.Setenv("QQ_BOT_SECRET", "secret")
	t.Setenv("OPENCODE_API_KEY", "key")
	raw := `{
	  "envFile":"` + envFile + `",
	  "commands":{"enabled":true,"auto":true,"arcadeDisabled":["dive","lantern","all"]}
	}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	got := l.Commands.ArcadeDisabled
	if len(got) != 3 || got[0] != "dive" || got[1] != "lantern" || got[2] != "all" {
		t.Fatalf("commands.arcadeDisabled = %#v", got)
	}
	if !l.Commands.Enabled {
		t.Fatal("commands.enabled was not preserved")
	}
}

func TestArcadeDisabledDefaultsAndExplicitHarborCompatibility(t *testing.T) {
	cfg := Defaults()
	if cfg.Commands.ArcadeDisabled == nil || len(cfg.Commands.ArcadeDisabled) != 0 {
		t.Fatalf("default arcadeDisabled = %#v, want explicit empty list", cfg.Commands.ArcadeDisabled)
	}
	raw := `{"commands":{"enabled":true,"arcadeDisabled":["street","harbor"]}}`
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	got := cfg.Commands.ArcadeDisabled
	if len(got) != 2 || got[0] != "street" || got[1] != "harbor" {
		t.Fatalf("explicit arcadeDisabled = %#v", got)
	}
}
