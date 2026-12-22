package desk

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/claudelog"
)

// The macOS fixtures (docs/phase0/report.md, «macOS 26 Intel»): Claude Code
// CLI 2.1.346 in interactive mode and the Claude app's Code tab (2.1.345).
// The probe answered "empty" (no decision: the person answered in the
// tool's own dialog), "allow" or "deny".
const (
	fxMacCLI     = "claude-cli-macos-2.1.346-scenarios.jsonl"
	fxMacDesktop = "claude-desktop-macos-2.1.345-scenarios.jsonl"
)

// macReplay is a macOS fixture fed to a desk, one event at a time.
type macReplay struct {
	t     *testing.T
	d     *Desk
	c     *clock
	recs  []record
	next  int
	waits map[int]*Wait // the held requests, by record index
	// transcript replaces the main transcript_path of every event (the
	// fixtures' paths are on the machine that recorded them).
	transcript string
}

func newMacReplay(t *testing.T, name string) *macReplay {
	t.Helper()
	c := &clock{}
	return &macReplay{t: t, d: New(Options{Now: c.now}), c: c, recs: loadFixture(t, name), waits: map[int]*Wait{}}
}

// to applies the records up to index i (inclusive), deciding as the probe
// did ("allow"/"deny"; "empty" stays open), and returns the states after
// each one, "<index> <event>: <states>".
func (m *macReplay) to(i int) []string {
	m.t.Helper()
	var out []string
	for ; m.next <= i && m.next < len(m.recs); m.next++ {
		r := m.recs[m.next]
		body := []byte(r.Body)
		if m.transcript != "" {
			var b map[string]any
			if err := json.Unmarshal(body, &b); err != nil {
				m.t.Fatal(err)
			}
			if _, ok := b["transcript_path"]; ok {
				b["transcript_path"] = m.transcript
			}
			body, _ = json.Marshal(b)
		}
		ev, err := ParseClaude(body)
		if err != nil {
			m.t.Fatalf("record %d: %v", m.next, err)
		}
		m.c.t = r.At
		if w := m.d.Apply(ev); w != nil {
			m.waits[m.next] = w
			if r.Response == "allow" || r.Response == "deny" {
				if code, err := m.d.Decide(w.ID, api.Decision{Decision: r.Response}); code != 204 {
					m.t.Fatalf("record %d: decide %d %v", m.next, code, err)
				}
			}
		}
		out = append(out, r.Event+": "+nodeStates(m.d.Tree()))
	}
	return out
}

func (m *macReplay) all() []string { return m.to(len(m.recs) - 1) }

// nodeStates is every node as "<id>=<state>", the parent as "root", a
// subagent by the first 5 characters of its agent id; a node that needs
// you also says why.
func nodeStates(tr api.Tree) string {
	var parts []string
	for _, s := range tr.Sessions {
		for _, n := range s.Nodes {
			id := "root"
			if _, a, ok := strings.Cut(n.ID, "/"); ok {
				id = a[:min(5, len(a))]
			}
			st := id + "=" + string(n.State)
			if n.Attention != nil {
				st += "(" + n.Attention.Kind + ")"
			}
			parts = append(parts, st)
		}
	}
	return strings.Join(parts, " ")
}

// journalKinds is the journal as "kind(reason)@node" (node as in nodeStates).
func journalKinds(d *Desk) []string {
	var out []string
	for _, e := range d.JournalAfter(0) {
		k := e.Kind
		if e.Reason != "" {
			k += "(" + e.Reason + ")"
		}
		id := "root"
		if _, a, ok := strings.Cut(e.NodeID, "/"); ok {
			id = a[:min(5, len(a))]
		}
		out = append(out, k+"@"+id)
	}
	return out
}

func count(list []string, prefix string) int {
	n := 0
	for _, x := range list {
		if strings.HasPrefix(x, prefix) {
			n++
		}
	}
	return n
}

