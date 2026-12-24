// Package mock is a fake /desk/v1 daemon for building the desktop app and
// the voice layer before the real one exists: a scripted, looping scenario
// (a parent with three subagents, a permission request, a question, a
// finished task),
// served with the same JSON and SSE events as docs/desk-protocol.md.
//
// Nothing here reads hooks or transcripts. `agentctl desk-mock` runs it.
package mock

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/iamstedes/nido/backend/internal/desk/lang"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk"
	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/change"
	"github.com/iamstedes/nido/backend/internal/desk/rates"
)

// PermissionWait is how long a permission request waits for the deck
// (decision D5) before the tool's own dialog would take over.
const PermissionWait = 45 * time.Second

const modelID = "claude-opus-5-5"

// message is one SSE message.
type message struct {
	event, id string
	data      []byte
}

// Mock is the fake daemon. Its scenario advances with Step; Run calls Step
// on a ticker. All methods are safe for concurrent use.
type Mock struct {
	Speed float64 // scenario time per real second (1: real time)
	// FocusPID, when set, is a real process put at the head of the terminal
	// sessions' focus target (focus.go): for trying the app's native focus.
	FocusPID int
	// GOOS shapes the focus target's process names ("" for runtime.GOOS).
	GOOS string
	// SilentRun, when set, adds a run that started SilentFor ago and has not
	// reported (Tree.PendingRuns), for trying the app's "no answer yet" card.
	SilentRun bool
	// NoCodex reports Codex as not found (Server.Agents), to see the app without it.
	NoCodex bool
	// ClaudeVersion is the installed Claude Code the mock reports (""/default: a tried one).
	ClaudeVersion string
	answered      map[string]*api.Attention // the question each node was answered for: one answer each
	extra         []string                  // the keys of the Add… functions' sessions, kept out of the scenario
	loopFrom      time.Time                 // when AddLoop's session started going in circles (zero: none)
	// HooksMissing starts with no hooks installed, so no session shows (as with the
	// real daemon): POST /hooks/v1/install then flips the state. It writes nothing
	// on disk (the diff is invented).
	HooksMissing bool
	hooksDone    map[string]bool
	// BrokenHooks starts with Claude's hooks in one of BrokenHooksKinds, for the
	// app's diagnosis. Like HooksMissing it writes nothing on disk.
	BrokenHooks string

	mu       sync.Mutex
	start    time.Time // real time the scenario started
	simNow   time.Time // scenario clock
	lastReal time.Time
	sessions map[string]*api.SessionTree
	order    []string // session keys, newest first
	perms    map[string]*api.PermissionRequest
	journal  []api.JournalEvent // the last journalKeep events
	seq      int64
	run      *runState // the scripted session in progress
	runs     int
	subs     map[chan message]bool
	dirty    bool
}

const journalKeep = 500

// SilentFor is how long the mock's silent run has been silent (more than
// the app's threshold).
const SilentFor = 20 * time.Second

// New returns a mock whose scenario starts at now.
func New(now time.Time, speed float64) *Mock {
	if speed <= 0 {
		speed = 1
	}
	m := &Mock{Speed: speed, start: now, simNow: now, lastReal: now,
		sessions: map[string]*api.SessionTree{}, perms: map[string]*api.PermissionRequest{},
		subs: map[chan message]bool{}}
	m.addIdleCodex(now)
	m.startRun(now)
	return m
}

// ---- the scenario ---------------------------------------------------------

// runState is the scripted Claude session: who started when, and where
// the permission request stands.
type runState struct {
	key       string
	begin     time.Time
	permID    string
	permAt    time.Time // when the permission was decided or expired (zero: not yet)
	coderDone time.Time
	asked     bool // the reviewer asked its question
	answered  bool // …and you answered it in the tool
	stopped   bool // the parent's turn ended (its subagents may still work)
	doneAt    time.Time
}

type subSpec struct {
	agentID, agentType, role, title string
	startAt, endAt                  time.Duration // endAt 0: decided by the script
	tool, detail                    string
}

func subs() []subSpec {
	return []subSpec{
		{"a1f3c9e07b2d44e10", "Explore", api.RoleExplore, lang.Pick("mappa i percorsi di retry dei pagamenti", "map the payment retry paths"), 3 * time.Second, 14 * time.Second, "Grep", "retry"},
		{"b72d0c5a91e3f6a28", "general-purpose", api.RoleCoder, lang.Pick("scrivi il test di regressione per il refresh token", "write the regression test for the refresh token"), 4 * time.Second, 0, "Edit", "src/auth/session.test.ts"},
		{"c9e41b7d2a05f3c61", "code-reviewer", api.RoleReviewer, lang.Pick("rileggi le modifiche a session.ts", "review the changes to session.ts"), 6 * time.Second, 26 * time.Second, "Read", "src/auth/session.ts"},
	}
}

const (
	permAfter    = 11 * time.Second // the coder asks for a permission
	coderAfter   = 8 * time.Second  // the coder finishes this long after the permission is settled
	stopAfter    = 9 * time.Second  // the parent's own turn ends (its subagents go on)
	askAfter     = 18 * time.Second // the reviewer asks a question (AskUserQuestion: no request id)
	answerAfter  = 21 * time.Second // …answered in the tool
	idleAfter    = 20 * time.Second // completed → idle (looked at)
	nextRunAfter = 12 * time.Second // a new run starts this long after idle
	keepSessions = 3
)

