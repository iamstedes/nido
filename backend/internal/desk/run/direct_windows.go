//go:build windows

package run

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

// direct runs the program on agentctl's own console or pipes, without a
// pseudo-terminal, and returns its exit code.
func direct(path string, args []string, stdin, stdout *os.File, stderr io.Writer) int {
	cmd := exec.Command(path, args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	cmd.Env = withoutRun(os.Environ())
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exit):
		return exit.ExitCode()
	}
	fmt.Fprintf(stderr, "agentctl run: %v\n", err)
	return 1
}
