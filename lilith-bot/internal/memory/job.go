package memory

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"lilith-bot/internal/model"
)

// SkipNotEnoughRecentMessages is the skip reason returned by BuildUpdateJob
// when the recent history has no user message or is shorter than the minimum
// transcript length.
const SkipNotEnoughRecentMessages = "not_enough_recent_messages"

const (
	minUpdateTranscriptRunes = 40
	maxUpdateAllowedUsers    = 12
)

// BuildUpdateJob turns recent history into a memory extraction job using the
// same rules as the automatic updater in internal/agent: only user and
// assistant records are included, each on one tab-separated transcript line
// (newlines in content become spaces), the distinct user speakers (by
// SenderID, in order of first appearance) are capped at the 12 most recent,
// and a job is only produced when there is at least one user message and at
// least 40 transcript runes. When the minimums are not met it returns ok=false
// with reason SkipNotEnoughRecentMessages and an empty transcript.
func BuildUpdateJob(convKey string, recent []model.HistoryRecord) (job UpdateJob, reason string, ok bool) {
	var b strings.Builder
	refs := map[string]bool{}
	var users []UserRef
	var srcIDs []string
	userMsgs := 0
	for _, rec := range recent {
		if rec.Role != "user" && rec.Role != "assistant" {
			continue
		}
		name := rec.Sender
		if name == "" {
			name = rec.SenderID
		}
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\n", rec.Role, rec.SenderID, name, strings.ReplaceAll(rec.Content, "\n", " "))
		srcIDs = append(srcIDs, rec.MsgKey)
		if rec.Role == "user" && rec.SenderID != "" && !refs[rec.SenderID] {
			refs[rec.SenderID] = true
			users = append(users, UserRef{ID: rec.SenderID, Name: name})
			userMsgs++
		}
	}
	if userMsgs == 0 || utf8.RuneCountInString(b.String()) < minUpdateTranscriptRunes {
		return UpdateJob{ConvKey: convKey}, SkipNotEnoughRecentMessages, false
	}
	// Keep the 12 most recently seen speakers.
	if len(users) > maxUpdateAllowedUsers {
		users = users[len(users)-maxUpdateAllowedUsers:]
	}
	return UpdateJob{ConvKey: convKey, Transcript: b.String(), AllowedUsers: users, SourceMsgIDs: srcIDs}, "", true
}
