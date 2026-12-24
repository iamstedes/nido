package service

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// post opens a connection and sends a request that says its body is length
// bytes long, and sends body.
func post(t *testing.T, addr string, length int, body string) net.Conn {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	fmt.Fprintf(c, "POST /desk/v1/hooks/claude HTTP/1.1\r\nHost: %s\r\nContent-Length: %d\r\n\r\n%s", addr, length, body)
	return c
}

func TestOldHooksBodyInTime(t *testing.T) {
	defer func(before time.Duration) { bodyWait = before }(bodyWait)
	bodyWait = 200 * time.Millisecond
	file := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(file, []byte(strings.Repeat("ab", 16)), 0o600); err != nil {
		t.Fatal(err)
	}
	s := oldHooks("127.0.0.1:0", file, func(string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.ContentLength > 10 { // refused before its body is read
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = io.ReadAll(r.Body)
			select { // a permission request, held for the person
			case <-r.Context().Done():
				t.Error("a request whose body came whole was cut short")
			case <-time.After(3 * bodyWait):
				w.WriteHeader(http.StatusNoContent)
			}
		})
	})
	if s == nil {
		t.Fatal("not served")
	}
	defer s.Close()

	unfinished := post(t, s.Addr, 1000, "")
	if _, err := io.Copy(io.Discard, unfinished); err != nil {
		t.Errorf("a request that never ends was kept open: %v", err)
	}

	whole := post(t, s.Addr, 2, "{}")
	resp, err := http.ReadResponse(bufio.NewReader(whole), nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("status %d", resp.StatusCode)
	}
}
