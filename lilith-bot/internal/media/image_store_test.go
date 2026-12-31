package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"lilith-bot/internal/config"
	"lilith-bot/internal/model"
	"lilith-bot/internal/safefetch"
)

func testConv() model.Conversation {
	return model.Conversation{BotID: "bot1", Kind: model.KindGroup, ID: "openid-group"}
}

func TestImageStoreIngestNamesAndIndex(t *testing.T) {
	data := testPNG(t, 16, 12, 7)
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(data)
	}))
	defer srv.Close()

	root := t.TempDir()
	store := NewImageStore(root, config.ImagesConfig{
		MaxBytes: 1 << 20, MaxBytesPerChat: 10 << 20, MaxAgeDays: 30, DownloadTimeoutMs: 2000,
	}, &safefetch.Client{AllowPrivate: true}, testLogger())
	conv := testConv()
	att := model.Attachment{
		URL: srv.URL + "/same.png", Filename: "same.png", ContentType: "image/png", Size: int64(len(data)),
	}
	ctx := context.Background()
	first, err := store.Ingest(ctx, conv, 7, "msg-1", att)
	if err != nil {
		t.Fatalf("first ingest: %v", err)
	}
	second, err := store.Ingest(ctx, conv, 7, "msg-1", att)
	if err != nil {
		t.Fatalf("second ingest: %v", err)
	}
	if first == nil || second == nil {
		t.Fatal("ingest returned nil stored image")
	}
	if first.Ref == second.Ref || first.Path == second.Path {
		t.Fatalf("same-message duplicate overwrote a file: %q / %q", first.Ref, second.Ref)
	}
	if !strings.HasPrefix(first.Ref, "images/000007-") || !strings.HasSuffix(first.Ref, ".png") {
		t.Fatalf("unexpected ref %q", first.Ref)
	}
	if !strings.Contains(second.Ref, "-2.png") {
		t.Fatalf("second duplicate should get a readable suffix: %q", second.Ref)
	}
	sum := sha256.Sum256(data)
	fullHash := hex.EncodeToString(sum[:])
	if first.SHA256 != fullHash || second.SHA256 != fullHash {
		t.Fatalf("SHA256 mismatch")
	}
	if first.ContentType != "image/png" || first.Width != 16 || first.Height != 12 || first.Seq != 7 || first.Ext != "png" {
		t.Fatalf("stored metadata = %+v", first)
	}
	if first.Bytes != int64(len(data)) {
		t.Fatalf("bytes = %d", first.Bytes)
	}
	for _, stored := range []*StoredImage{first, second} {
		got, err := store.Read(conv, stored.Ref)
		if err != nil {
			t.Fatalf("read %s: %v", stored.Ref, err)
		}
		if string(got) != string(data) {
			t.Fatalf("read content differs for %s", stored.Ref)
		}
	}
	// Read must accept the canonical ref and reject traversal / metadata files.
	if _, err := store.Read(conv, "images/index.json"); err == nil {
		t.Fatal("reading index.json as an image ref must fail")
	}
	if _, err := store.Read(conv, "../outside.png"); err == nil {
		t.Fatal("traversal ref must fail")
	}
	resolved, err := store.ResolveRef(conv, first.Ref)
	if err != nil {
		t.Fatalf("resolve ref: %v", err)
	}
	realPath, _ := filepath.EvalSymlinks(first.Path)
	if resolved != realPath {
		t.Fatalf("ResolveRef = %q, want real %q", resolved, realPath)
	}
	public, err := store.PublicPath(conv, first.Ref)
	if err != nil || public != resolved {
		t.Fatalf("PublicPath = %q, %v", public, err)
	}

	indexData, err := os.ReadFile(filepath.Join(store.ChatDir(conv), "images", "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	var idx imageIndex
	if err := json.Unmarshal(indexData, &idx); err != nil {
		t.Fatalf("parse index: %v", err)
	}
	if idx.Version != 1 || len(idx.Images) != 2 {
		t.Fatalf("index = %+v", idx)
	}
	for _, e := range idx.Images {
		if e.Ref == "" || e.Bytes != int64(len(data)) || e.Seq != 7 || e.MsgKey != "msg-1" ||
			e.ContentType != "image/png" || e.Width != 16 || e.Height != 12 || e.Original != "same.png" {
			t.Fatalf("index entry = %+v", e)
		}
	}

	// A symlink inside images/ pointing outside must not resolve.
	outside := filepath.Join(t.TempDir(), "secret.png")
	writeTestFile(t, outside, data, 0o640)
	link := filepath.Join(store.ChatDir(conv), "images", "link.png")
	if err := os.Symlink(outside, link); err != nil {
		t.Logf("symlink unavailable, skipping escape case: %v", err)
	} else if _, err := store.ResolveRef(conv, "images/link.png"); err == nil {
		t.Fatal("symlink escaping images/ must be rejected")
	}
}

func TestImageStoreConcurrentDuplicateNames(t *testing.T) {
	data := testPNG(t, 20, 20, 3)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(data)
	}))
	defer srv.Close()
	store := NewImageStore(t.TempDir(), config.ImagesConfig{MaxBytes: 1 << 20, MaxBytesPerChat: 1 << 20, MaxAgeDays: 30, DownloadTimeoutMs: 2000},
		&safefetch.Client{AllowPrivate: true}, testLogger())
	conv := testConv()
	att := model.Attachment{URL: srv.URL + "/x.png", ContentType: "image/png"}
	const n = 6
	results := make([]*StoredImage, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = store.Ingest(context.Background(), conv, 42, "same-msg", att)
		}(i)
	}
	wg.Wait()
	refs := map[string]bool{}
	for i := 0; i < n; i++ {
		if errs[i] != nil || results[i] == nil {
			t.Fatalf("concurrent ingest %d: image=%v err=%v", i, results[i], errs[i])
		}
		refs[results[i].Ref] = true
	}
	if len(refs) != n {
		t.Fatalf("got %d distinct refs, want %d: %v", len(refs), n, refs)
	}
}