// The versions the scenario's sessions report: a tried one (the looping
// session) and one nobody has tried (AddQuestion's).
const (
	TestedVersion   = "2.1.353"
	UntestedVersion = "2.2.0"
)

func (m *Mock) claudeVersion() string {
	if m.ClaudeVersion != "" {
		return m.ClaudeVersion
	}
	return TestedVersion
}

// AddQuestion adds a terminal Claude session, started by the deck, whose question stays open.
func (m *Mock) AddQuestion() {
	m.mu.Lock()
	defer m.mu.Unlock()
	key, now := "claude:mock-question", m.simNow
	root := api.Node{ID: key, SessionKey: key, AgentType: "main", Role: api.RoleMain,
		Title: lang.Pick("scegli il colore della nuova intestazione", "choose the colour of the new header"), State: api.NeedsAttention, StateSince: now,
		Model: modelID, CostExact: true, StartedAt: now.Add(-2 * time.Minute),
		Attention: &api.Attention{Kind: "question", Title: lang.Pick("quale colore preferisci?", "which colour do you prefer?"),
			Detail: lang.Pick("Rosso — il colore caldo del marchio\nBlu — più calmo, come i collegamenti", "Red — the brand's warm colour\nBlue — calmer, like the links"), Context: "question · 1 of 1"}}
	st := &api.SessionTree{Session: api.Session{Key: key, Harness: api.HarnessClaude, Surface: api.SurfaceCLI,
		Cwd: lang.Pick("/home/user/dev/sito-prova", "/home/user/dev/site-test"), Folder: lang.Pick("sito-prova", "site-test"), Title: lang.Pick("Nuova intestazione", "New header"), RootID: key,
		StartedAt: root.StartedAt, LastActive: now, AgentVersion: UntestedVersion, VersionTested: desk.VersionTested(UntestedVersion)}, Nodes: []api.Node{root}}
	m.sumSession(st)
	m.sessions[key], m.extra, m.dirty = st, append([]string{key}, m.extra...), true
}

// AddEdit adds a terminal Claude session that asks to edit a file, with the
// change to read (PermissionRequest.Change). The request stays open an hour.
func (m *Mock) AddEdit() {
	m.mu.Lock()
	defer m.mu.Unlock()
	key, now := "claude:mock-edit", m.simNow
	input, _ := json.Marshal(map[string]string{"old_string": mockOld, "new_string": mockNew})
	p := &api.PermissionRequest{ID: m.newID("pr_"), NodeID: key, SessionKey: key, Harness: api.HarnessClaude, Tool: "Edit",
		Title: "edit this file?", Detail: "src/cart.ts", Context: "edit · ~/dev/cart-test", CreatedAt: now, ExpiresAt: now.Add(time.Hour),
		State: api.PermOpen, Change: change.Of("Edit", input)}
	root := api.Node{ID: key, SessionKey: key, AgentType: "main", Role: api.RoleMain,
		Title: lang.Pick("correggi il totale del carrello", "fix the cart total"), State: api.NeedsAttention, StateSince: now,
		Model: modelID, CostExact: true, StartedAt: now.Add(-3 * time.Minute),
		Attention: &api.Attention{Kind: "permission", Title: p.Title, Detail: p.Detail, Context: p.Context, RequestID: p.ID}}
	st := &api.SessionTree{Session: api.Session{Key: key, Harness: api.HarnessClaude, Surface: api.SurfaceCLI,
		Cwd: "/home/user/dev/cart-test", Folder: "cart-test", Title: lang.Pick("Totale del carrello", "Cart total"), RootID: key,
		StartedAt: root.StartedAt, LastActive: now, AgentVersion: TestedVersion, VersionTested: desk.VersionTested(TestedVersion)}, Nodes: []api.Node{root}}
	m.sumSession(st)
	m.perms[p.ID] = p
	m.sessions[key], m.extra, m.dirty = st, append([]string{key}, m.extra...), true
}

// AddClosedError adds a Claude session that closed on an error 12 minutes ago
// and that nobody has read yet.
func (m *Mock) AddClosedError() {
	m.mu.Lock()
	defer m.mu.Unlock()
	key, at := "claude:mock-closed-error", m.simNow.Add(-12*time.Minute)
	why := &api.Attention{Kind: "error", Title: "the turn failed", Context: "claude · ~/dev/report-test",
		Detail: "There's an issue with the selected model (claude-example). It may not exist or you may not have access to it."}
	root := api.Node{ID: key, SessionKey: key, AgentType: "main", Role: api.RoleMain,
		Title: lang.Pick("riassumi le vendite di ieri", "summarise yesterday's sales"), State: api.Completed, StateSince: at,
		Attention: why, Model: "claude-example", CostExact: true, StartedAt: at.Add(-2 * time.Second), EndedAt: &at}
	st := &api.SessionTree{Session: api.Session{Key: key, Harness: api.HarnessClaude, Surface: api.SurfaceCLI,
		Cwd: "/home/user/dev/report-test", Folder: "report-test", RootID: key, StartedAt: root.StartedAt, LastActive: at, Ended: true,
		AgentVersion: TestedVersion, VersionTested: desk.VersionTested(TestedVersion)}, Nodes: []api.Node{root}}
	m.sessions[key], m.extra, m.dirty = st, append(m.extra, key), true
	ev := api.JournalEvent{NodeID: key, AgentType: root.AgentType, Role: root.Role, Title: root.Title}
	ev.Kind, ev.Reason, ev.Detail = api.JournalNeedsYou, "error", why.Detail
	m.emit(ev, st, at)
	ev.Kind, ev.Reason, ev.Detail = api.JournalSessionEnded, "", ""
	m.emit(ev, st, at)
}

