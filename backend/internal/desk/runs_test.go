package desk

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
	runpkg "github.com/iamstedes/nido/backend/internal/desk/run"
)

// fakeRun is a run's connection that records what it was sent.
type fakeRun struct {
	mu   sync.Mutex
	got  []string
	err  error
	done chan struct{}
	once sync.Once

	session string // what a dialed run says it holds
}

func (f *fakeRun) Send(text string, submit bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	if submit {
		text += "⏎"
	}
	f.got = append(f.got, text)
	return nil
}
func (f *fakeRun) Choose(option int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.got = append(f.got, fmt.Sprintf("choose:%d", option))
	return nil
}
func (f *fakeRun) Reply(text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.got = append(f.got, "reply:"+text)
	return nil
}
func (f *fakeRun) Session() string       { return f.session }
func (f *fakeRun) Done() <-chan struct{} { return f.done }
func (f *fakeRun) Close() error          { f.once.Do(func() { close(f.done) }); return nil }
func (f *fakeRun) sent() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.got...)
}

type fakeRuns struct {
	mu   sync.Mutex
	runs map[string]*fakeRun
	gate map[string]chan struct{} // a dial waits here until closed
}

func (f *fakeRuns) add(id string) *fakeRun {
	f.mu.Lock()
	defer f.mu.Unlock()
	r := &fakeRun{done: make(chan struct{})}
	f.runs[id] = r
	return r
}

func (f *fakeRuns) hold(id string) chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := make(chan struct{})
	f.gate[id] = c
	return c
}

