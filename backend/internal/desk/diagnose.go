package desk

// Read-only helpers for `agentctl desk-diagnose`. They write nothing and
// start nothing: they read settings files and the process table.

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// HookFile is what one settings file says about the deck's hooks.
type HookFile struct {
	File    string   // the file read
	Exists  bool     // the file is there
	Invalid bool     // it is there but is not JSON of the expected shape
	Found   []string // events with a deck hook in them
	Missing []string // events of the deck's list with none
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
		ok := false
		for _, g := range doc.Hooks[ev] {
			if isDeckGroup(g, tool) {
				ok = true
				break
			}
		}
		if ok {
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