// Seen marks a node as looked at: a closed session's error goes (1.16).
func (m *Mock) Seen(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if st := m.sessions[id]; st != nil && st.Ended && st.Nodes[0].Attention != nil {
		st.Nodes[0].Attention, m.dirty = nil, true
	}
}

const (
	mockOld = `export function total(items: Item[]): number {
  let sum = 0;
  for (const item of items) {
    sum += item.price;
  }
  return sum;
}`
	mockNew = `export function total(items: Item[]): number {
  let sum = 0;
  for (const item of items) {
    if (item.quantity <= 0) continue;
    sum += item.price * item.quantity;
  }
  return Math.round(sum * 100) / 100;
}`
)

// AddLoop adds a terminal Claude session that goes in circles: the same
// command fails every loopStep, up to loopMax times (Node.Repeat shows from
// desk.RepeatThreshold on); then an edit ends the run and it starts over.
func (m *Mock) AddLoop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.simNow
	root := api.Node{ID: loopKey, SessionKey: loopKey, AgentType: "main", Role: api.RoleMain,
		Title: lang.Pick("fai passare i test del carrello", "make the cart tests pass"), State: api.Working, StateSince: now,
		Model: modelID, CostExact: true, StartedAt: now.Add(-6 * time.Minute)}
	st := &api.SessionTree{Session: api.Session{Key: loopKey, Harness: api.HarnessClaude, Surface: api.SurfaceCLI,
		Cwd: lang.Pick("/home/user/dev/carrello-prova", "/home/user/dev/cart-test"), Folder: lang.Pick("carrello-prova", "cart-test"), Title: lang.Pick("Test del carrello", "Cart tests"), RootID: loopKey,
		StartedAt: root.StartedAt, LastActive: now, AgentVersion: TestedVersion, VersionTested: desk.VersionTested(TestedVersion)}, Nodes: []api.Node{root}}
	m.sumSession(st)
	m.sessions[loopKey], m.extra = st, append(m.extra, loopKey)
	m.loopFrom = now.Add(-desk.RepeatThreshold * loopStep) // the hint shows at once
	m.stepLoop(now)
}

const (
	loopKey  = "claude:mock-loop"
	loopStep = 5 * time.Second // one failed attempt
	loopMax  = 8               // failures before the edit
)

func (m *Mock) stepLoop(t time.Time) {
	if m.loopFrom.IsZero() {
		return
	}
	n := &m.sessions[loopKey].Nodes[0]
	fails := int(t.Sub(m.loopFrom)/loopStep) % (loopMax + 2) // the last step is the edit
	n.Activity, n.Repeat = &api.Activity{Tool: "Bash", Detail: "npm test -- cart"}, nil
	switch {
	case fails > loopMax:
		n.Activity = &api.Activity{Tool: "Edit", Detail: "src/cart.ts"}
	case fails >= desk.RepeatThreshold:
		n.Repeat = &api.Repeat{Tool: "Bash", Failures: fails}
	}
	m.sessions[loopKey].LastActive = t
	m.dirty = true
}

// capabilitiesOf: in the scenario the CLI sessions stand for ones the deck
// started (direct send and Choose work); a Claude desktop one is reached
// through its inbox (text only); a cloud one can't be focused or sent to;
// any other can only be copied to.
func capabilitiesOf(s api.Session) api.Capabilities {
	c := api.Capabilities{Status: !s.Ended, Answer: true, Focus: true, Copy: true, Send: s.Surface == api.SurfaceCLI,
		Choose: s.Surface == api.SurfaceCLI, ChooseText: s.Surface == api.SurfaceCLI}
	switch {
	case s.Ended:
		return api.Capabilities{Copy: true, SendBlock: api.BlockEnded}
	case s.Surface == api.SurfaceCloud: // as the daemon: no window here, nothing to write to (1.9)
		c.Focus, c.SendBlock = false, api.BlockCloud
	case c.Send:
	case s.Surface == api.SurfaceEditor: // the plugin's Claude has no terminal to type into (1.12)
		c.SendBlock = api.BlockNotRun
	case s.Harness == api.HarnessClaude:
		c.Send, c.SendVia = true, api.ViaInbox
	default:
		c.SendBlock = api.BlockNotRun
	}
	return c
}

func (m *Mock) newID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

