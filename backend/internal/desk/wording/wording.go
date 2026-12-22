// Package wording puts a tool call into the few words the deck shows: what a
// permission asks, what a question asks, what an agent is doing.
//
// The tools and their inputs are those of Claude Code's documentation
// (https://code.claude.com/docs/en/hooks, PreToolUse input). An unknown tool
// is named as it is.
package wording

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strings"
)

// Ask is a tool call waiting for the person.
type Ask struct {
	Title   string // one line, a question
	Detail  string // the command, the file, the address, in full
	Context string // the tool and the folder
}

// input holds the fields the deck reads of any tool's input.
type input struct {
	Command      string `json:"command"`
	FilePath     string `json:"file_path"`
	NotebookPath string `json:"notebook_path"`
	Path         string `json:"path"`
	Pattern      string `json:"pattern"`
	URL          string `json:"url"`
	Query        string `json:"query"`
	Description  string `json:"description"`
	Skill        string `json:"skill"`
	Plan         string `json:"plan"`
}

// read takes the fields one by one: a field of another type (Codex's command
// can be a list) must not lose the others.
func read(raw json.RawMessage) input {
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	text := func(key string) string {
		var s string
		_ = json.Unmarshal(fields[key], &s)
		return s
	}
	return input{Command: text("command"), FilePath: text("file_path"), NotebookPath: text("notebook_path"),
		Path: text("path"), Pattern: text("pattern"), URL: text("url"), Query: text("query"),
		Description: text("description"), Skill: text("skill"), Plan: text("plan")}
}

// Permission says what a permission request for the tool asks. Detail is
// empty when the input has nothing this package knows how to show.
func Permission(tool string, raw json.RawMessage, cwd string) Ask {
	in := read(raw)
	a := Ask{Title: "allow " + tool + "?", Detail: subject(tool, in, cwd), Context: strings.ToLower(tool)}
	switch tool {
	case "Bash", "PowerShell":
		a.Title = "run this command?"
	case "Write":
		a.Title = "write this file?"
	case "Edit", "NotebookEdit":
		a.Title = "edit this file?"
	case "Read":
		a.Title = "read this file?"
	case "WebFetch":
		a.Title = "open this page?"
	case "WebSearch":
		a.Title = "search the web?"
	case "Agent", "Task":
		a.Title = "start this agent?"
	case "ExitPlanMode":
		a.Title, a.Detail, a.Context = "go ahead with this plan?", strings.TrimSpace(in.Plan), "plan"
	default:
		if server, name, ok := mcpTool(tool); ok {
			a.Title, a.Context = "use "+name+"?", "mcp · "+server
		}
	}
	if folder := Folder(cwd); folder != "" {
		a.Context += " · " + folder
	}
	return a
}

// Doing is one line on what the call touches; "" when the input doesn't say.
func Doing(tool string, raw json.RawMessage, cwd string) string {
	return Clip(strings.Join(strings.Fields(subject(tool, read(raw), cwd)), " "), 160)
}

// subject is what a call is about: its command, its file, its address…
func subject(tool string, in input, cwd string) string {
	switch tool {
	case "Bash", "PowerShell":
		return strings.TrimSpace(in.Command)
	case "Write", "Edit", "Read":
		return within(in.FilePath, cwd)
	case "NotebookEdit":
		return within(in.NotebookPath, cwd)
	case "Glob", "Grep":
		return in.Pattern
	case "WebFetch":
		return in.URL
	case "WebSearch":
		return in.Query
	case "Agent", "Task":
		return in.Description
	case "Skill":
		return in.Skill
	}
	return ""
}

// mcpTool splits mcp__<server>__<tool>.
func mcpTool(tool string) (server, name string, ok bool) {
	rest, ok := strings.CutPrefix(tool, "mcp__")
	if !ok {
		return "", "", false
	}
	server, name, ok = strings.Cut(rest, "__")
	return server, name, ok && server != "" && name != ""
}

// Question is what an AskUserQuestion call asks first.
type Question struct {
	Title   string   // the question, on one line
	Context string   // "question · 1 of 2"
	Options []string // "label — description", one line each, in the tool's order
}

// FirstQuestion reads an AskUserQuestion input; false when it asks nothing.
// Options are given for a lone question: in a form they belong to one page of
// several, which the deck can't answer.
func FirstQuestion(raw json.RawMessage) (Question, bool) {
	var in struct {
		Questions []struct {
			Question string `json:"question"`
			Options  []struct {
				Label       string `json:"label"`
				Description string `json:"description"`
			} `json:"options"`
		} `json:"questions"`
	}
	if json.Unmarshal(raw, &in) != nil || len(in.Questions) == 0 {
		return Question{}, false
	}
	first := in.Questions[0]
	q := Question{Title: LowerStart(OneLine(first.Question)), Context: fmt.Sprintf("question · 1 of %d", len(in.Questions))}
	if q.Title == "" {
		return Question{}, false
	}
	if len(in.Questions) > 1 {
		return q, true
	}
	for _, o := range first.Options {
		line := OneLine(o.Label)
		if what := OneLine(o.Description); what != "" {
			if line != "" {
				line += " — "
			}
			line += what
		}
		if line == "" {
			line = "(no text)" // it keeps its number in the list
		}
		q.Options = append(q.Options, line)
	}
	return q, true
}

// OneLine puts s on one line, with single spaces.
func OneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// LowerStart makes a title start in lower case, as the deck's own do, but
// leaves a first word that is a name in capitals (API, URL).
func LowerStart(s string) string {
	r := []rune(s)
	if len(r) < 2 || strings.ToLower(string(r[1])) != string(r[1]) {
		return s
	}
	return strings.ToLower(string(r[0])) + string(r[1:])
}

// Clip is s in at most n characters; a cut one ends with "…".
func Clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// ---- paths ------------------------------------------------------------------

// Folder is a folder as people write it: the home folder is "~".
func Folder(path string) string {
	user, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	return folder(path, user, runtime.GOOS == "windows")
}

func folder(path, user string, ignoreCase bool) string {
	rest, ok := below(path, user, ignoreCase)
	switch {
	case !ok:
		return path
	case rest == "":
		return "~"
	}
	return "~" + path[len(path)-len(rest)-1:]
}

// within is a file as seen from cwd, or with "~" when it is elsewhere.
func within(file, cwd string) string {
	if rest, ok := below(file, cwd, runtime.GOOS == "windows"); ok && rest != "" {
		return rest
	}
	return Folder(file)
}

// below is the part of path under dir ("" for dir itself). Both separators
// count: a Windows session can be read about on any system.
func below(path, dir string, ignoreCase bool) (string, bool) {
	dir = strings.TrimRight(dir, `/\`)
	if dir == "" || len(path) < len(dir) {
		return "", false
	}
	head, tail := path[:len(dir)], path[len(dir):]
	if head != dir && !(ignoreCase && strings.EqualFold(head, dir)) {
		return "", false
	}
	if tail != "" && tail[0] != '/' && tail[0] != '\\' {
		return "", false // /home/user2 is not below /home/user
	}
	return strings.TrimLeft(tail, `/\`), true
}
