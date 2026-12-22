//go:build windows

package launch

import (
	"fmt"
	"os"
)

// checkPrivate on Windows: the file is in the user's data folder, which
// Windows keeps private to the user (internal/paths); file modes mean
// nothing there.
func checkPrivate(p string) error {
	fi, err := os.Lstat(p)
	if err != nil {
		return fmt.Errorf("no such launch (already used, or opened elsewhere)")
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", p)
	}
	return nil
}