func expectStates(t *testing.T, got []string, from int, want []string) {
	t.Helper()
	for i, w := range want {
		if from+i >= len(got) {
			t.Fatalf("only %d events", len(got))
		}
		if got[from+i] != w {
			t.Errorf("record %d: got %q, want %q", from+i, got[from+i], w)
		}
	}
}

// M11: SubagentStop with no SubagentStart, an empty agent_type and a
// transcript that isn't there (the next-prompt suggestion, the idle recap,
// /compact's summary) is no subagent: no node, no subagent_done.
func TestMacOrphanSubagentStopsIgnored(t *testing.T) {
	for _, tc := range []struct {
		name string
		real []string // the subagents that did run
	}{
		{fxMacCLI, []string{"a658d", "a937e", "af250", "aff7b"}},
		{fxMacDesktop, []string{"a4a5c"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMacReplay(t, tc.name)
			got := m.all()
			seen := map[string]bool{}
			for _, line := range got {
				for _, f := range strings.Fields(line)[1:] {
					id, _, _ := strings.Cut(f, "=")
					if id != "root" {
						seen[id] = true
					}
				}
			}
			var ids []string
			for id := range seen {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			if strings.Join(ids, " ") != strings.Join(tc.real, " ") {
				t.Errorf("nodes seen: %v, want %v", ids, tc.real)
			}
			var done []string
			for _, k := range journalKinds(m.d) {
				if strings.HasPrefix(k, api.JournalSubagentDone) {
					done = append(done, strings.TrimPrefix(k, api.JournalSubagentDone+"@"))
				}
			}
			sort.Strings(done)
			if strings.Join(done, " ") != strings.Join(tc.real, " ") {
				t.Errorf("subagent_done for %v, want %v", done, tc.real)
			}
		})
	}
}

var _ = context.Background

// A SubagentStop without its start whose transcript is on disk is a
// subagent the tree missed: it stays.
func TestSubagentStopWithTranscriptKept(t *testing.T) {
	dir := t.TempDir()
	tr := filepath.Join(dir, "agent-a0000000000000001.jsonl")
	if err := os.WriteFile(tr, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &clock{t: time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)}
	d := New(Options{Now: c.now})
	run(t, d, c, api.HarnessClaude, "5e551011-0000-4000-8000-000000000001", []step{
		{"UserPromptSubmit", []any{"prompt", "conta le righe"}, nil},
		{"SubagentStop", []any{"agent_id", "a0000000000000002", "agent_transcript_path", filepath.Join(dir, "missing.jsonl")}, nil},
		{"SubagentStop", []any{"agent_id", "a0000000000000001", "agent_transcript_path", tr}, nil},
	})
	if got := nodeStates(d.Tree()); got != "root=working a0000=completed" {
		t.Errorf("states %q", got)
	}
}

// M6: the tool's dialog shows while the hook waits, and whoever answers
// first wins. Answered in the tool, the tool runs: its PostToolUse (same
// tool_use_id) closes the request as answered elsewhere, the held hook
// gets no decision, and a decision from the deck after that is refused.
func TestMacPermissionAnsweredInTheTool(t *testing.T) {
	m := newMacReplay(t, fxMacCLI)
	m.to(10)
	w := m.waits[9]
	if w == nil {
		t.Fatal("the Write request was not held")
	}
	if got := nodeStates(m.d.Tree()); got != "root=needs_attention(permission)" {
		t.Fatalf("before the answer: %q", got)
	}
	got := m.to(11)
	if want := "PostToolUse: root=working"; got[0] != want {
		t.Errorf("after PostToolUse: %q, want %q", got[0], want)
	}
	if n := len(m.d.Tree().Permissions); n != 0 {
		t.Errorf("%d requests still open", n)
	}
	if b := m.d.Await(context.Background(), w); b != nil {
		t.Errorf("the held hook got %s, want no decision", b)
	}
	j := journalKinds(m.d)
	if j[len(j)-1] != "permission_closed(answered_elsewhere)@root" {
		t.Errorf("journal ends with %v", j[len(j)-1])
	}
	code, err := m.d.Decide(w.ID, api.Decision{Decision: "allow", By: "voice"})
	if code != 409 || err == nil || !strings.Contains(err.Error(), "answered in the agent") {
		t.Errorf("late decision: %d %v", code, err)
	}
}

// M6 with three subagents asking at once: Claude's permission_prompt
// notification (from the parent's thread) is about their dialogs, not a
// request of the parent's. Each PostToolUse closes its subagent's request.
func TestMacSubagentPermissionsAnsweredInTheTool(t *testing.T) {
	m := newMacReplay(t, fxMacCLI)
	got := m.all()
	expectStates(t, got, 53, []string{
		"PermissionRequest: root=working af250=needs_attention(permission) a658d=needs_attention(permission) aff7b=needs_attention(permission)",
		"Notification: root=working af250=needs_attention(permission) a658d=needs_attention(permission) aff7b=needs_attention(permission)",
		"Notification: root=working af250=needs_attention(permission) a658d=needs_attention(permission) aff7b=needs_attention(permission)",
		"Notification: root=working af250=needs_attention(permission) a658d=needs_attention(permission) aff7b=needs_attention(permission)",
		"PostToolUse: root=working af250=working a658d=needs_attention(permission) aff7b=needs_attention(permission)",
		"PostToolUse: root=working af250=working a658d=working aff7b=needs_attention(permission)",
		"PostToolUse: root=working af250=working a658d=working aff7b=working",
	})
	expectStates(t, got, 72, []string{
		"Notification: root=working af250=needs_attention(permission) a658d=completed aff7b=completed",
		"PostToolUse: root=working af250=working a658d=completed aff7b=completed",
	})
	expectStates(t, got, 93, []string{
		"Notification: root=working a937e=needs_attention(permission)",
		"PostToolUse: root=working a937e=working",
	})
	j := journalKinds(m.d)
	// The parent's own requests only: records 9, 16, 23, 31, 114.
	if n := count(j, "needs_you(permission)@root"); n != 5 {
		t.Errorf("%d needs_you for the parent, want 5: %v", n, j)
	}
	for i, w := range m.waits {
		if m.recs[i].Response == "empty" {
			if b := m.d.Await(context.Background(), w); b != nil {
				t.Errorf("record %d: the held hook got %s", i, b)
			}
		}
	}
	if n := len(m.d.Tree().Permissions); n != 0 {
		t.Errorf("%d requests still open", n)
	}
}

// M8: after a deny no PermissionDenied or PostToolUseFailure comes. The
// desk closes the request itself when it denies; the node works on (the
// model reads the denial) and the turn ends with its Stop.
func TestMacDenyNeedsNoFollowUp(t *testing.T) {
	for _, tc := range []struct {
		name     string
		from     int
		want     []string
		tool     string
		deniedAt int
	}{
		{fxMacCLI, 29, []string{
			"UserPromptSubmit: root=working",
			"PreToolUse: root=working",
			"PermissionRequest: root=working",
			"Stop: root=completed",
		}, "Write", 31},
		{fxMacDesktop, 23, []string{
			"UserPromptSubmit: root=working",
			"PreToolUse: root=working",
			"PostToolUse: root=working",
			"PreToolUse: root=working",
			"PermissionRequest: root=working",
			"Stop: root=completed",
		}, "Write", 27},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMacReplay(t, tc.name)
			m.to(tc.from - 1)
			before := len(m.d.JournalAfter(0))
			got := m.to(tc.from + len(tc.want) - 1)
			expectStates(t, got, 0, tc.want)
			j := journalKinds(m.d)[before:]
			want := "needs_you(permission)@root permission_closed(denied)@root task_done@root"
			if strings.Join(j, " ") != want {
				t.Errorf("journal %v, want %s", j, want)
			}
			w := m.waits[tc.deniedAt]
			if w == nil {
				t.Fatal("no request held")
			}
			m.d.mu.Lock()
			p := m.d.perms[w.ID]
			m.d.mu.Unlock()
			if p == nil || p.State != api.PermDenied || p.Tool != tc.tool || p.DecidedBy != "deck" {
				t.Errorf("the denied request: %+v", p)
			}
			if b := m.d.Await(context.Background(), w); !strings.Contains(string(b), `"behavior":"deny"`) {
				t.Errorf("the hook got %s", b)
			}
		})
	}
}

