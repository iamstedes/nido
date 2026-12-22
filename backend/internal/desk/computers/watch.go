package computers

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk"
	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/client"
	"github.com/iamstedes/nido/backend/internal/desk/webio"
)

const (
	dialFor  = 4 * time.Second  // for one address
	lostKeep = 10 * time.Second // how long a computer that went silent stays in sight
	skewFrom = 2 * time.Second  // clocks closer than this count as the same
)

// Seer takes what the other computers show (*desk.Desk).
type Seer interface {
	SetRemote(id string, r *desk.Remote)
	RelayEvent(api.JournalEvent)
	RelayPermission(api.PermissionRequest)
}

// Watch shows the watched computers to d until ctx ends.
func (s Store) Watch(ctx context.Context, d Seer) {
	type running struct {
		peer Peer
		stop context.CancelFunc
		done chan struct{}
	}
	now := map[string]running{}
	defer func() {
		for _, r := range now {
			r.stop()
			<-r.done
		}
	}()
	for {
		wanted := map[string]Peer{}
		for _, p := range s.Watched() {
			wanted[p.Fingerprint] = p
		}
		for id, r := range now {
			if p, ok := wanted[id]; !ok || !p.Since.Equal(r.peer.Since) {
				r.stop()
				<-r.done
				delete(now, id)
			}
		}
		for id, p := range wanted {
			if _, ok := now[id]; ok {
				continue
			}
			one, stop := context.WithCancel(ctx)
			r := running{p, stop, make(chan struct{})}
			now[id] = r
			go func() {
				defer close(r.done)
				s.watch(one, p, d)
			}()
		}
		if !pause(ctx, lookEvery) {
			return
		}
	}
}

// reach is a client of p's service. It speaks only to a computer with p's
// certificate, at whichever address it is found.
func (s Store) reach(p Peer) (*client.Client, error) {
	cert, _, err := s.identity()
	if err != nil {
		return nil, err
	}
	conf := &tls.Config{
		MinVersion: tls.VersionTLS13,
		// Always this one: the server names no authority to choose by.
		GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) { return &cert, nil },
		// No authority signed it: VerifyConnection knows the certificate itself.
		InsecureSkipVerify: true,
		VerifyConnection: func(c tls.ConnectionState) error {
			if len(c.PeerCertificates) == 0 || fingerprint(c.PeerCertificates[0].Raw) != p.Fingerprint {
				return errors.New("a different computer answers")
			}
			return nil
		},
	}
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		err := error(errors.New("no address"))
		for _, a := range p.Addresses {
			one, cancel := context.WithTimeout(ctx, dialFor)
			c, failed := (&tls.Dialer{Config: conf}).DialContext(one, "tcp", a)
			cancel()
			if failed == nil {
				return c, nil
			}
			err = failed
		}
		return nil, err
	}
	return &client.Client{Base: "https://computer", HTTP: &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport:     &http.Transport{DialTLSContext: dial, IdleConnTimeout: time.Minute, MaxResponseHeaderBytes: 16 << 10},
	}}, nil
}

// Check asks p for its state: nil when it answers.
func (s Store) Check(ctx context.Context, p Peer) error {
	there, err := s.reach(p)
	if err != nil {
		return err
	}
	defer there.HTTP.CloseIdleConnections()
	_, err = there.Tree(ctx)
	return err
}

// watcher keeps one computer's sessions in d.
type watcher struct {
	peer  Peer
	there *client.Client
	d     Seer

	mu   sync.Mutex
	last *desk.Remote
	open map[string]api.PermissionRequest // requests told as open
	skew time.Duration                    // this computer's clock minus the other's
}

func (s Store) watch(ctx context.Context, p Peer, d Seer) {
	there, err := s.reach(p)
	if err != nil {
		log.Printf("computers: %s: %v", p.Name, err)
		return
	}
	defer there.HTTP.CloseIdleConnections()
	defer d.SetRemote(p.Fingerprint, nil)
	w := &watcher{peer: p, there: there, d: d, open: map[string]api.PermissionRequest{}}
	last, told, wait := "", "", time.Second
	for ctx.Err() == nil {
		seen := false
		err := there.Listen(ctx, last, func(event, id string, data []byte) {
			if !seen {
				log.Printf("computers: %s is in sight", p.Name)
				told, wait = "", time.Second
			}
			w.event(event, data, !seen)
			seen = true
			if event == "journal" {
				last = id
			}
		})
		if ctx.Err() != nil {
			return
		}
		if why := err.Error(); why != told {
			told = why
			log.Printf("computers: %s is not in sight: %v", p.Name, err)
		}
		if seen { // its requests can't be answered now; its sessions may be back at once
			w.lost()
			go func() {
				if pause(ctx, lostKeep) {
					w.gone()
				}
			}()
		}
		if errors.Is(err, client.ErrForbidden) {
			w.gone()
			wait = time.Minute
		}
		pause(ctx, wait)
		wait = min(2*wait, 30*time.Second)
	}
}

