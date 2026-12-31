package memory

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"lilith-bot/internal/config"
	"lilith-bot/internal/llm"
)

func refreshQuietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func openSvcForRefresh(t *testing.T, cfg config.MemoryConfig) *Service {
	t.Helper()
	svc, err := Open(filepath.Join(t.TempDir(), "memory.db"), "test-bot", cfg, refreshQuietLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	return svc
}

func countingLLMClient(t *testing.T, content string, calls *atomic.Int32, systemPrompts chan<- string) *llm.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		raw, _ := io.ReadAll(r.Body)
		var req struct {
			Stream   bool `json:"stream"`
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.Unmarshal(raw, &req)
		if req.Stream {
			t.Error("memory updater request must be non-streaming")
		}
		if systemPrompts != nil {
			for _, m := range req.Messages {
				if m.Role == "system" {
					systemPrompts <- m.Content
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
			"finish_reason": "stop",
			"message":       map[string]any{"role": "assistant", "content": content},
		}}})
	}))
	t.Cleanup(srv.Close)
	ac := config.Defaults().Agent
	ac.BaseURL = srv.URL
	ac.Model = "test-model"
	ac.MaxTokens = 512
	off := false
	ac.Stream = &off
	ac.RetryMax = 0
	return llm.New(ac, "test-key", "test-model", refreshQuietLogger())
}

func nextSystemPrompt(t *testing.T, prompts <-chan string) string {
	t.Helper()
	select {
	case p := <-prompts:
		return p
	case <-time.After(2 * time.Second):
		t.Fatal("LLM request had no system message")
		return ""
	}
}

