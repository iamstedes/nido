//go:build !windows

package inbox

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// These tests stand a unix socket in for the named pipe and enforce the rule
// the Windows pipe has (the first line is the session's auth, or the
// connection is closed). They show the deck's logic. They do not show that the
// real pipe of Claude Code on Windows 11 takes the same lines.

// guarded is an inbox that closes a connection whose first line is not the
// auth line with token; what it keeps is the lines after it.
func guarded(t *testing.T, dir, name, token string) (string, <-chan []string, <-chan string) {
	t.Helper()
	sock := filepath.Join(dir, name+".sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	got, refused := make(chan []string, 4), make(chan string, 4)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			r := bufio.NewReader(c)
			first, _ := r.ReadString('\n')
			var a struct{ Type, Token string }
			if json.Unmarshal([]byte(first), &a) != nil || a.Type != "auth" || a.Token != token {
				refused <- strings.TrimSpace(first)
				c.Close()
				continue
			}
			var rest []string
			for {
				line, err := r.ReadString('\n')
				if line != "" {
					rest = append(rest, strings.TrimSpace(line))
				}
				if err != nil {
					break
				}
			}
			c.Close()
			got <- rest
		}
	}()
	return sock, got, refused
}

// tokenEntry is a session's file without the pipe (it has none there).
func tokenEntry(t *testing.T, dir, name, id, sock string, pid int, started time.Time) {
	t.Helper()
	b := fmt.Sprintf(`{"pid":%d,"sessionId":%q,"messagingSocketPath":%q,"cwd":"/tmp/x","startedAt":%d}`, pid, id, sock, started.UnixMilli())
	if err := os.WriteFile(filepath.Join(dir, "sessions", name+".json"), []byte(b), 0o600); err != nil {
		t.Fatal(err)
	}
}

func tokenDir(dir string) *Dir {
	d := New(dir)
	d.needToken = true
	return d
}

func TestTokenSendOpensWithTheAuthLine(t *testing.T) {
	dir := config(t)
	sockA, gotA, _ := guarded(t, dir, "a", "key-alfa")
	sockB, gotB, _ := guarded(t, dir, "b", "key-beta")
	now := time.Now()
	tokenEntry(t, dir, "a", "alfa", sockA, os.Getpid(), now.Add(-time.Minute))
	tokenEntry(t, dir, "b", "beta", sockB, os.Getpid(), now.Add(-time.Minute))
	d := tokenDir(dir)

	// the session is open and listed, but its hook has said nothing: no inbox
	if d.Has("alfa") || len(d.List()) != 2 {
		t.Fatalf("has %v, list %d", d.Has("alfa"), len(d.List()))
	}
	if err := d.Send("alfa", "x"); err != ErrGone {
		t.Fatalf("send without a key = %v", err)
	}

	d.Remember("alfa", sockA, "key-alfa")
	d.Remember("beta", sockB, "key-beta")
	if !d.Has("alfa") || !d.Has("beta") {
		t.Fatal("a session whose hook handed over its key has an inbox")
	}
	if err := d.Send("alfa", "ciao"); err != nil {
		t.Fatal(err)
	}
	want := `{"message":{"content":"ciao","role":"user"},"type":"user"}`
	select {
	case lines := <-gotA:
		if len(lines) != 1 || lines[0] != want {
			t.Fatalf("got %v", lines)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("nothing arrived")
	}
	select {
	case l := <-gotB:
		t.Fatalf("beta got %v", l)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestTokenWrongKeyDeliversNothing(t *testing.T) {
	dir := config(t)
	sock, got, refused := guarded(t, dir, "a", "right")
	tokenEntry(t, dir, "a", "alfa", sock, os.Getpid(), time.Now().Add(-time.Minute))
	d := tokenDir(dir)
	d.Remember("alfa", sock, "wrong")
	_ = d.Send("alfa", "ciao") // written, not taken: the deck sees that in the transcript
	select {
	case <-refused:
	case <-time.After(2 * time.Second):
		t.Fatal("the guard saw no connection")
	}
	select {
	case l := <-got:
		t.Fatalf("delivered %v", l)
	case <-time.After(100 * time.Millisecond):
	}
}

// What a session's hook said before it started is not of the session as it is
// now (a resumed session has a new pipe and key).
func TestTokenOfAnEarlierProcessIsNotUsed(t *testing.T) {
	dir := config(t)
	sock, _, _ := guarded(t, dir, "a", "key")
	d := tokenDir(dir)
	d.Remember("alfa", sock, "key")
	has := func() bool { d.at = time.Time{}; return d.Has("alfa") }                 // not the one-second cache
	tokenEntry(t, dir, "a", "alfa", sock, os.Getpid(), time.Now().Add(time.Minute)) // started after the hook spoke
	if has() {
		t.Fatal("a key older than the session was used")
	}
	tokenEntry(t, dir, "a", "alfa", sock, os.Getpid(), time.Now().Add(-time.Minute))
	if !has() {
		t.Fatal("a key newer than the session start was not used")
	}
	tokenEntry(t, dir, "a", "alfa", sock, os.Getpid(), time.Time{}) // no start time: not certain which process
	if has() {
		t.Fatal("used with no start time")
	}
}

func TestRememberIgnoresWhatIsNotAKey(t *testing.T) {
	d := tokenDir(config(t))
	d.Remember("alfa", "", "k")
	d.Remember("alfa", "s", "")
	d.Remember("bad id!", "s", "k")
	d.Remember("alfa", "s", strings.Repeat("k", 513))
	if len(d.creds) != 0 {
		t.Fatalf("%v", d.creds)
	}
	for i := 0; i < maxCreds+10; i++ {
		d.Remember(fmt.Sprintf("s%d", i), "s", "k")
	}
	if len(d.creds) != maxCreds {
		t.Fatalf("%d kept", len(d.creds))
	}
}

func TestIsPipeName(t *testing.T) {
	for p, want := range map[string]bool{
		`\\.\pipe\claude-synthetic-1`: true,
		`\\.\pipe\a\b`:                true,
		`\\.\pipe\`:                   false,
		`\\.\pipe\..\x`:               false,
		`\\server\pipe\x`:             false,
		`/tmp/x.sock`:                 false,
		`\\.\pipe\a/b`:                false,
		``:                            false,
	} {
		if isPipeName(p) != want {
			t.Errorf("isPipeName(%q) != %v", p, want)
		}
	}
}