func (m *Mock) addIdleCodex(now time.Time) {
	key := "codex:019a7f3e-mock-codex-thread"
	root := api.Node{ID: key, SessionKey: key, AgentType: "main", Role: api.RoleMain,
		Title: lang.Pick("aggiorna le dipendenze del progetto", "update the project's dependencies"), State: api.Idle, StateSince: now.Add(-40 * time.Minute),
		Model: "gpt-5.5-codex", Tokens: api.Tokens{Input: 41200, Output: 9800, CacheRead: 820000},
		CostUSD: 0.61, CostExact: false, StartedAt: now.Add(-55 * time.Minute), ActiveMs: 14 * 60 * 1000,
		LastMessage: lang.Pick("Dipendenze aggiornate, i test passano.", "Dependencies updated, tests pass.")}
	ended := now.Add(-40 * time.Minute)
	root.EndedAt = &ended
	sub := api.Node{ID: key + "/019a7f40-mock-sub", ParentID: key, SessionKey: key, Depth: 1,
		AgentType: "explorer", Role: api.RoleExplore, Title: lang.Pick("elenca le dipendenze obsolete", "list the outdated dependencies"), State: api.Idle,
		StateSince: now.Add(-48 * time.Minute), Model: "gpt-5.5-codex", Tokens: api.Tokens{Input: 8000, Output: 1200},
		StartedAt: now.Add(-52 * time.Minute), ActiveMs: 4 * 60 * 1000, LastMessage: lang.Pick("Sei dipendenze obsolete.", "Six outdated dependencies.")}
	subEnd := now.Add(-48 * time.Minute)
	sub.EndedAt = &subEnd
	st := &api.SessionTree{Session: api.Session{Key: key, Harness: api.HarnessCodex, Surface: api.SurfaceCLI,
		Cwd: "/home/user/dev/shop-web", Folder: "shop-web", Title: lang.Pick("Aggiornamento dipendenze", "Dependency update"), RootID: key,
		StartedAt: root.StartedAt, LastActive: ended}, Nodes: []api.Node{root, sub}}
	m.sumSession(st)
	m.sessions[key] = st
	m.order = append(m.order, key)
}

func (m *Mock) startRun(now time.Time) {
	m.runs++
	key := "claude:" + m.newID("mock-")
	r := &runState{key: key, begin: now}
	root := api.Node{ID: key, SessionKey: key, AgentType: "main", Role: api.RoleMain,
		Title: lang.Pick("correggi la race del refresh token in session.ts", "fix the refresh token race in session.ts"), State: api.Working, StateSince: now,
		Activity: &api.Activity{Tool: "Read", Detail: "src/auth/session.ts"}, Model: modelID, CostExact: true, StartedAt: now}
	st := &api.SessionTree{Session: api.Session{Key: key, Harness: api.HarnessClaude, Surface: api.SurfaceDesktop,
		Cwd: "/home/user/dev/checkout-api", Folder: "checkout-api", Title: fmt.Sprintf("Fix refresh token race #%d", m.runs),
		RootID: key, StartedAt: now, LastActive: now, AgentVersion: TestedVersion, VersionTested: desk.VersionTested(TestedVersion)}, Nodes: []api.Node{root}}
	m.sessions[key] = st
	m.order = append([]string{key}, m.order...)
	// Keep the list short: drop the oldest finished Claude sessions.
	for len(m.order) > keepSessions {
		old := m.order[len(m.order)-1]
		if strings.HasPrefix(old, "codex:") {
			old = m.order[len(m.order)-2]
		}
		delete(m.sessions, old)
		for id, p := range m.perms {
			if p.SessionKey == old {
				delete(m.perms, id)
			}
		}
		for i, k := range m.order {
			if k == old {
				m.order = append(m.order[:i], m.order[i+1:]...)
				break
			}
		}
	}
	m.run = r
	m.dirty = true
}

func (m *Mock) node(st *api.SessionTree, id string) *api.Node {
	for i := range st.Nodes {
		if st.Nodes[i].ID == id {
			return &st.Nodes[i]
		}
	}
	return nil
}

func setState(n *api.Node, s api.State, now time.Time) {
	if n.State == api.Working && s != api.Working {
		n.ActiveMs += now.Sub(n.StateSince).Milliseconds()
	}
	n.State, n.StateSince = s, now
	if s != api.Working {
		n.Activity = nil
	}
	if s != api.NeedsAttention {
		n.Attention = nil
	}
}

// Step advances the scenario to real time now.
func (m *Mock) Step(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if now.Before(m.lastReal) {
		return
	}
	m.simNow = m.simNow.Add(time.Duration(float64(now.Sub(m.lastReal)) * m.Speed))
	m.lastReal = now
	m.step(m.simNow)
}

