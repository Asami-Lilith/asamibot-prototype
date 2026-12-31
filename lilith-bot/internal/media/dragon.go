package media

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"lilith-bot/internal/config"
)

//go:embed data/dragon-gen.py
var DragonScript []byte

// WriteDragonScript materializes the embedded script at dst with executable
// permissions. Deployment can point dragon.scriptPath at that copy.
func WriteDragonScript(dst string) error {
	if strings.TrimSpace(dst) == "" {
		return errors.New("dragon script destination is empty")
	}
	return atomicWriteFile(dst, DragonScript, 0o755)
}

const (
	defaultDragonTimeoutMs = 20000
	dragonCaptureMax       = 256 * 1024
	dragonStderrErrorTail  = 400
)

// Dragon bridges the external DragonCanFly Python package. It only runs one
// script with a minimal environment; credentials from the service process are
// never inherited.
type Dragon struct {
	cfg     config.DragonConfig
	botRoot string
	log     *slog.Logger
	timeout time.Duration
}

// NewDragon resolves paths and builds the bridge. Missing scripts/python/package
// produce Available() == false and a Render error instead of a construction
// failure, so startup does not crash for an optional extension.
func NewDragon(cfg config.DragonConfig, botRoot string, log *slog.Logger) (*Dragon, error) {
	if strings.TrimSpace(botRoot) == "" {
		return nil, errors.New("new dragon: empty bot root")
	}
	root, err := filepath.Abs(botRoot)
	if err != nil {
		return nil, fmt.Errorf("resolve dragon bot root: %w", err)
	}
	d := &Dragon{cfg: cfg, botRoot: root, log: loggerOr(log)}
	d.cfg.ScriptPath = expandHome(strings.TrimSpace(cfg.ScriptPath))
	d.cfg.PackageSrc = expandHome(strings.TrimSpace(cfg.PackageSrc))
	d.cfg.DataDir = expandHome(strings.TrimSpace(cfg.DataDir))
	d.cfg.PythonPath = strings.TrimSpace(cfg.PythonPath)
	if d.cfg.PythonPath == "" {
		d.cfg.PythonPath = "python3"
	}
	timeoutMs := intOrDefault(cfg.TimeoutMs, defaultDragonTimeoutMs)
	d.timeout = time.Duration(timeoutMs) * time.Millisecond
	return d, nil
}

// Available reports whether the configured script, Python executable and
// optional package source exist. The caller still honours dragon.enabled.
func (d *Dragon) Available() bool {
	if d == nil || d.cfg.ScriptPath == "" {
		return false
	}
	info, err := os.Stat(d.cfg.ScriptPath)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	if d.cfg.PackageSrc != "" {
		if info, err := os.Stat(d.cfg.PackageSrc); err != nil || !info.IsDir() {
			return false
		}
	}
	if _, err := exec.LookPath(d.cfg.PythonPath); err != nil {
		return false
	}
	return true
}

// Dir returns <botRoot>/tmp/dragon, where generated images are written.
func (d *Dragon) Dir() string {
	if d == nil {
		return ""
	}
	return filepath.Join(d.botRoot, "tmp", "dragon")
}

// Render runs `python scriptPath text --out-dir ... [--data-dir ...]`, parses
// the last stdout line as {"path": "..."} and verifies the real output path is
// inside botRoot.
func (d *Dragon) Render(ctx context.Context, text string) (string, error) {
	if d == nil {
		return "", errors.New("dragon is nil")
	}
	if !d.Available() {
		return "", errors.New("dragon generator unavailable (check scriptPath, pythonPath and packageSrc)")
	}
	ctx = ctxOrBackground(ctx)
	outDir := d.Dir()
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", fmt.Errorf("create dragon output directory: %w", err)
	}
	args := []string{d.cfg.ScriptPath, text, "--out-dir", outDir}
	if d.cfg.DataDir != "" {
		args = append(args, "--data-dir", d.cfg.DataDir)
	}
	runCtx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, d.cfg.PythonPath, args...)
	cmd.Env = dragonEnv(d.cfg.PackageSrc)
	cmd.Dir = d.botRoot
	cmd.WaitDelay = 1 * time.Second
	stdout := &tailWriter{max: dragonCaptureMax}
	stderr := &tailWriter{max: dragonCaptureMax}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	err := cmd.Run()
	if err != nil {
		if runCtx.Err() != nil {
			if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
				return "", fmt.Errorf("dragon generator timed out after %s", d.timeout)
			}
			return "", fmt.Errorf("dragon generator canceled: %w", runCtx.Err())
		}
		if errors.Is(err, exec.ErrWaitDelay) {
			return "", errors.New("dragon generator left a child holding its output")
		}
		msg := tailRunes(strings.TrimSpace(stderr.String()), dragonStderrErrorTail)
		if msg == "" {
			msg = "no stderr"
		}
		return "", fmt.Errorf("dragon generator failed: %s", msg)
	}
	out := strings.TrimSpace(stdout.String())
	lastLine := out
	if idx := strings.LastIndexByte(out, '\n'); idx >= 0 {
		lastLine = strings.TrimSpace(out[idx+1:])
	}
	var parsed struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal([]byte(lastLine), &parsed); err != nil || parsed.Path == "" {
		return "", fmt.Errorf("dragon generator returned unexpected output: %s", tailRunes(lastLine, 200))
	}
	candidate := parsed.Path
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(d.botRoot, candidate)
	}
	realRoot, err := filepath.EvalSymlinks(d.botRoot)
	if err != nil {
		return "", fmt.Errorf("resolve dragon bot root: %w", err)
	}
	realPath, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", fmt.Errorf("dragon output path is not readable: %w", err)
	}
	if !withinDir(realRoot, realPath) {
		return "", errors.New("dragon output path escapes the bot workspace")
	}
	info, err := os.Stat(realPath)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("dragon output path is not a regular file")
	}
	return realPath, nil
}

func dragonEnv(packageSrc string) []string {
	pathValue := os.Getenv("PATH")
	if pathValue == "" {
		pathValue = "/usr/local/bin:/usr/bin:/bin"
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = os.Getenv("HOME")
	}
	lang := os.Getenv("LANG")
	if lang == "" {
		lang = "C.UTF-8"
	}
	env := []string{
		"PATH=" + pathValue,
		"HOME=" + home,
		"LANG=" + lang,
	}
	if packageSrc != "" {
		env = append(env, "PYTHONPATH="+packageSrc)
	}
	if runtime.GOOS == "windows" {
		if sysRoot := os.Getenv("SystemRoot"); sysRoot != "" {
			env = append(env, "SystemRoot="+sysRoot)
		}
	}
	return env
}

// tailWriter keeps the last max bytes, which is enough to read the final JSON
// line and a bounded stderr tail without unbounded memory use.
type tailWriter struct {
	max int
	buf []byte
}

func (w *tailWriter) Write(p []byte) (int, error) {
	if w.max <= 0 {
		w.max = 64 * 1024
	}
	w.buf = append(w.buf, p...)
	if len(w.buf) > w.max {
		w.buf = append([]byte(nil), w.buf[len(w.buf)-w.max:]...)
	}
	return len(p), nil
}

func (w *tailWriter) String() string { return string(w.buf) }
