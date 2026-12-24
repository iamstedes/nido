// Package api is the contract between the Nidō daemon
// (agentctl, /desk/v1) and the desktop app: the JSON it serves and accepts.
// docs/desk-protocol.md describes it; desktop/contract/desk-api.ts is the
// same in TypeScript. A change here changes all three, in the integration
// branch only.
//
// /v1, the older service's API, is not part of it.
package api

import (
	"errors"
	"time"
)

// Version of the /desk/v1 contract. Bump the minor for additions, the major
// for anything a client could trip on.
const Version = "1.16"

// State of a node, as the app shows it.
type State string

const (
	Working        State = "working"         // starting or working on a turn (a parent with subagents at work too)
	NeedsAttention State = "needs_attention" // a permission, a question, free input, or an error
	Completed      State = "completed"       // finished and not looked at yet (parent: turn over and no subagent left; subagent: stopped)
	Idle           State = "idle"            // waiting for a new prompt, already seen
)

// Harness is the tool a session runs in.
const (
	HarnessClaude = "claude"
	HarnessCodex  = "codex"
)

// Surface is where the session runs; "unknown" until phase 0 says how to tell.
//
// SurfaceCloud (1.9): a Claude Code cloud session connected to a folder of
// this computer. Its hooks come from the process that runs its commands here
// (`claude --attach-serve`), so they tell only of that work: no end of turn,
// no question, no subagent.
//
// SurfaceEditor (1.12): the Claude Code plugin of VS Code or of an editor
// built on it. It starts Claude itself: no terminal to type into.
const (
	SurfaceDesktop = "desktop"
	SurfaceCLI     = "cli"
	SurfaceUnknown = "unknown"
	SurfaceCloud   = "cloud"
	SurfaceEditor  = "editor"
)

// Roles pick the avatar. The daemon maps agent_type to a role (configurable).
const (
	RoleMain     = "main" // the parent (orchestrator)
	RoleExplore  = "explore"
	RoleCoder    = "coder"
	RoleReviewer = "reviewer"
	RolePlanner  = "planner"
	RoleGeneric  = "generic"
)

// Tree is GET /desk/v1/tree and the data of the SSE "tree" event: the whole
// state, sent again after every change (debounced).
type Tree struct {
	Server      Server              `json:"server"`
	Sessions    []SessionTree       `json:"sessions"`    // most recently active first
	Permissions []PermissionRequest `json:"permissions"` // the open ones (state "open"), oldest first
	JournalSeq  int64               `json:"journalSeq"`  // seq of the latest journal event (0: none yet)
	// PendingRuns are the sessions `agentctl run` has started and no hook has
	// reported yet: the tool may be waiting for an answer in its terminal (a
	// first start in a new folder asks about theme and trust before any hook
	// can run). Oldest first; always an array. 1.3
	PendingRuns []PendingRun `json:"pendingRuns"`
}

// PendingRun is one `agentctl run` whose session has not reported (Tree.PendingRuns).
// It leaves the list when the session's first hook arrives or the run ends.
// The app decides when the silence is long enough to say so (docs/desk-protocol.md).
type PendingRun struct {
	ID      string    `json:"id"`      // the run id (16 hex digits)
	Program string    `json:"program"` // what it runs, by file name: "claude", "codex"
	Cwd     string    `json:"cwd"`     // the folder it started in
	Folder  string    `json:"folder"`  // its last element, for display
	Since   time.Time `json:"since"`   // when the run announced itself (the daemon's clock, like Server.Time)
}

// RunAnnounce is POST /desk/v1/runs, sent by `agentctl run` when it starts,
// on the unix socket only. 1.3
type RunAnnounce struct {
	Run     string `json:"run"`     // the run id
	Program string `json:"program"` // what it runs (any path is cut to the file name)
	Cwd     string `json:"cwd"`     // the folder it started in
}