// M8 for a subagent: denied, it goes on with nothing in between and ends.
func TestSubagentDenyThenStop(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)}
	d := New(Options{Now: c.now})
	sid := "5e551011-0000-4000-8000-000000000002"
	run(t, d, c, api.HarnessClaude, sid, []step{
		{"UserPromptSubmit", []any{"prompt", "pulisci i log"}, nil},
		{"SubagentStart", []any{"agent_id", "a0000000000000003", "agent_type", "general-purpose"}, nil},
		{"PreToolUse", []any{"agent_id", "a0000000000000003", "agent_type", "general-purpose", "tool_name", "Bash",
			"tool_use_id", "toolu_x1", "tool_input", map[string]any{"command": "rm -rf logs"}}, nil},
	})
	ev, _ := ParseClaude(hookJSON(t, sid, "PermissionRequest", "agent_id", "a0000000000000003", "agent_type",
		"general-purpose", "tool_name", "Bash", "tool_input", map[string]any{"command": "rm -rf logs"}))
	w := d.Apply(ev)
	if code, err := d.Decide(w.ID, api.Decision{Decision: "deny", Message: "no"}); code != 204 {
		t.Fatal(code, err)
	}
	if got := nodeStates(d.Tree()); got != "root=working a0000=working" {
		t.Errorf("after the deny: %q", got)
	}
	run(t, d, c, api.HarnessClaude, sid, []step{
		{"SubagentStop", []any{"agent_id", "a0000000000000003", "agent_type", "general-purpose"}, nil},
		{"Stop", []any{"background_tasks", []any{}}, nil},
	})
	if got := nodeStates(d.Tree()); got != "root=completed a0000=completed" {
		t.Errorf("at the end: %q", got)
	}
	if code, _ := d.Decide(w.ID, api.Decision{Decision: "allow"}); code != 409 {
		t.Errorf("a second decision: %d", code)
	}
}

