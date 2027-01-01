package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Config struct {
	Mode          string         `json:"mode"`
	DataDir       string         `json:"dataDir,omitempty"`
	WorkspaceRoot string         `json:"workspaceRoot,omitempty"` // legacy
	StateDir      string         `json:"stateDir,omitempty"`      // legacy
	EnvFile       string         `json:"envFile,omitempty"`
	SkillsDir     string         `json:"skillsDir,omitempty"`
	Bots          []BotConfig    `json:"bots,omitempty"`
	Agent         AgentConfig    `json:"agent"`
	History       HistoryConfig  `json:"history"`
	Images        ImagesConfig   `json:"images"`
	Echo          EchoConfig     `json:"echo"`
	Ambient       AmbientConfig  `json:"ambient"`
	Rest          RestConfig     `json:"rest"`
	Commands      CommandsConfig `json:"commands"`
	Markdown      MarkdownConfig `json:"markdown"`
	Stickers      StickersConfig `json:"stickers"`
	Kaomoji       KaomojiConfig  `json:"kaomoji"`
	Aigengtu      AigengtuConfig `json:"aigengtu"`
	TTS           TTSConfig      `json:"tts"`
	Dragon        DragonConfig   `json:"dragon"`
	Bangumi       BangumiConfig  `json:"bangumi"`
	Search        SearchConfig   `json:"search"`
	Style         StyleConfig    `json:"style"`
	Persona       PersonaConfig  `json:"persona"`
	Plugins       PluginsConfig  `json:"plugins"`
	Tools         ToolsConfig    `json:"tools"`
	Gateway       GatewayConfig  `json:"gateway"`
	Admin         AdminConfig    `json:"admin"`
	Logging       LoggingConfig  `json:"logging"`
	Outbound      OutboundConfig `json:"outbound"`
	Memory        MemoryConfig   `json:"memory"`
}

type BotConfig struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	AppID     string   `json:"appId"`
	SecretEnv string   `json:"secretEnv,omitempty"`
	Secret    string   `json:"secret,omitempty"` // prefer secretEnv
	Enabled   *bool    `json:"enabled,omitempty"`
	OpenIDEnv string   `json:"openIdEnv,omitempty"`
	Intents   *int64   `json:"intents,omitempty"`
	Persona   string   `json:"persona,omitempty"` // skill name, default lilith-persona
	Tools     []string `json:"tools,omitempty"`
	Model     string   `json:"model,omitempty"`
	Reasoning string   `json:"reasoning,omitempty"`
	MaxTokens int      `json:"maxTokens,omitempty"`
	// legacy per-bot TTS override (only the enabled flag is honoured here).
	TTS json.RawMessage `json:"tts,omitempty"`
}

func (b BotConfig) IsEnabled() bool { return b.Enabled == nil || *b.Enabled }

type AgentConfig struct {
	Provider           string   `json:"provider,omitempty"`
	BaseURL            string   `json:"baseURL,omitempty"`
	APIKeyEnv          string   `json:"apiKeyEnv,omitempty"`
	APIKey             string   `json:"apiKey,omitempty"`
	Model              string   `json:"model,omitempty"`
	MaxTokens          int      `json:"maxTokens,omitempty"`
	TimeoutMs          int      `json:"timeoutMs,omitempty"`        // turn timeout
	RequestTimeoutMs   int      `json:"requestTimeoutMs,omitempty"` // one LLM request
	Temperature        *float64 `json:"temperature,omitempty"`
	ReasoningEffort    string   `json:"reasoningEffort,omitempty"`
	MaxSteps           int      `json:"maxSteps,omitempty"`
	MaxSteerRestarts   int      `json:"maxSteerRestarts,omitempty"`
	MaxToolResultChars int      `json:"maxToolResultChars,omitempty"`
	ContextWindow      int      `json:"contextWindow,omitempty"`
	Stream             *bool    `json:"stream,omitempty"`
	UserAgent          string   `json:"userAgent,omitempty"`
	SessionHeader      string   `json:"sessionHeader,omitempty"`
	RetryMax           int      `json:"retryMax,omitempty"`
	FallbackReply      string   `json:"fallbackReply,omitempty"`
	QualityRetry       int      `json:"qualityRetry,omitempty"`
	InjectVision       *bool    `json:"injectVision,omitempty"`
	MaxVisionImages    int      `json:"maxVisionImages,omitempty"`
	MaxVisionBytes     int      `json:"maxVisionBytes,omitempty"`
	StaticPrompt       string   `json:"staticPrompt,omitempty"`
}