func (f *fakeRuns) dial(id string) (RunConn, error) {
	f.mu.Lock()
	g := f.gate[id]
	f.mu.Unlock()
	if g != nil {
		<-g
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	r := f.runs[id]
	if r == nil {
		return nil, runpkg.ErrGone
	}
	return r, nil
}

func startRunDesk(t *testing.T) (*Desk, *fakeRuns, *httptest.Server, *httptest.Server) {
	t.Helper()
	runs := &fakeRuns{runs: map[string]*fakeRun{}, gate: map[string]chan struct{}{}}
	d := New(Options{Version: "test", Runs: runs.dial})
	stop := make(chan struct{})
	go d.Run(stop)
	for !d.running() {
		time.Sleep(time.Millisecond)
	}
	unix := httptest.NewServer(d.Handler(nil))
	hook := httptest.NewServer(d.HookHandler("tok-123"))
	t.Cleanup(func() { unix.Close(); hook.Close(); close(stop) })
	return d, runs, unix, hook
}

func sendable(d *Desk, key string) bool {
	for _, s := range d.Tree().Sessions {
		if s.Key == key {
			return s.Capabilities.Send
		}
	}
	return false
}

func sendText(t *testing.T, url, node, text string) api.TextResult {
	t.Helper()
	b, _ := json.Marshal(api.TextRequest{Text: text, Submit: true})
	resp, body := post(t, url+"/desk/v1/nodes/"+node+"/text", string(b))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("text: %d %s", resp.StatusCode, body)
	}
	var r api.TextResult
	if err := json.Unmarshal(body, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

const (
	runA = "0123456789abcdef"
	runB = "fedcba9876543210"
)

func TestRunSessionLink(t *testing.T) {
	d, runs, unix, hook := startRunDesk(t)
	a, b := runs.add(runA), runs.add(runB)
	start := func(sid, run string) {
		t.Helper()
		post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, sid, "SessionStart", "source", "startup")), RunHeader, run)
	}
	start("s1", runA)
	start("s2", runB)
	// an http hook can't claim a run: the loopback listener ignores the header
	post(t, hook.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s3", "SessionStart")), TokenHeader, "tok-123", RunHeader, runA)
	// a session started by hand
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s4", "UserPromptSubmit", "prompt", "x")))
	waitFor(t, func() bool {
		return sendable(d, "claude:s1") && sendable(d, "claude:s2") && len(d.Tree().Sessions) == 4
	})
	if sendable(d, "claude:s3") || sendable(d, "claude:s4") {
		t.Fatal("a session no run holds can be sent to")
	}

	if r := sendText(t, unix.URL, "claude:s1", "solo ad A"); r.Status != "sent" {
		t.Fatalf("send to s1: %+v", r)
	}
	if r := sendText(t, unix.URL, "claude:s2", "solo a B"); r.Status != "sent" {
		t.Fatalf("send to s2: %+v", r)
	}
	if r := sendText(t, unix.URL, "claude:s4", "a mano"); r.Status != "fallback" || r.Fallback != "clipboard" {
		t.Fatalf("send to a session started by hand: %+v", r)
	}
	if got := a.sent(); len(got) != 1 || got[0] != "solo ad A⏎" {
		t.Fatalf("run A got %q", got)
	}
	if got := b.sent(); len(got) != 1 || got[0] != "solo a B⏎" {
		t.Fatalf("run B got %q", got)
	}

	// control characters never reach the run
	if r := sendText(t, unix.URL, "claude:s1", "rosso \x1b[31m"); r.Status != "fallback" {
		t.Fatalf("escape sent: %+v", r)
	}
	// a subagent's node: not the session's prompt
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s1", "SubagentStart", "agent_id", "a1b2c3d4e5f6a7b8c", "agent_type", "Explore")))
	waitFor(t, func() bool {
		d.mu.Lock()
		defer d.mu.Unlock()
		_, n := d.find("claude:s1/a1b2c3d4e5f6a7b8c")
		return n != nil
	})
	if r := sendText(t, unix.URL, "claude:s1/a1b2c3d4e5f6a7b8c", "al subagente"); r.Status != "fallback" {
		t.Fatalf("send to a subagent: %+v", r)
	}
	if got := a.sent(); len(got) != 1 {
		t.Fatalf("run A got more: %q", got)
	}

	// /clear: the same run starts a new session; the old one can't be sent to
	post(t, hook.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s1", "SessionEnd", "reason", "clear")), TokenHeader, "tok-123")
	start("s5", runA)
	waitFor(t, func() bool { return sendable(d, "claude:s5") && !sendable(d, "claude:s1") })
	if r := sendText(t, unix.URL, "claude:s1", "vecchia"); r.Status != "fallback" {
		t.Fatalf("send to the cleared session: %+v", r)
	}

	// the run ends: send is false, the text falls back
	b.Close()
	waitFor(t, func() bool { return !sendable(d, "claude:s2") })
	if r := sendText(t, unix.URL, "claude:s2", "dopo la fine"); r.Status != "fallback" {
		t.Fatalf("send after the run ended: %+v", r)
	}
	if got := b.sent(); len(got) != 1 {
		t.Fatalf("run B got more: %q", got)
	}
}

func TestRunAmbiguousAndFailures(t *testing.T) {
	d, runs, unix, _ := startRunDesk(t)
	a, b := runs.add(runA), runs.add(runB)
	// the same session resumed in two runs: neither is typed into
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s1", "SessionStart")), RunHeader, runA)
	waitFor(t, func() bool { return sendable(d, "claude:s1") })
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s1", "SessionStart", "source", "resume")), RunHeader, runB)
	waitFor(t, func() bool { return !sendable(d, "claude:s1") })
	if r := sendText(t, unix.URL, "claude:s1", "a chi?"); r.Status != "fallback" {
		t.Fatalf("ambiguous send: %+v", r)
	}
	if len(a.sent())+len(b.sent()) != 0 {
		t.Fatal("an ambiguous message was typed")
	}
	// one of them ends: the other holds the session alone again
	a.Close()
	waitFor(t, func() bool { return sendable(d, "claude:s1") })

	// a delivery that can't be confirmed is reported, not retried
	b.mu.Lock()
	b.err = runpkg.ErrUnconfirmed
	b.mu.Unlock()
	if r := sendText(t, unix.URL, "claude:s1", "forse"); r.Status != "fallback" || r.Reason != runpkg.ErrUnconfirmed.Error() {
		t.Fatalf("unconfirmed: %+v", r)
	}
	// a run that isn't there (no socket) is never linked
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s9", "SessionStart")), RunHeader, "aaaaaaaaaaaaaaaa")
	// nor is a malformed id
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s8", "SessionStart")), RunHeader, "../../x")
	waitFor(t, func() bool { return len(d.Tree().Sessions) == 3 })
	time.Sleep(50 * time.Millisecond)
	if sendable(d, "claude:s9") || sendable(d, "claude:s8") {
		t.Fatal("a session linked to no live run")
	}
	// the session ends: no more send
	b.mu.Lock()
	b.err = nil
	b.mu.Unlock()
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s1", "SessionEnd")))
	waitFor(t, func() bool { return !sendable(d, "claude:s1") })
	if r := sendText(t, unix.URL, "claude:s1", "finita"); r.Status != "fallback" {
		t.Fatalf("send to an ended session: %+v", r)
	}
}

// Without a dialer (the mock, tests) nothing can be sent.
func TestNoRunsNoSend(t *testing.T) {
	d, unix, _ := startDesk(t, Config{})
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s1", "SessionStart")), RunHeader, runA)
	waitFor(t, func() bool { return len(d.Tree().Sessions) == 1 })
	if sendable(d, "claude:s1") {
		t.Fatal("send without runs")
	}
	if r := sendText(t, unix.URL, "claude:s1", "x"); r.Status != "fallback" {
		t.Fatalf("%+v", r)
	}
}

// A draft is never typed while a tool approval or a question waits in the
// session: its "1" and Enter could answer the dialog.
func TestRunNoSendWhileApprovalOrQuestionWaits(t *testing.T) {
	d, runs, unix, hook := startRunDesk(t)
	link := func(sid string) *fakeRun {
		t.Helper()
		id := runpkg.NewID()
		r := runs.add(id)
		post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, sid, "SessionStart")), RunHeader, id)
		post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, sid, "UserPromptSubmit", "prompt", "vai")))
		waitFor(t, func() bool { return sendable(d, "claude:"+sid) })
		return r
	}
	notify := func(sid, typ, msg string) {
		post(t, hook.URL+"/desk/v1/hooks/claude", string(hookJSON(t, sid, "Notification",
			"notification_type", typ, "message", msg)), TokenHeader, "tok-123")
	}
	attention := func(sid, kind string) bool {
		for _, s := range d.Tree().Sessions {
			if s.Key == "claude:"+sid {
				a := s.Nodes[0].Attention
				return s.Nodes[0].State == api.NeedsAttention && a != nil && a.Kind == kind
			}
		}
		return false
	}

	// an open permission request, held by the broker
	perm := link("s-perm")
	held := make(chan struct{})
	go func() {
		defer close(held)
		post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s-perm", "PermissionRequest",
			"tool_name", "Bash", "tool_input", map[string]any{"command": "make"})))
	}()
	waitFor(t, func() bool { return len(d.Tree().Permissions) == 1 })
	if sendable(d, "claude:s-perm") {
		t.Fatal("send=true with a permission request open")
	}
	if r := sendText(t, unix.URL, "claude:s-perm", "1"); r.Status != "fallback" || r.Reason != errWaiting.Error() {
		t.Fatalf("open permission: %+v", r)
	}
	if got := perm.sent(); len(got) != 0 {
		t.Fatalf("typed while a permission was open: %q", got)
	}
	d.Decide(d.Tree().Permissions[0].ID, api.Decision{Decision: "allow"})
	<-held

	// a permission dialog the deck no longer holds (its wait expired, or
	// seen only through Notification): still in the terminal
	exp := link("s-exp")
	notify("s-exp", "permission_prompt", "Claude needs your permission to use Bash")
	waitFor(t, func() bool { return attention("s-exp", "permission") })
	if len(d.Tree().Permissions) != 0 || sendable(d, "claude:s-exp") {
		t.Fatal("send=true with a permission dialog in the terminal")
	}
	if r := sendText(t, unix.URL, "claude:s-exp", "ok"); r.Status != "fallback" || r.Reason != errWaiting.Error() {
		t.Fatalf("expired permission: %+v", r)
	}
	// answered in the terminal: the next tool event clears it, send is back
	post(t, hook.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s-exp", "PostToolUse", "tool_name", "Bash")), TokenHeader, "tok-123")
	waitFor(t, func() bool { return sendable(d, "claude:s-exp") })

	// a question (AskUserQuestion)
	q := link("s-q")
	post(t, hook.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s-q", "PreToolUse", "tool_name", "AskUserQuestion",
		"tool_input", map[string]any{"questions": []any{map[string]any{"question": "quale?", "options": []any{map[string]any{"label": "uno"}}}}})), TokenHeader, "tok-123")
	waitFor(t, func() bool { return attention("s-q", "question") })
	if sendable(d, "claude:s-q") {
		t.Fatal("send=true with a question waiting")
	}
	if r := sendText(t, unix.URL, "claude:s-q", "uno"); r.Status != "fallback" || r.Reason != errWaiting.Error() {
		t.Fatalf("question: %+v", r)
	}

	// waiting for input: that's what a message is for
	in := link("s-in")
	notify("s-in", "elicitation_dialog", "Claude is waiting for your input")
	waitFor(t, func() bool { return attention("s-in", "input") })
	if !sendable(d, "claude:s-in") {
		t.Fatal("send=false while Claude waits for input")
	}
	if r := sendText(t, unix.URL, "claude:s-in", "ecco"); r.Status != "sent" {
		t.Fatalf("input: %+v", r)
	}
	if len(perm.sent())+len(exp.sent())+len(q.sent()) != 0 || len(in.sent()) != 1 {
		t.Fatalf("typed: perm %q exp %q q %q in %q", perm.sent(), exp.sent(), q.sent(), in.sent())
	}
}

