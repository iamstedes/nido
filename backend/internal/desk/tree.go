package desk

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/rates"
	"github.com/iamstedes/nido/backend/internal/desk/secrets"
	"github.com/iamstedes/nido/backend/internal/desk/wording"
)

// Upstream links the tree to an older service that runs in the same process
// and keeps sessions of its own (internal/daemon implements it). Nidō's own
// service has none. Its methods may take a while: the desk calls them outside
// its lock.
type Upstream interface {
	// ClaudeHook folds a Claude Code hook payload into /v1, adopting a
	// session it doesn't know as an external agent. It returns the /v1
	// agent id ("" when the session isn't on /v1).
	ClaudeHook(body []byte) string
	// DeckID is the /v1 agent id of a session ("" when none).
	DeckID(harness, sessionID string) string
	// SessionPID is a session's process (0 when unknown).
	SessionPID(harness, sessionID string) int
}

// Options configure a Desk.
type Options struct {
	Config   Config
	Version  string           // agentctl's version, in Tree.Server
	Now      func() time.Time // the clock (tests set it); time.Now when nil
	Upstream Upstream         // nil: there is no older service
	// HooksStatus reports whether the hooks are installed ("installed",
	// "missing", "partial", Codex also "untrusted"); nil: "missing".
	HooksStatus func() (claude, codex string)
	// Runs connects to `agentctl run` terminals for direct send (DialRun);
	// nil: no session can be sent to (runs.go).
	Runs RunDialer
	// ListRuns lists the runs already open when the daemon starts
	// (run.List), so their sessions can be sent to again; nil: none.
	ListRuns func() []string
	// Agentctl is this binary's path, in Tree.Server: the commands the app
	// shows name it. "" leaves it out.
	Agentctl string
	// Inbox reaches sessions no run holds, through their own inbox
	// (inboxsend.go); nil: they take the clipboard.
	Inbox Inboxes
	// Which says whether a tool's command can be found (Server.Agents); nil:
	// the PATH and the usual install folders (agents.go).
	Which func(name string) bool
	// ClaudeVersion asks Claude Code for its version (`claude --version`);
	// nil: run it (claudeversions.go). Asked once when the tool is found, not
	// on every request.
	ClaudeVersion func() string
}

// Desk is the tree of sessions, the permission broker and the journal.
//
// Everything that changes state runs one at a time (exec): hook events in
// arrival order from the queue Run drains, decisions, timers. Readers (Tree,
// the SSE stream) only take mu.
type Desk struct {
	remotes map[string]*Remote // the other computers, by id (remote.go)
	foreign map[int64]bool     // seqs of their events in the journal

	cfg     Config
	prices  map[string]rates.Price // cfg.Prices
	version string
	now     func() time.Time
	gone    func(pid int) bool // processGone; tests set their own
	up      Upstream
	hooks   func() (string, string)
	which   func(string) bool
	found   []api.AgentInfo // Server.Agents, kept for agentsFor
	foundAt time.Time
	// claudeVer is `claude --version`, asked once per time the tool is found
	// (verAsked); askVersion is what asks.
	claudeVer  string
	verAsked   bool
	askVersion func() string

	opMu  sync.Mutex // one state change at a time
	queue chan queued
	ran   bool

	mu       sync.Mutex // guards everything below
	sessions map[string]*session
	perms    map[string]*perm
	journal  journal
	// startedAt is when this daemon started: the journal knows nothing older.
	startedAt time.Time
	dirty     bool
	subs      map[chan message]bool
	usage     map[string]*usage // node id -> transcript reader (usage.go)

	runs     *runLinks       // sessions started with agentctl run (runs.go); own lock
	listRuns func() []string // the runs open at start, asked once by Run
	agentctl string

	inbox     Inboxes
	inboxMu   sync.Mutex // one inbox send at a time
	inboxWait time.Duration
}

type queued struct {
	ev    Event
	reply chan *Wait // PermissionRequest: the request held open (nil when none)
}

// New returns an empty desk.
func New(o Options) *Desk {
	now := o.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	prices := map[string]rates.Price{}
	for id, p := range o.Config.Prices {
		prices[id] = rates.Price{Input: p.Input, Output: p.Output, CacheRead: p.CacheRead, CacheWrite: p.CacheWrite}
	}
	d := &Desk{startedAt: now(), cfg: o.Config, prices: prices, version: o.Version, now: now, up: o.Upstream, hooks: o.HooksStatus, which: o.Which, askVersion: o.ClaudeVersion,
		queue: make(chan queued, 1024), sessions: map[string]*session{}, perms: map[string]*perm{},
		subs: map[chan message]bool{}, usage: map[string]*usage{}}
	d.runs = newRunLinks(o.Runs, d.touch)
	d.gone = processGone
	d.agentctl = o.Agentctl
	d.inbox, d.inboxWait = o.Inbox, inboxWait
	if o.Runs != nil && o.ListRuns != nil {
		d.listRuns, d.runs.recovering = o.ListRuns, true
	}
	return d
}

// session is one session and its nodes.
type session struct {
	api.Session
	nodes []*node // the parent first, then subagents in the order they started
	byID  map[string]*node

	turnOver bool // the parent's Stop came (its turn is over; subagents may work on)
	// stopKnowsTasks: the last Stop listed background_tasks, so the end of
	// the task comes with a Stop, not with the last SubagentStop (F7).
	stopKnowsTasks bool
	// bgOther: background tasks that are no subagent (a Bash command left
	// running, type shell) the last Stop listed as running (M13).
	bgOther int
	// running: a cloud session's tool calls started on this computer and not
	// finished yet, by tool_use_id. Its hooks tell no end of turn, so it is at
	// work here while one is left (calls may overlap).
	running  map[string]bool
	spawns   []spawn          // Agent tool calls not matched to a subagent yet
	launched map[string]spawn // agent id -> the Agent call that launched it (its PostToolUse said so)
	permMode string           // the main agent's permission mode, from its hooks
	seen     bool             // found open, no hook from it yet (discover.go)
	// entrypoint: the main transcript's entrypoint once read (M16);
	// entryTries counts the reads that found none yet.
	entrypoint string
	entryTries int
	endedAt    time.Time
	lastEvent  time.Time
	// readError is the error the person already saw, while the session was
	// open; closedError the one it closed with before they did (closederror.go).
	readError, closedError *api.Attention
	pidAsked               bool
	// chainTries: command hooks that tried to name the session's process.
	chainTries int

	// Usage of subagents dropped from the tree (a new task started):
	// still the session's.
	// By agent id: a subagent that resumes later re-reads its whole
	// transcript, so its archived share is dropped then (not counted twice).
	archived map[string]archivedUse
}

