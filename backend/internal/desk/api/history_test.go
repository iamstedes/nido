package api

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

var h0 = time.Date(2026, 12, 18, 14, 0, 0, 0, time.UTC)

func ev(seq int64, kind, session, title string, min int) JournalEvent {
	return JournalEvent{Seq: seq, At: h0.Add(time.Duration(min) * time.Minute), Kind: kind,
		NodeID: session + "/a", SessionKey: session, Folder: "checkout-api", Title: title}
}

func parse(t *testing.T, raw string) HistoryQuery {
	t.Helper()
	v, err := url.ParseQuery(raw)
	if err != nil {
		t.Fatal(err)
	}
	q, err := ParseHistoryQuery(v)
	if err != nil {
		t.Fatalf("%q: %v", raw, err)
	}
	return q
}

func TestParseHistoryQuery(t *testing.T) {
	q := parse(t, "since=2026-12-18T14:00:00Z&until=2026-12-18T15:00:00Z&kind=needs_you,task_done&session=claude:s1&node=claude:s1/a&q=Test&limit=7")
	if !q.Since.Equal(h0) || !q.Until.Equal(h0.Add(time.Hour)) || len(q.Kinds) != 2 || q.Session != "claude:s1" ||
		q.Node != "claude:s1/a" || q.Q != "Test" || q.Limit != 7 {
		t.Fatalf("parsed %+v", q)
	}
	if q := parse(t, "limit=99999"); q.Limit != HistoryMaxLimit {
		t.Fatalf("a big limit is cut to %d, got %d", HistoryMaxLimit, q.Limit)
	}
	if q := parse(t, ""); q.Limit != 0 || len(q.Kinds) != 0 || !q.Since.IsZero() {
		t.Fatalf("empty query: %+v", q)
	}
	for _, bad := range []string{"since=yesterday", "until=2026-12-18", "kind=needs_you,nope", "kind=,", "limit=0", "limit=-3", "limit=abc",
		"q=" + strings.Repeat("a", historyMaxQuery+1)} {
		v, _ := url.ParseQuery(bad)
		if _, err := ParseHistoryQuery(v); err == nil {
			t.Errorf("%q was accepted", bad[:min(len(bad), 40)])
		}
	}
}

func TestHistoryFilters(t *testing.T) {
	kept := []JournalEvent{
		ev(1, JournalNeedsYou, "claude:s1", "Scrivi il TEST", 0),
		ev(2, JournalTaskDone, "claude:s1", "Scrivi il test", 10),
		ev(3, JournalNeedsYou, "codex:s2", "aggiorna le dipendenze", 20),
		ev(4, JournalSessionEnded, "claude:s1", "", 30),
	}
	kept[2].Detail = "npm install"
	kept[2].Tool = "Bash"
	seqs := func(raw string) []int64 {
		var out []int64
		for _, e := range parse(t, raw).Build(kept, 4, h0).Events {
			out = append(out, e.Seq)
		}
		return out
	}
	eq := func(got []int64, want ...int64) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("got %v, want %v", got, want)
			}
		}
	}
	eq(seqs(""), 1, 2, 3, 4)
	eq(seqs("kind=needs_you"), 1, 3)
	eq(seqs("kind=needs_you,session_ended"), 1, 3, 4)
	eq(seqs("session=claude:s1"), 1, 2, 4)
	eq(seqs("node=codex:s2/a"), 3)
	eq(seqs("q=TEST"), 1, 2)           // not case-sensitive
	eq(seqs("q=bash"), 3)              // the tool is searched
	eq(seqs("q=npm"), 3)               // so is the detail
	eq(seqs("q=checkout"), 1, 2, 3, 4) // and the folder
	eq(seqs("q=nothing-like-it"))
	eq(seqs("since=2026-12-18T14:10:00Z"), 2, 3, 4) // since is included
	eq(seqs("until=2026-12-18T14:20:00Z"), 1, 2)    // until is not
	eq(seqs("since=2026-12-18T14:05:00Z&until=2026-12-18T14:25:00Z&kind=needs_you"), 3)
}

func TestHistoryLimitKeepsTheMostRecentAndCountsAll(t *testing.T) {
	var kept []JournalEvent
	for i := 1; i <= 8; i++ {
		kept = append(kept, ev(int64(i), JournalNeedsYou, "claude:s1", "x", i))
	}
	h := parse(t, "limit=3").Build(kept, 8, h0)
	if h.Total != 8 || len(h.Events) != 3 || h.Events[0].Seq != 6 || h.Events[2].Seq != 8 {
		t.Fatalf("limit 3: total %d, events %+v", h.Total, h.Events)
	}
	// the answer does not alias what the daemon holds
	h.Events[0].Title = "changed"
	if kept[5].Title == "changed" {
		t.Fatal("the answer shares memory with the journal")
	}
	if h := (HistoryQuery{}).Build(kept, 8, h0); h.Total != 8 || len(h.Events) != 8 {
		t.Fatalf("the default limit is %d: got %d of %d", HistoryDefaultLimit, len(h.Events), h.Total)
	}
}

func TestHistoryCompleteSaysWhetherOlderEventsWereDropped(t *testing.T) {
	// nothing ever happened: complete, empty, never nil
	h := (HistoryQuery{}).Build(nil, 0, h0)
	if !h.Complete || h.Events == nil || len(h.Events) != 0 || h.FirstSeq != 0 || !h.StartedAt.Equal(h0) {
		t.Fatalf("empty: %+v", h)
	}
	// everything since seq 1 is held
	if h := (HistoryQuery{}).Build([]JournalEvent{ev(1, JournalTaskDone, "c", "", 0), ev(2, JournalTaskDone, "c", "", 1)}, 2, h0); !h.Complete || h.FirstSeq != 1 {
		t.Fatalf("whole: %+v", h)
	}
	// the ring dropped seq 1 to 500
	if h := (HistoryQuery{}).Build([]JournalEvent{ev(501, JournalTaskDone, "c", "", 0)}, 501, h0); h.Complete || h.FirstSeq != 501 {
		t.Fatalf("dropped: %+v", h)
	}
	// a filter that matches nothing does not make an incomplete history complete
	q := HistoryQuery{Q: "zzz"}
	if h := q.Build([]JournalEvent{ev(501, JournalTaskDone, "c", "", 0)}, 501, h0); h.Complete {
		t.Fatal("a filter made the history complete")
	}
}