type HistoryConfig struct {
	InjectMaxChars int   `json:"injectMaxChars,omitempty"`
	MaxMessages    int   `json:"maxMessages,omitempty"`
	KeepContext    bool  `json:"keepContext,omitempty"`
	MirrorJSONL    *bool `json:"mirrorJsonl,omitempty"`
}

type ImagesConfig struct {
	MaxBytesPerChat      int `json:"maxBytesPerChat,omitempty"`
	MaxAgeDays           int `json:"maxAgeDays,omitempty"`
	CacheMaxBytes        int `json:"cacheMaxBytes,omitempty"`
	CacheMaxAgeDays      int `json:"cacheMaxAgeDays,omitempty"`
	MaxBytes             int `json:"maxBytes,omitempty"`
	DownloadTimeoutMs    int `json:"downloadTimeoutMs,omitempty"`
	PruneIntervalMinutes int `json:"pruneIntervalMinutes,omitempty"`
}

type EchoConfig struct {
	Prefix   string `json:"prefix,omitempty"`
	MaxChars int    `json:"maxChars,omitempty"`
}

type AmbientConfig struct {
	Enabled       *bool `json:"enabled,omitempty"`
	BatchMs       int   `json:"batchMs,omitempty"`
	MinIntervalMs int   `json:"minIntervalMs,omitempty"`
	MaxPerMinute  int   `json:"maxPerMinute,omitempty"`
	MaxMessages   int   `json:"maxMessages,omitempty"`
	DropOnLimit   *bool `json:"dropOnLimit,omitempty"`
	Channels      *bool `json:"channels,omitempty"` // guild channels with MESSAGE_CREATE
}

func (a AmbientConfig) IsEnabled() bool     { return a.Enabled != nil && *a.Enabled }
func (a AmbientConfig) IsDropOnLimit() bool { return a.DropOnLimit != nil && *a.DropOnLimit }

type RestConfig struct {
	Enabled      *bool    `json:"enabled,omitempty"`
	AdminOpenIDs []string `json:"adminOpenIds,omitempty"`
	MaxBacklog   int      `json:"maxBacklog,omitempty"`
}

func (r RestConfig) IsEnabled() bool { return r.Enabled == nil || *r.Enabled }

type CommandsConfig struct {
	Enabled        bool     `json:"enabled,omitempty"`
	Auto           bool     `json:"auto,omitempty"`
	ArcadeDisabled []string `json:"arcadeDisabled,omitempty"`
}

type MarkdownConfig struct {
	Enabled *bool `json:"enabled,omitempty"`
	Images  *bool `json:"images,omitempty"`
}

func (m MarkdownConfig) IsEnabled() bool { return m.Enabled != nil && *m.Enabled }

type StickersConfig struct {
	Enabled    *bool `json:"enabled,omitempty"`
	MinCount   int   `json:"minCount,omitempty"`
	MaxCount   int   `json:"maxCount,omitempty"`
	MaxBytes   int   `json:"maxBytes,omitempty"`
	MaxAgeDays int   `json:"maxAgeDays,omitempty"`
}

func (s StickersConfig) IsEnabled() bool { return s.Enabled == nil || *s.Enabled }

type KaomojiConfig struct {
	Enabled *bool `json:"enabled,omitempty"`
}

func (k KaomojiConfig) IsEnabled() bool { return k.Enabled == nil || *k.Enabled }

type AigengtuConfig struct {
	Enabled     *bool  `json:"enabled,omitempty"`
	ArchiveRoot string `json:"archiveRoot,omitempty"`
}

func (a AigengtuConfig) IsEnabled() bool { return a.Enabled == nil || *a.Enabled }

type TTSConfig struct {
	Enabled      *bool  `json:"enabled,omitempty"`
	Mode         string `json:"mode,omitempty"` // clone | design | preset
	APIKeyEnv    string `json:"apiKeyEnv,omitempty"`
	BaseURL      string `json:"baseUrl,omitempty"`
	Model        string `json:"model,omitempty"`
	RefAudioPath string `json:"refAudioPath,omitempty"`
	StylePrompt  string `json:"stylePrompt,omitempty"`
	VoiceDesign  string `json:"voiceDesign,omitempty"`
	Voice        string `json:"voice,omitempty"`
	MaxChars     int    `json:"maxChars,omitempty"`
	TimeoutMs    int    `json:"timeoutMs,omitempty"`
	Singing      struct {
		Enabled      *bool  `json:"enabled,omitempty"`
		DefaultVoice string `json:"defaultVoice,omitempty"`
	} `json:"singing,omitempty"`
}