// archivedUse is one archived subagent's usage.
type archivedUse struct {
	tokens api.Tokens
	cost   float64
	exact  bool
}

// spawn is an Agent (Task) tool call: who launched which kind of subagent.
type spawn struct {
	toolUseID, spawner, agentType, description string
}

// compactTool is the activity shown while a conversation is compacted; the app
// draws it by this name.
const compactTool = "Compact"

// node is the parent or one subagent.
type node struct {
	api.Node
	transcript    string // the parent's main transcript, or the subagent's own
	pickOne       bool   // the open question is one pick-one question: a digit answers it (a form or a pick-any question needs more keys)
	freeText      bool   // …and its dialog has the field for an answer of one's own
	askID         string // the tool_use_id of the AskUserQuestion call that opened it
	answered      bool   // the deck already sent it an answer
	lastTool      string // the latest PreToolUse: a permission request is for it
	lastToolUseID string
	perm          string  // the open permission request it shows
	asks          []*perm // its permission dialogs that may be open in the tool, oldest first: requests the deck holds, and expired ones (parallel.go)
	calls         []toolCall
	lastEnded     string          // the call whose end was told last
	question      *api.Attention  // the question whose dialog may be open (askID)
	askWith       map[string]bool // the calls that ran next to it
	background    bool            // a background subagent: Claude reports its end with a task notification
	notified      bool            // …which came
	preCompact    api.State       // the state before a compaction that started between turns
	compacting    bool
	answer        string // the last final answer, whole (≤ api.MaxAnswer), redacted: GET …/answer
	answerCut     bool   // answer was cut at api.MaxAnswer
	answerAt      time.Time
	// unrequested: the reason of a needs_you journaled without a request
	// id (a question, a permission seen only through Notification), until
	// attention_cleared says it's over (1.2).
	unrequested string
	fails       failRun // the same call failing again and again (repeat.go)
}

// keepAnswer stores a Stop / SubagentStop hook's last message: whole for
// GET …/answer, as a preview in LastMessage.
func keepAnswer(n *node, msg string, now time.Time) {
	t := secrets.String(strings.TrimSpace(msg))
	if t == "" {
		return
	}
	n.LastMessage = wording.Clip(t, 1000)
	n.answer, n.answerCut, n.answerAt = t, false, now
	if len(t) > api.MaxAnswer {
		cut := api.MaxAnswer
		for cut > 0 && !utf8.RuneStart(t[cut]) {
			cut--
		}
		n.answer, n.answerCut = t[:cut], true
	}
}

func (s *session) root() *node { return s.nodes[0] }

// waitingOnYou reports whether a node already shows a permission request
// or a question.
func (s *session) waitingOnYou() bool {
	for _, n := range s.nodes {
		if n.perm != "" || n.State == api.NeedsAttention && n.Attention != nil &&
			(n.Attention.Kind == "permission" || n.Attention.Kind == "question") {
			return true
		}
	}
	return false
}

func (s *session) openChildren() int {
	n := 0
	for _, x := range s.nodes[1:] {
		if x.EndedAt == nil {
			n++
		}
	}
	return n
}

// unreadNotes counts background subagents that ended but whose task
// notification the parent hasn't read yet: it will run another turn for each.
func (s *session) unreadNotes() int {
	n := 0
	for _, x := range s.nodes[1:] {
		if x.background && x.EndedAt != nil && !x.notified {
			n++
		}
	}
	return n
}

// ---- state changes ------------------------------------------------------

func setState(n *node, s api.State, now time.Time) {
	if n.State == s {
		return
	}
	if n.State == api.Working {
		n.ActiveMs += now.Sub(n.StateSince).Milliseconds()
	}
	n.State, n.StateSince = s, now
	if s != api.Working {
		n.Activity = nil
	}
	if s != api.NeedsAttention {
		n.Attention = nil
	}
	if s == api.Completed || s == api.Idle {
		n.fails = failRun{} // its turn is over
	}
}

func endNode(n *node, now time.Time) {
	if n.EndedAt == nil {
		t := now
		n.EndedAt = &t
	}
}

// exec runs one state change, after every earlier one.
func (d *Desk) exec(fn func()) {
	d.opMu.Lock()
	defer d.opMu.Unlock()
	fn()
}

// Submit queues a hook event for Run, in arrival order, and returns at once.
// Before Run starts it is applied at once.
func (d *Desk) Submit(ev Event) {
	if !d.running() {
		d.Apply(ev)
		return
	}
	d.queue <- queued{ev: ev}
}

// SubmitWait queues a hook event and waits until it is applied: for a
// PermissionRequest the deck can answer it returns the request held open.
func (d *Desk) SubmitWait(ev Event) *Wait {
	if !d.running() {
		return d.Apply(ev)
	}
	reply := make(chan *Wait, 1)
	d.queue <- queued{ev: ev, reply: reply}
	return <-reply
}

func (d *Desk) running() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.ran
}

// Apply folds one hook event into the tree, now. For a PermissionRequest
// the deck can answer, it returns the request, held open (see Await).
func (d *Desk) Apply(ev Event) *Wait {
	var w *Wait
	d.exec(func() {
		d.preUsage(ev)
		d.readDialogs(&ev)
		d.mu.Lock()
		w = d.apply(ev, d.now())
		key := ev.SessionKey()
		d.dirty = true
		var surfacePID int
		if s := d.sessions[key]; s != nil && len(ev.HookChain) > 0 && s.PID == 0 && s.chainTries < hookChainTries {
			s.chainTries++
			if pid := sessionProcess(ev.HookChain); pid > 0 {
				s.PID = pid
				if s.entrypoint == "" {
					surfacePID = pid
				}
			}
		}
		d.mu.Unlock()
		d.runs.observe(ev)
		d.readSurface(key)
		if surfacePID > 0 {
			go d.surfaceFromProcess(key, surfacePID)
		}
		d.upstream(ev, key)
	})
	return w
}

