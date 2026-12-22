package desk

import (
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// Windows reuses process ids and keeps a process's ParentProcessId after
// its parent exits: that id can name a newer, unrelated process. A parent
// that started after its child is not its parent: the chain stops there.
func TestProcessChainStopsAtReusedParentID(t *testing.T) {
	t0 := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	defer func(f func() ([]procInfo, error)) { processTable = f }(processTable)
	processTable = func() ([]procInfo, error) {
		return []procInfo{
			{PID: 5200, PPID: 4100, Name: "claude.exe", Start: t0.Add(10 * time.Minute)},
			// pwsh.exe that started claude has exited; its id now belongs to the Claude app.
			{PID: 4100, PPID: 900, Name: "Claude.exe", Start: t0.Add(20 * time.Minute)},
			{PID: 900, PPID: 4, Name: "explorer.exe", Start: t0},
		}, nil
	}
	chain := processChain(5200)
	if len(chain) != 1 || chain[0].Name != "claude.exe" {
		t.Errorf("chain %+v: went past a parent id that was reused", chain)
	}
	if s := surfaceOf(chain); s != api.SurfaceUnknown {
		t.Errorf("surface %s", s)
	}

	// The same table with the real parent: the chain goes on.
	processTable = func() ([]procInfo, error) {
		return []procInfo{
			{PID: 5200, PPID: 4100, Name: "claude.exe", Start: t0.Add(10 * time.Minute)},
			{PID: 4100, PPID: 3000, Name: "pwsh.exe", Start: t0.Add(5 * time.Minute)},
			{PID: 3000, PPID: 900, Name: "WindowsTerminal.exe", Start: t0.Add(time.Minute)},
		}, nil
	}
	if chain := processChain(5200); len(chain) != 3 || surfaceOf(chain) != api.SurfaceCLI {
		t.Errorf("chain %+v", chain)
	}
}
