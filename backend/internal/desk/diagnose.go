package desk

// What `agentctl desk-diagnose` and GET /desk/v1/diagnosis read. They write
// nothing: they read settings files and the process table, and ask Claude Code
// for its version.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/iamstedes/nido/backend/internal/desk/agentpath"
	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/lang"
)

// Diagnose checks the tools and the global hooks of this computer. The files
// are read now, and Claude Code is asked for its version: up to a few seconds.
func (h *Hooks) Diagnose() api.Diagnosis {
	out := api.Diagnosis{Agentctl: h.Agentctl, ClaudeTested: ClaudeTested(), Hooks: []api.HooksCheck{}}
	out.Claude.Path, out.Claude.Found = agentpath.Find("claude")
	if out.Claude.Found && h.ClaudeVersion != nil {
		out.Claude.Version = h.ClaudeVersion()
		out.Claude.VersionTested = VersionTested(out.Claude.Version)
	}
	// The installer's own dry run says if a repair is possible; it need not ask for the version again.
	dry := &Hooks{Agentctl: h.Agentctl, Socket: h.Socket, ClaudeDir: h.ClaudeDir, CodexDir: h.CodexDir, GOOS: h.GOOS,
		ClaudeVersion: func() string { return out.Claude.Version }}
	out.Hooks = append(out.Hooks, dry.check(api.HarnessClaude, h.ClaudeFile()))
	// Codex is optional: nothing to say about it where it isn't used.
	codex := dry.check(api.HarnessCodex, h.CodexFile())
	if _, found := agentpath.Find("codex"); found || codex.Status != "missing" {
		out.Hooks = append(out.Hooks, codex)
	}
	return out
}

// check is the state of one tool's global hooks.
func (h *Hooks) check(tool, file string) api.HooksCheck {
	c := api.HooksCheck{Harness: tool, File: file, Status: h.status(tool)}
	change, err := h.Run(tool, true, true)
	found := HooksInFile(file, tool)
	if found.Invalid && err != nil {
		c.Status, c.Reason = api.HooksUnreadable, err.Error()
		return c
	}
	c.MissingProgram = found.missingProgram
	if c.Status == "partial" {
		c.Missing = found.Missing
	}
	if (c.Status == "installed" || c.Status == "untrusted") && c.MissingProgram == "" {
		return c
	}
	switch {
	case err != nil:
		c.Reason = err.Error()
	case !canRun(h.Agentctl):
		c.Reason = lang.Pick(h.Agentctl+" non c'è più: chiudi Nidō e riaprilo; se non basta, reinstallalo",
			h.Agentctl+" is gone: quit Nidō and open it again; if that isn't enough, reinstall it")
	default:
		c.Repairable = change.Changed
	}
	return c
}

func canRun(program string) bool {
	_, err := exec.LookPath(program)
	return err == nil
}

// hookProgram is the absolute path of the program one of the deck's hooks
// runs: "" for an http hook, or when the path depends on a shell.
func hookProgram(raw json.RawMessage) string {
	var x hookEntry
	if json.Unmarshal(raw, &x) != nil {
		return ""
	}
	p := x.Command
	if len(x.Args) == 0 {
		p, _, _ = strings.Cut(p, " hook ")
		p = strings.TrimSpace(p)
		if len(p) > 1 && (p[0] == '"' || p[0] == '\'') && p[len(p)-1] == p[0] {
			p = strings.ReplaceAll(p[1:len(p)-1], `'\''`, "'")
		}
	}
	if !filepath.IsAbs(p) {
		return ""
	}
	return p
}

// HookFile is what one settings file says about the deck's hooks.
type HookFile struct {
	File    string   // the file read
	Exists  bool     // the file is there
	Invalid bool     // it is there but is not JSON of the expected shape
	Found   []string // events with a deck hook in them
	Missing []string // events of the deck's list with none

	missingProgram string // an agentctl the deck's hooks run that isn't there or can't be run
}

// HooksInFile reads file and lists the events that hold a deck hook for
// tool (claude or codex). It never prints or returns a command or a token.
func HooksInFile(file, tool string) HookFile {
	events := ClaudeEvents
	if tool == api.HarnessCodex {
		events = CodexEvents
	}
	out := HookFile{File: file}
	b, err := os.ReadFile(file)
	if err != nil {
		out.Exists = !os.IsNotExist(err)
		out.Invalid = out.Exists // there, but it can't be read
		out.Missing = append(out.Missing, events...)
		return out
	}
	out.Exists = true
	var doc struct {
		Hooks map[string][]json.RawMessage `json:"hooks"`
	}
	if json.Unmarshal(stripBOM(b), &doc) != nil {
		out.Invalid = true
		out.Missing = append(out.Missing, events...)
		return out
	}
	for _, ev := range events {
		var ours []json.RawMessage
		for _, g := range doc.Hooks[ev] {
			for _, x := range groupHooks(g) {
				if isDeckHook(x, tool) {
					ours = append(ours, x)
				}
			}
		}
		for _, x := range ours {
			if p := hookProgram(x); p != "" && !canRun(p) {
				out.missingProgram = p
			}
		}
		if len(ours) > 0 {
			out.Found = append(out.Found, ev)
		} else {
			out.Missing = append(out.Missing, ev)
		}
	}
	return out
}

// WindowOwner classifies a program that owns a session's window ("" for
// any other): claude-desktop, codex-desktop or terminal (editors count).
func WindowOwner(name string) string { return windowOwner(programName(name)) }

// ProcessGroup is one process and its ancestors up to the top of the tree.
type ProcessGroup struct {
	Chain []api.Process // the process first, then its parents (executable names only)
}

// ProcessChains lists, for every process whose program is one of names
// (without ".exe", any case), its chain up to the top. Only names and PIDs.
func ProcessChains(names ...string) ([]ProcessGroup, error) {
	list, err := processTable()
	if err != nil {
		return nil, err
	}
	byPID := make(map[int]procInfo, len(list))
	for _, p := range list {
		byPID[p.PID] = p
	}
	want := map[string]bool{}
	for _, n := range names {
		want[strings.ToLower(n)] = true
	}
	var out []ProcessGroup
	for _, p := range list {
		if !want[strings.TrimSuffix(strings.ToLower(programName(p.Name)), ".exe")] {
			continue
		}
		var g ProcessGroup
		cur := p
		for i := 0; i < maxChain; i++ {
			g.Chain = append(g.Chain, api.Process{PID: cur.PID, Name: programName(cur.Name)})
			parent, ok := byPID[cur.PPID]
			if !ok || cur.PPID == cur.PID || cur.PPID <= 0 {
				break
			}
			// A parent younger than its child is a reused id (Windows).
			if !parent.Start.IsZero() && !cur.Start.IsZero() && parent.Start.After(cur.Start) {
				break
			}
			cur = parent
		}
		out = append(out, g)
	}
	return out, nil
}