// upstream hands a Claude event to /v1 and notes the /v1 agent id.
func (d *Desk) upstream(ev Event, key string) {
	if d.up == nil {
		return
	}
	var id string
	if ev.Harness == api.HarnessClaude {
		id = d.up.ClaudeHook(ev.Raw)
	} else {
		id = d.up.DeckID(ev.Harness, ev.SessionID)
	}
	d.mu.Lock()
	if s := d.sessions[key]; s != nil && id != "" && s.DeckID != id {
		s.DeckID, d.dirty = id, true
	}
	ask := false
	if s := d.sessions[key]; s != nil && !s.pidAsked {
		s.pidAsked, ask = true, true
	}
	d.mu.Unlock()
	if ask {
		go d.findProcess(key, ev.Harness, ev.SessionID)
	}
}

// sessionFor is the event's session, created by its first event of any
// kind (SessionStart doesn't reach HTTP hooks, F2).
func (d *Desk) sessionFor(ev Event, now time.Time) *session {
	key := ev.SessionKey()
	s := d.sessions[key]
	if s == nil {
		s = &session{Session: api.Session{Key: key, Harness: ev.Harness, Surface: api.SurfaceUnknown,
			RootID: key, StartedAt: now}, byID: map[string]*node{}, launched: map[string]spawn{},
			archived: map[string]archivedUse{}}
		if ev.Harness == api.HarnessClaude && cloudSession(ev.SessionID) {
			s.Surface = api.SurfaceCloud
		}
		root := &node{Node: api.Node{ID: key, SessionKey: key, AgentType: "main", Role: api.RoleMain,
			State: api.Idle, StateSince: now, CostExact: true, StartedAt: now}}
		s.nodes = []*node{root}
		s.byID[key] = root
		d.sessions[key] = s
	}
	s.seen = false // its hooks tell it from now on
	if s.Cwd == "" && ev.Cwd != "" {
		s.Cwd, s.Folder = ev.Cwd, baseName(ev.Cwd)
	}
	if ev.TranscriptPath != "" && s.root().transcript == "" {
		s.root().transcript = ev.TranscriptPath
	}
	if ev.PermissionMode != "" && !ev.FromSubagent() {
		s.permMode = ev.PermissionMode
	}
	s.LastActive, s.lastEvent = now, now
	return s
}

// nodeFor is the node that fired the event: the parent, or the subagent
// with its agent_id (made now if the tree hasn't seen it start).
func (d *Desk) nodeFor(s *session, ev Event, now time.Time) *node {
	if !ev.FromSubagent() {
		return s.root()
	}
	id := s.Key + "/" + ev.AgentID
	if n := s.byID[id]; n != nil {
		if n.AgentType == "" && ev.AgentType != "" {
			n.AgentType, n.Role = ev.AgentType, d.cfg.roleOf(ev.AgentType)
		}
		return n
	}
	return d.addSubagent(s, ev, now)
}

// addSubagent puts a new subagent under whoever launched it: the node
// whose Agent call reported its id, else the one its meta.json's toolUseId
// names, else the oldest Agent call for its type not matched yet, else the
// parent.
func (d *Desk) addSubagent(s *session, ev Event, now time.Time) *node {
	id := s.Key + "/" + ev.AgentID
	var meta subagentMeta
	if s.Harness == api.HarnessClaude {
		meta = readMeta(s.root().transcript, ev.SessionID, ev.AgentID)
	}
	sp, found := s.launched[ev.AgentID]
	delete(s.launched, ev.AgentID)
	for i := 0; !found && meta.ToolUseID != "" && i < len(s.spawns); i++ {
		if s.spawns[i].toolUseID == meta.ToolUseID {
			sp, found = s.spawns[i], true
			s.spawns = append(s.spawns[:i], s.spawns[i+1:]...)
		}
	}
	for i := 0; !found && i < len(s.spawns); i++ {
		if t := s.spawns[i].agentType; t == "" || ev.AgentType == "" || strings.EqualFold(t, ev.AgentType) {
			sp, found = s.spawns[i], true
			s.spawns = append(s.spawns[:i], s.spawns[i+1:]...)
		}
	}
	parent, title := sp.spawner, sp.description
	if meta.Description != "" {
		title = meta.Description
	}
	if s.byID[parent] == nil {
		parent = s.RootID
	}
	agentType := ev.AgentType
	if agentType == "" {
		agentType = meta.AgentType
	}
	n := &node{Node: api.Node{ID: id, ParentID: parent, SessionKey: s.Key, AgentType: agentType,
		Role: d.cfg.roleOf(agentType), Title: wording.Clip(title, 200), State: api.Working, StateSince: now,
		Model: meta.Model, CostExact: true, StartedAt: now}}
	n.background = meta.RequestShape == "background"
	n.Depth = s.byID[parent].Depth + 1
	if ev.AgentTranscriptPath != "" {
		n.transcript = ev.AgentTranscriptPath
	} else if s.Harness == api.HarnessClaude {
		n.transcript = subagentTranscript(s.root().transcript, ev.SessionID, ev.AgentID)
	}
	// A subagent of an earlier task resumed: its reader starts over on the
	// same transcript, so its archived usage would count twice.
	delete(s.archived, id)
	s.nodes = append(s.nodes, n)
	s.byID[id] = n
	return n
}

// reparent moves a subagent under the node that launched it, once known.
func (s *session) reparent(agentID, parent string) {
	n := s.byID[s.Key+"/"+agentID]
	p := s.byID[parent]
	if n == nil || p == nil || n.ParentID == parent || n.ID == parent {
		return
	}
	for x := p; x != nil && x.ParentID != ""; x = s.byID[x.ParentID] {
		if x.ParentID == n.ID {
			return // would make a loop
		}
	}
	n.ParentID = parent
	s.fixDepths()
}

func (s *session) fixDepths() {
	for range s.nodes { // enough passes for any depth
		changed := false
		for _, n := range s.nodes[1:] {
			if p := s.byID[n.ParentID]; p != nil && n.Depth != p.Depth+1 {
				n.Depth, changed = p.Depth+1, true
			}
		}
		if !changed {
			return
		}
	}
}

// apply is Apply under the lock.
func (d *Desk) apply(ev Event, now time.Time) *Wait {
	w := d.applyEvent(ev, now)
	if s := d.sessions[ev.SessionKey()]; s != nil {
		d.clearAttention(s, now)
	}
	return w
}

