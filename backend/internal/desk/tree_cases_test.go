package desk

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// hookJSON builds a hook payload: session id, event name, then key/values.
func hookJSON(t *testing.T, sid, name string, kv ...any) []byte {
	t.Helper()
	m := map[string]any{"session_id": sid, "hook_event_name": name, "cwd": "/home/user/dev/shop-web"}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type step struct {
	name string
	kv   []any
	want map[string]api.State // node id (relative: "" root, else agent id) -> state
}

func run(t *testing.T, d *Desk, c *clock, harness, sid string, steps []step) {
	t.Helper()
	key := harness + ":" + sid
	for i, s := range steps {
		c.t = c.t.Add(time.Second)
		body := hookJSON(t, sid, s.name, s.kv...)
		var ev Event
		var err error
		if harness == api.HarnessCodex {
			ev, err = ParseCodex(body)
		} else {
			ev, err = ParseClaude(body)
		}
		if err != nil {
			t.Fatal(err)
		}
		d.Apply(ev)
		got := map[string]api.State{}
		for _, st := range d.Tree().Sessions {
			for _, n := range st.Nodes {
				got[n.ID] = n.State
			}
		}
		for rel, want := range s.want {
			id := key
			if rel != "" {
				id += "/" + rel
			}
			if got[id] != want {
				t.Errorf("step %d (%s): %s is %q, want %q", i+1, s.name, id, got[id], want)
			}
		}
	}
}

// Codex lists no background tasks on Stop: the task ends with the last
// subagent, after the parent's turn.
func TestCodexTaskEndsWithLastSubagent(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)}
	d := New(Options{Now: c.now})
	run(t, d, c, api.HarnessCodex, "019a7f3e-0000-7000-8000-000000000001", []step{
		{"SessionStart", []any{"source", "startup", "model", "gpt-5.1-codex"}, map[string]api.State{"": api.Idle}},
		{"UserPromptSubmit", []any{"prompt", "aggiorna le dipendenze"}, map[string]api.State{"": api.Working}},
		{"SubagentStart", []any{"agent_id", "019a7f40-sub1", "agent_type", "explorer", "turn_id", "t1"},
			map[string]api.State{"": api.Working, "019a7f40-sub1": api.Working}},
		{"PermissionRequest", []any{"agent_id", "019a7f40-sub1", "agent_type", "explorer", "tool_name", "shell",
			"tool_input", map[string]any{"command": []string{"npm", "outdated"}}},
			map[string]api.State{"019a7f40-sub1": api.NeedsAttention}},
		{"PostToolUse", []any{"agent_id", "019a7f40-sub1", "tool_name", "shell"},
			map[string]api.State{"019a7f40-sub1": api.Working}},
		{"Stop", []any{"last_assistant_message", "Ho avviato un subagente."}, map[string]api.State{"": api.Working}},
		{"SubagentStop", []any{"agent_id", "019a7f40-sub1", "agent_type", "explorer", "last_assistant_message", "Sei dipendenze obsolete."},
			map[string]api.State{"": api.Completed, "019a7f40-sub1": api.Completed}},
	})
	tr := d.Tree()
	s := tr.Sessions[0]
	if s.Harness != "codex" || s.Nodes[0].Model != "gpt-5.1-codex" || s.Nodes[1].Role != "explore" {
		t.Errorf("session: %+v nodes %+v", s.Session, s.Nodes)
	}
	var kinds []string
	for _, e := range d.JournalAfter(0) {
		kinds = append(kinds, e.Kind)
	}
	want := []string{"subagent_started", "needs_you", "permission_closed", "subagent_done", "task_done"}
	if len(kinds) != len(want) {
		t.Fatalf("journal %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("journal %v, want %v", kinds, want)
		}
	}
	if j := d.JournalAfter(0)[1]; j.Detail != "npm outdated" || j.RequestID == "" {
		t.Errorf("needs_you: %+v", j)
	}
}

