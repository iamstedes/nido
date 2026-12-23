package computers

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk"
	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/client"
)

func TestMain(m *testing.M) {
	_ = os.Setenv("NIDO_LANG", "it")
	lookEvery = 50 * time.Millisecond
	os.Exit(m.Run())
}

// computer is one of the person's, with its service.
type computer struct {
	Store
	d *desk.Desk
	h http.Handler
}

func newComputer(t *testing.T) computer {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Setenv("CODEX_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	d := desk.New(desk.Options{Config: desk.Config{PermissionWaitSeconds: 20}})
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	go d.Run(stop)
	return computer{At(t.TempDir()), d, d.Handler(nil)}
}

func (c computer) do(method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	return w
}

func (c computer) hook(session string, fields map[string]any) string {
	fields["session_id"], fields["cwd"] = session, "/tmp/checkout-api"
	body, _ := json.Marshal(fields)
	return c.do("POST", "/desk/v1/hooks/claude", string(body)).Body.String()
}

func (c computer) prompt(session string) {
	c.hook(session, map[string]any{"hook_event_name": "UserPromptSubmit", "prompt": "try it"})
}

func (c computer) session(key string) *api.SessionTree {
	for _, s := range c.d.Tree().Sessions {
		if s.Key == key {
			return &s
		}
	}
	return nil
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("not in time: %s", what)
}

// share turns c's sharing on and returns its address and what stops it.
func (c computer) share(t *testing.T) (string, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := ln.Addr().String()
	ln.Close()
	if err := c.StartSharing(address); err != nil {
		t.Fatal(err)
	}
	stop := c.serving(t)
	// Until it listens, the next computer could be given the same port.
	until(t, "listening", func() bool {
		conn, err := net.Dial("tcp", address)
		if err != nil {
			return false
		}
		conn.Close()
		return true
	})
	return address, stop
}

func (c computer) serving(t *testing.T) func() {
	return running(t, func(ctx context.Context) { c.Serve(ctx, c.d.SharedHandler()) })
}

func (c computer) watching(t *testing.T) func() {
	return running(t, func(ctx context.Context) { c.Watch(ctx, c.d) })
}

func running(t *testing.T, f func(context.Context)) func() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); f(ctx) }()
	stop := func() { cancel(); <-done }
	t.Cleanup(stop)
	return stop
}

func (c computer) pairWith(t *testing.T, other computer) string {
	t.Helper()
	code, err := other.Invite()
	if err != nil {
		t.Fatal(err)
	}
	until(t, "paired", func() bool { _, err = c.Pair(context.Background(), code); return err == nil })
	return code
}

// events keeps what c's stream says.
func (c computer) events(t *testing.T) func(kind, part string) int {
	srv := httptest.NewServer(c.h)
	t.Cleanup(srv.Close)
	var mu sync.Mutex
	var all []string
	ready := make(chan struct{})
	var once sync.Once
	running(t, func(ctx context.Context) {
		_ = (&client.Client{HTTP: srv.Client(), Base: srv.URL}).Listen(ctx, "", func(event, _ string, data []byte) {
			mu.Lock()
			all = append(all, event+" "+string(data))
			mu.Unlock()
			once.Do(func() { close(ready) })
		})
	})
	<-ready
	return func(kind, part string) int {
		mu.Lock()
		defer mu.Unlock()
		n := 0
		for _, e := range all {
			if strings.HasPrefix(e, kind+" ") && strings.Contains(e, part) {
				n++
			}
		}
		return n
	}
}

func TestOffUntilShared(t *testing.T) {
	c := newComputer(t)
	c.serving(t)
	c.watching(t)
	time.Sleep(4 * lookEvery)
	if files, _ := os.ReadDir(c.dir); len(files) != 0 {
		t.Errorf("it wrote %v", files)
	}
	if _, err := c.Invite(); err == nil {
		t.Error("an invitation with sharing off")
	}
}

