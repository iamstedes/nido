package launch

import (
	"errors"
	"path/filepath"
	"strings"
)

// Plan is how a new terminal window is opened: a command to start (not
// waited for) and, on macOS, the script Terminal runs. Build it with For;
// Open carries it out.
type Plan struct {
	Terminal   string   `json:"terminal"` // Terminal.app | Windows Terminal | console | x-terminal-emulator
	Argv       []string `json:"argv"`
	Script     string   `json:"script,omitempty"`     // written to ScriptPath (0700) first
	ScriptPath string   `json:"scriptPath,omitempty"` // it deletes itself when it runs
	NewConsole bool     `json:"newConsole,omitempty"` // Windows: Argv gets a console of its own
}

// ErrNoTerminal: no terminal this package knows how to open.
var ErrNoTerminal = errors.New("no terminal found to open (Linux: install x-terminal-emulator)")

// For is the plan on goos to run `<agentctl> run --launch <id>` in a new
// window. lookPath finds a program (exec.LookPath; tests fake it). Only
// agentctl's path and id appear in it: never the folder or the arguments.
func For(goos, agentctl, id string, lookPath func(string) (string, error)) (Plan, error) {
	if !ValidID(id) {
		return Plan{}, errors.New("bad launch id")
	}
	switch goos {
	case "darwin":
		// Terminal opens a .command file in a new window and runs it with
		// the person's login shell (their PATH, so claude is found). No
		// AppleScript, no Accessibility permission.
		script := filepath.Join(Dir(), id+".command")
		return Plan{Terminal: "Terminal.app", ScriptPath: script,
			Script: "#!/bin/sh\nrm -f -- " + shQuote(script) + "\nexec " + shQuote(agentctl) + " run --launch " + id + "\n",
			Argv:   []string{"/usr/bin/open", "-a", "Terminal", script}}, nil
	case "windows":
		if wt, err := lookPath("wt.exe"); err == nil {
			// wt splits its command line into subcommands at ";": a ";" in
			// agentctl's path is escaped as "\;".
			return Plan{Terminal: "Windows Terminal",
				Argv: []string{wt, "-w", "new", "new-tab", wtEscape(agentctl), "run", "--launch", id}}, nil
		}
		// No shell either: agentctl itself, in a console of its own.
		return Plan{Terminal: "console", NewConsole: true, Argv: []string{agentctl, "run", "--launch", id}}, nil
	default:
		if x, err := lookPath("x-terminal-emulator"); err == nil {
			return Plan{Terminal: "x-terminal-emulator", Argv: []string{x, "-e", agentctl, "run", "--launch", id}}, nil
		}
		return Plan{}, ErrNoTerminal
	}
}

// shQuote quotes s for a POSIX shell: one single-quoted word.
func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func wtEscape(s string) string { return strings.ReplaceAll(s, ";", `\;`) }