// M10: AskUserQuestion passes the PermissionRequest hook. The deck never
// answers it allow/deny: no request is held, the node shows a question,
// and the PostToolUse carrying the answers closes it.
func TestMacQuestionIsNoPermission(t *testing.T) {
	for _, tc := range []struct {
		name string
		from int
		want []string
	}{
		{fxMacCLI, 101, []string{
			"UserPromptSubmit: root=working",
			"PreToolUse: root=needs_attention(question)",
			"PermissionRequest: root=needs_attention(question)",
			"Notification: root=needs_attention(question)",
			"PostToolUse: root=working",
			"PreToolUse: root=working",
			"PostToolUse: root=working",
			"Stop: root=completed",
		}},
		{fxMacDesktop, 52, []string{
			"UserPromptSubmit: root=working",
			"PreToolUse: root=working",
			"PostToolUse: root=working",
			"PreToolUse: root=needs_attention(question)",
			"PermissionRequest: root=needs_attention(question)",
			"PostToolUse: root=working",
			"PreToolUse: root=working",
			"PostToolUse: root=working",
			"Stop: root=completed",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMacReplay(t, tc.name)
			m.to(tc.from - 1)
			before := len(m.d.JournalAfter(0))
			var asked api.Attention
			for i := range tc.want {
				got := m.to(tc.from + i)
				expectStates(t, got, 0, tc.want[i:i+1])
				if r := m.recs[tc.from+i]; r.Event == "PermissionRequest" {
					if m.waits[tc.from+i] != nil {
						t.Error("the question was held as a permission request")
					}
					tr := m.d.Tree()
					if len(tr.Permissions) != 0 {
						t.Errorf("open requests: %+v", tr.Permissions)
					}
					asked = *tr.Sessions[0].Nodes[0].Attention
				}
			}
			if asked.RequestID != "" || !strings.Contains(asked.Title, "uale file della cartella docs") || asked.Detail == "" {
				t.Errorf("attention: %+v", asked)
			}
			j := journalKinds(m.d)[before:]
			// 1.2: answered in the tool, the question's announcement is dropped.
			if want := "needs_you(question)@root attention_cleared(question)@root task_done@root"; strings.Join(j, " ") != want {
				t.Errorf("journal %v, want %s", j, want)
			}
		})
	}
}

