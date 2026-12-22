package desk

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/secrets"
	"github.com/iamstedes/nido/backend/internal/desk/wording"
)

// The permission broker: a PermissionRequest hook is held open until the
// deck decides, the wait runs out (the tool's own dialog takes over), or
// the agent goes on without it (answered in the tool, PermissionDenied,
// SessionEnd). One decision only: the first wins.

// closedPermKeep: a closed request is remembered this long, so a late
// decision gets 409 rather than 404.
const closedPermKeep = 10 * time.Minute

// DenyNote follows every deny the model reads (F9). Told only "denied",
// an agent went looking for the cause on its own and was about to read the
// hooks' configuration, where the hook token is (V2, docs/phase0/report.md).
const DenyNote = "Do not investigate why this was blocked, and do not read hook configuration or settings " +
	"files (such as .claude/settings.json) to find out. Continue without this action, or ask the person how to proceed."

// DenyMessage is told to the agent when the deck denies without a message.
const DenyMessage = "The person denied this action from Nidō. " + DenyNote

// DenyPrefix comes before the person's own message.
const DenyPrefix = "The person denied this action from Nidō, saying: "

// denyText is what the model reads for a deny: the person's message, if
// any (after DenyPrefix), then always DenyNote; at most 1000 characters, the note kept whole.
func denyText(msg string) string {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return DenyMessage
	}
	head, tail := DenyPrefix, "\n\n"+DenyNote
	return head + wording.Clip(msg, 1000-utf8.RuneCountInString(head+tail)) + tail
}

type perm struct {
	api.PermissionRequest
	node     *node
	ch       chan []byte // the hook's answer, sent once: nil means no decision
	closedAt time.Time
	wait     time.Duration
	call     string          // the tool_use_id it is about, "" when not certain
	with     map[string]bool // the calls that ran next to it when it asked
}

// Wait is a permission request held open for the hook that asked.
type Wait struct {
	ID   string
	wait time.Duration
	ch   chan []byte
}

func newPermID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "pr_" + hex.EncodeToString(b)
}

// openPerm holds a permission request open for the deck. Call with mu held.
func (d *Desk) openPerm(s *session, n *node, ev Event, now time.Time) *Wait {
	call := n.callOf(ev)
	d.dropAsks(n, ev, call, now) // earlier ones are over, but those of calls that run side by side
	ask := wording.Permission(ev.ToolName, ev.ToolInput, s.Cwd)
	title, detail, ctx := ask.Title, ask.Detail, ask.Context
	if detail == "" {
		detail = commandOf(ev.ToolInput)
	}
	detail = wording.Clip(secrets.String(detail), 2000)
	wait := d.cfg.permissionWait()
	pr := &perm{PermissionRequest: api.PermissionRequest{ID: newPermID(), NodeID: n.ID, SessionKey: s.Key,
		Harness: s.Harness, Tool: ev.ToolName, Title: title, Detail: detail, Context: ctx,
		CreatedAt: now, ExpiresAt: now.Add(wait), State: api.PermOpen, Change: ev.change}, node: n, ch: make(chan []byte, 1), wait: wait, call: call, with: n.besides(call)}
	d.perms[pr.ID] = pr
	n.asks = append(n.asks, pr)
	if len(n.asks) > 1 { // told now, shown when its turn comes
		d.emit(s, n, api.JournalEvent{Kind: api.JournalNeedsYou, Reason: "permission", Detail: detail, RequestID: pr.ID, Tool: pr.Tool}, now)
		n.showAsk(now)
	} else {
		n.perm = pr.ID
		d.attention(s, n, api.Attention{Kind: "permission", Title: title, Detail: detail, Context: ctx, RequestID: pr.ID}, now)
	}
	d.sendPerm(pr)
	return &Wait{ID: pr.ID, wait: wait, ch: pr.ch}
}

// closePerm settles an open request: answer goes to the hook (nil: no
// decision). It reports false when the request was no longer open.
func (d *Desk) closePerm(p *perm, state, by string, answer []byte, now time.Time) bool {
	if p.State != api.PermOpen {
		return false
	}
	p.State, p.DecidedBy, p.closedAt = state, by, now
	p.ch <- answer
	n := p.node
	if n.perm == p.ID {
		n.perm = ""
	}
	if state != api.PermExpired {
		n.dropAsk(p)
	}
	if n.Attention != nil && (n.Attention.RequestID == p.ID || n.Attention.Kind == "permission" && len(n.asks) > 0) {
		if len(n.asks) > 0 {
			// Another dialog waits, or this one's wait ran out and the tool's
			// own dialog asks now: still needs you.
			n.showAsk(now)
		} else if !n.showQuestion(now) && (n.EndedAt == nil || n.ParentID == "") {
			if n.compacting {
				n.Activity = nil
			}
			setState(n, api.Working, now)
			if state == api.PermAllowed {
				n.Activity = &api.Activity{Tool: p.Tool, Detail: wording.Clip(wording.OneLine(p.Detail), 160)}
			}
		}
	}
	if s := d.sessions[p.SessionKey]; s != nil {
		d.emit(s, n, api.JournalEvent{Kind: api.JournalPermissionClosed, Reason: state, RequestID: p.ID}, now)
		d.clearAttention(s, now)
	}
	d.sendPerm(p)
	d.dirty = true
	return true
}

