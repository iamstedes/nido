package run

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/agentpath"
	"github.com/iamstedes/nido/backend/internal/desk/pty"
)

// Main runs args (a program and its arguments) in a pseudo-terminal,
// relays this process's terminal to it and serves its socket until it
// ends. It returns the program's exit code. The terminal is always put
// back as it was.
func Main(args []string, stdin, stdout *os.File, stderr io.Writer) int {
	return Run(Options{}, args, stdin, stdout, stderr)
}

// Options are what a caller adds to Main.
type Options struct {
	// Announce is called once, with the run id, when the program has started
	// and the run's socket answers (the deck can dial it). It must not wait:
	// it runs on its own goroutine and its failure changes nothing.
	Announce func(id string)
}

// Run is Main with Options.
func Run(opts Options, args []string, stdin, stdout *os.File, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, Usage)
		return 2
	}
	path, err := agentpath.LookPath(args[0])
	if err != nil {
		fmt.Fprintf(stderr, "agentctl run: %v\n", err)
		return 127
	}
	if headless(args) {
		return direct(path, args, stdin, stdout, stderr)
	}
	id := NewID()
	srv, err := Listen(id)
	if err != nil {
		fmt.Fprintf(stderr, "agentctl run: the deck's socket for this session: %v\n", err)
		return 1
	}
	defer srv.Close()

	cols, rows, ok := pty.Size(stdout)
	if !ok {
		cols, rows, _ = pty.Size(stdin)
	}
	cwd, _ := os.Getwd()
	p, err := pty.Start(pty.Cmd{Path: path, Args: args[1:], Env: withRun(os.Environ(), id),
		Dir: cwd, Cols: cols, Rows: rows})
	if err != nil {
		fmt.Fprintf(stderr, "agentctl run: %v\n", err)
		return 1
	}
	defer p.Close()

	restore := func() {}
	if pty.IsTerminal(stdin) {
		r, err := pty.MakeRaw(stdin, stdout)
		if err != nil {
			fmt.Fprintf(stderr, "agentctl run: raw mode: %v\n", err)
		} else {
			restore = r
		}
	}
	defer restore() // also on a panic below

	term := NewTerminal(p)
	stopResize := pty.OnResize(stdin, stdout, func(c, r int) { _ = p.Resize(c, r) })
	defer stopResize()
	stopSignals := forwardSignals(p)
	defer stopSignals()

	go func() { // the person's keys
		b := make([]byte, 4096)
		for {
			n, err := stdin.Read(b)
			if n > 0 && term.Keys(b[:n]) != nil {
				return
			}
			if err != nil {
				return // stdin closed: the program keeps running
			}
		}
	}()
	outDone := make(chan struct{})
	go func() { // the program's output
		defer close(outDone)
		_, _ = io.Copy(io.MultiWriter(term.Watch(), &runeWriter{w: stdout}), p)
	}()
	go srv.Serve(term, p.Pid())
	if opts.Announce != nil {
		go opts.Announce(id)
	}

	code, err := p.Wait()
	srv.Close() // the deck can't send any more: before the terminal goes
	select {
	case <-outDone:
	case <-time.After(time.Second): // a process left behind holds the terminal
	}
	if err != nil {
		restore()
		fmt.Fprintf(stderr, "agentctl run: %v\n", err)
	}
	return code
}

// headless reports whether args start Claude in print mode (-p): it reads
// no keys, so a message typed into its terminal would be lost while the
// deck said "sent". Such a run is not wrapped.
func headless(args []string) bool {
	name := strings.ToLower(filepath.Base(args[0]))
	if name = strings.TrimSuffix(strings.TrimSuffix(name, ".exe"), ".cmd"); name != "claude" {
		return false
	}
	for _, a := range args[1:] {
		switch a {
		case "--":
			return false
		case "-p", "--print":
			return true
		}
	}
	return false
}

// withoutRun is env without a run id inherited from an enclosing run.
func withoutRun(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if !strings.HasPrefix(kv, EnvRun+"=") {
			out = append(out, kv)
		}
	}
	return out
}

// withRun is env with the run id set (replacing one inherited from an
// enclosing run).
func withRun(env []string, id string) []string {
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if !strings.HasPrefix(kv, EnvRun+"=") {
			out = append(out, kv)
		}
	}
	return append(out, EnvRun+"="+id)
}

// Usage is `agentctl run`'s help.
const Usage = `agentctl run <program> [arguments]
  Starts the program (claude) in this terminal through Nidō: it
  works as usual, and the deck can send it a message you confirmed in the
  app. Use it instead of typing claude:  agentctl run claude --resume
  The deck sends only to the session started here, and only while it runs.
`