// M12/M13: the task is over when a Stop lists no background task, of any
// kind; a <task-notification> prompt is the same task going on.
func TestMacTaskDoneWhenNoBackgroundTask(t *testing.T) {
	m := newMacReplay(t, fxMacCLI)
	m.to(34)
	before := len(m.d.JournalAfter(0))
	got := m.to(80)
	expectStates(t, got, 49-35, []string{
		"Stop: root=working af250=needs_attention(permission) a658d=needs_attention(permission) aff7b=working",
	})
	expectStates(t, got, 64-35, []string{
		"SubagentStop: root=working af250=needs_attention(permission) a658d=completed aff7b=working",
		"UserPromptSubmit: root=working af250=needs_attention(permission) a658d=completed aff7b=working",
		"SubagentStop: root=working af250=needs_attention(permission) a658d=completed aff7b=completed",
		"Stop: root=working af250=needs_attention(permission) a658d=completed aff7b=completed",
		"UserPromptSubmit: root=working af250=needs_attention(permission) a658d=completed aff7b=completed",
		"SubagentStop: root=working af250=needs_attention(permission) a658d=completed aff7b=completed",
		"Stop: root=working af250=needs_attention(permission) a658d=completed aff7b=completed",
	})
	expectStates(t, got, 74-35, []string{
		"SubagentStop: root=working af250=completed a658d=completed aff7b=completed",
		"UserPromptSubmit: root=working af250=completed a658d=completed aff7b=completed",
		"PreToolUse: root=working af250=completed a658d=completed aff7b=completed",
		"PostToolUseFailure: root=working af250=completed a658d=completed aff7b=completed",
		"Stop: root=completed af250=completed a658d=completed aff7b=completed",
	})
	j := journalKinds(m.d)[before:]
	if n := count(j, "task_done"); n != 1 || j[len(j)-1] != "task_done@root" {
		t.Errorf("journal %v: want one task_done, at the end", j)
	}
	root := m.d.Tree().Sessions[0].Nodes[0]
	if !strings.HasPrefix(root.Title, "Usa tre subagenti") {
		t.Errorf("a task notification renamed the task: %q", root.Title)
	}
	for _, e := range m.d.JournalAfter(0) {
		if e.Kind == api.JournalTaskDone && e.At.Equal(m.recs[78].At) {
			if d := e.DurationMs; d < 134000 || d > 135000 { // 19:03:40.975 → 19:05:55.675
				t.Errorf("task_done duration %d ms: the notifications restarted the timer", d)
			}
		}
	}

	// One background subagent: Stop lists it, its notification turn ends the task.
	m.to(80)
	before = len(m.d.JournalAfter(0))
	got = m.to(100)
	expectStates(t, got, 85-81, []string{"Stop: root=working a937e=working"})
	expectStates(t, got, 99-81, []string{"Stop: root=completed a937e=completed"})
	if j := journalKinds(m.d)[before:]; count(j, "task_done") != 1 {
		t.Errorf("journal %v: want one task_done", j)
	}
}

