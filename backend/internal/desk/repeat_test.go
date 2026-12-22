package desk

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

const repeatSID = "5e551011-0000-4000-8000-0000000000c1"

type repeatRig struct {
	t *testing.T
	d *Desk
}

func newRepeatRig(t *testing.T) repeatRig {
	r := repeatRig{t, New(Options{})}
	r.send("UserPromptSubmit", "prompt", "fai passare i test")
	return r
}

func (r repeatRig) send(name string, kv ...any) {
	r.t.Helper()
	ev, err := ParseClaude(hookJSON(r.t, repeatSID, name, kv...))
	if err != nil {
		r.t.Fatal(err)
	}
	r.d.Apply(ev)
}

// tool runs one call to its end; agent "" is the parent.
func (r repeatRig) tool(agent, name string, ok bool, input map[string]any) {
	r.t.Helper()
	kv := []any{"tool_name", name, "tool_use_id", "tu", "tool_input", input}
	if agent != "" {
		kv = append(kv, "agent_id", agent, "agent_type", "general-purpose")
	}
	r.send("PreToolUse", kv...)
	if ok {
		r.send("PostToolUse", kv...)
	} else {
		r.send("PostToolUseFailure", append(kv, "error", "Exit code 1", "is_interrupt", false)...)
	}
}

func (r repeatRig) failTest(agent string, times int) {
	r.t.Helper()
	for i := range times {
		r.tool(agent, "Bash", false, map[string]any{"command": "npm test", "description": fmt.Sprintf("Attempt %d", i)})
	}
}

// want checks the hint of a node ("" the parent), 0 for none.
func (r repeatRig) want(agent string, failures int) {
	r.t.Helper()
	id := "claude:" + repeatSID
	if agent != "" {
		id += "/" + agent
	}
	for _, n := range r.d.Tree().Sessions[0].Nodes {
		if n.ID != id {
			continue
		}
		got := 0
		if n.Repeat != nil {
			got = n.Repeat.Failures
		}
		if got != failures {
			r.t.Errorf("node %q: %d failures reported, want %d", agent, got, failures)
		}
		return
	}
	r.t.Fatalf("no node %s", id)
}

func TestRepeatIsOnlyAHint(t *testing.T) {
	r := newRepeatRig(t)
	r.failTest("", RepeatThreshold-1)
	r.want("", 0)
	r.failTest("", 2)
	r.want("", RepeatThreshold+1)

	n := r.d.Tree().Sessions[0].Nodes[0]
	if n.State != api.Working || n.Attention != nil || n.Repeat.Tool != "Bash" {
		t.Errorf("state %s attention %+v repeat %+v, want working, none, Bash", n.State, n.Attention, n.Repeat)
	}
	if evs := r.d.JournalAfter(0); len(evs) != 0 {
		t.Errorf("the hint was journaled: %+v", evs)
	}
	b, _ := json.Marshal(r.d.Tree())
	if strings.Contains(string(b), "npm test") {
		t.Errorf("the command is in the tree: %s", b)
	}
}

// What happens after two failures, and how many are counted once the same
// command fails twice more: 4 when the run went on, 0 when it started over.
func TestRepeatWhatEndsTheRun(t *testing.T) {
	npm := map[string]any{"command": "npm test"}
	for _, c := range []struct {
		name string
		do   func(r repeatRig)
		want int
	}{
		{"nothing", func(r repeatRig) {}, 4},
		{"the same command succeeds", func(r repeatRig) { r.tool("", "Bash", true, npm) }, 0},
		{"a new prompt", func(r repeatRig) { r.send("UserPromptSubmit", "prompt", "riprova") }, 0},
		{"an edit", func(r repeatRig) { r.tool("", "Edit", true, map[string]any{"file_path": "/a"}) }, 0},
		{"a write", func(r repeatRig) { r.tool("", "Write", true, map[string]any{"file_path": "/a"}) }, 0},
		{"another command succeeds", func(r repeatRig) { r.tool("", "Bash", true, map[string]any{"command": "sed -i s/a/b/ a"}) }, 0},
		{"another command fails", func(r repeatRig) { r.tool("", "Bash", false, map[string]any{"command": "npm run build"}) }, 0},
		{"a read", func(r repeatRig) { r.tool("", "Read", true, map[string]any{"file_path": "/a"}) }, 4},
		{"a failed call without its input", func(r repeatRig) { r.send("PostToolUseFailure", "tool_name", "Bash") }, 0},
		{"the app's own tool", func(r repeatRig) { r.tool("", "mcp__ccd_turn__update_plan", true, map[string]any{}) }, 4},
		{"stopped by the person", func(r repeatRig) {
			r.send("PostToolUseFailure", "tool_name", "Bash", "tool_input", npm, "is_interrupt", true)
		}, 4},
		{"a compaction", func(r repeatRig) { r.send("PreCompact", "trigger", "auto"); r.send("PostCompact") }, 4},
		{"a subagent edits", func(r repeatRig) { r.tool("a1", "Edit", true, map[string]any{"file_path": "/a"}) }, 4},
		{"the turn ends", func(r repeatRig) {
			r.send("Stop", "background_tasks", []any{})
			r.send("UserPromptSubmit", "prompt", "<task-notification><task-id>x</task-id></task-notification>")
		}, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRepeatRig(t)
			r.failTest("", 2)
			c.do(r)
			r.failTest("", 2)
			r.want("", c.want)
		})
	}
}

