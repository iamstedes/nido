package desk

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// W3: a test deck (and Codex, always) has no `claude agents` list to take a
// session's process from. `agentctl hook` sends the chain of processes
// above it while it still runs (its shell may exit right after); the
// session's process is the first one that is no shell. Synthetic Windows
// chains from the Windows 11 check.
func TestSessionPIDFromHookChain(t *testing.T) {
	for _, c := range []struct {
		name  string
		chain []procInfo // as agentctl hook saw it: its parent first
		table []procInfo // the processes still there when the daemon looks
		pid   int
		kind  string
	}{
		{"CLI in Windows Terminal", []procInfo{
			{PID: 800, Name: "cmd.exe"}, {PID: 700, Name: "claude.exe"}, {PID: 600, Name: "powershell.exe"},
		}, []procInfo{ // cmd.exe and agentctl.exe have exited
			{PID: 700, PPID: 600, Name: "claude.exe"},
			{PID: 600, PPID: 500, Name: "powershell.exe"},
			{PID: 500, PPID: 400, Name: "WindowsTerminal.exe"},
			{PID: 400, PPID: 4, Name: "explorer.exe"},
		}, 700, "terminal"},
		{"CLI in the app's terminal panel", []procInfo{
			{PID: 800, Name: "bash.exe"}, {PID: 700, Name: "claude.exe"},
		}, []procInfo{
			{PID: 700, PPID: 600, Name: "claude.exe"},
			{PID: 600, PPID: 300, Name: "powershell.exe"},
			{PID: 300, PPID: 400, Name: "claude.exe"},
		}, 700, "claude-desktop"},
		{"hook run without a shell", []procInfo{{PID: 700, Name: "claude"}}, []procInfo{
			{PID: 700, PPID: 500, Name: "claude"},
			{PID: 500, PPID: 1, Name: "iTerm2"},
		}, 700, "terminal"},
	} {
		t.Run(c.name, func(t *testing.T) {
			defer func(f func() ([]procInfo, error), g string) { processTable, hostOS = f, g }(processTable, hostOS)
			processTable = func() ([]procInfo, error) { return c.table, nil }
			hostOS = "windows" // the chains are Windows ones (and the app only exists there and on macOS)
			d := New(Options{})
			ev, _ := ParseClaude(hookJSON(t, "5e551011-0000-4000-8000-000000000010", "SessionStart", "source", "startup"))
			ev.HookChain = c.chain
			d.Apply(ev)
			s := d.Tree().Sessions[0] // at once: no lookup after the hook has gone
			if s.PID != c.pid || !s.Capabilities.Focus {
				t.Errorf("pid %d focus %v, want %d", s.PID, s.Capabilities.Focus, c.pid)
			}
			if ft := d.focusTarget(s.Session); ft.Kind != c.kind || ft.PID != c.pid || len(ft.ProcessChain) < 2 {
				t.Errorf("focus target %+v", ft)
			}
			// The surface comes from the process chain in the background:
			// wait for it before processTable goes back (no race).
			waitFor(t, func() bool { return d.Tree().Sessions[0].Surface != api.SurfaceUnknown })
		})
	}
}

// A chain with no process but shells finds nothing: a later hook tries
// again, up to hookChainTries times.
func TestHookChainRetries(t *testing.T) {
	d := New(Options{})
	sid := "5e551011-0000-4000-8000-000000000013"
	send := func(name string, chain []procInfo) {
		ev, _ := ParseClaude(hookJSON(t, sid, name, "prompt", "ciao"))
		ev.HookChain = chain
		d.Apply(ev)
	}
	send("SessionStart", []procInfo{{PID: 800, Name: "cmd.exe"}})
	if pid := d.Tree().Sessions[0].PID; pid != 0 {
		t.Fatalf("pid %d from a chain of shells", pid)
	}
	send("UserPromptSubmit", []procInfo{{PID: 801, Name: "cmd.exe"}, {PID: 700, Name: "codex.exe"}})
	if pid := d.Tree().Sessions[0].PID; pid != 700 {
		t.Errorf("pid %d after a later hook, want 700", pid)
	}

	d = New(Options{})
	for i := 0; i < hookChainTries; i++ {
		send("UserPromptSubmit", []procInfo{{PID: 800 + i, Name: "pwsh.exe"}})
	}
	send("UserPromptSubmit", []procInfo{{PID: 700, Name: "codex.exe"}})
	if pid := d.Tree().Sessions[0].PID; pid != 0 {
		t.Errorf("pid %d: looked again after %d tries", pid, hookChainTries)
	}
}