// M13: a Bash command left running in the background (type shell) keeps
// the task open, even once the parent's turn has been quiet for long.
func TestMacBackgroundShellKeepsTaskOpen(t *testing.T) {
	m := newMacReplay(t, fxMacCLI)
	m.to(117)
	before := len(m.d.JournalAfter(0))
	got := m.to(121)
	expectStates(t, got, 3, []string{"Stop: root=working"})
	root := m.d.Tree().Sessions[0].Nodes[0]
	if root.Activity == nil || !strings.Contains(root.Activity.Detail, "background command") {
		t.Errorf("activity: %+v", root.Activity)
	}
	m.d.sweep(m.c.t.Add(5 * time.Minute))
	if got := nodeStates(m.d.Tree()); got != "root=working" {
		t.Errorf("after 5 quiet minutes: %q", got)
	}
	if j := journalKinds(m.d)[before:]; count(j, "task_done") != 0 {
		t.Errorf("journal %v: no task_done while the command runs", j)
	}

	// Synthetic: the command ends, Claude reads its notification, and the
	// Stop after it lists nothing.
	sid := strings.TrimPrefix(m.d.Tree().Sessions[0].Key, "claude:")
	m.c.t = m.c.t.Add(5 * time.Minute)
	run(t, m.d, m.c, api.HarnessClaude, sid, []step{
		{"UserPromptSubmit", []any{"prompt", "<task-notification>\n<task-id>bgen9k01</task-id>\n<status>completed</status>\n</task-notification>"},
			map[string]api.State{"": api.Working}},
		{"Stop", []any{"background_tasks", []any{}}, map[string]api.State{"": api.Completed}},
	})
	if r := m.d.Tree().Sessions[0].Nodes[0]; !strings.HasPrefix(r.Title, "Esegui con Bash") {
		t.Errorf("the notification renamed the task: %q", r.Title)
	}
	if j := journalKinds(m.d)[before:]; strings.Join(j, " ") != "task_done@root" {
		t.Errorf("journal %v", j)
	}
}

// M14: an interrupt (Esc in the CLI, stop in the app) sends no event. The
// turn settles from the transcript, or after a long silence when there is
// none to read; never as a finished task.
func TestMacInterruptSettlesWithoutTaskDone(t *testing.T) {
	for _, tc := range []struct {
		name   string
		prompt int // the prompt that was interrupted
	}{
		{fxMacCLI, 122},
		{fxMacDesktop, 61},
	} {
		for _, readable := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/transcript=%v", tc.name, readable), func(t *testing.T) {
				m := newMacReplay(t, tc.name)
				m.to(tc.prompt)
				at := m.recs[tc.prompt].At
				before := len(m.d.JournalAfter(0))
				defer func(f func(string) (claudelog.Turn, bool)) { readTurn = f }(readTurn)
				readTurn = func(string) (claudelog.Turn, bool) {
					return claudelog.Turn{Over: true, At: at.Add(3 * time.Second)}, readable
				}
				m.d.settleTurns(at.Add(20 * time.Second))
				if got := nodeStates(m.d.Tree()); !strings.HasPrefix(got, "root=working") {
					t.Fatalf("settled too soon: %q", got)
				}
				m.d.settleTurns(at.Add(2 * time.Minute))
				want := "root=idle"
				if !readable {
					want = "root=working" // nothing says yet that it stopped
				}
				if got := nodeStates(m.d.Tree()); !strings.HasPrefix(got, want) {
					t.Errorf("after 2 minutes: %q, want %s", got, want)
				}
				m.d.settleTurns(at.Add(25 * time.Minute))
				if got := nodeStates(m.d.Tree()); !strings.HasPrefix(got, "root=idle") {
					t.Errorf("after 25 minutes: %q", got)
				}
				m.c.t = at.Add(25 * time.Minute)
				m.d.sweep(m.c.t)
				if j := journalKinds(m.d)[before:]; count(j, "task_done") != 0 {
					t.Errorf("journal %v: an interrupt announced as a finished task", j)
				}
			})
		}
	}
}

