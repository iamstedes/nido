//go:build !windows

package desk

import (
	"errors"
	"syscall"
)

// processGone reports that no process has this id any more. Any doubt (no
// right to signal it, another error) is "still there": a live session must
// not be closed.
func processGone(pid int) bool {
	return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
}
