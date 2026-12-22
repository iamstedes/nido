package desk

import (
	"bufio"
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// record is one line of a phase 0 fixture (agentctl hook-probe).
type record struct {
	At       time.Time       `json:"at"`
	Source   string          `json:"source"`
	Event    string          `json:"event"`
	Body     json.RawMessage `json:"body"`
	Response string          `json:"response"`
}

// loadFixture reads a fixture in arrival order (the probe writes a line
// when it answers, so held permission requests come late in the file).
func loadFixture(t *testing.T, name string) []record {
	t.Helper()
	f, err := os.Open("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []record
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var r record
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}

// clock is a settable time for tests.
type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

const (
	fxSession = "claude:571d61b4-6752-4a1d-bd5e-2138e8d123e4"
	fxA       = fxSession + "/ab32040fa6e5a8202" // counts lines in docs/
	fxB       = fxSession + "/aedb84216867db9ea" // top words in story.txt
)

// states is "root A B" as node states ("-" for a node not in the tree).
func states(tr api.Tree) string {
	got := map[string]string{}
	for _, s := range tr.Sessions {
		for _, n := range s.Nodes {
			got[n.ID] = string(n.State)
		}
	}
	var parts []string
	for _, id := range []string{fxSession, fxA, fxB} {
		if s, ok := got[id]; ok {
			parts = append(parts, s)
		} else {
			parts = append(parts, "-")
		}
	}
	return strings.Join(parts, " ")
}

// replay feeds a fixture to a desk, answering permission requests as the
// probe did when decide is set (else leaving them open), and returns the
// node states after each event.
func replay(t *testing.T, d *Desk, c *clock, recs []record, decide bool) []string {
	t.Helper()
	var out []string
	for _, r := range recs {
		ev, err := ParseClaude(r.Body)
		if err != nil {
			t.Fatalf("%s: %v", r.Event, err)
		}
		c.t = r.At
		w := d.Apply(ev)
		if w != nil && decide && r.Response == "deny" {
			if code, err := d.Decide(w.ID, api.Decision{Decision: "deny"}); code != 204 {
				t.Fatalf("decide: %d %v", code, err)
			}
		}
		out = append(out, r.Event+": "+states(d.Tree()))
	}
	return out
}

func TestFixtureParentAndTwoSubagents(t *testing.T) {
	recs := loadFixture(t, "claude-cli-linux-2.1.341-subagents.jsonl")
	c := &clock{}
	d := New(Options{Now: c.now})
	got := replay(t, d, c, recs, true)
	want := []string{
		"UserPromptSubmit: working - -",
		"PreToolUse: working - -",
		"PostToolUse: working - -",
		"SubagentStart: working working -",
		"PreToolUse: working working -",
		"PermissionRequest: working working -", // denied by the deck at once (the probe denied it)
		"PreToolUse: working working -",
		"SubagentStart: working working working",
		"PostToolUse: working working working",
		"PreToolUse: working working working",
		"PermissionRequest: working working working",
		"PreToolUse: working working working",
		"PermissionRequest: working working working",
		"PreToolUse: working working working",
		"PermissionRequest: working working working",
		"PreToolUse: working working working",
		"PostToolUse: working working working",
		"Stop: working working working", // its turn is over, two subagents work on (F7)
		"PreToolUse: working working working",
		"PostToolUse: working working working",
		"PreToolUse: working working working",
		"PostToolUse: working working working",
		"SubagentStop: working completed working",
		"UserPromptSubmit: working completed working", // A's task notification: not a new task (F8)
		"SubagentStop: working completed completed",
		"Stop: working completed completed", // B's result is still to be read
		"UserPromptSubmit: working completed completed",
		"Stop: completed completed completed",
		"SessionEnd: completed completed completed",
	}
	if len(got) != len(want) {
		t.Fatalf("%d events, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("event %d: got %q, want %q", i+1, got[i], want[i])
		}
	}

	var kinds []string
	for _, e := range d.JournalAfter(0) {
		k := e.Kind
		if e.Reason != "" {
			k += "(" + e.Reason + ")"
		}
		kinds = append(kinds, k+"@"+strings.TrimPrefix(strings.TrimPrefix(e.NodeID, fxSession), "/"))
	}
	wantKinds := []string{
		"subagent_started@ab32040fa6e5a8202",
		"needs_you(permission)@ab32040fa6e5a8202", "permission_closed(denied)@ab32040fa6e5a8202",
		"subagent_started@aedb84216867db9ea",
		"needs_you(permission)@", "permission_closed(denied)@",
		"needs_you(permission)@aedb84216867db9ea", "permission_closed(denied)@aedb84216867db9ea",
		"needs_you(permission)@ab32040fa6e5a8202", "permission_closed(denied)@ab32040fa6e5a8202",
		"subagent_done@ab32040fa6e5a8202",
		"subagent_done@aedb84216867db9ea",
		"task_done@",
		"session_ended@",
	}
	if strings.Join(kinds, "\n") != strings.Join(wantKinds, "\n") {
		t.Errorf("journal:\n%s\nwant:\n%s", strings.Join(kinds, "\n"), strings.Join(wantKinds, "\n"))
	}

	tr := d.Tree()
	if len(tr.Sessions) != 1 {
		t.Fatalf("%d sessions", len(tr.Sessions))
	}
	s := tr.Sessions[0]
	if s.Key != fxSession || s.Harness != "claude" || s.Folder != "probe-project" || !s.Ended {
		t.Errorf("session: %+v", s.Session)
	}
	if len(s.Nodes) != 3 {
		t.Fatalf("%d nodes", len(s.Nodes))
	}
	root, a, b := s.Nodes[0], s.Nodes[1], s.Nodes[2]
	if root.ID != fxSession || root.Role != "main" || root.ParentID != "" || root.Depth != 0 ||
		!strings.HasPrefix(root.Title, "Usa due subagenti Explore") || root.EndedAt == nil {
		t.Errorf("root: %+v", root)
	}
	if a.ID != fxA || a.ParentID != fxSession || a.Depth != 1 || a.AgentType != "Explore" || a.Role != "explore" ||
		a.Title != "Count lines in docs files" || a.EndedAt == nil || !strings.HasPrefix(a.LastMessage, "There are 3 files") {
		t.Errorf("A: %+v", a)
	}
	if b.ID != fxB || b.Title != "Top 3 words in story.txt" || b.Depth != 1 {
		t.Errorf("B: %+v", b)
	}
	if len(tr.Permissions) != 0 {
		t.Errorf("open permissions left: %+v", tr.Permissions)
	}
	// The task's duration runs from the prompt to the last Stop.
	for _, e := range d.JournalAfter(0) {
		if e.Kind == api.JournalTaskDone && (e.DurationMs < 23000 || e.DurationMs > 24000 || e.Folder != "probe-project") {
			t.Errorf("task_done: %+v", e)
		}
	}
}

// Left unanswered, a request closes when the agent goes on without it.
func TestFixtureRequestsAnsweredElsewhere(t *testing.T) {
	recs := loadFixture(t, "claude-cli-linux-2.1.341-subagents.jsonl")
	c := &clock{}
	d := New(Options{Now: c.now})
	got := replay(t, d, c, recs[:15], false)
	if want := "PermissionRequest: needs_attention needs_attention needs_attention"; got[14] != want {
		t.Fatalf("after 15 events: %q, want %q", got[14], want)
	}
	if n := len(d.Tree().Permissions); n != 3 {
		t.Fatalf("%d open requests, want 3", n)
	}
	replay(t, d, c, recs[15:18], false) // B goes on (PreToolUse), the parent's turn ends
	tr := d.Tree()
	if len(tr.Permissions) != 1 || tr.Permissions[0].NodeID != fxA {
		t.Fatalf("open: %+v", tr.Permissions)
	}
	closed := 0
	for _, e := range d.JournalAfter(0) {
		if e.Kind == api.JournalPermissionClosed {
			closed++
			if e.Reason != api.PermAnsweredElsewhere {
				t.Errorf("closed as %s", e.Reason)
			}
		}
	}
	// A's first request (closed by its next PreToolUse), B's, the parent's.
	if closed != 3 {
		t.Errorf("%d closed, want 3", closed)
	}
}