type Server struct {
	Version     string    `json:"version"`     // agentctl's version
	APIVersion  string    `json:"apiVersion"`  // Version
	Time        time.Time `json:"time"`        // the daemon's clock, for live timers
	HooksClaude string    `json:"hooksClaude"` // installed | missing | partial | outdated (an older kind, or another agentctl path)
	HooksCodex  string    `json:"hooksCodex"`  // installed | missing | partial | outdated | untrusted (Codex hasn't approved them)
	// Agents says which tools the daemon finds on this computer, before any
	// session exists: Claude Code and Codex, in that order. 1.4
	Agents []AgentInfo `json:"agents"`
	// Agentctl is the daemon's own binary, absolute: what the app puts in the
	// commands it shows the person (agentctl is often not on the PATH). 1.7
	Agentctl string `json:"agentctl,omitempty"`
	// ClaudeTested says which Claude Code versions have been tried with this
	// build, for the app to show: "2.1.346–2.1.353" (first and last, with
	// "2.1.346, 2.1.352, 2.1.353" when the list is short enough to name). 1.11
	ClaudeTested string `json:"claudeTested,omitempty"`
}

// AgentInfo is one tool the deck can start or follow (Server.Agents).
type AgentInfo struct {
	Harness string `json:"harness"` // claude | codex
	// Found: its command is on the daemon's PATH or in a usual install folder.
	// false means "not found there", not "not installed": a tool in an unusual
	// place is missed, and a daemon started by an app may see a shorter PATH than a terminal.
	Found bool `json:"found"`
	// Version is what `claude --version` says ("" when not asked or not
	// known; never set for Codex). VersionTested: "yes" | "no" | "" (unknown). 1.11
	Version       string `json:"version,omitempty"`
	VersionTested string `json:"versionTested,omitempty"`
}

// SessionTree is one session with all its nodes: the parent first, then
// its subagents in launch order (a nested subagent right after its parent).
type SessionTree struct {
	Session
	Nodes []Node `json:"nodes"`
}

type Session struct {
	Key        string    `json:"key"`              // "claude:<session_id>" | "codex:<session_id>"
	Harness    string    `json:"harness"`          // claude | codex
	Surface    string    `json:"surface"`          // desktop | cli | unknown | cloud (1.9) | editor (1.12)
	Cwd        string    `json:"cwd"`              // working folder
	Folder     string    `json:"folder"`           // its last element, for display
	Title      string    `json:"title"`            // the session's title (Claude's ai title, Codex's thread name), may be ""
	DeckID     string    `json:"deckId,omitempty"` // the /v1 Agent id of the same session, when the older service knows it
	RootID     string    `json:"rootId"`           // id of the parent node
	PID        int       `json:"pid,omitempty"`    // the tool's process, 0 when unknown
	StartedAt  time.Time `json:"startedAt"`        // first event seen
	LastActive time.Time `json:"lastActive"`       // latest event or transcript line
	CostUSD    float64   `json:"costUsd"`          // the parent plus every subagent
	Tokens     Tokens    `json:"tokens"`           // the same, as tokens
	Ended      bool      `json:"ended,omitempty"`  // SessionEnd seen, or its process gone (kept for a while, then dropped)

	// Tracking says where the session's state comes from: "hooks" (its
	// events arrive) or "seen" (found among Claude Code's open sessions, no
	// hook from it yet: only working or idle, no approvals or subagents). 1.1
	Tracking string `json:"tracking"`
	// Capabilities are what the deck can really do with this session now. 1.1
	Capabilities Capabilities `json:"capabilities"`

	// AgentVersion is the Claude Code version that wrote the session's
	// transcript (the app desktop and the VS Code plugin bring their own, so
	// it is not the one on the PATH); "" when the transcript says none.
	// VersionTested: "yes" | "no" | "" (unknown). Claude only. 1.11
	AgentVersion  string `json:"agentVersion,omitempty"`
	VersionTested string `json:"versionTested,omitempty"`
}

// Tracking values.
const (
	TrackingHooks = "hooks"
	TrackingSeen  = "seen"
)