func (m *Mock) step(t time.Time) {
	m.stepLoop(t)
	r := m.run
	st := m.sessions[r.key]
	if st == nil {
		m.startRun(t)
		return
	}
	el := t.Sub(r.begin)
	root := m.node(st, r.key)

	// Subagents start.
	for _, s := range subs() {
		id := r.key + "/" + s.agentID
		if el >= s.startAt && m.node(st, id) == nil {
			at := r.begin.Add(s.startAt)
			st.Nodes = append(st.Nodes, api.Node{ID: id, ParentID: r.key, SessionKey: r.key, Depth: 1,
				AgentType: s.agentType, Role: s.role, Title: s.title, State: api.Working, StateSince: at,
				Activity: &api.Activity{Tool: s.tool, Detail: s.detail}, Model: modelID, CostExact: true, StartedAt: at})
			m.emit(api.JournalEvent{Kind: api.JournalSubagentStarted, NodeID: id, AgentType: s.agentType, Role: s.role, Title: s.title}, st, at)
			root.Activity = &api.Activity{Tool: "Task", Detail: s.title}
		}
	}
	// Fixed-length subagents finish.
	for _, s := range subs() {
		if s.endAt > 0 && el >= s.endAt {
			m.finishSub(st, r.key+"/"+s.agentID, r.begin.Add(s.endAt), lang.Pick("Fatto: ", "Done: ")+s.title+".")
		}
	}
	// The coder asks for a permission.
	coder := m.node(st, r.key+"/"+subs()[1].agentID)
	if coder != nil && r.permID == "" && el >= permAfter {
		at := r.begin.Add(permAfter)
		p := &api.PermissionRequest{ID: m.newID("pr_"), NodeID: coder.ID, SessionKey: r.key, Harness: api.HarnessClaude,
			Tool: "Bash", Title: "run this command?", Detail: "npm test -- src/auth/session.test.ts",
			Context: "bash · ~/dev/checkout-api", CreatedAt: at, ExpiresAt: at.Add(PermissionWait), State: api.PermOpen}
		m.perms[p.ID] = p
		r.permID = p.ID
		setState(coder, api.NeedsAttention, at)
		coder.Attention = &api.Attention{Kind: "permission", Title: p.Title, Detail: p.Detail, Context: p.Context, RequestID: p.ID}
		m.emit(api.JournalEvent{Kind: api.JournalNeedsYou, NodeID: coder.ID, AgentType: coder.AgentType, Role: coder.Role,
			Title: coder.Title, Reason: "permission", Detail: p.Detail, RequestID: p.ID, Tool: p.Tool}, st, at)
		m.broadcastPermission(p)
	}
	// Nobody answered in time: the tool's own dialog takes over, and the
	// person answers it there a few seconds later.
	if p := m.perms[r.permID]; p != nil && p.State == api.PermOpen && !t.Before(p.ExpiresAt) {
		m.closePermission(p, api.PermExpired, "timeout", p.ExpiresAt)
	}
	if p := m.perms[r.permID]; p != nil && p.State == api.PermExpired && coder != nil && coder.State == api.NeedsAttention &&
		t.Sub(p.ExpiresAt) >= 5*time.Second {
		setState(coder, api.Working, p.ExpiresAt.Add(5*time.Second))
		coder.Activity = &api.Activity{Tool: "Bash", Detail: p.Detail}
		r.permAt = p.ExpiresAt.Add(5 * time.Second)
	}
	// The reviewer asks a question; you answer it in the tool's own dialog.
	rev := m.node(st, r.key+"/"+subs()[2].agentID)
	if rev != nil && !r.asked && el >= askAfter && rev.EndedAt == nil {
		r.asked = true
		at := r.begin.Add(askAfter)
		a := &api.Attention{Kind: "question", Title: lang.Pick("quale stile di test preferisci?", "which test style do you prefer?"),
			Detail: lang.Pick("tabellare\nun test per caso", "table-driven\none test per case"), Context: "question · 1 of 1"}
		setState(rev, api.NeedsAttention, at)
		rev.Attention = a
		m.emit(api.JournalEvent{Kind: api.JournalNeedsYou, NodeID: rev.ID, AgentType: rev.AgentType, Role: rev.Role,
			Title: rev.Title, Reason: "question", Detail: a.Detail}, st, at)
	}
	if rev != nil && r.asked && !r.answered && el >= answerAfter {
		r.answered = true
		at := r.begin.Add(answerAfter)
		setState(rev, api.Working, at)
		rev.Activity = &api.Activity{Tool: "Read", Detail: "src/auth/session.test.ts"}
		m.emit(api.JournalEvent{Kind: api.JournalAttentionCleared, NodeID: rev.ID, AgentType: rev.AgentType, Role: rev.Role,
			Title: rev.Title, Reason: "question"}, st, at)
	}
	// The coder finishes some time after the permission is settled.
	if coder != nil && !r.permAt.IsZero() && t.Sub(r.permAt) >= coderAfter {
		m.finishSub(st, coder.ID, r.permAt.Add(coderAfter), lang.Pick("Test di regressione scritto: passa.", "Regression test written: it passes."))
	}
	// The parent's own turn ends early; it keeps working for its subagents.
	if !r.stopped && el >= stopAfter {
		r.stopped = true
		root.Activity = &api.Activity{Tool: "Task", Detail: lang.Pick("subagenti al lavoro", "subagents working")}
	}
	// Everything done: the task is over.
	if r.stopped && r.doneAt.IsZero() && len(st.Nodes) == 1+len(subs()) && m.allSubsDone(st) {
		r.doneAt = t
		setState(root, api.Completed, t)
		end := t
		root.EndedAt = &end
		root.LastMessage = lang.Pick("Race corretta: il controllo del token ora avviene dopo il login. Test e review ok.", "Race fixed: the token check now happens after login. Tests and review ok.")
		m.sumSession(st)
		exact := true
		m.emit(api.JournalEvent{Kind: api.JournalTaskDone, NodeID: root.ID, AgentType: root.AgentType, Role: root.Role,
			Title: root.Title, DurationMs: t.Sub(root.StartedAt).Milliseconds(), CostUSD: st.CostUSD, CostExact: &exact}, st, t)
	}
	if !r.doneAt.IsZero() && root.State == api.Completed && t.Sub(r.doneAt) >= idleAfter {
		setState(root, api.Idle, r.doneAt.Add(idleAfter))
		for i := range st.Nodes {
			if st.Nodes[i].State == api.Completed {
				setState(&st.Nodes[i], api.Idle, t)
			}
		}
		m.dirty = true
	}
	// Tokens grow while nodes work.
	for i := range st.Nodes {
		n := &st.Nodes[i]
		if n.State == api.Working {
			k := int64(t.Sub(n.StartedAt) / time.Second)
			n.Tokens = api.Tokens{Input: 40 + k*3, Output: 300 + k*55, CacheRead: 12000 + k*2400, CacheWrite: 9000 + k*150}
			n.CostUSD, _ = rates.Cost(rates.Tariff{Model: modelID},
				rates.Tokens{Input: n.Tokens.Input, Output: n.Tokens.Output, CacheRead: n.Tokens.CacheRead, Write5m: n.Tokens.CacheWrite}, nil)
			m.dirty = true
		}
	}
	m.sumSession(st)
	st.LastActive = t
	// Next run.
	if root.State == api.Idle && t.Sub(r.doneAt.Add(idleAfter)) >= nextRunAfter {
		m.startRun(t)
	}
}