// A second terminal claiming the session while it is still connecting
// makes the target uncertain at once: nothing goes to the first one.
func TestRunPendingClaimIsAmbiguous(t *testing.T) {
	d, runs, unix, _ := startRunDesk(t)
	a, b := runs.add(runA), runs.add(runB)
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s1", "SessionStart")), RunHeader, runA)
	waitFor(t, func() bool { return sendable(d, "claude:s1") })

	gate := runs.hold(runB)
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s1", "SessionStart", "source", "resume")), RunHeader, runB)
	waitFor(t, func() bool { return !sendable(d, "claude:s1") })
	if r := sendText(t, unix.URL, "claude:s1", "a chi?"); r.Status != "fallback" || r.Reason != errTwoRuns.Error() {
		t.Fatalf("send with a second run connecting: %+v", r)
	}
	close(gate)
	time.Sleep(20 * time.Millisecond)
	if r := sendText(t, unix.URL, "claude:s1", "a chi?"); r.Status != "fallback" || r.Reason != errTwoRuns.Error() {
		t.Fatalf("send with two runs: %+v", r)
	}
	a.Close()
	waitFor(t, func() bool { return sendable(d, "claude:s1") })
	if r := sendText(t, unix.URL, "claude:s1", "a B"); r.Status != "sent" {
		t.Fatalf("send to the run left: %+v", r)
	}
	if len(a.sent()) != 0 || len(b.sent()) != 1 {
		t.Fatalf("typed: A %q, B %q", a.sent(), b.sent())
	}

	// a lone run still connecting: not yet; once connected, sent
	g2 := runs.hold("1111111111111111")
	c := runs.add("1111111111111111")
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s2", "SessionStart")), RunHeader, "1111111111111111")
	waitFor(t, func() bool { return len(d.Tree().Sessions) == 2 })
	if r := sendText(t, unix.URL, "claude:s2", "presto"); r.Status != "fallback" || r.Reason != errConnecting.Error() {
		t.Fatalf("send while connecting: %+v", r)
	}
	close(g2)
	waitFor(t, func() bool { return sendable(d, "claude:s2") })
	if r := sendText(t, unix.URL, "claude:s2", "ora"); r.Status != "sent" || len(c.sent()) != 1 {
		t.Fatalf("send once connected: %+v %q", r, c.sent())
	}

	// a dial that fails drops its link: it doesn't block the session for good
	g3 := runs.hold("2222222222222222") // no such run: the dial fails once released
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s2", "SessionStart", "source", "resume")), RunHeader, "2222222222222222")
	waitFor(t, func() bool { return !sendable(d, "claude:s2") })
	close(g3)
	waitFor(t, func() bool { return sendable(d, "claude:s2") })
	if r := sendText(t, unix.URL, "claude:s2", "di nuovo"); r.Status != "sent" || len(c.sent()) != 2 {
		t.Fatalf("send after a failed dial: %+v %q", r, c.sent())
	}
}
