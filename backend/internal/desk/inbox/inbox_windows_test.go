package inbox

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// These run on Windows (or Wine) with a real named pipe. Claude Code's own
// pipe is not here: that is test 19 of docs/windows-prove.md.

var createNamedPipe = syscall.NewLazyDLL("kernel32.dll").NewProc("CreateNamedPipeW")
var connectNamedPipe = syscall.NewLazyDLL("kernel32.dll").NewProc("ConnectNamedPipe")

// pipeServer opens a pipe with one instance and a small buffer.
func pipeServer(t *testing.T, buffer int) (string, syscall.Handle) {
	t.Helper()
	name := fmt.Sprintf(`\\.\pipe\nido-synthetic-%d-%d`, os.Getpid(), time.Now().UnixNano())
	p, _ := syscall.UTF16PtrFromString(name)
	const duplex, byteMode, instances = 3, 0, 1
	h, _, err := createNamedPipe.Call(uintptr(unsafe.Pointer(p)), duplex, byteMode, instances, uintptr(buffer), uintptr(buffer), 0, 0)
	if syscall.Handle(h) == syscall.InvalidHandle {
		t.Fatal(err)
	}
	return name, syscall.Handle(h)
}

func readAll(h syscall.Handle) string {
	connectNamedPipe.Call(uintptr(h), 0)
	var out []byte
	b := make([]byte, 4096)
	for {
		n, err := syscall.Read(h, b)
		out = append(out, b[:max(n, 0)]...)
		if n <= 0 || err != nil {
			return string(out)
		}
	}
}

func liveEntry(t *testing.T, dir, id, sock string, started time.Time) {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"pid": os.Getpid(), "sessionId": id, "cwd": `C:\Prove è\alfa`, "startedAt": started.UnixMilli()})
	if err := os.MkdirAll(filepath.Join(dir, "sessions"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sessions", id+".json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestPipeSend(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Utente è", ".claude")
	name, h := pipeServer(t, 4096)
	defer syscall.CloseHandle(h)
	liveEntry(t, dir, "alfa", name, time.Now())
	d := New(dir)
	d.Remember("alfa", name, "synthetic-key")
	if !d.Has("alfa") {
		t.Fatal("no inbox")
	}
	got := make(chan string, 1)
	go func() { got <- readAll(h) }()
	if err := d.Send("alfa", "perché no?"); err != nil {
		t.Fatal(err)
	}
	select {
	case s := <-got:
		want := `{"token":"synthetic-key","type":"auth"}` + "\n" + `{"message":{"content":"perché no?","role":"user"},"type":"user"}` + "\n"
		if s != want {
			t.Fatalf("got %q", s)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("nothing arrived")
	}
}

// A session that does not read must not hold the deck, and what was written
// meanwhile is not "not sent".
func TestPipeNobodyReads(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".claude")
	name, h := pipeServer(t, 1)
	defer syscall.CloseHandle(h)
	liveEntry(t, dir, "alfa", name, time.Now())
	d := New(dir)
	d.Remember("alfa", name, "synthetic-key")
	done := make(chan error, 1)
	start := time.Now()
	go func() { done <- d.Send("alfa", strings.Repeat("a", 4000)) }()
	select {
	case err := <-done:
		t.Logf("%v after %v", err, time.Since(start))
		if err != nil && !errors.Is(err, ErrUnconfirmed) {
			t.Fatalf("%v, want ErrUnconfirmed", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the deck is stuck on a session that does not read")
	}
}

func TestPipeBusyAndGone(t *testing.T) {
	name, h := pipeServer(t, 4096)
	first, err := dialInbox(name, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := dialInbox(name, 300*time.Millisecond); err == nil || time.Since(start) < 250*time.Millisecond {
		t.Fatalf("busy: %v after %v", err, time.Since(start))
	}
	first.Close()
	syscall.CloseHandle(h)
	if _, err := dialInbox(name, time.Second); err == nil {
		t.Fatal("opened a pipe that is gone")
	}
}
