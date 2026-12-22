package desk

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/inbox"
)

// fakeInbox is sessions' inboxes: a session it takes a message for writes
// the queue row into its transcript, as Claude Code does.
type fakeInbox struct {
	mu         sync.Mutex
	transcript map[string]string // session id -> file; absent: no inbox
	deaf       bool              // written, never taken
	err        error
	got        []string
	open       []inbox.Open
	remembered []string
}

func (f *fakeInbox) Has(id string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, o := range f.open { // listed: it has an inbox, transcript or not
		if o.ID == id {
			return true
		}
	}
	return f.transcript[id] != ""
}

func (f *fakeInbox) Send(id, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.got = append(f.got, id+":"+text)
	if f.deaf {
		return nil
	}
	w, err := os.OpenFile(f.transcript[id], os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer w.Close()
	b, _ := json.Marshal(map[string]string{"type": "queue-operation", "operation": "enqueue", "content": text})
	_, err = w.Write(append(b, '\n'))
	return err
}

func (f *fakeInbox) List() []inbox.Open {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]inbox.Open(nil), f.open...)
}

func (f *fakeInbox) Transcript(id string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.transcript[id]
}

func (f *fakeInbox) Remember(id, socket, token string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.remembered = append(f.remembered, id+"|"+socket+"|"+token)
}

func (f *fakeInbox) sent() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.got...)
}

func startInboxDesk(t *testing.T) (*Desk, *fakeInbox, *httptest.Server, *httptest.Server, func(string, string, ...any)) {
	t.Helper()
	dir := t.TempDir()
	box := &fakeInbox{transcript: map[string]string{}}
	d := New(Options{Version: "test", Inbox: box})
	d.inboxWait = 300 * time.Millisecond
	stop := make(chan struct{})
	go d.Run(stop)
	for !d.running() {
		time.Sleep(time.Millisecond)
	}
	unix := httptest.NewServer(d.Handler(nil))
	hook := httptest.NewServer(d.HookHandler("tok-123"))
	t.Cleanup(func() { unix.Close(); hook.Close(); close(stop) })
	event := func(id, name string, kv ...any) {
		t.Helper()
		file := filepath.Join(dir, id+".jsonl")
		box.mu.Lock()
		box.transcript[id] = file
		box.mu.Unlock()
		ev, err := parse(api.HarnessClaude, hookJSON(t, id, name, append([]any{"transcript_path", file}, kv...)...))
		if err != nil {
			t.Fatal(err)
		}
		d.SubmitWait(ev) // applied when it returns
	}
	return d, box, unix, hook, event
}

func caps(d *Desk, key string) api.Capabilities {
	for _, s := range d.Tree().Sessions {
		if s.Key == key {
			return s.Capabilities
		}
	}
	return api.Capabilities{}
}

func TestInboxSend(t *testing.T) {
	d, box, unix, _, event := startInboxDesk(t)
	event("alfa", "SessionStart", "source", "startup")
	event("beta", "SessionStart", "source", "startup")

	c := caps(d, "claude:alfa")
	if !c.Send || c.SendVia != api.ViaInbox || c.Choose || c.SendBlock != "" {
		t.Fatalf("capabilities %+v", c)
	}
	if r := sendText(t, unix.URL, "claude:alfa", "ciao /tmp/x"); r.Status != "sent" {
		t.Fatalf("%+v", r)
	}
	if r := sendText(t, unix.URL, "claude:alfa", "/tmp/x è il file"); r.Status != "sent" {
		t.Fatalf("a path is not a command: %+v", r)
	}
	for _, command := range []string{"/context", "  /compact now", "/plugin:do"} {
		if r := sendText(t, unix.URL, "claude:alfa", command); r.Status != "fallback" {
			t.Errorf("%q: %+v", command, r)
		}
	}
	if got := box.sent(); len(got) != 2 || got[0] != "alfa:ciao /tmp/x" {
		t.Fatalf("sent %q", got)
	}
}

// "sent" only when the session's transcript shows the message: an older
// identical line does not count.
func TestInboxSendNotConfirmed(t *testing.T) {
	_, box, unix, _, event := startInboxDesk(t)
	event("alfa", "SessionStart", "source", "startup")
	if r := sendText(t, unix.URL, "claude:alfa", "di nuovo"); r.Status != "sent" {
		t.Fatalf("%+v", r)
	}
	box.mu.Lock()
	box.deaf = true
	box.mu.Unlock()
	r := sendText(t, unix.URL, "claude:alfa", "di nuovo")
	if r.Status != "fallback" || r.Fallback != api.FallbackCheck {
		t.Fatalf("%+v", r)
	}
	box.mu.Lock()
	box.err = errors.New("the session's inbox is gone")
	box.mu.Unlock()
	if r := sendText(t, unix.URL, "claude:alfa", "x"); r.Status != "fallback" {
		t.Fatalf("%+v", r)
	}
}

