package app

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// fileLock is a per-bot single-instance lock. The kernel releases it even if
// the process crashes; a second process trying to consume the same bot exits
// early instead of double-replying.
type fileLock struct {
	path string
	f    *os.File
}

func acquireLock(botRoot string) (*fileLock, error) {
	if err := os.MkdirAll(botRoot, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(botRoot, "LOCK")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("bot is already running (lock %s): %w", path, err)
	}
	_, _ = f.WriteString(fmt.Sprintf("%d\n", os.Getpid()))
	return &fileLock{path: path, f: f}, nil
}

func (l *fileLock) Release() {
	if l == nil || l.f == nil {
		return
	}
	_ = unix.Flock(int(l.f.Fd()), unix.LOCK_UN)
	_ = l.f.Close()
}