// Capabilities are separate on purpose (docs/VOICE-PILOT.md): copying or
// focusing a window is not sending.
type Capabilities struct {
	Status bool `json:"status"` // its state is live (hooks arrive)
	Answer bool `json:"answer"` // GET /desk/v1/nodes/{id}/answer can return a final answer
	Focus  bool `json:"focus"`  // focus-target knows its process, so the app can try to bring it to the front
	Copy   bool `json:"copy"`   // the app may copy a draft for it (always true: it's the app's clipboard)
	Send   bool `json:"send"`   // POST …/text delivers to exactly this session ("sent"); false: it answers "fallback"
	Choose bool `json:"choose"` // a question with options waits and POST …/choice can press one in exactly this session (1.6)
	// ChooseText: …and can also type the person's own answer into that dialog's free-text field (1.10).
	ChooseText bool `json:"chooseText,omitempty"`
	// SendBlock says why Send is false (the Block* values); "" when it is true. 1.7
	SendBlock string `json:"sendBlock,omitempty"`
	// SendVia is how a text reaches the session when Send is true: "" its
	// `agentctl run` terminal, "inbox" its own inbox (Via*). 1.8
	SendVia string `json:"sendVia,omitempty"`
}

// What the app does with a text that was not "sent" (TextResult.Fallback).
//
// FallbackCheck (1.8): the text was written into the session's inbox but the
// session did not confirm it. It may still arrive: the app copies nothing and
// asks the person to look at the session before sending again.
const (
	FallbackClipboard = "clipboard"
	FallbackCheck     = "check"
)

// How a text reaches a session (Capabilities.SendVia). 1.8
//
// ViaInbox: the message arrives marked as coming from another session, not
// from the person; a slash command in it does not run and Choose is false.
const ViaInbox = "inbox"

// Why a session can't be sent to (Capabilities.SendBlock). 1.7
const (
	BlockNotRun     = "not_run"    // no `agentctl run` terminal holds it: opened without the deck
	BlockTwoRuns    = "two_runs"   // two terminals hold it: which one is uncertain
	BlockConnecting = "connecting" // a terminal is still connecting
	BlockRestarted  = "restarted"  // the daemon restarted: until the session's next prompt or end of turn
	BlockWaiting    = "waiting"    // a tool approval or a question waits in it: answer that first
	BlockBypass     = "bypass"     // skips permission prompts: the tool would hold an inbox message. 1.8
	BlockEnded      = "ended"      // the session has ended
	BlockCloud      = "cloud"      // a cloud session: the deck has no way to write to it. 1.9
)

// Node is the parent (orchestrator) or one subagent.
type Node struct {
	ID          string     `json:"id"`                    // parent: the session key; subagent: "<session key>/<agent_id>"
	ParentID    string     `json:"parentId"`              // "" for the parent
	SessionKey  string     `json:"sessionKey"`            //
	Depth       int        `json:"depth"`                 // 0 parent, 1 its subagents, 2 theirs…
	AgentType   string     `json:"agentType"`             // "main" for the parent; else as the tool says ("Explore", "general-purpose", a custom name)
	Role        string     `json:"role"`                  // main | explore | coder | reviewer | planner | generic
	Title       string     `json:"title"`                 // the task it was given (subagent), the last prompt (parent); redacted, ≤ 200 chars
	State       State      `json:"state"`                 //
	StateSince  time.Time  `json:"stateSince"`            //
	Activity    *Activity  `json:"activity"`              // what it does now; null unless working
	Attention   *Attention `json:"attention"`             // why it needs you; null unless needs_attention, or (1.16) the unread error a closed session ended with (kind "error", on its parent)
	Model       string     `json:"model,omitempty"`       // model id, when known
	Tokens      Tokens     `json:"tokens"`                // its own usage (a parent's excludes its subagents)
	CostUSD     float64    `json:"costUsd"`               // its own estimated cost
	CostExact   bool       `json:"costExact"`             // false: a model without a known price (cost is 0 or partial)
	StartedAt   time.Time  `json:"startedAt"`             //
	EndedAt     *time.Time `json:"endedAt"`               // null while it runs: the app shows a live timer from StartedAt
	ActiveMs    int64      `json:"activeMs"`              // time spent working (not waiting for you), up to the last state change
	LastMessage string     `json:"lastMessage,omitempty"` // its final reply (subagent) or last answer (parent), redacted, ≤ 1000 chars
	// Repeat: the node may be going in circles, the same call keeps failing. A
	// hint, not a state: nothing else changes. Absent when there is none. 1.13
	Repeat *Repeat `json:"repeat,omitempty"`
}