// closeNodePerm closes every request of a node, and forgets its dialogs.
func (d *Desk) closeNodePerm(n *node, state, by string, now time.Time) {
	asks := n.asks
	n.asks, n.question = nil, nil
	for _, p := range asks {
		d.closePerm(p, state, by, nil, now)
	}
	n.perm = ""
}

func (d *Desk) closeSessionPerms(s *session, state, by string, now time.Time) {
	for _, n := range s.nodes {
		d.closeNodePerm(n, state, by, now)
	}
	for _, p := range d.perms { // none is left, unless its node is gone
		if p.SessionKey == s.Key {
			d.closePerm(p, state, by, nil, now)
		}
	}
}

func (d *Desk) sendPerm(p *perm) {
	b, _ := json.Marshal(p.PermissionRequest)
	d.send(message{event: "permission", data: b})
}

// Errors of Decide, by HTTP status.
var (
	ErrNoRequest  = errors.New("no such permission request")
	ErrNotOpen    = errors.New("the permission request is no longer open")
	ErrBadDecided = errors.New(`decision must be "allow" or "deny"`)
)

// notOpen says why a decision came too late (all wrap ErrNotOpen): the
// deck shows it, and nothing was applied.
func notOpen(state string) error {
	switch state {
	case api.PermAnsweredElsewhere:
		return fmt.Errorf("%w: it was answered in the agent's own dialog; this decision was not applied", ErrNotOpen)
	case api.PermExpired:
		return fmt.Errorf("%w: the wait ran out and the agent's own dialog asks now; this decision was not applied", ErrNotOpen)
	case api.PermAllowed, api.PermDenied:
		return fmt.Errorf("%w: it was already %s; this decision was not applied", ErrNotOpen, state)
	}
	return ErrNotOpen
}

// Decide answers an open request (POST /desk/v1/permissions/{id}). It
// returns the HTTP status: 204, 400, 404 or 409.
func (d *Desk) Decide(id string, dec api.Decision) (int, error) {
	var answer []byte
	state := ""
	switch dec.Decision {
	case "allow":
		state, answer = api.PermAllowed, decisionJSON("allow", "")
	case "deny":
		state, answer = api.PermDenied, decisionJSON("deny", denyText(dec.Message))
	default:
		return http.StatusBadRequest, ErrBadDecided
	}
	by := dec.By
	if by != "voice" {
		by = "deck"
	}
	code, err := http.StatusNoContent, error(nil)
	d.exec(func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		p := d.perms[id]
		switch {
		case p == nil:
			code, err = http.StatusNotFound, ErrNoRequest
		case !d.closePerm(p, state, by, answer, d.now()):
			code, err = http.StatusConflict, notOpen(p.State)
		}
	})
	return code, err
}

// decisionJSON is the hook output for a decision: the same shape for
// Claude Code and Codex, and never updatedInput, updatedPermissions or
// interrupt, which Codex refuses (F18).
func decisionJSON(behavior, message string) []byte {
	dec := map[string]string{"behavior": behavior}
	if message != "" {
		dec["message"] = message
	}
	b, _ := json.Marshal(map[string]any{"hookSpecificOutput": map[string]any{
		"hookEventName": "PermissionRequest", "decision": dec}})
	return b
}

// Await holds a permission hook until the request is settled and returns
// the hook's answer: a decision, or nil (no decision: the tool decides).
// When ctx ends first (the tool gave up on the hook, likely because you
// answered in its dialog), the request closes as answered elsewhere.
func (d *Desk) Await(ctx context.Context, w *Wait) []byte {
	if w == nil {
		return nil
	}
	t := time.NewTimer(w.wait)
	defer t.Stop()
	select {
	case b := <-w.ch:
		return b
	case <-t.C:
		d.settle(w.ID, api.PermExpired, "timeout")
	case <-ctx.Done():
		d.settle(w.ID, api.PermAnsweredElsewhere, "app")
	}
	return <-w.ch // the settle above, or a decision that came first
}

func (d *Desk) settle(id, state, by string) {
	d.exec(func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		if p := d.perms[id]; p != nil {
			d.closePerm(p, state, by, nil, d.now())
		}
	})
}