func (t TTSConfig) IsEnabled() bool { return t.Enabled != nil && *t.Enabled }

type DragonConfig struct {
	Enabled    *bool  `json:"enabled,omitempty"`
	BotID      string `json:"botId,omitempty"`
	PythonPath string `json:"pythonPath,omitempty"`
	ScriptPath string `json:"scriptPath,omitempty"`
	PackageSrc string `json:"packageSrc,omitempty"`
	DataDir    string `json:"dataDir,omitempty"`
	TimeoutMs  int    `json:"timeoutMs,omitempty"`
}

func (d DragonConfig) IsEnabled() bool { return d.Enabled != nil && *d.Enabled }

type BangumiConfig struct {
	Enabled           *bool    `json:"enabled,omitempty"`
	DB                string   `json:"db,omitempty"`
	Mirrors           []string `json:"mirrors,omitempty"`
	TimeoutMs         int      `json:"timeoutMs,omitempty"`
	ImageCacheDays    int      `json:"imageCacheDays,omitempty"`
	TagSimilarity     float64  `json:"tagSimilarity,omitempty"`
	CommandCooldownMs int      `json:"commandCooldownMs,omitempty"`
}

func (b BangumiConfig) IsEnabled() bool { return b.Enabled != nil && *b.Enabled }

type SearchConfig struct {
	BaseURL         string `json:"baseUrl,omitempty"` // SearXNG
	TimeoutMs       int    `json:"timeoutMs,omitempty"`
	MaxResults      int    `json:"maxResults,omitempty"`
	MaxFetchChars   int    `json:"maxFetchChars,omitempty"`
	AccountProvider string `json:"accountProvider,omitempty"` // legacy, ignored
	Engine          string `json:"engine,omitempty"`
}

type StyleConfig struct {
	Enabled    *bool `json:"enabled,omitempty"`
	Lint       *bool `json:"lint,omitempty"`
	Rewrite    *bool `json:"rewrite,omitempty"`
	MaxRewrite int   `json:"maxRewrite,omitempty"`
	SkipTools  *bool `json:"skipTools,omitempty"`
}

func (s StyleConfig) IsEnabled() bool   { return s.Enabled == nil || *s.Enabled }
func (s StyleConfig) IsLint() bool      { return s.Lint == nil || *s.Lint }
func (s StyleConfig) IsRewrite() bool   { return s.Rewrite != nil && *s.Rewrite }
func (s StyleConfig) IsSkipTools() bool { return s.SkipTools == nil || *s.SkipTools }

type PersonaConfig struct {
	Default  string `json:"default,omitempty"`
	MaxChars int    `json:"maxChars,omitempty"`
}

type PluginsConfig struct {
	Enabled         *bool  `json:"enabled,omitempty"`
	Dir             string `json:"dir,omitempty"`
	WatchIntervalMs int    `json:"watchIntervalMs,omitempty"`
	CallTimeoutMs   int    `json:"callTimeoutMs,omitempty"`
	StartTimeoutMs  int    `json:"startTimeoutMs,omitempty"`
	MaxRestarts     int    `json:"maxRestarts,omitempty"`
}

func (p PluginsConfig) IsEnabled() bool { return p.Enabled == nil || *p.Enabled }

type ToolsConfig struct {
	HotReloadMs int `json:"hotReloadMs,omitempty"`
}

type GatewayConfig struct {
	APIBase               string `json:"apiBase,omitempty"`
	TokenURL              string `json:"tokenURL,omitempty"`
	Intents               int64  `json:"intents,omitempty"`
	GuildDM               bool   `json:"guildDM,omitempty"`
	GuildAllMessages      bool   `json:"guildAllMessages,omitempty"`
	GuildLifecycle        bool   `json:"guildLifecycle,omitempty"`
	Interactions          bool   `json:"interactions,omitempty"`
	HeartbeatTimeoutMs    int    `json:"heartbeatTimeoutMs,omitempty"`
	ReconnectMaxMs        int    `json:"reconnectMaxMs,omitempty"`
	ReconnectMinMs        int    `json:"reconnectMinMs,omitempty"`
	MaxReconnectAttempts  int    `json:"maxReconnectAttempts,omitempty"`
	WebSocket             string `json:"websocket,omitempty"` // override for tests
	TokenRefreshMarginSec int    `json:"tokenRefreshMarginSec,omitempty"`
	TokenTimeoutMs        int    `json:"tokenTimeoutMs,omitempty"`
	SendTimeoutMs         int    `json:"sendTimeoutMs,omitempty"`
	UserAgent             string `json:"userAgent,omitempty"`
}

