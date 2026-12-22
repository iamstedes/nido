package desk

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/webio"
)

// Sessions of the person's other computers (internal/desk/computers) sit in
// the tree next to this one's. Their own service keeps their state; here is
// only the latest copy, and what is asked of them is passed on.

// Remote is what another computer shows now.
type Remote struct {
	Sessions    []api.SessionTree
	Permissions []api.PermissionRequest
	Forward     http.Handler // takes the requests about them
}

// SetRemote replaces what computer id shows; nil: nothing any more.
func (d *Desk) SetRemote(id string, r *Remote) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.remotes == nil {
		d.remotes = map[string]*Remote{}
	}
	if r == nil {
		delete(d.remotes, id)
	} else {
		d.remotes[id] = r
	}
	d.dirty = true
}

// RelayEvent tells an event of another computer, with a seq of this one's.
func (d *Desk) RelayEvent(ev api.JournalEvent) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.sessions[ev.SessionKey] != nil {
		return // this computer tells it already
	}
	ev, ok := d.journal.add(ev)
	if !ok {
		return
	}
	if d.foreign == nil {
		d.foreign = map[int64]bool{}
	}
	d.foreign[ev.Seq] = true
	for seq := range d.foreign {
		if seq <= ev.Seq-JournalKeep { // no longer in the journal
			delete(d.foreign, seq)
		}
	}
	line, _ := json.Marshal(ev)
	d.send(message{event: "journal", id: strconv.FormatInt(ev.Seq, 10), data: line, foreign: true})
	d.dirty = true
}

// RelayPermission tells that a request of another computer opened or closed.
func (d *Desk) RelayPermission(p api.PermissionRequest) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.sessions[p.SessionKey] != nil || d.perms[p.ID] != nil {
		return
	}
	line, _ := json.Marshal(p)
	d.send(message{event: "permission", data: line, foreign: true})
}

// addRemotes puts the other computers' sessions in t. What this computer has
// too stays its own. Call with mu held.
func (d *Desk) addRemotes(t *api.Tree) {
	ids := make([]string, 0, len(d.remotes))
	for id := range d.remotes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	taken, asked := map[string]bool{}, map[string]bool{}
	for _, id := range ids {
		for _, s := range d.remotes[id].Sessions {
			if d.sessions[s.Key] == nil && !taken[s.Key] {
				taken[s.Key] = true
				t.Sessions = append(t.Sessions, s)
			}
		}
		for _, p := range d.remotes[id].Permissions {
			if d.perms[p.ID] == nil && !asked[p.ID] {
				asked[p.ID] = true
				t.Permissions = append(t.Permissions, p)
			}
		}
	}
}

// remoteOf is who takes requests about a node or a permission request that
// isn't of this computer; nil when nobody does.
func (d *Desk) remoteOf(node, perm string) http.Handler {
	key, _, _ := strings.Cut(node, "/")
	d.mu.Lock()
	defer d.mu.Unlock()
	if node != "" && d.sessions[key] != nil || perm != "" && d.perms[perm] != nil {
		return nil
	}
	ids := make([]string, 0, len(d.remotes))
	for id := range d.remotes {
		ids = append(ids, id)
	}
	sort.Strings(ids) // the same choice as addRemotes
	for _, id := range ids {
		r := d.remotes[id]
		for _, s := range r.Sessions {
			if node != "" && s.Key == key {
				return r.Forward
			}
		}
		for _, p := range r.Permissions {
			if perm != "" && p.ID == perm {
				return r.Forward
			}
		}
	}
	return nil
}

// orRemote serves requests about this computer's nodes and permission
// requests with next, and passes the others on.
func (d *Desk) orRemote(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		node, perm := id, ""
		if strings.HasPrefix(r.URL.Path, "/desk/v1/permissions/") {
			node, perm = "", id
		}
		h := d.remoteOf(node, perm)
		switch {
		case h == nil:
			next(w, r)
		case strings.HasSuffix(id, "/focus-target"): // its window is on another screen
			webio.JSON(w, http.StatusOK, api.FocusTarget{Kind: "unknown"})
		default:
			h.ServeHTTP(w, r)
		}
	}
}

