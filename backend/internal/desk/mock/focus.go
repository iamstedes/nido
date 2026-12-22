package mock

import (
	"os"
	"runtime"
	"strconv"
	"strings"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// FocusPIDEnv is the environment variable that sets FocusPID, like
// `agentctl desk-mock --focus-pid`.
const FocusPIDEnv = "AGENTS_DESK_MOCK_FOCUS_PID"

// FocusPIDFromEnv reads FocusPIDEnv: 0 when unset or not a positive number.
func FocusPIDFromEnv() int {
	n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(FocusPIDEnv)))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// focusTarget is where a session's window would be: the process names are
// synthetic but shaped like each OS (a shell under a terminal app; the
// desktop app on its own). The PIDs are made up, so the app's native focus
// finds no window and says so, unless FocusPID puts a real process (say, a
// terminal window opened for the test) at the head of the terminal chain.
func (m *Mock) focusTarget(st api.Session) api.FocusTarget {
	goos := m.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	var ft api.FocusTarget
	switch {
	case st.Surface == api.SurfaceDesktop && goos == "darwin":
		ft = api.FocusTarget{Kind: "claude-desktop", PID: 5120, ProcessChain: []api.Process{{PID: 5120, Name: "Claude"}}}
	case st.Surface == api.SurfaceDesktop:
		ft = api.FocusTarget{Kind: "claude-desktop", PID: 5120, ProcessChain: []api.Process{{PID: 5120, Name: "Claude.exe"}}}
	case goos == "darwin":
		ft = api.FocusTarget{Kind: "terminal", PID: 4242, ProcessChain: []api.Process{
			{PID: 4242, Name: "node"}, {PID: 4100, Name: "zsh"}, {PID: 4050, Name: "login"}, {PID: 3900, Name: "Terminal"}}}
	default:
		ft = api.FocusTarget{Kind: "terminal", PID: 4242, ProcessChain: []api.Process{
			{PID: 4242, Name: "node"}, {PID: 4100, Name: "pwsh.exe"}, {PID: 3900, Name: "WindowsTerminal.exe"}}}
	}
	ft.Cwd = st.Cwd
	if ft.Kind == "terminal" && m.FocusPID > 0 {
		ft.PID = m.FocusPID
		ft.ProcessChain = append([]api.Process{{PID: m.FocusPID, Name: "focus-pid"}}, ft.ProcessChain...)
	}
	if st.Harness == api.HarnessCodex {
		ft.DeepLink = "codex://threads/" + strings.TrimPrefix(st.Key, "codex:")
	}
	return ft
}