func (m *Mock) allSubsDone(st *api.SessionTree) bool {
	for _, n := range st.Nodes[1:] {
		if n.EndedAt == nil {
			return false
		}
	}
	return true
}

func (m *Mock) finishSub(st *api.SessionTree, id string, at time.Time, msg string) {
	n := m.node(st, id)
	if n == nil || n.EndedAt != nil || n.State == api.NeedsAttention {
		return
	}
	setState(n, api.Completed, at)
	end := at
	n.EndedAt, n.LastMessage = &end, msg
	exact := n.CostExact
	m.emit(api.JournalEvent{Kind: api.JournalSubagentDone, NodeID: id, AgentType: n.AgentType, Role: n.Role, Title: n.Title,
		DurationMs: at.Sub(n.StartedAt).Milliseconds(), CostUSD: n.CostUSD, CostExact: &exact}, st, at)
}

func (m *Mock) sumSession(st *api.SessionTree) {
	var t api.Tokens
	var c float64
	for _, n := range st.Nodes {
		t.Input += n.Tokens.Input
		t.Output += n.Tokens.Output
		t.CacheRead += n.Tokens.CacheRead
		t.CacheWrite += n.Tokens.CacheWrite
		c += n.CostUSD
	}
	st.Tokens, st.CostUSD = t, c
}

// emit adds a journal event (filling the session's fields) and sends it.
func (m *Mock) emit(ev api.JournalEvent, st *api.SessionTree, at time.Time) {
	m.seq++
	ev.Seq, ev.At, ev.SessionKey, ev.Harness, ev.Folder = m.seq, at, st.Key, st.Harness, st.Folder
	if ev.Kind == api.JournalTaskDone {
		ev.CostUSD = st.CostUSD
	}
	m.journal = append(m.journal, ev)
	if len(m.journal) > journalKeep {
		m.journal = m.journal[len(m.journal)-journalKeep:]
	}
	b, _ := json.Marshal(ev)
	m.send(message{event: "journal", id: strconv.FormatInt(ev.Seq, 10), data: b})
	m.dirty = true
}

func (m *Mock) broadcastPermission(p *api.PermissionRequest) {
	b, _ := json.Marshal(p)
	m.send(message{event: "permission", data: b})
	m.dirty = true
}

func (m *Mock) closePermission(p *api.PermissionRequest, state, by string, at time.Time) {
	p.State, p.DecidedBy = state, by
	m.broadcastPermission(p)
	st := m.sessions[p.SessionKey]
	if st == nil {
		return
	}
	n := m.node(st, p.NodeID)
	m.emit(api.JournalEvent{Kind: api.JournalPermissionClosed, NodeID: p.NodeID, AgentType: n.AgentType, Role: n.Role,
		Title: n.Title, Reason: state, RequestID: p.ID}, st, at)
	if state == api.PermAllowed || state == api.PermDenied {
		setState(n, api.Working, at)
		n.Activity = &api.Activity{Tool: "Bash", Detail: p.Detail}
		if state == api.PermDenied {
			n.Activity = &api.Activity{Tool: "Edit", Detail: "src/auth/session.test.ts"}
		}
		if m.run != nil && m.run.permID == p.ID {
			m.run.permAt = at
		}
	}
}

