package desk

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// Claude Code runs several tool calls of one message at once ("PostToolUse
// fires concurrently when Claude makes parallel tool calls", hooks reference):
// what another call does says nothing of a dialog still open in the tool.

const parallelSID = "5e551011-0000-4000-8000-0000000000d1"

type parallelRig struct {
	t   *testing.T
	d   *Desk
	log string
}

func newParallelRig(t *testing.T) parallelRig {
	r := parallelRig{t, New(Options{}), filepath.Join(t.TempDir(), parallelSID+".jsonl")}
	r.send("UserPromptSubmit", "prompt", "leggi le due pagine")
	return r
}

func (r parallelRig) send(name string, kv ...any) *Wait {
	r.t.Helper()
	ev, err := ParseClaude(hookJSON(r.t, parallelSID, name, append(kv, "transcript_path", r.log)...))
	if err != nil {
		r.t.Fatal(err)
	}
	return r.d.Apply(ev)
}

func call(tool, id, arg string) []any {
	return []any{"tool_name", tool, "tool_use_id", id, "tool_input", map[string]any{"url": arg}}
}

// ask is a PermissionRequest: it has no tool_use_id.
func (r parallelRig) ask(tool, arg string) *Wait {
	r.t.Helper()
	w := r.send("PermissionRequest", "tool_name", tool, "tool_input", map[string]any{"url": arg})
	if w == nil {
		r.t.Fatal("the request was not held")
	}
	return w
}

// waiting checks that the parent still waits for a permission, on request id
// ("": the tool's own dialog), and that nothing may be typed into the session.
func (r parallelRig) waiting(when, id string) {
	r.t.Helper()
	n := r.d.Tree().Sessions[0].Nodes[0]
	if n.State != api.NeedsAttention || n.Attention == nil || n.Attention.Kind != "permission" || n.Attention.RequestID != id {
		r.t.Fatalf("%s: state %s attention %+v, want the permission %q", when, n.State, n.Attention, id)
	}
	r.d.mu.Lock()
	defer r.d.mu.Unlock()
	if !r.d.awaitingAnswer(r.d.sessions["claude:"+parallelSID]) {
		r.t.Fatalf("%s: text could be typed into the open dialog", when)
	}
}

func (r parallelRig) working(when string) {
	r.t.Helper()
	if n := r.d.Tree().Sessions[0].Nodes[0]; n.State != api.Working || n.Attention != nil {
		r.t.Fatalf("%s: state %s attention %+v, want working", when, n.State, n.Attention)
	}
}

func TestParallelCallEndingKeepsTheDialogOpen(t *testing.T) {
	r := newParallelRig(t)
	r.send("PreToolUse", call("WebFetch", "tu_a", "https://a.example")...)
	r.send("PreToolUse", call("Read", "tu_b", "/tmp/b")...)
	w := r.ask("WebFetch", "https://a.example")
	r.send("PostToolUse", call("Read", "tu_b", "/tmp/b")...)
	r.waiting("another call ended", w.ID)

	r.d.settle(w.ID, api.PermExpired, "timeout") // the tool's dialog is still there
	r.waiting("expired", "")

	r.send("PostToolUse", call("WebFetch", "tu_a", "https://a.example")...)
	r.working("its own call ended")
}

func TestParallelRequestsAreBothOpen(t *testing.T) {
	r := newParallelRig(t)
	r.send("PreToolUse", call("WebFetch", "tu_a", "https://a.example")...)
	r.send("PreToolUse", call("WebFetch", "tu_b", "https://b.example")...)
	a := r.ask("WebFetch", "https://a.example")
	b := r.ask("WebFetch", "https://b.example")
	if n := len(r.d.Tree().Permissions); n != 2 {
		t.Fatalf("%d open requests, want 2", n)
	}
	r.waiting("two asked", a.ID)
	if code, err := r.d.Decide(b.ID, api.Decision{Decision: "allow"}); code != 204 {
		t.Fatalf("second: %d %v", code, err)
	}
	r.waiting("the second decided", a.ID)
	r.send("PostToolUse", call("WebFetch", "tu_b", "https://b.example")...)
	r.waiting("the second ended", a.ID)
	if code, err := r.d.Decide(a.ID, api.Decision{Decision: "deny"}); code != 204 {
		t.Fatalf("first: %d %v", code, err)
	}
	r.working("both decided")
}

