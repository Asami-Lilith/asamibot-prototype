// Package store is the durable per-bot state: inbound dedup + inbox,
// conversation history, passive-reply counters, outbox ledger, rest backlog
// and chat metadata. SQLite WAL, one writer connection per bot.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"lilith-bot/internal/model"
)

type Store struct {
	db        *sql.DB
	botID     string
	path      string
	mirror    bool
	mirrorDir string
	mu        sync.Mutex // serialises writer + mirror appends
}

type InboxRow struct {
	Seq       int64
	ConvKey   string
	DedupKey  string
	Payload   []byte
	CreatedAt time.Time
}

type SearchHit struct {
	Record  model.HistoryRecord
	Context []model.HistoryRecord
}

type OutboxRow struct {
	TurnKey     string
	ContentHash string
	MsgID       string
	MsgSeq      int
	Target      string
	Status      string
	Content     string
	CreatedAt   time.Time
}

type Message struct {
	ConvKey    string
	MsgKey     string
	Role       string
	SenderID   string
	Sender     string
	Content    string
	Kind       string
	At         time.Time
	Meta       json.RawMessage
	Outbound   bool
	Terminal   bool
	TriggerKey string
}

type OpenOptions struct {
	MirrorJSONL bool
	MirrorRoot  string
}

const schema = `
PRAGMA journal_mode=WAL;
PRAGMA synchronous=NORMAL;
PRAGMA busy_timeout=5000;
PRAGMA foreign_keys=ON;
CREATE TABLE IF NOT EXISTS dedup(key TEXT PRIMARY KEY, expires_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS dedup_exp ON dedup(expires_at);
CREATE TABLE IF NOT EXISTS inbox(
  seq INTEGER PRIMARY KEY AUTOINCREMENT,
  bot_id TEXT NOT NULL,
  conv_key TEXT NOT NULL,
  dedup_key TEXT NOT NULL UNIQUE,
  payload BLOB NOT NULL,
  created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS inbox_conv ON inbox(conv_key, seq);
CREATE TABLE IF NOT EXISTS history(
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  conv_key TEXT NOT NULL,
  msg_key TEXT NOT NULL UNIQUE,
  role TEXT NOT NULL,
  sender_id TEXT NOT NULL DEFAULT '',
  sender TEXT NOT NULL DEFAULT '',
  content TEXT NOT NULL,
  kind TEXT NOT NULL DEFAULT 'text',
  at INTEGER NOT NULL,
  meta TEXT NOT NULL DEFAULT '',
  outbound INTEGER NOT NULL DEFAULT 0,
  terminal INTEGER NOT NULL DEFAULT 0,
  trigger_key TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS history_conv ON history(conv_key, id);
CREATE INDEX IF NOT EXISTS history_trigger ON history(trigger_key); 
CREATE TABLE IF NOT EXISTS chats(
  conv_key TEXT PRIMARY KEY, bot_id TEXT NOT NULL, kind TEXT NOT NULL, chat_id TEXT NOT NULL,
  title TEXT NOT NULL DEFAULT '', first_at INTEGER NOT NULL DEFAULT 0, last_at INTEGER NOT NULL DEFAULT 0,
  messages INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS outbox(
  turn_key TEXT NOT NULL, content_hash TEXT NOT NULL, msg_id TEXT NOT NULL DEFAULT '',
  msg_seq INTEGER NOT NULL DEFAULT 0, target TEXT NOT NULL DEFAULT '', status TEXT NOT NULL,
  content TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL,
  UNIQUE(turn_key, content_hash)
);
CREATE INDEX IF NOT EXISTS outbox_turn ON outbox(turn_key);
CREATE TABLE IF NOT EXISTS passive(
  msg_id TEXT PRIMARY KEY, conv_key TEXT NOT NULL, expires_at INTEGER NOT NULL,
  limit_n INTEGER NOT NULL, last_seq INTEGER NOT NULL DEFAULT 0, first_seen INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS passive_exp ON passive(expires_at);
CREATE TABLE IF NOT EXISTS backlog(
  id INTEGER PRIMARY KEY AUTOINCREMENT, conv_key TEXT NOT NULL, at INTEGER NOT NULL, payload BLOB NOT NULL
);
CREATE INDEX IF NOT EXISTS backlog_conv ON backlog(conv_key, id);
CREATE TABLE IF NOT EXISTS kv(key TEXT PRIMARY KEY, value BLOB NOT NULL);
`

