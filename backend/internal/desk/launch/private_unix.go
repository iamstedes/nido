//go:build !windows

package launch

import (
	"fmt"
	"os"
	"syscall"
)

// checkPrivate refuses a launch file that isn't this user's own, private,
// regular file.
func checkPrivate(p string) error {
	fi, err := os.Lstat(p)
	if err != nil {
		return fmt.Errorf("no such launch (already used, or opened elsewhere)")
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !fi.Mode().IsRegular() || fi.Mode().Perm()&0o077 != 0 || !ok || int(st.Uid) != os.Getuid() {
		return fmt.Errorf("%s is not a private file of yours", p)
	}
	return nil
}
