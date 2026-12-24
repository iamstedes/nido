package desk

import (
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/secrets"
	"github.com/iamstedes/nido/backend/internal/desk/wording"
)

// A session that closes right after an error (`claude -p` with a wrong model
// closes 20 ms later) keeps the reason until the person has read it. It stays
// closed: only the tree carries the error, on its main agent, and no state
// asks for anything. Nothing is on disk.
//
// It leaves unread when a newer one takes its place (maxClosedErrors) or, like
// any quiet session, after Config.QuietDropHours. The journal still has it.

// maxClosedErrors is how many closed sessions wait for their error to be
// read: a script failing in a loop must not fill the list.
const maxClosedErrors = 5

// lateFailureWithin is how long after its end a session's error may arrive:
// Claude Code doesn't wait for the StopFailure hook before it runs SessionEnd.
const lateFailureWithin = 5 * time.Second

// failedTurn is what a StopFailure shows.
func failedTurn(s *session, ev Event) api.Attention {
	return api.Attention{Kind: "error", Title: "the turn failed",
		Detail: wording.Clip(secrets.String(ev.failure()), 1000), Context: contextOf(ev.Harness, s.Cwd)}
}

// lateFailure takes the error its session's end overtook. Call with mu held.
func (d *Desk) lateFailure(s *session, ev Event, now time.Time) {
	if s.closedError != nil || now.Sub(s.endedAt) > lateFailureWithin {
		return
	}
	a := failedTurn(s, ev)
	s.closedError = &a
	d.emit(s, s.root(), api.JournalEvent{Kind: api.JournalNeedsYou, Reason: a.Kind, Detail: a.Detail}, now)
	d.capClosedErrors()
}

// unreadError is the error an open session shows and the person hasn't seen.
func (s *session) unreadError() *api.Attention {
	a := s.root().Attention
	if a == nil || a.Kind != "error" || a == s.readError {
		return nil
	}
	return a
}

// errorSeen: the person looked at the session. Call with mu held.
func (d *Desk) errorSeen(s *session) {
	if a := s.unreadError(); a != nil {
		s.readError = a
	}
	if s.closedError == nil {
		return
	}
	// It leaves as if it had ended now, not under the eyes of who opened it.
	s.closedError, s.endedAt = nil, d.now()
	d.dirty = true
}

// capClosedErrors drops the oldest unread ones over the cap. Call with mu held.
func (d *Desk) capClosedErrors() {
	for {
		var oldest *session
		n := 0
		for _, s := range d.sessions {
			if s.closedError == nil {
				continue
			}
			n++
			if oldest == nil || s.endedAt.Before(oldest.endedAt) {
				oldest = s
			}
		}
		if n <= maxClosedErrors {
			return
		}
		d.drop(oldest)
	}
}