// A subagent launched by a subagent nests under it: its meta.json names
// the Agent call (toolUseId) its launcher made.
func TestNestedSubagentFromMeta(t *testing.T) {
	dir := t.TempDir()
	sid := "6b1d7c1e-1111-4222-8333-944455556666"
	main := filepath.Join(dir, sid+".jsonl")
	sub := filepath.Join(dir, sid, "subagents")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	meta := `{"agentType":"code-reviewer","description":"rileggi session.ts","toolUseId":"toolu_inner","spawnDepth":2}`
	if err := os.WriteFile(filepath.Join(sub, "agent-bbbbbbbbbbbbbbbb2.meta.json"), []byte(meta), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &clock{t: time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)}
	d := New(Options{Now: c.now})
	run(t, d, c, api.HarnessClaude, sid, []step{
		{"UserPromptSubmit", []any{"prompt", "correggi la race", "transcript_path", main}, nil},
		{"PreToolUse", []any{"tool_name", "Agent", "tool_use_id", "toolu_outer", "transcript_path", main,
			"tool_input", map[string]any{"description": "scrivi il test", "subagent_type": "general-purpose"}}, nil},
		{"SubagentStart", []any{"agent_id", "aaaaaaaaaaaaaaaa1", "agent_type", "general-purpose", "transcript_path", main}, nil},
		{"PreToolUse", []any{"agent_id", "aaaaaaaaaaaaaaaa1", "tool_name", "Agent", "tool_use_id", "toolu_inner",
			"tool_input", map[string]any{"description": "review", "subagent_type": "code-reviewer"}}, nil},
		{"SubagentStart", []any{"agent_id", "bbbbbbbbbbbbbbbb2", "agent_type", "code-reviewer", "transcript_path", main},
			map[string]api.State{"aaaaaaaaaaaaaaaa1": api.Working, "bbbbbbbbbbbbbbbb2": api.Working}},
	})
	nodes := d.Tree().Sessions[0].Nodes
	if len(nodes) != 3 {
		t.Fatalf("%d nodes", len(nodes))
	}
	key := "claude:" + sid
	if nodes[1].ID != key+"/aaaaaaaaaaaaaaaa1" || nodes[1].Depth != 1 || nodes[1].Role != "coder" || nodes[1].Title != "scrivi il test" {
		t.Errorf("first: %+v", nodes[1])
	}
	if nodes[2].ParentID != key+"/aaaaaaaaaaaaaaaa1" || nodes[2].Depth != 2 || nodes[2].Role != "reviewer" ||
		nodes[2].Title != "rileggi session.ts" {
		t.Errorf("nested: %+v", nodes[2])
	}
}

func TestQuestionsErrorsAndCompaction(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)}
	d := New(Options{Now: c.now})
	q := map[string]any{"questions": []map[string]any{{"question": "Quale database?", "options": []map[string]any{{"label": "Postgres"}, {"label": "SQLite"}}}}}
	run(t, d, c, api.HarnessClaude, "s1", []step{
		{"UserPromptSubmit", []any{"prompt", "scegli il database"}, map[string]api.State{"": api.Working}},
		{"PreToolUse", []any{"tool_name", "AskUserQuestion", "tool_input", q}, map[string]api.State{"": api.NeedsAttention}},
		// The question passes the permission hook too: no request for the deck, one needs_you.
		{"PermissionRequest", []any{"tool_name", "AskUserQuestion", "tool_input", q}, map[string]api.State{"": api.NeedsAttention}},
		{"Notification", []any{"notification_type", "permission_prompt", "message", "Claude needs your permission"}, map[string]api.State{"": api.NeedsAttention}},
		{"PostToolUse", []any{"tool_name", "AskUserQuestion"}, map[string]api.State{"": api.Working}},
		{"Stop", []any{"background_tasks", []any{}}, map[string]api.State{"": api.Completed}},
		{"PreCompact", []any{"trigger", "manual"}, map[string]api.State{"": api.Working}},
		{"SessionStart", []any{"source", "compact"}, map[string]api.State{"": api.Completed}},
		{"UserPromptSubmit", []any{"prompt", "riprova"}, map[string]api.State{"": api.Working}},
		{"StopFailure", []any{"error", "rate_limit"}, map[string]api.State{"": api.NeedsAttention}},
	})
	needs := 0
	for _, e := range d.JournalAfter(0) {
		if e.Kind == api.JournalNeedsYou {
			needs++
		}
	}
	if needs != 2 { // the question, the error
		t.Errorf("%d needs_you, want 2: %+v", needs, d.JournalAfter(0))
	}
	root := d.Tree().Sessions[0].Nodes[0]
	if root.Attention == nil || root.Attention.Kind != "error" || root.Attention.Detail != "rate_limit" {
		t.Errorf("attention: %+v", root.Attention)
	}
	if d.Tree().Permissions == nil || len(d.Tree().Permissions) != 0 {
		t.Errorf("permissions: %+v", d.Tree().Permissions)
	}
}