type AdminConfig struct {
	Enabled  *bool  `json:"enabled,omitempty"`
	Listen   string `json:"listen,omitempty"`
	Pprof    *bool  `json:"pprof,omitempty"`
	Token    string `json:"token,omitempty"`
	TokenEnv string `json:"tokenEnv,omitempty"`
}

func (a AdminConfig) IsEnabled() bool { return a.Enabled == nil || *a.Enabled }
func (a AdminConfig) IsPprof() bool   { return a.Pprof == nil || *a.Pprof }

type LoggingConfig struct {
	Level         string `json:"level,omitempty"`
	Dir           string `json:"dir,omitempty"`
	File          string `json:"file,omitempty"`
	MaxBytes      int64  `json:"maxBytes,omitempty"`
	MaxBackups    int    `json:"maxBackups,omitempty"`
	Console       *bool  `json:"console,omitempty"`
	ConsoleFormat string `json:"consoleFormat,omitempty"` // json | text
	LogContent    bool   `json:"logContent,omitempty"`
	MaxLineChars  int    `json:"maxLineChars,omitempty"`
	QueueSize     int    `json:"queueSize,omitempty"`
	Async         *bool  `json:"async,omitempty"`
}

func (l LoggingConfig) IsConsole() bool { return l.Console == nil || *l.Console }
func (l LoggingConfig) IsAsync() bool   { return l.Async == nil || *l.Async }

type OutboundConfig struct {
	TextChunkChars     int   `json:"textChunkChars,omitempty"`
	MarkdownChunkChars int   `json:"markdownChunkChars,omitempty"`
	MaxChunks          int   `json:"maxChunks,omitempty"`
	PendingContinue    *bool `json:"pendingContinue,omitempty"`
	ActiveFallback     *bool `json:"activeFallback,omitempty"`
	MinSendIntervalMs  int   `json:"minSendIntervalMs,omitempty"`
}

type MemoryConfig struct {
	Enabled               *bool  `json:"enabled,omitempty"`
	BudgetChars           int    `json:"budgetChars,omitempty"`
	ChatCardChars         int    `json:"chatCardChars,omitempty"`
	UserCardChars         int    `json:"userCardChars,omitempty"`
	AutoUpdate            *bool  `json:"autoUpdate,omitempty"`
	UpdateEveryTurns      int    `json:"updateEveryTurns,omitempty"`
	UpdateRecentMessages  int    `json:"updateRecentMessages,omitempty"`
	UpdateTimeoutMs       int    `json:"updateTimeoutMs,omitempty"`
	UpdateMaxTokens       int    `json:"updateMaxTokens,omitempty"`
	UpdateReasoningEffort string `json:"updateReasoningEffort,omitempty"`
	UpdateModel           string `json:"updateModel,omitempty"`
	MaxCards              int    `json:"maxCards,omitempty"`
	SearchLimit           int    `json:"searchLimit,omitempty"`
	NoteSensitive         bool   `json:"noteSensitive,omitempty"`
}

func (m MemoryConfig) IsEnabled() bool    { return m.Enabled == nil || *m.Enabled }
func (m MemoryConfig) IsAutoUpdate() bool { return m.AutoUpdate == nil || *m.AutoUpdate }

func (o OutboundConfig) IsPendingContinue() bool {
	return o.PendingContinue == nil || *o.PendingContinue
}
func (o OutboundConfig) IsActiveFallback() bool { return o.ActiveFallback == nil || *o.ActiveFallback }

// Loaded is the resolved configuration plus the environment view.
type Loaded struct {
	Config
	Env     *Env
	Path    string
	BaseDir string
}

func boolp(b bool) *bool { return &b }

