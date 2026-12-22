//go:build !windows

package run

import (
	"fmt"
	"io"
	"os"
	"syscall"
)

// direct runs the program in place of agentctl: same pipes, same signals,
// same exit code, as if it had been typed.
func direct(path string, args []string, _, _ *os.File, stderr io.Writer) int {
	err := syscall.Exec(path, args, withoutRun(os.Environ()))
	fmt.Fprintf(stderr, "agentctl run: %v\n", err)
	return 1
}
