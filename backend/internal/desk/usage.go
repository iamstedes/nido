package desk

import (
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/claudelog"
	"github.com/iamstedes/nido/backend/internal/desk/codexlog"
	"github.com/iamstedes/nido/backend/internal/desk/rates"
	"github.com/iamstedes/nido/backend/internal/desk/wording"
)

// Usage per node, from transcripts. A Claude subagent's usage is only in
// its own subagents/agent-<id>.jsonl, never in the main transcript (F5):
// each node reads its own file, and the session's cost is the parent plus
// every subagent. A reader only takes what was appended since its last read.
//
// Reading happens inside exec (one state change at a time) but outside mu,
// so the tree stays readable while a long transcript is read.

// usage is what one node's transcript said so far.
type usage struct {
	path   string
	claude *claudelog.Reader // one of the two
	codex  *codexlog.Reader

	tokens  api.Tokens
	cost    float64
	exact   bool
	model   string
	title   string // the session's name (a Claude main transcript only)
	version string // the Claude Code version in the transcript ("" when it has none)
}

func newUsage(harness, path string) *usage {
	u := &usage{path: path, exact: true} // nothing used yet: 0 is exact
	if harness == api.HarnessCodex {
		u.codex = &codexlog.Reader{Path: path}
	} else {
		u.claude = &claudelog.Reader{Path: path}
	}
	return u
}

// tail reads what was appended to the transcript since the last call.
func (u *usage) tail(prices map[string]rates.Price) {
	used := map[rates.Tariff]rates.Tokens{}
	if u.codex != nil {
		if !u.codex.Read() {
			return
		}
		u.model = u.codex.Model
		if u.codex.Used != (rates.Tokens{}) {
			used[rates.Tariff{Model: u.model}] = u.codex.Used
		}
	} else {
		if !u.claude.Read() {
			return
		}
		used = u.claude.Used
		u.model, u.title, u.version = u.claude.Model, u.claude.Title(), u.claude.Version
	}
	var sum rates.Tokens
	u.cost, u.exact = 0, true
	for tariff, t := range used { // each model has its own price
		usd, known := rates.Cost(tariff, t, prices)
		u.cost += usd
		u.exact = u.exact && known
		sum = sum.Plus(t)
	}
	u.tokens = api.Tokens{Input: sum.Input, Output: sum.Output, CacheRead: sum.CacheRead, CacheWrite: sum.Write5m + sum.Write1h}
}

// lateUsage: a node that stopped is still read this long. The last reply's
// usage can reach the transcript after the Stop hook (V3, seen in the CLI
// after a command in the background).
const lateUsage = 15 * time.Second

// reader is a node's reader, made for its transcript (nil when it has none).
// Call within exec.
func (d *Desk) reader(harness string, n *node) *usage {
	if n == nil || n.transcript == "" {
		return nil
	}
	u := d.usage[n.ID]
	if u == nil || u.path != n.transcript {
		u = newUsage(harness, n.transcript)
		d.usage[n.ID] = u
	}
	return u
}

// preUsage reads, before an event is applied, the transcripts it closes:
// a subagent's at SubagentStop (its final cost goes in subagent_done), the
// parent's at Stop. Called within exec, without mu: only exec changes the
// tree, so reading it here is safe.
func (d *Desk) preUsage(ev Event) {
	s := d.sessions[ev.SessionKey()]
	if s == nil {
		return
	}
	var n *node
	switch ev.Name {
	case "SubagentStop":
		n = s.byID[s.Key+"/"+ev.AgentID]
		if n != nil && ev.AgentTranscriptPath != "" && n.transcript != ev.AgentTranscriptPath {
			d.mu.Lock()
			n.transcript = ev.AgentTranscriptPath
			d.mu.Unlock()
		}
	case "Stop":
		n = s.root()
	default:
		return
	}
	if u := d.reader(s.Harness, n); u != nil {
		u.tail(d.prices)
	}
}

// applyUsage copies a node's latest read into it. Call with mu held.
func (d *Desk) applyUsage(n *node) {
	u := d.usage[n.ID]
	if u == nil {
		return
	}
	if u.tokens != n.Tokens || u.cost != n.CostUSD || u.exact != n.CostExact {
		n.Tokens, n.CostUSD, n.CostExact = u.tokens, u.cost, u.exact
		d.dirty = true
	}
	if u.model != "" && u.model != n.Model {
		n.Model, d.dirty = u.model, true
	}
	if n.ParentID == "" && u.version != "" {
		if s := d.sessions[n.SessionKey]; s != nil && s.Harness == api.HarnessClaude && s.AgentVersion != u.version {
			s.AgentVersion, s.VersionTested = u.version, VersionTested(u.version)
			d.dirty = true
		}
	}
	if n.ParentID == "" && u.title != "" {
		if s := d.sessions[n.SessionKey]; s != nil && s.Title != wording.Clip(u.title, 200) {
			s.Title, d.dirty = wording.Clip(u.title, 200), true
		}
	}
}