// Defaults returns a usable zero-config configuration (agent mode, one bot
// from QQ_BOT_APP_ID/QQ_BOT_SECRET if present).
func Defaults() Config {
	c := Config{
		Mode:    "agent",
		DataDir: "./data",
		Agent: AgentConfig{
			Provider: "opencode-go", BaseURL: "https://opencode.ai/zen/go/v1", APIKeyEnv: "OPENCODE_API_KEY",
			Model: "deepseek-v4.1-flash", MaxTokens: 5000, TimeoutMs: 240000, RequestTimeoutMs: 120000,
			ReasoningEffort: "high", MaxSteps: 8, MaxSteerRestarts: 3, MaxToolResultChars: 6000,
			ContextWindow: 262144, Stream: boolp(true), UserAgent: "opencode/1.0",
			SessionHeader: "x-opencode-session", RetryMax: 3, QualityRetry: 1,
			InjectVision: boolp(true), MaxVisionImages: 4, MaxVisionBytes: 5 * 1024 * 1024,
		},
		History: HistoryConfig{InjectMaxChars: 180000, MaxMessages: 400, MirrorJSONL: boolp(true)},
		Images: ImagesConfig{MaxBytesPerChat: 100 * 1024 * 1024, MaxAgeDays: 30,
			CacheMaxBytes: 200 * 1024 * 1024, CacheMaxAgeDays: 7, MaxBytes: 20 * 1024 * 1024,
			DownloadTimeoutMs: 30000, PruneIntervalMinutes: 60},
		Echo: EchoConfig{Prefix: "【回显】", MaxChars: 1200},
		Ambient: AmbientConfig{Enabled: boolp(false), BatchMs: 2500, MinIntervalMs: 15000, MaxPerMinute: 4, MaxMessages: 20,
			DropOnLimit: boolp(false), Channels: boolp(true)},
		Rest:     RestConfig{Enabled: boolp(true), MaxBacklog: 50},
		Commands: CommandsConfig{Enabled: true, Auto: true, ArcadeDisabled: []string{}},
		Markdown: MarkdownConfig{Enabled: boolp(true), Images: boolp(true)},
		Stickers: StickersConfig{Enabled: boolp(true), MinCount: 2, MaxCount: 200, MaxBytes: 200 * 1024 * 1024, MaxAgeDays: 90},
		Kaomoji:  KaomojiConfig{Enabled: boolp(true)},
		Aigengtu: AigengtuConfig{Enabled: boolp(true)},
		TTS:      TTSConfig{Enabled: boolp(false), Mode: "clone", APIKeyEnv: "MIMO_API_KEY", BaseURL: "https://api.xiaomimimo.com/v1", MaxChars: 800, TimeoutMs: 120000},
		Dragon:   DragonConfig{Enabled: boolp(false), PythonPath: "python3", TimeoutMs: 20000},
		Bangumi:  BangumiConfig{Enabled: boolp(false), Mirrors: []string{"https://bgmapi.anibt.net"}, TimeoutMs: 35000, ImageCacheDays: 30, TagSimilarity: 0.6, CommandCooldownMs: 4000},
		Search:   SearchConfig{BaseURL: "http://127.0.0.1:8888", TimeoutMs: 15000, MaxResults: 5, MaxFetchChars: 12000},
		Style:    StyleConfig{Enabled: boolp(true), Lint: boolp(true), Rewrite: boolp(false), MaxRewrite: 180},
		Persona:  PersonaConfig{Default: "lilith-persona", MaxChars: 60000},
		Plugins:  PluginsConfig{Enabled: boolp(true), Dir: "./plugins", WatchIntervalMs: 2500, CallTimeoutMs: 30000, StartTimeoutMs: 15000, MaxRestarts: 3},
		Tools:    ToolsConfig{HotReloadMs: 1500},
		Gateway: GatewayConfig{APIBase: "https://api.sgroup.qq.com", TokenURL: "https://bots.qq.com/app/getAppAccessToken", HeartbeatTimeoutMs: 0,
			ReconnectMinMs: 1000, ReconnectMaxMs: 30000, TokenRefreshMarginSec: 60, TokenTimeoutMs: 20000, SendTimeoutMs: 30000},
		Admin: AdminConfig{Enabled: boolp(true), Listen: "127.0.0.1:15420", Pprof: boolp(true)},
		Logging: LoggingConfig{Level: "info", File: "lilith-bot.log", MaxBytes: 32 * 1024 * 1024, MaxBackups: 5, Console: boolp(true),
			ConsoleFormat: "json", MaxLineChars: 4000, QueueSize: 8192, Async: boolp(true)},
		Outbound: OutboundConfig{TextChunkChars: 2000, MarkdownChunkChars: 3000, MaxChunks: 5, PendingContinue: boolp(true), ActiveFallback: boolp(true), MinSendIntervalMs: 0},
		Memory: MemoryConfig{Enabled: boolp(true), BudgetChars: 2500, ChatCardChars: 1200, UserCardChars: 600,
			AutoUpdate: boolp(true), UpdateEveryTurns: 2, UpdateRecentMessages: 24, UpdateTimeoutMs: 60000,
			UpdateMaxTokens: 4000, UpdateReasoningEffort: "low", MaxCards: 500, SearchLimit: 8},
		SkillsDir: "./skills",
	}
	return c
}

