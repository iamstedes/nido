// Package desk is the Nidō side of the daemon: it folds the
// global hooks of Claude Code (HTTP) and Codex (command) into a tree of
// sessions and nodes (a parent and its subagents), holds permission requests
// open for the deck to answer, keeps a journal of things worth telling the
// person, and serves /desk/v1 as docs/desk-protocol.md describes it.
//
// The contract (the JSON) lives in internal/desk/api; this package only
// implements it.
package desk

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// Event is one hook call, from either tool. The field names are those of the
// tools' hook payloads (https://code.claude.com/docs/en/hooks; Codex uses the
// same ones). A field the payload lacks stays zero.
type Event struct {
	Harness string `json:"-"` // api.HarnessClaude | api.HarnessCodex

	// every event
	Name           string `json:"hook_event_name"`
	SessionID      string `json:"session_id"`
	Cwd            string `json:"cwd"`
	TranscriptPath string `json:"transcript_path"`
	PermissionMode string `json:"permission_mode"`
	Model          string `json:"model"`
	TurnID         string `json:"turn_id"` // Codex

	// set when a subagent fired it (Claude: 17 hex characters, F3)
	AgentID             string `json:"agent_id"`
	AgentType           string `json:"agent_type"` // "Explore", "general-purpose", a custom name
	AgentTranscriptPath string `json:"agent_transcript_path"`

	// a tool call: PreToolUse, PermissionRequest, PostToolUse, PostToolUseFailure
	ToolUseID    string          `json:"tool_use_id"`
	ToolName     string          `json:"tool_name"`
	ToolInput    json.RawMessage `json:"tool_input"`
	ToolResponse json.RawMessage `json:"tool_response"`
	Interrupted  bool            `json:"is_interrupt"` // the person stopped the tool
	ErrorRaw     json.RawMessage `json:"error"`        // also StopFailure: a string or an object

	// a turn: UserPromptSubmit, Stop, SubagentStop
	Prompt       string `json:"prompt"`
	SessionTitle string `json:"session_title"`
	LastMessage  string `json:"last_assistant_message"`
	// BackgroundTasks is nil when the payload has no background_tasks (an
	// older tool, Codex) and empty when it says there are none (F7).
	BackgroundTasks []BackgroundTask `json:"background_tasks"`

	// Notification
	NotificationType string `json:"notification_type"`
	Message          string `json:"message"`

	Source  string `json:"source"`  // SessionStart: startup | resume | clear | compact
	Trigger string `json:"trigger"` // PreCompact: manual | auto
	Reason  string `json:"reason"`  // SessionEnd

	// Raw is the payload as received: an older service reads it again (Upstream).
	Raw []byte `json:"-"`
	// HookChain is the processes above a command hook, as agentctl hook
	// saw them (HookChainHeader, unix socket only); nil for http hooks.
	HookChain []procInfo `json:"-"`
	// HookRun is the run id of the `agentctl run` the tool runs in (sent by
	// agentctl hook over the unix socket; runs.go); "" otherwise.
	HookRun string `json:"-"`

	// openCalls: calls waiting in a dialog that the transcript shows without a
	// result (readDialogs).
	openCalls map[string]bool

	// change is what a PermissionRequest would do to a file (serveHook).
	change *api.Change
}

// BackgroundTask is one entry of Stop's and SubagentStop's background_tasks.
type BackgroundTask struct {
	ID          string `json:"id"`
	Type        string `json:"type"`   // "subagent"
	Status      string `json:"status"` // "running" while it works
	AgentType   string `json:"agent_type"`
	Description string `json:"description"`
}

// Running reports whether the task still works.
func (t BackgroundTask) Running() bool {
	switch t.Status {
	case "completed", "done", "failed", "killed", "stopped", "cancelled":
		return false
	}
	return true
}

// MaxPayload is the largest hook payload read.
const MaxPayload = 1 << 20

var errNoSession = errors.New("hook payload without session_id or hook_event_name")

// ParseClaude reads a Claude Code hook payload.
func ParseClaude(body []byte) (Event, error) { return parse(api.HarnessClaude, body) }

// ParseCodex reads a Codex hook payload.
func ParseCodex(body []byte) (Event, error) { return parse(api.HarnessCodex, body) }

func parse(harness string, body []byte) (Event, error) {
	var ev Event
	if err := json.Unmarshal(body, &ev); err != nil {
		return Event{}, err
	}
	if ev.SessionID == "" || ev.Name == "" {
		return Event{}, errNoSession
	}
	if harness == api.HarnessCodex && ev.ToolUseID == "" {
		var alt struct {
			CallID string `json:"call_id"`
		}
		_ = json.Unmarshal(body, &alt)
		ev.ToolUseID = alt.CallID
	}
	ev.Harness, ev.Raw = harness, body
	return ev, nil
}

// SessionKey is the tree's key for the event's session.
func (ev Event) SessionKey() string { return ev.Harness + ":" + ev.SessionID }

// FromSubagent reports whether a subagent fired the event (not the main thread).
func (ev Event) FromSubagent() bool { return ev.AgentID != "" }

// TaskNotification reports whether a UserPromptSubmit is the note Claude Code
// injects when a background subagent finishes (F8), not a prompt you typed.
func (ev Event) TaskNotification() bool {
	return strings.HasPrefix(strings.TrimSpace(ev.Prompt), "<task-notification>")
}

// NotificationTaskID is the <task-id> of a task notification ("" if none).
func (ev Event) NotificationTaskID() string {
	_, rest, ok := strings.Cut(ev.Prompt, "<task-id>")
	if !ok {
		return ""
	}
	id, _, _ := strings.Cut(rest, "</task-id>")
	return strings.TrimSpace(id)
}

// ErrorText is StopFailure's error as one string.
func (ev Event) ErrorText() string {
	raw := bytes.TrimSpace(ev.ErrorRaw)
	if len(raw) == 0 {
		return ev.Message
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var o struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	}
	if json.Unmarshal(raw, &o) == nil && (o.Message != "" || o.Type != "") {
		if o.Message == "" {
			return o.Type
		}
		return o.Message
	}
	return string(raw)
}

// failure says why a StopFailure's turn failed: the sentence Claude Code
// showed, or the error's own text, often only a code ("model_not_found").
func (ev Event) failure() string {
	if t := strings.TrimSpace(ev.LastMessage); t != "" {
		return t
	}
	return ev.ErrorText()
}

// closedByHand reports whether a SessionEnd comes from somebody at the
// session's own prompt (/exit, /clear, /logout, Ctrl+C), not from a script
// that ended or a window that closed ("other").
func (ev Event) closedByHand() bool {
	switch ev.Reason {
	case "prompt_input_exit", "clear", "logout":
		return true
	}
	return false
}

// spawnedAgentID is the subagent id a PostToolUse of the Agent (Task) tool
// reports: an async launch answers at once with it (fixture, F8).
func (ev Event) spawnedAgentID() string {
	var r struct {
		AgentID string `json:"agentId"`
	}
	_ = json.Unmarshal(ev.ToolResponse, &r)
	return r.AgentID
}

// isSpawnTool: the tool a parent (or a subagent) launches subagents with.
func isSpawnTool(name string) bool { return name == "Agent" || name == "Task" }

// inputField is one string field of the tool input.
func inputField(raw json.RawMessage, key string) string {
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	s, _ := m[key].(string)
	return s
}
