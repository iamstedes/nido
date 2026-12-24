//go:build !windows

package cli

import (
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// A permission request goes only to this user's own service, and only that
// one's answer counts.
func TestHookIgnoresAnotherUsersSocket(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("only root can give a file to another user (home.TestDialOnlyThisUsersSocket runs for all)")
	}
	dir, err := os.MkdirTemp("", "nido")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	sock := filepath.Join(dir, "s.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	asked := make(chan bool, 2)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked <- true
		_, _ = w.Write([]byte(`{"answer":true}`))
	})}
	defer srv.Close()
	go func() { _ = srv.Serve(ln) }()

	body := []byte(`{"hook_event_name":"PermissionRequest","session_id":"s1"}`)
	if out := forwardHook("claude", body, sock); len(out) == 0 {
		t.Fatal("this user's own service was not asked")
	}
	<-asked
	if err := os.Lchown(sock, 65534, 65534); err != nil {
		t.Fatal(err)
	}
	if out := forwardHook("claude", body, sock); len(out) > 0 || len(asked) > 0 {
		t.Errorf("another user's socket was asked, and answered %q", out)
	}
}