func (d *Desk) applyEvent(ev Event, now time.Time) *Wait {
	s := d.sessionFor(ev, now)
	root := s.root()
	if ev.Model != "" && !ev.FromSubagent() {
		root.Model = ev.Model
	}
	if ev.SessionTitle != "" {
		s.Title = wording.Clip(ev.SessionTitle, 200)
	}
	if ev.Name == "SubagentStart" && ev.FromSubagent() && s.byID[s.Key+"/"+ev.AgentID] == nil {
		n := d.addSubagent(s, ev, now)
		d.emit(s, n, api.JournalEvent{Kind: api.JournalSubagentStarted}, now)
		return nil
	}
	if d.orphanStop(s, ev) {
		return nil // not a subagent (M11)
	}
	if s.Ended {
		switch ev.Name {
		case "SessionStart":
		case "UserPromptSubmit", "PreToolUse", "PermissionRequest":
			// Only a live session does these: it ended for another process (two
			// windows on one conversation), its end overtook its resume, or the
			// process on record looked gone and was not its own.
			s.Ended, s.turnOver, s.root().EndedAt = false, false, nil
			s.closedError = nil
			// Either way that process is not this one: name it again.
			s.PID, s.chainTries, s.pidAsked = 0, 0, false
			setState(s.root(), api.Working, now)
		case "StopFailure":
			d.lateFailure(s, ev, now)
			return nil
		default:
			return nil // a hook that was on its way when the session ended
		}
	}
	n := d.nodeFor(s, ev, now)
	switch ev.Name {
	case "SessionStart":
		if ev.Source == "compact" {
			d.endCompact(n, now)
			break
		}
		if s.Ended || sessionProcess(ev.HookChain) > 0 {
			// Another process may hold it now. Without a chain, ask again.
			s.PID, s.chainTries, s.pidAsked = 0, 0, s.pidAsked && !s.Ended
		}
		// A new run of the session: subagents of an earlier run are gone.
		for _, c := range s.nodes[1:] {
			endNode(c, now)
			if c.State == api.Working || c.State == api.NeedsAttention {
				setState(c, api.Completed, now)
			}
		}
		d.closeSessionPerms(s, api.PermAnsweredElsewhere, "app", now)
		if root.State == api.Working || root.State == api.NeedsAttention {
			setState(root, api.Idle, now)
		}
		s.Ended, s.closedError = false, nil
	case "UserPromptSubmit":
		d.closeNodePerm(root, api.PermAnsweredElsewhere, "app", now)
		if ev.TaskNotification() {
			// A background subagent's result, read in a turn of its own: the
			// same task goes on.
			if c := s.byID[s.Key+"/"+ev.NotificationTaskID()]; c != nil {
				c.notified, c.background = true, true
			}
		} else {
			d.newTask(s, ev, now)
		}
		s.turnOver = false
		root.EndedAt = nil
		setState(root, api.Working, now)
	case "PreToolUse":
		if n == root {
			s.turnOver = false // a call starts: the turn goes on, though a Stop came (another Stop hook sent Claude back)
		}
		waiting := false
		if ev.ToolName != "AskUserQuestion" {
			// A new tool call: the last request was answered, unless they run side by side.
			waiting = d.toolHook(n, ev, now)
		}
		n.startCall(ev)
		if appTool(ev.ToolName) {
			if !waiting {
				d.resume(s, n, now)
			}
			break // the app's own bookkeeping, no work to show (M17)
		}
		n.lastTool, n.lastToolUseID = ev.ToolName, ev.ToolUseID
		if isSpawnTool(ev.ToolName) {
			s.spawns = append(s.spawns, spawn{toolUseID: ev.ToolUseID, spawner: n.ID,
				agentType: inputField(ev.ToolInput, "subagent_type"), description: inputField(ev.ToolInput, "description")})
		}
		if ev.ToolName == "AskUserQuestion" {
			d.askQuestion(s, n, ev, now)
			break
		}
		if !waiting {
			d.resume(s, n, now)
			n.Activity = &api.Activity{Tool: ev.ToolName, Detail: d.toolDetail(ev, s.Cwd)}
		}
		if s.Surface == api.SurfaceCloud {
			if s.running == nil {
				s.running = map[string]bool{}
			}
			s.running[ev.ToolUseID] = true
		}
	case "PermissionRequest":
		if ev.ToolName == "AskUserQuestion" { // questions pass the permission hook too
			d.askQuestion(s, n, ev, now)
			break
		}
		if appTool(ev.ToolName) {
			break // the app answers for its own tools: not held, not announced
		}
		return d.openPerm(s, n, ev, now)
	case "PermissionDenied":
		delete(s.running, ev.ToolUseID) // it will not run
		waiting := d.toolHook(n, ev, now)
		n.endCall(ev.ToolUseID)
		if !waiting {
			d.resume(s, n, now)
		}
	case "PostToolUse", "PostToolUseFailure":
		waiting := d.toolHook(n, ev, now)
		first := n.endCall(ev.ToolUseID)
		if isSpawnTool(ev.ToolName) {
			if id := ev.spawnedAgentID(); id != "" {
				sp := spawn{toolUseID: ev.ToolUseID, spawner: n.ID, agentType: inputField(ev.ToolInput, "subagent_type"),
					description: inputField(ev.ToolInput, "description")}
				for i, x := range s.spawns {
					if x.toolUseID == ev.ToolUseID {
						sp = x
						s.spawns = append(s.spawns[:i], s.spawns[i+1:]...)
						break
					}
				}
				if c := s.byID[s.Key+"/"+id]; c != nil {
					s.reparent(id, n.ID)
					if c.Title == "" {
						c.Title = wording.Clip(sp.description, 200)
					}
					if strings.Contains(string(ev.ToolResponse), `"async_launched"`) {
						c.background = true
					}
				} else {
					s.launched[id] = sp
				}
			}
		}
		if !waiting {
			d.resume(s, n, now)
		}
		if first && (waiting || n.State == api.Working) { // not a late event after the turn ended
			n.noteResult(ev)
		}
		n.Activity = nil
		delete(s.running, ev.ToolUseID)
	case "Notification":
		d.notification(s, n, ev, now)
	case "SubagentStart": // a subagent the tree already has (resumed)
		n.EndedAt = nil
		setState(n, api.Working, now)
	case "SubagentStop":
		d.subagentStop(s, n, ev, now)
	case "Stop":
		d.stop(s, ev, now)
	case "StopFailure":
		d.closeSessionPerms(s, api.PermAnsweredElsewhere, "app", now)
		s.turnOver = true
		root.fails = failRun{}
		d.attention(s, root, failedTurn(s, ev), now)
	case "PreCompact":
		if !n.compacting {
			n.compacting, n.preCompact = true, n.State
		}
		if n.State != api.NeedsAttention {
			setState(n, api.Working, now)
		}
		detail := "making the conversation shorter"
		if ev.Trigger == "auto" {
			detail = "no room left: making the conversation shorter"
		}
		n.Activity = &api.Activity{Tool: compactTool, Detail: detail}
	case "PostCompact":
		d.endCompact(n, now)
	case "SessionEnd":
		if ev.closedByHand() && root.Attention != nil {
			s.readError = root.Attention // it was in front of whoever closed it
		}
		d.endSession(s, now)
	case "Interrupt": // Codex: you stopped the turn
		d.closeSessionPerms(s, api.PermAnsweredElsewhere, "app", now)
		s.turnOver = true
		setState(root, api.Idle, now)
		endNode(root, now)
	case "PreModelRequest", "PostModelRequest": // Codex: still at work
		if n.State == api.Idle || n.State == api.Completed && n.EndedAt == nil {
			setState(n, api.Working, now)
		}
	}
	return nil
}