// Repeat says which tool a node keeps calling with the same input, and how
// many times in a row it failed (at least the daemon's threshold). Never the
// input itself. 1.13
type Repeat struct {
	Tool     string `json:"tool"`     // tool_name: "Bash", "Edit"…
	Failures int    `json:"failures"` // failures in a row, 3 or more
}

type Activity struct {
	Tool   string `json:"tool"`   // "Bash", "Edit", "Task" (subagents at work), "Compact"…
	Detail string `json:"detail"` // one line: the command, the file…
}

// Attention says why a node needs you.
type Attention struct {
	Kind      string `json:"kind"`                // permission | question | input | error
	Title     string `json:"title"`               // one line, e.g. "run this command?"
	Detail    string `json:"detail"`              // the command, the file, the question; may be multi-line
	Context   string `json:"context"`             // e.g. "bash · ~/dev/app"
	RequestID string `json:"requestId,omitempty"` // an open PermissionRequest the deck can answer
}

type Tokens struct {
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	CacheRead  int64 `json:"cacheRead"`
	CacheWrite int64 `json:"cacheWrite"`
}

// PermissionRequest is a permission hook the daemon holds open, waiting for
// a decision from the deck until ExpiresAt; then the tool's own dialog takes over.
type PermissionRequest struct {
	ID         string    `json:"id"`                  // "pr_<random>"
	NodeID     string    `json:"nodeId"`              // who asks (a parent or a subagent)
	SessionKey string    `json:"sessionKey"`          //
	Harness    string    `json:"harness"`             // claude | codex
	Tool       string    `json:"tool"`                // tool_name
	Title      string    `json:"title"`               // "run this command?"
	Detail     string    `json:"detail"`              // the full command or path, redacted
	Context    string    `json:"context"`             //
	CreatedAt  time.Time `json:"createdAt"`           //
	ExpiresAt  time.Time `json:"expiresAt"`           // CreatedAt + the configured wait (default 45 s)
	State      string    `json:"state"`               // open | allowed | denied | expired | answered_elsewhere
	DecidedBy  string    `json:"decidedBy,omitempty"` // "deck", "voice", "app" (answered in the tool), "timeout"
	Change     *Change   `json:"change,omitempty"`    // what the call would do to a file; absent when it touches none, or the daemon can't say. 1.14
}

// Change is what a file tool would write, as a diff to read before deciding.
// Secrets are hidden as in Detail. 1.14
type Change struct {
	Kind    string       `json:"kind"`             // edit | edit_all | create | overwrite | write | cell
	Added   int          `json:"added"`            // lines, in the whole change
	Removed int          `json:"removed"`          //
	Lines   []ChangeLine `json:"lines"`            // in order, the unchanged ones only around a change
	Hidden  int          `json:"hidden,omitempty"` // changed lines not in Lines, or cut there: the person has not seen the whole change
}

// ChangeLine is a line of a Change.
type ChangeLine struct {
	Op   string `json:"op"`   // same | add | remove | gap (unchanged lines left out here)
	Text string `json:"text"` // without the line end; "" for a gap
}

// Kinds of Change.
const (
	ChangeEdit      = "edit"      // replaces a passage
	ChangeEditAll   = "edit_all"  // replaces it everywhere in the file
	ChangeCreate    = "create"    // a file that isn't there yet
	ChangeOverwrite = "overwrite" // a whole file, compared with the one on disk
	ChangeWrite     = "write"     // a whole file, not compared: Lines is only what it will hold
	ChangeCell      = "cell"      // a notebook cell: only what it will hold
)

// Ops of ChangeLine.
const (
	LineSame   = "same"
	LineAdd    = "add"
	LineRemove = "remove"
	LineGap    = "gap"
)

// Permission request states.
const (
	PermOpen              = "open"
	PermAllowed           = "allowed"
	PermDenied            = "denied"
	PermExpired           = "expired"
	PermAnsweredElsewhere = "answered_elsewhere"
)

// Decision is the body of POST /desk/v1/permissions/{id}.
type Decision struct {
	Decision string `json:"decision"`          // allow | deny
	Message  string `json:"message,omitempty"` // deny only: told to the agent
	By       string `json:"by,omitempty"`      // "deck" (default) or "voice"
}

