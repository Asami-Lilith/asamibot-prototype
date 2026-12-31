package media

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"lilith-bot/internal/config"
)

const (
	defaultTTSBaseURL   = "https://api.xiaomimimo.com/v1"
	defaultTTSModel     = "mimo-v2.5-tts-voiceclone"
	defaultTTSRefAudio  = "~/qq_bot/data/voice_ref/lilith_ref.wav"
	defaultTTSMaxChars  = 800
	defaultTTSTimeout   = 120000
	maxTTSVoiceBase64   = 10 * 1024 * 1024
	maxTTSDesignChars   = 300
	maxTTSResponseBytes = 64 * 1024 * 1024
	maxTTSAudioBytes    = 20 * 1024 * 1024
)

var ttsDefaultModels = map[string]string{
	"clone":  "mimo-v2.5-tts-voiceclone",
	"design": "mimo-v2.5-tts-voicedesign",
	"preset": "mimo-v2.5-tts",
}

var ttsPresetVoices = map[string]string{
	"mimo_default": "默认音色，中国集群为冰糖、其它集群为 Mia",
	"冰糖":           "中文女声，清亮",
	"茉莉":           "中文女声",
	"苏打":           "中文男声",
	"白桦":           "中文男声",
	"Mia":          "英文女声",
	"Chloe":        "英文女声",
	"Milo":         "英文男声",
	"Dean":         "英文男声",
}

var ttsPresetOrder = []string{"mimo_default", "冰糖", "茉莉", "苏打", "白桦", "Mia", "Chloe", "Milo", "Dean"}

var ttsSingTag = regexpMustCompile(`(?i)^\s*[（(\[]\s*(?:唱歌|singing|sing)\s*[)）\]]\s*`)

// PresetVoiceNames lists the built-in preset voices in the legacy order.
func PresetVoiceNames() []string { return append([]string(nil), ttsPresetOrder...) }

// WithSingingTag ensures a singing request begins with the (唱歌) tag.
func WithSingingTag(text string) string {
	value := strings.TrimSpace(text)
	if ttsSingTag.MatchString(value) {
		return value
	}
	return "(唱歌)" + value
}

// VoiceOptions controls one synthesis. Mode overrides the configured mode
// (clone/design/preset). Sing forces the preset model and a singing tag.
// PresetVoice selects a built-in voice for preset/singing; Voice is the voice
// design description for design mode; Style is the delivery instruction.
type VoiceOptions struct {
	Mode        string `json:"mode,omitempty"`
	Voice       string `json:"voice,omitempty"`
	Style       string `json:"style,omitempty"`
	Sing        bool   `json:"sing,omitempty"`
	PresetVoice string `json:"presetVoice,omitempty"`
}

type ttsMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ttsAudioRequest struct {
	Format string `json:"format,omitempty"`
	Voice  string `json:"voice,omitempty"`
}

type ttsRequest struct {
	Model    string          `json:"model"`
	Messages []ttsMessage    `json:"messages"`
	Audio    ttsAudioRequest `json:"audio"`
}

type ttsResponse struct {
	Choices []struct {
		Message struct {
			Audio struct {
				Data string `json:"data"`
			} `json:"audio"`
		} `json:"message"`
	} `json:"choices"`
}

// TTS is a MIMO OpenAI-compatible TTS client. It never uploads or sends QQ
// messages itself.
type TTS struct {
	mode           string
	customModel    string
	baseURL        string
	apiKeyEnv      string
	refPath        string
	stylePrompt    string
	voiceDesign    string
	voiceName      string
	maxChars       int
	timeout        time.Duration
	singingEnabled bool
	singingDefault string
	getenv         func(string) string
	log            *slog.Logger
	mu             sync.Mutex
	client         *http.Client
	refCache       string
	refMod         time.Time
	refSize        int64
}

