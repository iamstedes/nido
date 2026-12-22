package api

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// History is the answer of GET /desk/v1/history (contract 1.5): the journal
// events the daemon still holds, filtered. The daemon keeps them in memory
// only and writes nothing to disk, so "today" means "since the daemon
// started", and a restart starts the history again from nothing.
type History struct {
	Events    []JournalEvent `json:"events"`    // oldest first; with a limit, the most recent ones
	Total     int            `json:"total"`     // how many events matched, before the limit
	StartedAt time.Time      `json:"startedAt"` // when the daemon started: nothing happened earlier that it knows of
	FirstSeq  int64          `json:"firstSeq"`  // seq of the oldest event still held; 0 when it holds none
	Complete  bool           `json:"complete"`  // false: older events were dropped from memory (the history is only the latest ones)
}

// History limits.
const (
	HistoryDefaultLimit = 100
	HistoryMaxLimit     = 500
	historyMaxQuery     = 200 // bytes of the free-text search
)

// HistoryQuery is what GET /desk/v1/history asks for. A zero field does not
// filter.
type HistoryQuery struct {
	Since   time.Time // events at or after it
	Until   time.Time // events before it
	Kinds   []string  // any of the Journal* kinds
	Session string    // a session key
	Node    string    // a node id
	Q       string    // free text, case-insensitive, over the event's own words
	Limit   int       // HistoryDefaultLimit when 0
}

var journalKinds = map[string]bool{
	JournalSubagentStarted: true, JournalSubagentDone: true, JournalNeedsYou: true,
	JournalPermissionClosed: true, JournalAttentionCleared: true, JournalTaskDone: true, JournalSessionEnded: true,
}

// ParseHistoryQuery reads ?since=&until=&kind=&session=&node=&q=&limit=.
// since and until are RFC 3339; kind is one or more kinds separated by commas;
// limit is 1 to HistoryMaxLimit (more is cut to it). Anything else is an error.
func ParseHistoryQuery(v url.Values) (HistoryQuery, error) {
	var q HistoryQuery
	for _, f := range []struct {
		name string
		to   *time.Time
	}{{"since", &q.Since}, {"until", &q.Until}} {
		if s := v.Get(f.name); s != "" {
			t, err := time.Parse(time.RFC3339, s)
			if err != nil {
				return q, fmt.Errorf("%s must be an RFC 3339 time", f.name)
			}
			*f.to = t
		}
	}
	if s := v.Get("kind"); s != "" {
		for _, k := range strings.Split(s, ",") {
			if !journalKinds[k] {
				return q, fmt.Errorf("unknown kind %q", k)
			}
			q.Kinds = append(q.Kinds, k)
		}
	}
	q.Session, q.Node, q.Q = v.Get("session"), v.Get("node"), v.Get("q")
	if len(q.Q) > historyMaxQuery {
		return q, fmt.Errorf("q is longer than %d bytes", historyMaxQuery)
	}
	if s := v.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			return q, fmt.Errorf("limit must be a number from 1 to %d", HistoryMaxLimit)
		}
		q.Limit = min(n, HistoryMaxLimit)
	}
	return q, nil
}

// Matches reports whether e passes the filters.
func (q HistoryQuery) Matches(e JournalEvent) bool {
	if !q.Since.IsZero() && e.At.Before(q.Since) {
		return false
	}
	if !q.Until.IsZero() && !e.At.Before(q.Until) {
		return false
	}
	if len(q.Kinds) > 0 {
		ok := false
		for _, k := range q.Kinds {
			ok = ok || k == e.Kind
		}
		if !ok {
			return false
		}
	}
	if q.Session != "" && e.SessionKey != q.Session {
		return false
	}
	if q.Node != "" && e.NodeID != q.Node {
		return false
	}
	if q.Q != "" {
		hay := strings.ToLower(strings.Join([]string{e.Kind, e.Title, e.Detail, e.Folder, e.AgentType, e.Role, e.Reason, e.Tool}, "\n"))
		if !strings.Contains(hay, strings.ToLower(q.Q)) {
			return false
		}
	}
	return true
}

// Build answers the query from the events the daemon holds (oldest first).
// lastSeq is the seq of the newest event ever journaled, so that it can say
// whether older ones were dropped. The result never aliases kept.
func (q HistoryQuery) Build(kept []JournalEvent, lastSeq int64, startedAt time.Time) History {
	h := History{Events: []JournalEvent{}, StartedAt: startedAt}
	if len(kept) > 0 {
		h.FirstSeq = kept[0].Seq
	}
	h.Complete = lastSeq == 0 || h.FirstSeq == 1
	for _, e := range kept {
		if q.Matches(e) {
			h.Events = append(h.Events, e)
		}
	}
	h.Total = len(h.Events)
	limit := q.Limit
	if limit == 0 {
		limit = HistoryDefaultLimit
	}
	if len(h.Events) > limit {
		h.Events = append([]JournalEvent(nil), h.Events[len(h.Events)-limit:]...)
	}
	return h
}
