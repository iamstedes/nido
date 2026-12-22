package desk

import (
	"bufio"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// A subagent archived at a new task, then resumed (SendMessage), re-reads
// its whole transcript: its archived usage must not count twice.
func TestResumedSubagentCountedOnce(t *testing.T) {
	dir := t.TempDir()
	sid := "7c2e8d2f-2222-4333-8444-a55566667777"
	main := filepath.Join(dir, sid+".jsonl")
	os.MkdirAll(filepath.Join(dir, sid, "subagents"), 0o700)
	sub := filepath.Join(dir, sid, "subagents", "agent-bbbbbbbbbbbbbbbb1.jsonl")
	appendFile(t, sub, assistantLine("s1", "claude-opus-5-5", 0, 100, 0, 0, true))
	c := &clock{t: time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)}
	d := New(Options{Now: c.now})
	run(t, d, c, api.HarnessClaude, sid, []step{
		{"UserPromptSubmit", []any{"prompt", "x", "transcript_path", main}, nil},
		{"SubagentStart", []any{"agent_id", "bbbbbbbbbbbbbbbb1", "agent_type", "Explore", "transcript_path", main}, nil},
		{"SubagentStop", []any{"agent_id", "bbbbbbbbbbbbbbbb1", "agent_transcript_path", sub}, nil},
		{"Stop", []any{"background_tasks", []any{}}, nil},
		{"UserPromptSubmit", []any{"prompt", "continua con lo stesso subagente"}, nil}, // archives it
	})
	if s := d.Tree().Sessions[0]; s.Tokens.Output != 100 || len(s.Nodes) != 1 {
		t.Fatalf("archived: %+v, %d nodes", s.Tokens, len(s.Nodes))
	}
	appendFile(t, sub, assistantLine("s2", "claude-opus-5-5", 0, 50, 0, 0, true))
	run(t, d, c, api.HarnessClaude, sid, []step{
		{"PreToolUse", []any{"agent_id", "bbbbbbbbbbbbbbbb1", "agent_type", "Explore", "tool_name", "Read"}, nil},
	})
	d.tailWorking()
	s := d.Tree().Sessions[0]
	if s.Tokens.Output != 150 {
		t.Errorf("session output %d, want 150 (100 before archiving + 50 after)", s.Tokens.Output)
	}
	if n := s.Nodes[1]; n.Tokens.Output != 150 || s.CostUSD != n.CostUSD {
		t.Errorf("node %+v, session cost %v, node cost %v", n.Tokens, s.CostUSD, n.CostUSD)
	}
}

// A turn interrupted with Esc runs no hook: the transcript says it's over,
// and the parent turns idle rather than working forever.
func TestInterruptedTurnSettles(t *testing.T) {
	dir := t.TempDir()
	sid := "8d3f9e30-3333-4444-8555-b66677778888"
	main := filepath.Join(dir, sid+".jsonl")
	start := time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)
	ts := func(s int) string { return start.Add(time.Duration(s) * time.Second).Format(time.RFC3339Nano) }
	appendFile(t, main, fmt.Sprintf(`{"type":"user","timestamp":%q,"message":{"role":"user","content":"rifattorizza"}}`+"\n", ts(1)))
	appendFile(t, main, fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"id":"m1","model":"claude-opus-5-5","stop_reason":"tool_use","content":[{"type":"tool_use","name":"Bash","input":{}}],"usage":{"output_tokens":5}}}`+"\n", ts(2)))
	c := &clock{t: start}
	d := New(Options{Now: c.now})
	run(t, d, c, api.HarnessClaude, sid, []step{
		{"UserPromptSubmit", []any{"prompt", "rifattorizza", "transcript_path", main}, map[string]api.State{"": api.Working}},
		{"PreToolUse", []any{"tool_name", "Bash", "tool_input", map[string]any{"command": "make"}}, nil},
	})
	d.settleTurns(c.t.Add(2 * time.Minute))
	if n := d.Tree().Sessions[0].Nodes[0]; n.State != api.Working {
		t.Fatalf("settled a turn still in a tool call: %s", n.State)
	}
	appendFile(t, main, fmt.Sprintf(`{"type":"user","timestamp":%q,"message":{"role":"user","content":[{"type":"text","text":"[Request interrupted by user for tool use]"}]}}`+"\n", ts(4)))
	d.settleTurns(c.t.Add(10 * time.Second)) // too soon: the Stop hook may be on its way
	if n := d.Tree().Sessions[0].Nodes[0]; n.State != api.Working {
		t.Fatalf("settled too soon: %s", n.State)
	}
	d.settleTurns(c.t.Add(2 * time.Minute))
	if n := d.Tree().Sessions[0].Nodes[0]; n.State != api.Idle || n.EndedAt == nil {
		t.Errorf("after the interrupt: %s", n.State)
	}
	for _, e := range d.JournalAfter(0) {
		if e.Kind == api.JournalTaskDone {
			t.Error("an interrupt announced as a finished task")
		}
	}
}

// An event emitted between the stream's subscribe and its replay is sent
// once, not twice.
func TestReplayGapNotDuplicated(t *testing.T) {
	d, unix, hook := startDesk(t, Config{})
	post(t, hook.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s1", "SubagentStart", "agent_id", "a1", "agent_type", "Explore")), TokenHeader, "tok-123")
	waitFor(t, func() bool { return d.Tree().JournalSeq == 1 })
	afterSubscribe = func() {
		ev, _ := ParseClaude(hookJSON(t, "s1", "SubagentStart", "agent_id", "a2", "agent_type", "Plan"))
		d.Apply(ev) // seq 2: queued on the stream and in the replay
	}
	defer func() { afterSubscribe = nil }()
	req, _ := http.NewRequest(http.MethodGet, unix.URL+"/desk/v1/events", nil)
	req.Header.Set("Last-Event-ID", "0")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	r := bufio.NewReader(resp.Body)
	evs := readEvents(t, r, 3) // tree, journal 1, journal 2
	afterSubscribe = nil
	post(t, hook.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s1", "SubagentStop", "agent_id", "a1")), TokenHeader, "tok-123")
	for {
		e := readEvents(t, r, 1)[0]
		if e.name == "journal" && e.id == "3" {
			break
		}
		evs = append(evs, e)
	}
	seen := map[string]int{}
	for _, e := range evs {
		if e.name == "journal" {
			seen[e.id]++
		}
	}
	if seen["1"] != 1 || seen["2"] != 1 {
		t.Errorf("journal events by seq: %v", seen)
	}
}