func TestSessionsOfAnotherComputer(t *testing.T) {
	far, near := newComputer(t), newComputer(t)
	far.share(t)
	far.prompt("s1")
	near.prompt("mine")
	near.pairWith(t, far)
	seen := near.events(t)
	near.watching(t)
	until(t, "the session", func() bool { return near.session("claude:s1") != nil })
	s := near.session("claude:s1")
	if want := "checkout-api · " + OwnName(); s.Folder != want || s.Cwd != "" || s.PID != 0 || s.Capabilities.Focus {
		t.Errorf("%+v", s.Session)
	}
	if near.session("claude:mine") == nil || far.session("claude:mine") != nil {
		t.Error("the near session belongs only near")
	}

	for _, c := range []struct{ decision, want string }{{"allow", `"allow"`}, {"deny", `"deny"`}} {
		answer := make(chan string, 1)
		go func() {
			answer <- far.hook("s1", map[string]any{"hook_event_name": "PermissionRequest", "tool_name": "Bash",
				"tool_input": map[string]any{"command": "npm run " + c.decision}})
		}()
		until(t, "the request", func() bool { return len(near.d.Tree().Permissions) == 1 })
		id := near.d.Tree().Permissions[0].ID
		until(t, "its event", func() bool { return seen("permission", id) == 1 })
		if w := near.do("POST", "/desk/v1/permissions/"+id, `{"decision":"`+c.decision+`"}`); w.Code != 204 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		select {
		case a := <-answer:
			if !strings.Contains(a, c.want) {
				t.Errorf("the hook got %s", a)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the hook got no answer")
		}
		until(t, "closed here too", func() bool { return len(near.d.Tree().Permissions) == 0 && seen("permission", id) == 2 })
		if w := near.do("POST", "/desk/v1/permissions/"+id, `{"decision":"allow"}`); w.Code != 404 && w.Code != 409 {
			t.Errorf("a second answer: %d", w.Code)
		}
	}
	until(t, "the journal", func() bool { return seen("journal", `"claude:s1`) > 0 })

	node := near.session("claude:s1").Nodes[0].ID
	if w := near.do("POST", "/desk/v1/nodes/"+node+"/focus-target", "{}"); w.Code != 200 || !strings.Contains(w.Body.String(), "unknown") {
		t.Errorf("focus: %d %s", w.Code, w.Body)
	}
	// The far service says itself why this session can't be written to.
	w := near.do("POST", "/desk/v1/nodes/"+node+"/text", `{"text":"hello","submit":true}`)
	there := far.do("POST", "/desk/v1/nodes/"+node+"/text", `{"text":"hello","submit":true}`)
	if w.Code != there.Code || w.Body.String() != there.Body.String() {
		t.Errorf("text: %d %s, there %d %s", w.Code, w.Body, there.Code, there.Body)
	}

	if _, err := near.Unwatch(OwnName()); err != nil {
		t.Fatal(err)
	}
	until(t, "gone", func() bool { return near.session("claude:s1") == nil })
}

// Each sees the other, and nobody hands on what it only sees.
func TestBothWays(t *testing.T) {
	a, b, c := newComputer(t), newComputer(t), newComputer(t)
	a.share(t)
	b.share(t)
	a.prompt("a")
	b.prompt("b")
	a.pairWith(t, b)
	b.pairWith(t, a)
	c.pairWith(t, b)
	a.watching(t)
	b.watching(t)
	c.watching(t)
	until(t, "both", func() bool {
		return a.session("claude:b") != nil && b.session("claude:a") != nil && c.session("claude:b") != nil
	})
	time.Sleep(4 * lookEvery)
	if c.session("claude:a") != nil {
		t.Error("c sees a, which it was never paired with")
	}
	if n := len(a.d.Tree().Sessions); n != 2 {
		t.Errorf("%d sessions", n)
	}
	// Nor can c ask b about a.
	peer := c.Watched()[0]
	there, _ := c.reach(peer)
	for _, path := range []string{"/desk/v1/nodes/" + b.session("claude:a").Nodes[0].ID + "/answer"} {
		if err := there.Do(context.Background(), "GET", path, nil, nil); err != client.ErrClosed {
			t.Errorf("%s: %v", path, err)
		}
	}
}

func TestLostAndBack(t *testing.T) {
	far, near := newComputer(t), newComputer(t)
	_, stop := far.share(t)
	far.prompt("s1")
	near.pairWith(t, far)
	near.watching(t)
	until(t, "the session", func() bool { return near.session("claude:s1") != nil })
	go far.hook("s1", map[string]any{"hook_event_name": "PermissionRequest", "tool_name": "Bash", "tool_input": map[string]any{"command": "ls"}})
	until(t, "the request", func() bool { return len(near.d.Tree().Permissions) == 1 })
	id, node := near.d.Tree().Permissions[0].ID, near.session("claude:s1").Nodes[0].ID
	stop()
	until(t, "no request to answer", func() bool { return len(near.d.Tree().Permissions) == 0 })
	if w := near.do("POST", "/desk/v1/permissions/"+id, `{"decision":"allow"}`); w.Code < 400 {
		t.Errorf("answered nobody: %d", w.Code)
	}
	if w := near.do("POST", "/desk/v1/nodes/"+node+"/text", `{"text":"x","submit":true}`); w.Code != http.StatusBadGateway {
		t.Errorf("text to nobody: %d %s", w.Code, w.Body)
	}
	far.serving(t)
	until(t, "back", func() bool { return len(near.d.Tree().Permissions) == 1 })
}

func TestRevoked(t *testing.T) {
	far, near := newComputer(t), newComputer(t)
	far.share(t)
	far.prompt("s1")
	near.pairWith(t, far)
	near.watching(t)
	until(t, "the session", func() bool { return near.session("claude:s1") != nil })
	if _, err := far.Revoke(OwnName()); err != nil {
		t.Fatal(err)
	}
	until(t, "no new request", func() bool { return near.Check(context.Background(), near.Watched()[0]) != nil })
	// New requests are refused at once, but the open stream lives until guard looks again.
	until(t, "the open stream ends and it can't come back", func() bool { return near.session("claude:s1") == nil })
	far.prompt("s2")
	time.Sleep(6 * lookEvery)
	if near.session("claude:s2") != nil {
		t.Error("a revoked computer still sees")
	}
}

func TestInvitation(t *testing.T) {
	far, near, other := newComputer(t), newComputer(t), newComputer(t)
	far.share(t)
	used := near.pairWith(t, far)
	if _, err := other.Pair(context.Background(), used); err == nil {
		t.Error("a code was good twice")
	}
	late, _ := far.Invite()
	var in invite
	_ = far.load(&in, "invite.json")
	in.Expires = time.Now().Add(-time.Second)
	_ = far.save(in, "invite.json")
	if _, err := other.Pair(context.Background(), late); err == nil {
		t.Error("an old code was good")
	}
	replaced, _ := far.Invite()
	if _, err := far.Invite(); err != nil {
		t.Fatal(err)
	}
	if _, err := other.Pair(context.Background(), replaced); err == nil {
		t.Error("a replaced code was good")
	}
	own, _ := far.Invite()
	if _, err := far.Pair(context.Background(), own); err == nil {
		t.Error("paired with itself")
	}
	for _, bad := range []string{"", "nido-", "nido-!!", "nido-e30", "hello"} {
		if _, err := other.Pair(context.Background(), bad); err == nil {
			t.Errorf("%q is a code", bad)
		}
	}
	if n := len(far.Viewers()); n != 1 {
		t.Errorf("%d viewers", n)
	}
}

// While an invitation is open, whoever isn't paired can do nothing but pair;
// without one, not even connect.
func TestStrangers(t *testing.T) {
	far, stranger, impostor := newComputer(t), newComputer(t), newComputer(t)
	address, _ := far.share(t)
	far.prompt("s1")
	_, print, err := far.identity()
	if err != nil {
		t.Fatal(err)
	}
	target := Peer{Name: "far", Fingerprint: print, Addresses: []string{address}}
	if _, err := far.Invite(); err != nil {
		t.Fatal(err)
	}
	there, _ := stranger.reach(target)
	paths := []string{"/desk/v1/tree", "/desk/v1/events", "/desk/v1/history", "/hooks/v1/status", "/"}
	until(t, "listening", func() bool { return there.Do(context.Background(), "GET", "/", nil, nil) == client.ErrForbidden })
	for _, path := range paths {
		if err := there.Do(context.Background(), "GET", path, nil, nil); err != client.ErrForbidden {
			t.Errorf("%s: %v", path, err)
		}
	}
	guess := pairRequest{Secret: bytes.Repeat([]byte{1}, 16), Name: "x"}
	if err := there.Do(context.Background(), "POST", pairPath, guess, nil); err != client.ErrForbidden {
		t.Errorf("a guess: %v", err)
	}
	_ = os.Remove(far.path("invite.json"))
	there, _ = stranger.reach(target) // a new connection
	if err := there.Do(context.Background(), "GET", "/", nil, nil); err == nil || err == client.ErrForbidden {
		t.Errorf("connected with no invitation: %v", err)
	}
	// no certificate at all, and an old TLS
	for _, conf := range []*tls.Config{{InsecureSkipVerify: true}, {InsecureSkipVerify: true, MaxVersion: tls.VersionTLS12}} {
		c, err := tls.Dial("tcp", address, conf)
		if err == nil {
			_ = c.SetDeadline(time.Now().Add(3 * time.Second))
			_, _ = c.Write([]byte("GET / HTTP/1.1\r\nHost: x\r\n\r\n"))
			if n, _ := c.Read(make([]byte, 1)); n > 0 {
				t.Error("it answered")
			}
			c.Close()
		}
	}
	// another computer at the same address is not taken for the paired one
	wrong, _ := impostor.reach(Peer{Fingerprint: strings.Repeat("ab", 32), Addresses: []string{address}})
	if err := wrong.Do(context.Background(), "GET", "/", nil, nil); err == nil || !strings.Contains(err.Error(), "different computer") {
		t.Errorf("%v", err)
	}
}

// A paired computer sees and answers; hooks, settings and runs stay here.
func TestPairedCanOnlySeeAndAnswer(t *testing.T) {
	far, near := newComputer(t), newComputer(t)
	far.share(t)
	far.prompt("s1")
	near.pairWith(t, far)
	there, _ := near.reach(near.Watched()[0])
	node := far.session("claude:s1").Nodes[0].ID
	for _, c := range [][2]string{{"POST", "/desk/v1/hooks/claude"}, {"POST", "/desk/v1/runs"}, {"GET", "/hooks/v1/status"},
		{"POST", "/hooks/v1/install"}, {"GET", "/desk/v1/history"}, {"POST", "/desk/v1/nodes/" + node + "/seen"}, {"POST", "/desk/v1/nodes/" + node + "/focus-target"}} {
		if err := there.Do(context.Background(), c[0], c[1], map[string]string{}, nil); err != client.ErrClosed {
			t.Errorf("%v: %v", c, err)
		}
	}
	tree, err := there.Tree(context.Background())
	if err != nil || len(tree.Sessions) != 1 || tree.Server.Agentctl != "" || tree.Sessions[0].PID != 0 {
		t.Errorf("%v %+v", err, tree)
	}
}

func TestFilesArePrivate(t *testing.T) {
	far, near := newComputer(t), newComputer(t)
	far.share(t)
	near.pairWith(t, far)
	if runtime.GOOS == "windows" {
		t.Skip("the user's folder protects them")
	}
	for _, f := range []string{far.path("identity.pem"), far.path("share.json"), near.path(watched, near.Watched()[0].Fingerprint+".json"), far.path(viewers, far.Viewers()[0].Fingerprint+".json")} {
		if fi, err := os.Stat(f); err != nil || fi.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v %v", f, fi.Mode(), err)
		}
	}
}