// appTool: a tool the Claude app adds for itself (mcp__ccd_turn__update_plan
// and the like, M17).
func appTool(name string) bool { return strings.HasPrefix(name, "mcp__ccd_") }

// orphanStop: a Claude SubagentStop from something that is no subagent:
// the next-prompt suggestion, the idle recap, /compact's summary (M11). It
// had no SubagentStart and no event of its own, names no agent type, and
// its transcript isn't there.
func (d *Desk) orphanStop(s *session, ev Event) bool {
	if ev.Name != "SubagentStop" || s.Harness != api.HarnessClaude || !ev.FromSubagent() || ev.AgentType != "" ||
		s.byID[s.Key+"/"+ev.AgentID] != nil {
		return false
	}
	return ev.AgentTranscriptPath == "" || !fileExists(ev.AgentTranscriptPath)
}

// newTask starts the parent on a prompt you typed: its title and timer
// start over, and subagents of the earlier task leave the tree (their cost
// stays the session's).
func (d *Desk) newTask(s *session, ev Event, now time.Time) {
	root := s.root()
	root.Title = wording.Clip(secrets.String(wording.OneLine(ev.Prompt)), 200)
	root.StartedAt, root.ActiveMs = now, 0
	root.fails = failRun{}
	root.calls = nil
	if root.State == api.Working {
		root.StateSince = now
	}
	if !s.turnOver {
		d.endForeground(s, now) // the turn before was interrupted, and they with it
	}
	keep := s.nodes[:1]
	for _, c := range s.nodes[1:] {
		if c.EndedAt == nil {
			keep = append(keep, c)
			continue
		}
		d.closeNodePerm(c, api.PermAnsweredElsewhere, "app", now) // one that came after its end
		s.archived[c.ID] = archivedUse{tokens: c.Tokens, cost: c.CostUSD, exact: c.CostExact}
		delete(s.byID, c.ID)
		delete(d.usage, c.ID)
	}
	s.nodes = keep
	s.spawns = nil
}

// resume puts a node back to work after a prompt was answered or a tool ran.
func (d *Desk) resume(s *session, n *node, now time.Time) {
	if n.ID == s.RootID {
		if s.turnOver && n.State != api.Working {
			return // a late tool event after the turn ended changes nothing
		}
		n.EndedAt = nil
	} else if n.EndedAt != nil {
		n.EndedAt = nil // a subagent resumed (SendMessage)
	}
	if n.compacting {
		n.Activity = &api.Activity{Tool: compactTool}
	}
	setState(n, api.Working, now)
}

func (d *Desk) endCompact(n *node, now time.Time) {
	if !n.compacting {
		return
	}
	n.compacting = false
	if n.Activity != nil && n.Activity.Tool == compactTool {
		n.Activity = nil
	}
	if n.State == api.Working && n.preCompact != api.Working && n.preCompact != "" {
		setState(n, n.preCompact, now)
	}
}

// attention marks a node as needing you and journals it once.
func (d *Desk) attention(s *session, n *node, a api.Attention, now time.Time) {
	same := n.State == api.NeedsAttention && n.Attention != nil && n.Attention.Kind == a.Kind &&
		(a.RequestID == "" || n.Attention.RequestID == "")
	if n.compacting {
		n.compacting = false
	}
	setState(n, api.NeedsAttention, now)
	if same && a.RequestID == "" {
		return // already shown (a Notification after the permission hook)
	}
	at := a
	n.Attention = &at
	if same {
		return // the request behind an attention already journaled
	}
	tool := ""
	if a.Kind == "permission" {
		tool = n.lastTool
		if p := d.perms[a.RequestID]; p != nil {
			tool = p.Tool
		}
	}
	if n.unrequested != "" && n.unrequested != a.Kind {
		// A new reason replaces one announced without a request id: that
		// one is over (an input, then a question).
		d.emit(s, n, api.JournalEvent{Kind: api.JournalAttentionCleared, Reason: n.unrequested}, now)
		n.unrequested = ""
	}
	d.emit(s, n, api.JournalEvent{Kind: api.JournalNeedsYou, Reason: a.Kind, Detail: a.Detail, RequestID: a.RequestID, Tool: tool}, now)
	if a.RequestID == "" && a.Kind != "error" {
		n.unrequested = a.Kind
	}
}

// clearAttention journals attention_cleared for each node that no longer
// needs you for a reason a needs_you without a request id announced: the
// question answered, the dialog answered in the tool. Call with mu held,
// after any change of state.
func (d *Desk) clearAttention(s *session, now time.Time) {
	for _, n := range s.nodes {
		if n.unrequested == "" || n.State == api.NeedsAttention && n.Attention != nil && n.Attention.Kind == n.unrequested {
			continue
		}
		reason := n.unrequested
		n.unrequested = ""
		d.emit(s, n, api.JournalEvent{Kind: api.JournalAttentionCleared, Reason: reason}, now)
	}
}

// isPickOne: the AskUserQuestion input is one question that takes one answer. Only then does a lone
// digit answer it: in a form (several questions) it picks and moves to the next tab, and in a
// pick-any question it ticks a box and Tab and a submit follow (claude/form.go).
func isPickOne(input json.RawMessage) bool {
	var in struct {
		Questions []struct {
			MultiSelect bool `json:"multiSelect"`
		} `json:"questions"`
	}
	return json.Unmarshal(input, &in) == nil && len(in.Questions) == 1 && !in.Questions[0].MultiSelect
}