// Test, edit, test, edit: normal work, however long it goes on.
func TestRepeatTestAndFixIsNotALoop(t *testing.T) {
	r := newRepeatRig(t)
	for i := range 10 {
		r.failTest("", 1)
		r.want("", 0)
		r.tool("", "Edit", true, map[string]any{"file_path": "/a", "new_string": i})
	}
}

func TestRepeatIsPerNode(t *testing.T) {
	r := newRepeatRig(t)
	r.send("SubagentStart", "agent_id", "a1", "agent_type", "general-purpose")
	r.failTest("", 2)
	r.failTest("a1", 2)
	r.want("", 0)
	r.want("a1", 0)
	r.failTest("a1", 1)
	r.want("", 0)
	r.want("a1", 3)
	// The parent's turn ends while the subagent goes on: its hint stays.
	r.failTest("", 1)
	r.want("", 3)
	r.send("Stop", "background_tasks", []any{map[string]any{"id": "a1", "type": "subagent", "status": "running"}})
	r.want("", 0)
	r.want("a1", 3)
	r.send("SubagentStop", "agent_id", "a1", "agent_type", "general-purpose")
	r.want("a1", 0)
}

func TestRepeatEndsWithTheTurnFailing(t *testing.T) {
	r := newRepeatRig(t)
	r.failTest("", 3)
	r.want("", 3)
	r.send("StopFailure", "error", "overloaded")
	r.want("", 0)
}

func TestCallHash(t *testing.T) {
	h := func(tool, in string) string {
		x, ok := callHash(tool, json.RawMessage(in))
		if !ok {
			t.Fatalf("no hash for %s", in)
		}
		return string(x[:])
	}
	a := h("Bash", `{"command":"x","timeout":1000,"description":"one"}`)
	if a != h("Bash", `{"timeout":1000,"description":"two","command":"x"}`) {
		t.Error("the order of the keys or the description made another call")
	}
	if a == h("Bash", `{"command":"x","timeout":2000}`) || a == h("PowerShell", `{"command":"x","timeout":1000}`) {
		t.Error("another timeout or tool is the same call")
	}
	if h("Agent", `{"description":"one"}`) == h("Agent", `{"description":"two"}`) {
		t.Error("only a shell command's description is ignored")
	}
	for _, in := range []string{"", "null", `"x"`} {
		if _, ok := callHash("Bash", json.RawMessage(in)); ok {
			t.Errorf("a hash for input %q", in)
		}
	}
}

// The payload Claude Code really sent for a Bash command that exited with 1,
// repeated: the recorded one is a single failure, the repetition is ours.
func TestRepeatWithARecordedFailure(t *testing.T) {
	var body []byte
	for _, rec := range loadFixture(t, "claude-cli-macos-2.1.346-scenarios.jsonl") {
		var b struct {
			Name string `json:"hook_event_name"`
		}
		if json.Unmarshal(rec.Body, &b) == nil && b.Name == "PostToolUseFailure" {
			body = rec.Body
		}
	}
	ev, err := ParseClaude(body)
	if err != nil {
		t.Fatal(err)
	}
	if ev.ToolName != "Bash" || len(ev.ToolInput) == 0 || ev.Interrupted {
		t.Fatalf("recorded failure: %+v", ev)
	}
	d := New(Options{})
	prompt, _ := ParseClaude(hookJSON(t, ev.SessionID, "UserPromptSubmit", "prompt", "leggi note.txt"))
	d.Apply(prompt)
	for i := range RepeatThreshold {
		ev.ToolUseID = fmt.Sprintf("toolu_%d", i) // each call has its own
		d.Apply(ev)
	}
	n := d.Tree().Sessions[0].Nodes[0]
	if n.Repeat == nil || n.Repeat.Failures != RepeatThreshold || n.State != api.Working {
		t.Errorf("repeat %+v state %s", n.Repeat, n.State)
	}
}
