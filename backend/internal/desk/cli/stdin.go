package cli

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// StopFlag makes a service end with the program that started it: at the first
// byte on its standard input, or when that closes. The app keeps the other end
// of the pipe and never shares it, so the system closes it however the app
// ends, and nobody has to look for a process by its id or name.
const StopFlag = "stop-with-stdin"

// stopWithin is how long a service has to stop by itself.
const stopWithin = 5 * time.Second

// UntilStdin is ctx until something arrives on the standard input or it closes.
// A process that is still here stopWithin later ends anyway.
func UntilStdin(ctx context.Context) context.Context {
	// When the app is killed the service's output breaks too: a line of log must
	// then be lost, not end the process halfway (SIGPIPE).
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	ctx, stop := context.WithCancel(ctx)
	go func() {
		_, _ = os.Stdin.Read(make([]byte, 1))
		stop()
		time.Sleep(stopWithin)
		os.Exit(1)
	}()
	return ctx
}
