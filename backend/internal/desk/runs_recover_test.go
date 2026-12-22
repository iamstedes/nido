package desk

import "testing"

func TestHookOwnsRun(t *testing.T) {
	const run = 500
	cases := []struct {
		name, harness, chain string
		want                 bool
	}{
		{"claude itself, behind a shell", "claude", `[{"pid":9,"name":"sh"},{"pid":500,"name":"claude"}]`, true},
		{"claude itself, run by a login shell's child", "claude", `[{"pid":500,"name":"/opt/x/claude"},{"pid":7,"name":"agentctl"},{"pid":6,"name":"-zsh"}]`, true},
		{"a launcher script, no exec", "claude", `[{"pid":9,"name":"sh"},{"pid":8,"name":"node"},{"pid":500,"name":"bash"}]`, true},
		{"claude -p in the Bash tool", "claude", `[{"pid":9,"name":"sh"},{"pid":8,"name":"claude"},{"pid":7,"name":"zsh"},{"pid":500,"name":"claude"}]`, false},
		{"a tool that starts claude with no shell", "claude", `[{"pid":9,"name":"sh"},{"pid":8,"name":"claude"},{"pid":500,"name":"claude"}]`, false},
		{"nested under a node install, no shell", "claude", `[{"pid":8,"name":"node"},{"pid":500,"name":"node"}]`, false},
		{"codex under its node launcher", "codex", `[{"pid":9,"name":"sh"},{"pid":8,"name":"codex"},{"pid":500,"name":"node"}]`, true},
		{"the shells are the program", "claude", `[{"pid":9,"name":"sh"},{"pid":500,"name":"bash"}]`, true},
		{"the run is not above the hook", "claude", `[{"pid":8,"name":"claude"},{"pid":7,"name":"zsh"}]`, false},
		{"no chain", "claude", ``, false},
	}
	for _, c := range cases {
		if got := HookOwnsRun(c.chain, run, c.harness); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// After a restart the daemon asks the open runs for their session. It sends
// to one only after a prompt or an end of turn, and never when two hold the
// same session.
func TestRecoveredRuns(t *testing.T) {
	runs := &fakeRuns{runs: map[string]*fakeRun{}, gate: map[string]chan struct{}{}}
	runs.add(runA).session = "claude:s1"
	runs.add(runB).session = "claude:s2"
	const runC, runD = "1111111111111111", "2222222222222222"
	runs.add(runC).session = "claude:s2" // s2 is open twice
	runs.add(runD)                       // waits at its first question: no session yet
	l := newRunLinks(runs.dial, func() {})
	l.recovering = true
	if _, err := l.target("claude:s1"); err != errConnecting {
		t.Fatalf("before the recovery: %v", err)
	}
	l.recover([]string{runA, runB, runC, runD, "3333333333333333"})
	if _, err := l.target("claude:s1"); err != errRecovered {
		t.Fatalf("recovered, no event yet: %v", err)
	}
	l.observe(Event{Harness: "claude", Name: "PreToolUse", SessionID: "s1"})
	if l.sendable("claude:s1") {
		t.Fatal("a tool event trusted a recovered run")
	}
	l.observe(Event{Harness: "claude", Name: "UserPromptSubmit", SessionID: "s1"})
	l.observe(Event{Harness: "claude", Name: "Stop", SessionID: "s2"})
	if !l.sendable("claude:s1") {
		t.Fatal("s1 has had a prompt: it takes text")
	}
	if _, err := l.target("claude:s2"); err != errTwoRuns {
		t.Fatalf("s2 in two terminals: %v", err)
	}
	// the run that had not reported is left to its SessionStart (which dials
	// it anew: a new connection)
	runs.add(runD)
	l.observe(Event{Harness: "claude", Name: "SessionStart", SessionID: "s4", HookRun: runD})
	waitFor(t, func() bool { return l.sendable("claude:s4") })
	runs.runs[runA].Close()
	waitFor(t, func() bool { return !l.sendable("claude:s1") })
}

func TestTreeNamesAgentctl(t *testing.T) {
	d := New(Options{Version: "test", Agentctl: "/opt/nido/agentctl"})
	if got := d.Tree().Server.Agentctl; got != "/opt/nido/agentctl" {
		t.Errorf("agentctl %q", got)
	}
}
