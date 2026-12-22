//go:build !windows

package run

import (
	"fmt"
	"os"
	"syscall"
)

const isWindows = false

// CheckSocket refuses a socket that isn't this user's own and private: the
// daemon types the person's words into whatever answers there.
func CheckSocket(path string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return ErrGone
	}
	if fi.Mode()&os.ModeSocket == 0 {
		return fmt.Errorf("%s is not a socket", path)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("%s is open to other users (%v)", path, fi.Mode().Perm())
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || int(st.Uid) != os.Getuid() {
		return fmt.Errorf("%s belongs to another user", path)
	}
	return nil
}
