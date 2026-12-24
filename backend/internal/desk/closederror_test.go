package desk

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// failing is a desk whose sessions fail and close, as the hooks of a real
// `claude -p` with an unknown model tell it (Claude Code 2.1.358 on Linux).
type failing struct {
	*testing.T
	*Desk
	c *clock
}

func newFailing(t *testing.T) failing {
	c := &clock{t: time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)}
	return failing{t, New(Options{Now: c.now}), c}
}

func (f failing) send(sid, name string, kv ...any) {
	f.Helper()
	f.c.t = f.c.t.Add(time.Second)
	ev, err := ParseClaude(hookJSON(f.T, sid, name, kv...))
	if err != nil {
		f.Fatal(err)
	}
	f.Apply(ev)
}

const unknownModel = "There's an issue with the selected model (nope)."

func (f failing) fail(sid string) {
	f.Helper()
	f.send(sid, "UserPromptSubmit", "prompt", "sum the totals")
	f.send(sid, "StopFailure", "error", "model_not_found", "last_assistant_message", unknownModel)
}

func (f failing) end(sid string) { f.Helper(); f.send(sid, "SessionEnd", "reason", "other") }

func (f failing) later(d time.Duration) { f.c.t = f.c.t.Add(d); f.sweep(f.c.t) }

// session is the session as the app gets it; nil when it left.
func (f failing) session(sid string) *api.SessionTree {
	for _, s := range f.Tree().Sessions {
		if s.Key == "claude:"+sid {
			return &s
		}
	}
	return nil
}

// reason is the unread error of a closed session, "" when there is none.
func (f failing) reason(sid string) string {
	f.Helper()
	s := f.session(sid)
	if s == nil || !s.Ended || s.Nodes[0].Attention == nil {
		return ""
	}
	if s.Nodes[0].Attention.Kind != "error" {
		f.Errorf("a closed session asks for %s", s.Nodes[0].Attention.Kind)
	}
	return s.Nodes[0].Attention.Detail
}

func TestErrorStaysAfterTheClose(t *testing.T) {
	f := newFailing(t)
	f.fail("s1")
	f.end("s1")
	s := f.session("s1")
	if got := f.reason("s1"); got != unknownModel {
		t.Fatalf("reason %q", got)
	}
	if n := s.Nodes[0]; n.State != api.Completed || n.EndedAt == nil || !n.EndedAt.Equal(f.c.t) {
		t.Errorf("state %s, ended at %v", n.State, n.EndedAt)
	}
	f.later(3 * time.Hour)
	if f.reason("s1") == "" {
		t.Error("it left before it was read")
	}
	f.later(21*time.Hour + time.Minute)
	if f.session("s1") != nil {
		t.Error("still there after a day")
	}
}

// Claude Code doesn't wait for the StopFailure hook: the end may overtake it.
func TestErrorAfterTheClose(t *testing.T) {
	f := newFailing(t)
	failure := func() {
		f.send("s1", "StopFailure", "error", "model_not_found", "last_assistant_message", unknownModel)
	}
	f.send("s1", "UserPromptSubmit", "prompt", "sum the totals")
	f.end("s1")
	failure()
	if s := f.session("s1"); f.reason("s1") != unknownModel || s.Nodes[0].State != api.Completed {
		t.Fatalf("%+v", s.Nodes[0])
	}
	if h := f.History(api.HistoryQuery{Q: "selected model"}); len(h.Events) != 1 {
		t.Errorf("history: %+v", h.Events)
	}
	f.Seen("claude:s1")
	f.later(time.Minute)
	failure()
	if f.reason("s1") != "" {
		t.Error("an error long after the end came back")
	}
}

// Read, it stays as long as a session that has just ended, without the reason.
func TestReadErrorLeaves(t *testing.T) {
	f := newFailing(t)
	f.fail("s1")
	f.end("s1")
	f.later(3 * time.Hour)
	f.Seen("claude:s1")
	if f.session("s1") == nil || f.reason("s1") != "" {
		t.Fatal("read: the session stays a while, its reason doesn't")
	}
	f.later(11 * time.Minute)
	if f.session("s1") != nil {
		t.Error("it didn't leave")
	}
	h := f.History(api.HistoryQuery{Q: "selected model"})
	if len(h.Events) != 1 || h.Events[0].Reason != "error" {
		t.Errorf("the history lost it: %+v", h.Events)
	}
}

