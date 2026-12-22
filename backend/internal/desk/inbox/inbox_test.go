//go:build !windows

package inbox

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// config is a config folder with a short path: a unix socket's path is bounded.
func config(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "ib")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	if err := os.Mkdir(filepath.Join(dir, "sessions"), 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// session registers one and returns what arrives in its inbox.
func session(t *testing.T, dir, name, id string, pid int) <-chan string {
	t.Helper()
	sock := filepath.Join(dir, name+".sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	got := make(chan string, 4)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			line, _ := bufio.NewReader(c).ReadString('\n')
			c.Close()
			got <- strings.TrimSpace(line)
		}
	}()
	entry(t, dir, name, id, pid, sock)
	return got
}

func entry(t *testing.T, dir, name, id string, pid int, sock string) {
	t.Helper()
	b := fmt.Sprintf(`{"pid":%d,"sessionId":%q,"messagingSocketPath":%q,"cwd":"/tmp/x"}`, pid, id, sock)
	if err := os.WriteFile(filepath.Join(dir, "sessions", name+".json"), []byte(b), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSendReachesOnlyItsSession(t *testing.T) {
	dir := config(t)
	alfa := session(t, dir, "a", "alfa", os.Getpid())
	beta := session(t, dir, "b", "beta", os.Getpid())
	d := New(dir)
	if !d.Has("alfa") || !d.Has("beta") || d.Has("gamma") {
		t.Fatal("Has is wrong")
	}
	if err := d.Send("alfa", "ciao\n\"due\""); err != nil {
		t.Fatal(err)
	}
	want := `{"message":{"content":"ciao\n\"due\"","role":"user"},"type":"user"}`
	if line := <-alfa; line != want {
		t.Fatalf("got %s", line)
	}
	select {
	case line := <-beta:
		t.Fatalf("beta got %s", line)
	default:
	}
}

func TestNoInbox(t *testing.T) {
	dir := config(t)
	session(t, dir, "a", "twice", os.Getpid())
	session(t, dir, "b", "twice", os.Getpid())
	session(t, dir, "c", "dead", 1<<30)
	plain := filepath.Join(dir, "plain")
	if err := os.WriteFile(plain, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	entry(t, dir, "d", "file", os.Getpid(), plain)
	entry(t, dir, "e", "missing", os.Getpid(), filepath.Join(dir, "no.sock"))
	d := New(dir)
	for _, id := range []string{"twice", "dead", "file", "missing", "unknown"} {
		if d.Has(id) {
			t.Errorf("%s has an inbox", id)
		}
		if err := d.Send(id, "x"); err != ErrGone {
			t.Errorf("%s: send = %v", id, err)
		}
	}
}

func TestListAndTranscript(t *testing.T) {
	dir := config(t)
	session(t, dir, "a", "alfa", os.Getpid())
	sock := filepath.Join(dir, "a.sock")
	// a program's session (claude -p) has an inbox but is not listed
	b := fmt.Sprintf(`{"pid":%d,"sessionId":"prog","messagingSocketPath":%q,"entrypoint":"sdk-cli","kind":"interactive"}`, os.Getpid(), sock)
	if err := os.WriteFile(filepath.Join(dir, "sessions", "p.json"), []byte(b), 0o600); err != nil {
		t.Fatal(err)
	}
	d := New(dir)
	if got := d.List(); len(got) != 1 || got[0].ID != "alfa" || got[0].PID != os.Getpid() || got[0].Cwd != "/tmp/x" {
		t.Fatalf("%+v", got)
	}
	if d.Transcript("alfa") != "" {
		t.Fatal("no transcript yet")
	}
	file := filepath.Join(dir, "projects", "-tmp-x", "alfa.jsonl")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if d.Transcript("alfa") != file || d.Transcript("*") != "" {
		t.Fatalf("transcript %q", d.Transcript("alfa"))
	}
}
