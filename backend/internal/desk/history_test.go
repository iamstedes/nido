package desk

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

func historyGet(t *testing.T, d *Desk, query string) (int, api.History) {
	t.Helper()
	rec := httptest.NewRecorder()
	d.Handler(nil).ServeHTTP(rec, httptest.NewRequest("GET", "/desk/v1/history"+query, nil))
	var h api.History
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &h); err != nil {
			t.Fatal(err)
		}
	}
	return rec.Code, h
}

func TestHistoryEndpoint(t *testing.T) {
	start := time.Date(2026, 12, 18, 14, 0, 0, 0, time.UTC)
	now := start
	d := New(Options{Version: "test", Now: func() time.Time { return now }})
	add := func(kind, session, title string) {
		d.mu.Lock()
		defer d.mu.Unlock()
		d.journal.add(api.JournalEvent{At: now, Kind: kind, NodeID: session + "/a", SessionKey: session, Title: title})
	}

	// nothing yet: complete, empty, with the start
	code, h := historyGet(t, d, "")
	if code != 200 || !h.Complete || len(h.Events) != 0 || !h.StartedAt.Equal(start) {
		t.Fatalf("empty: %d %+v", code, h)
	}

	now = start.Add(time.Minute)
	add(api.JournalNeedsYou, "claude:s1", "scrivi il test")
	now = start.Add(2 * time.Minute)
	add(api.JournalTaskDone, "claude:s1", "scrivi il test")
	add(api.JournalNeedsYou, "codex:s2", "aggiorna le dipendenze")

	_, h = historyGet(t, d, "")
	if h.Total != 3 || len(h.Events) != 3 || h.FirstSeq != 1 || !h.Complete {
		t.Fatalf("all: %+v", h)
	}
	if _, h = historyGet(t, d, "?kind=needs_you&session=claude:s1"); len(h.Events) != 1 || h.Events[0].Title != "scrivi il test" {
		t.Fatalf("filtered: %+v", h)
	}
	if _, h = historyGet(t, d, "?q=DIPENDENZE"); len(h.Events) != 1 || h.Events[0].SessionKey != "codex:s2" {
		t.Fatalf("search: %+v", h)
	}
	if _, h = historyGet(t, d, "?limit=1"); h.Total != 3 || len(h.Events) != 1 || h.Events[0].Seq != 3 {
		t.Fatalf("limit: %+v", h)
	}
	for _, bad := range []string{"?since=ieri", "?kind=boh", "?limit=zero"} {
		if code, _ := historyGet(t, d, bad); code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", bad, code)
		}
	}
}

// The ring holds JournalKeep events: past that, the oldest go and the history says so.
func TestHistoryReportsDroppedEvents(t *testing.T) {
	d := New(Options{Version: "test"})
	d.mu.Lock()
	for i := 0; i < JournalKeep+5; i++ {
		d.journal.add(api.JournalEvent{At: time.Now(), Kind: api.JournalTaskDone, SessionKey: "claude:s1", NodeID: "claude:s1/a"})
	}
	d.mu.Unlock()
	_, h := historyGet(t, d, "?limit=500")
	if h.Complete || h.FirstSeq != 6 || h.Total != JournalKeep {
		t.Fatalf("complete %v, firstSeq %d, total %d", h.Complete, h.FirstSeq, h.Total)
	}
}

// The history is the same journal the stream replays: no second copy to drift.
func TestHistoryMatchesTheStreamJournal(t *testing.T) {
	d := New(Options{Version: "test"})
	d.mu.Lock()
	d.journal.add(api.JournalEvent{At: time.Now(), Kind: api.JournalSessionEnded, SessionKey: "claude:s1"})
	d.mu.Unlock()
	_, h := historyGet(t, d, "")
	after := d.JournalAfter(0)
	if len(h.Events) != 1 || len(after) != 1 || h.Events[0].Seq != after[0].Seq {
		t.Fatalf("history %+v, stream %+v", h.Events, after)
	}
}
