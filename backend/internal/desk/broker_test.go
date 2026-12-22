package desk

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// askPermission opens a permission request for a subagent's Bash call.
func askPermission(t *testing.T, d *Desk, harness string) *Wait {
	t.Helper()
	sid := "sess-" + harness
	for _, b := range [][]byte{
		hookJSON(t, sid, "UserPromptSubmit", "prompt", "esegui i test"),
		hookJSON(t, sid, "SubagentStart", "agent_id", "a1", "agent_type", "general-purpose"),
		hookJSON(t, sid, "PreToolUse", "agent_id", "a1", "tool_name", "Bash", "tool_use_id", "tu1",
			"tool_input", map[string]any{"command": "npm test"}),
	} {
		ev, _ := parse(harness, b)
		d.Apply(ev)
	}
	ev, _ := parse(harness, hookJSON(t, sid, "PermissionRequest", "agent_id", "a1", "tool_name", "Bash",
		"tool_input", map[string]any{"command": "npm test"}))
	w := d.Apply(ev)
	if w == nil {
		t.Fatal("no request held")
	}
	return w
}

func lastClosed(d *Desk) api.JournalEvent {
	var last api.JournalEvent
	for _, e := range d.JournalAfter(0) {
		if e.Kind == api.JournalPermissionClosed {
			last = e
		}
	}
	return last
}

func TestBrokerDecisions(t *testing.T) {
	for _, c := range []struct {
		dec   api.Decision
		want  string
		state string
		by    string
	}{
		{api.Decision{Decision: "allow"},
			`{"hookSpecificOutput":{"decision":{"behavior":"allow"},"hookEventName":"PermissionRequest"}}`, api.PermAllowed, "deck"},
		{api.Decision{Decision: "deny", Message: "Non adesso", By: "voice"},
			`{"hookSpecificOutput":{"decision":{"behavior":"deny","message":"` + DenyPrefix + `Non adesso` + denyNoteJSON + `"},"hookEventName":"PermissionRequest"}}`, api.PermDenied, "voice"},
		{api.Decision{Decision: "deny"},
			`{"hookSpecificOutput":{"decision":{"behavior":"deny","message":"` + DenyMessage + `"},"hookEventName":"PermissionRequest"}}`, api.PermDenied, "deck"},
	} {
		for _, harness := range []string{api.HarnessClaude, api.HarnessCodex} {
			d := New(Options{})
			w := askPermission(t, d, harness)
			tr := d.Tree()
			if len(tr.Permissions) != 1 || tr.Permissions[0].ID != w.ID || tr.Permissions[0].Detail != "npm test" ||
				tr.Permissions[0].Title != "run this command?" {
				t.Fatalf("open: %+v", tr.Permissions)
			}
			if n := tr.Sessions[0].Nodes[1]; n.State != api.NeedsAttention || n.Attention.RequestID != w.ID {
				t.Fatalf("node: %+v", n)
			}
			got := make(chan []byte, 1)
			go func() { got <- d.Await(context.Background(), w) }()
			if code, err := d.Decide(w.ID, c.dec); code != http.StatusNoContent {
				t.Fatalf("decide: %d %v", code, err)
			}
			b := <-got
			if string(b) != c.want {
				t.Errorf("%s: answer %s, want %s", harness, b, c.want)
			}
			// Codex refuses these fields (F18): never sent.
			var out map[string]map[string]map[string]any
			_ = json.Unmarshal(b, &out)
			for _, k := range []string{"updatedInput", "updatedPermissions", "interrupt"} {
				if _, ok := out["hookSpecificOutput"]["decision"][k]; ok {
					t.Errorf("%s in the answer", k)
				}
			}
			if e := lastClosed(d); e.Reason != c.state || e.RequestID != w.ID {
				t.Errorf("closed: %+v", e)
			}
			if code, _ := d.Decide(w.ID, api.Decision{Decision: "allow"}); code != http.StatusConflict {
				t.Errorf("second decision: %d, want 409", code)
			}
			tr = d.Tree()
			if len(tr.Permissions) != 0 || tr.Sessions[0].Nodes[1].State != api.Working {
				t.Errorf("after: %+v %+v", tr.Permissions, tr.Sessions[0].Nodes[1])
			}
		}
	}
}