func TestHookChainEncoding(t *testing.T) {
	table := []procInfo{
		{PID: 900, PPID: 800, Name: "agentctl.exe"},
		{PID: 800, PPID: 700, Name: "cmd.exe"},
		{PID: 700, PPID: 600, Name: "Code - Insiders.exe"},
		{PID: 600, PPID: 600, Name: "loop"},
	}
	chain := ancestors(table, 800, 4)
	if len(chain) != 3 || chain[0].PID != 800 || chain[1].Name != "Code - Insiders.exe" || chain[2].PID != 600 {
		t.Fatalf("ancestors %+v", chain)
	}
	got := decodeChain(encodeChain(chain))
	if len(got) != 3 || got[1] != (procInfo{PID: 700, Name: "Code - Insiders.exe"}) {
		t.Errorf("round trip %+v", got)
	}
	for _, bad := range []string{"", "x", `[{"pid":"a"}]`, `[{"pid":-3,"name":"x"}]`} {
		if c := decodeChain(bad); len(c) != 0 {
			t.Errorf("%q decoded to %+v", bad, c)
		}
	}
}

// The chain comes only through the unix socket (agentctl hook); a header
// on the loopback listener, where Claude's http hooks post, is ignored.
func TestHookChainHeaderOnlyOnSocket(t *testing.T) {
	d := New(Options{})
	body := string(hookJSON(t, "5e551011-0000-4000-8000-000000000011", "UserPromptSubmit", "prompt", "ciao"))
	var got []int
	hookChainSeen = func(c []procInfo) { got = append(got, len(c)) }
	defer func() { hookChainSeen = nil }()
	hdr := encodeChain([]procInfo{{PID: 4242, Name: "claude"}})

	req := httptest.NewRequest(http.MethodPost, "/desk/v1/hooks/claude", strings.NewReader(body))
	req.Header.Set(HookChainHeader, hdr)
	d.Handler(nil).ServeHTTP(httptest.NewRecorder(), req)

	req = httptest.NewRequest(http.MethodPost, "/desk/v1/hooks/claude", strings.NewReader(body))
	req.Header.Set(HookChainHeader, hdr)
	req.Header.Set(TokenHeader, "tok")
	d.HookHandler("tok").ServeHTTP(httptest.NewRecorder(), req)

	if len(got) != 2 || got[0] != 1 || got[1] != 0 {
		t.Errorf("chains seen %v, want [1 0]", got)
	}
	_ = api.HarnessClaude
}

// W5: an ended session stays in the tree (ended, for endedKeepSeconds) but
// nothing can be done with it: its process is gone, so no focus.
func TestEndedSessionCapabilities(t *testing.T) {
	d := New(Options{})
	sid := "5e551011-0000-4000-8000-000000000012"
	ev, _ := ParseClaude(hookJSON(t, sid, "UserPromptSubmit", "prompt", "ciao"))
	d.Apply(ev)
	d.mu.Lock()
	d.sessions["claude:"+sid].PID = 4242
	d.mu.Unlock()
	if c := d.Tree().Sessions[0].Capabilities; !c.Focus || !c.Status {
		t.Fatalf("before the end: %+v", c)
	}
	ev, _ = ParseClaude(hookJSON(t, sid, "SessionEnd", "reason", "prompt_input_exit"))
	d.Apply(ev)
	s := d.Tree().Sessions[0]
	if !s.Ended || s.Capabilities.Focus || s.Capabilities.Status || !s.Capabilities.Copy {
		t.Errorf("ended %v, capabilities %+v", s.Ended, s.Capabilities)
	}
}
