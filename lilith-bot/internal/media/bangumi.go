package media

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"lilith-bot/internal/config"
	"lilith-bot/internal/safefetch"
)

const (
	defaultBangumiMirror        = "https://bgmapi.anibt.net"
	defaultBangumiTimeoutMs     = 35000
	defaultBangumiImageCacheDay = 30
	defaultBangumiTagThreshold  = 0.6
	defaultBangumiImageTimeout  = 20 * time.Second
	defaultBangumiImageMaxBytes = 20 * 1024 * 1024
	maxBangumiAPIResponse       = 4 * 1024 * 1024
)

var (
	// ErrUnavailable means the Bangumi SQLite file is absent or unreadable.
	ErrUnavailable = errors.New("bangumi database unavailable")
	// ErrNoMatch means the draw filters matched no row.
	ErrNoMatch = errors.New("no matching bangumi character")
	// ErrNotFound means an id lookup found no non-NSFW row.
	ErrNotFound = errors.New("bangumi record not found")
	// ErrNSFW means the cover API marked the record as NSFW.
	ErrNSFW = errors.New("bangumi record is nsfw")
	// ErrOffline means every configured cover API mirror failed.
	ErrOffline = errors.New("bangumi mirror unreachable")
	// ErrNoImage means the cover API returned no image URL.
	ErrNoImage = errors.New("no bangumi image available")
)

// MissingTagsError tells the runtime which tag words could not be resolved.
type MissingTagsError struct {
	Tags []string
}

func (e *MissingTagsError) Error() string {
	return "bangumi tags not found: " + strings.Join(e.Tags, ", ")
}

// Character is the subset of the characters table used by tools.
type Character struct {
	ID       int64             `json:"id"`
	Name     string            `json:"name"`
	CnName   string            `json:"cnName,omitempty"`
	Aliases  []string          `json:"aliases,omitempty"`
	Summary  string            `json:"summary,omitempty"`
	Collects int               `json:"collects,omitempty"`
	Comments int               `json:"comments,omitempty"`
	Gender   string            `json:"gender,omitempty"`
	Profile  map[string]string `json:"profile,omitempty"`
	Subjects int               `json:"subjects,omitempty"`
}

// Subject is the subset of the subjects table used by tools.
type Subject struct {
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	NameCn     string   `json:"nameCn,omitempty"`
	Score      float64  `json:"score,omitempty"`
	Rank       int      `json:"rank,omitempty"`
	Date       string   `json:"date,omitempty"`
	Summary    string   `json:"summary,omitempty"`
	Tags       []string `json:"tags,omitempty"`
	Kind       string   `json:"kind,omitempty"`
	Characters int      `json:"characters,omitempty"`
}

// CharacterRole is one cast entry returned by CharactersOf.
type CharacterRole struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	CnName   string `json:"cnName,omitempty"`
	RoleType int    `json:"roleType"`
	Ord      int    `json:"ord,omitempty"`
}

// SubjectRole is one work returned by SubjectsOf.
type SubjectRole struct {
	ID       int64   `json:"id"`
	Name     string  `json:"name"`
	NameCn   string  `json:"nameCn,omitempty"`
	Score    float64 `json:"score,omitempty"`
	Rank     int     `json:"rank,omitempty"`
	RoleType int     `json:"roleType"`
}

// RandomOptions are the old #角色/qq_bangumi_random filters.
type RandomOptions struct {
	Role         string       `json:"role,omitempty"`
	Kind         string       `json:"kind,omitempty"`
	Gender       string       `json:"gender,omitempty"`
	Year         int          `json:"year,omitempty"`
	Score        *ScoreFilter `json:"score,omitempty"`
	MinScore     float64      `json:"minScore,omitempty"`
	Tags         []string     `json:"tags,omitempty"`
	TagThreshold float64      `json:"tagThreshold,omitempty"`
}

// RandomResult carries the drawn character and its source work.
type RandomResult struct {
	Character   Character `json:"character"`
	Subject     Subject   `json:"subject"`
	RoleType    int       `json:"roleType,omitempty"`
	MissingTags []string  `json:"missingTags,omitempty"`
}

// TagMatch is one word and the stored tags it resolved to.
type TagMatch struct {
	Word string   `json:"word"`
	Tags []string `json:"tags"`
}

// ImageResult is a cover fetched through the API mirror (bytes may be absent if
// the image download failed; URL is then still usable).
type ImageResult struct {
	URL         string `json:"url,omitempty"`
	Data        []byte `json:"-"`
	Ext         string `json:"ext,omitempty"`
	ContentType string `json:"contentType,omitempty"`
	Path        string `json:"path,omitempty"`
}

// DrawResult is everything #角色 needs to reply: structured fields, a ready
// text line (old format), and the optional cover bytes/URL.
type DrawResult struct {
	Character        Character `json:"character"`
	Subject          Subject   `json:"subject"`
	RoleType         int       `json:"roleType,omitempty"`
	Title            string    `json:"title"`
	Source           string    `json:"source,omitempty"`
	Score            float64   `json:"score,omitempty"`
	Rank             int       `json:"rank,omitempty"`
	Voice            string    `json:"voice,omitempty"`
	Summary          string    `json:"summary,omitempty"`
	Text             string    `json:"text"`
	Image            []byte    `json:"-"`
	ImageExt         string    `json:"imageExt,omitempty"`
	ImageContentType string    `json:"imageContentType,omitempty"`
	ImageURL         string    `json:"imageUrl,omitempty"`
	Note             string    `json:"note,omitempty"`
	MissingTags      []string  `json:"missingTags,omitempty"`
}

