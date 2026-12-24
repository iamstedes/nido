package cli

// agentctl desk-mock: a fake /desk/v1 daemon for building the desktop app
// and the voice layer (internal/desk/mock, docs/desk-protocol.md).

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/home"
	"github.com/iamstedes/nido/backend/internal/desk/mock"
)

func defaultMockSocket() string {
	return filepath.Join(os.TempDir(), "nido-mock.sock")
}

func deskMock(args []string) int {
	fs := flag.NewFlagSet("desk-mock", flag.ContinueOnError)
	sock := fs.String("socket", defaultMockSocket(), "unix socket to serve /desk/v1 on (\"\" for none)")
	addr := fs.String("addr", "127.0.0.1:7351", "loopback address to serve it on too (\"\" for none)")
	speed := fs.Float64("speed", 1, "scenario speed (2: twice as fast)")
	silentRun := fs.Bool("silent-run", false, "list a run that started 20 s ago and has not reported (pendingRuns)")
	noCodex := fs.Bool("no-codex", false, "report Codex as not found on this computer (Server.agents)")
	claudeVersion := fs.String("claude-version", "", "the Claude Code version to report as installed (default: a tried one; try 2.2.0 for an untried one)")
	question := fs.Bool("question", false, "add a terminal session with a question that stays open")
	loop := fs.Bool("loop", false, "add a terminal session that goes in circles: the same command keeps failing (Node.repeat)")
	edit := fs.Bool("edit", false, "add a terminal session that asks to edit a file, with its change (PermissionRequest.change)")
	closedError := fs.Bool("closed-error", false, "add a session that closed on an error nobody has read yet")
	noHooks := fs.Bool("no-hooks", false, "start with no hooks installed; POST /hooks/v1/install flips it (writes nothing)")
	brokenHooks := fs.String("broken-hooks", "", "start with Claude's hooks broken, for the app's diagnosis: "+strings.Join(mock.BrokenHooksKinds, ", ")+" (writes nothing)")
	focusPID := fs.Int("focus-pid", mock.FocusPIDFromEnv(), "a real process to put at the head of the terminal sessions' focus target (also "+mock.FocusPIDEnv+")")
	withStdin := fs.Bool(StopFlag, false, "stop when something arrives on the standard input, or it closes (the app's demo ends with the app)")
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, "agentctl desk-mock [--socket PATH] [--addr 127.0.0.1:7351] [--speed 1] [--focus-pid PID] [--silent-run] [--no-codex] [--claude-version V] [--no-hooks] [--broken-hooks KIND] [--question] [--edit] [--loop] [--closed-error] [--"+StopFlag+"]\n"+
			"  a fake Nidō daemon: a looping scenario on the /desk/v1 API\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *brokenHooks != "" && !slices.Contains(mock.BrokenHooksKinds, *brokenHooks) {
		fs.Usage()
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if *withStdin {
		ctx = UntilStdin(ctx)
	}
	if err := runDeskMock(ctx, *sock, *addr, *speed, *focusPID, *silentRun, *noCodex, *noHooks, *question, *edit, *loop, *closedError, *claudeVersion, *brokenHooks); err != nil {
		fmt.Fprintln(os.Stderr, "agentctl desk-mock:", err)
		return 1
	}
	return 0
}

func runDeskMock(ctx context.Context, sock, addr string, speed float64, focusPID int, silentRun, noCodex, noHooks, question, edit, loop, closedError bool, claudeVersion, brokenHooks string) error {
	if sock == "" && addr == "" {
		return errors.New("give --socket, --addr or both")
	}
	m := mock.New(time.Now(), speed)
	m.FocusPID = focusPID
	m.SilentRun = silentRun
	m.NoCodex = noCodex
	m.ClaudeVersion = claudeVersion
	m.HooksMissing = noHooks
	m.BrokenHooks = brokenHooks
	if question {
		m.AddQuestion()
	}
	if edit {
		m.AddEdit()
	}
	if loop {
		m.AddLoop()
	}
	if closedError {
		m.AddClosedError()
	}
	stop := make(chan struct{})
	go m.Run(stop)
	srv := &http.Server{Handler: m.Handler(), ReadHeaderTimeout: 5 * time.Second}
	errc := make(chan error, 2)
	if sock != "" {
		if c, err := home.Dial(ctx, sock, time.Second); err == nil {
			c.Close()
			return fmt.Errorf("something already answers on %s", sock)
		}
		_ = os.Remove(sock) // a socket left by an earlier run
		ln, err := net.Listen("unix", sock)
		if err != nil {
			return err
		}
		defer ln.Close() // removes the socket, once: never the one of a later run
		fmt.Printf("desk-mock on unix socket %s\n", sock)
		go func() { errc <- srv.Serve(ln) }()
	}
	if addr != "" {
		host, _, err := net.SplitHostPort(addr)
		if ip := net.ParseIP(host); err != nil || ip == nil || !ip.IsLoopback() {
			return errors.New("--addr must be a loopback address (127.0.0.1:PORT)")
		}
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			return err
		}
		fmt.Printf("desk-mock on http://%s/desk/v1/tree\n", addr)
		go func() { errc <- srv.Serve(ln) }()
	}
	select {
	case <-ctx.Done():
	case err := <-errc:
		close(stop)
		return err
	}
	close(stop)
	return srv.Close()
}
