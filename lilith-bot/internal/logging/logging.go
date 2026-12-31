// Package logging builds the structured, redacting logger used by the
// service. Hot paths use slog attributes, never fmt.Sprintf.
package logging

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"lilith-bot/internal/config"
)

// RotatingWriter is a size-based rotating file writer (no external deps).
type RotatingWriter struct {
	path       string
	maxBytes   int64
	maxBackups int
	mu         sync.Mutex
	f          *os.File
	size       int64
}

func NewRotatingWriter(path string, maxBytes int64, maxBackups int) (*RotatingWriter, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if maxBytes <= 0 {
		maxBytes = 32 * 1024 * 1024
	}
	if maxBackups <= 0 {
		maxBackups = 5
	}
	return &RotatingWriter{path: path, maxBytes: maxBytes, maxBackups: maxBackups, f: f, size: st.Size()}, nil
}

func (w *RotatingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		return 0, os.ErrClosed
	}
	if w.size+int64(len(p)) > w.maxBytes {
		if err := w.rotateLocked(); err != nil {
			return 0, err
		}
	}
	n, err := w.f.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *RotatingWriter) rotateLocked() error {
	if err := w.f.Close(); err != nil {
		return err
	}
	for i := w.maxBackups - 1; i >= 1; i-- {
		old := fmt.Sprintf("%s.%d", w.path, i)
		next := fmt.Sprintf("%s.%d", w.path, i+1)
		_ = os.Rename(old, next)
	}
	_ = os.Rename(w.path, w.path+".1")
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	w.f = f
	w.size = 0
	return nil
}

func (w *RotatingWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		return nil
	}
	err := w.f.Close()
	w.f = nil
	return err
}

// AsyncWriter buffers log lines so a slow disk never stalls the hot path.
// Lines are dropped (and counted) when the queue is full; operators size the
// queue via logging.queueSize.
type AsyncWriter struct {
	dst       io.Writer
	ch        chan []byte
	done      chan struct{}
	dropped   atomic.Int64
	closeOnce sync.Once
}

func NewAsyncWriter(dst io.Writer, queueSize int) *AsyncWriter {
	if queueSize <= 0 {
		queueSize = 8192
	}
	a := &AsyncWriter{dst: dst, ch: make(chan []byte, queueSize), done: make(chan struct{})}
	go a.loop()
	return a
}

func (a *AsyncWriter) loop() {
	defer close(a.done)
	// Batch whatever is queued to reduce syscalls.
	for line := range a.ch {
		buf := make([]byte, 0, 4096)
		buf = append(buf, line...)
		for len(buf) < 64*1024 {
			select {
			case more, ok := <-a.ch:
				if !ok {
					_, _ = a.dst.Write(buf)
					return
				}
				buf = append(buf, more...)
			default:
				_, _ = a.dst.Write(buf)
				goto next
			}
		}
		_, _ = a.dst.Write(buf)
	next:
	}
}

func (a *AsyncWriter) Write(p []byte) (int, error) {
	cp := append([]byte(nil), p...)
	select {
	case a.ch <- cp:
	default:
		a.dropped.Add(1)
	}
	return len(p), nil
}

func (a *AsyncWriter) Dropped() int64 { return a.dropped.Load() }

func (a *AsyncWriter) Close() error {
	a.closeOnce.Do(func() { close(a.ch) })
	<-a.done
	return nil
}

var sensitiveKeys = map[string]bool{
	"secret": true, "token": true, "access_token": true, "authorization": true,
	"api_key": true, "apikey": true, "apiKey": true, "password": true, "cookie": true,
	"x-opencode-session": true, "qq_secret": true, "clientSecret": true,
}

var contentKeys = map[string]bool{
	"content": true, "text": true, "message": true, "prompt": true, "completion": true,
}

