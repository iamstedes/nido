package desk

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// assistantLine is one assistant message of a Claude transcript.
func assistantLine(id, model string, in, out, read, write int64, sidechain bool) string {
	return fmt.Sprintf(`{"type":"assistant","isSidechain":%v,"timestamp":"2026-12-10T14:00:00Z","message":{"id":%q,"model":%q,"usage":{"input_tokens":%d,"output_tokens":%d,"cache_read_input_tokens":%d,"cache_creation_input_tokens":%d},"content":[{"type":"text","text":"ok"}]}}`+"\n",
		sidechain, id, model, in, out, read, write)
}

func appendFile(t *testing.T, path, s string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(s); err != nil {
		t.Fatal(err)
	}
}

// The parent's usage is its own transcript's; each subagent's is its own
// file's (F5); the session adds them up.
func TestUsagePerNode(t *testing.T) {
	dir := t.TempDir()
	sid := "6b1d7c1e-1111-4222-8333-944455556666"
	main := filepath.Join(dir, sid+".jsonl")
	subDir := filepath.Join(dir, sid, "subagents")
	os.MkdirAll(subDir, 0o700)
	sub := filepath.Join(subDir, "agent-aaaaaaaaaaaaaaaa1.jsonl")
	appendFile(t, main, assistantLine("m1", "claude-opus-5-5", 100, 1000, 0, 0, false))
	appendFile(t, sub, assistantLine("s1", "claude-opus-5-5", 10, 500, 0, 0, true))

	c := &clock{t: time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)}
	d := New(Options{Now: c.now})
	run(t, d, c, api.HarnessClaude, sid, []step{
		{"UserPromptSubmit", []any{"prompt", "x", "transcript_path", main}, nil},
		{"SubagentStart", []any{"agent_id", "aaaaaaaaaaaaaaaa1", "agent_type", "Explore", "transcript_path", main}, nil},
	})
	d.tailWorking() // a subagent at work: its file is read as it grows
	n := d.Tree().Sessions[0].Nodes
	if n[1].Tokens.Output != 500 || n[0].Tokens.Output != 1000 {
		t.Fatalf("while working: parent %+v, subagent %+v", n[0].Tokens, n[1].Tokens)
	}
	appendFile(t, sub, assistantLine("s2", "claude-opus-5-5", 10, 300, 0, 0, true))
	run(t, d, c, api.HarnessClaude, sid, []step{
		{"SubagentStop", []any{"agent_id", "aaaaaaaaaaaaaaaa1", "agent_transcript_path", sub}, nil},
		{"Stop", []any{"background_tasks", []any{}}, nil},
	})
	tr := d.Tree()
	s := tr.Sessions[0]
	parent, child := s.Nodes[0], s.Nodes[1]
	if child.Tokens.Output != 800 || !child.CostExact || child.Model != "claude-opus-5-5" {
		t.Errorf("subagent: %+v exact=%v", child.Tokens, child.CostExact)
	}
	if parent.Tokens.Output != 1000 {
		t.Errorf("parent: %+v (a subagent's usage counted in its parent?)", parent.Tokens)
	}
	if s.Tokens.Output != 1800 || math.Abs(s.CostUSD-(parent.CostUSD+child.CostUSD)) > 1e-12 || s.CostUSD == 0 {
		t.Errorf("session: %+v %v", s.Tokens, s.CostUSD)
	}
	for _, e := range d.JournalAfter(0) {
		switch e.Kind {
		case api.JournalSubagentDone:
			if e.CostUSD != child.CostUSD || e.CostUSD == 0 {
				t.Errorf("subagent_done cost %v, want %v", e.CostUSD, child.CostUSD)
			}
		case api.JournalTaskDone:
			if math.Abs(e.CostUSD-s.CostUSD) > 1e-12 {
				t.Errorf("task_done cost %v, want the session's %v", e.CostUSD, s.CostUSD)
			}
		}
	}
	// A model without a known price: the cost is a lower bound.
	appendFile(t, main, assistantLine("m2", "claude-nova-9", 1, 1, 0, 0, false))
	run(t, d, c, api.HarnessClaude, sid, []step{
		{"UserPromptSubmit", []any{"prompt", "y"}, nil},
		{"Stop", []any{"background_tasks", []any{}}, nil},
	})
	if p := d.Tree().Sessions[0].Nodes[0]; p.CostExact {
		t.Errorf("exact with an unknown model: %+v", p)
	}
	// The subagent of the earlier task left the tree; its cost stays.
	if s2 := d.Tree().Sessions[0]; len(s2.Nodes) != 1 || s2.Tokens.Output < 1800 {
		t.Errorf("after a new task: %d nodes, %+v", len(s2.Nodes), s2.Tokens)
	}
}

