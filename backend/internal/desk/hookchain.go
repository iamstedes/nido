package desk

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/procs"
)

// HookChainHeader carries, from `agentctl hook` over the unix socket, the
// processes above the hook as it saw them while it ran: its parent first,
// then up to hookChainLen ancestors, as JSON [{"pid":…,"name":…}]. The
// session's process is the first that is no shell. It is taken while the
// hook runs because its shell may be gone by the time the daemon looks.
// Read only on the unix socket, never on the loopback listener.
const HookChainHeader = "X-Desk-Hook-Chain"

// hookChainLen bounds the chain a hook sends.
const hookChainLen = 4

// hookChainTries: how many hooks may try to name a session's process
// before the deck stops asking (a chain of shells only names nothing).
const hookChainTries = 5

type chainEntry struct {
	PID  int    `json:"pid"`
	Name string `json:"name"`
}

func encodeChain(c []procInfo) string {
	out := make([]chainEntry, 0, len(c))
	for _, p := range c {
		out = append(out, chainEntry{PID: p.PID, Name: p.Name})
	}
	b, _ := json.Marshal(out)
	return string(b)
}

func decodeChain(s string) []procInfo {
	if len(s) == 0 || len(s) > 4096 {
		return nil
	}
	var in []chainEntry
	if json.Unmarshal([]byte(s), &in) != nil || len(in) > hookChainLen {
		return nil
	}
	out := make([]procInfo, 0, len(in))
	for _, e := range in {
		if e.PID <= 1 || e.Name == "" || len(e.Name) > 260 {
			return nil
		}
		out = append(out, procInfo{PID: e.PID, Name: e.Name})
	}
	return out
}

// ancestors is pid and the processes above it in table, up to n.
func ancestors(table []procInfo, pid, n int) []procInfo {
	byPID := make(map[int]procInfo, len(table))
	for _, p := range table {
		byPID[p.PID] = p
	}
	var out []procInfo
	for len(out) < n && pid > 1 {
		p, ok := byPID[pid]
		if !ok {
			break
		}
		out = append(out, procInfo{PID: p.PID, Name: p.Name})
		if p.PPID == pid {
			break
		}
		pid = p.PPID
	}
	return out
}

// HookOwnsRun reports whether the hook that sent chain belongs to the
// program `agentctl run` started (runPID), and not to a tool started inside
// it: a `claude -p` that Claude runs in its Bash tool inherits the run id,
// and tying the run to its session would type the person's message into the
// wrong conversation. The session's process (the first that is no shell)
// must be the run's program, or the direct child of a launcher script: a
// shell, or for Codex also node (its npm launcher). Anything that can't be
// checked is a no.
func HookOwnsRun(chain string, runPID int, harness string) bool {
	c := decodeChain(chain)
	for i, p := range c {
		if isShell(p.Name) {
			continue
		}
		if p.PID == runPID {
			return true
		}
		if i+1 >= len(c) || c[i+1].PID != runPID {
			return false
		}
		parent := c[i+1].Name
		return isShell(parent) || harness == api.HarnessCodex && exeName(parent) == "node"
	}
	// Shells only: the program is itself a script whose shell runs the hook.
	for _, p := range c {
		if p.PID == runPID {
			return true
		}
	}
	return false
}

// HookChain is the chain `agentctl hook` sends ("" when the process table
// can't be read): its own parent and what is above it.
func HookChain() string {
	table, err := processesFrom(procs.List)
	if err != nil {
		return ""
	}
	c := ancestors(table, os.Getppid(), hookChainLen)
	if len(c) == 0 {
		return ""
	}
	return encodeChain(c)
}

// shells run command hooks: the session's process is above them.
var shells = map[string]bool{"sh": true, "bash": true, "zsh": true, "dash": true, "fish": true, "ksh": true,
	"cmd": true, "powershell": true, "pwsh": true}

func exeName(name string) string {
	return strings.TrimSuffix(strings.ToLower(programName(name)), ".exe")
}

// isShell also knows the "-zsh" a login shell calls itself.
func isShell(name string) bool { return shells[strings.TrimPrefix(exeName(name), "-")] }

// sessionProcess is the first process of a hook's chain that is no shell
// (0 when there is none).
func sessionProcess(chain []procInfo) int {
	for _, p := range chain {
		if !isShell(p.Name) {
			return p.PID
		}
	}
	return 0
}