type bangumiURLEntry struct {
	URL string `json:"url"`
	At  int64  `json:"at"`
}

type bangumiURLCache struct {
	Version int                        `json:"version"`
	Entries map[string]bangumiURLEntry `json:"entries"`
}

type bangumiCoverResponse struct {
	NSFW   bool `json:"nsfw"`
	Images struct {
		Medium string `json:"medium"`
		Large  string `json:"large"`
		Common string `json:"common"`
	} `json:"images"`
}

// BangumiService reads one bot's local Archive SQLite index and optionally
// fetches covers from API mirrors. All SQL queries apply s.nsfw = 0.
type BangumiService struct {
	cfg            config.BangumiConfig
	botRoot        string
	dbPath         string
	log            *slog.Logger
	cache          *ImageCache
	mirrors        []string
	timeout        time.Duration
	urlCachePath   string
	imageCacheDays time.Duration

	mu           sync.Mutex
	db           *sql.DB
	dbMod        time.Time
	dbSize       int64
	maxRowid     int64
	distinctTags []string
	hasDistinct  bool
	matchCache   map[string][]string

	urlCache map[string]bangumiURLEntry
	client   *http.Client
	sf       *safefetch.Client
}

// NewBangumi opens the SQLite index read-only. A missing file yields an
// unavailable service and a nil error (startup must not fail). cfg.DB defaults
// to <botRoot>/bangumi.db. No download/import is attempted.
func NewBangumi(cfg config.BangumiConfig, botRoot string, cache *ImageCache, log *slog.Logger) (*BangumiService, error) {
	if strings.TrimSpace(botRoot) == "" {
		return nil, errors.New("new bangumi: empty bot root")
	}
	root, err := filepath.Abs(botRoot)
	if err != nil {
		return nil, fmt.Errorf("resolve bangumi bot root: %w", err)
	}
	dbPath := strings.TrimSpace(cfg.DB)
	if dbPath == "" {
		dbPath = filepath.Join(root, "bangumi.db")
	} else {
		dbPath = expandHome(dbPath)
		if !filepath.IsAbs(dbPath) {
			dbPath = filepath.Join(root, dbPath)
		}
		dbPath = filepath.Clean(dbPath)
	}
	b := &BangumiService{
		cfg: cfg, botRoot: root, dbPath: dbPath, log: loggerOr(log), cache: cache,
		mirrors:        normalizeMirrors(cfg.Mirrors),
		timeout:        time.Duration(intOrDefault(cfg.TimeoutMs, defaultBangumiTimeoutMs)) * time.Millisecond,
		urlCachePath:   filepath.Join(root, "bangumi-images.json"),
		imageCacheDays: time.Duration(intOrDefault(cfg.ImageCacheDays, defaultBangumiImageCacheDay)) * 24 * time.Hour,
		matchCache:     map[string][]string{}, urlCache: map[string]bangumiURLEntry{},
	}
	b.client = &http.Client{Timeout: b.timeout}
	b.sf = safefetch.New("lilith-bot/bangumi")
	b.loadURLCacheLocked()
	info, statErr := os.Stat(dbPath)
	if statErr != nil {
		if os.IsNotExist(statErr) {
			b.log.Warn("bangumi database missing; extension unavailable", "path", dbPath)
			return b, nil
		}
		return nil, fmt.Errorf("stat bangumi database: %w", statErr)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("bangumi database is not a regular file: %s", dbPath)
	}
	if err := b.openDBLocked(context.Background(), info); err != nil {
		return nil, err
	}
	return b, nil
}

func normalizeMirrors(mirrors []string) []string {
	out := make([]string, 0, len(mirrors))
	for _, m := range mirrors {
		m = strings.TrimRight(strings.TrimSpace(m), "/")
		if m != "" {
			out = append(out, m)
		}
	}
	if len(out) == 0 {
		out = []string{defaultBangumiMirror}
	}
	return out
}

// SetHTTPClient injects a client for mirror requests (mainly httptest).
func (b *BangumiService) SetHTTPClient(client *http.Client) *BangumiService {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	if client == nil {
		b.client = &http.Client{Timeout: b.timeout}
	} else {
		b.client = client
	}
	b.mu.Unlock()
	return b
}

// SetSafeFetch injects the SSRF-safe downloader used for cover images.
func (b *BangumiService) SetSafeFetch(sf *safefetch.Client) *BangumiService {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	if sf == nil {
		b.sf = safefetch.New("lilith-bot/bangumi")
	} else {
		b.sf = sf
	}
	b.mu.Unlock()
	return b
}

func sqliteReadOnlyDSN(path string) string {
	u := &url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	q := u.Query()
	q.Set("mode", "ro")
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "query_only(1)")
	u.RawQuery = q.Encode()
	return u.String()
}