func TestInboxBlocks(t *testing.T) {
	d, box, unix, _, event := startInboxDesk(t)
	event("skip", "UserPromptSubmit", "prompt", "x", "permission_mode", "bypassPermissions")
	event("ask", "SessionStart", "source", "startup")
	event("ask", "PreToolUse", "tool_name", "AskUserQuestion", "tool_input",
		map[string]any{"questions": []any{map[string]any{"question": "Quale?", "options": []any{map[string]any{"label": "A"}}}}})
	event("gone", "SessionStart", "source", "startup")
	event("gone", "SessionEnd", "reason", "other")
	for key, block := range map[string]string{"claude:skip": api.BlockBypass, "claude:ask": api.BlockWaiting, "claude:gone": api.BlockEnded} {
		if c := caps(d, key); c.Send || c.SendBlock != block || c.SendVia != "" {
			t.Errorf("%s: %+v", key, c)
		}
		if r := sendText(t, unix.URL, key, "x"); r.Status != "fallback" {
			t.Errorf("%s: %+v", key, r)
		}
	}
	if got := box.sent(); len(got) != 0 {
		t.Fatalf("sent %q", got)
	}
}

func sessionOf(d *Desk, key string) *api.SessionTree {
	for _, s := range d.Tree().Sessions {
		if s.Key == key {
			return &s
		}
	}
	return nil
}

