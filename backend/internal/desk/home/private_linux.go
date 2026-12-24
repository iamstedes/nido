package home

import (
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

// runtimeFolders holds a private folder for each user who is logged in, made
// by the system (tests replace it).
var runtimeFolders = "/run/user"

// privateTemp is a short folder only this user can enter, for the sockets that
// don't fit in the data folder. It goes by the user's number and not by
// $XDG_RUNTIME_DIR: a hook may run without the variable, and must find the same
// folder as the service. Where the system has none (a container, for example)
// it is the temporary folder, and dialing checks whose the socket is.
func privateTemp() string {
	dir := filepath.Join(runtimeFolders, strconv.Itoa(os.Getuid()))
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() || fi.Mode().Perm() != 0o700 {
		return os.TempDir()
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); !ok || int(st.Uid) != uid() {
		return os.TempDir()
	}
	return dir
}