func TestRefreshIgnoresAutoUpdateWhileProcessHonoursIt(t *testing.T) {
	ctx := context.Background()
	const conv = "test-bot|group|test-group"
	autoUpdate := false
	enabled := true
	cfg := config.Defaults().Memory
	cfg.AutoUpdate = &autoUpdate
	cfg.Enabled = &enabled
	svc := openSvcForRefresh(t, cfg)
	const output = `{"operations":[{"scope":"chat","content":"本群周五晚上开黑。"},{"scope":"user","user_id":"test-user-a","content":"喜欢周五开黑。"}]}`
	job := UpdateJob{
		ConvKey:      conv,
		Transcript:   "user\ttest-user-a\t测试甲\t以后周五一起开黑\nassistant\t\t\t好的，这是一条足够长的测试回复，用来满足最小长度要求。\n",
		AllowedUsers: []UserRef{{ID: "test-user-a", Name: "测试甲"}},
		SourceMsgIDs: []string{"m-1"},
	}
	var calls atomic.Int32
	u := NewUpdater(svc, countingLLMClient(t, output, &calls, nil), refreshQuietLogger())

	// Existing Process semantics: autoUpdate=false makes it a synchronous no-op.
	if err := u.Process(ctx, job); err != nil {
		t.Fatalf("Process with autoUpdate=false: %v", err)
	}
	if calls.Load() != 0 {
		t.Fatalf("Process called the model with autoUpdate=false: %d calls", calls.Load())
	}
	cards, err := svc.List(ctx, conv, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 0 {
		t.Fatalf("Process wrote cards with autoUpdate=false: %+v", cards)
	}

	// Refresh deliberately ignores autoUpdate and calls the model.
	if err := u.Refresh(ctx, job); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("Refresh model calls = %d, want 1", calls.Load())
	}
	cards, err = svc.List(ctx, conv, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 2 {
		t.Fatalf("Refresh cards = %d, want 2: %+v", len(cards), cards)
	}
	chat, err := svc.GetByScope(ctx, conv, "chat", "")
	if err != nil || chat.Content != "本群周五晚上开黑。" {
		t.Fatalf("chat card after Refresh: %+v %v", chat, err)
	}
	user, err := svc.GetByScope(ctx, conv, "user", "test-user-a")
	if err != nil || user.Content != "喜欢周五开黑。" {
		t.Fatalf("user card after Refresh: %+v %v", user, err)
	}
}

func TestRefreshRequiresMemoryEnabled(t *testing.T) {
	ctx := context.Background()
	const conv = "test-bot|group|test-group"
	autoUpdate := true
	enabled := false
	cfg := config.Defaults().Memory
	cfg.AutoUpdate = &autoUpdate
	cfg.Enabled = &enabled
	svc := openSvcForRefresh(t, cfg)
	var calls atomic.Int32
	u := NewUpdater(svc, countingLLMClient(t, `{"operations":[]}`, &calls, nil), refreshQuietLogger())
	job := UpdateJob{
		ConvKey:      conv,
		Transcript:   strings.Repeat("user\ttest-user-a\t测试甲\t消息\n", 3),
		AllowedUsers: []UserRef{{ID: "test-user-a", Name: "测试甲"}},
		SourceMsgIDs: []string{"m-1"},
	}
	err := u.Refresh(ctx, job)
	if err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("Refresh with memory disabled = %v, want a disabled error", err)
	}
	if calls.Load() != 0 {
		t.Fatalf("disabled Refresh called the model: %d calls", calls.Load())
	}
	// Process keeps returning nil without calling the model.
	if err := u.Process(ctx, job); err != nil {
		t.Fatalf("Process with memory disabled: %v", err)
	}
	if calls.Load() != 0 {
		t.Fatalf("disabled Process called the model: %d calls", calls.Load())
	}
	cards, err := svc.List(ctx, conv, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 0 {
		t.Fatalf("disabled memory wrote cards: %+v", cards)
	}
}

func TestProcessAndRefreshUseDistinctSystemPrompts(t *testing.T) {
	ctx := context.Background()
	const conv = "test-bot|group|test-group"
	cfg := config.Defaults().Memory
	svc := openSvcForRefresh(t, cfg)
	var calls atomic.Int32
	prompts := make(chan string, 4)
	u := NewUpdater(svc, countingLLMClient(t, `{"operations":[]}`, &calls, prompts), refreshQuietLogger())
	job := UpdateJob{
		ConvKey:      conv,
		Transcript:   strings.Repeat("user\ttest-user-a\t测试甲\t消息\n", 3),
		AllowedUsers: []UserRef{{ID: "test-user-a", Name: "测试甲"}},
		SourceMsgIDs: []string{"m-1"},
	}

	// Automatic processing keeps the extraction prompt.
	if err := u.Process(ctx, job); err != nil {
		t.Fatalf("Process: %v", err)
	}
	processPrompt := nextSystemPrompt(t, prompts)
	if want := strings.TrimSpace(extractPrompt); processPrompt != want {
		t.Fatalf("Process system prompt does not match extractPrompt")
	}
	if strings.Contains(processPrompt, "定期整合") {
		t.Fatal("Process used the consolidation prompt")
	}

	// Refresh uses the dedicated consolidation prompt.
	if err := u.Refresh(ctx, job); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	refreshSystem := nextSystemPrompt(t, prompts)
	if want := strings.TrimSpace(refreshPrompt); refreshSystem != want {
		t.Fatalf("Refresh system prompt does not match refreshPrompt")
	}
	if refreshSystem == processPrompt {
		t.Fatal("Refresh and Process used the same system prompt")
	}
	if strings.TrimSpace(extractPrompt) == strings.TrimSpace(refreshPrompt) {
		t.Fatal("extract and refresh prompts must be distinct")
	}
	for _, core := range []string{
		"定期整合", "合并重复", "纠正与移除", "保留有效信息", "按现有预算压缩",
		"只依据近期对话窗口与当前卡片", "不编造事实", "整张卡片的新正文", "完整卡片正文", "隐私",
	} {
		if !strings.Contains(refreshSystem, core) {
			t.Errorf("refresh prompt is missing core instruction %q", core)
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("model calls = %d, want 2 (one Process, one Refresh)", calls.Load())
	}
}

func TestRefreshWaitsForUpdateLockAndHonoursContext(t *testing.T) {
	ctx := context.Background()
	const conv = "test-bot|group|test-group"
	autoUpdate := false
	enabled := true
	cfg := config.Defaults().Memory
	cfg.AutoUpdate = &autoUpdate
	cfg.Enabled = &enabled
	svc := openSvcForRefresh(t, cfg)
	var calls atomic.Int32
	u := NewUpdater(svc, countingLLMClient(t, `{"operations":[]}`, &calls, nil), refreshQuietLogger())
	job := UpdateJob{
		ConvKey:      conv,
		Transcript:   strings.Repeat("user\ttest-user-a\t测试甲\t消息\n", 3),
		AllowedUsers: []UserRef{{ID: "test-user-a", Name: "测试甲"}},
		SourceMsgIDs: []string{"m-1"},
	}

	// A second Updater on the same memory.db path (as the bot and CLI would
	// have) holds the shared update lock.
	holder := NewUpdater(svc, nil, refreshQuietLogger())
	unlock, err := holder.lockUpdate(ctx)
	if err != nil {
		t.Fatalf("hold update lock: %v", err)
	}
	waitCtx, cancel := context.WithTimeout(ctx, 120*time.Millisecond)
	defer cancel()
	err = u.Refresh(waitCtx, job)
	if err == nil {
		unlock()
		t.Fatal("Refresh acquired the update lock while another holder had it")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		unlock()
		t.Fatalf("Refresh error while lock held = %v, want context deadline exceeded", err)
	}
	if calls.Load() != 0 {
		unlock()
		t.Fatalf("blocked Refresh called the model: %d calls", calls.Load())
	}
	unlock()

	if err := u.Refresh(ctx, job); err != nil {
		t.Fatalf("Refresh after the lock was released: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("model calls after unlock = %d, want 1", calls.Load())
	}
}
