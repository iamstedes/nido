package desk

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// «Gira a vuoto»: a hint that a node may be stuck, because the same tool
// call keeps failing. It is not an error and asks nothing of the person: the
// node's state, its attention and the journal don't change
// (docs/desk-protocol.md, "Gira a vuoto").

// RepeatThreshold is how many failures in a row of the same call make the hint.
const RepeatThreshold = 3

// failRun is a node's current run of identical failures. Of the call it
// keeps the tool's name and a hash, in memory only: never the input.
type failRun struct {
	tool  string
	hash  [sha256.Size]byte
	count int
}

// neutralTools only read or keep the agent's own notes: one that succeeds
// between two failures changes nothing the failing call depends on. Any other
// tool may have (an edit, a shell command, a subagent, an answer from the
// person, an MCP tool), so its success ends the run: better to miss a loop
// than to call normal work one.
var neutralTools = map[string]bool{
	"Read": true, "Grep": true, "Glob": true, "LS": true, "NotebookRead": true,
	"WebFetch": true, "WebSearch": true, "ToolSearch": true,
	"BashOutput": true, "TaskOutput": true,
	"TodoWrite": true, "TaskCreate": true, "TaskUpdate": true, "TaskGet": true, "TaskList": true,
}

// callHash identifies a tool call by its tool and input, whatever the order
// of the input's keys. A shell command's description is left out: the model
// writes it anew each time, for the same command. ok is false without an input.
func callHash(tool string, input json.RawMessage) (h [sha256.Size]byte, ok bool) {
	dec := json.NewDecoder(bytes.NewReader(input))
	dec.UseNumber()
	var in map[string]any
	if dec.Decode(&in) != nil || in == nil {
		return h, false
	}
	if tool == "Bash" || tool == "PowerShell" {
		delete(in, "description")
	}
	b, err := json.Marshal([]any{tool, in}) // map keys come out sorted
	if err != nil {
		return h, false
	}
	return sha256.Sum256(b), true
}

// noteResult folds a finished tool call (PostToolUse, PostToolUseFailure)
// into the node's run of failures.
func (n *node) noteResult(ev Event) {
	if appTool(ev.ToolName) || ev.Interrupted {
		return // the app's bookkeeping; a call the person stopped didn't fail by itself
	}
	h, ok := callHash(ev.ToolName, ev.ToolInput)
	same := ok && n.fails.count > 0 && h == n.fails.hash
	switch {
	case ev.Name == "PostToolUseFailure" && same:
		n.fails.count++
	case ev.Name == "PostToolUseFailure" && ok:
		n.fails = failRun{tool: ev.ToolName, hash: h, count: 1}
	case ev.Name == "PostToolUseFailure":
		n.fails = failRun{} // another call failed, and nothing says which
	case same || !neutralTools[ev.ToolName]:
		n.fails = failRun{}
	}
}

// repeat is the hint for the tree, nil below the threshold.
func (n *node) repeat() *api.Repeat {
	if n.fails.count < RepeatThreshold {
		return nil
	}
	return &api.Repeat{Tool: n.fails.tool, Failures: n.fails.count}
}