func TestImageStoreRejectsTooLargeAndSSRFFailure(t *testing.T) {
	data := testPNG(t, 24, 24, 1)
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(data)
	}))
	defer srv.Close()

	root := t.TempDir()
	conv := testConv()
	// Declared size is already too large: no request should be made.
	store := NewImageStore(root, config.ImagesConfig{MaxBytes: 100, MaxBytesPerChat: 1 << 20, MaxAgeDays: 30, DownloadTimeoutMs: 2000},
		&safefetch.Client{AllowPrivate: true}, testLogger())
	_, err := store.Ingest(context.Background(), conv, 1, "m", model.Attachment{
		URL: srv.URL + "/x.png", ContentType: "image/png", Size: 101,
	})
	if !errors.Is(err, safefetch.ErrTooLarge) {
		t.Fatalf("declared oversize error = %v, want ErrTooLarge", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("declared-oversize attachment still fetched: hits=%d", hits.Load())
	}
	// Actual chunked body over the limit: safefetch must stop at the cap.
	store = NewImageStore(root, config.ImagesConfig{MaxBytes: len(data) - 1, MaxBytesPerChat: 1 << 20, MaxAgeDays: 30, DownloadTimeoutMs: 2000},
		&safefetch.Client{AllowPrivate: true}, testLogger())
	_, err = store.Ingest(context.Background(), conv, 2, "m2", model.Attachment{
		URL: srv.URL + "/chunked.png", ContentType: "image/png", Size: 0,
	})
	if err == nil {
		t.Fatal("oversize actual body should fail")
	}
	if hits.Load() == 0 {
		t.Fatal("chunked fetch was never attempted")
	}

	// A default safefetch client rejects a private https URL before any dial.
	var privateHits atomic.Int64
	private := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		privateHits.Add(1)
	}))
	defer private.Close()
	safeStore := NewImageStore(root, config.ImagesConfig{MaxBytes: 1 << 20, MaxBytesPerChat: 1 << 20, MaxAgeDays: 30},
		safefetch.New("test"), testLogger())
	_, err = safeStore.Ingest(context.Background(), conv, 3, "m3", model.Attachment{
		URL: private.URL + "/x.png", ContentType: "image/png",
	})
	if !errors.Is(err, safefetch.ErrBlockedURL) {
		t.Fatalf("private URL error = %v, want ErrBlockedURL", err)
	}
	if privateHits.Load() != 0 {
		t.Fatal("private URL was dialed")
	}
}

func seedTestImages(t *testing.T, store *ImageStore, conv model.Conversation, entries []imageEntry, files map[string][]byte) {
	t.Helper()
	imagesDir := filepath.Join(store.ChatDir(conv), "images")
	for name, data := range files {
		writeTestFile(t, filepath.Join(imagesDir, name), data, 0o640)
	}
	data, err := json.Marshal(&imageIndex{Version: 1, Images: entries})
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(imagesDir, "index.json"), data, 0o640)
}