func TestSweep(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)}
	d := New(Options{Now: c.now})
	run(t, d, c, api.HarnessClaude, "s2", []step{
		{"UserPromptSubmit", []any{"prompt", "x"}, nil},
		{"SubagentStart", []any{"agent_id", "c1", "agent_type", "Plan"}, nil},
		{"SubagentStop", []any{"agent_id", "c1"}, nil},
		{"Stop", []any{"background_tasks", []any{}}, map[string]api.State{"": api.Completed, "c1": api.Completed}},
	})
	d.sweep(c.t.Add(6 * time.Minute))
	if n := d.Tree().Sessions[0].Nodes; n[1].State != api.Idle || n[0].State != api.Completed {
		t.Errorf("after 6 min: %s %s", n[0].State, n[1].State)
	}
	d.Seen("claude:s2")
	if n := d.Tree().Sessions[0].Nodes; n[0].State != api.Idle {
		t.Errorf("after looking: %s", n[0].State)
	}
	// A new prompt starts a new task: the old subagent leaves, its cost stays.
	run(t, d, c, api.HarnessClaude, "s2", []step{{"UserPromptSubmit", []any{"prompt", "y"}, nil}})
	if n := d.Tree().Sessions[0].Nodes; len(n) != 1 {
		t.Errorf("%d nodes after a new prompt", len(n))
	}
	run(t, d, c, api.HarnessClaude, "s2", []step{{"SessionEnd", []any{"reason", "other"}, nil}})
	d.sweep(c.t.Add(11 * time.Minute))
	if n := len(d.Tree().Sessions); n != 0 {
		t.Errorf("%d sessions after the ended one's time", n)
	}
}

func TestRoles(t *testing.T) {
	c := Config{Roles: map[string]string{"Security-Auditor": "reviewer", "x": "bogus"}}
	for typ, want := range map[string]string{
		"Explore": "explore", "general-purpose": "coder", "Plan": "planner", "code-reviewer": "reviewer",
		"security-auditor": "reviewer", "x": "generic", "test-runner": "generic", "api-researcher": "explore",
	} {
		if got := c.roleOf(typ); got != want {
			t.Errorf("%s: %s, want %s", typ, got, want)
		}
	}
}

// A cloud session connected to this computer: its hooks carry
// "served:session_…" and tell only of the commands run here. With none
// running, it turns idle after settleAfter; nothing can be sent to it.
func TestCloudSessionServedHere(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)}
	d := New(Options{Now: c.now})
	const sid = "served:session_01ExampleCloudSession00"
	run(t, d, c, api.HarnessClaude, sid, []step{
		{"PreToolUse", []any{"tool_name", "Bash", "tool_use_id", "toolu_1", "tool_input", map[string]any{"command": "ls"}},
			map[string]api.State{"": api.Working}},
	})
	s := d.Tree().Sessions[0]
	if s.Surface != api.SurfaceCloud {
		t.Errorf("surface %q, want cloud", s.Surface)
	}
	if cp := s.Capabilities; cp.Send || cp.SendBlock != api.BlockCloud || cp.Focus || cp.Choose || !cp.Status {
		t.Errorf("capabilities %+v", cp)
	}
	// A long command here keeps it at work.
	d.sweep(c.t.Add(5 * time.Minute))
	if st := d.Tree().Sessions[0].Nodes[0].State; st != api.Working {
		t.Errorf("command still running: %s", st)
	}
	run(t, d, c, api.HarnessClaude, sid, []step{
		{"PostToolUse", []any{"tool_name", "Bash", "tool_use_id", "toolu_1"}, map[string]api.State{"": api.Working}},
	})
	d.sweep(c.t.Add(settleAfter - time.Second))
	if st := d.Tree().Sessions[0].Nodes[0].State; st != api.Working {
		t.Errorf("just after the command: %s", st)
	}
	d.sweep(c.t.Add(settleAfter + time.Second))
	n := d.Tree().Sessions[0].Nodes[0]
	if n.State != api.Idle || n.EndedAt == nil {
		t.Errorf("after settleAfter: %s, endedAt %v", n.State, n.EndedAt)
	}
	// The next command brings it back to work.
	c.t = c.t.Add(10 * time.Minute)
	run(t, d, c, api.HarnessClaude, sid, []step{
		{"PreToolUse", []any{"tool_name", "Read", "tool_use_id", "toolu_2", "tool_input", map[string]any{"file_path": "/home/user/dev/shop-web/README.md"}},
			map[string]api.State{"": api.Working}},
	})
}