func replaceAttr(cfg config.LoggingConfig) func([]string, slog.Attr) slog.Attr {
	maxChars := cfg.MaxLineChars
	if maxChars <= 0 {
		maxChars = 4000
	}
	return func(groups []string, a slog.Attr) slog.Attr {
		// time formatting: keep RFC3339 with milliseconds.
		if a.Key == slog.TimeKey && len(groups) == 0 {
			if t, ok := a.Value.Any().(time.Time); ok {
				a.Value = slog.StringValue(t.Format("2006-01-02T15:04:05.000Z07:00"))
			}
			return a
		}
		if sensitiveKeys[a.Key] {
			return slog.String(a.Key, "[REDACTED]")
		}
		if contentKeys[a.Key] && !cfg.LogContent {
			return slog.Attr{}
		}
		if a.Value.Kind() == slog.KindString {
			s := a.Value.String()
			limit := maxChars
			if contentKeys[a.Key] {
				limit = 1000
			}
			if len(s) > limit {
				// Truncate on a rune boundary.
				r := []rune(s)
				if len(r) > limit {
					r = r[:limit]
				}
				a.Value = slog.StringValue(string(r) + "…[truncated]")
			}
		}
		if a.Value.Kind() == slog.KindAny {
			if err, ok := a.Value.Any().(error); ok {
				return slog.String(a.Key, truncate(err.Error(), maxChars))
			}
		}
		return a
	}
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…[truncated]"
}

func parseLevel(s string) slog.Level {
	switch strings.ToLower(s) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// Bundle owns the log sinks.
type Bundle struct {
	Logger  *slog.Logger
	file    *RotatingWriter
	async   *AsyncWriter
	dropped *AsyncWriter
}

func (b *Bundle) Close() error {
	var errs []error
	if b.async != nil {
		errs = append(errs, b.async.Close())
	}
	if b.file != nil {
		errs = append(errs, b.file.Close())
	}
	return errors.Join(errs...)
}

func (b *Bundle) Dropped() int64 {
	if b.async != nil {
		return b.async.Dropped()
	}
	return 0
}

// New builds the service logger. opts is optional.
func New(cfg config.LoggingConfig, opts ...Option) (*Bundle, error) {
	o := options{}
	for _, fn := range opts {
		fn(&o)
	}
	level := parseLevel(cfg.Level)
	filePath := filepath.Join(cfg.Dir, cfg.File)
	rt, err := NewRotatingWriter(filePath, cfg.MaxBytes, cfg.MaxBackups)
	if err != nil {
		return nil, fmt.Errorf("open log file: %w", err)
	}
	b := &Bundle{file: rt}
	var fileOut io.Writer = rt
	if cfg.IsAsync() {
		b.async = NewAsyncWriter(rt, cfg.QueueSize)
		fileOut = b.async
	}
	shared := &slog.HandlerOptions{Level: level, ReplaceAttr: replaceAttr(cfg)}
	fileHandler := slog.NewJSONHandler(fileOut, shared)
	handlers := []slog.Handler{fileHandler}
	if o.disableConsole {
		// tests / embedders opt out by passing WithConsole(false)
	} else if cfg.IsConsole() {
		if strings.EqualFold(cfg.ConsoleFormat, "text") {
			handlers = append(handlers, slog.NewTextHandler(os.Stdout, shared))
		} else {
			handlers = append(handlers, slog.NewJSONHandler(os.Stdout, shared))
		}
	}
	b.Logger = slog.New(newFanoutHandler(handlers))
	return b, nil
}

type options struct {
	disableConsole bool
}

type Option func(*options)

// WithConsole overrides the config console setting (used by tests/doctor).
func WithConsole(enabled bool) Option {
	return func(o *options) { o.disableConsole = !enabled }
}

type fanoutHandler struct {
	handlers []slog.Handler
}

func newFanoutHandler(h []slog.Handler) slog.Handler { return &fanoutHandler{handlers: h} }

func (f *fanoutHandler) Enabled(ctx context.Context, level slog.Level) bool {
	for _, h := range f.handlers {
		if h.Enabled(ctx, level) {
			return true
		}
	}
	return false
}

func (f *fanoutHandler) Handle(ctx context.Context, r slog.Record) error {
	var errs []error
	for _, h := range f.handlers {
		if !h.Enabled(ctx, r.Level) {
			continue
		}
		// Each handler may retain the record; slog.Record is safe to pass by
		// value and handlers clone as needed.
		rc := r.Clone()
		if err := h.Handle(ctx, rc); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (f *fanoutHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := make([]slog.Handler, len(f.handlers))
	for i, h := range f.handlers {
		next[i] = h.WithAttrs(attrs)
	}
	return &fanoutHandler{handlers: next}
}

func (f *fanoutHandler) WithGroup(name string) slog.Handler {
	next := make([]slog.Handler, len(f.handlers))
	for i, h := range f.handlers {
		next[i] = h.WithGroup(name)
	}
	return &fanoutHandler{handlers: next}
}
