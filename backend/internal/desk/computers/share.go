package computers

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/webio"
)

// lookEvery is how soon a change in the store is seen.
var lookEvery = 2 * time.Second

// maxConns is how many connections are open at once, whoever opens them.
const maxConns = 64

// Serve shows shared to the paired computers while sharing is on, until ctx
// ends.
func (s Store) Serve(ctx context.Context, shared http.Handler) {
	told := ""
	for ctx.Err() == nil {
		if share, on := s.Sharing(); on {
			if err := s.serve(ctx, share, shared); err != nil && err.Error() != told {
				told = err.Error()
				log.Printf("computers: not shared: %v", err)
			}
		}
		pause(ctx, lookEvery)
	}
}

// serve listens until ctx ends or share changes.
func (s Store) serve(ctx context.Context, share Share, shared http.Handler) error {
	cert, _, err := s.identity()
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", share.Address)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           s.guard(shared),
		TLSConfig:         s.serverTLS(cert),
		TLSNextProto:      map[string]func(*http.Server, *tls.Conn, http.Handler){}, // HTTP/1.1 only
		ReadHeaderTimeout: 10 * time.Second,                                         // the TLS handshake too
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          log.New(io.Discard, "", 0), // anyone on the network can make it write
	}
	defer srv.Close()
	failed := make(chan error, 1)
	go func() { failed <- srv.ServeTLS(limited(ln), "", "") }()
	log.Printf("computers: shared on %s", ln.Addr())
	defer log.Print("computers: no longer shared")
	for {
		select {
		case err := <-failed:
			return err
		case <-ctx.Done():
			return nil
		case <-time.After(lookEvery):
			if now, on := s.Sharing(); !on || now != share {
				return nil
			}
		}
	}
}

func (s Store) serverTLS(cert tls.Certificate) *tls.Config {
	return &tls.Config{
		MinVersion:             tls.VersionTLS13,
		Certificates:           []tls.Certificate{cert},
		ClientAuth:             tls.RequireAnyClientCert, // no authority signs them: the fingerprint is checked
		SessionTicketsDisabled: true,
		VerifyConnection: func(c tls.ConnectionState) error {
			if len(c.PeerCertificates) == 0 {
				return errors.New("no certificate")
			}
			if s.knows(viewers, fingerprint(c.PeerCertificates[0].Raw)) {
				return nil
			}
			if _, open := s.invited(); open {
				return nil // to pair, and nothing else: guard
			}
			return errors.New("not a paired computer")
		},
	}
}

// guard lets paired computers through to shared, and others only to pair.
// It looks at every request, and at open streams again and again: a revoked
// computer is out within seconds.
func (s Store) guard(shared http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
			webio.Fail(w, http.StatusForbidden, "no certificate")
			return
		}
		print := fingerprint(r.TLS.PeerCertificates[0].Raw)
		if r.URL.Path == pairPath {
			s.pairing(w, r, print)
			return
		}
		if !s.knows(viewers, print) {
			webio.Fail(w, http.StatusForbidden, "not a paired computer")
			return
		}
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		go func() {
			for pause(ctx, lookEvery) {
				if !s.knows(viewers, print) {
					cancel()
				}
			}
		}()
		shared.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s Store) pairing(w http.ResponseWriter, r *http.Request, print string) {
	var ask pairRequest
	in, open := s.invited()
	if r.Method != http.MethodPost || !open || json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&ask) != nil {
		webio.Fail(w, http.StatusForbidden, "no invitation")
		return
	}
	sum := sha256.Sum256(ask.Secret)
	if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(in.Secret)) != 1 {
		webio.Fail(w, http.StatusForbidden, "no invitation")
		return
	}
	// Whoever removes the file is the one it was good for.
	if err := os.Remove(s.path("invite.json")); err != nil {
		webio.Fail(w, http.StatusForbidden, "no invitation")
		return
	}
	p := Peer{Name: CleanName(ask.Name), Fingerprint: print, Since: time.Now().UTC()}
	if err := s.addPeer(viewers, p); err != nil {
		log.Printf("computers: not paired: %v", err)
		webio.Fail(w, http.StatusInternalServerError, "not saved")
		return
	}
	log.Printf("computers: %q now sees this computer", p.Name)
	webio.JSON(w, http.StatusOK, pairAnswer{Name: OwnName()})
}

// limited takes at most maxConns connections; more wait.
func limited(ln net.Listener) net.Listener {
	return &limitedListener{Listener: ln, free: make(chan struct{}, maxConns), closed: make(chan struct{})}
}

type limitedListener struct {
	net.Listener
	free   chan struct{}
	closed chan struct{}
	once   sync.Once
}

func (l *limitedListener) Accept() (net.Conn, error) {
	select {
	case l.free <- struct{}{}:
	case <-l.closed:
		return nil, net.ErrClosed
	}
	c, err := l.Listener.Accept()
	if err != nil {
		<-l.free
		return nil, err
	}
	return &limitedConn{Conn: c, done: func() { <-l.free }}, nil
}

func (l *limitedListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return l.Listener.Close()
}

type limitedConn struct {
	net.Conn
	once sync.Once
	done func()
}

func (c *limitedConn) Close() error {
	defer c.once.Do(c.done)
	return c.Conn.Close()
}

// pause waits for d; false when ctx ended first.
func pause(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
