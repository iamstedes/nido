//go:build !windows

package inbox

import (
	"errors"
	"io"
	"net"
	"os"
	"syscall"
	"time"
)

// sessionOpen: here a session is taken as open only with its socket: a file
// left behind would otherwise name whatever process has its pid now.
func sessionOpen(pid int, sock string, _ int64) bool { return usable(pid, sock) }

// usable: the process lives and sock is a socket of this user's.
func usable(pid int, sock string) bool {
	if err := syscall.Kill(pid, 0); err != nil && !errors.Is(err, syscall.EPERM) {
		return false
	}
	fi, err := os.Lstat(sock)
	if err != nil || fi.Mode()&os.ModeSocket == 0 {
		return false
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Getuid()
}

// tokenRequired: here the socket needs no key, only the user's own file.
const tokenRequired = false

// dialInbox opens the unix socket at path.
func dialInbox(path string, timeout time.Duration) (io.WriteCloser, error) {
	c, err := net.DialTimeout("unix", path, timeout)
	if err != nil {
		return nil, err
	}
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	return c, nil
}
