//go:build windows

package run

import (
	"os"
	"os/signal"

	"github.com/iamstedes/nido/backend/internal/desk/pty"
)

// forwardSignals on Windows: in raw mode Ctrl+C reaches the program as a
// key. A Ctrl+Break or a closed window ends agentctl: the program is ended
// too, so it doesn't outlive its terminal.
func forwardSignals(p *pty.Proc) (stop func()) {
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt)
	done := make(chan struct{})
	go func() {
		select {
		case <-done:
		case <-c:
			_ = p.Signal(os.Kill)
		}
	}()
	return func() { signal.Stop(c); close(done) }
}
