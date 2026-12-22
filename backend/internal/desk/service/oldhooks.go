package service

import (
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
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	return srv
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