// hasPreview: an option of the AskUserQuestion input carries a preview.
func hasPreview(input json.RawMessage) bool {
	var in struct {
		Questions []struct {
			Options []struct {
				Preview string `json:"preview"`
			} `json:"options"`
		} `json:"questions"`
	}
	if json.Unmarshal(input, &in) != nil {
		return false
	}
	for _, q := range in.Questions {
		for _, o := range q.Options {
			if o.Preview != "" {
				return true
			}
		}
	}
	return false
}

func (d *Desk) askQuestion(s *session, n *node, ev Event, now time.Time) {
	n.pickOne = isPickOne(ev.ToolInput)
	// Claude Code's dialog has "Type something else" unless the options come with previews, which
	// give it another layout.
	n.freeText = n.pickOne && ev.Harness == api.HarnessClaude && !hasPreview(ev.ToolInput)
	a := api.Attention{Kind: "question", Title: "answer this question?", Context: "question"}
	// One line per option: the app numbers the lines the way the tool's own dialog numbers the
	// options.
	if q, ok := wording.FirstQuestion(ev.ToolInput); ok {
		a.Title, a.Context = q.Title, q.Context
		a.Detail = wording.Clip(secrets.String(strings.Join(q.Options, "\n")), 2000)
	}
	// The permission hook that follows the call tells of the same question: only the call itself,
	// or another question, starts a new one.
	other := n.Attention == nil || n.Attention.Title != a.Title || n.Attention.Detail != a.Detail
	if ev.Name == "PreToolUse" || other {
		n.askID, n.answered = ev.ToolUseID, false
		n.askWith = n.besides(ev.ToolUseID)
	}
	if other && n.Attention != nil && n.Attention.Kind == "question" {
		n.Attention = nil // a new question over one that was never answered: show this one
	}
	q := a
	n.question = &q
	d.attention(s, n, a, now)
}

func (d *Desk) notification(s *session, n *node, ev Event, now time.Time) {
	msg := strings.TrimSpace(ev.Message)
	if n.State == api.NeedsAttention && ev.NotificationType != "idle_prompt" {
		return // the hook that asked showed it already (the notification follows the dialog)
	}
	if ev.NotificationType == "permission_prompt" && s.waitingOnYou() {
		// Claude sends it from the parent's thread for a subagent's dialog
		// too (M4, M6): the request already shows on the node that asked.
		return
	}
	switch {
	case ev.NotificationType == "permission_prompt" || ev.NotificationType == "" && strings.Contains(msg, "permission"):
		d.attention(s, n, api.Attention{Kind: "permission", Title: wording.LowerStart(msg), Context: contextOf(ev.Harness, s.Cwd)}, now)
	case ev.NotificationType == "elicitation_dialog" || ev.NotificationType == "agent_needs_input":
		d.attention(s, n, api.Attention{Kind: "input", Title: wording.LowerStart(msg), Context: contextOf(ev.Harness, s.Cwd)}, now)
	case ev.NotificationType == "idle_prompt":
		// Waiting for a prompt: a turn whose Stop never came is over.
		root := s.root()
		if root.State == api.Working && s.openChildren() == 0 {
			d.finishTask(s, now)
		}
	}
}

func (d *Desk) subagentStop(s *session, n *node, ev Event, now time.Time) {
	if n.ID == s.RootID {
		return
	}
	d.closeNodePerm(n, api.PermAnsweredElsewhere, "app", now)
	n.calls = nil
	if ev.AgentTranscriptPath != "" {
		n.transcript = ev.AgentTranscriptPath
	}
	for _, t := range ev.BackgroundTasks {
		if c := s.byID[s.Key+"/"+t.ID]; c != nil && t.Type != "" && t.Type != "subagent" {
			continue
		} else if c != nil {
			c.background = true
		}
	}
	keepAnswer(n, ev.LastMessage, now)
	wasOpen := n.EndedAt == nil
	d.applyUsage(n)
	setState(n, api.Completed, now)
	endNode(n, now)
	if wasOpen {
		exact := n.CostExact
		d.emit(s, n, api.JournalEvent{Kind: api.JournalSubagentDone,
			DurationMs: n.EndedAt.Sub(n.StartedAt).Milliseconds(), CostUSD: n.CostUSD, CostExact: &exact}, now)
	}
	root := s.root()
	switch {
	case !s.turnOver || root.State != api.Working:
	case s.stopKnowsTasks:
		// Claude: the parent reads the result in a turn of its own (F8),
		// and the Stop after it says whether anything is left.
		root.Activity = &api.Activity{Tool: "Task", Detail: d.atWork(s)}
	case s.openChildren() == 0:
		d.finishTask(s, now) // the tool doesn't list background tasks: the last subagent ends the task
	default:
		root.Activity = &api.Activity{Tool: "Task", Detail: d.atWork(s)}
	}
}

// stop is the parent's Stop: its turn is over. The task is over too unless
// subagents still work, or one finished whose result the parent hasn't read
// yet (it will, in another turn).
func (d *Desk) stop(s *session, ev Event, now time.Time) {
	root := s.root()
	d.closeNodePerm(root, api.PermAnsweredElsewhere, "app", now)
	root.calls = nil
	keepAnswer(root, ev.LastMessage, now)
	d.applyUsage(root)
	s.turnOver = true
	root.fails = failRun{} // it may stay working for its subagents, but its own turn is over
	working := 0
	s.bgOther = 0
	if ev.BackgroundTasks != nil {
		s.stopKnowsTasks = true
		for _, t := range ev.BackgroundTasks {
			if !t.Running() {
				continue
			}
			working++
			if c := s.byID[s.Key+"/"+t.ID]; c != nil {
				c.background = true
			} else if t.Type != "" && t.Type != "subagent" {
				s.bgOther++
			}
		}
	} else {
		s.stopKnowsTasks = false
		working = s.openChildren()
	}
	if working == 0 && s.unreadNotes() == 0 {
		d.finishTask(s, now)
		return
	}
	if root.State == api.NeedsAttention {
		return // its question stays open; the subagents work on
	}
	setState(root, api.Working, now)
	root.Activity = &api.Activity{Tool: "Task", Detail: d.atWork(s)}
}

func (d *Desk) atWork(s *session) string {
	var parts []string
	switch n := s.openChildren(); n {
	case 0:
	case 1:
		parts = append(parts, "1 subagent at work")
	default:
		parts = append(parts, fmt.Sprintf("%d subagents at work", n))
	}
	switch s.bgOther {
	case 0:
	case 1:
		parts = append(parts, "1 background command running")
	default:
		parts = append(parts, fmt.Sprintf("%d background commands running", s.bgOther))
	}
	if len(parts) == 0 {
		return "reading the subagents' results"
	}
	return strings.Join(parts, ", ")
}

