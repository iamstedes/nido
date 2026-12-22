//go:build windows

package run

import (
	"os"
	"path/filepath"
	"strings"
)

const isWindows = true

// CheckSocket on Windows: the socket must exist inside this user's data
// folder or temp folder, which Windows keeps private to the user (the
// same trust as the daemon's own socket, internal/paths). File modes mean
// nothing there and the stdlib can't read ACLs.
func CheckSocket(path string) error {
	if _, err := os.Lstat(path); err != nil {
		return ErrGone
	}
	clean := strings.ToLower(filepath.Clean(path))
	for _, dir := range []string{Dir(), os.TempDir()} {
		if strings.HasPrefix(clean, strings.ToLower(filepath.Clean(dir))+string(filepath.Separator)) {
			return nil
		}
	}
	return ErrGone
}
