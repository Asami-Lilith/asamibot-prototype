//go:build unix

package external

import (
	"errors"
	"syscall"
)

// processAlive reports whether pid still exists. Reaped processes and
// zombies that have been waited for return false.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func killProcess(pid int) error {
	if pid <= 0 {
		return errors.New("invalid pid")
	}
	return syscall.Kill(pid, syscall.SIGKILL)
}
