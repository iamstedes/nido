//go:build windows

package cli

import (
	"os"

	"github.com/iamstedes/nido/backend/internal/desk/pty"
)

// launchStreams is the keyboard and screen of a window that open-terminal
// started. In a console of its own (no Windows Terminal) Go has pointed the
// standard streams at NUL, so the session would show nothing and get no
// keys: the window's own console is opened by name instead. When the
// streams already are a console, they are used as they are.
func launchStreams() (in, out *os.File) {
	if pty.IsTerminal(os.Stdin) && pty.IsTerminal(os.Stdout) {
		return os.Stdin, os.Stdout
	}
	ci, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		return os.Stdin, os.Stdout
	}
	co, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		ci.Close()
		return os.Stdin, os.Stdout
	}
	return ci, co
}