// NewTTS builds the client. It does not reject a missing API key or reference
// audio; Available reports runtime readiness. Construction fails only for an
// invalid mode/configuration.
func NewTTS(cfg config.TTSConfig, getenv func(string) string, log *slog.Logger) (*TTS, error) {
	mode := strings.ToLower(strings.TrimSpace(cfg.Mode))
	if mode == "" {
		mode = "clone"
	}
	if _, ok := ttsDefaultModels[mode]; !ok {
		return nil, fmt.Errorf("unknown TTS mode %q (use clone, design or preset)", cfg.Mode)
	}
	if getenv == nil {
		getenv = os.Getenv
	}
	baseURL := strings.TrimSpace(cfg.BaseURL)
	if baseURL == "" {
		baseURL = strings.TrimSpace(getenv("MIMO_TTS_BASE_URL"))
	}
	if baseURL == "" {
		baseURL = defaultTTSBaseURL
	}
	apiKeyEnv := strings.TrimSpace(cfg.APIKeyEnv)
	if apiKeyEnv == "" {
		apiKeyEnv = "MIMO_API_KEY"
	}
	refPath := strings.TrimSpace(cfg.RefAudioPath)
	if refPath == "" {
		refPath = strings.TrimSpace(getenv("MIMO_TTS_REF_AUDIO"))
	}
	if refPath == "" {
		refPath = defaultTTSRefAudio
	}
	refPath = expandHome(refPath)
	maxChars := intOrDefault(cfg.MaxChars, defaultTTSMaxChars)
	timeoutMs := intOrDefault(cfg.TimeoutMs, defaultTTSTimeout)
	t := &TTS{
		mode: mode, customModel: strings.TrimSpace(cfg.Model), baseURL: strings.TrimRight(baseURL, "/"),
		apiKeyEnv: apiKeyEnv, refPath: refPath, stylePrompt: strings.TrimSpace(cfg.StylePrompt),
		voiceDesign: strings.TrimSpace(cfg.VoiceDesign), voiceName: strings.TrimSpace(cfg.Voice),
		maxChars: maxChars, timeout: time.Duration(timeoutMs) * time.Millisecond,
		singingEnabled: cfg.Singing.Enabled != nil && *cfg.Singing.Enabled,
		singingDefault: strings.TrimSpace(cfg.Singing.DefaultVoice),
		getenv:         getenv, log: loggerOr(log),
	}
	if t.voiceName == "" {
		t.voiceName = "mimo_default"
	}
	if t.singingDefault == "" {
		t.singingDefault = "mimo_default"
	}
	t.client = &http.Client{Timeout: t.timeout}
	return t, nil
}

// Mode returns the configured TTS mode.
func (t *TTS) Mode() string {
	if t == nil {
		return ""
	}
	return t.mode
}

// MaxChars returns the configured per-request text budget after truncation.
func (t *TTS) MaxChars() int {
	if t == nil {
		return 0
	}
	return t.maxChars
}

// SetHTTPClient injects a client, primarily for httptest. Passing nil restores
// the default client with the configured timeout.
func (t *TTS) SetHTTPClient(client *http.Client) *TTS {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	if client == nil {
		t.client = &http.Client{Timeout: t.timeout}
	} else {
		t.client = client
	}
	t.mu.Unlock()
	return t
}

// Available reports whether a key is present and, for clone mode, the
// reference audio exists and its base64 form fits within 10 MiB.
func (t *TTS) Available() bool {
	if t == nil || strings.TrimSpace(t.getenv(t.apiKeyEnv)) == "" {
		return false
	}
	if t.mode == "clone" {
		if _, err := t.referenceDataURI(); err != nil {
			return false
		}
	}
	return true
}

// CanSing reports whether singing was explicitly enabled and the engine is
// available (API key present; for clone mode, including its reference audio).
func (t *TTS) CanSing() bool {
	if t == nil || !t.singingEnabled {
		return false
	}
	return t.Available()
}