// finishTask: the parent's task is over and no subagent is left.
func (d *Desk) finishTask(s *session, now time.Time) {
	root := s.root()
	if root.State == api.Completed && root.EndedAt != nil {
		return
	}
	setState(root, api.Completed, now)
	endNode(root, now)
	_, cost, exact := s.totals()
	d.emit(s, root, api.JournalEvent{Kind: api.JournalTaskDone,
		DurationMs: root.EndedAt.Sub(root.StartedAt).Milliseconds(), CostUSD: cost, CostExact: &exact}, now)
}

// emit adds a journal event about node n and sends it to every stream.
func (d *Desk) emit(s *session, n *node, ev api.JournalEvent, now time.Time) {
	ev.At, ev.NodeID, ev.SessionKey, ev.Harness, ev.Folder = now, n.ID, s.Key, s.Harness, s.Folder
	ev.AgentType, ev.Role, ev.Title = n.AgentType, n.Role, n.Title
	ev, ok := d.journal.add(ev)
	if !ok {
		return
	}
	b, _ := json.Marshal(ev)
	d.send(message{event: "journal", id: fmt.Sprint(ev.Seq), data: b})
	d.dirty = true
}

// endSession closes a session: its requests, its nodes, the journal. Call
// with d.mu held.
func (d *Desk) endSession(s *session, now time.Time) {
	d.closeSessionPerms(s, api.PermAnsweredElsewhere, "app", now)
	s.closedError = s.unreadError()
	for _, c := range s.nodes {
		if c.State == api.Working || c.State == api.NeedsAttention {
			setState(c, api.Completed, now)
		}
		endNode(c, now)
	}
	s.Ended, s.endedAt = true, now
	d.emit(s, s.root(), api.JournalEvent{Kind: api.JournalSessionEnded}, now)
	d.capClosedErrors()
}

// drop forgets a session. Call with mu held.
func (d *Desk) drop(s *session) {
	for _, n := range s.nodes {
		delete(d.usage, n.ID)
	}
	delete(d.sessions, s.Key)
	d.dirty = true
}

// ---- timers ---------------------------------------------------------------

// sweep runs the clock-driven changes: completed nodes nobody looked at
// turn idle, ended or quiet sessions leave, closed requests are forgotten,
// and a parent whose turn ended without a word (a lost hook) settles.
func (d *Desk) sweep(now time.Time) {
	d.exec(func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		for _, s := range d.sessions {
			if s.Ended && s.closedError == nil && now.Sub(s.endedAt) > d.cfg.endedKeep() || now.Sub(s.lastEvent) > d.cfg.quietDrop() {
				d.closeSessionPerms(s, api.PermAnsweredElsewhere, "app", now)
				d.drop(s)
				continue
			}
			// A Claude killed, or a terminal that died, runs no SessionEnd hook.
			// A session only seen in Claude Code's list leaves with it (discover).
			if !s.Ended && !s.seen && s.Harness == api.HarnessClaude && s.Surface != api.SurfaceCloud &&
				s.PID > 0 && d.gone(s.PID) {
				d.endSession(s, now)
				d.clearAttention(s, now)
				d.dirty = true
				continue
			}
			root := s.root()
			if root.State == api.Completed && now.Sub(root.StateSince) > d.cfg.completedKeep() {
				setState(root, api.Idle, now)
				d.dirty = true
			}
			if root.State == api.Working && s.Surface == api.SurfaceCloud && s.openChildren() == 0 &&
				(len(s.running) == 0 && now.Sub(s.lastEvent) > settleAfter || now.Sub(s.lastEvent) > cloudLost) {
				// No hook tells a cloud session's end of turn: with no command
				// running here, it is not at work on this computer any more.
				// A command whose PostToolUse never came is let go after cloudLost.
				clear(s.running)
				setState(root, api.Idle, now)
				endNode(root, now)
				d.dirty = true
			}
			// Not while a background command runs: no hook says when it ends
			// but the turn that reads it (M13).
			if root.State == api.Working && s.turnOver && s.openChildren() == 0 && s.bgOther == 0 &&
				now.Sub(s.lastEvent) > settleAfter {
				d.finishTask(s, now) // the result's turn never came (interrupted, hook lost)
				d.dirty = true
			}
			for _, c := range s.nodes[1:] {
				if c.State == api.Completed && now.Sub(c.StateSince) > d.cfg.subagentKeep() {
					setState(c, api.Idle, now)
					d.dirty = true
				}
			}
		}
		for id, p := range d.perms {
			if p.State != api.PermOpen && now.Sub(p.closedAt) > closedPermKeep {
				delete(d.perms, id)
			}
		}
	})
}

// settleAfter: a parent left working after its turn ended, with nothing left
// to wait for, is done after this long without an event. A cloud session
// with no command running on this computer is idle after as long.
const settleAfter = 90 * time.Second

// cloudLost: a cloud session with a command still open and no event for
// this long is idle anyway (a PostToolUse lost, or the folder disconnected).
// A foreground Bash command lasts at most 10 minutes.
const cloudLost = 30 * time.Minute

// cloudSession: the session id Claude Code's hooks carry for a cloud session
// that runs its commands on this computer through `claude --attach-serve`
// ("served:session_…", seen with Claude Code 2.1.353 on macOS; not
// documented). Only the commands run here reach the hooks.
func cloudSession(id string) bool { return strings.HasPrefix(id, "served:") }

// Seen marks a node as looked at: a completed parent turns idle, and an
// error is no news any more.
func (d *Desk) Seen(nodeID string) {
	d.exec(func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		s, n := d.find(nodeID)
		if s == nil {
			return
		}
		if n == s.root() {
			d.errorSeen(s)
		}
		if n.State != api.Completed {
			return
		}
		setState(n, api.Idle, d.now())
		d.dirty = true
	})
}

// find is a node and its session (nil when unknown). Call with mu held.
func (d *Desk) find(nodeID string) (*session, *node) {
	key, _, _ := strings.Cut(nodeID, "/")
	if s := d.sessions[key]; s != nil {
		if n := s.byID[nodeID]; n != nil {
			return s, n
		}
	}
	return nil, nil
}

// ---- the tree -------------------------------------------------------------