// Decide answers an open permission request, as POST /desk/v1/permissions/{id}.
func (m *Mock) Decide(id string, d api.Decision) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.perms[id]
	if p == nil {
		return http.StatusNotFound, fmt.Errorf("no permission request %s", id)
	}
	if p.State != api.PermOpen {
		return http.StatusConflict, fmt.Errorf("permission request %s is already %s", id, p.State)
	}
	by := d.By
	if by == "" {
		by = "deck"
	}
	switch d.Decision {
	case "allow":
		m.closePermission(p, api.PermAllowed, by, m.simNow)
	case "deny":
		m.closePermission(p, api.PermDenied, by, m.simNow)
	default:
		return http.StatusBadRequest, fmt.Errorf("decision must be allow or deny")
	}
	return http.StatusNoContent, nil
}

// Choose answers POST …/choice like the daemon: only the exact question that waits, an option of its
// list or a text of the person's own, once, and only in a session the deck owns (a CLI one). It
// types nothing: the question stays open until the scenario answers it, if it does.
func (m *Mock) Choose(nodeID string, c api.ChoiceRequest) api.ChoiceResult {
	m.mu.Lock()
	defer m.mu.Unlock()
	no := func(reason string) api.ChoiceResult { return api.ChoiceResult{Status: "not_sent", Reason: reason} }
	for _, st := range m.sessions {
		n := m.node(st, nodeID)
		if n == nil {
			continue
		}
		switch {
		case st.Surface != api.SurfaceCLI:
			return no("the deck can't press keys there: answer in the tool")
		case n.State != api.NeedsAttention || n.Attention == nil || n.Attention.Kind != "question":
			return no("this agent is not asking a question now")
		case n.Attention.Title != c.Question:
			return no("the question changed: look at it again")
		case n.Attention.Detail != c.Detail:
			return no("the options changed: look at them again")
		case c.Text != "" && strings.TrimSpace(c.Text) == "":
			return no("the text is empty")
		case c.Text == "" && (c.Option < 1 || c.Option > 9 || c.Option > len(strings.Split(strings.TrimSpace(n.Attention.Detail), "\n"))):
			return no("that option is not in the list")
		case m.answered[nodeID] == n.Attention:
			return no("an answer to this question was already sent: look at the terminal")
		}
		if m.answered == nil {
			m.answered = map[string]*api.Attention{}
		}
		m.answered[nodeID] = n.Attention
		return api.ChoiceResult{Status: "sent"}
	}
	return no("unknown node")
}

// hooksState is the state of one tool's hooks: with HooksMissing, "missing"
// until the mock's install ran for it.
func (m *Mock) hooksState(tool, installed string) string {
	if m.HooksMissing && !m.hooksDone[tool] {
		return "missing"
	}
	if tool == api.HarnessClaude && !m.hooksDone[tool] {
		switch m.BrokenHooks {
		case "partial", "refused":
			return "partial"
		case "moved":
			return "outdated"
		case "unreadable":
			return "missing"
		}
	}
	return installed
}

// BrokenHooksKinds are the values of BrokenHooks: some events only; an agentctl
// that is gone; a settings file that isn't JSON; a repair that fails.
var BrokenHooksKinds = []string{"partial", "moved", "unreadable", "refused"}

// diagnosis is the mock's GET /desk/v1/diagnosis: made up, like its hooks.
func (m *Mock) diagnosis() api.Diagnosis {
	m.mu.Lock()
	defer m.mu.Unlock()
	claude := api.HooksCheck{Harness: api.HarnessClaude, File: "~/.claude/settings.json", Status: m.hooksState(api.HarnessClaude, "installed")}
	claude.Repairable = claude.Status != "installed"
	if claude.Repairable {
		switch m.BrokenHooks {
		case "partial", "refused":
			claude.Missing = []string{"PermissionRequest", "Stop"}
		case "moved":
			claude.MissingProgram = "/old/place/agentctl"
		case "unreadable":
			claude.Status, claude.Repairable = api.HooksUnreadable, false
			claude.Reason = "~/.claude/settings.json: invalid character '}' looking for beginning of value"
		}
	}
	d := api.Diagnosis{Agentctl: "/usr/local/bin/agentctl", ClaudeTested: desk.ClaudeTested(), Hooks: []api.HooksCheck{claude},
		Claude: api.ClaudeCheck{Found: true, Path: "/usr/local/bin/claude", Version: m.claudeVersion(), VersionTested: desk.VersionTested(m.claudeVersion())}}
	if !m.NoCodex {
		codex := m.hooksState(api.HarnessCodex, "untrusted")
		d.Hooks = append(d.Hooks, api.HooksCheck{Harness: api.HarnessCodex, File: "~/.codex/hooks.json", Status: codex, Repairable: codex == "missing"})
	}
	return d
}

