//go:build !windows

package lockfile

import (
	"errors"
	"syscall"
)

// pidAlive reports whether pid is a currently-running process: signal 0
// performs error checking without delivering a signal — nil means the
// process exists and we may signal it, EPERM means it exists but belongs to
// another user. Both mean alive.
func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	if err == nil {
		return true
	}
	return errors.Is(err, syscall.EPERM)
}