func TestImageStorePruneAllAgeAndBytes(t *testing.T) {
	now := time.Now().UTC()
	t.Run("age", func(t *testing.T) {
		store := NewImageStore(t.TempDir(), config.ImagesConfig{MaxBytes: 1 << 20, MaxBytesPerChat: 1 << 20, MaxAgeDays: 30},
			&safefetch.Client{AllowPrivate: true}, testLogger())
		conv := testConv()
		oldAt := now.Add(-40 * 24 * time.Hour).Format(time.RFC3339Nano)
		newAt := now.Add(-time.Hour).Format(time.RFC3339Nano)
		seedTestImages(t, store, conv, []imageEntry{
			{Ref: "images/000001-old.png", Bytes: 60, At: oldAt, Seq: 1},
			{Ref: "images/000002-new.png", Bytes: 60, At: newAt, Seq: 2},
		}, map[string][]byte{"000001-old.png": make([]byte, 60), "000002-new.png": make([]byte, 60)})
		if err := store.PruneAll(context.Background()); err != nil {
			t.Fatal(err)
		}
		imagesDir := filepath.Join(store.ChatDir(conv), "images")
		if _, err := os.Stat(filepath.Join(imagesDir, "000001-old.png")); !os.IsNotExist(err) {
			t.Fatalf("old image still exists: %v", err)
		}
		if _, err := os.Stat(filepath.Join(imagesDir, "000002-new.png")); err != nil {
			t.Fatalf("new image was removed: %v", err)
		}
		idxData := mustReadFile(t, filepath.Join(imagesDir, "index.json"))
		var idx imageIndex
		if err := json.Unmarshal(idxData, &idx); err != nil {
			t.Fatal(err)
		}
		if len(idx.Images) != 2 || !idx.Images[0].Pruned || idx.Images[0].PrunedAt == "" || idx.Images[1].Pruned {
			t.Fatalf("index after age prune = %+v", idx.Images)
		}
		logData := string(mustReadFile(t, filepath.Join(imagesDir, "pruned.jsonl")))
		if !strings.Contains(logData, "images/000001-old.png") {
			t.Fatalf("pruned.jsonl = %q", logData)
		}
	})
	t.Run("bytes", func(t *testing.T) {
		store := NewImageStore(t.TempDir(), config.ImagesConfig{MaxBytes: 1 << 20, MaxBytesPerChat: 130, MaxAgeDays: 30},
			&safefetch.Client{AllowPrivate: true}, testLogger())
		conv := testConv()
		entries := []imageEntry{}
		files := map[string][]byte{}
		for i := 1; i <= 3; i++ {
			name := fmt.Sprintf("%06d-img%d.png", i, i)
			entries = append(entries, imageEntry{Ref: "images/" + name, Bytes: 60, At: now.Add(-time.Duration(3-i) * time.Hour).Format(time.RFC3339Nano), Seq: int64(i)})
			files[name] = make([]byte, 60)
		}
		seedTestImages(t, store, conv, entries, files)
		if err := store.PruneAll(context.Background()); err != nil {
			t.Fatal(err)
		}
		imagesDir := filepath.Join(store.ChatDir(conv), "images")
		if _, err := os.Stat(filepath.Join(imagesDir, "000001-img1.png")); !os.IsNotExist(err) {
			t.Fatalf("oldest image should be pruned: %v", err)
		}
		for _, name := range []string{"000002-img2.png", "000003-img3.png"} {
			if _, err := os.Stat(filepath.Join(imagesDir, name)); err != nil {
				t.Fatalf("%s removed unexpectedly: %v", name, err)
			}
		}
	})
}