// Load reads JSON, applies defaults then resolves paths and env.
func Load(path string) (*Loaded, error) {
	cfg := Defaults()
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read config: %w", err)
		}
		// First pass records explicit values that the defaults block would
		// otherwise clobber; JSON unmarshal into a copy is sufficient because
		// defaults are already present in the same struct.
		if err := json.Unmarshal(data, &cfg); err != nil {
			return nil, fmt.Errorf("parse config %s: %w", path, err)
		}
	}
	abs, _ := filepath.Abs(path)
	baseDir := "."
	if path != "" {
		baseDir = filepath.Dir(abs)
	}
	l := &Loaded{Config: cfg, Path: abs, BaseDir: baseDir}

	// Env file: explicit config.envFile, else $HOME/.dsh/.env if it exists.
	envFile := cfg.EnvFile
	if envFile == "" {
		if home, err := os.UserHomeDir(); err == nil {
			cand := filepath.Join(home, ".dsh", ".env")
			if _, err := os.Stat(cand); err == nil {
				envFile = cand
			}
		}
	}
	if envFile != "" {
		if strings.HasPrefix(envFile, "~/") {
			if home, err := os.UserHomeDir(); err == nil {
				envFile = filepath.Join(home, envFile[2:])
			}
		}
		envFile = resolvePath(envFile, baseDir)
		env, err := ParseEnvFile(envFile)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("parse env file: %w", err)
		}
		l.Env = &Env{File: env}
	} else {
		l.Env = &Env{File: map[string]string{}}
	}
	l.EnvFile = envFile
	if err := l.resolve(); err != nil {
		return nil, err
	}
	return l, nil
}

func resolvePath(p, baseDir string) string {
	if p == "" {
		return ""
	}
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(home, p[2:])
		}
	}
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Clean(filepath.Join(baseDir, p))
}