// The first request's wait ran out: its dialog is in the tool. Deciding the
// second one does not answer it.
func TestExpiredDialogOutlivesAnotherDecision(t *testing.T) {
	r := newParallelRig(t)
	r.send("PreToolUse", call("WebFetch", "tu_a", "https://a.example")...)
	r.send("PreToolUse", call("WebFetch", "tu_b", "https://b.example")...)
	a := r.ask("WebFetch", "https://a.example")
	b := r.ask("WebFetch", "https://b.example")
	r.d.settle(a.ID, api.PermExpired, "timeout")
	r.waiting("the first expired: the deck shows the one it can answer", b.ID)
	r.d.Decide(b.ID, api.Decision{Decision: "allow"})
	r.waiting("the second decided", "")
	r.send("Stop", "background_tasks", []any{})
	if n := r.d.Tree().Sessions[0].Nodes[0]; n.State != api.Completed {
		t.Fatalf("after the turn: %s", n.State)
	}
}

// Claude starts a call as soon as it is written, so a parallel call may start
// after the dialog of the one before it opened. The transcript tells it from
// an agent that went on: there the first call has its result.
func TestParallelCallStartedAfterTheDialog(t *testing.T) {
	r := newParallelRig(t)
	use := func(id string) string {
		return fmt.Sprintf(`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":%q,"name":"WebFetch","input":{}}]}}`+"\n", id)
	}
	appendFile(t, r.log, use("tu_a"))
	r.send("PreToolUse", call("WebFetch", "tu_a", "https://a.example")...)
	w := r.ask("WebFetch", "https://a.example")
	appendFile(t, r.log, use("tu_b"))
	r.send("PreToolUse", call("Read", "tu_b", "/tmp/b")...)
	r.waiting("a parallel call started", w.ID)
	r.send("PostToolUse", call("Read", "tu_b", "/tmp/b")...)
	r.waiting("and ended", w.ID)

	// denied in the tool: no hook says so (M8), the log has the result
	appendFile(t, r.log, `{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"tu_a","is_error":true,"content":"no"}]}}`+"\n")
	r.send("PreToolUse", call("Read", "tu_c", "/tmp/c")...)
	r.working("the agent went on")
	if n := len(r.d.Tree().Permissions); n != 0 {
		t.Fatalf("%d open requests left", n)
	}
}

func TestParallelCallKeepsTheQuestionOpen(t *testing.T) {
	r := newParallelRig(t)
	q := []any{"tool_name", "AskUserQuestion", "tool_use_id", "tu_q", "tool_input",
		map[string]any{"questions": []any{map[string]any{"question": "Quale?", "options": []any{map[string]any{"label": "A"}}}}}}
	r.send("PreToolUse", call("Read", "tu_b", "/tmp/b")...)
	r.send("PreToolUse", q...)
	r.send("PostToolUse", call("Read", "tu_b", "/tmp/b")...)
	if n := r.d.Tree().Sessions[0].Nodes[0]; n.State != api.NeedsAttention || n.Attention.Kind != "question" {
		t.Fatalf("state %s attention %+v, want the question", n.State, n.Attention)
	}
	r.send("PostToolUse", q...)
	r.working("answered")
}

// The two dialogs of parallel calls reach the person one journal event each.
func TestParallelRequestsJournal(t *testing.T) {
	r := newParallelRig(t)
	r.send("PreToolUse", call("WebFetch", "tu_a", "https://a.example")...)
	r.send("PreToolUse", call("WebFetch", "tu_b", "https://b.example")...)
	a, b := r.ask("WebFetch", "https://a.example"), r.ask("WebFetch", "https://b.example")
	r.d.Decide(a.ID, api.Decision{Decision: "allow"})
	r.d.Decide(b.ID, api.Decision{Decision: "allow"})
	got := map[string]int{}
	for _, e := range r.d.JournalAfter(0) {
		got[e.Kind+" "+e.RequestID]++
	}
	for _, id := range []string{a.ID, b.ID} {
		if got["needs_you "+id] != 1 || got["permission_closed "+id] != 1 {
			t.Fatalf("journal %v", got)
		}
	}
	if len(got) != 4 {
		t.Fatalf("journal %v", got)
	}
}