func TestTimesFollowThisClock(t *testing.T) {
	got := &fakeSeer{}
	w := &watcher{peer: Peer{Name: "pc", Fingerprint: "f"}, d: got, open: map[string]api.PermissionRequest{}}
	there := time.Now().Add(-time.Hour) // its clock is an hour late
	tree := api.Tree{Server: api.Server{Time: there}, Permissions: []api.PermissionRequest{{ID: "p", State: api.PermOpen, CreatedAt: there, ExpiresAt: there.Add(45 * time.Second)}}}
	text, _ := json.Marshal(tree)
	w.event("tree", text, true)
	if left := time.Until(got.last.Permissions[0].ExpiresAt); left < 40*time.Second || left > 46*time.Second {
		t.Errorf("%v left", left)
	}
	// it was answered while the link was down
	text, _ = json.Marshal(api.Tree{Server: api.Server{Time: there}})
	w.event("tree", text, true)
	if len(got.told) != 2 || got.told[1].State != api.PermAnsweredElsewhere {
		t.Errorf("%+v", got.told)
	}
}

type fakeSeer struct {
	last *desk.Remote
	told []api.PermissionRequest
}

func (f *fakeSeer) SetRemote(_ string, r *desk.Remote)      { f.last = r }
func (f *fakeSeer) RelayEvent(api.JournalEvent)             {}
func (f *fakeSeer) RelayPermission(p api.PermissionRequest) { f.told = append(f.told, p) }

func TestNames(t *testing.T) {
	for in, want := range map[string]string{"": "computer", "  a \n b\x1b[31m ": "a b[31m", strings.Repeat("x", 90): strings.Repeat("x", 40)} {
		if got := CleanName(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
