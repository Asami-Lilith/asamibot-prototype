package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"lilith-bot/internal/model"
)

func openTest(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "state.db"), "bot", OpenOptions{MirrorJSONL: false})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st, dir
}

func TestAcceptEventDedupAndRestart(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "state.db")
	st, err := Open(path, "bot", OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	accepted, seq, err := st.AcceptEvent(ctx, "bot|msg:1:", "bot|group|g", []byte(`{"content":"hi"}`), time.Hour)
	if err != nil || !accepted || seq == 0 {
		t.Fatalf("accept1: %v %v %v", accepted, seq, err)
	}
	accepted, seq2, err := st.AcceptEvent(ctx, "bot|msg:1:", "bot|group|g", []byte(`{"content":"hi"}`), time.Hour)
	if err != nil || accepted || seq2 != 0 {
		t.Fatalf("duplicate accepted: %v %v %v", accepted, seq2, err)
	}
	// Different msg_idx is a different event (parallel/quote chunks).
	ok, _, _ := st.AcceptEvent(ctx, "bot|msg:1:2", "bot|group|g", []byte(`{}`), time.Hour)
	if !ok {
		t.Fatal("msg_idx variant was deduped")
	}
	rows, err := st.PendingInbox(ctx, 10)
	if err != nil || len(rows) != 2 {
		t.Fatalf("pending: %d %v", len(rows), err)
	}
	_ = st.Close()
	st2, err := Open(path, "bot", OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	// Dedup survives restart and the pending inbox is still recoverable.
	ok, _, err = st2.AcceptEvent(ctx, "bot|msg:1:", "bot|group|g", []byte(`{}`), time.Hour)
	if err != nil || ok {
		t.Fatalf("dedup lost after restart: %v %v", ok, err)
	}
	rows, _ = st2.PendingInbox(ctx, 10)
	if len(rows) != 2 {
		t.Fatalf("inbox not durable: %d", len(rows))
	}
	if err := st2.AckInbox(ctx, rows[0].Seq, rows[1].Seq); err != nil {
		t.Fatal(err)
	}
	if n, _ := st2.InboxCount(ctx); n != 0 {
		t.Fatalf("ack left %d rows", n)
	}
}

func TestHistoryIdempotentSearchAndTerminal(t *testing.T) {
	st, _ := openTest(t)
	ctx := context.Background()
	conv := "bot|group|g1"
	m := Message{ConvKey: conv, MsgKey: "bot|msg:1:", Role: "user", SenderID: "u1", Sender: "Alice", Content: "hello 蓝莓", At: time.Now()}
	id, inserted, err := st.AppendHistory(ctx, m)
	if err != nil || !inserted || id == 0 {
		t.Fatalf("append: %d %v %v", id, inserted, err)
	}
	if _, inserted, _ := st.AppendHistory(ctx, m); inserted {
		t.Fatal("duplicate history inserted")
	}
	_, _, _ = st.AppendHistory(ctx, Message{ConvKey: conv, MsgKey: "bot|msg:2:", Role: "user", SenderID: "u2", Sender: "Bob", Content: "blueberry pie", At: time.Now()})
	hits, err := st.SearchHistory(ctx, conv, []string{"蓝莓", "hello"}, 5, 1)
	if err != nil || len(hits) != 1 || hits[0].Record.MsgKey != "bot|msg:1:" {
		t.Fatalf("search: %+v %v", hits, err)
	}
	_, _, _ = st.AppendHistory(ctx, Message{ConvKey: conv, MsgKey: "out:1", Role: "assistant", Sender: "bot", Content: "reply", Outbound: true, Terminal: true, TriggerKey: "bot|msg:2:", At: time.Now()})
	if ok, err := st.HasTerminalAnswer(ctx, "bot|msg:2:"); err != nil || !ok {
		t.Fatalf("terminal missing: %v %v", ok, err)
	}
	if ok, _ := st.HasTerminalAnswer(ctx, "bot|msg:1:"); ok {
		t.Fatal("unexpected terminal")
	}
	chats, _ := st.ListChats(ctx)
	if len(chats) != 1 || chats[0].Messages != 3 {
		t.Fatalf("chats: %+v", chats)
	}
}

func TestPassiveAndOutbox(t *testing.T) {
	st, _ := openTest(t)
	ctx := context.Background()
	exp := time.Now().Add(time.Hour)
	if err := st.PassiveSeen(ctx, "m1", "bot|c2c|u", exp, 4); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 4; i++ {
		seq, ok, err := st.PassiveNext(ctx, "m1")
		if err != nil || !ok || seq != i {
			t.Fatalf("seq %d: %d %v %v", i, seq, ok, err)
		}
	}
	if _, ok, _ := st.PassiveNext(ctx, "m1"); ok {
		t.Fatal("exceeded C2C passive quota")
	}
	if seq, ok, _ := st.PassiveNext(ctx, "unknown"); ok || seq != 0 {
		t.Fatal("unknown msg_id got seq")
	}
	// expiry
	_ = st.PassiveSeen(ctx, "old", "c", time.Now().Add(-time.Second), 4)
	if _, ok, _ := st.PassiveNext(ctx, "old"); ok {
		t.Fatal("expired passive id got seq")
	}

	claimed, _, err := st.OutboxClaim(ctx, OutboxRow{TurnKey: "t", ContentHash: "h", MsgID: "m1", MsgSeq: 1, Target: "c", Status: "pending", Content: "x"})
	if err != nil || !claimed {
		t.Fatal(err, claimed)
	}
	claimed, ex, _ := st.OutboxClaim(ctx, OutboxRow{TurnKey: "t", ContentHash: "h"})
	if claimed || ex.Status != "pending" {
		t.Fatalf("outbox duplicate: %v %+v", claimed, ex)
	}
	_ = st.OutboxSet(ctx, "t", "h", "sent", "qqid", 1)
	_, ex, _ = st.OutboxClaim(ctx, OutboxRow{TurnKey: "t", ContentHash: "h"})
	if ex.Status != "sent" || ex.MsgID != "qqid" {
		t.Fatalf("outbox sent state: %+v", ex)
	}
	_ = st.OutboxSet(ctx, "t", "h", "failed", "", 0)
	if err := st.OutboxDelete(ctx, "t", "h"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := st.OutboxGet(ctx, "t", "h"); ok {
		t.Fatal("failed claim not deletable")
	}
}

func TestBacklogAndKV(t *testing.T) {
	st, _ := openTest(t)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		_ = st.AddBacklog(ctx, "c", []byte{byte('a' + i)}, 3)
	}
	rows, err := st.Backlog(ctx, "c")
	if err != nil || len(rows) != 3 || string(rows[0].Payload) != "c" {
		t.Fatalf("backlog: %v %v", rows, err)
	}
	rows, _ = st.Backlog(ctx, "c")
	if len(rows) != 0 {
		t.Fatal("backlog not drained")
	}
	_ = st.SetKV(ctx, "k", map[string]int{"a": 1})
	var v map[string]int
	ok, err := st.GetKV(ctx, "k", &v)
	if !ok || err != nil || v["a"] != 1 {
		t.Fatalf("kv: %v %v %v", ok, err, v)
	}
	_ = st.DeleteKV(ctx, "k")
	ok, _ = st.GetKV(ctx, "k", &v)
	if ok {
		t.Fatal("kv not deleted")
	}
	fresh, _ := st.DedupOnly(ctx, "evt:1", time.Hour)
	again, _ := st.DedupOnly(ctx, "evt:1", time.Hour)
	if !fresh || again {
		t.Fatal("DedupOnly failed")
	}
	_ = model.KindGroup
}