// A subagent stopped with Esc, or whose SubagentStop was lost, is not at work for good.
func TestInterruptWithAForegroundSubagentSettles(t *testing.T) {
	sid := "5e551011-0000-4000-8000-0000000000d2"
	log := filepath.Join(t.TempDir(), sid+".jsonl")
	c := &clock{t: time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)}
	d := New(Options{Now: c.now})
	run(t, d, c, api.HarnessClaude, sid, []step{
		{"UserPromptSubmit", []any{"prompt", "x", "transcript_path", log}, nil},
		{"PreToolUse", []any{"tool_name", "Agent", "tool_use_id", "tu1", "tool_input", map[string]any{"subagent_type": "Explore"}}, nil},
		{"SubagentStart", []any{"agent_id", "a1", "agent_type", "Explore"}, map[string]api.State{"": api.Working, "a1": api.Working}},
	})
	appendFile(t, log, fmt.Sprintf(`{"type":"user","timestamp":%q,"message":{"role":"user","content":[{"type":"text","text":"[Request interrupted by user for tool use]"}]}}`+"\n",
		c.t.Add(time.Second).Format(time.RFC3339Nano)))
	d.settleTurns(c.t.Add(2 * time.Minute))
	for _, n := range d.Tree().Sessions[0].Nodes {
		if n.State == api.Working || n.EndedAt == nil {
			t.Errorf("%s after the interrupt: %s", n.AgentType, n.State)
		}
	}
	for _, e := range d.JournalAfter(0) {
		if e.Kind == api.JournalTaskDone || e.Kind == api.JournalSubagentDone {
			t.Errorf("an interrupt announced as %s", e.Kind)
		}
	}
}

// A background subagent works on after Esc: its session is still at work.
func TestInterruptWithABackgroundSubagentWorksOn(t *testing.T) {
	sid := "5e551011-0000-4000-8000-0000000000d3"
	log := filepath.Join(t.TempDir(), sid+".jsonl")
	c := &clock{t: time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)}
	d := New(Options{Now: c.now})
	run(t, d, c, api.HarnessClaude, sid, []step{
		{"UserPromptSubmit", []any{"prompt", "x", "transcript_path", log}, nil},
		{"SubagentStart", []any{"agent_id", "a1", "agent_type", "Explore"}, nil},
		{"PostToolUse", []any{"tool_name", "Agent", "tool_use_id", "tu1", "tool_response", map[string]any{"status": "async_launched", "agentId": "a1"}}, nil},
	})
	appendFile(t, log, fmt.Sprintf(`{"type":"user","timestamp":%q,"message":{"role":"user","content":[{"type":"text","text":"[Request interrupted by user]"}]}}`+"\n",
		c.t.Add(time.Second).Format(time.RFC3339Nano)))
	d.settleTurns(c.t.Add(2 * time.Minute))
	if n := d.Tree().Sessions[0].Nodes; n[0].State != api.Working || n[1].State != api.Working {
		t.Errorf("states %s %s, want both working", n[0].State, n[1].State)
	}
}

// A permission asked next to an open question covers it, and gives it back.
func TestQuestionOutlivesAParallelPermission(t *testing.T) {
	r := newParallelRig(t)
	q := []any{"tool_name", "AskUserQuestion", "tool_use_id", "tu_q", "tool_input",
		map[string]any{"questions": []any{map[string]any{"question": "Quale?", "options": []any{map[string]any{"label": "A"}}}}}}
	r.send("PreToolUse", call("WebFetch", "tu_a", "https://a.example")...)
	r.send("PreToolUse", q...)
	w := r.ask("WebFetch", "https://a.example")
	r.waiting("asked next to the question", w.ID)
	r.d.Decide(w.ID, api.Decision{Decision: "allow"})
	r.send("PostToolUse", call("WebFetch", "tu_a", "https://a.example")...)
	if n := r.d.Tree().Sessions[0].Nodes[0]; n.State != api.NeedsAttention || n.Attention.Kind != "question" {
		t.Fatalf("state %s attention %+v, want the question", n.State, n.Attention)
	}
	r.send("PostToolUse", q...)
	r.working("answered")
}