func Open(path, botID string, opt OpenOptions) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	dsn := "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("init store: %w", err)
	}
	s := &Store{db: db, botID: botID, path: path, mirror: opt.MirrorJSONL, mirrorDir: opt.MirrorRoot}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func ms(t time.Time) int64 { return t.UnixMilli() }

func fromMS(v int64) time.Time {
	if v == 0 {
		return time.Time{}
	}
	return time.UnixMilli(v)
}

// AcceptEvent atomically dedups and appends to the durable inbox. The caller
// learns accepted=false for a duplicate. seq is the inbox row id.
func (s *Store) AcceptEvent(ctx context.Context, dedupKey, convKey string, payload []byte, ttl time.Duration) (accepted bool, seq int64, err error) {
	if dedupKey == "" {
		return false, 0, errors.New("empty dedup key")
	}
	if ttl <= 0 {
		ttl = 72 * time.Hour
	}
	now := time.Now()
	exp := now.Add(ttl).UnixMilli()
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, 0, err
	}
	defer tx.Rollback()
	// Expired key (e.g. same message id after a very long time) can be reused.
	res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO dedup(key, expires_at) VALUES(?, ?)`, dedupKey, exp)
	if err != nil {
		return false, 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var oldExp int64
		err := tx.QueryRowContext(ctx, `SELECT expires_at FROM dedup WHERE key=?`, dedupKey).Scan(&oldExp)
		if err != nil {
			return false, 0, err
		}
		if oldExp > now.UnixMilli() {
			return false, 0, nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE dedup SET expires_at=? WHERE key=?`, exp, dedupKey); err != nil {
			return false, 0, err
		}
	}
	res, err = tx.ExecContext(ctx, `INSERT INTO inbox(bot_id, conv_key, dedup_key, payload, created_at) VALUES(?,?,?,?,?)`,
		s.botID, convKey, dedupKey, payload, now.UnixMilli())
	if err != nil {
		return false, 0, err
	}
	seq, _ = res.LastInsertId()
	if err := tx.Commit(); err != nil {
		return false, 0, err
	}
	return true, seq, nil
}

// PurgeDedup removes expired dedup rows; call periodically.
func (s *Store) PurgeDedup(ctx context.Context) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.ExecContext(ctx, `DELETE FROM dedup WHERE expires_at < ?`, time.Now().UnixMilli())
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

func (s *Store) PendingInbox(ctx context.Context, limit int) ([]InboxRow, error) {
	if limit <= 0 {
		limit = 1000
	}
	rows, err := s.db.QueryContext(ctx, `SELECT seq, conv_key, dedup_key, payload, created_at FROM inbox ORDER BY conv_key, seq LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []InboxRow
	for rows.Next() {
		var r InboxRow
		var created int64
		if err := rows.Scan(&r.Seq, &r.ConvKey, &r.DedupKey, &r.Payload, &created); err != nil {
			return nil, err
		}
		r.CreatedAt = fromMS(created)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) AckInbox(ctx context.Context, seqs ...int64) error {
	if len(seqs) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `DELETE FROM inbox WHERE seq=?`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, seq := range seqs {
		if _, err := stmt.ExecContext(ctx, seq); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) InboxCount(ctx context.Context) (int64, error) {
	var n int64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM inbox`).Scan(&n)
	return n, err
}

