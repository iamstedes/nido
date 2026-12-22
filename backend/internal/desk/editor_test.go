package desk

import (
	"strings"
	"testing"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// The plugin of VS Code, or of an editor built on it, is its own surface
// whatever the editor's program is called.
func TestPluginEntrypointIsTheEditor(t *testing.T) {
	for e, want := range map[string]string{
		"claude-vscode":  api.SurfaceEditor,
		"claude-desktop": api.SurfaceDesktop,
		"cli":            api.SurfaceCLI,
		"sdk-ts":         api.SurfaceUnknown,
	} {
		if got := surfaceOfEntrypoint(e); got != want {
			t.Errorf("%q: %q, want %q", e, got, want)
		}
	}
}

func TestProcessChainReachesTheEditorsWindow(t *testing.T) {
	defer func(f func() ([]procInfo, error)) { processTable = f }(processTable)
	names := func(pid int) (out []string) {
		for _, p := range processChain(pid) {
			out = append(out, p.Name)
		}
		return out
	}
	for _, c := range []struct {
		table []procInfo
		want  string
	}{
		// As seen with the plugin in RSCode.
		{[]procInfo{{PID: 30, PPID: 20, Name: "claude.exe"}, {PID: 20, PPID: 10, Name: "bun.exe"},
			{PID: 10, PPID: 2, Name: "rscode.exe"}, {PID: 2, PPID: 1, Name: "explorer.exe"}},
			"claude.exe bun.exe rscode.exe"},
		// The editor's own processes: the window is the outermost one's.
		{[]procInfo{{PID: 30, PPID: 20, Name: "claude.exe"}, {PID: 20, PPID: 10, Name: "Code.exe"},
			{PID: 10, PPID: 2, Name: "Code.exe"}, {PID: 2, PPID: 1, Name: "explorer.exe"}},
			"claude.exe Code.exe Code.exe"},
	} {
		processTable = func() ([]procInfo, error) { return c.table, nil }
		if got := strings.Join(names(30), " "); got != c.want {
			t.Errorf("chain %q, want %q", got, c.want)
		}
	}
	if windowOwner("RSCode.exe") != "terminal" {
		t.Error("rscode has no window kind")
	}
}