// tailWorking reads the transcripts of every node at work (and of nodes
// never read yet, or that stopped less than lateUsage ago), every couple of
// seconds.
func (d *Desk) tailWorking() {
	d.exec(func() {
		type job struct {
			n *node
			u *usage
		}
		var jobs []job
		d.mu.Lock()
		now := d.now()
		for _, s := range d.sessions {
			for _, n := range s.nodes {
				_, read := d.usage[n.ID]
				busy := n.State == api.Working || n.State == api.NeedsAttention || now.Sub(n.StateSince) < lateUsage
				if n.transcript == "" || read && !busy {
					continue
				}
				if u := d.reader(s.Harness, n); u != nil {
					jobs = append(jobs, job{n, u})
				}
			}
		}
		d.mu.Unlock()
		for _, j := range jobs {
			j.u.tail(d.prices)
		}
		d.mu.Lock()
		for _, j := range jobs {
			d.applyUsage(j.n)
		}
		d.mu.Unlock()
	})
}

// readTurn is where a Claude turn stands, off the end of its transcript
// (tests replace it).
var readTurn = claudelog.ReadTurn

// settleTurns ends Claude turns the hooks never ended, from the main
// transcript: a turn interrupted with Esc
// (or the app's stop button) runs no hook at all (M14), and a Stop can be
// lost. A parent still working (or waiting on a prompt) with nothing to
// wait for, quiet for claudelog.Settle, whose transcript shows the turn
// over after its state began, turns idle, with its foreground subagents (Esc
// stops them too). Without a transcript to read (the
// app deletes it with the session, M18), or with one that never says the
// turn ended (W4), it turns idle after blindSettleAfter without an event
// or a new line (not while a tool call runs). No task_done either way: an interrupt is no finished
// task.
func (d *Desk) settleTurns(now time.Time) {
	d.exec(func() {
		type job struct {
			s    *session
			path string
		}
		var jobs []job
		d.mu.Lock()
		for _, s := range d.sessions {
			root := s.root()
			waiting := root.State == api.NeedsAttention && root.Attention != nil && root.Attention.Kind != "error"
			if s.Harness != api.HarnessClaude || s.turnOver || root.compacting ||
				root.State != api.Working && !waiting || s.openInBackground() || now.Sub(s.lastEvent) < claudelog.Settle {
				continue
			}
			if root.transcript == "" {
				if s.openChildren() == 0 && now.Sub(s.lastEvent) >= blindSettleAfter {
					d.settleIdle(s, now)
				}
				continue
			}
			jobs = append(jobs, job{s, root.transcript})
		}
		d.mu.Unlock()
		for _, j := range jobs {
			t, ok := readTurn(j.path)
			d.mu.Lock()
			root := j.s.root()
			live := d.sessions[j.s.Key] == j.s && !j.s.turnOver &&
				(root.State == api.Working || root.State == api.NeedsAttention)
			switch {
			case !live:
			case !(ok && t.Over) && j.s.openChildren() > 0: // it waits for them
			case !ok:
				if now.Sub(j.s.lastEvent) >= blindSettleAfter {
					d.settleIdle(j.s, now)
				}
			case !t.Over:
				// No line says the turn ended (W4: after Esc the CLI on
				// Windows left only an api-request line). Nothing written and
				// no event for blindSettleAfter: idle, unless a tool call is
				// still running (a build writes nothing until it ends).
				if !t.InTool && now.Sub(j.s.lastEvent) >= blindSettleAfter && now.Sub(t.At) >= blindSettleAfter {
					d.settleIdle(j.s, now)
				}
			case now.Sub(t.At) < claudelog.Settle:
			// The turn that ended must be this one, not the one before the
			// prompt (a few seconds' slack: the hook and the line race).
			case t.At.After(root.StateSince.Add(-5 * time.Second)):
				d.settleIdle(j.s, now)
			}
			d.mu.Unlock()
		}
	})
}

// blindSettleAfter: a Claude turn with no transcript to read, and no event
// for this long, is taken as interrupted. Long on purpose: a single tool
// call (a build, a test run) sends nothing until it ends.
const blindSettleAfter = 20 * time.Minute

// settleIdle ends a turn that stopped without a hook: idle, no task_done.
// Call with mu held.
func (d *Desk) settleIdle(s *session, now time.Time) {
	d.closeSessionPerms(s, api.PermAnsweredElsewhere, "app", now)
	d.endForeground(s, now)
	s.turnOver = true
	root := s.root()
	setState(root, api.Idle, now)
	endNode(root, now)
	d.clearAttention(s, now)
	d.dirty = true
}