func (l *Loaded) resolve() error {
	cfg := &l.Config
	cfg.DataDir = resolvePath(cfg.DataDir, l.BaseDir)
	if cfg.Logging.Dir == "" {
		cfg.Logging.Dir = filepath.Join(cfg.DataDir, "logs")
	} else {
		cfg.Logging.Dir = resolvePath(cfg.Logging.Dir, l.BaseDir)
	}
	cfg.SkillsDir = resolvePath(cfg.SkillsDir, l.BaseDir)
	if cfg.Plugins.Dir == "" {
		cfg.Plugins.Dir = filepath.Join(cfg.DataDir, "plugins")
	} else {
		cfg.Plugins.Dir = resolvePath(cfg.Plugins.Dir, l.BaseDir)
	}
	// Paths inside the optional extentions.
	if cfg.TTS.RefAudioPath != "" {
		cfg.TTS.RefAudioPath = resolvePath(cfg.TTS.RefAudioPath, l.BaseDir)
	}
	if cfg.Dragon.ScriptPath != "" {
		cfg.Dragon.ScriptPath = resolvePath(cfg.Dragon.ScriptPath, l.BaseDir)
	}
	if cfg.Dragon.PackageSrc != "" {
		cfg.Dragon.PackageSrc = resolvePath(cfg.Dragon.PackageSrc, l.BaseDir)
	}
	if cfg.Bangumi.DB != "" {
		cfg.Bangumi.DB = resolvePath(cfg.Bangumi.DB, l.BaseDir)
	}
	if cfg.Aigengtu.ArchiveRoot != "" {
		cfg.Aigengtu.ArchiveRoot = resolvePath(cfg.Aigengtu.ArchiveRoot, l.BaseDir)
	}
	if cfg.Images.MaxBytesPerChat <= 0 {
		cfg.Images.MaxBytesPerChat = 100 * 1024 * 1024
	}
	if cfg.Images.MaxBytes <= 0 {
		cfg.Images.MaxBytes = 20 * 1024 * 1024
	}
	if cfg.Outbound.MaxChunks <= 0 {
		cfg.Outbound.MaxChunks = 5
	}
	if cfg.Outbound.TextChunkChars <= 0 {
		cfg.Outbound.TextChunkChars = 2000
	}
	if cfg.Outbound.MarkdownChunkChars <= 0 {
		cfg.Outbound.MarkdownChunkChars = 3000
	}
	if cfg.Agent.MaxTokens <= 0 {
		cfg.Agent.MaxTokens = 5000
	}
	if cfg.Agent.MaxSteps <= 0 {
		cfg.Agent.MaxSteps = 8
	}
	if cfg.Memory.BudgetChars <= 0 {
		cfg.Memory.BudgetChars = 2500
	}
	if cfg.Memory.ChatCardChars <= 0 {
		cfg.Memory.ChatCardChars = 1200
	}
	if cfg.Memory.UserCardChars <= 0 {
		cfg.Memory.UserCardChars = 600
	}
	if cfg.Memory.UpdateEveryTurns <= 0 {
		cfg.Memory.UpdateEveryTurns = 2
	}
	if cfg.Memory.UpdateRecentMessages <= 0 {
		cfg.Memory.UpdateRecentMessages = 24
	}
	if cfg.Memory.UpdateTimeoutMs <= 0 {
		cfg.Memory.UpdateTimeoutMs = 60000
	}
	if cfg.Memory.MaxCards <= 0 {
		cfg.Memory.MaxCards = 500
	}
	if cfg.Memory.SearchLimit <= 0 {
		cfg.Memory.SearchLimit = 8
	}
	if cfg.Agent.RequestTimeoutMs <= 0 {
		cfg.Agent.RequestTimeoutMs = 120000
	}
	if cfg.Agent.TimeoutMs <= 0 {
		cfg.Agent.TimeoutMs = 240000
	}
	if cfg.History.InjectMaxChars <= 0 {
		cfg.History.InjectMaxChars = 180000
	}
	if cfg.History.MaxMessages <= 0 {
		cfg.History.MaxMessages = 400
	}
	if cfg.Bots == nil {
		if appID := l.Env.Get("QQ_BOT_APP_ID"); appID != "" {
			cfg.Bots = []BotConfig{{ID: "default", Name: "default", AppID: appID, SecretEnv: "QQ_BOT_SECRET", Enabled: boolp(true)}}
		}
	}
	seen := map[string]bool{}
	for i := range cfg.Bots {
		b := &cfg.Bots[i]
		if b.ID == "" {
			b.ID = fmt.Sprintf("bot%d", i+1)
		}
		if seen[b.ID] {
			return fmt.Errorf("duplicate bot id %q", b.ID)
		}
		seen[b.ID] = true
		if b.Name == "" {
			b.Name = b.ID
		}
		if b.SecretEnv == "" && b.Secret == "" {
			b.SecretEnv = defaultSecretEnv(b.ID)
		}
		if b.Persona == "" {
			b.Persona = cfg.Persona.Default
		}
		if b.Model == "" {
			b.Model = cfg.Agent.Model
		}
	}
	return l.Validate()
}

func defaultSecretEnv(id string) string {
	up := strings.ToUpper(strings.NewReplacer("-", "_", ".", "_", " ", "_").Replace(id))
	return "QQ_" + up + "_SECRET"
}

// BotSecret resolves a bot's secret without logging it.
func (l *Loaded) BotSecret(b BotConfig) string {
	if b.SecretEnv != "" {
		if v := l.Env.Get(b.SecretEnv); v != "" {
			return v
		}
	}
	if b.Secret != "" {
		return b.Secret
	}
	if len(l.Bots) == 1 {
		if v := l.Env.Get("QQ_BOT_SECRET"); v != "" {
			return v
		}
	}
	return ""
}

func (l *Loaded) AgentAPIKey(b BotConfig) string {
	if l.Agent.APIKey != "" {
		return l.Agent.APIKey
	}
	if l.Agent.APIKeyEnv != "" {
		return l.Env.Get(l.Agent.APIKeyEnv)
	}
	return ""
}

