package desk

import (
	"testing"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// A tool that fails (a file that isn't there, a command that exits 1) is part
// of a normal turn: the agent reads the error and goes on. It is not
// something the person is told about. Only StopFailure, the turn itself
// failing, raises an "error" (docs/desk-protocol.md, "needs_you").
func TestToolFailureIsNotAnError(t *testing.T) {
	d := New(Options{})
	sid := "5e551011-0000-4000-8000-0000000000b1"
	send := func(name string, kv ...any) {
		ev, err := ParseClaude(hookJSON(t, sid, name, kv...))
		if err != nil {
			t.Fatal(err)
		}
		d.Apply(ev)
	}
	send("UserPromptSubmit", "prompt", "leggi un file")
	send("PreToolUse", "tool_name", "Read", "tool_use_id", "tu_1", "tool_input", map[string]any{"file_path": "/non/esiste"})
	send("PostToolUseFailure", "tool_name", "Read", "tool_use_id", "tu_1", "error", "File does not exist.")

	n := d.Tree().Sessions[0].Nodes[0]
	if n.State != api.Working || n.Attention != nil {
		t.Errorf("after a failed tool: state %s attention %+v, want working and none", n.State, n.Attention)
	}
	for _, ev := range d.JournalAfter(0) {
		if ev.Kind == api.JournalNeedsYou {
			t.Errorf("a failed tool announced %+v", ev)
		}
	}

	// The turn failing is an error.
	send("StopFailure", "error", map[string]any{"type": "model_not_found", "message": "model_not_found"})
	n = d.Tree().Sessions[0].Nodes[0]
	if n.State != api.NeedsAttention || n.Attention == nil || n.Attention.Kind != "error" {
		t.Errorf("after StopFailure: state %s attention %+v, want an error", n.State, n.Attention)
	}
}