// AppendHistory inserts one message. msg_key is a unique idempotency key; a
// duplicate returns inserted=false and the existing id.
func (s *Store) AppendHistory(ctx context.Context, m Message) (id int64, inserted bool, err error) {
	if m.At.IsZero() {
		m.At = time.Now()
	}
	if m.Role == "" {
		m.Role = "user"
	}
	if m.Kind == "" {
		m.Kind = "text"
	}
	if m.Outbound {
		if m.Sender == "" {
			m.Sender = "bot"
		}
	}
	if m.MsgKey == "" {
		m.MsgKey = fmt.Sprintf("%s|%s|%d", s.botID, m.ConvKey, m.At.UnixNano())
	}
	meta := ""
	if len(m.Meta) > 0 {
		meta = string(m.Meta)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO history(conv_key,msg_key,role,sender_id,sender,content,kind,at,meta,outbound,terminal,trigger_key)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		m.ConvKey, m.MsgKey, m.Role, m.SenderID, m.Sender, m.Content, m.Kind, m.At.UnixMilli(), meta, b2i(m.Outbound), b2i(m.Terminal), m.TriggerKey)
	if err != nil {
		return 0, false, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		if err := tx.QueryRowContext(ctx, `SELECT id FROM history WHERE msg_key=?`, m.MsgKey).Scan(&id); err != nil {
			return 0, false, err
		}
		if m.Terminal {
			if _, err := tx.ExecContext(ctx, `UPDATE history SET terminal=1,
				trigger_key=CASE WHEN trigger_key='' THEN ? ELSE trigger_key END WHERE msg_key=?`, m.TriggerKey, m.MsgKey); err != nil {
				return 0, false, err
			}
			if err := tx.Commit(); err != nil {
				return 0, false, err
			}
		}
		return id, false, nil
	}
	id, _ = res.LastInsertId()
	// chat metadata: conv key is bot|kind|chat
	parts := strings.SplitN(m.ConvKey, "|", 3)
	if len(parts) == 3 {
		title := m.Content
		if m.Role != "user" || m.Outbound {
			title = ""
		}
		title = truncateRunes(strings.ReplaceAll(title, "\n", " "), 48)
		if m.Role == "user" && !m.Outbound {
			_, err = tx.ExecContext(ctx, `INSERT INTO chats(conv_key,bot_id,kind,chat_id,title,first_at,last_at,messages) VALUES(?,?,?,?,?,?,?,1)
				ON CONFLICT(conv_key) DO UPDATE SET last_at=excluded.last_at, messages=messages+1,
				title=CASE WHEN chats.title='' THEN excluded.title ELSE chats.title END`, m.ConvKey, parts[0], parts[1], parts[2], title, m.At.UnixMilli(), m.At.UnixMilli())
		} else {
			_, err = tx.ExecContext(ctx, `INSERT INTO chats(conv_key,bot_id,kind,chat_id,title,first_at,last_at,messages) VALUES(?,?,?,?,?,?,?,1)
				ON CONFLICT(conv_key) DO UPDATE SET last_at=excluded.last_at, messages=messages+1`, m.ConvKey, parts[0], parts[1], parts[2], title, m.At.UnixMilli(), m.At.UnixMilli())
		}
		if err != nil {
			return 0, false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, false, err
	}
	if s.mirror {
		_ = s.appendMirror(mirrorRecord(m, id))
	}
	return id, true, nil
}

func (s *Store) appendMirror(m model.HistoryRecord) error {
	if m.ID == 0 {
		// The caller may not have set the ID; use a compact record without it.
	}
	path := s.historyPath(m.ConvKey)
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	defer f.Close()
	line, err := json.Marshal(m)
	if err != nil {
		return err
	}
	_, err = f.Write(append(line, '\n'))
	return err
}

func (s *Store) historyPath(convKey string) string {
	if s.mirrorDir == "" {
		return ""
	}
	parts := strings.SplitN(convKey, "|", 3)
	if len(parts) != 3 {
		return ""
	}
	kind := model.ChatKind(parts[1])
	c := model.Conversation{BotID: parts[0], Kind: kind, ID: parts[2]}
	return filepath.Join(s.mirrorDir, "chats", c.Dir(), "history.jsonl")
}

func mirrorRecord(m Message, id int64) model.HistoryRecord {
	return model.HistoryRecord{ID: id, ConvKey: m.ConvKey, MsgKey: m.MsgKey, Role: m.Role, SenderID: m.SenderID, Sender: m.Sender, Content: m.Content, Kind: m.Kind, At: m.At, Meta: m.Meta, Outbound: m.Outbound}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// RecentHistory returns the newest limit records in chronological order.
func (s *Store) RecentHistory(ctx context.Context, convKey string, limit int) ([]model.HistoryRecord, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, conv_key, msg_key, role, sender_id, sender, content, kind, at, meta, outbound, terminal, trigger_key
		FROM (SELECT * FROM history WHERE conv_key=? ORDER BY id DESC LIMIT ?) ORDER BY id ASC`, convKey, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanHistory(rows)
}

func scanHistory(rows *sql.Rows) ([]model.HistoryRecord, error) {
	var out []model.HistoryRecord
	for rows.Next() {
		var r model.HistoryRecord
		var at int64
		var meta string
		var outbound, terminal int
		var trigger string
		if err := rows.Scan(&r.ID, &r.ConvKey, &r.MsgKey, &r.Role, &r.SenderID, &r.Sender, &r.Content, &r.Kind, &at, &meta, &outbound, &terminal, &trigger); err != nil {
			return nil, err
		}
		r.At = fromMS(at)
		if meta != "" {
			r.Meta = json.RawMessage(meta)
		}
		r.Outbound = outbound != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

// HistoryAfter returns records with id > afterID in ascending order.
func (s *Store) HistoryAfter(ctx context.Context, convKey string, afterID int64, limit int) ([]model.HistoryRecord, error) {
	if limit <= 0 {
		limit = 200
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, conv_key, msg_key, role, sender_id, sender, content, kind, at, meta, outbound, terminal, trigger_key
		FROM history WHERE conv_key=? AND id>? ORDER BY id ASC LIMIT ?`, convKey, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanHistory(rows)
}

// SearchHistory returns matches (all keywords, case-insensitive) with context
// records around each hit. Without keywords it returns the newest records.
func (s *Store) SearchHistory(ctx context.Context, convKey string, keywords []string, limit, contextN int) ([]SearchHit, error) {
	if limit <= 0 || limit > 50 {
		limit = 5
	}
	if contextN < 0 || contextN > 20 {
		contextN = 3
	}
	all, err := s.allHistoryForSearch(ctx, convKey)
	if err != nil {
		return nil, err
	}
	low := make([]string, 0, len(keywords))
	for _, k := range keywords {
		k = strings.ToLower(strings.TrimSpace(k))
		if k != "" {
			low = append(low, k)
		}
	}
	hits := []SearchHit{}
	for i := len(all) - 1; i >= 0 && len(hits) < limit; i-- {
		if len(low) == 0 {
			hits = append(hits, SearchHit{Record: all[i]})
			continue
		}
		content := strings.ToLower(all[i].Content + " " + all[i].Sender)
		ok := true
		for _, k := range low {
			if !strings.Contains(content, k) {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		lo := i - contextN
		if lo < 0 {
			lo = 0
		}
		hi := i + contextN + 1
		if hi > len(all) {
			hi = len(all)
		}
		ctxs := make([]model.HistoryRecord, 0, hi-lo)
		for j := lo; j < hi; j++ {
			if j != i {
				ctxs = append(ctxs, all[j])
			}
		}
		hits = append(hits, SearchHit{Record: all[i], Context: ctxs})
	}
	return hits, nil
}

func (s *Store) allHistoryForSearch(ctx context.Context, convKey string) ([]model.HistoryRecord, error) {
	// Bound memory: the last 200k messages per chat is far beyond QQ volume.
	rows, err := s.db.QueryContext(ctx, `SELECT id, conv_key, msg_key, role, sender_id, sender, content, kind, at, meta, outbound, terminal, trigger_key
		FROM (SELECT * FROM history WHERE conv_key=? ORDER BY id DESC LIMIT 200000) ORDER BY id ASC`, convKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanHistory(rows)
}

func (s *Store) ListChats(ctx context.Context) ([]model.ChatInfo, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT conv_key,bot_id,kind,chat_id,title,first_at,last_at,messages FROM chats ORDER BY last_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ChatInfo
	for rows.Next() {
		var c model.ChatInfo
		var kind string
		var first, last int64
		if err := rows.Scan(&c.Key, &c.BotID, &kind, &c.ChatID, &c.Title, &first, &last, &c.Messages); err != nil {
			return nil, err
		}
		c.Kind = model.ChatKind(kind)
		c.LastAt = fromMS(last)
		out = append(out, c)
	}
	return out, rows.Err()
}

// HasTerminalAnswer reports whether triggerKey already has a terminal reply,
// used after a crash between sending and acking to avoid duplicate turns.
func (s *Store) HasTerminalAnswer(ctx context.Context, triggerKey string) (bool, error) {
	if triggerKey == "" {
		return false, nil
	}
	var n int64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM history WHERE trigger_key=? AND terminal=1`, triggerKey).Scan(&n)
	return n > 0, err
}

// SentTextsForTrigger returns outbound content for this trigger, newest last,
// so the agent can suppress a final answer that repeats a tool-sent message.
func (s *Store) SentTextsForTrigger(ctx context.Context, triggerKey string) ([]string, error) {
	if triggerKey == "" {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT content FROM history WHERE trigger_key=? AND outbound=1 ORDER BY id ASC`, triggerKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// OutboxClaim atomically inserts a pending send. If the row already exists it
// returns claimed=false and the existing row (status sent means do not resend).
func (s *Store) OutboxClaim(ctx context.Context, r OutboxRow) (claimed bool, existing OutboxRow, err error) {
	if r.TurnKey == "" || r.ContentHash == "" {
		return false, existing, errors.New("outbox claim requires turnKey and contentHash")
	}
	now := time.Now().UnixMilli()
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, existing, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO outbox(turn_key,content_hash,msg_id,msg_seq,target,status,content,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?)`, r.TurnKey, r.ContentHash, r.MsgID, r.MsgSeq, r.Target, "pending", r.Content, now, now)
	if err != nil {
		return false, existing, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var created, updated int64
		e := ExistingOutbox{}
		err = tx.QueryRowContext(ctx, `SELECT turn_key,content_hash,msg_id,msg_seq,target,status,content,created_at,updated_at FROM outbox WHERE turn_key=? AND content_hash=?`, r.TurnKey, r.ContentHash).
			Scan(&e.TurnKey, &e.ContentHash, &e.MsgID, &e.MsgSeq, &e.Target, &e.Status, &e.Content, &created, &updated)
		if err != nil {
			return false, existing, err
		}
		_ = created
		_ = updated
		existing = e.OutboxRow()
		return false, existing, nil
	}
	if err := tx.Commit(); err != nil {
		return false, existing, err
	}
	return true, OutboxRow{TurnKey: r.TurnKey, ContentHash: r.ContentHash, MsgID: r.MsgID, MsgSeq: r.MsgSeq, Target: r.Target, Status: "pending", Content: r.Content}, nil
}

// ExistingOutbox is a scan helper due to sql.Null handling.
type ExistingOutbox struct {
	TurnKey, ContentHash, MsgID, Target, Status, Content string
	MsgSeq                                               int
}

func (e ExistingOutbox) OutboxRow() OutboxRow {
	return OutboxRow{TurnKey: e.TurnKey, ContentHash: e.ContentHash, MsgID: e.MsgID, MsgSeq: e.MsgSeq, Target: e.Target, Status: e.Status, Content: e.Content}
}

func (s *Store) OutboxSet(ctx context.Context, turnKey, contentHash, status string, msgID string, msgSeq int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `UPDATE outbox SET status=?, msg_id=CASE WHEN ?<>'' THEN ? ELSE msg_id END, msg_seq=CASE WHEN ?>0 THEN ? ELSE msg_seq END, updated_at=? WHERE turn_key=? AND content_hash=?`,
		status, msgID, msgID, msgSeq, msgSeq, time.Now().UnixMilli(), turnKey, contentHash)
	return err
}

func (s *Store) OutboxGet(ctx context.Context, turnKey, contentHash string) (OutboxRow, bool, error) {
	row := s.db.QueryRowContext(ctx, `SELECT turn_key,content_hash,msg_id,msg_seq,target,status,content,created_at FROM outbox WHERE turn_key=? AND content_hash=?`, turnKey, contentHash)
	r := OutboxRow{}
	var created int64
	err := row.Scan(&r.TurnKey, &r.ContentHash, &r.MsgID, &r.MsgSeq, &r.Target, &r.Status, &r.Content, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return r, false, nil
	}
	if err != nil {
		return r, false, err
	}
	r.CreatedAt = fromMS(created)
	return r, true, nil
}

// OutboxDelete removes a definitively-failed claim so a fresh seq/id can be
// allocated. Never call it for status "pending" or "sent".
func (s *Store) OutboxDelete(ctx context.Context, turnKey, contentHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `DELETE FROM outbox WHERE turn_key=? AND content_hash=? AND status='failed'`, turnKey, contentHash)
	return err
}

// OutboxClearRouting clears the passive routing on a pending claim (used when
// falling back from a passive to an active message).
func (s *Store) OutboxClearRouting(ctx context.Context, turnKey, contentHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `UPDATE outbox SET msg_id='', msg_seq=0, status='pending', updated_at=? WHERE turn_key=? AND content_hash=?`,
		time.Now().UnixMilli(), turnKey, contentHash)
	return err
}

// DedupOnly records a non-message gateway event so replayed lifecycle events
// are ignored. It does not create an inbox row.
func (s *Store) DedupOnly(ctx context.Context, dedupKey string, ttl time.Duration) (bool, error) {
	if dedupKey == "" {
		return false, errors.New("empty dedup key")
	}
	if ttl <= 0 {
		ttl = 72 * time.Hour
	}
	now := time.Now().UnixMilli()
	exp := now + ttl.Milliseconds()
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO dedup(key, expires_at) VALUES(?, ?)`, dedupKey, exp)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var old int64
		if err := tx.QueryRowContext(ctx, `SELECT expires_at FROM dedup WHERE key=?`, dedupKey).Scan(&old); err != nil {
			return false, err
		}
		if old > now {
			return false, nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE dedup SET expires_at=? WHERE key=?`, exp, dedupKey); err != nil {
			return false, err
		}
	} else {
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return true, nil
	}
	return true, tx.Commit()
}

// PassiveSeen records that msg_id can receive up to limit passive sends until
// expiresAt. Existing rows are left intact (first seen wins).
func (s *Store) PassiveSeen(ctx context.Context, msgID, convKey string, expiresAt time.Time, limit int) error {
	if msgID == "" || limit <= 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO passive(msg_id,conv_key,expires_at,limit_n,last_seq,first_seen) VALUES(?,?,?,?,0,?)`,
		msgID, convKey, expiresAt.UnixMilli(), limit, time.Now().UnixMilli())
	return err
}

// PassiveNext allocates the next seq. ok=false if unknown/expired/exhausted.
func (s *Store) PassiveNext(ctx context.Context, msgID string) (seq int, ok bool, err error) {
	now := time.Now().UnixMilli()
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()
	var expires int64
	var limit, last int
	err = tx.QueryRowContext(ctx, `SELECT expires_at,limit_n,last_seq FROM passive WHERE msg_id=?`, msgID).Scan(&expires, &limit, &last)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if expires < now || last >= limit {
		return 0, false, nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE passive SET last_seq=? WHERE msg_id=?`, last+1, msgID); err != nil {
		return 0, false, err
	}
	if err := tx.Commit(); err != nil {
		return 0, false, err
	}
	return last + 1, true, nil
}

// PassiveRollback returns a seq allocated but definitely not sent.
func (s *Store) PassiveRollback(ctx context.Context, msgID string, seq int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `UPDATE passive SET last_seq=last_seq-1 WHERE msg_id=? AND last_seq=?`, msgID, seq)
	return err
}

func (s *Store) PassiveCount(ctx context.Context, msgID string) (int, error) {
	var last int
	err := s.db.QueryRowContext(ctx, `SELECT last_seq FROM passive WHERE msg_id=?`, msgID).Scan(&last)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return last, err
}

func (s *Store) PurgePassive(ctx context.Context) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.ExecContext(ctx, `DELETE FROM passive WHERE expires_at < ?`, time.Now().UnixMilli()-3600_000)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// AddBacklog appends a payload and trims to max. Fails closed if max <= 0.
func (s *Store) AddBacklog(ctx context.Context, convKey string, payload []byte, max int) error {
	if max <= 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO backlog(conv_key,at,payload) VALUES(?,?,?)`, convKey, time.Now().UnixMilli(), payload); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM backlog WHERE conv_key=? AND id NOT IN (SELECT id FROM backlog WHERE conv_key=? ORDER BY id DESC LIMIT ?)`, convKey, convKey, max); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Backlog(ctx context.Context, convKey string) ([]InboxRow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT id,payload,at FROM backlog WHERE conv_key=? ORDER BY id ASC`, convKey)
	if err != nil {
		return nil, err
	}
	var out []InboxRow
	for rows.Next() {
		var id, at int64
		var p []byte
		if err := rows.Scan(&id, &p, &at); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, InboxRow{Seq: id, ConvKey: convKey, Payload: p, CreatedAt: fromMS(at)})
	}
	rows.Close()
	if _, err := tx.ExecContext(ctx, `DELETE FROM backlog WHERE conv_key=?`, convKey); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) SetKV(ctx context.Context, key string, value any) error {
	var b []byte
	var err error
	switch v := value.(type) {
	case []byte:
		b = v
	case string:
		b = []byte(v)
	default:
		b, err = json.Marshal(v)
		if err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err = s.db.ExecContext(ctx, `INSERT INTO kv(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, b)
	return err
}

func (s *Store) GetKV(ctx context.Context, key string, dst any) (bool, error) {
	var b []byte
	err := s.db.QueryRowContext(ctx, `SELECT value FROM kv WHERE key=?`, key).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	switch d := dst.(type) {
	case *string:
		*d = string(b)
		return true, nil
	case *[]byte:
		*d = b
		return true, nil
	default:
		if err := json.Unmarshal(b, dst); err != nil {
			return false, err
		}
		return true, nil
	}
}

func (s *Store) DeleteKV(ctx context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `DELETE FROM kv WHERE key=?`, key)
	return err
}

// Stats returns key row counts for health/metrics.
func (s *Store) Stats(ctx context.Context) (map[string]int64, error) {
	out := map[string]int64{}
	for _, t := range []string{"dedup", "inbox", "history", "chats", "outbox", "passive", "backlog"} {
		var n int64
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+t).Scan(&n); err != nil {
			return nil, err
		}
		out[t] = n
	}
	return out, nil
}