// ---- what this computer shows to the others ------------------------------------

// SharedHandler is what a paired computer may ask: to see this computer's own
// sessions, decide their permission requests, and write to them. Hooks,
// settings and the sessions of third computers are not in it.
func (d *Desk) SharedHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /desk/v1/tree", func(w http.ResponseWriter, r *http.Request) {
		webio.JSON(w, http.StatusOK, d.sharedTree())
	})
	mux.HandleFunc("GET /desk/v1/events", func(w http.ResponseWriter, r *http.Request) { d.stream(w, r, true) })
	mux.HandleFunc("POST /desk/v1/permissions/{id}", d.decide)
	mux.HandleFunc("GET /desk/v1/nodes/{id...}", d.nodeGet)
	mux.HandleFunc("POST /desk/v1/nodes/{id...}", func(w http.ResponseWriter, r *http.Request) {
		if id := r.PathValue("id"); !strings.HasSuffix(id, "/text") && !strings.HasSuffix(id, "/choice") {
			webio.Fail(w, http.StatusNotFound, "unknown action")
			return
		}
		d.nodeAction(w, r)
	})
	return mux
}

func (d *Desk) sharedTree() api.Tree {
	d.mu.Lock()
	defer d.mu.Unlock()
	t := d.localTree()
	t.Server = api.Server{Version: t.Server.Version, APIVersion: t.Server.APIVersion, Time: t.Server.Time, Agents: []api.AgentInfo{}}
	t.PendingRuns = []api.PendingRun{}
	for i := range t.Sessions {
		t.Sessions[i].PID, t.Sessions[i].DeckID = 0, ""
	}
	return t
}

// events is GET /desk/v1/events: a "tree" event at once, the journal events
// after Last-Event-ID (when given), then every change.
func (d *Desk) events(w http.ResponseWriter, r *http.Request) { d.stream(w, r, false) }

// stream writes the events; shared: only this computer's own.
func (d *Desk) stream(w http.ResponseWriter, r *http.Request, shared bool) {
	out, err := webio.OpenStream(w)
	if err != nil {
		return
	}
	news, cancel := d.subscribe()
	defer cancel()
	if afterSubscribe != nil {
		afterSubscribe()
	}
	tree := func() []byte {
		t := api.Tree{}
		if shared {
			t = d.sharedTree()
		} else {
			t = d.Tree()
		}
		text, _ := json.Marshal(t)
		return text
	}
	if out.Send("tree", "", tree()) != nil {
		return
	}
	// An event journaled between subscribe and here is in the journal and in
	// news too: told holds the last one sent from the journal.
	var told int64
	if last, err := strconv.ParseInt(r.Header.Get("Last-Event-ID"), 10, 64); err == nil {
		for _, ev := range d.JournalAfter(last) {
			if shared && d.isForeign(ev.Seq) {
				continue
			}
			line, _ := json.Marshal(ev)
			if out.Send("journal", fmt.Sprint(ev.Seq), line) != nil {
				return
			}
			told = ev.Seq
		}
	}
	ping := time.NewTicker(webio.PingEvery)
	defer ping.Stop()
	for err == nil {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			err = out.Ping()
		case msg, open := <-news:
			if !open {
				return
			}
			if seq, bad := strconv.ParseInt(msg.id, 10, 64); bad == nil && seq <= told {
				continue
			}
			if shared && msg.foreign {
				continue
			}
			if shared && msg.event == "tree" {
				msg.data = tree()
			}
			err = out.Send(msg.event, msg.id, msg.data)
		}
	}
}

func (d *Desk) isForeign(seq int64) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.foreign[seq]
}