func TestImageStoreCorruptIndexBackupAndRebuild(t *testing.T) {
	root := t.TempDir()
	store := NewImageStore(root, config.ImagesConfig{MaxBytes: 1 << 20, MaxBytesPerChat: 1 << 25, MaxAgeDays: 30},
		&safefetch.Client{AllowPrivate: true}, testLogger())
	conv := testConv()
	imagesDir := filepath.Join(store.ChatDir(conv), "images")
	writeTestFile(t, filepath.Join(imagesDir, "index.json"), []byte("{ definitely not json"), 0o640)
	first := testPNG(t, 10, 10, 1)
	second := testPNG(t, 12, 12, 2)
	writeTestFile(t, filepath.Join(imagesDir, "000001-aaaaaaaa.png"), first, 0o640)
	writeTestFile(t, filepath.Join(imagesDir, "000002-bbbbbbbb.png"), second, 0o640)
	if err := store.PruneAll(context.Background()); err != nil {
		t.Fatalf("prune corrupt chat: %v", err)
	}
	backups, _ := filepath.Glob(filepath.Join(imagesDir, "index.json.corrupt-*"))
	if len(backups) == 0 {
		t.Fatal("corrupt index was not backed up")
	}
	idxData := mustReadFile(t, filepath.Join(imagesDir, "index.json"))
	var idx imageIndex
	if err := json.Unmarshal(idxData, &idx); err != nil {
		t.Fatalf("rebuilt index invalid: %v", err)
	}
	if idx.Version != 1 || len(idx.Images) != 2 {
		t.Fatalf("rebuilt index = %+v", idx)
	}
	refs := map[string]bool{}
	for _, e := range idx.Images {
		refs[e.Ref] = true
		if e.SHA256 == "" || e.ContentType != "image/png" || e.Width == 0 {
			t.Fatalf("rebuilt entry missing metadata: %+v", e)
		}
	}
	if !refs["images/000001-aaaaaaaa.png"] || !refs["images/000002-bbbbbbbb.png"] {
		t.Fatalf("rebuild lost files: %v", refs)
	}
	// New ingest into the rebuilt index must not drop the recovered entries.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(testPNG(t, 9, 9, 9))
	}))
	defer srv.Close()
	third, err := store.Ingest(context.Background(), conv, 3, "m3", model.Attachment{
		URL: srv.URL + "/third.png", ContentType: "image/png",
	})
	if err != nil {
		t.Fatal(err)
	}
	idxData = mustReadFile(t, filepath.Join(imagesDir, "index.json"))
	if err := json.Unmarshal(idxData, &idx); err != nil {
		t.Fatal(err)
	}
	if len(idx.Images) != 3 {
		t.Fatalf("index after new ingest has %d entries, want 3", len(idx.Images))
	}
	if third == nil || !strings.HasSuffix(third.Ref, ".png") {
		t.Fatalf("third ingest = %+v", third)
	}
	for _, name := range []string{"000001-aaaaaaaa.png", "000002-bbbbbbbb.png"} {
		if _, err := os.Stat(filepath.Join(imagesDir, name)); err != nil {
			t.Fatalf("recovered file removed: %v", err)
		}
	}
}

func TestImageStoreNonImageAttachmentAndEmptyBody(t *testing.T) {
	root := t.TempDir()
	store := NewImageStore(root, config.ImagesConfig{MaxBytes: 1 << 20, MaxBytesPerChat: 1 << 20, MaxAgeDays: 30},
		&safefetch.Client{AllowPrivate: true}, testLogger())
	conv := testConv()
	stored, err := store.Ingest(context.Background(), conv, 1, "m", model.Attachment{
		URL: "https://example.test/a.pdf", ContentType: "application/pdf", Filename: "a.pdf",
	})
	if err != nil || stored != nil {
		t.Fatalf("non-image = %+v, %v; want nil,nil", stored, err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("<html>error</html>"))
	}))
	defer srv.Close()
	_, err = store.Ingest(context.Background(), conv, 2, "m", model.Attachment{
		URL: srv.URL + "/fake.png", ContentType: "image/png",
	})
	if err == nil {
		t.Fatal("HTML bytes with an image content type must be rejected")
	}
}

func TestImageStoreFetchErrorsRedactURLQueries(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	urlWithToken := srv.URL + "/signed.png?token=super-secret-signature&expires=123"
	srv.Close()
	store := NewImageStore(t.TempDir(), config.ImagesConfig{MaxBytes: 1 << 20, MaxBytesPerChat: 1 << 20, MaxAgeDays: 30, DownloadTimeoutMs: 500},
		&safefetch.Client{AllowPrivate: true}, testLogger())
	_, err := store.Ingest(context.Background(), testConv(), 1, "m", model.Attachment{
		URL: urlWithToken, ContentType: "image/png",
	})
	if err == nil {
		t.Fatal("fetch to a closed test server should fail")
	}
	if strings.Contains(err.Error(), "super-secret-signature") || strings.Contains(err.Error(), "token=") {
		t.Fatalf("error leaked the signed URL query: %v", err)
	}
	if !strings.Contains(err.Error(), "download inbound image") {
		t.Fatalf("error lost context: %v", err)
	}
}

func TestImageStoreRunPrunerStopsOnCancel(t *testing.T) {
	store := NewImageStore(t.TempDir(), config.ImagesConfig{
		MaxBytes: 1 << 20, MaxBytesPerChat: 1 << 20, MaxAgeDays: 30, PruneIntervalMinutes: 5,
	}, &safefetch.Client{AllowPrivate: true}, testLogger())
	if got := store.PruneInterval(); got != 5*time.Minute {
		t.Fatalf("PruneInterval = %s, want 5m", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan struct{})
	go func() {
		store.RunPruner(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("RunPruner did not stop after context cancellation")
	}
}
