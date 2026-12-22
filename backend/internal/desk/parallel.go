package desk

import (
	"crypto/sha256"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// Tool calls of one message run at once: their hooks interleave, and what one
// call does says nothing of the dialog another one opened. A dialog taken for
// closed is dangerous: text typed into the terminal would answer it. So each
// node knows its calls in flight and its permission dialogs (asks), and a dialog
// is over only when its own call ended, or the agent went on without it.

// maxCalls bounds the calls kept per node: a denied call never reports its end.
const maxCalls = 64

// toolCall is a call whose PreToolUse came and whose end didn't.
type toolCall struct {
	id, tool string
	hash     [sha256.Size]byte
	hashed   bool
}

func (n *node) startCall(ev Event) {
	if ev.ToolUseID == "" {
		return
	}
	if n.lastEnded == ev.ToolUseID {
		n.lastEnded = ""
	}
	for _, c := range n.calls {
		if c.id == ev.ToolUseID {
			return // told by two hooks
		}
	}
	h, ok := callHash(ev.ToolName, ev.ToolInput)
	n.calls = append(n.calls, toolCall{id: ev.ToolUseID, tool: ev.ToolName, hash: h, hashed: ok})
	if len(n.calls) > maxCalls {
		n.calls = append([]toolCall(nil), n.calls[len(n.calls)-maxCalls:]...)
	}
}

// endCall forgets a call that ended. It reports false when its end was
// already told (the same hook in two settings files).
func (n *node) endCall(id string) bool {
	if id == "" {
		return true
	}
	if id == n.lastEnded {
		return false
	}
	n.lastEnded = id
	for i, c := range n.calls {
		if c.id == id {
			n.calls = append(n.calls[:i:i], n.calls[i+1:]...)
			break
		}
	}
	return true
}

// callOf is the call a PermissionRequest is about ("" when not certain): the
// payload has no tool_use_id, so the latest with the same input, else (a hook
// changed the input) the latest of the same tool; never one that already asks.
func (n *node) callOf(ev Event) string {
	asks := map[string]bool{}
	for _, p := range n.asks {
		asks[p.call] = true
	}
	h, ok := callHash(ev.ToolName, ev.ToolInput)
	exact := false
	for i := len(n.calls) - 1; ok && i >= 0; i-- {
		if c := n.calls[i]; c.hashed && c.hash == h {
			if exact = true; !asks[c.id] {
				return c.id
			}
		}
	}
	for i := len(n.calls) - 1; !exact && i >= 0; i-- {
		if c := n.calls[i]; c.tool == ev.ToolName && !asks[c.id] {
			return c.id
		}
	}
	return ""
}

// besides is the calls in flight but call: they run next to it.
func (n *node) besides(call string) map[string]bool {
	out := map[string]bool{}
	for _, c := range n.calls {
		if c.id != call {
			out[c.id] = true
		}
	}
	return out
}

// dialogOpen reports whether the dialog of call, opened while the calls in
// with ran, is still open after a hook of call other: true when other ran next
// to it, or when the transcript shows call without a result (other started later,
// but in the same message). Any doubt is "over": the agent went on.
func dialogOpen(ev Event, call string, with map[string]bool, other string) bool {
	return call != "" && other != "" && call != other && (with[other] || ev.openCalls[call])
}

// readDialogs looks in the transcript for the calls of ev's node that wait
// in a dialog: which have no result yet. Within exec, without mu (it reads a file).
func (d *Desk) readDialogs(ev *Event) {
	switch ev.Name {
	case "PreToolUse", "PostToolUse", "PostToolUseFailure", "PermissionDenied", "PermissionRequest":
	default:
		return
	}
	s := d.sessions[ev.SessionKey()]
	if s == nil {
		return
	}
	n := s.root()
	if ev.FromSubagent() {
		n = s.byID[s.Key+"/"+ev.AgentID]
	}
	if n == nil {
		return
	}
	var calls []string
	for _, p := range n.asks {
		calls = append(calls, p.call)
	}
	if n.question != nil {
		calls = append(calls, n.askID)
	}
	for _, id := range calls {
		if id == "" || id == ev.ToolUseID {
			continue
		}
		if asked, closed := questionInLog(n.transcript, id); asked && !closed {
			if ev.openCalls == nil {
				ev.openCalls = map[string]bool{}
			}
			ev.openCalls[id] = true
		}
	}
}

// toolHook settles node n's dialogs after a hook of a tool call. It reports
// true when one is still open: the node goes on waiting for you.
func (d *Desk) toolHook(n *node, ev Event, now time.Time) bool {
	if n.question != nil && !dialogOpen(ev, n.askID, n.askWith, ev.ToolUseID) {
		n.question = nil
	}
	d.dropAsks(n, ev, ev.ToolUseID, now)
	if len(n.asks) > 0 {
		n.showAsk(now)
		return true
	}
	if n.question != nil && n.Attention != nil && n.Attention.Kind == "question" {
		return true
	}
	// The last permission may have been an expired one, which closes nothing.
	return n.showQuestion(now)
}

// showQuestion makes the node show its open question again, when no
// permission covers it any more. It reports false when there is none, or its
// answer was already sent.
func (n *node) showQuestion(now time.Time) bool {
	if n.question == nil || n.answered {
		return false
	}
	setState(n, api.NeedsAttention, now)
	n.Attention = n.question
	return true
}

// dropAsks closes the permission dialogs of n that are over once call other
// has told something.
func (d *Desk) dropAsks(n *node, ev Event, other string, now time.Time) {
	var over []*perm
	for _, p := range n.asks {
		if !dialogOpen(ev, p.call, p.with, other) {
			over = append(over, p)
		}
	}
	for _, p := range over {
		n.dropAsk(p) // an expired one is only forgotten
		d.closePerm(p, api.PermAnsweredElsewhere, "app", nil, now)
	}
}

func (n *node) dropAsk(p *perm) {
	for i, x := range n.asks {
		if x == p {
			n.asks = append(n.asks[:i:i], n.asks[i+1:]...)
			return
		}
	}
}

// showAsk makes the node show the oldest dialog the deck can answer, else
// the oldest one left in the tool. Call it with asks not empty.
func (n *node) showAsk(now time.Time) {
	p := n.asks[0]
	for _, x := range n.asks {
		if x.State == api.PermOpen {
			p = x
			break
		}
	}
	a := api.Attention{Kind: "permission", Title: p.Title, Detail: p.Detail, Context: p.Context}
	n.perm = ""
	if p.State == api.PermOpen {
		n.perm, a.RequestID = p.ID, p.ID
	}
	setState(n, api.NeedsAttention, now)
	n.Attention = &a
}

// inBackground: the subagent, or one above it, runs in the background, so it
// outlives its session's turn.
func (s *session) inBackground(n *node) bool {
	for i := 0; n != nil && n.ParentID != "" && i <= len(s.nodes); i++ {
		if n.background {
			return true
		}
		n = s.byID[n.ParentID]
	}
	return false
}

// openInBackground: a subagent at work outlives the turn. Only Claude says
// which ones do; for any other tool each may.
func (s *session) openInBackground() bool {
	for _, c := range s.nodes[1:] {
		if c.EndedAt == nil && (s.Harness != api.HarnessClaude || s.inBackground(c)) {
			return true
		}
	}
	return false
}

// endForeground ends the subagents that cannot outlive the turn: Esc stops
// them and no hook says so (M14). One that works on after all is back with its
// next hook.
func (d *Desk) endForeground(s *session, now time.Time) {
	if s.Harness != api.HarnessClaude {
		return
	}
	for _, c := range s.nodes[1:] {
		if c.EndedAt == nil && !s.inBackground(c) {
			d.closeNodePerm(c, api.PermAnsweredElsewhere, "app", now)
			c.calls = nil
			setState(c, api.Idle, now)
			endNode(c, now)
		}
	}
}
