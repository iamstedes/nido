package service

import (
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

// oldHooks serves the http hooks that a Nidō before December 2026 wrote in
// Claude Code's settings: they post to this computer's loopback address with a
// token. They work until the person installs the present ones. Without the
// token's file no such hook was ever written, and nothing listens.
func oldHooks(addr, tokenFile string, handler func(token string) http.Handler) *http.Server {
	text, err := os.ReadFile(tokenFile)
	token := strings.TrimSpace(string(text))
	if err != nil || len(token) < 16 {
		return nil
	}
	host, port, err := net.SplitHostPort(addr)
	if ip := net.ParseIP(host); err != nil || ip == nil || !ip.IsLoopback() {
		log.Printf("localAddr %q is not a loopback address: older hooks are not served", addr)
		return nil
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Printf("older hooks are not served: %v", err)
		return nil
	}
	if port == "0" { // tests
		addr = ln.Addr().String()
		_, port, _ = net.SplitHostPort(addr)
	}
	mux := http.NewServeMux()
	mux.Handle("/desk/v1/hooks/claude", ownPagesOnly(handler(token), addr, "localhost:"+port))
	srv := &http.Server{Addr: addr, Handler: bodyInTime(mux), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: time.Minute}
	go func() { _ = srv.Serve(ln) }()
	return srv
}

// bodyWait is how long a request's body may take to arrive (tests shorten it).
var bodyWait = 10 * time.Second

// bodyInTime ends a request whose body doesn't arrive within bodyWait. The
// limit is lifted once the body is read: a permission request is then held for
// as long as the person needs, which a server's ReadTimeout would cut short.
func bodyInTime(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn := http.NewResponseController(w)
		if err := conn.SetReadDeadline(time.Now().Add(bodyWait)); err != nil {
			http.Error(w, "can't limit the request", http.StatusInternalServerError)
			return
		}
		r.Body = &timedBody{ReadCloser: r.Body, read: func() { _ = conn.SetReadDeadline(time.Time{}) }}
		next.ServeHTTP(w, r)
	})
}

// timedBody calls read when the whole body has been read.
type timedBody struct {
	io.ReadCloser
	read func()
}

func (b *timedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if errors.Is(err, io.EOF) {
		b.read()
	}
	return n, err
}

// ownPagesOnly refuses what a web page open in the browser could send here: a
// request for another host name (one made to point at this computer), or one
// that comes from another site.
func ownPagesOnly(next http.Handler, hosts ...string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		for _, h := range hosts {
			if strings.EqualFold(r.Host, h) && (origin == "" || strings.EqualFold(origin, "http://"+r.Host)) {
				next.ServeHTTP(w, r)
				return
			}
		}
		http.Error(w, "forbidden", http.StatusForbidden)
	})
}