// A session open before any hook is listed, takes text, follows the list's
// working/idle, goes when it closes, and is told by its hooks once they come.
func TestSeenSessions(t *testing.T) {
	d, box, unix, _, event := startInboxDesk(t)
	file := filepath.Join(t.TempDir(), "old.jsonl")
	lines := `{"type":"user","cwd":"/home/user/dev/shop-web","permissionMode":"auto","entrypoint":"cli"}
{"type":"ai-title","aiTitle":"Sistema il login"}
`
	if err := os.WriteFile(file, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	box.mu.Lock()
	box.transcript["old"] = file
	box.open = []inbox.Open{{ID: "old", PID: 4242, Cwd: "/home/user/dev/shop-web", Entrypoint: "cli"}}
	box.mu.Unlock()
	d.discover()

	s := sessionOf(d, "claude:old")
	if s == nil || s.Tracking != api.TrackingSeen || s.Surface != api.SurfaceCLI || s.Folder != "shop-web" ||
		s.Title != "Sistema il login" || s.Nodes[0].State != api.Idle || !s.Capabilities.Send || s.Capabilities.SendVia != api.ViaInbox {
		t.Fatalf("%+v", s)
	}
	if r := sendText(t, unix.URL, "claude:old", "ciao"); r.Status != "sent" {
		t.Fatalf("%+v", r)
	}

	box.mu.Lock()
	box.open[0].Busy = true
	box.mu.Unlock()
	d.discover()
	if s := sessionOf(d, "claude:old"); s.Nodes[0].State != api.Working {
		t.Fatalf("state %s", s.Nodes[0].State)
	}

	box.mu.Lock()
	open := box.open
	box.open = nil
	box.mu.Unlock()
	d.discover()
	if sessionOf(d, "claude:old") != nil {
		t.Fatal("still listed after it closed")
	}

	// seen, then a hook: the hooks tell it, and the list no longer drops it
	box.mu.Lock()
	box.open = open
	box.mu.Unlock()
	d.discover()
	event("old", "UserPromptSubmit", "prompt", "x")
	box.mu.Lock()
	box.open = nil
	box.mu.Unlock()
	d.discover()
	if s := sessionOf(d, "claude:old"); s == nil || s.Tracking != api.TrackingHooks {
		t.Fatalf("%+v", s)
	}
}

// A session whose transcript says it skips permissions is not written to.
func TestSeenBypass(t *testing.T) {
	d, box, _, _, _ := startInboxDesk(t)
	file := filepath.Join(t.TempDir(), "b.jsonl")
	if err := os.WriteFile(file, []byte(`{"type":"user","cwd":"/tmp/x","permissionMode":"bypassPermissions"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	box.mu.Lock()
	box.transcript["b"] = file
	box.open = []inbox.Open{{ID: "b", PID: 7, Cwd: "/tmp/x", Entrypoint: "cli"}}
	box.mu.Unlock()
	d.discover()
	if c := caps(d, "claude:b"); c.Send || c.SendBlock != api.BlockBypass {
		t.Fatalf("%+v", c)
	}
}

// A session found before its first message gets its transcript, title and
// permission mode once Claude writes it.
func TestSeenTranscriptLater(t *testing.T) {
	d, box, _, _, _ := startInboxDesk(t)
	box.mu.Lock()
	box.open = []inbox.Open{{ID: "new", PID: 9, Cwd: "/tmp/x", Entrypoint: "cli"}}
	box.mu.Unlock()
	d.discover()
	if s := sessionOf(d, "claude:new"); s == nil || s.Title != "" || !s.Capabilities.Send {
		t.Fatalf("%+v", s)
	}
	file := filepath.Join(t.TempDir(), "new.jsonl")
	lines := `{"type":"user","cwd":"/tmp/x","permissionMode":"bypassPermissions"}
{"type":"ai-title","aiTitle":"Prima prova"}
`
	if err := os.WriteFile(file, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	box.mu.Lock()
	box.transcript["new"] = file
	box.mu.Unlock()
	d.discover()
	s := sessionOf(d, "claude:new")
	if s.Title != "Prima prova" || s.Capabilities.SendBlock != api.BlockBypass {
		t.Fatalf("%+v", s)
	}
}

// Closing a seen session also drops the reader of its transcript.
func TestSeenClosedDropsReader(t *testing.T) {
	d, box, _, _, _ := startInboxDesk(t)
	file := filepath.Join(t.TempDir(), "r.jsonl")
	if err := os.WriteFile(file, []byte(`{"type":"user","cwd":"/tmp/x"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	box.mu.Lock()
	box.transcript["r"] = file
	box.open = []inbox.Open{{ID: "r", PID: 5, Cwd: "/tmp/x", Entrypoint: "cli"}}
	box.mu.Unlock()
	readers := func() int {
		d.mu.Lock()
		defer d.mu.Unlock()
		return len(d.usage)
	}
	d.discover()
	d.tailWorking()
	if readers() != 1 {
		t.Fatalf("readers %d", readers())
	}
	box.mu.Lock()
	box.open = nil
	box.mu.Unlock()
	d.discover()
	if readers() != 0 {
		t.Fatalf("readers left: %d", readers())
	}
}

// The inbox key comes only through the unix socket (agentctl hook), once per
// hook, for Claude only; the loopback listener, where any local program can
// post, never hands one over.
func TestInboxKeyOnlyFromTheHookOnTheSocket(t *testing.T) {
	box := &fakeInbox{transcript: map[string]string{}}
	d := New(Options{Inbox: box})
	body := string(hookJSON(t, "5e551011-0000-4000-8000-000000000021", "UserPromptSubmit", "prompt", "ciao"))
	post := func(h http.Handler, token string) {
		req := httptest.NewRequest(http.MethodPost, "/desk/v1/hooks/claude", strings.NewReader(body))
		req.Header.Set(InboxSocketHeader, `\\.\pipe\synthetic-alfa`)
		req.Header.Set(InboxTokenHeader, "synthetic-token")
		if token != "" {
			req.Header.Set(TokenHeader, token)
		}
		h.ServeHTTP(httptest.NewRecorder(), req)
	}
	post(d.HookHandler("tok"), "tok")
	if len(box.remembered) != 0 {
		t.Fatalf("the loopback listener handed over a key: %v", box.remembered)
	}
	post(d.Handler(nil), "")
	want := `5e551011-0000-4000-8000-000000000021|\\.\pipe\synthetic-alfa|synthetic-token`
	if len(box.remembered) != 1 || box.remembered[0] != want {
		t.Fatalf("remembered %v", box.remembered)
	}
	// without a key nothing is kept
	req := httptest.NewRequest(http.MethodPost, "/desk/v1/hooks/claude", strings.NewReader(body))
	d.Handler(nil).ServeHTTP(httptest.NewRecorder(), req)
	if len(box.remembered) != 1 {
		t.Fatalf("remembered %v", box.remembered)
	}
}

func TestHeaderSafe(t *testing.T) {
	for v, want := range map[string]bool{"": false, "abc-123_/\\.": true, "a\nb": false, "è": false, strings.Repeat("a", 1025): false} {
		if HeaderSafe(v) != want {
			t.Errorf("HeaderSafe(%q) != %v", v, want)
		}
	}
}