// JournalEvent is one thing worth telling the person, in the order it
// happened: the SSE "journal" event (its SSE id is Seq), the source of voice
// announcements and notifications. The daemon dedupes (one needs_you per
// prompt, however many hooks report it).
type JournalEvent struct {
	Seq        int64     `json:"seq"`                  // 1, 2, 3… for the daemon's life; resume with Last-Event-ID
	At         time.Time `json:"at"`                   //
	Kind       string    `json:"kind"`                 // see the Journal* constants
	NodeID     string    `json:"nodeId"`               //
	SessionKey string    `json:"sessionKey"`           //
	Harness    string    `json:"harness"`              //
	Folder     string    `json:"folder"`               // the session's folder, for "{progetto}"
	AgentType  string    `json:"agentType"`            //
	Role       string    `json:"role"`                 //
	Title      string    `json:"title"`                // the node's title, redacted
	Reason     string    `json:"reason,omitempty"`     // needs_you: permission | question | input | error
	Detail     string    `json:"detail,omitempty"`     // needs_you: what it asks (redacted); error: the message
	RequestID  string    `json:"requestId,omitempty"`  // needs_you with an open PermissionRequest
	DurationMs int64     `json:"durationMs,omitempty"` // subagent_done, task_done: how long it ran
	CostUSD    float64   `json:"costUsd,omitempty"`    // subagent_done, task_done: its cost (task_done: the whole session)
	Tool       string    `json:"tool,omitempty"`       // needs_you for a permission: the tool that asks (tool_name). 1.1
	CostExact  *bool     `json:"costExact,omitempty"`  // subagent_done, task_done: false when a model's price is unknown (the cost is a lower bound). 1.1
}

// Journal kinds.
const (
	JournalSubagentStarted  = "subagent_started"  // a subagent began
	JournalSubagentDone     = "subagent_done"     // a subagent stopped
	JournalNeedsYou         = "needs_you"         // a node needs you (permission, question, input, error)
	JournalPermissionClosed = "permission_closed" // a permission request was decided, expired or answered in the tool: drop pending announcements
	JournalAttentionCleared = "attention_cleared" // (1.2) a node no longer needs you for the announced reason, and no request id covered it: drop its pending needs_you of that reason
	JournalTaskDone         = "task_done"         // the parent finished its turn and no subagent is left (Stop with no background tasks)
	JournalSessionEnded     = "session_ended"     // SessionEnd, or its process gone
)

// Diagnosis is GET /desk/v1/diagnosis: what the daemon finds wrong with its
// tools and hooks. Read when asked, never cached; nothing is changed. 1.15
type Diagnosis struct {
	Agentctl     string       `json:"agentctl"` // the program that answers, which a repair would put in the hooks
	Claude       ClaudeCheck  `json:"claude"`
	ClaudeTested string       `json:"claudeTested"` // as Server.ClaudeTested
	Hooks        []HooksCheck `json:"hooks"`        // Claude Code, then Codex when it is found or has hooks
}

// ClaudeCheck is the Claude Code of this computer. Found false doesn't mean
// "not installed": see AgentInfo. 1.15
type ClaudeCheck struct {
	Found         bool   `json:"found"`
	Path          string `json:"path,omitempty"`
	Version       string `json:"version,omitempty"`       // "" when it didn't say
	VersionTested string `json:"versionTested,omitempty"` // as AgentInfo.VersionTested
}

// HooksUnreadable is a HooksCheck.Status that Server.HooksClaude hasn't: the
// settings file is there but can't be read as settings. It is never written.
const HooksUnreadable = "unreadable"

// HooksCheck is the state of one tool's global hooks. 1.15
type HooksCheck struct {
	Harness        string   `json:"harness"`
	File           string   `json:"file"`                     // the settings file
	Status         string   `json:"status"`                   // as Server.HooksClaude, or HooksUnreadable
	Missing        []string `json:"missing,omitempty"`        // partial: the events without a hook
	MissingProgram string   `json:"missingProgram,omitempty"` // an agentctl the hooks run that isn't there, or can't be run
	Repairable     bool     `json:"repairable"`               // something is wrong and POST /hooks/v1/install would put it right
	Reason         string   `json:"reason,omitempty"`         // why it wouldn't, in the person's language
}