func (w *watcher) event(event string, data []byte, first bool) {
	switch event {
	case "tree":
		var t api.Tree
		if json.Unmarshal(data, &t) != nil {
			return
		}
		w.tree(t, first)
	case "journal":
		var ev api.JournalEvent
		if json.Unmarshal(data, &ev) != nil || ev.NodeID == "" {
			return
		}
		ev.At = ev.At.Add(w.skew)
		ev.Folder = w.folder(ev.Folder)
		w.d.RelayEvent(ev)
	case "permission":
		var p api.PermissionRequest
		if json.Unmarshal(data, &p) != nil || p.ID == "" {
			return
		}
		w.permission(w.shift(p))
	}
}

// folder is how a session of that computer is called here.
func (w *watcher) folder(f string) string {
	if f == "" {
		return w.peer.Name
	}
	return f + " · " + w.peer.Name
}

func (w *watcher) shift(p api.PermissionRequest) api.PermissionRequest {
	p.CreatedAt, p.ExpiresAt = p.CreatedAt.Add(w.skew), p.ExpiresAt.Add(w.skew)
	return p
}

func (w *watcher) tree(t api.Tree, first bool) {
	if first { // once a connection: a clock read at every tree would make the times shake
		w.skew = 0
		if by := time.Since(t.Server.Time); !t.Server.Time.IsZero() && by.Abs() >= skewFrom {
			w.skew = by
		}
	}
	r := &desk.Remote{Forward: http.HandlerFunc(w.forward)}
	for _, s := range t.Sessions {
		if len(s.Nodes) == 0 || s.Key == "" {
			continue
		}
		s.Folder = w.folder(s.Folder)
		// Its folder and its process are not on this computer.
		s.Cwd, s.PID, s.DeckID, s.Capabilities.Focus = "", 0, "", false
		s.StartedAt, s.LastActive = s.StartedAt.Add(w.skew), s.LastActive.Add(w.skew)
		for i := range s.Nodes {
			n := &s.Nodes[i]
			n.StartedAt, n.StateSince = n.StartedAt.Add(w.skew), n.StateSince.Add(w.skew)
			if n.EndedAt != nil {
				at := n.EndedAt.Add(w.skew)
				n.EndedAt = &at
			}
		}
		r.Sessions = append(r.Sessions, s)
	}
	open := map[string]bool{}
	for _, p := range t.Permissions {
		open[p.ID] = true
		r.Permissions = append(r.Permissions, w.shift(p))
	}
	w.mu.Lock()
	w.last = r
	var over []api.PermissionRequest
	if first {
		for id, p := range w.open {
			if !open[id] { // it closed while this computer wasn't looking
				p.State = api.PermAnsweredElsewhere
				over = append(over, p)
			}
		}
	}
	w.mu.Unlock()
	w.d.SetRemote(w.peer.Fingerprint, r)
	for _, p := range over {
		w.permission(p)
	}
	if first {
		for _, p := range r.Permissions {
			w.permission(p)
		}
	}
}

func (w *watcher) permission(p api.PermissionRequest) {
	w.mu.Lock()
	_, known := w.open[p.ID]
	if p.State == api.PermOpen {
		w.open[p.ID] = p
	} else {
		delete(w.open, p.ID)
	}
	w.mu.Unlock()
	if known != (p.State == api.PermOpen) { // opened now, or closed one that was open
		w.d.RelayPermission(p)
	}
}

// lost takes its requests away: nobody can answer them from here now.
func (w *watcher) lost() {
	w.mu.Lock()
	r := w.last
	if r != nil {
		r = &desk.Remote{Sessions: r.Sessions, Forward: r.Forward}
	}
	w.last = nil
	w.mu.Unlock()
	if r != nil {
		w.d.SetRemote(w.peer.Fingerprint, r)
	}
}

// gone takes its sessions away, unless it is back.
func (w *watcher) gone() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.last == nil {
		w.d.SetRemote(w.peer.Fingerprint, nil)
	}
}

// forward passes a request on to the computer it is about.
func (w *watcher) forward(rw http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	body, err := io.ReadAll(io.LimitReader(r.Body, 128<<10))
	if err != nil {
		webio.Fail(rw, http.StatusBadRequest, "body not read")
		return
	}
	req, err := http.NewRequestWithContext(ctx, r.Method, w.there.Base+r.URL.EscapedPath(), bytes.NewReader(body))
	if err != nil {
		webio.Fail(rw, http.StatusBadRequest, "bad request")
		return
	}
	// A POST is never sent twice: with a body the transport can't read again,
	// it doesn't try another connection by itself.
	req.GetBody = nil
	req.Header.Set("Content-Type", "application/json")
	resp, err := w.there.HTTP.Do(req)
	if err != nil {
		webio.Fail(rw, http.StatusBadGateway, w.peer.Name+" doesn't answer: look at it before trying again")
		return
	}
	defer resp.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		webio.Fail(rw, http.StatusBadGateway, w.peer.Name+" stopped answering: look at it before trying again")
		return
	}
	rw.Header().Set("Content-Type", "application/json")
	rw.WriteHeader(resp.StatusCode)
	_, _ = rw.Write(answer)
}
