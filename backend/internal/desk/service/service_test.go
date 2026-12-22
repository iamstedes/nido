package service

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/home"
	"github.com/iamstedes/nido/backend/internal/desk/inbox"
)

// deck is a data folder of the test's own, with no Claude Code or Codex.
func deck(t *testing.T) string {
	t.Helper()
	root, err := os.MkdirTemp("", "nido") // short: a socket goes in it
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	dir := filepath.Join(root, "d")
	t.Setenv(home.Env, dir)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(root, "claude"))
	t.Setenv("CODEX_HOME", filepath.Join(root, "codex"))
	return dir
}

// start serves until the test ends; stop ends it and returns its error.
func start(t *testing.T) (stop func() error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, "1.2.3", "/opt/nido/agentctl") }()
	for i := 0; ; i++ {
		if v, err := Status(); err == nil {
			if v != "1.2.3" {
				t.Fatalf("version %q", v)
			}
			break
		}
		if i > 200 {
			t.Fatal("the service doesn't answer")
		}
		time.Sleep(10 * time.Millisecond)
	}
	ended := false
	stop = func() error {
		if ended {
			return nil
		}
		ended = true
		cancel()
		select {
		case err := <-done:
			return err
		case <-time.After(5 * time.Second):
			return errors.New("the service doesn't stop")
		}
	}
	t.Cleanup(func() { _ = stop() })
	return stop
}

func TestServe(t *testing.T) {
	dir := deck(t)
	if _, err := Status(); err == nil {
		t.Fatal("running before it starts")
	}
	stop := start(t)
	if runtime.GOOS != "windows" {
		for file, want := range map[string]os.FileMode{dir: 0o700, home.Socket(): 0o600} {
			if fi, err := os.Stat(file); err != nil || fi.Mode().Perm() != want {
				t.Errorf("%s: %v %v, want %v", file, fi.Mode().Perm(), err, want)
			}
		}
	}
	if err := Serve(context.Background(), "2", "x"); !errors.Is(err, ErrRunning) {
		t.Errorf("a second service: %v", err)
	}
	if err := stop(); err != nil {
		t.Error(err)
	}
	if _, err := os.Lstat(home.Socket()); err == nil {
		t.Error("the socket is still there")
	}
	start(t) // and again
}

func TestSocketLeftBehind(t *testing.T) {
	path := filepath.Join(filepath.Dir(deck(t)), "s.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := listen(path); !errors.Is(err, ErrRunning) {
		t.Errorf("someone listens: %v", err)
	}
	ln.(*net.UnixListener).SetUnlinkOnClose(false) // as a killed process leaves it
	ln.Close()
	again, err := listen(path)
	if err != nil {
		t.Fatal(err)
	}
	again.Close()
	if err := os.WriteFile(path, []byte("notes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := listen(path); err == nil {
		t.Error("took the place of someone's file")
	}
}

func TestReadConfig(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.json")
	if c := readConfig(file); c.LocalAddr != "127.0.0.1:7350" {
		t.Errorf("%+v", c)
	}
	for text, wait := range map[string]int{`{"desk":{"permissionWaitSeconds":9},"other":1}`: 9, `{"desk":{"permissionWaitSeconds":9}`: 0, `[]`: 0} {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if c := readConfig(file); c.Desk.PermissionWaitSeconds != wait || c.LocalAddr == "" {
			t.Errorf("%s: %+v", text, c)
		}
	}
}

func TestOldHooks(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token")
	var got string
	handler := func(token string) http.Handler {
		got = token
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	}
	if s := oldHooks("127.0.0.1:0", file, handler); s != nil {
		t.Fatal("listens with no token")
	}
	token := strings.Repeat("ab", 16)
	if err := os.WriteFile(file, []byte(token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, addr := range []string{"0.0.0.0:0", ":0", "192.0.2.1:0", "example.com:0"} {
		if s := oldHooks(addr, file, handler); s != nil {
			t.Fatalf("listens on %s", addr)
		}
	}
	s := oldHooks("127.0.0.1:0", file, handler)
	if s == nil || got != token {
		t.Fatalf("token %q", got)
	}
	defer s.Close()
	for _, c := range []struct {
		path, host, origin string
		want               int
	}{
		{"/desk/v1/hooks/claude", "", "", 204},
		{"/desk/v1/hooks/claude", "", "http://" + s.Addr, 204},
		{"/desk/v1/hooks/claude", "", "https://example.com", 403},
		{"/desk/v1/hooks/claude", "", "null", 403},
		{"/desk/v1/hooks/claude", "example.com", "", 403},
		{"/desk/v1/tree", "", "", 404},
	} {
		req, _ := http.NewRequest("POST", "http://"+s.Addr+c.path, nil)
		req.Host = c.host
		if c.origin != "" {
			req.Header.Set("Origin", c.origin)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != c.want {
			t.Errorf("%+v: %d", c, resp.StatusCode)
		}
	}
}

func TestFinder(t *testing.T) {
	asked := 0
	f := &finder{open: func() []inbox.Open { return []inbox.Open{{ID: "a", PID: 5}} }, ask: func() map[string]int {
		asked++
		return parseAgents([]byte(`[{"pid":7,"sessionId":"b","cwd":"/x"},{"pid":0,"sessionId":"c"}]`))
	}}
	if a, b, c := f.SessionPID(api.HarnessClaude, "a"), f.SessionPID(api.HarnessClaude, "b"), f.SessionPID(api.HarnessClaude, "c"); a != 5 || b != 7 || c != 0 {
		t.Errorf("%d %d %d", a, b, c)
	}
	if f.SessionPID(api.HarnessCodex, "b") != 0 || asked != 1 {
		t.Errorf("asked %d times", asked)
	}
	if parseAgents([]byte("not json")) != nil {
		t.Error("read what isn't a list")
	}
}
