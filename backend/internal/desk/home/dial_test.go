//go:build !windows

package home

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDialOnlyThisUsersSocket(t *testing.T) {
	dir, err := os.MkdirTemp("", "nido") // t.TempDir can be too long for a socket
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path, link := filepath.Join(dir, "s.sock"), filepath.Join(dir, "link.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{path, link} {
		c, err := Dial(context.Background(), p, time.Second)
		if err != nil {
			t.Fatalf("this user's own socket %s: %v", p, err)
		}
		c.Close()
	}

	defer func(before func() int) { uid = before }(uid)
	uid = func() int { return os.Getuid() + 1 } // the socket is now someone else's
	for _, p := range []string{path, link} {
		if c, err := Dial(context.Background(), p, time.Second); err == nil {
			c.Close()
			t.Errorf("connected to %s, a socket of another user", p)
		}
	}
}

func TestDialSaysWhenNothingIsThere(t *testing.T) {
	_, err := Dial(context.Background(), filepath.Join(t.TempDir(), "none"), time.Second)
	if err == nil {
		t.Fatal("connected to nothing")
	}
}
