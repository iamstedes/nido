//go:build !windows

package service

import (
	"errors"
	"net"
	"os"
	"syscall"
)

// listenPrivate makes the socket closed to other users from its first
// moment. The mask is the whole process's: nothing else runs yet.
func listenPrivate(path string) (net.Listener, error) {
	before := syscall.Umask(0o177)
	defer syscall.Umask(before)
	return net.Listen("unix", path)
}

// lock takes file for this process; the system lets go of it when the process
// ends, however it ends.
func lock(file string) (unlock func(), err error) {
	f, err := os.OpenFile(file, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			err = ErrRunning
		}
		return nil, err
	}
	return func() { f.Close() }, nil
}
