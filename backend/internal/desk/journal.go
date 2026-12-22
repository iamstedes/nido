package desk

import (
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// JournalKeep is how many journal events the daemon keeps for clients that
// resume with Last-Event-ID.
const JournalKeep = 500

// dedupWindow: the same needs_you (node, reason, detail) twice within it is
// one event, however many hooks report it.
const dedupWindow = 10 * time.Second

// journal is a ring of the latest events, with a seq that only grows.
type journal struct {
	seq    int64
	events []api.JournalEvent // oldest first, at most JournalKeep
	recent map[string]time.Time
}

// add stamps ev with the next seq and keeps it. It reports false (and keeps
// nothing) for a duplicate needs_you.
func (j *journal) add(ev api.JournalEvent) (api.JournalEvent, bool) {
	if ev.Kind == api.JournalNeedsYou {
		key := ev.NodeID + "\x00" + ev.Reason + "\x00" + ev.Detail + "\x00" + ev.RequestID
		if j.recent == nil {
			j.recent = map[string]time.Time{}
		}
		if at, ok := j.recent[key]; ok && ev.At.Sub(at) < dedupWindow && ev.RequestID == "" {
			return ev, false
		}
		j.recent[key] = ev.At
		for k, at := range j.recent {
			if ev.At.Sub(at) > dedupWindow {
				delete(j.recent, k)
			}
		}
	}
	j.seq++
	ev.Seq = j.seq
	j.events = append(j.events, ev)
	if len(j.events) > JournalKeep {
		j.events = append([]api.JournalEvent(nil), j.events[len(j.events)-JournalKeep:]...)
	}
	return ev, true
}

// after is every kept event with a seq above seq, oldest first.
func (j *journal) after(seq int64) []api.JournalEvent {
	var out []api.JournalEvent
	for _, e := range j.events {
		if e.Seq > seq {
			out = append(out, e)
		}
	}
	return out
}