func TestNothingLeftBehind(t *testing.T) {
	for name, story := range map[string]func(f failing){
		"no error": func(f failing) {
			f.send("s1", "UserPromptSubmit", "prompt", "hi")
			f.send("s1", "Stop", "last_assistant_message", "done")
			f.end("s1")
		},
		"closed at a question": func(f failing) {
			f.send("s1", "PreToolUse", "tool_name", "AskUserQuestion", "tool_use_id", "t1", "tool_input",
				map[string]any{"questions": []any{map[string]any{"question": "Which?", "options": []any{map[string]any{"label": "A"}}}}})
			f.end("s1")
		},
		"recovered": func(f failing) {
			f.fail("s1")
			f.send("s1", "UserPromptSubmit", "prompt", "again")
			f.send("s1", "Stop", "last_assistant_message", "done")
			f.end("s1")
		},
		"recovering": func(f failing) {
			f.fail("s1")
			f.send("s1", "UserPromptSubmit", "prompt", "again")
			f.end("s1")
		},
		"seen while open": func(f failing) {
			f.fail("s1")
			f.Seen("claude:s1")
			f.Seen("claude:s1")
			f.end("s1")
		},
		"closed by hand after the error": func(f failing) {
			f.fail("s1")
			f.send("s1", "SessionEnd", "reason", "prompt_input_exit")
		},
		"resumed after the close": func(f failing) {
			f.fail("s1")
			f.end("s1")
			f.send("s1", "SessionStart", "source", "resume")
			f.end("s1")
		},
		"prompted after the close": func(f failing) {
			f.fail("s1")
			f.end("s1")
			f.send("s1", "UserPromptSubmit", "prompt", "again")
			f.end("s1")
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFailing(t)
			story(f)
			if s := f.session("s1"); s == nil || !s.Ended || s.Nodes[0].Attention != nil {
				t.Fatalf("%+v", s)
			}
			f.later(11 * time.Minute)
			if f.session("s1") != nil {
				t.Error("it didn't leave")
			}
		})
	}
}

// An error seen says nothing of the next one.
func TestNewErrorAfterOneSeen(t *testing.T) {
	f := newFailing(t)
	f.fail("s1")
	f.Seen("claude:s1")
	f.fail("s1")
	f.end("s1")
	if f.reason("s1") == "" {
		t.Error("the second error was never seen")
	}
	f.Seen("claude:s1")
	f.fail("s1") // `claude -p --resume` failing again
	f.end("s1")
	if f.reason("s1") == "" {
		t.Error("the third error was never seen")
	}
}

// A killed Claude: its unread error stays, and without one no reason is made up.
func TestKilledSession(t *testing.T) {
	f := newFailing(t)
	f.fail("failed")
	f.send("working", "UserPromptSubmit", "prompt", "hi")
	f.gone = func(int) bool { return true }
	f.mu.Lock()
	for _, s := range f.sessions {
		s.PID = 700
	}
	f.mu.Unlock()
	f.later(time.Second)
	if f.reason("failed") != unknownModel {
		t.Error("the unread error went with the process")
	}
	if s := f.session("working"); s == nil || !s.Ended || s.Nodes[0].Attention != nil {
		t.Errorf("%+v", s)
	}
}

func TestManyFailuresKeepTheLast(t *testing.T) {
	f := newFailing(t)
	for i := range 40 {
		sid := fmt.Sprint("s", i)
		f.fail(sid)
		f.end(sid)
	}
	if n := len(f.Tree().Sessions); n != maxClosedErrors || f.reason("s39") == "" || f.session("s0") != nil {
		t.Fatalf("%d sessions", n)
	}
	f.mu.Lock()
	kept := len(f.sessions)
	f.mu.Unlock()
	if kept != maxClosedErrors {
		t.Errorf("%d sessions in memory", kept)
	}
	// one read makes room for none of the others, and is not counted
	f.Seen("claude:s39")
	f.fail("last")
	f.end("last")
	if f.session("s39") == nil || f.reason("s36") == "" || f.reason("last") == "" {
		t.Error("the read one is counted, or left at once")
	}
}