// BotOpenID resolves the bot's group/C2C self openid env variable.
func (l *Loaded) BotOpenID(b BotConfig) string {
	name := b.OpenIDEnv
	if name == "" {
		name = "BOT_OPENID"
	}
	if l.Env == nil {
		return ""
	}
	return l.Env.Get(name)
}

// BotTTS returns the bot's effective TTS configuration: the global tts block
// with the bot's optional tts override applied. Missing override fields keep
// the global value.
func (l *Loaded) BotTTS(b BotConfig) TTSConfig {
	t := l.TTS
	// Deep-copy pointer fields before json.Unmarshal: unmarshalling into an
	// existing non-nil pointer writes through it, which would mutate the
	// shared global tts config for the next bot.
	if l.TTS.Enabled != nil {
		v := *l.TTS.Enabled
		t.Enabled = &v
	}
	if l.TTS.Singing.Enabled != nil {
		v := *l.TTS.Singing.Enabled
		t.Singing.Enabled = &v
	}
	if len(b.TTS) > 0 && string(b.TTS) != "null" {
		_ = json.Unmarshal(b.TTS, &t)
	}
	return t
}

// BotIntents computes the gateway intents for a bot, honouring overrides.
func (l *Loaded) BotIntents(b BotConfig) int64 {
	if b.Intents != nil {
		return *b.Intents
	}
	base := int64(1)<<25 | int64(1)<<30 // group + C2C, public guild @ messages
	if l.Gateway.Intents != 0 {
		base = l.Gateway.Intents
	}
	if l.Gateway.GuildDM {
		base |= int64(1) << 12
	}
	if l.Gateway.GuildAllMessages {
		base |= int64(1) << 9
	}
	if l.Gateway.GuildLifecycle {
		base |= int64(1) << 0
	}
	if l.Gateway.Interactions {
		base |= int64(1) << 26
	}
	return base
}

func (l *Loaded) Validate() error {
	if l.Mode != "agent" && l.Mode != "echo" && l.Mode != "observe" {
		return fmt.Errorf("mode must be agent, echo or observe (got %q)", l.Mode)
	}
	if l.Agent.BaseURL == "" {
		return errors.New("agent.baseURL is required")
	}
	if l.Agent.Model == "" {
		return errors.New("agent.model is required")
	}
	if len(l.Bots) == 0 && l.Mode == "agent" {
		return errors.New("no bots configured and QQ_BOT_APP_ID is unset")
	}
	for _, b := range l.Bots {
		if len(b.TTS) > 0 {
			// Reject malformed per-bot tts overrides instead of silently falling
			// back to global values for mistyped fields.
			var probe TTSConfig
			if err := json.Unmarshal(b.TTS, &probe); err != nil {
				return fmt.Errorf("bot %s: invalid tts override: %w", b.ID, err)
			}
		}
		if !b.IsEnabled() {
			continue
		}
		if b.AppID == "" {
			return fmt.Errorf("bot %s: appId is required", b.ID)
		}
		if l.Mode == "agent" && l.BotSecret(b) == "" {
			return fmt.Errorf("bot %s: secret env %s is empty", b.ID, b.SecretEnv)
		}
	}
	if l.Mode == "agent" && l.Agent.APIKey == "" && l.Env.Get(l.Agent.APIKeyEnv) == "" {
		return fmt.Errorf("agent api key env %s is empty", l.Agent.APIKeyEnv)
	}
	turn := time.Duration(l.Agent.TimeoutMs) * time.Millisecond
	req := time.Duration(l.Agent.RequestTimeoutMs) * time.Millisecond
	if req > turn {
		// per-request timeout may exceed the turn budget; clamp to keep
		// cancellation semantics predictable.
		l.Agent.RequestTimeoutMs = l.Agent.TimeoutMs
	}
	if l.Dragon.IsEnabled() {
		// Dragon generation is a per-bot capability: an empty or unknown botId
		// must not silently expose the tool/generator to every bot.
		if strings.TrimSpace(l.Dragon.BotID) == "" {
			return errors.New("dragon.botId is required when dragon.enabled is true")
		}
		matched := false
		for _, b := range l.Bots {
			if b.ID == l.Dragon.BotID {
				matched = true
				break
			}
		}
		if !matched {
			return fmt.Errorf("dragon.botId %q does not match any configured bot", l.Dragon.BotID)
		}
	}
	return nil
}
