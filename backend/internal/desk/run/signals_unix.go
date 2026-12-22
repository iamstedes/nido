//go:build !windows

package run

import (
	"os"
	"os/signal"
	"syscall"

	"github.com/iamstedes/nido/backend/internal/desk/pty"
)

// forwardSignals passes the signals sent to agentctl (a closed terminal,
// kill, Ctrl+C when stdin is no terminal) on to the program, which ends
// on its own; agentctl then restores the terminal and exits with its code.
func forwardSignals(p *pty.Proc) (stop func()) {
	c := make(chan os.Signal, 4)
	signal.Notify(c, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			case s := <-c:
				_ = p.Signal(s)
			}
		}
	}()
	return func() { signal.Stop(c); close(done) }
}
