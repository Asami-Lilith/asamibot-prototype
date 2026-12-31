//go:build !unix

package external

import "errors"

// processAlive is only meaningful on the Unix test hosts targeted by the
// project (Linux and macOS). Elsewhere liveness assertions are skipped.
func processAlive(pid int) bool { return false }

func killProcess(pid int) error {
	return errors.New("killing processes is not supported on this platform")
}