// installHooks is the mock's POST /hooks/v1/install and /uninstall. It
// changes nothing on disk: File is a made-up path and Diff an example.
func (m *Mock) installHooks(tool string, install, dryRun bool) (int, any) {
	if tool != api.HarnessClaude && tool != api.HarnessCodex {
		return http.StatusBadRequest, map[string]string{"error": `body must be {"tool": "claude"|"codex", "dryRun": bool}`}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	file := "~/.claude/settings.json"
	if tool == api.HarnessCodex {
		file = "~/.codex/hooks.json"
	}
	if tool == api.HarnessClaude && install && !m.hooksDone[tool] &&
		(m.BrokenHooks == "unreadable" || m.BrokenHooks == "refused" && !dryRun) {
		return http.StatusInternalServerError, map[string]string{"error": lang.Pick("il finto daemon non può scrivere "+file, "the fake daemon can't write "+file)}
	}
	was := m.hooksState(tool, "installed") == "installed" || m.hooksState(tool, "untrusted") == "untrusted"
	ch := map[string]any{"tool": tool, "file": file, "changed": was != install}
	if ch["changed"] == true {
		sign := "+"
		if !install {
			sign = "-"
		}
		ch["diff"] = sign + `  "hooks": { "SessionStart": [ … ] }  (esempio del finto daemon)`
		if !dryRun {
			if m.hooksDone == nil {
				m.hooksDone = map[string]bool{}
			}
			m.hooksDone[tool] = install
			ch["written"] = true
			ch["backup"] = file + ".bak-esempio"
		}
	}
	m.dirty = true
	return http.StatusOK, ch
}

// Tree is the whole state now.
func (m *Mock) Tree() api.Tree {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.tree()
}

func (m *Mock) tree() api.Tree {
	t := api.Tree{Server: api.Server{Version: "mock", APIVersion: api.Version, Time: m.simNow,
		HooksClaude: m.hooksState(api.HarnessClaude, "installed"), HooksCodex: m.hooksState(api.HarnessCodex, "untrusted"),
		ClaudeTested: desk.ClaudeTested(),
		Agents:       []api.AgentInfo{{Harness: api.HarnessClaude, Found: true, Version: m.claudeVersion(), VersionTested: desk.VersionTested(m.claudeVersion())}, {Harness: api.HarnessCodex, Found: !m.NoCodex}}}, JournalSeq: m.seq, Sessions: []api.SessionTree{}, Permissions: []api.PermissionRequest{},
		PendingRuns: []api.PendingRun{}}
	if m.SilentRun {
		t.PendingRuns = append(t.PendingRuns, api.PendingRun{ID: "0123456789abcdef", Program: "claude",
			Cwd: "/home/user/dev/nuova-cartella", Folder: "nuova-cartella", Since: m.simNow.Add(-SilentFor)})
	}
	keys := m.order
	if len(m.extra) > 0 {
		keys = append(append([]string(nil), m.extra...), keys...)
	}
	for _, k := range keys {
		st := *m.sessions[k]
		if m.hooksState(st.Harness, "installed") == "missing" {
			continue // as with the real daemon: no hooks, no session
		}
		st.Nodes = append([]api.Node(nil), st.Nodes...)
		st.Tracking, st.Capabilities = api.TrackingHooks, capabilitiesOf(st.Session)
		t.Sessions = append(t.Sessions, st)
	}
	for _, p := range m.perms {
		if p.State == api.PermOpen && m.hooksState(p.Harness, "installed") != "missing" {
			t.Permissions = append(t.Permissions, *p)
		}
	}
	sort.Slice(t.Permissions, func(i, j int) bool { return t.Permissions[i].CreatedAt.Before(t.Permissions[j].CreatedAt) })
	return t
}

// History is GET /desk/v1/history: the journal events in memory, filtered
// (api.HistoryQuery). The mock's journal starts with the mock.
func (m *Mock) History(q api.HistoryQuery) api.History {
	m.mu.Lock()
	kept := append([]api.JournalEvent(nil), m.journal...)
	last := m.seq
	m.mu.Unlock()
	return q.Build(kept, last, m.start)
}

// JournalAfter is every kept journal event with a seq above after.
func (m *Mock) JournalAfter(after int64) []api.JournalEvent {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.JournalEvent
	for _, e := range m.journal {
		if e.Seq > after {
			out = append(out, e)
		}
	}
	return out
}

// ---- SSE fan-out -------------------------------------------------------------

func (m *Mock) send(msg message) {
	for c := range m.subs {
		select {
		case c <- msg:
		default: // too slow: drop it, it reconnects
			delete(m.subs, c)
			close(c)
		}
	}
}

func (m *Mock) subscribe() (chan message, func()) {
	c := make(chan message, 256)
	m.mu.Lock()
	m.subs[c] = true
	m.mu.Unlock()
	return c, func() {
		m.mu.Lock()
		if m.subs[c] {
			delete(m.subs, c)
			close(c)
		}
		m.mu.Unlock()
	}
}

// flushTree sends the tree to every subscriber when it changed.
func (m *Mock) flushTree() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.dirty {
		return
	}
	m.dirty = false
	b, _ := json.Marshal(m.tree())
	m.send(message{event: "tree", data: b})
}

// Run advances the scenario and pushes tree events until stop is closed.
func (m *Mock) Run(stop <-chan struct{}) {
	t := time.NewTicker(150 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case now := <-t.C:
			m.Step(now)
			m.flushTree()
		}
	}
}