// M16: the transcript's entrypoint says where the session runs (cli or
// claude-desktop); M17: the app's session_title is the session's title;
// M3: the model comes with the tool events.
func TestMacSurfaceTitleModel(t *testing.T) {
	for _, tc := range []struct {
		name, entrypoint, surface, title string
	}{
		{fxMacCLI, "cli", api.SurfaceCLI, ""},
		{fxMacDesktop, "claude-desktop", api.SurfaceDesktop, "Riassunto del README.txt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			m := newMacReplay(t, tc.name)
			m.transcript = filepath.Join(dir, "5e551011-0000-4000-8000-000000000003.jsonl")
			m.to(0)
			if s := m.d.Tree().Sessions[0]; s.Surface != api.SurfaceUnknown {
				t.Errorf("surface %q before the transcript exists", s.Surface)
			}
			line := `{"type":"user","entrypoint":"` + tc.entrypoint + `","message":{"role":"user","content":"x"}}` + "\n"
			if err := os.WriteFile(m.transcript, []byte(`{"type":"summary","summary":"x"}`+"\n"+line), 0o600); err != nil {
				t.Fatal(err)
			}
			m.all()
			s := m.d.Tree().Sessions[0]
			if s.Surface != tc.surface || s.Title != tc.title || s.Nodes[0].Model != "claude-opus-5-5" {
				t.Errorf("surface %q title %q model %q, want %q %q claude-opus-5-5", s.Surface, s.Title, s.Nodes[0].Model,
					tc.surface, tc.title)
			}
		})
	}
}

// M17: the app's own MCP tools (mcp__ccd_*, e.g. the plan it shows) are
// no work to report: the activity shown stays the last real tool.
func TestMacAppToolsNotShown(t *testing.T) {
	m := newMacReplay(t, fxMacDesktop)
	m.to(6) // PreToolUse of mcp__ccd_turn__update_plan
	if a := m.d.Tree().Sessions[0].Nodes[0].Activity; a != nil {
		t.Errorf("activity during the app's tool: %+v", a)
	}
	m.to(8)
	if a := m.d.Tree().Sessions[0].Nodes[0].Activity; a == nil || a.Tool != "Write" {
		t.Errorf("activity during Write: %+v", a)
	}
}

// A permission request for one of the app's own tools is not held for the
// deck nor announced: the app answers it itself.
func TestAppToolPermissionNotHeld(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)}
	d := New(Options{Now: c.now})
	sid := "5e551011-0000-4000-8000-000000000004"
	run(t, d, c, api.HarnessClaude, sid, []step{
		{"UserPromptSubmit", []any{"prompt", "pianifica"}, nil},
		{"PreToolUse", []any{"tool_name", "mcp__ccd_turn__update_plan", "tool_use_id", "toolu_p1", "mcp_server", "ccd_turn"}, nil},
	})
	ev, _ := ParseClaude(hookJSON(t, sid, "PermissionRequest", "tool_name", "mcp__ccd_turn__update_plan", "mcp_server", "ccd_turn"))
	if w := d.Apply(ev); w != nil {
		t.Error("held for the deck")
	}
	if got := nodeStates(d.Tree()); got != "root=working" {
		t.Errorf("states %q", got)
	}
	if j := journalKinds(d); count(j, "needs_you") != 0 {
		t.Errorf("journal %v", j)
	}
}

// 1.2: a permission seen only through Notification (no request held: the
// app's dialog asked) is cleared by the tool's PostToolUse; one the deck
// held closes with permission_closed only.
func TestMacAttentionCleared(t *testing.T) {
	m := newMacReplay(t, fxMacDesktop)
	m.to(7)
	before := len(m.d.JournalAfter(0))
	got := m.to(10)
	expectStates(t, got, 0, []string{
		"PreToolUse: root=working",
		"Notification: root=needs_attention(permission)",
		"PostToolUse: root=working",
	})
	j := journalKinds(m.d)[before:]
	if want := "needs_you(permission)@root attention_cleared(permission)@root"; strings.Join(j, " ") != want {
		t.Errorf("journal %v, want %s", j, want)
	}
	m.all()
	for _, e := range m.d.JournalAfter(0) {
		if e.Kind == api.JournalAttentionCleared && e.RequestID != "" {
			t.Errorf("attention_cleared with a request id: %+v", e)
		}
	}
	if j := journalKinds(m.d); count(j, api.JournalAttentionCleared) != 2 {
		t.Errorf("journal %v: want 2 attention_cleared (the permission, the question)", j)
	}

	// The CLI: every needs_you without a request id is cleared once.
	c := newMacReplay(t, fxMacCLI)
	c.all()
	open := map[string]int{}
	for _, e := range c.d.JournalAfter(0) {
		switch {
		case e.Kind == api.JournalNeedsYou && e.RequestID == "":
			open[e.NodeID+" "+e.Reason]++
		case e.Kind == api.JournalAttentionCleared:
			open[e.NodeID+" "+e.Reason]--
		}
	}
	for k, n := range open {
		if n != 0 {
			t.Errorf("%s: %d needs_you not cleared", k, n)
		}
	}
}