// Codex: the rollout's cumulative token_count, priced from the OpenAI table.
func TestUsageCodex(t *testing.T) {
	dir := t.TempDir()
	rollout := filepath.Join(dir, "rollout-2026-12-10T14-00-00-019a.jsonl")
	lines := []string{
		`{"timestamp":"2026-12-10T14:00:00Z","type":"turn_context","payload":{"model":"gpt-5.1-codex"}}`,
		`{"timestamp":"2026-12-10T14:00:01Z","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":3000,"cached_input_tokens":1000,"output_tokens":400}}}}`,
	}
	appendFile(t, rollout, strings.Join(lines, "\n")+"\n")
	c := &clock{t: time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)}
	d := New(Options{Now: c.now})
	run(t, d, c, api.HarnessCodex, "019a", []step{
		{"UserPromptSubmit", []any{"prompt", "x", "transcript_path", rollout}, nil},
		{"Stop", nil, nil},
	})
	n := d.Tree().Sessions[0].Nodes[0]
	if n.Tokens != (api.Tokens{Input: 2000, CacheRead: 1000, Output: 400}) || n.Model != "gpt-5.1-codex" || !n.CostExact {
		t.Fatalf("node: %+v %s %v", n.Tokens, n.Model, n.CostExact)
	}
	want := (2000*1.25 + 1000*0.125 + 400*10) / 1e6
	if math.Abs(n.CostUSD-want) > 1e-12 {
		t.Errorf("cost %v, want %v", n.CostUSD, want)
	}
}

// V3: the last reply's usage can land in the transcript after the Stop
// hook (seen as a cost that stopped growing at task_done, after a command
// in the background). The parent's transcript is still read for a while
// after it completed, so the session's cost catches up.
func TestUsageWrittenAfterStop(t *testing.T) {
	dir := t.TempDir()
	sid := "6b1d7c1e-1111-4222-8333-944455556699"
	main := filepath.Join(dir, sid+".jsonl")
	appendFile(t, main, assistantLine("m1", "claude-opus-5-5", 100, 1000, 0, 0, false))
	c := &clock{t: time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)}
	d := New(Options{Now: c.now})
	run(t, d, c, api.HarnessClaude, sid, []step{
		{"UserPromptSubmit", []any{"prompt", "sleep 60 in background", "transcript_path", main}, nil},
		{"Stop", []any{"background_tasks", []any{map[string]any{"id": "bx01", "type": "shell", "status": "running"}}}, nil},
	})
	d.tailWorking()
	run(t, d, c, api.HarnessClaude, sid, []step{
		{"UserPromptSubmit", []any{"prompt", "<task-notification><task-id>bx01</task-id></task-notification>"}, nil},
		{"Stop", []any{"background_tasks", []any{}}, map[string]api.State{"": api.Completed}},
	})
	appendFile(t, main, assistantLine("m2", "claude-opus-5-5", 100, 2000, 0, 0, false)) // after the hook
	c.t = c.t.Add(2 * time.Second)
	d.tailWorking()
	if s := d.Tree().Sessions[0]; s.Nodes[0].Tokens.Output != 3000 {
		t.Errorf("after task_done: parent %+v, session cost %.4f", s.Nodes[0].Tokens, s.CostUSD)
	}
	// Long after, a completed node is no longer read.
	appendFile(t, main, assistantLine("m3", "claude-opus-5-5", 100, 4000, 0, 0, false))
	c.t = c.t.Add(time.Minute)
	d.tailWorking()
	if n := d.Tree().Sessions[0].Nodes[0]; n.Tokens.Output != 3000 {
		t.Errorf("a minute later: %+v", n.Tokens)
	}
}