// A prompt after Esc ends the subagent that waited in a dialog: its request is
// closed with it, or it would hold the session back with no node to show it.
func TestNewTaskClosesTheRequestsOfTheSubagentsItEnds(t *testing.T) {
	start := func(r parallelRig) {
		r.send("PreToolUse", "tool_name", "Agent", "tool_use_id", "tu1", "tool_input", map[string]any{"subagent_type": "Explore"})
		r.send("SubagentStart", "agent_id", "a1", "agent_type", "Explore")
	}
	for name, before := range map[string]func(parallelRig){
		"interrupted": start,
		"already ended": func(r parallelRig) { // the request overtaken by the subagent's end
			start(r)
			r.send("SubagentStop", "agent_id", "a1", "agent_type", "Explore")
			r.send("Stop", "background_tasks", []any{})
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newParallelRig(t)
			before(r)
			w := r.send("PermissionRequest", "agent_id", "a1", "agent_type", "Explore", "tool_name", "WebFetch",
				"tool_input", map[string]any{"url": "https://a.example"})
			if w == nil {
				t.Fatal("the request was not held")
			}
			r.send("UserPromptSubmit", "prompt", "altro")
			tree := r.d.Tree()
			if len(tree.Permissions) != 0 || len(tree.Sessions[0].Nodes) != 1 {
				t.Fatalf("%d open requests, %d nodes", len(tree.Permissions), len(tree.Sessions[0].Nodes))
			}
			select {
			case answer := <-w.ch:
				if answer != nil {
					t.Errorf("the hook was given a decision: %s", answer)
				}
			default:
				t.Error("the hook still waits")
			}
			if code, _ := r.d.Decide(w.ID, api.Decision{Decision: "allow"}); code != 409 {
				t.Errorf("a late decision: %d, want 409", code)
			}
			r.working("the new task")
			r.d.mu.Lock()
			if r.d.awaitingAnswer(r.d.sessions["claude:"+parallelSID]) {
				t.Error("the session can't be written to")
			}
			r.d.mu.Unlock()
			closed := 0
			for _, e := range r.d.JournalAfter(0) {
				if e.Kind == api.JournalPermissionClosed && e.RequestID == w.ID && e.Reason == api.PermAnsweredElsewhere {
					closed++
				}
			}
			if closed != 1 {
				t.Errorf("%d permission_closed, want 1", closed)
			}
		})
	}
}

// The question comes back when the permission that covered it ends after its
// wait ran out, however its end is told, and not when it was already answered.
func TestQuestionOutlivesAnExpiredPermission(t *testing.T) {
	q := []any{"tool_name", "AskUserQuestion", "tool_use_id", "tu_q", "tool_input",
		map[string]any{"questions": []any{map[string]any{"question": "Quale?", "options": []any{map[string]any{"label": "A"}}}}}}
	a, b := call("WebFetch", "tu_a", "https://a.example"), call("WebFetch", "tu_b", "https://b.example")
	use := func(id string) string {
		return fmt.Sprintf(`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":%q,"name":"X","input":{}}]}}`+"\n", id)
	}
	for _, c := range []struct {
		name     string
		two      bool // b asks too
		answered bool
		end      func(parallelRig)
	}{
		{name: "its call ended", end: func(r parallelRig) { r.send("PostToolUse", a...) }},
		{name: "its call failed", end: func(r parallelRig) { r.send("PostToolUseFailure", a...) }},
		{name: "denied", end: func(r parallelRig) { r.send("PermissionDenied", a...) }},
		{name: "a call started next to the question", end: func(r parallelRig) {
			appendFile(r.t, r.log, use("tu_a")+use("tu_q")+
				`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"tu_a","is_error":true,"content":"no"}]}}`+"\n")
			r.send("PreToolUse", call("Read", "tu_c", "/tmp/c")...)
		}},
		{name: "two expired", two: true, end: func(r parallelRig) {
			r.send("PostToolUse", a...)
			r.waiting("one of two ended", "")
			r.send("PostToolUse", b...)
		}},
		{name: "already answered", answered: true, end: func(r parallelRig) { r.send("PostToolUse", a...) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newParallelRig(t)
			r.send("PreToolUse", a...)
			if c.two {
				r.send("PreToolUse", b...)
			}
			r.send("PreToolUse", q...)
			root := r.d.sessions["claude:"+parallelSID].root()
			root.answered = c.answered
			r.d.settle(r.ask("WebFetch", "https://a.example").ID, api.PermExpired, "timeout")
			if c.two {
				r.d.settle(r.ask("WebFetch", "https://b.example").ID, api.PermExpired, "timeout")
			}
			r.waiting("expired", "")
			c.end(r)
			if c.answered {
				r.working("the question was answered")
				return
			}
			n := r.d.Tree().Sessions[0].Nodes[0]
			if n.State != api.NeedsAttention || n.Attention == nil || n.Attention.Kind != "question" || n.Attention.Detail != "A" {
				t.Fatalf("state %s attention %+v, want the question", n.State, n.Attention)
			}
			r.send("PostToolUse", q...)
			r.working("answered")
		})
	}
}