func (t *TTS) referenceDataURI() (string, error) {
	info, err := os.Stat(t.refPath)
	if err != nil {
		return "", fmt.Errorf("MIMO TTS reference audio not found: %s", t.refPath)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("MIMO TTS reference audio is not a regular file: %s", t.refPath)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.refCache != "" && t.refMod.Equal(info.ModTime()) && t.refSize == info.Size() {
		return t.refCache, nil
	}
	data, err := os.ReadFile(t.refPath)
	if err != nil {
		return "", fmt.Errorf("read MIMO TTS reference audio: %w", err)
	}
	if len(data) == 0 {
		return "", fmt.Errorf("MIMO TTS reference audio is empty: %s", t.refPath)
	}
	if base64.StdEncoding.EncodedLen(len(data)) > maxTTSVoiceBase64 {
		return "", fmt.Errorf("MIMO TTS reference audio base64 exceeds 10 MiB: %s", t.refPath)
	}
	mime := "audio/wav"
	if strings.HasSuffix(strings.ToLower(t.refPath), ".mp3") {
		mime = "audio/mpeg"
	}
	uri := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
	t.refCache = uri
	t.refMod = info.ModTime()
	t.refSize = info.Size()
	return uri, nil
}

// Synthesize calls MIMO chat/completions and returns audio bytes plus MIME.
func (t *TTS) Synthesize(ctx context.Context, text string, opts VoiceOptions) ([]byte, string, error) {
	if t == nil {
		return nil, "", errors.New("TTS is nil")
	}
	key := strings.TrimSpace(t.getenv(t.apiKeyEnv))
	if key == "" {
		return nil, "", fmt.Errorf("MIMO TTS credential %s is not set", t.apiKeyEnv)
	}
	if opts.Sing && !t.CanSing() {
		return nil, "", errors.New("MIMO TTS singing is not enabled or available")
	}
	ctx = ctxOrBackground(ctx)
	mode := t.mode
	if opts.Mode != "" {
		mode = strings.ToLower(strings.TrimSpace(opts.Mode))
	}
	if opts.Sing {
		mode = "preset"
	}
	if _, ok := ttsDefaultModels[mode]; !ok {
		return nil, "", fmt.Errorf("unknown TTS mode %q (use clone, design or preset)", mode)
	}
	rawText := strings.TrimSpace(text)
	if opts.Sing {
		rawText = WithSingingTag(rawText)
	}
	hasSingTag := ttsSingTag.MatchString(rawText)
	bodyText := rawText
	if hasSingTag && mode != "preset" {
		// Clone/design treat the tag as literal text; strip it.
		bodyText = ttsSingTag.ReplaceAllString(bodyText, "")
	}
	bodyText = trimAndClip(bodyText, t.maxChars)
	if bodyText == "" {
		return nil, "", errors.New("TTS text is empty")
	}
	style := strings.TrimSpace(opts.Style)
	if style == "" {
		style = t.stylePrompt
	}
	styleText := trimAndClip(style, maxTTSDesignChars)
	audio := ttsAudioRequest{}
	userContent := ""
	model := ""
	switch mode {
	case "clone":
		refURI, err := t.referenceDataURI()
		if err != nil {
			return nil, "", err
		}
		if score := t.customModel; score != "" {
			model = score
		} else {
			model = ttsDefaultModels[mode]
		}
		userContent = styleText
		audio.Voice = refURI
	case "design":
		if t.customModel != "" {
			model = t.customModel
		} else {
			model = ttsDefaultModels[mode]
		}
		voice := strings.TrimSpace(opts.Voice)
		if voice == "" {
			voice = t.voiceDesign
		}
		parts := make([]string, 0, 2)
		if v := trimAndClip(voice, maxTTSDesignChars); v != "" {
			parts = append(parts, v)
		}
		if styleText != "" {
			parts = append(parts, styleText)
		}
		userContent = strings.Join(parts, "；")
		if userContent == "" {
			userContent = trimAndClip(t.voiceDesign, maxTTSDesignChars)
		}
		if userContent == "" {
			return nil, "", errors.New("design TTS mode needs a voice description")
		}
		audio.Format = "wav"
	case "preset":
		if opts.Sing {
			// Singing always uses the preset model regardless of the base
			// clone/design model configured for ordinary speech.
			model = "mimo-v2.5-tts"
		} else if t.customModel != "" {
			model = t.customModel
		} else {
			model = ttsDefaultModels[mode]
		}
		voice := strings.TrimSpace(opts.PresetVoice)
		if voice == "" {
			if opts.Sing {
				voice = t.singingDefault
			} else {
				voice = t.voiceName
			}
		}
		if _, ok := ttsPresetVoices[voice]; !ok {
			return nil, "", fmt.Errorf("unknown preset voice %q; use one of %s", voice, strings.Join(ttsPresetOrder, ", "))
		}
		userContent = styleText
		audio.Format = "wav"
		audio.Voice = voice
	}
	reqBody := ttsRequest{
		Model:    model,
		Messages: []ttsMessage{{Role: "user", Content: userContent}, {Role: "assistant", Content: bodyText}},
		Audio:    audio,
	}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return nil, "", fmt.Errorf("encode TTS request: %w", err)
	}
	reqCtx, cancel := context.WithTimeout(ctx, t.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, t.baseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, "", fmt.Errorf("build TTS request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	t.mu.Lock()
	client := t.client
	t.mu.Unlock()
	if client == nil {
		client = &http.Client{Timeout: t.timeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("MIMO TTS request failed: %s", sanitizeTTS(key, err.Error()))
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, "", fmt.Errorf("MIMO TTS HTTP %d: %s", resp.StatusCode, sanitizeTTS(key, tailRunes(string(body), 300)))
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxTTSResponseBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("read MIMO TTS response: %s", sanitizeTTS(key, err.Error()))
	}
	if len(raw) > maxTTSResponseBytes {
		return nil, "", fmt.Errorf("MIMO TTS response exceeds %d bytes", maxTTSResponseBytes)
	}
	var parsed ttsResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, "", errors.New("MIMO TTS returned non-JSON")
	}
	if len(parsed.Choices) == 0 {
		return nil, "", errors.New("MIMO TTS returned no choices")
	}
	encoded := parsed.Choices[0].Message.Audio.Data
	if encoded == "" {
		return nil, "", errors.New("MIMO TTS returned no audio")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, "", errors.New("MIMO TTS returned invalid base64 audio")
	}
	if len(data) == 0 {
		return nil, "", errors.New("MIMO TTS returned empty audio")
	}
	if len(data) > maxTTSAudioBytes {
		return nil, "", fmt.Errorf("MIMO TTS audio exceeds %d bytes", maxTTSAudioBytes)
	}
	contentType, ok := sniffAudio(data)
	if !ok {
		return nil, "", errors.New("MIMO TTS returned unsupported audio format")
	}
	return data, contentType, nil
}

func sniffAudio(data []byte) (string, bool) {
	if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WAVE" {
		return "audio/wav", true
	}
	if len(data) >= 4 && (string(data[:3]) == "ID3" || (data[0] == 0xff && data[1]&0xe0 == 0xe0)) {
		return "audio/mpeg", true
	}
	if len(data) >= 4 && string(data[:4]) == "OggS" {
		return "audio/ogg", true
	}
	if len(data) >= 4 && string(data[:4]) == "fLaC" {
		return "audio/flac", true
	}
	return "", false
}

func sanitizeTTS(secret, text string) string {
	if secret != "" {
		text = strings.ReplaceAll(text, secret, "[REDACTED]")
	}
	return redactURLQueries(text)
}

// regexpMustCompile keeps the regex declaration close to the other constants.
func regexpMustCompile(expr string) *regexp.Regexp { return regexp.MustCompile(expr) }