// FocusTarget is POST /desk/v1/nodes/{id}/focus-target: what the app needs
// to bring the node's window to the front itself (the app has the
// foreground right after a click, the daemon doesn't).
type FocusTarget struct {
	Kind         string    `json:"kind"`                   // claude-desktop | codex-desktop | terminal | unknown
	PID          int       `json:"pid,omitempty"`          // the tool's process
	ProcessChain []Process `json:"processChain,omitempty"` // from the tool's process up to the first one with a window (terminal, IDE)
	Cwd          string    `json:"cwd"`                    //
	DeepLink     string    `json:"deepLink,omitempty"`     // e.g. codex://threads/<id>, when the tool has one
}

type Process struct {
	PID  int    `json:"pid"`
	Name string `json:"name"` // executable name, e.g. "WindowsTerminal.exe", "iTerm2"
}

// TextRequest is POST /desk/v1/nodes/{id}/text: text for the node's
// session (dictated or typed in the deck).
type TextRequest struct {
	Text   string `json:"text"`             // 1..4000 bytes
	Submit bool   `json:"submit,omitempty"` // press Enter after it (only where the deck owns the terminal)
}

// TextResult is its answer: sent, or not sent and what the app may offer
// instead. Only "sent" means the session received the text.
type TextResult struct {
	Status   string `json:"status"`             // sent | fallback
	Fallback string `json:"fallback,omitempty"` // Fallback*
	// (FallbackClipboard: the app copies the text and says so; it never pastes or types into a window)
	Reason string `json:"reason,omitempty"` // why it could not be sent directly
}

// ChoiceRequest is POST /desk/v1/nodes/{nodeId}/choice (1.6): the person's answer to a question.
// Either Option, by its number in the list the question came with, or Text, their own words for the
// dialog's free-text field (1.10); never both.
type ChoiceRequest struct {
	Question string `json:"question"`         // the question as the person saw it (Attention.Title): a different one now means not sent
	Detail   string `json:"detail"`           // the options as the person saw them (Attention.detail): other options now mean not sent
	Option   int    `json:"option,omitempty"` // 1 to 9, the line of Attention.Detail it names (the number the tool's own dialog shows)
	Text     string `json:"text,omitempty"`   // 1..4000 bytes, typed into "Type something else" and sent with Enter (1.10)
}

// Check says what is wrong with the request's answer: it holds an option from 1 to 9 or a text of
// 1 to 4000 bytes, not both.
func (c ChoiceRequest) Check() error {
	switch {
	case c.Text != "" && (c.Option != 0 || len(c.Text) > 4000):
		return errors.New("give an option or a text of 1 to 4000 bytes, not both")
	case c.Text == "" && (c.Option < 1 || c.Option > 9):
		return errors.New("option must be a number from 1 to 9")
	}
	return nil
}

// ChoiceResult is its answer: sent (the answer reached the session's terminal, once) or not sent, and why.
// Only "sent" means the session got it.
type ChoiceResult struct {
	Status string `json:"status"`           // sent | not_sent
	Reason string `json:"reason,omitempty"` // why it was not sent
}

// Answer is GET /desk/v1/nodes/{id}/answer: the node's last final answer,
// whole, for reading it out or showing it. 1.1
type Answer struct {
	NodeID   string     `json:"nodeId"`       //
	Text     string     `json:"text"`         // as written (markdown), redacted; "" when there is none
	Plain    string     `json:"plain"`        // the same for speech: no fences, rules, table lines or heading marks
	Complete bool       `json:"complete"`     // false: cut at MaxAnswer, or only a preview is known
	Source   string     `json:"source"`       // hook | transcript | preview | none
	At       *time.Time `json:"at,omitempty"` // when it was written, when known
}

// MaxAnswer caps Answer.Text, in bytes.
const MaxAnswer = 64 << 10

// Answer sources.
const (
	AnswerHook       = "hook"       // the Stop / SubagentStop hook's last message
	AnswerTranscript = "transcript" // read from the transcript
	AnswerPreview    = "preview"    // only Node.LastMessage (≤ 1000 chars)
	AnswerNone       = "none"
)

// Error is every 4xx/5xx body, as in /v1.
type Error struct {
	Error string `json:"error"`
}
