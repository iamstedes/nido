//go:build windows

package desk

import (
	"errors"
	"syscall"
)

const (
	processQueryLimitedInformation               = 0x1000
	stillActive                                  = 259
	errInvalidParameter            syscall.Errno = 87 // no process has this id
)

// processGone reports that no process has this id any more, or that the one
// that had it has exited. Any doubt (access denied, another error) is "still
// there": a live session must not be closed.
func processGone(pid int) bool {
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		return errors.Is(err, errInvalidParameter)
	}
	defer syscall.CloseHandle(h)
	var code uint32
	return syscall.GetExitCodeProcess(h, &code) == nil && code != stillActive
}