func (b *BangumiService) openDBLocked(ctx context.Context, info os.FileInfo) error {
	if b.db != nil {
		_ = b.db.Close()
		b.db = nil
	}
	b.maxRowid = 0
	b.distinctTags = nil
	b.hasDistinct = false
	b.matchCache = map[string][]string{}
	db, err := sql.Open("sqlite", sqliteReadOnlyDSN(b.dbPath))
	if err != nil {
		return fmt.Errorf("open bangumi database: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	pingCtx, cancel := context.WithTimeout(ctxOrBackground(ctx), 5*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return fmt.Errorf("open bangumi database: %w", err)
	}
	var maxRowid int64
	if err := db.QueryRowContext(pingCtx, `SELECT COALESCE(MAX(rowid),0) FROM links`).Scan(&maxRowid); err != nil {
		_ = db.Close()
		return fmt.Errorf("read bangumi links table: %w", err)
	}
	b.db = db
	b.dbMod = info.ModTime()
	b.dbSize = info.Size()
	b.maxRowid = maxRowid
	return nil
}

// ensureFreshLocked reopens the read-only DB when the file's mtime or size
// changed (weekly Archive rebuilds). It is called with b.mu held.
func (b *BangumiService) ensureFreshLocked(ctx context.Context) error {
	info, err := os.Stat(b.dbPath)
	if err != nil {
		if b.db != nil {
			_ = b.db.Close()
			b.db = nil
		}
		b.dbMod = time.Time{}
		b.dbSize = 0
		b.maxRowid = 0
		b.distinctTags = nil
		b.hasDistinct = false
		b.matchCache = map[string][]string{}
		if os.IsNotExist(err) {
			return ErrUnavailable
		}
		return fmt.Errorf("stat bangumi database: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("bangumi database is not a regular file: %s", b.dbPath)
	}
	if b.db != nil && info.ModTime().Equal(b.dbMod) && info.Size() == b.dbSize {
		return nil
	}
	return b.openDBLocked(ctx, info)
}

// Available reports whether a readable index with at least one link exists.
func (b *BangumiService) Available() bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.ensureFreshLocked(context.Background()); err != nil {
		return false
	}
	return b.db != nil && b.maxRowid > 0
}

// Close releases the read-only database.
func (b *BangumiService) Close() error {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db == nil {
		return nil
	}
	err := b.db.Close()
	b.db = nil
	return err
}

const bangumiCharacterCols = `c.id, c.name, COALESCE(c.cn_name,''), COALESCE(c.aliases,''),
 COALESCE(c.summary,''), COALESCE(c.collects,0), COALESCE(c.comments,0), COALESCE(c.gender,''),
 COALESCE(c.profile,''),
 (SELECT COUNT(*) FROM links lc JOIN subjects sc ON sc.id = lc.subject_id
   WHERE lc.character_id = c.id AND sc.nsfw = 0)`

const bangumiSubjectCols = `s.id, s.name, COALESCE(s.name_cn,''), COALESCE(s.score,0),
 COALESCE(s.rank,0), COALESCE(s.date,''), COALESCE(s.summary,''), COALESCE(s.tags,'[]'),
 COALESCE(s.kind,''),
 (SELECT COUNT(*) FROM links lc JOIN characters cc ON cc.id = lc.character_id
   WHERE lc.subject_id = s.id)`

const bangumiCharacterExists = `EXISTS (SELECT 1 FROM links ls JOIN subjects ss ON ss.id = ls.subject_id
 WHERE ls.character_id = c.id AND ss.nsfw = 0)`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanCharacter(sc rowScanner, withSubjects bool) (Character, error) {
	var c Character
	var aliases, profile string
	var subjects int
	dest := []any{&c.ID, &c.Name, &c.CnName, &aliases, &c.Summary, &c.Collects, &c.Comments, &c.Gender, &profile}
	if withSubjects {
		dest = append(dest, &subjects)
	}
	if err := sc.Scan(dest...); err != nil {
		return Character{}, err
	}
	c.Aliases = parseBangumiStringArray(aliases)
	c.Profile = parseBangumiStringMap(profile)
	c.Subjects = subjects
	return c, nil
}

func scanSubject(sc rowScanner, withCharacters bool) (Subject, error) {
	var s Subject
	var tags string
	var characters int
	dest := []any{&s.ID, &s.Name, &s.NameCn, &s.Score, &s.Rank, &s.Date, &s.Summary, &tags, &s.Kind}
	if withCharacters {
		dest = append(dest, &characters)
	}
	if err := sc.Scan(dest...); err != nil {
		return Subject{}, err
	}
	s.Tags = parseBangumiStringArray(tags)
	s.Characters = characters
	return s, nil
}

func parseBangumiStringArray(text string) []string {
	if strings.TrimSpace(text) == "" {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return []string{}
	}
	if out == nil {
		return []string{}
	}
	return out
}

func parseBangumiStringMap(text string) map[string]string {
	if strings.TrimSpace(text) == "" {
		return map[string]string{}
	}
	var out map[string]string
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return map[string]string{}
	}
	if out == nil {
		return map[string]string{}
	}
	return out
}

func bangumiSearchLimit(limit int) int {
	if limit <= 0 {
		return 5
	}
	if limit > 100 {
		return 100
	}
	return limit
}

func stripLIKE(keyword string) string {
	return strings.NewReplacer("%", "", "_", "").Replace(keyword)
}