// totals is the session's usage: every node plus subagents archived.
func (s *session) totals() (api.Tokens, float64, bool) {
	var t api.Tokens
	c, exact := 0.0, true
	for _, a := range s.archived {
		t = addTokens(t, a.tokens)
		c += a.cost
		exact = exact && a.exact
	}
	for _, n := range s.nodes {
		t = addTokens(t, n.Tokens)
		c += n.CostUSD
		exact = exact && n.CostExact
	}
	return t, c, exact
}

// Tree is the whole state now (GET /desk/v1/tree).
func (d *Desk) Tree() api.Tree {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.tree()
}

// tree has the other computers' sessions too. Call with mu held.
func (d *Desk) tree() api.Tree {
	t := d.localTree()
	d.addRemotes(&t)
	sortTree(&t)
	return t
}

func (d *Desk) localTree() api.Tree {
	hc, hx := "missing", "missing"
	if d.hooks != nil {
		hc, hx = d.hooks()
	}
	t := api.Tree{Server: api.Server{Version: d.version, APIVersion: api.Version, Time: d.now(), Agentctl: d.agentctl,
		HooksClaude: hc, HooksCodex: hx, Agents: d.agents(), ClaudeTested: ClaudeTested()}, Sessions: []api.SessionTree{}, Permissions: []api.PermissionRequest{},
		JournalSeq: d.journal.seq, PendingRuns: d.runs.pendingRuns()}
	for _, s := range d.sessions {
		st := api.SessionTree{Session: s.Session}
		st.Tokens, st.CostUSD, _ = s.totals()
		st.Tracking, st.Capabilities = api.TrackingHooks, d.capabilities(s)
		if s.seen {
			st.Tracking = api.TrackingSeen
		}
		st.Nodes = s.ordered()
		if s.closedError != nil {
			a := *s.closedError
			st.Nodes[0].Attention = &a
		}
		t.Sessions = append(t.Sessions, st)
	}
	for _, p := range d.perms {
		if p.State == api.PermOpen {
			t.Permissions = append(t.Permissions, p.PermissionRequest)
		}
	}
	sortTree(&t)
	return t
}

// sortTree puts sessions and requests in the contract's order.
func sortTree(t *api.Tree) {
	sort.Slice(t.Sessions, func(i, j int) bool {
		a, b := t.Sessions[i], t.Sessions[j]
		if !a.LastActive.Equal(b.LastActive) {
			return a.LastActive.After(b.LastActive)
		}
		return a.Key < b.Key
	})
	sort.Slice(t.Permissions, func(i, j int) bool {
		return t.Permissions[i].CreatedAt.Before(t.Permissions[j].CreatedAt)
	})
}

// ordered is the nodes as the contract lists them: the parent, then each
// subagent in launch order, a nested one right after its parent. Copies.
func (s *session) ordered() []api.Node {
	kids := map[string][]*node{}
	for _, n := range s.nodes[1:] {
		kids[n.ParentID] = append(kids[n.ParentID], n)
	}
	out := make([]api.Node, 0, len(s.nodes))
	seen := map[string]bool{}
	var walk func(n *node)
	walk = func(n *node) {
		if seen[n.ID] {
			return
		}
		seen[n.ID] = true
		out = append(out, n.copyOut())
		for _, c := range kids[n.ID] {
			walk(c)
		}
	}
	walk(s.root())
	for _, n := range s.nodes[1:] { // orphans (a parent that left): after the rest
		walk(n)
	}
	return out
}

func (n *node) copyOut() api.Node {
	c := n.Node
	c.Repeat = n.repeat()
	if n.Activity != nil {
		a := *n.Activity
		c.Activity = &a
	}
	if n.Attention != nil {
		a := *n.Attention
		c.Attention = &a
	}
	if n.EndedAt != nil {
		e := *n.EndedAt
		c.EndedAt = &e
	}
	return c
}

// History is GET /desk/v1/history: the journal events in memory, filtered.
// Nothing is read from or written to disk (docs/PLAN.md §10, D-A).
func (d *Desk) History(q api.HistoryQuery) api.History {
	d.mu.Lock()
	kept := append([]api.JournalEvent(nil), d.journal.events...)
	last, started := d.journal.seq, d.startedAt
	d.mu.Unlock()
	return q.Build(kept, last, started)
}

// JournalAfter is every kept journal event with a seq above seq. A seq this
// daemon has not reached is of the one before it (the seq starts over): the
// client has none of this one's events yet.
func (d *Desk) JournalAfter(seq int64) []api.JournalEvent {
	d.mu.Lock()
	defer d.mu.Unlock()
	if seq > d.journal.seq {
		seq = 0
	}
	return d.journal.after(seq)
}

// ---- helpers ----------------------------------------------------------------

func addTokens(a, b api.Tokens) api.Tokens {
	return api.Tokens{Input: a.Input + b.Input, Output: a.Output + b.Output,
		CacheRead: a.CacheRead + b.CacheRead, CacheWrite: a.CacheWrite + b.CacheWrite}
}

// baseName is the folder's own name. The path may be another system's: both
// separators count.
func baseName(path string) string {
	path = strings.TrimRight(path, `/\`)
	return path[strings.LastIndexAny(path, `/\`)+1:]
}

// contextOf says which tool, and in which folder.
func contextOf(harness, cwd string) string {
	if cwd == "" {
		return harness
	}
	return harness + " · " + wording.Folder(cwd)
}

// toolDetail is one line on what a tool call touches. A tool the deck has no
// words for shows its input.
func (d *Desk) toolDetail(ev Event, cwd string) string {
	what := wording.Doing(ev.ToolName, ev.ToolInput, cwd)
	if what == "" {
		what = wording.OneLine(commandOf(ev.ToolInput))
	}
	return wording.Clip(secrets.String(what), 160)
}

// commandOf is a tool input's command, as Codex and Claude write it (a
// string or an argv list), else its compact JSON.
func commandOf(raw json.RawMessage) string {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	for _, k := range []string{"command", "cmd", "file_path", "path", "url", "query", "pattern"} {
		v, ok := m[k]
		if !ok {
			continue
		}
		var s string
		if json.Unmarshal(v, &s) == nil && s != "" {
			return s
		}
		var argv []string
		if json.Unmarshal(v, &argv) == nil && len(argv) > 0 {
			return strings.Join(argv, " ")
		}
	}
	if len(raw) > 300 {
		return string(raw[:300])
	}
	return string(raw)
}
