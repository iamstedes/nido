package desk

import (
	"runtime"
	"strings"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/procs"
)

// procInfo is one process: its parent and its program name.
type procInfo struct {
	PID, PPID int
	Name      string
	Start     time.Time // zero when unknown (the Unix table doesn't say)
}

// processTable lists every process, with the start times where they matter.
// Tests replace it.
var processTable = func() ([]procInfo, error) { return processesFrom(procs.ListStarted) }

func processesFrom(list func() ([]procs.Process, error)) ([]procInfo, error) {
	table, err := list()
	if err != nil {
		return nil, err
	}
	out := make([]procInfo, len(table))
	for i, p := range table {
		out[i] = procInfo{PID: p.PID, PPID: p.Parent, Name: p.Name, Start: p.Started}
	}
	return out, nil
}

// hostOS is this computer's operating system; a variable so tests can change it.
var hostOS = runtime.GOOS

// maxChain bounds a process chain (a loop in a broken table stops there too).
const maxChain = 16

// processChain is pid and its ancestors, up to the first window owner the
// deck knows (an app or a terminal) or the top. An editor or app runs
// several processes of its own name and only the outermost may have the
// window, so those above the first one are kept too.
func processChain(pid int) []api.Process {
	if pid <= 0 {
		return nil
	}
	list, err := processTable()
	if err != nil {
		return nil
	}
	byPID := make(map[int]procInfo, len(list))
	for _, p := range list {
		byPID[p.PID] = p
	}
	var out []api.Process
	owner := "" // the window owner reached: only its own name may follow
	for i := 0; i < maxChain && pid > 1; i++ {
		p, ok := byPID[pid]
		if !ok {
			break
		}
		name := programName(p.Name)
		if owner != "" && !strings.EqualFold(name, owner) {
			break
		}
		out = append(out, api.Process{PID: p.PID, Name: name})
		if i > 0 && windowOwner(name) != "" {
			owner = name
		}
		if p.PPID == pid {
			break
		}
		// Windows keeps a ParentProcessId after the parent exits, and may
		// give the id to a newer process: a "parent" younger than its child
		// is someone else.
		if pp, ok := byPID[p.PPID]; ok && !pp.Start.IsZero() && !p.Start.IsZero() && pp.Start.After(p.Start) {
			break
		}
		pid = p.PPID
	}
	return out
}

func programName(comm string) string {
	comm = strings.TrimSpace(comm)
	if i := strings.LastIndexAny(comm, `/\`); i >= 0 {
		comm = comm[i+1:]
	}
	return comm
}

// windowOwner classifies a program that has the session's window: the
// desktop apps, terminals and editors ("" for anything else).
func windowOwner(name string) string {
	n := strings.TrimSuffix(strings.ToLower(name), ".exe")
	switch n {
	case "claude", "codex":
		if hostOS == "linux" {
			return "" // no Claude or Codex app on Linux: a process of that name is the CLI of an outer session
		}
		return n + "-desktop"
	case "windowsterminal", "conhost", "openconsole", "terminal", "iterm2", "alacritty", "kitty", "wezterm-gui",
		"ghostty", "warp", "hyper", "tabby", "code", "code - insiders", "rscode", "cursor", "windsurf", "zed", "idea", "idea64",
		"goland", "goland64", "pycharm", "pycharm64", "webstorm", "webstorm64", "gnome-terminal-server", "konsole",
		"xterm", "tmux: server", "tmux":
		return "terminal"
	}
	return ""
}

// surfaceOf is where a session runs, from its process chain: under the
// Claude or Codex app, or in a terminal (H9: to be checked on real
// computers; unknown otherwise).
func surfaceOf(chain []api.Process) string {
	for _, p := range chain[min(1, len(chain)):] {
		switch windowOwner(p.Name) {
		case "claude-desktop", "codex-desktop":
			return api.SurfaceDesktop
		case "terminal":
			return api.SurfaceCLI
		}
	}
	return api.SurfaceUnknown
}

// focusTarget is where the app should look for a session's window.
func (d *Desk) focusTarget(s api.Session) api.FocusTarget {
	ft := api.FocusTarget{Kind: "unknown", Cwd: s.Cwd}
	if s.Harness == api.HarnessCodex {
		ft.DeepLink = "codex://threads/" + strings.TrimPrefix(s.Key, "codex:")
	}
	pid := s.PID
	if pid == 0 && d.up != nil {
		pid = d.up.SessionPID(s.Harness, strings.TrimPrefix(s.Key, s.Harness+":"))
	}
	if pid <= 0 {
		return ft
	}
	ft.PID = pid
	ft.ProcessChain = processChain(pid)
	ft.Kind = "terminal"
	for _, p := range ft.ProcessChain[min(1, len(ft.ProcessChain)):] {
		if k := windowOwner(p.Name); k != "" {
			ft.Kind = k
			break
		}
	}
	if ft.Kind == "terminal" && s.Surface == api.SurfaceDesktop {
		ft.Kind = s.Harness + "-desktop"
	}
	return ft
}

// surfaceFromProcess sets where a session runs from its process's chain,
// unless the transcript said it first. Without exec's lock (listing
// processes takes a while).
func (d *Desk) surfaceFromProcess(key string, pid int) {
	surface := surfaceOf(processChain(pid))
	if surface == api.SurfaceUnknown {
		return
	}
	d.exec(func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		if s := d.sessions[key]; s != nil && s.entrypoint == "" && s.Surface != surface && s.Surface != api.SurfaceCloud {
			s.Surface, d.dirty = surface, true
		}
	})
}

// findProcess looks up a new session's process (and from it, where it
// runs) a few times: `claude agents` may not list it yet.
func (d *Desk) findProcess(key, harness, sessionID string) {
	if d.up == nil {
		return
	}
	for _, wait := range []time.Duration{0, 3 * time.Second, 10 * time.Second, 30 * time.Second} {
		time.Sleep(wait)
		pid := d.up.SessionPID(harness, sessionID)
		if pid <= 0 {
			continue
		}
		surface := surfaceOf(processChain(pid))
		d.exec(func() {
			d.mu.Lock()
			defer d.mu.Unlock()
			if s := d.sessions[key]; s != nil {
				s.PID = pid
				if surface != api.SurfaceUnknown && s.entrypoint == "" && s.Surface != api.SurfaceCloud { // the transcript says it better
					s.Surface = surface
				}
				d.dirty = true
			}
		})
		return
	}
}

// entrypointTries: how many events read the main transcript for its
// entrypoint before giving up (it may not have its first line yet).
const entrypointTries = 20

// readSurface reads where a Claude session runs from its main transcript's
// entrypoint (M16), until found. Within exec, without mu.
func (d *Desk) readSurface(key string) {
	d.mu.Lock()
	s := d.sessions[key]
	if s == nil || s.Harness != api.HarnessClaude || s.entrypoint != "" || s.entryTries >= entrypointTries ||
		s.root().transcript == "" {
		d.mu.Unlock()
		return
	}
	path := s.root().transcript
	d.mu.Unlock()
	e := entrypointOf(path)
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.sessions[key] != s {
		return
	}
	if e == "" {
		s.entryTries++
		return
	}
	s.entrypoint = e
	if sf := surfaceOfEntrypoint(e); sf != api.SurfaceUnknown && s.Surface != sf && s.Surface != api.SurfaceCloud {
		s.Surface, d.dirty = sf, true
	}
}
