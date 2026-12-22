//go:build windows

package pty

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"
)

// TestConPTY runs cmd.exe in a pseudo console: it must see a console,
// print through the VT output, read typed input and return its exit code.
// It runs on a Windows 10 1809+ machine only (not in CI here).
func TestConPTY(t *testing.T) {
	if !Available() {
		t.Skip("no ConPTY on this Windows")
	}
	p, err := Start(Cmd{Path: os.Getenv("ComSpec"), Args: []string{"/d", "/q", "/k", "prompt $G"},
		Env: os.Environ(), Cols: 100, Rows: 30})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	var out bytes.Buffer
	read := make(chan struct{})
	go func() {
		defer close(read)
		b := make([]byte, 4096)
		for {
			n, err := p.Read(b)
			out.Write(b[:n])
			if err != nil {
				return
			}
		}
	}()
	if err := p.Resize(120, 40); err != nil {
		t.Fatal(err)
	}
	p.Write([]byte("echo conpty-%COMSPEC:~0,1%ok\r"))
	time.Sleep(time.Second)
	p.Write([]byte("exit 5\r"))
	code, err := p.Wait()
	if err != nil || code != 5 {
		t.Fatalf("exit %d, %v; want 5", code, err)
	}
	select {
	case <-read:
	case <-time.After(10 * time.Second):
		t.Fatal("the output never ended after the console closed")
	}
	if !strings.Contains(out.String(), "ok") || !strings.Contains(out.String(), "conpty-") {
		t.Fatalf("output %q lacks the echo", out.String())
	}
}