func TestBrokerErrors(t *testing.T) {
	d := New(Options{})
	w := askPermission(t, d, api.HarnessClaude)
	if code, _ := d.Decide("pr_nope", api.Decision{Decision: "allow"}); code != http.StatusNotFound {
		t.Errorf("unknown: %d", code)
	}
	if code, _ := d.Decide(w.ID, api.Decision{Decision: "maybe"}); code != http.StatusBadRequest {
		t.Errorf("bad: %d", code)
	}
}

// The wait runs out: no decision, the tool's dialog takes over; the node
// still needs you, but not from the deck.
func TestBrokerTimeout(t *testing.T) {
	d := New(Options{Config: Config{PermissionWaitSeconds: 1}})
	w := askPermission(t, d, api.HarnessClaude)
	start := time.Now()
	if b := d.Await(context.Background(), w); b != nil {
		t.Errorf("answer %s, want none", b)
	}
	if el := time.Since(start); el < 900*time.Millisecond || el > 3*time.Second {
		t.Errorf("waited %v", el)
	}
	if e := lastClosed(d); e.Reason != api.PermExpired {
		t.Errorf("closed as %q", e.Reason)
	}
	n := d.Tree().Sessions[0].Nodes[1]
	if n.State != api.NeedsAttention || n.Attention == nil || n.Attention.RequestID != "" {
		t.Errorf("node: %+v %+v", n, n.Attention)
	}
	if code, _ := d.Decide(w.ID, api.Decision{Decision: "allow"}); code != http.StatusConflict {
		t.Errorf("late decision: %d, want 409", code)
	}
}

// Answered in the tool: the agent goes on (PostToolUse), or the tool gives
// up on the hook (its request ends).
func TestBrokerAnsweredElsewhere(t *testing.T) {
	d := New(Options{})
	w := askPermission(t, d, api.HarnessClaude)
	got := make(chan []byte, 1)
	go func() { got <- d.Await(context.Background(), w) }()
	ev, _ := ParseClaude(hookJSON(t, "sess-claude", "PostToolUse", "agent_id", "a1", "tool_name", "Bash"))
	d.Apply(ev)
	if b := <-got; b != nil {
		t.Errorf("answer %s", b)
	}
	if e := lastClosed(d); e.Reason != api.PermAnsweredElsewhere {
		t.Errorf("closed as %q", e.Reason)
	}

	w = askPermission(t, d, api.HarnessCodex)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { got <- d.Await(ctx, w) }()
	cancel()
	if b := <-got; b != nil {
		t.Errorf("answer %s", b)
	}
	if e := lastClosed(d); e.Reason != api.PermAnsweredElsewhere || e.RequestID != w.ID {
		t.Errorf("closed: %+v", e)
	}

	w = askPermission(t, d, api.HarnessClaude) // a new request in the same session
	ev, _ = ParseClaude(hookJSON(t, "sess-claude", "SessionEnd", "reason", "other"))
	d.Apply(ev)
	if b := d.Await(context.Background(), w); b != nil {
		t.Errorf("answer after SessionEnd: %s", b)
	}
}

// denyNoteJSON is DenyNote after a custom message, as JSON escapes it.
const denyNoteJSON = `\n\n` + DenyNote

// V2: after a deny the model looked for the cause on its own and went to
// read the hooks' configuration (where the token is). Every deny tells it
// not to, with or without a message of the person's, within 1000 characters.
func TestDenyTellsTheModelNotToInvestigate(t *testing.T) {
	for _, s := range []string{DenyMessage, denyText("prova")} {
		for _, want := range []string{"Nidō", "Do not investigate", "settings", "hook", "ask the person"} {
			if !strings.Contains(s, want) {
				t.Errorf("%q lacks %q", s, want)
			}
		}
	}
	if got := denyText(""); got != DenyMessage {
		t.Errorf("no message: %q", got)
	}
	if got := denyText("  prova "); !strings.HasPrefix(got, DenyPrefix+"prova\n\n") || !strings.HasSuffix(got, DenyNote) {
		t.Errorf("custom message: %q", got)
	}
	long := denyText(strings.Repeat("è", 3000))
	if n := utf8.RuneCountInString(long); n > 1000 || !strings.HasSuffix(long, DenyNote) || !utf8.ValidString(long) {
		t.Errorf("long message: %d runes, note kept %v", n, strings.HasSuffix(long, DenyNote))
	}
}