func TestClosedErrorTakesNothing(t *testing.T) {
	f := newFailing(t)
	f.runs = newRunLinks(nil, func() {})
	srv := httptest.NewServer(f.Handler(nil))
	defer srv.Close()
	f.send("s1", "UserPromptSubmit", "prompt", "hi")
	ev, _ := ParseClaude(hookJSON(t, "s1", "PermissionRequest", "tool_name", "Bash", "tool_input", map[string]any{"command": "ls"}))
	w := f.Apply(ev)
	if w == nil {
		t.Fatal("no request")
	}
	id := f.Tree().Permissions[0].ID
	f.send("s1", "StopFailure", "error", "rate_limit")
	f.end("s1")

	if c := f.session("s1").Capabilities; c.Send || c.Choose || c.Focus || c.Status || c.SendBlock != api.BlockEnded {
		t.Errorf("%+v", c)
	}
	if n := len(f.Tree().Permissions); n != 0 {
		t.Errorf("%d requests open", n)
	}
	if res, _ := post(t, srv.URL+"/desk/v1/permissions/"+id, `{"decision":"allow"}`); res.StatusCode < 400 {
		t.Errorf("approved: %d", res.StatusCode)
	}
	res, body := post(t, srv.URL+"/desk/v1/nodes/claude:s1/text", `{"text":"hi","submit":true}`)
	if res.StatusCode != 200 || !strings.Contains(string(body), `"fallback"`) {
		t.Errorf("text: %d %s", res.StatusCode, body)
	}
	_, body = post(t, srv.URL+"/desk/v1/nodes/claude:s1/choice", `{"question":"q","detail":"d","option":1}`)
	if !strings.Contains(string(body), `"not_sent"`) {
		t.Errorf("choice: %s", body)
	}
	if f.reason("s1") != "rate_limit" {
		t.Error("asking for what can't be done counts as reading")
	}
	if res, body := post(t, srv.URL+"/desk/v1/nodes/claude:s1/seen", ""); res.StatusCode != http.StatusNoContent || len(body) != 0 {
		t.Errorf("seen: %d %s", res.StatusCode, body)
	}
	if f.reason("s1") != "" {
		t.Error("dismissed, and still there")
	}
}

// A paired computer sees the reason, and can't dismiss it here.
func TestPairedSeesClosedError(t *testing.T) {
	f := newFailing(t)
	f.fail("s1")
	f.end("s1")
	srv := httptest.NewServer(f.SharedHandler())
	defer srv.Close()
	res, err := http.Get(srv.URL + "/desk/v1/tree")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	var tree api.Tree
	if err := json.Unmarshal(body, &tree); err != nil || tree.Sessions[0].Nodes[0].Attention == nil {
		t.Fatalf("%v %s", err, body)
	}
	if res, _ := post(t, srv.URL+"/desk/v1/nodes/claude:s1/seen", ""); res.StatusCode != http.StatusNotFound {
		t.Errorf("seen: %d", res.StatusCode)
	}
	if f.reason("s1") == "" {
		t.Error("dismissed from the other computer")
	}
}

// The reason is redacted and cut like any other text of a hook.
func TestClosedErrorIsRedacted(t *testing.T) {
	f := newFailing(t)
	f.send("s1", "UserPromptSubmit", "prompt", "hi")
	f.send("s1", "StopFailure", "error", "authentication_failed", "last_assistant_message",
		"bad key sk-ant-REDACTED "+strings.Repeat("x", 3000))
	f.end("s1")
	got := f.reason("s1")
	if got == "" || strings.Contains(got, "AAAABBBB") || len(got) > 1010 {
		t.Errorf("%d bytes: %.80s", len(got), got)
	}
}

// Nothing is on disk: a new service knows nothing, and a late end tells it nothing.
func TestRestartForgetsClosedErrors(t *testing.T) {
	f := newFailing(t)
	f.fail("s1")
	f = newFailing(t)
	if len(f.Tree().Sessions) != 0 {
		t.Fatal("a new service has sessions")
	}
	f.end("s1")
	if f.reason("s1") != "" {
		t.Error("a reason nobody told it")
	}
}
