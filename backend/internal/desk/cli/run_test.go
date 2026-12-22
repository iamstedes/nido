//go:build linux || darwin

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk"
	"github.com/iamstedes/nido/backend/internal/desk/api"
	deskrun "github.com/iamstedes/nido/backend/internal/desk/run"
)

// lockedBuf collects a run's terminal output.
type lockedBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

type testRun struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser
	out   *lockedBuf
	file  string
	done  chan error
}

func waitUntil(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out: %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func fileText(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

// TestRunSendsToItsOwnSession is the whole path on this machine: two
// `agentctl run fakeclaude` (a real pseudo-terminal each), their
// SessionStart through `agentctl hook claude`, a daemon desk on a unix
// socket, POST /desk/v1/nodes/{id}/text: each message reaches its own
// session, once, and only it; after the runs end, send is false again and
// the sockets are gone.
func TestRunSendsToItsOwnSession(t *testing.T) {
	if testing.Short() {
		t.Skip("builds agentctl")
	}
	home, err := os.MkdirTemp("", "dkrun")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	t.Setenv("AGENTSTERM_HOME", home)
	t.Setenv(deskrun.EnvRun, "")

	bin := filepath.Join(home, "bin")
	build := func(out, pkg string) {
		cmd := exec.Command("go", "build", "-o", filepath.Join(bin, out), pkg)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", pkg, err, b)
		}
	}
	build("agentctl", "../../../cmd/nido/agentctl")
	build("fakeclaude", "./testdata/fakeclaude")
	agentctl, fake := filepath.Join(bin, "agentctl"), filepath.Join(bin, "fakeclaude")

	// the daemon's desk, as serve mounts it, on its unix socket
	d := desk.New(desk.Options{Version: "test", Runs: desk.DialRun})
	stop := make(chan struct{})
	defer close(stop)
	go d.Run(stop)
	sock := Socket()
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: d.Handler(nil)}
	go srv.Serve(ln)
	defer srv.Close()
	client := &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", sock)
		}}}

	sendable := func(key string) bool {
		for _, s := range d.Tree().Sessions {
			if s.Key == key {
				return s.Capabilities.Send
			}
		}
		return false
	}
	send := func(node, text string) api.TextResult {
		t.Helper()
		b, _ := json.Marshal(api.TextRequest{Text: text, Submit: true})
		resp, err := client.Post("http://agentd/desk/v1/nodes/"+node+"/text", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var r api.TextResult
		if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&r) != nil {
			t.Fatalf("text to %s: %d", node, resp.StatusCode)
		}
		return r
	}

	start := func(sid string) *testRun {
		r := &testRun{out: &lockedBuf{}, file: filepath.Join(home, sid+".typed"), done: make(chan error, 1)}
		r.cmd = exec.Command(agentctl, "run", fake, sid, r.file, agentctl, sock)
		r.cmd.Stdout, r.cmd.Stderr = r.out, r.out
		if sid == "sess-a" && runtime.GOOS != "windows" {
			r.cmd.Env = append(os.Environ(), "FAKECLAUDE_NESTED=sess-nested")
		}
		r.stdin, _ = r.cmd.StdinPipe()
		if err := r.cmd.Start(); err != nil {
			t.Fatal(err)
		}
		go func() { r.done <- r.cmd.Wait() }()
		t.Cleanup(func() { r.cmd.Process.Kill() })
		return r
	}
	a, b := start("sess-a"), start("sess-b")
	waitUntil(t, "both runs hooked and linked", func() bool {
		return strings.Contains(a.out.String(), "hooked") && strings.Contains(b.out.String(), "hooked") &&
			sendable("claude:sess-a") && sendable("claude:sess-b")
	})
	runs, _ := filepath.Glob(filepath.Join(deskrun.Dir(), "*.sock"))
	if len(runs) != 2 {
		t.Fatalf("run sockets: %v", runs)
	}
	for _, p := range runs {
		if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
			t.Errorf("%s: mode %v", p, fi.Mode().Perm())
		}
	}

	// A started a second Claude inside itself (it inherits the run id): its
	// SessionStart must not take A's run, or a message to it would be typed
	// into A.
	if runtime.GOOS != "windows" {
		waitUntil(t, "the nested session shows", func() bool { return len(d.Tree().Sessions) == 3 })
		if r := send("claude:sess-nested", "non deve arrivare"); r.Status != "fallback" || sendable("claude:sess-nested") {
			t.Fatalf("send to the nested session: %+v", r)
		}
		if !sendable("claude:sess-a") {
			t.Fatal("the nested session took A's run")
		}
	}

	// the daemon restarts: the new one asks the open runs for their session
	// and sends to them again only after that session's next turn
	d2 := desk.New(desk.Options{Version: "test", Runs: desk.DialRun, ListRuns: deskrun.List})
	stop2 := make(chan struct{})
	defer close(stop2)
	go d2.Run(stop2)
	event := func(name, sid string) {
		d2.Apply(desk.Event{Harness: api.HarnessClaude, Name: name, SessionID: sid, Cwd: home})
	}
	block := func(key string) string {
		for _, s := range d2.Tree().Sessions {
			if s.Key == key {
				return s.Capabilities.SendBlock
			}
		}
		return "no session"
	}
	// PreToolUse says nothing about an open dialog: the session stays held back
	event("PreToolUse", "sess-a")
	waitUntil(t, "A recovered", func() bool { return block("claude:sess-a") == api.BlockRestarted })
	event("Stop", "sess-a")
	waitUntil(t, "A sendable on the new daemon", func() bool { return block("claude:sess-a") == "" })
	event("PreToolUse", "sess-b")
	waitUntil(t, "B recovered, not yet confirmed", func() bool { return block("claude:sess-b") == api.BlockRestarted })

	// the person types in run A: it reaches A's program as before
	a.stdin.Write([]byte("abc"))
	waitUntil(t, "keys reach run A", func() bool { return fileText(a.file) == "abc" })

	if r := send("claude:sess-a", "aggiungi il test\nper il logout"); r.Status != "sent" {
		t.Fatalf("send to A: %+v", r)
	}
	wantA := "abc\x1b[200~aggiungi il test\nper il logout\x1b[201~\r"
	waitUntil(t, "the message reaches A", func() bool { return fileText(a.file) == wantA })
	if r := send("claude:sess-b", "solo per B"); r.Status != "sent" {
		t.Fatalf("send to B: %+v", r)
	}
	wantB := "\x1b[200~solo per B\x1b[201~\r"
	waitUntil(t, "the message reaches B", func() bool { return fileText(b.file) == wantB })
	time.Sleep(200 * time.Millisecond) // anything extra would have arrived by now
	if got := fileText(a.file); got != wantA {
		t.Fatalf("run A typed %q, want %q (once, and nothing of B's)", got, wantA)
	}
	if got := fileText(b.file); got != wantB {
		t.Fatalf("run B typed %q, want %q", got, wantB)
	}
	// an escape in the text is refused before it reaches any terminal
	if r := send("claude:sess-a", "rosso \x1b[31m"); r.Status != "fallback" {
		t.Fatalf("escape: %+v", r)
	}

	// run A ends (exit 3): its socket goes, send turns false, text falls back
	a.stdin.Write([]byte{0x1d})
	select {
	case err := <-a.done:
		if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 3 {
			t.Fatalf("run A exit: %v; want code 3\n%s", err, a.out.String())
		}
	case <-time.After(15 * time.Second):
		t.Fatal("run A didn't end")
	}
	waitUntil(t, "A no longer sendable", func() bool { return !sendable("claude:sess-a") })
	if r := send("claude:sess-a", "dopo la fine"); r.Status != "fallback" {
		t.Fatalf("send after the end: %+v", r)
	}
	if !sendable("claude:sess-b") {
		t.Fatal("B lost send when A ended")
	}
	runs, _ = filepath.Glob(filepath.Join(deskrun.Dir(), "*.sock"))
	if len(runs) != 1 {
		t.Fatalf("run sockets after A ended: %v", runs)
	}
	if got := fileText(a.file); got != wantA {
		t.Fatalf("run A typed %q after its end", got)
	}

	b.stdin.Write([]byte{0x1d})
	<-b.done
	waitUntil(t, "B no longer sendable", func() bool { return !sendable("claude:sess-b") })
	runs, _ = filepath.Glob(filepath.Join(deskrun.Dir(), "*.sock"))
	if len(runs) != 0 {
		t.Fatalf("run sockets left: %v", runs)
	}
}
