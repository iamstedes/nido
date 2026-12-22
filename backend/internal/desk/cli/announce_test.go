//go:build !windows

package cli

import (
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk"
	deskrun "github.com/iamstedes/nido/backend/internal/desk/run"
)

// A real `agentctl run` tells a real deck that it started, before any hook
// can: the deck lists it as pending, and drops it when the run ends.
func TestRunAnnouncesItselfToTheDeck(t *testing.T) {
	home, err := os.MkdirTemp("", "dka")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	t.Setenv("AGENTSTERM_HOME", home)
	t.Setenv("AGENTSTERM_SOCK", "")
	folder := filepath.Join(home, "newproject")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(folder)

	d := desk.New(desk.Options{Version: "test", Runs: desk.DialRun})
	stop := make(chan struct{})
	defer close(stop)
	go d.Run(stop)
	ln, err := net.Listen("unix", Socket())
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: d.Handler(nil)}
	go srv.Serve(ln)
	defer srv.Close()

	in, _ := os.Open(os.DevNull)
	out, _ := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	defer in.Close()
	defer out.Close()
	done := make(chan int, 1)
	go func() {
		// `sleep` stands for a Claude that waits at its first-start question
		done <- deskrun.Run(deskrun.Options{Announce: announceRun([]string{"sleep"})}, []string{"sleep", "2"}, in, out, os.Stderr)
	}()

	deadline := time.Now().Add(5 * time.Second)
	for len(d.Tree().PendingRuns) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the deck never listed the run")
		}
		time.Sleep(10 * time.Millisecond)
	}
	p := d.Tree().PendingRuns[0]
	if p.Program != "sleep" || p.Folder != "newproject" || !deskrun.ValidID(p.ID) {
		t.Fatalf("pending run: %+v", p)
	}
	<-done
	deadline = time.Now().Add(5 * time.Second)
	for len(d.Tree().PendingRuns) != 0 {
		if time.Now().After(deadline) {
			t.Fatal("the run ended and the deck still lists it")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// No deck at all: the announcement fails quietly and quickly.
func TestAnnounceWithoutADeck(t *testing.T) {
	home, _ := os.MkdirTemp("", "dka")
	t.Cleanup(func() { os.RemoveAll(home) })
	t.Setenv("AGENTSTERM_HOME", home)
	start := time.Now()
	announceRun([]string{"claude"})("0123456789abcdef")
	if time.Since(start) > 3*time.Second {
		t.Fatalf("announce took %v with no deck", time.Since(start))
	}
}

// The deck lists a tool as found when it is in a usual folder (~/.local/bin)
// even if the PATH is short; `agentctl run` must start it from there too, or
// the + button would open a window that dies at once.
func TestRunStartsAToolFoundOnlyInAUsualFolder(t *testing.T) {
	data, err := os.MkdirTemp("", "dkd")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(data) })
	t.Setenv("AGENTSTERM_HOME", data)
	t.Setenv("AGENTSTERM_SOCK", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", t.TempDir()) // nothing on it
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "faketool"), []byte("#!/bin/sh\nexit 7\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	in, _ := os.Open(os.DevNull)
	out, _ := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	defer in.Close()
	defer out.Close()
	if code := deskrun.Run(deskrun.Options{}, []string{"faketool"}, in, out, os.Stderr); code != 7 {
		t.Fatalf("exit code %d, want 7 (127 means the tool was not found)", code)
	}
	if code := deskrun.Run(deskrun.Options{}, []string{"no-such-tool"}, in, out, os.Stderr); code != 127 {
		t.Fatalf("a tool that is nowhere: exit code %d, want 127", code)
	}
}