// A session that is not a cloud one keeps working after a command: its Stop
// says when the turn ends.
func TestLocalSessionNotSettledLikeCloud(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)}
	d := New(Options{Now: c.now})
	run(t, d, c, api.HarnessClaude, "3f1c2b7a-0000-4000-8000-000000000009", []step{
		{"UserPromptSubmit", []any{"prompt", "x"}, nil},
		{"PreToolUse", []any{"tool_name", "Bash", "tool_use_id", "toolu_1", "tool_input", map[string]any{"command": "ls"}}, nil},
		{"PostToolUse", []any{"tool_name", "Bash", "tool_use_id", "toolu_1"}, map[string]api.State{"": api.Working}},
	})
	d.sweep(c.t.Add(10 * time.Minute))
	s := d.Tree().Sessions[0]
	if s.Surface == api.SurfaceCloud || s.Nodes[0].State != api.Working {
		t.Errorf("surface %q, state %s", s.Surface, s.Nodes[0].State)
	}
}

// Overlapping commands in a cloud session: the end of one does not settle
// it while another still runs (Codex review on #63); a lost PostToolUse is
// let go after cloudLost.
func TestCloudSessionOverlappingCommands(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)}
	d := New(Options{Now: c.now})
	const sid = "served:session_01ExampleCloudSession01"
	run(t, d, c, api.HarnessClaude, sid, []step{
		{"PreToolUse", []any{"tool_name", "Bash", "tool_use_id", "toolu_a", "tool_input", map[string]any{"command": "make test"}}, nil},
		{"PreToolUse", []any{"tool_name", "Bash", "tool_use_id", "toolu_b", "tool_input", map[string]any{"command": "make lint"}}, nil},
		{"PostToolUse", []any{"tool_name", "Bash", "tool_use_id", "toolu_a"}, map[string]api.State{"": api.Working}},
	})
	d.sweep(c.t.Add(5 * time.Minute))
	if st := d.Tree().Sessions[0].Nodes[0].State; st != api.Working {
		t.Errorf("toolu_b still running: %s", st)
	}
	d.sweep(c.t.Add(cloudLost + time.Second))
	if st := d.Tree().Sessions[0].Nodes[0].State; st != api.Idle {
		t.Errorf("after cloudLost: %s", st)
	}
	// A later command and its end: idle again after settleAfter, nothing left over.
	c.t = c.t.Add(time.Hour)
	run(t, d, c, api.HarnessClaude, sid, []step{
		{"PreToolUse", []any{"tool_name", "Read", "tool_use_id", "toolu_c", "tool_input", map[string]any{"file_path": "/home/user/dev/shop-web/go.mod"}}, nil},
		{"PostToolUse", []any{"tool_name", "Read", "tool_use_id", "toolu_c"}, map[string]api.State{"": api.Working}},
	})
	d.sweep(c.t.Add(settleAfter + time.Second))
	if st := d.Tree().Sessions[0].Nodes[0].State; st != api.Idle {
		t.Errorf("after the last command: %s", st)
	}
}
