package memory

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"lilith-bot/internal/model"
)

func TestBuildUpdateJobEmptyAndMinimums(t *testing.T) {
	const conv = "test-bot|group|test-group"
	job, reason, ok := BuildUpdateJob(conv, nil)
	if ok || reason != SkipNotEnoughRecentMessages {
		t.Fatalf("empty history: ok=%v reason=%q", ok, reason)
	}
	if job.ConvKey != conv || job.Transcript != "" || len(job.AllowedUsers) != 0 || len(job.SourceMsgIDs) != 0 {
		t.Fatalf("empty history returned a partial job: %+v", job)
	}

	// One user message plus an assistant reply, but under 40 transcript runes.
	short := []model.HistoryRecord{
		{Role: "user", SenderID: "u1", Content: "hi", MsgKey: "m-1"},
		{Role: "assistant", Sender: "bot", Content: "ok", MsgKey: "m-2"},
	}
	if _, reason, ok := BuildUpdateJob(conv, short); ok || reason != SkipNotEnoughRecentMessages {
		t.Fatalf("short history: ok=%v reason=%q", ok, reason)
	}

	// Long history with no identifiable user (assistant/system/tool only, and a
	// user record without SenderID) is still skipped.
	noUser := []model.HistoryRecord{
		{Role: "assistant", Sender: "bot", Content: strings.Repeat("助手消息内容", 10), MsgKey: "m-1"},
		{Role: "system", SenderID: "system", Sender: "sys", Content: strings.Repeat("系统记录内容", 10), MsgKey: "m-2"},
		{Role: "tool", SenderID: "tool", Sender: "tool", Content: strings.Repeat("工具记录内容", 10), MsgKey: "m-3"},
		{Role: "user", Sender: "匿名", Content: strings.Repeat("没有发言ID的用户消息", 10), MsgKey: "m-4"},
	}
	if _, reason, ok := BuildUpdateJob(conv, noUser); ok || reason != SkipNotEnoughRecentMessages {
		t.Fatalf("history without an identifiable user: ok=%v reason=%q", ok, reason)
	}
}

func TestBuildUpdateJobNormalizesRecords(t *testing.T) {
	const conv = "test-bot|group|test-group"
	long := strings.Repeat("这是一条足够长的测试消息。", 4)
	recent := []model.HistoryRecord{
		{Role: "system", SenderID: "system", Sender: "sys", Content: strings.Repeat("系统提示", 20), MsgKey: "m-sys"},
		{Role: "user", SenderID: "test-user-a", Sender: "测试甲", Content: "第一行\n第二行", MsgKey: "m-1"},
		{Role: "assistant", Sender: "bot", Content: "收到\n好的", MsgKey: "m-2"},
		{Role: "tool", SenderID: "tool", Sender: "tool", Content: strings.Repeat("工具输出", 20), MsgKey: "m-tool"},
		{Role: "user", SenderID: "test-user-a", Sender: "测试甲", Content: long, MsgKey: "m-3"},
	}
	job, reason, ok := BuildUpdateJob(conv, recent)
	if !ok || reason != "" {
		t.Fatalf("normal history: ok=%v reason=%q", ok, reason)
	}
	if job.ConvKey != conv {
		t.Fatalf("conv key = %q, want %q", job.ConvKey, conv)
	}
	wantTranscript := "user\ttest-user-a\t测试甲\t第一行 第二行\n" +
		"assistant\t\tbot\t收到 好的\n" +
		"user\ttest-user-a\t测试甲\t" + long + "\n"
	if job.Transcript != wantTranscript {
		t.Fatalf("transcript:\n%q\nwant:\n%q", job.Transcript, wantTranscript)
	}
	if utf8.RuneCountInString(job.Transcript) < minUpdateTranscriptRunes {
		t.Fatalf("test transcript unexpectedly below minimum: %d", utf8.RuneCountInString(job.Transcript))
	}
	if strings.Contains(job.Transcript, "系统提示") || strings.Contains(job.Transcript, "工具输出") {
		t.Fatalf("non user/assistant records leaked into transcript: %q", job.Transcript)
	}
	if len(job.AllowedUsers) != 1 || job.AllowedUsers[0].ID != "test-user-a" || job.AllowedUsers[0].Name != "测试甲" {
		t.Fatalf("allowed users = %+v", job.AllowedUsers)
	}
	wantSrc := []string{"m-1", "m-2", "m-3"}
	if len(job.SourceMsgIDs) != len(wantSrc) {
		t.Fatalf("source ids = %v, want %v", job.SourceMsgIDs, wantSrc)
	}
	for i := range wantSrc {
		if job.SourceMsgIDs[i] != wantSrc[i] {
			t.Fatalf("source ids = %v, want %v", job.SourceMsgIDs, wantSrc)
		}
	}
}

func TestBuildUpdateJobCapsUsersToMostRecent12(t *testing.T) {
	const conv = "test-bot|group|test-group"
	content := strings.Repeat("这是一条足够长的测试消息。", 4)
	var recent []model.HistoryRecord
	for i := 1; i <= 15; i++ {
		id := fmt.Sprintf("test-user-%02d", i)
		recent = append(recent, model.HistoryRecord{
			Role: "user", SenderID: id, Sender: "成员" + id, Content: content, MsgKey: fmt.Sprintf("m-%02d", i),
		})
	}
	// A repeat of an early speaker is not a new user and must not displace the
	// most recent 12 speakers.
	recent = append(recent, model.HistoryRecord{
		Role: "user", SenderID: "test-user-01", Sender: "成员test-user-01", Content: content, MsgKey: "m-16",
	})
	job, reason, ok := BuildUpdateJob(conv, recent)
	if !ok || reason != "" {
		t.Fatalf("history with many users: ok=%v reason=%q", ok, reason)
	}
	if len(job.AllowedUsers) != maxUpdateAllowedUsers {
		t.Fatalf("allowed users = %d, want %d", len(job.AllowedUsers), maxUpdateAllowedUsers)
	}
	for i, ref := range job.AllowedUsers {
		wantID := fmt.Sprintf("test-user-%02d", i+4)
		if ref.ID != wantID || ref.Name != "成员"+wantID {
			t.Fatalf("allowed users[%d] = %+v, want id %s", i, ref, wantID)
		}
	}
	if len(job.SourceMsgIDs) != 16 {
		t.Fatalf("source ids = %d, want 16", len(job.SourceMsgIDs))
	}
	if got := strings.Count(job.Transcript, "\n"); got != 16 {
		t.Fatalf("transcript lines = %d, want 16", got)
	}
}
