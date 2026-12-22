package desk

import (
	"testing"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// A Claude Code started from another Claude Code's shell (a hand-run
// `claude -p`, a script an agent runs) has a process called claude above it.
// On Linux there is no Claude or Codex app: that process is the CLI of the
// outer session, not a desktop app, so the nested session is not "desktop".
func TestNestedCLIIsNotTheDesktopApp(t *testing.T) {
	defer func(f func() ([]procInfo, error), g string) { processTable, hostOS = f, g }(processTable, hostOS)
	processTable = func() ([]procInfo, error) {
		return []procInfo{
			{PID: 300, PPID: 200, Name: "claude"}, // the nested session
			{PID: 200, PPID: 100, Name: "sh"},
			{PID: 100, PPID: 1, Name: "claude"}, // the outer session's CLI
		}, nil
	}

	hostOS = "linux"
	chain := processChain(300)
	if got := surfaceOf(chain); got != api.SurfaceUnknown {
		t.Errorf("linux: surface %q for %+v, want unknown (no desktop app on Linux)", got, chain)
	}
	if len(chain) != 3 {
		t.Errorf("linux: chain %+v stopped at the outer claude, which is not a window", chain)
	}

	// Where the apps exist the rule is unchanged.
	for _, goos := range []string{"darwin", "windows"} {
		hostOS = goos
		if got := surfaceOf(processChain(300)); got != api.SurfaceDesktop {
			t.Errorf("%s: surface %q, want desktop", goos, got)
		}
	}
}
