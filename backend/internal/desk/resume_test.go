package desk

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/inbox"
)

// A session that ended for one process (a second window on the same
// conversation closed, or its SessionEnd overtook the SessionStart of the one
// that resumed it) and works on is not an ended session.
func TestEndedSessionWorksOn(t *testing.T) {
	for _, first := range []step{
		{"UserPromptSubmit", []any{"prompt", "continua"}, nil},
		{"PreToolUse", []any{"tool_name", "Read", "tool_use_id", "t1"}, nil},
		{"PermissionRequest", []any{"tool_name", "Bash", "tool_input", map[string]any{"command": "ls"}}, nil},
	} {
		c := &clock{t: time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)}
		d := New(Options{Now: c.now})
		run(t, d, c, api.HarnessClaude, "s1", []step{
			{"SessionStart", []any{"source", "resume"}, nil},
			{"SessionEnd", []any{"reason", "other"}, nil},
			first,
		})
		s := d.Tree().Sessions[0]
		if s.Ended || s.Capabilities.SendBlock == api.BlockEnded || s.Nodes[0].EndedAt != nil ||
			s.Nodes[0].State != api.Working && s.Nodes[0].State != api.NeedsAttention {
			t.Errorf("%s: ended %v, block %q, node %+v", first.name, s.Ended, s.Capabilities.SendBlock, s.Nodes[0])
		}
		d.sweep(c.t.Add(11 * time.Minute))
		if len(d.Tree().Sessions) != 1 {
			t.Errorf("%s: a session at work left the tree", first.name)
		}
	}
}

// Hooks that arrive after SessionEnd don't put an ended session back to work,
// and a second SessionEnd is not a second event.
func TestLateHooksAfterSessionEnd(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)}
	d := New(Options{Now: c.now})
	run(t, d, c, api.HarnessClaude, "s1", []step{
		{"UserPromptSubmit", []any{"prompt", "x"}, nil},
		{"SubagentStart", []any{"agent_id", "a1", "agent_type", "Explore"}, nil},
		{"PreToolUse", []any{"tool_name", "Bash", "tool_use_id", "t1"}, nil},
		{"SessionEnd", []any{"reason", "other"}, nil},
		{"PostToolUse", []any{"tool_name", "Bash", "tool_use_id", "t1"}, map[string]api.State{"": api.Completed, "a1": api.Completed}},
		{"PostToolUse", []any{"tool_name", "Bash", "tool_use_id", "t2", "agent_id", "a1"}, map[string]api.State{"a1": api.Completed}},
		{"SessionEnd", []any{"reason", "other"}, nil},
	})
	if s := d.Tree().Sessions[0]; !s.Ended {
		t.Error("a late hook reopened the session")
	}
	ended := 0
	for _, e := range d.JournalAfter(0) {
		if e.Kind == api.JournalSessionEnded {
			ended++
		}
	}
	if ended != 1 {
		t.Errorf("%d session_ended, want 1", ended)
	}
}

// A resumed session runs in another process: the window to bring forward is
// that one's, not the old one's (whose pid Windows may give to anything).
func TestResumedSessionHasItsNewProcess(t *testing.T) {
	d := New(Options{})
	start := func(source string, pid int) {
		ev, _ := ParseClaude(hookJSON(t, "s1", "SessionStart", "source", source))
		ev.HookChain = []procInfo{{PID: pid, Name: "claude.exe"}}
		d.Apply(ev)
	}
	start("startup", 700)
	ev, _ := ParseClaude(hookJSON(t, "s1", "SessionEnd", "reason", "other"))
	d.Apply(ev)
	start("resume", 900)
	if pid := d.Tree().Sessions[0].PID; pid != 900 {
		t.Errorf("pid %d after the resume, want 900", pid)
	}
}

// Another Stop hook can send Claude back to work with no new prompt
// (stop_hook_active): a tool call that starts says the turn goes on.
func TestToolCallAfterStopIsWork(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)}
	d := New(Options{Now: c.now})
	run(t, d, c, api.HarnessClaude, "s1", []step{
		{"UserPromptSubmit", []any{"prompt", "x"}, map[string]api.State{"": api.Working}},
		{"Stop", []any{"background_tasks", []any{}}, map[string]api.State{"": api.Completed}},
		{"PostToolUse", []any{"tool_name", "Bash", "tool_use_id", "t0"}, map[string]api.State{"": api.Completed}}, // late
		{"PreToolUse", []any{"tool_name", "Bash", "tool_use_id", "t1"}, map[string]api.State{"": api.Working}},
		{"PostToolUse", []any{"tool_name", "Bash", "tool_use_id", "t1"}, map[string]api.State{"": api.Working}},
		{"Stop", []any{"background_tasks", []any{}, "stop_hook_active", true}, map[string]api.State{"": api.Completed}},
	})
}

// The same failure reported by two hooks (global and project settings) is one.
func TestRepeatCountsAFailureOnce(t *testing.T) {
	r := newRepeatRig(t)
	for _, id := range []string{"t1", "t2"} {
		kv := []any{"tool_name", "Bash", "tool_use_id", id, "tool_input", map[string]any{"command": "npm test"}}
		for _, name := range []string{"PreToolUse", "PreToolUse", "PostToolUseFailure", "PostToolUseFailure"} {
			r.send(name, kv...)
		}
	}
	r.want("", 0)
}

// The write into the inbox stopped halfway: the text may arrive, so the app
// must not offer it to be pasted ("clipboard" says nothing was written).
func TestInboxWriteUnconfirmedIsNotAClipboard(t *testing.T) {
	d, box, unix, _, event := startInboxDesk(t)
	d.inboxWait = 50 * time.Millisecond
	event("alfa", "SessionStart", "source", "startup")
	box.mu.Lock()
	box.err = inbox.ErrUnconfirmed
	box.mu.Unlock()
	if r := sendText(t, unix.URL, "claude:alfa", "ciao"); r.Status != "fallback" || r.Fallback != api.FallbackCheck {
		t.Fatalf("%+v", r)
	}
	box.mu.Lock()
	box.err = errors.New("never opened")
	box.mu.Unlock()
	if r := sendText(t, unix.URL, "claude:alfa", "ciao"); r.Fallback != api.FallbackClipboard {
		t.Fatalf("%+v", r)
	}
}

// `claude --version` through a launcher (npm's claude.cmd starts node): the
// limit holds for what the launcher started too, or the desk's loop stops.
func TestRunVersionLimitCoversChildren(t *testing.T) {
	if hostOS == "windows" {
		t.Skip("a shell script")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\nsleep 9 &\nwait\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	start := time.Now()
	runVersion("claude")
	if el := time.Since(start); el > versionWait+2*time.Second {
		t.Errorf("took %v, the limit is %v", el, versionWait)
	}
}

// After a restart the seq starts over: a client that names a seq of the
// daemon before gets the events of this one, not none.
func TestReplayAfterARestart(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)}
	d := New(Options{Now: c.now})
	run(t, d, c, api.HarnessClaude, "s1", []step{
		{"UserPromptSubmit", []any{"prompt", "x"}, nil},
		{"Stop", []any{"background_tasks", []any{}}, nil},
	})
	if got := d.JournalAfter(300); len(got) != 1 || got[0].Kind != api.JournalTaskDone {
		t.Errorf("replay after seq 300 of an earlier daemon: %+v", got)
	}
	if got := d.JournalAfter(1); len(got) != 0 {
		t.Errorf("replay after the last seq: %+v", got)
	}
}
