//go:build !windows

package home

import (
	"fmt"
	"io/fs"
	"os"
	"syscall"
)

// uid is this user (tests replace it).
var uid = os.Getuid

// checkOwner refuses a socket that isn't this user's own. The data folder is
// private, but a socket in the temporary folder sits where other users can
// write too. A link must be this user's as well as what it points to. A path
// where nothing is passes: dialing it says so.
func checkOwner(path string) error {
	for _, look := range []func(string) (fs.FileInfo, error){os.Lstat, os.Stat} {
		fi, err := look(path)
		if err != nil {
			return nil
		}
		if st, ok := fi.Sys().(*syscall.Stat_t); !ok || int(st.Uid) != uid() {
			return fmt.Errorf("%s belongs to another user", path)
		}
	}
	return nil
}
