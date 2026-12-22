package mock

import (
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

func names(ft api.FocusTarget) []string {
	var out []string
	for _, p := range ft.ProcessChain {
		out = append(out, p.Name)
	}
	return out
}

func eq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestFocusTargetByOS(t *testing.T) {
	m := New(time.Unix(0, 0), 1)
	term := api.Session{Key: "codex:t1", Harness: api.HarnessCodex, Surface: api.SurfaceCLI, Cwd: "/home/user/dev/example"}
	app := api.Session{Key: "claude:a1", Harness: api.HarnessClaude, Surface: api.SurfaceDesktop, Cwd: "/home/user/dev/example"}

	m.GOOS = "windows"
	if ft := m.focusTarget(term); ft.Kind != "terminal" || !eq(names(ft), []string{"node", "pwsh.exe", "WindowsTerminal.exe"}) || ft.DeepLink != "codex://threads/t1" || ft.Cwd != term.Cwd {
		t.Fatalf("windows terminal %+v", ft)
	}
	if ft := m.focusTarget(app); ft.Kind != "claude-desktop" || !eq(names(ft), []string{"Claude.exe"}) || ft.DeepLink != "" {
		t.Fatalf("windows app %+v", ft)
	}

	m.GOOS = "darwin"
	if ft := m.focusTarget(term); !eq(names(ft), []string{"node", "zsh", "login", "Terminal"}) || ft.PID != 4242 {
		t.Fatalf("darwin terminal %+v", ft)
	}
	if ft := m.focusTarget(app); !eq(names(ft), []string{"Claude"}) {
		t.Fatalf("darwin app %+v", ft)
	}
}

func TestFocusPIDLeadsTheTerminalChain(t *testing.T) {
	m := New(time.Unix(0, 0), 1)
	m.GOOS = "darwin"
	m.FocusPID = 31337
	term := api.Session{Key: "codex:t1", Harness: api.HarnessCodex, Surface: api.SurfaceCLI}
	ft := m.focusTarget(term)
	if ft.PID != 31337 || len(ft.ProcessChain) != 5 || ft.ProcessChain[0].PID != 31337 || ft.ProcessChain[1].Name != "node" {
		t.Fatalf("with focus pid %+v", ft)
	}
	// The desktop app's target does not change.
	app := api.Session{Key: "claude:a1", Harness: api.HarnessClaude, Surface: api.SurfaceDesktop}
	if ft := m.focusTarget(app); ft.PID != 5120 || len(ft.ProcessChain) != 1 {
		t.Fatalf("app with focus pid %+v", ft)
	}
}

func TestFocusPIDFromEnv(t *testing.T) {
	for v, want := range map[string]int{"": 0, "42": 42, " 7 ": 7, "x": 0, "-3": 0} {
		t.Setenv(FocusPIDEnv, v)
		if got := FocusPIDFromEnv(); got != want {
			t.Errorf("%q: %d, want %d", v, got, want)
		}
	}
}