// An interrupted question: the turn settles and the question is cleared.
func TestSettledQuestionCleared(t *testing.T) {
	m := newMacReplay(t, fxMacCLI)
	m.to(104) // the question is open
	at := m.recs[104].At
	defer func(f func(string) (claudelog.Turn, bool)) { readTurn = f }(readTurn)
	readTurn = func(string) (claudelog.Turn, bool) { return claudelog.Turn{Over: true, At: at.Add(time.Second)}, true }
	m.d.settleTurns(at.Add(2 * time.Minute))
	j := journalKinds(m.d)
	if j[len(j)-1] != "attention_cleared(question)@root" {
		t.Errorf("journal ends with %v", j[len(j)-3:])
	}
}

// An input request followed straight by a question: the input's
// announcement is cleared before the question's is made (review of #8).
func TestInputThenQuestionClearsInput(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)}
	d := New(Options{Now: c.now})
	run(t, d, c, api.HarnessClaude, "5e551011-0000-4000-8000-000000000005", []step{
		{"UserPromptSubmit", []any{"prompt", "configura il server"}, nil},
		{"Notification", []any{"notification_type", "agent_needs_input", "message", "Claude needs your input"},
			map[string]api.State{"": api.NeedsAttention}},
		{"PreToolUse", []any{"tool_name", "AskUserQuestion", "tool_use_id", "toolu_q1", "tool_input", map[string]any{
			"questions": []any{map[string]any{"question": "Quale porta?", "options": []any{
				map[string]any{"label": "8080"}, map[string]any{"label": "9090"}}}}}}, map[string]api.State{"": api.NeedsAttention}},
		{"PostToolUse", []any{"tool_name", "AskUserQuestion", "tool_use_id", "toolu_q1"}, map[string]api.State{"": api.Working}},
	})
	want := "needs_you(input)@root attention_cleared(input)@root needs_you(question)@root attention_cleared(question)@root"
	if got := strings.Join(journalKinds(d), " "); got != want {
		t.Errorf("journal %s\nwant %s", got, want)
	}
}

// W4 (Windows 11, CLI): after Esc the transcript had nothing past the
// prompt but an api-request line: no interrupt line, so the turn never
// read as over. With no event and nothing written for blindSettleAfter,
// the turn settles idle all the same; a tool call still running doesn't.
func TestInterruptWithoutTranscriptLine(t *testing.T) {
	for _, inTool := range []bool{false, true} {
		m := newMacReplay(t, fxMacCLI)
		m.to(122)
		at := m.recs[122].At
		before := len(m.d.JournalAfter(0))
		defer func(f func(string) (claudelog.Turn, bool)) { readTurn = f }(readTurn)
		readTurn = func(string) (claudelog.Turn, bool) {
			return claudelog.Turn{Over: false, InTool: inTool, At: at.Add(time.Second)}, true
		}
		m.d.settleTurns(at.Add(2 * time.Minute))
		if got := nodeStates(m.d.Tree()); !strings.HasPrefix(got, "root=working") {
			t.Fatalf("inTool=%v: settled after 2 minutes: %q", inTool, got)
		}
		m.d.settleTurns(at.Add(blindSettleAfter + time.Minute))
		want := "root=idle"
		if inTool {
			want = "root=working" // a long build or test run writes nothing until it ends
		}
		if got := nodeStates(m.d.Tree()); !strings.HasPrefix(got, want) {
			t.Errorf("inTool=%v: after %v: %q, want %s", inTool, blindSettleAfter+time.Minute, got, want)
		}
		if j := journalKinds(m.d)[before:]; count(j, "task_done") != 0 {
			t.Errorf("journal %v", j)
		}
	}
}