// SearchCharacters searches names, Chinese names and aliases. NSFW-only
// characters (no non-NSFW subject) are excluded.
func (b *BangumiService) SearchCharacters(ctx context.Context, keyword string, limit int) ([]Character, error) {
	if b == nil {
		return nil, ErrUnavailable
	}
	ctx = ctxOrBackground(ctx)
	limit = bangumiSearchLimit(limit)
	like := "%" + stripLIKE(keyword) + "%"
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.ensureFreshLocked(ctx); err != nil {
		return nil, err
	}
	rows, err := b.db.QueryContext(ctx, `SELECT `+bangumiCharacterCols+`
 FROM characters c
 WHERE (c.name LIKE ? OR c.cn_name LIKE ? OR c.aliases LIKE ?) AND `+bangumiCharacterExists+`
 ORDER BY COALESCE(c.collects,0) DESC LIMIT ?`, like, like, like, limit)
	if err != nil {
		return nil, fmt.Errorf("search bangumi characters: %w", err)
	}
	defer rows.Close()
	out := make([]Character, 0, limit)
	for rows.Next() {
		c, err := scanCharacter(rows, true)
		if err != nil {
			return nil, fmt.Errorf("scan bangumi character: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// SearchSubjects searches anime/etc titles, excluding NSFW rows.
func (b *BangumiService) SearchSubjects(ctx context.Context, keyword string, limit int) ([]Subject, error) {
	if b == nil {
		return nil, ErrUnavailable
	}
	ctx = ctxOrBackground(ctx)
	limit = bangumiSearchLimit(limit)
	like := "%" + stripLIKE(keyword) + "%"
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.ensureFreshLocked(ctx); err != nil {
		return nil, err
	}
	rows, err := b.db.QueryContext(ctx, `SELECT `+bangumiSubjectCols+`
 FROM subjects s
 WHERE s.nsfw = 0 AND (s.name LIKE ? OR s.name_cn LIKE ?)
 ORDER BY COALESCE(s.score,0) DESC LIMIT ?`, like, like, limit)
	if err != nil {
		return nil, fmt.Errorf("search bangumi subjects: %w", err)
	}
	defer rows.Close()
	out := make([]Subject, 0, limit)
	for rows.Next() {
		s, err := scanSubject(rows, true)
		if err != nil {
			return nil, fmt.Errorf("scan bangumi subject: %w", err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// Character returns one non-NSFW character. A character with no non-NSFW
// subject is treated as not found.
func (b *BangumiService) Character(ctx context.Context, id int64) (Character, error) {
	if b == nil {
		return Character{}, ErrUnavailable
	}
	ctx = ctxOrBackground(ctx)
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.ensureFreshLocked(ctx); err != nil {
		return Character{}, err
	}
	row := b.db.QueryRowContext(ctx, `SELECT `+bangumiCharacterCols+`
 FROM characters c WHERE c.id = ? AND `+bangumiCharacterExists, id)
	c, err := scanCharacter(row, true)
	if errors.Is(err, sql.ErrNoRows) {
		return Character{}, ErrNotFound
	}
	if err != nil {
		return Character{}, fmt.Errorf("get bangumi character: %w", err)
	}
	return c, nil
}

// Subject returns one non-NSFW work.
func (b *BangumiService) Subject(ctx context.Context, id int64) (Subject, error) {
	if b == nil {
		return Subject{}, ErrUnavailable
	}
	ctx = ctxOrBackground(ctx)
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.ensureFreshLocked(ctx); err != nil {
		return Subject{}, err
	}
	row := b.db.QueryRowContext(ctx, `SELECT `+bangumiSubjectCols+`
 FROM subjects s WHERE s.id = ? AND s.nsfw = 0`, id)
	s, err := scanSubject(row, true)
	if errors.Is(err, sql.ErrNoRows) {
		return Subject{}, ErrNotFound
	}
	if err != nil {
		return Subject{}, fmt.Errorf("get bangumi subject: %w", err)
	}
	return s, nil
}

// CharactersOf lists a non-NSFW work's cast, main roles first.
func (b *BangumiService) CharactersOf(ctx context.Context, subjectID int64, limit int) ([]CharacterRole, error) {
	if b == nil {
		return nil, ErrUnavailable
	}
	ctx = ctxOrBackground(ctx)
	if limit <= 0 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.ensureFreshLocked(ctx); err != nil {
		return nil, err
	}
	rows, err := b.db.QueryContext(ctx, `SELECT c.id, c.name, COALESCE(c.cn_name,''), l.type, COALESCE(l.ord,0)
 FROM links l JOIN characters c ON c.id = l.character_id JOIN subjects s ON s.id = l.subject_id
 WHERE l.subject_id = ? AND l.type IN (1,2,3) AND s.nsfw = 0
 ORDER BY l.type, COALESCE(l.ord,0) LIMIT ?`, subjectID, limit)
	if err != nil {
		return nil, fmt.Errorf("list bangumi characters: %w", err)
	}
	defer rows.Close()
	out := make([]CharacterRole, 0)
	for rows.Next() {
		var r CharacterRole
		if err := rows.Scan(&r.ID, &r.Name, &r.CnName, &r.RoleType, &r.Ord); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SubjectsOf lists non-NSFW works a character appears in.
func (b *BangumiService) SubjectsOf(ctx context.Context, characterID int64, limit int) ([]SubjectRole, error) {
	if b == nil {
		return nil, ErrUnavailable
	}
	ctx = ctxOrBackground(ctx)
	if limit <= 0 {
		limit = 5
	}
	if limit > 100 {
		limit = 100
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.ensureFreshLocked(ctx); err != nil {
		return nil, err
	}
	rows, err := b.db.QueryContext(ctx, `SELECT s.id, s.name, COALESCE(s.name_cn,''), COALESCE(s.score,0), COALESCE(s.rank,0), l.type
 FROM links l JOIN subjects s ON s.id = l.subject_id
 WHERE l.character_id = ? AND l.type IN (1,2,3) AND s.nsfw = 0
 ORDER BY l.type, COALESCE(s.score,0) DESC LIMIT ?`, characterID, limit)
	if err != nil {
		return nil, fmt.Errorf("list bangumi subjects: %w", err)
	}
	defer rows.Close()
	out := make([]SubjectRole, 0)
	for rows.Next() {
		var r SubjectRole
		if err := rows.Scan(&r.ID, &r.Name, &r.NameCn, &r.Score, &r.Rank, &r.RoleType); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (b *BangumiService) distinctTitleTagsLocked(ctx context.Context) ([]string, error) {
	if b.hasDistinct {
		return b.distinctTags, nil
	}
	// Only tags on characters that the caller can actually reach through a
	// non-NSFW subject are exposed, keeping the query-level NSFW filter uniform.
	rows, err := b.db.QueryContext(ctx, `SELECT DISTINCT ct.tag
 FROM character_tags ct
 JOIN links l ON l.character_id = ct.character_id
 JOIN subjects s ON s.id = l.subject_id
 WHERE s.nsfw = 0 AND ct.tag IS NOT NULL AND ct.tag <> ''`)
	if err != nil {
		return nil, fmt.Errorf("load bangumi tags: %w", err)
	}
	defer rows.Close()
	var tags []string
	for rows.Next() {
		var tag string
		if err := rows.Scan(&tag); err != nil {
			return nil, err
		}
		tags = append(tags, tag)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	b.distinctTags = tags
	b.hasDistinct = true
	return tags, nil
}

func (b *BangumiService) matchTagsLocked(ctx context.Context, words []string, threshold float64, limit int) ([]TagMatch, []string, error) {
	if threshold <= 0 {
		threshold = defaultBangumiTagThreshold
	}
	if limit <= 0 {
		limit = 8
	}
	if limit > 50 {
		limit = 50
	}
	tags, err := b.distinctTitleTagsLocked(ctx)
	if err != nil {
		return nil, nil, err
	}
	resolved := make([]TagMatch, 0, len(words))
	var missing []string
	for _, word := range words {
		canonical := CanonicalTag(word)
		key := strconv.FormatFloat(threshold, 'f', -1, 64) + ":" + strconv.Itoa(limit) + ":" + canonical
		picked, ok := b.matchCache[key]
		if !ok {
			type scoredTag struct {
				tag   string
				score float64
			}
			scored := make([]scoredTag, 0)
			for _, tag := range tags {
				score := TagSimilarity(canonical, tag)
				if score >= threshold {
					scored = append(scored, scoredTag{tag: tag, score: score})
				}
			}
			sort.SliceStable(scored, func(i, j int) bool { return scored[i].score > scored[j].score })
			if len(scored) > limit {
				scored = scored[:limit]
			}
			picked = make([]string, 0, len(scored))
			for _, item := range scored {
				picked = append(picked, item.tag)
			}
			if len(b.matchCache) > 400 {
				b.matchCache = map[string][]string{}
			}
			b.matchCache[key] = picked
		}
		if len(picked) == 0 {
			missing = append(missing, word)
			continue
		}
		resolved = append(resolved, TagMatch{Word: word, Tags: append([]string(nil), picked...)})
	}
	return resolved, missing, nil
}

// MatchTags resolves free-text words to stored tags using the old fuzzy
// similarity and caches results. threshold <= 0 defaults to 0.6, limit <= 0 to 8.
func (b *BangumiService) MatchTags(ctx context.Context, words []string, threshold float64, limit int) ([]TagMatch, []string, error) {
	if b == nil {
		return nil, nil, ErrUnavailable
	}
	ctx = ctxOrBackground(ctx)
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.ensureFreshLocked(ctx); err != nil {
		return nil, nil, err
	}
	return b.matchTagsLocked(ctx, words, threshold, limit)
}

var bangumiScoreOps = map[string]bool{">=": true, ">": true, "<=": true, "<": true, "=": true}

func bangumiRoleType(role string) int {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "主角", "main":
		return 1
	case "配角", "minor":
		return 2
	case "客串", "cameo":
		return 3
	}
	return 0
}

func bangumiPlaceholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// Random draws one character with the old filters (ANDed). A bare number score
// means >=; score.op must be one of >= > <= < =. Tags are fuzzy-matched and
// every word must match one stored tag. Missing tags are returned with a nil
// error so the caller can reply with their names.
func (b *BangumiService) Random(ctx context.Context, opts RandomOptions) (RandomResult, error) {
	if b == nil {
		return RandomResult{}, ErrUnavailable
	}
	ctx = ctxOrBackground(ctx)
	where := []string{"s.nsfw = 0", "l.type IN (1,2,3)"}
	var params []any
	kind := strings.TrimSpace(opts.Kind)
	if kind == "" {
		kind = "动漫"
	} else if canonical, ok := bangumiKinds[strings.ToLower(kind)]; ok {
		kind = canonical
	}
	if kind != "acgn" && kind != "二次元" {
		where = append(where, "s.kind = ?")
		params = append(params, kind)
	}
	if roleType := bangumiRoleType(opts.Role); roleType > 0 {
		where = append(where, "l.type = ?")
		params = append(params, roleType)
	}
	if opts.Gender != "" {
		gender := strings.TrimSpace(opts.Gender)
		if canonical, ok := bangumiGenders[strings.ToLower(gender)]; ok {
			gender = canonical
		}
		where = append(where, "c.gender = ?")
		params = append(params, gender)
	}
	if opts.Year > 0 {
		where = append(where, "substr(s.date,1,4) = ?")
		params = append(params, strconv.Itoa(opts.Year))
	}
	scoreOp := ""
	if opts.Score != nil {
		scoreOp = opts.Score.Op
		if scoreOp == "==" {
			scoreOp = "="
		}
	}
	if opts.Score != nil && bangumiScoreOps[scoreOp] {
		where = append(where, "s.score "+scoreOp+" ?")
		params = append(params, opts.Score.Value)
	} else if opts.MinScore > 0 {
		where = append(where, "s.score >= ?")
		params = append(params, opts.MinScore)
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.ensureFreshLocked(ctx); err != nil {
		return RandomResult{}, err
	}
	threshold := opts.TagThreshold
	if len(opts.Tags) > 0 {
		resolved, lost, err := b.matchTagsLocked(ctx, opts.Tags, threshold, 8)
		if err != nil {
			return RandomResult{}, err
		}
		if len(lost) > 0 {
			return RandomResult{MissingTags: lost}, nil
		}
		for _, match := range resolved {
			where = append(where, `EXISTS (SELECT 1 FROM character_tags ct WHERE ct.character_id = c.id AND ct.tag IN (`+bangumiPlaceholders(len(match.Tags))+`))`)
			for _, tag := range match.Tags {
				params = append(params, tag)
			}
		}
	}
	selectSQL := `SELECT ` + bangumiCharacterCols + `, ` + bangumiSubjectCols + `, l.type
 FROM links l JOIN characters c ON c.id = l.character_id JOIN subjects s ON s.id = l.subject_id
 WHERE ` + strings.Join(where, " AND ")

	var picked RandomResult
	found := false
	if b.maxRowid > 0 {
		stmt := selectSQL + ` AND l.rowid >= ? ORDER BY l.rowid LIMIT 1`
		for attempt := 0; attempt < 6; attempt++ {
			start := 1 + rand.Int64N(b.maxRowid)
			row := b.db.QueryRowContext(ctx, stmt, append(append([]any{}, params...), start)...)
			c, s, role, err := scanRandomRow(row)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return RandomResult{}, fmt.Errorf("draw bangumi character: %w", err)
			}
			picked = RandomResult{Character: c, Subject: s, RoleType: role}
			found = true
			break
		}
	}
	if !found {
		row := b.db.QueryRowContext(ctx, selectSQL+` ORDER BY RANDOM() LIMIT 1`, params...)
		c, s, role, err := scanRandomRow(row)
		if errors.Is(err, sql.ErrNoRows) {
			return RandomResult{}, ErrNoMatch
		}
		if err != nil {
			return RandomResult{}, fmt.Errorf("draw bangumi character: %w", err)
		}
		picked = RandomResult{Character: c, Subject: s, RoleType: role}
	}
	return picked, nil
}

func scanRandomRow(sc rowScanner) (Character, Subject, int, error) {
	var c Character
	var s Subject
	var aliases, profile, tags string
	var subjects, characters, roleType int
	err := sc.Scan(
		&c.ID, &c.Name, &c.CnName, &aliases, &c.Summary, &c.Collects, &c.Comments, &c.Gender, &profile, &subjects,
		&s.ID, &s.Name, &s.NameCn, &s.Score, &s.Rank, &s.Date, &s.Summary, &tags, &s.Kind, &characters,
		&roleType,
	)
	if err != nil {
		return Character{}, Subject{}, 0, err
	}
	c.Aliases = parseBangumiStringArray(aliases)
	c.Profile = parseBangumiStringMap(profile)
	c.Subjects = subjects
	s.Tags = parseBangumiStringArray(tags)
	s.Characters = characters
	return c, s, roleType, nil
}

func (b *BangumiService) loadURLCacheLocked() {
	data, err := os.ReadFile(b.urlCachePath)
	if err != nil {
		return
	}
	var parsed bangumiURLCache
	if uerr := json.Unmarshal(data, &parsed); uerr != nil {
		backup, berr := backupCorrupt(b.urlCachePath)
		if berr != nil {
			b.log.Warn("bangumi image URL cache corrupt; ignoring", "path", b.urlCachePath, "err", uerr)
		} else {
			b.log.Warn("bangumi image URL cache corrupt; rebuilding", "backup", backup)
		}
		return
	}
	if parsed.Entries != nil {
		b.urlCache = parsed.Entries
	}
}

func (b *BangumiService) urlCacheGetLocked(key string, now time.Time) string {
	entry, ok := b.urlCache[key]
	if !ok || entry.URL == "" {
		return ""
	}
	if now.UnixMilli()-entry.At > b.imageCacheDays.Milliseconds() {
		return ""
	}
	return entry.URL
}

func (b *BangumiService) saveURLCacheLocked() {
	cache := bangumiURLCache{Version: 1, Entries: b.urlCache}
	if cache.Entries == nil {
		cache.Entries = map[string]bangumiURLEntry{}
	}
	data, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		b.log.Warn("encode bangumi image URL cache", "err", err)
		return
	}
	data = append(data, '\n')
	if err := atomicWriteFile(b.urlCachePath, data, 0o640); err != nil {
		b.log.Warn("write bangumi image URL cache", "err", err)
	}
}

func (b *BangumiService) fetchMirrorJSON(ctx context.Context, path string) (*bangumiCoverResponse, error) {
	b.mu.Lock()
	client := b.client
	b.mu.Unlock()
	if client == nil {
		client = &http.Client{Timeout: b.timeout}
	}
	var lastErr error
	for _, base := range b.mirrors {
		reqCtx, cancel := context.WithTimeout(ctx, b.timeout)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, base+path, nil)
		if err != nil {
			cancel()
			lastErr = err
			continue
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "lilith-bot/bangumi")
		resp, err := client.Do(req)
		if err != nil {
			cancel()
			lastErr = redactError(err)
			b.log.Warn("bangumi mirror failed", "base", base, "err", redactError(err))
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxBangumiAPIResponse+1))
		resp.Body.Close()
		cancel()
		if readErr != nil {
			lastErr = readErr
			b.log.Warn("bangumi mirror read failed", "base", base, "err", readErr)
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			lastErr = fmt.Errorf("http %d from %s%s", resp.StatusCode, base, path)
			b.log.Warn("bangumi mirror failed", "base", base, "status", resp.StatusCode)
			continue
		}
		if len(body) > maxBangumiAPIResponse {
			lastErr = errors.New("bangumi mirror response too large")
			continue
		}
		var data bangumiCoverResponse
		if err := json.Unmarshal(body, &data); err != nil {
			lastErr = err
			b.log.Warn("bangumi mirror non-JSON", "base", base, "err", err)
			continue
		}
		return &data, nil
	}
	if lastErr == nil {
		lastErr = errors.New("no mirrors configured")
	}
	return nil, fmt.Errorf("%w: %v", ErrOffline, lastErr)
}

func (b *BangumiService) cover(ctx context.Context, key string, apiPath, pageURL string) (ImageResult, error) {
	now := time.Now().UTC()
	b.mu.Lock()
	url := b.urlCacheGetLocked(key, now)
	b.mu.Unlock()
	if url == "" {
		data, err := b.fetchMirrorJSON(ctx, apiPath)
		if err != nil {
			b.log.Warn("bangumi cover API failed", "key", key, "err", err)
			return ImageResult{}, err
		}
		if data.NSFW {
			return ImageResult{}, ErrNSFW
		}
		url = data.Images.Medium
		if url == "" {
			url = data.Images.Large
		}
		if url == "" {
			url = data.Images.Common
		}
		if url == "" {
			return ImageResult{}, ErrNoImage
		}
		b.mu.Lock()
		b.urlCache[key] = bangumiURLEntry{URL: url, At: time.Now().UnixMilli()}
		b.saveURLCacheLocked()
		b.mu.Unlock()
	}
	// Reuse an already downloaded cover when its URL is still known. This is the
	// offline path: the mirror API is only needed when neither the URL cache nor
	// the local image cache can answer.
	if b.cache != nil {
		if cached, ok := b.cache.FindByURL(url); ok {
			data, readErr := os.ReadFile(cached.Path)
			if readErr == nil && len(data) > 0 {
				if meta, imageOK := DetectImage(data); imageOK {
					return ImageResult{URL: url, Data: data, Ext: meta.Ext, ContentType: meta.ContentType, Path: cached.Path}, nil
				}
			}
		}
	}
	b.mu.Lock()
	sf := b.sf
	b.mu.Unlock()
	if sf == nil {
		sf = safefetch.New("lilith-bot/bangumi")
	}
	allowHTTP := sf.AllowPrivate
	downloaded, err := sf.Fetch(ctx, url, safefetch.Options{
		MaxBytes: defaultBangumiImageMaxBytes, Timeout: defaultBangumiImageTimeout, AllowHTTP: allowHTTP,
	})
	if err != nil {
		b.log.Warn("bangumi cover download failed", "key", key, "err", redactError(err))
		return ImageResult{URL: url}, nil
	}
	meta, ok := DetectImage(downloaded.Body)
	if !ok {
		b.log.Warn("bangumi cover is not an image", "key", key)
		return ImageResult{URL: url}, nil
	}
	result := ImageResult{URL: url, Data: downloaded.Body, Ext: meta.Ext, ContentType: meta.ContentType}
	if b.cache != nil {
		cached, cerr := b.cache.Put(downloaded.Body, meta.Ext, url, pageURL)
		if cerr != nil {
			b.log.Warn("bangumi cover cache failed", "key", key, "err", cerr)
		} else {
			result.Path = cached.Path
		}
	}
	return result, nil
}

// CharacterImage fetches a character cover via mirrors (offline first would be
// preferable, but the Archive index has no images). The URL is cached for
// cfg.ImageCacheDays and the bytes are deduplicated in the bot ImageCache.
func (b *BangumiService) CharacterImage(ctx context.Context, characterID int64) (ImageResult, error) {
	if b == nil {
		return ImageResult{}, ErrUnavailable
	}
	return b.cover(ctxOrBackground(ctx), "c:"+strconv.FormatInt(characterID, 10),
		fmt.Sprintf("/v0/characters/%d", characterID), fmt.Sprintf("https://bgm.tv/character/%d", characterID))
}

// SubjectImage fetches a subject cover with NSFW checks and the same caches.
func (b *BangumiService) SubjectImage(ctx context.Context, subjectID int64) (ImageResult, error) {
	if b == nil {
		return ImageResult{}, ErrUnavailable
	}
	return b.cover(ctxOrBackground(ctx), "s:"+strconv.FormatInt(subjectID, 10),
		fmt.Sprintf("/v0/subjects/%d", subjectID), fmt.Sprintf("https://bgm.tv/subject/%d", subjectID))
}

func bangumiSummary120(text string) string {
	collapsed := strings.Join(strings.Fields(text), " ")
	return truncateRunes(collapsed, 120)
}

func bangumiFloat(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// Draw runs a parsed #角色 command and prepares the old text reply plus an
// optional cover. Missing tags return both a DrawResult with MissingTags and a
// *MissingTagsError. No row returns ErrNoMatch. Cover failures are recorded in
// Note and do not fail the text reply.
func (b *BangumiService) Draw(ctx context.Context, cmd *Command) (DrawResult, error) {
	if b == nil {
		return DrawResult{}, ErrUnavailable
	}
	if cmd == nil {
		return DrawResult{}, errors.New("draw bangumi: nil command")
	}
	ctx = ctxOrBackground(ctx)
	opts := RandomOptions{
		Role: cmd.Role, Kind: cmd.Kind, Gender: cmd.Gender, Year: cmd.Year,
		Score: cmd.Score, Tags: cmd.Tags, TagThreshold: b.cfg.TagSimilarity,
	}
	picked, err := b.Random(ctx, opts)
	if err != nil {
		return DrawResult{}, err
	}
	if len(picked.MissingTags) > 0 {
		return DrawResult{MissingTags: picked.MissingTags}, &MissingTagsError{Tags: picked.MissingTags}
	}
	detail := picked.Character
	if fetched, cerr := b.Character(ctx, picked.Character.ID); cerr == nil {
		detail = fetched
	} else {
		b.log.Warn("bangumi draw detail failed; using draw row", "id", picked.Character.ID, "err", cerr)
	}
	result := DrawResult{
		Character: detail, Subject: picked.Subject, RoleType: picked.RoleType,
		Title: detail.Name, Score: picked.Subject.Score, Rank: picked.Subject.Rank,
	}
	if detail.CnName != "" && detail.CnName != detail.Name {
		result.Title = detail.Name + "（" + detail.CnName + "）"
	} else if result.Title == "" {
		result.Title = detail.Name
	}
	result.Source = picked.Subject.NameCn
	if result.Source == "" {
		result.Source = picked.Subject.Name
	}
	if v := detail.Profile["声优"]; v != "" {
		result.Voice = v
	} else {
		result.Voice = detail.Profile["CV"]
	}
	result.Summary = bangumiSummary120(detail.Summary)
	meta := []string{}
	if result.Source != "" {
		meta = append(meta, "出自《"+result.Source+"》")
	}
	if result.Score != 0 {
		meta = append(meta, "评分 "+bangumiFloat(result.Score))
	}
	if result.Rank != 0 {
		meta = append(meta, "排名 "+strconv.Itoa(result.Rank))
	}
	if result.Voice != "" {
		meta = append(meta, "声优 "+result.Voice)
	}
	lines := []string{"【随机角色】" + result.Title}
	if len(meta) > 0 {
		lines = append(lines, strings.Join(meta, " · "))
	}
	if result.Summary != "" {
		lines = append(lines, result.Summary)
	}
	result.Text = strings.Join(lines, "\n")

	image, ierr := b.CharacterImage(ctx, picked.Character.ID)
	if ierr != nil {
		switch {
		case errors.Is(ierr, ErrNSFW):
			result.Note = "这张角色图被标记为 NSFW，已跳过"
		case errors.Is(ierr, ErrOffline):
			result.Note = "镜像暂时不可达，先发文字"
		case errors.Is(ierr, ErrNoImage):
			result.Note = "暂无图片"
		default:
			b.log.Warn("bangumi draw cover failed", "id", picked.Character.ID, "err", ierr)
			result.Note = "取图失败"
		}
		return result, nil
	}
	result.Image = image.Data
	result.ImageExt = image.Ext
	result.ImageContentType = image.ContentType
	result.ImageURL = image.URL
	return result, nil
}
