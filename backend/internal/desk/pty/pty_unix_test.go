//go:build linux || darwin

package pty

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

// readUntil reads p until want appears (or the time runs out).
func readUntil(t *testing.T, r io.Reader, want string) string {
	t.Helper()
	var got bytes.Buffer
	done := make(chan struct{})
	go func() {
		defer close(done)
		b := make([]byte, 1024)
		for !strings.Contains(got.String(), want) {
			n, err := r.Read(b)
			got.Write(b[:n])
			if err != nil {
				return
			}
		}
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatalf("timed out waiting for %q; got %q", want, got.String())
	}
	if !strings.Contains(got.String(), want) {
		t.Fatalf("output %q lacks %q", got.String(), want)
	}
	return got.String()
}

func TestStartTerminalAndExitCode(t *testing.T) {
	p, err := Start(Cmd{Path: "/bin/sh", Args: []string{"-c",
		`[ -t 0 ] && echo tty-yes; stty size; read x; echo "got:$x"; exit 7`},
		Env: os.Environ(), Cols: 100, Rows: 30})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	readUntil(t, p, "30 100")
	if _, err := p.Write([]byte("hello\r")); err != nil {
		t.Fatal(err)
	}
	readUntil(t, p, "got:hello")
	code, err := p.Wait()
	if err != nil || code != 7 {
		t.Fatalf("exit %d, %v; want 7", code, err)
	}
}

func TestResize(t *testing.T) {
	p, err := Start(Cmd{Path: "/bin/sh", Args: []string{"-c", `read x; stty size`}, Env: os.Environ()})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := p.Resize(123, 45); err != nil {
		t.Fatal(err)
	}
	p.Write([]byte("\r"))
	readUntil(t, p, "45 123")
	p.Wait()
}
