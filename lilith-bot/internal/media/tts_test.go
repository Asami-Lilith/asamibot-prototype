package media

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"lilith-bot/internal/config"
)

type ttsTestBody struct {
	Model    string `json:"model"`
	Messages []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"messages"`
	Audio struct {
		Format string `json:"format"`
		Voice  string `json:"voice"`
	} `json:"audio"`
}

func ttsWriteOK(w http.ResponseWriter, audio []byte) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"choices": []any{map[string]any{
			"message": map[string]any{"audio": map[string]any{"data": base64.StdEncoding.EncodeToString(audio)}},
		}},
	})
}

func ttsEnv(key string) func(string) string {
	return func(name string) string {
		if name == "TEST_MIMO_KEY" {
			return key
		}
		return ""
	}
}

func ttsRefFile(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ref.wav")
	writeTestFile(t, path, data, 0o640)
	return path
}

func TestTTSCloneRequestAndAudioValidation(t *testing.T) {
	refData := tinyWAV()
	type capturedRequest struct {
		url, auth, contentType string
		body                   ttsTestBody
	}
	requests := make(chan capturedRequest, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured := capturedRequest{url: r.URL.Path, auth: r.Header.Get("Authorization"), contentType: r.Header.Get("Content-Type")}
		if err := json.NewDecoder(r.Body).Decode(&captured.body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		requests <- captured
		ttsWriteOK(w, refData)
	}))
	defer srv.Close()
	tts, err := NewTTS(config.TTSConfig{
		Mode: "clone", APIKeyEnv: "TEST_MIMO_KEY", BaseURL: srv.URL,
		RefAudioPath: ttsRefFile(t, refData), MaxChars: 5, TimeoutMs: 2000, StylePrompt: "温柔一点",
	}, ttsEnv("test-key"), testLogger())
	if err != nil {
		t.Fatal(err)
	}
	if !tts.Available() {
		t.Fatal("clone TTS should be available")
	}
	tts.SetHTTPClient(srv.Client())
	data, contentType, err := tts.Synthesize(context.Background(), "一二三四五六七", VoiceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(refData) || contentType != "audio/wav" {
		t.Fatalf("audio = %d bytes, type=%q", len(data), contentType)
	}
	got := <-requests
	gotURL, gotAuth, gotContentType, gotBody := got.url, got.auth, got.contentType, got.body
	if gotURL != "/chat/completions" || gotAuth != "Bearer test-key" || gotContentType != "application/json" {
		t.Fatalf("request url=%q auth=%q content-type=%q", gotURL, gotAuth, gotContentType)
	}
	if gotBody.Model != "mimo-v2.5-tts-voiceclone" || len(gotBody.Messages) != 2 ||
		gotBody.Messages[0].Role != "user" || gotBody.Messages[1].Role != "assistant" {
		t.Fatalf("body = %+v", gotBody)
	}
	if gotBody.Messages[0].Content != "温柔一点" || gotBody.Messages[1].Content != "一二三四五" {
		t.Fatalf("messages = %+v", gotBody.Messages)
	}
	wantVoice := "data:audio/wav;base64," + base64.StdEncoding.EncodeToString(refData)
	if gotBody.Audio.Voice != wantVoice {
		t.Fatalf("audio.voice = %q, want data URI", gotBody.Audio.Voice)
	}
	if _, _, err := tts.Synthesize(context.Background(), "(唱歌)后来", VoiceOptions{Style: "轻快地"}); err != nil {
		t.Fatal(err)
	}
	gotBody = (<-requests).body
	if gotBody.Messages[1].Content != "后来" || gotBody.Messages[0].Content != "轻快地" {
		t.Fatalf("clone should strip singing tag: %+v", gotBody.Messages)
	}
}

func TestTTSDesignPresetAndSingingBodies(t *testing.T) {
	ref := tinyWAV()
	bodies := make(chan ttsTestBody, 16)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body ttsTestBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode: %v", err)
		}
		bodies <- body
		ttsWriteOK(w, ref)
	}))
	defer srv.Close()
	base := config.TTSConfig{
		APIKeyEnv: "TEST_MIMO_KEY", BaseURL: srv.URL, MaxChars: 20, TimeoutMs: 2000,
		VoiceDesign: "沉稳的中年男声",
	}
	designCfg := base
	designCfg.Mode = "design"
	design, err := NewTTS(designCfg, ttsEnv("k"), testLogger())
	if err != nil {
		t.Fatal(err)
	}
	design.SetHTTPClient(srv.Client())
	if !design.Available() {
		t.Fatal("design should be available without reference audio")
	}
	if _, _, err := design.Synthesize(context.Background(), "你好", VoiceOptions{Voice: "二十岁出头的女性，声音清亮", Style: "轻快地"}); err != nil {
		t.Fatal(err)
	}
	gotBody := <-bodies
	if gotBody.Model != "mimo-v2.5-tts-voicedesign" || gotBody.Audio.Format != "wav" || gotBody.Audio.Voice != "" ||
		gotBody.Messages[0].Content != "二十岁出头的女性，声音清亮；轻快地" {
		t.Fatalf("design body = %+v", gotBody)
	}
	if _, _, err := design.Synthesize(context.Background(), "（sing）小星星", VoiceOptions{}); err != nil {
		t.Fatal(err)
	}
	gotBody = <-bodies
	if gotBody.Messages[0].Content != "沉稳的中年男声" || gotBody.Messages[1].Content != "小星星" {
		t.Fatalf("design default prompt/stripped tag = %+v", gotBody.Messages)
	}
	empty := base
	empty.Mode = "design"
	empty.VoiceDesign = ""
	emptyDesign, _ := NewTTS(empty, ttsEnv("k"), testLogger())
	emptyDesign.SetHTTPClient(srv.Client())
	if _, _, err := emptyDesign.Synthesize(context.Background(), "hi", VoiceOptions{}); err == nil {
		t.Fatal("design without a voice description should fail")
	}

	presetCfg := base
	presetCfg.Mode = "preset"
	presetCfg.Voice = "冰糖"
	preset, _ := NewTTS(presetCfg, ttsEnv("k"), testLogger())
	preset.SetHTTPClient(srv.Client())
	if _, _, err := preset.Synthesize(context.Background(), "hi", VoiceOptions{}); err != nil {
		t.Fatal(err)
	}
	gotBody = <-bodies
	if gotBody.Model != "mimo-v2.5-tts" || gotBody.Audio.Format != "wav" || gotBody.Audio.Voice != "冰糖" {
		t.Fatalf("preset body = %+v", gotBody)
	}

	cloneCfg := base
	cloneCfg.Mode = "clone"
	cloneCfg.RefAudioPath = ttsRefFile(t, ref)
	cloneCfg.Singing.Enabled = boolPtr(true)
	clone, _ := NewTTS(cloneCfg, ttsEnv("k"), testLogger())
	clone.SetHTTPClient(srv.Client())
	if !clone.CanSing() {
		t.Fatal("singing should be available when enabled with a reference audio")
	}
	_, _, err = clone.Synthesize(context.Background(), "后来", VoiceOptions{Sing: true, PresetVoice: "冰糖"})
	if err != nil {
		t.Fatal(err)
	}
	gotBody = <-bodies
	if gotBody.Model != "mimo-v2.5-tts" || gotBody.Audio.Voice != "冰糖" ||
		gotBody.Messages[1].Content != "(唱歌)后来" || gotBody.Audio.Format != "wav" {
		t.Fatalf("singing body = %+v", gotBody)
	}
	if _, _, err := preset.Synthesize(context.Background(), "hi", VoiceOptions{PresetVoice: "不存在"}); err == nil {
		t.Fatal("unknown preset voice should fail")
	}
	if WithSingingTag("后来") != "(唱歌)后来" || WithSingingTag("(唱歌)后来") != "(唱歌)后来" {
		t.Fatal("WithSingingTag behavior changed")
	}
	if len(PresetVoiceNames()) != 9 || PresetVoiceNames()[0] != "mimo_default" {
		t.Fatalf("preset voices = %v", PresetVoiceNames())
	}
	disabledSinging, _ := NewTTS(presetCfg, ttsEnv("k"), testLogger())
	disabledSinging.SetHTTPClient(srv.Client())
	if disabledSinging.CanSing() {
		t.Fatal("singing must be disabled unless singing.enabled is true")
	}
	if _, _, err := disabledSinging.Synthesize(context.Background(), "hi", VoiceOptions{Sing: true}); err == nil {
		t.Fatal("singing with singing.enabled false must fail")
	}
}

func TestTTSAvailableAndErrorsDoNotLeakKey(t *testing.T) {
	ref := tinyWAV()
	// No key.
	noKey, _ := NewTTS(config.TTSConfig{Mode: "clone", RefAudioPath: ttsRefFile(t, ref)}, ttsEnv(""), testLogger())
	if noKey.Available() {
		t.Fatal("missing key should be unavailable")
	}
	// Key but missing reference audio.
	noRef, _ := NewTTS(config.TTSConfig{Mode: "clone", APIKeyEnv: "TEST_MIMO_KEY", RefAudioPath: filepath.Join(t.TempDir(), "missing.wav")}, ttsEnv("k"), testLogger())
	if noRef.Available() {
		t.Fatal("missing reference audio should be unavailable")
	}
	// Oversized reference: 8 MiB raw -> base64 > 10 MiB.
	bigRef := ttsRefFile(t, make([]byte, 8*1024*1024))
	tooBig, _ := NewTTS(config.TTSConfig{Mode: "clone", APIKeyEnv: "TEST_MIMO_KEY", RefAudioPath: bigRef}, ttsEnv("k"), testLogger())
	if tooBig.Available() {
		t.Fatal("reference audio whose base64 exceeds 10 MiB should be unavailable")
	}
	// Preset is available with just a key.
	preset, _ := NewTTS(config.TTSConfig{Mode: "preset", APIKeyEnv: "TEST_MIMO_KEY"}, ttsEnv("k"), testLogger())
	if !preset.Available() {
		t.Fatal("preset mode should not require a reference audio")
	}
	if _, err := NewTTS(config.TTSConfig{Mode: "bogus"}, ttsEnv("k"), testLogger()); err == nil {
		t.Fatal("unknown mode should fail construction")
	}

	secret := "super-secret-key-123"
	var mode atomic.Value
	mode.Store("http")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		selected, _ := mode.Load().(string)
		switch selected {
		case "http":
			w.WriteHeader(500)
			_, _ = w.Write([]byte("echo " + secret))
		case "empty":
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{}})
		case "noaudio":
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"audio": map[string]any{"data": ""}}}}})
		case "badbase64":
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"audio": map[string]any{"data": "!!!"}}}}})
		case "notaudio":
			ttsWriteOK(w, []byte("this is not audio"))
		case "slow":
			time.Sleep(150 * time.Millisecond)
			ttsWriteOK(w, ref)
		}
	}))
	defer srv.Close()
	tts, _ := NewTTS(config.TTSConfig{Mode: "preset", APIKeyEnv: "TEST_MIMO_KEY", BaseURL: srv.URL, TimeoutMs: 1000}, ttsEnv(secret), testLogger())
	tts.SetHTTPClient(srv.Client())
	for _, tc := range []struct {
		name string
		err  string
	}{
		{"http", "HTTP 500"}, {"empty", "no choices"}, {"noaudio", "no audio"},
		{"badbase64", "invalid base64"}, {"notaudio", "unsupported audio format"},
	} {
		mode.Store(tc.name)
		_, _, err := tts.Synthesize(context.Background(), "hi", VoiceOptions{})
		if err == nil || !strings.Contains(err.Error(), tc.err) {
			t.Fatalf("%s error = %v, want %q", tc.name, err, tc.err)
		}
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("%s error leaked the API key: %v", tc.name, err)
		}
	}
	// Timeout is enforced by the configured deadline.
	timeoutTTS, _ := NewTTS(config.TTSConfig{Mode: "preset", APIKeyEnv: "TEST_MIMO_KEY", BaseURL: srv.URL, TimeoutMs: 20}, ttsEnv(secret), testLogger())
	timeoutTTS.SetHTTPClient(srv.Client())
	mode.Store("slow")
	start := time.Now()
	_, _, err := timeoutTTS.Synthesize(context.Background(), "hi", VoiceOptions{})
	if err == nil {
		t.Fatal("slow TTS should time out")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("timeout took too long: %s", elapsed)
	}
	// A canceled parent context is honored too.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	mode.Store("slow")
	if _, _, err := tts.Synthesize(ctx, "hi", VoiceOptions{}); err == nil {
		t.Fatal("canceled context should fail")
	}
}

func TestTTSContextAndHTTPClientInjection(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ttsWriteOK(w, tinyWAV())
	}))
	defer srv.Close()
	tts, _ := NewTTS(config.TTSConfig{
		Mode: "preset", APIKeyEnv: "TEST_MIMO_KEY", BaseURL: srv.URL, TimeoutMs: 2000,
	}, ttsEnv("k"), testLogger())
	injected := srv.Client()
	tts.SetHTTPClient(injected)
	if _, _, err := tts.Synthesize(context.Background(), "hi", VoiceOptions{}); err != nil {
		t.Fatal(err)
	}
	// A nil client restores the default.
	tts.SetHTTPClient(nil)
	if _, _, err := tts.Synthesize(context.Background(), "hi", VoiceOptions{}); err != nil {
		t.Fatal(err)
	}
}
