package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/home"
	"github.com/iamstedes/nido/backend/internal/desk/telegram"
)

// Only a private message with the code on the terminal pairs, and only after
// a yes there.
func TestTelegramPair(t *testing.T) {
	const token = "12345678:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	for _, c := range []struct {
		name, kind, answer string
		wrong, paired      bool
	}{
		{"yes", "private", "s\n", false, true},
		{"no", "private", "\n", false, false},
		{"end of input", "private", "", false, false},
		{"group", "group", "s\n", false, false},
		{"wrong code", "private", "s\n", true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(home.Env, filepath.Join(t.TempDir(), "d"))
			if err := home.Ensure(); err != nil {
				t.Fatal(err)
			}
			var out lockedText
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var result any = map[string]any{"username": "example_bot"}
				if strings.HasSuffix(r.URL.Path, "/getUpdates") {
					var a struct{ Offset int }
					_ = json.NewDecoder(r.Body).Decode(&a)
					code := regexp.MustCompile(`start=([0-9a-f]+)`).FindStringSubmatch(out.String())[1]
					if c.wrong {
						code = "0000"
					}
					result = []any{}
					if a.Offset <= 5 {
						result = []any{map[string]any{"update_id": 5, "message": map[string]any{"text": "/start " + code,
							"from": map[string]any{"id": 8, "first_name": "Ada\x1b[2J"}, "chat": map[string]any{"id": 9, "type": c.kind}}}}
					}
					time.Sleep(5 * time.Millisecond)
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": result})
			}))
			defer srv.Close()
			err := pair(context.Background(), telegram.NewBotAt(srv.URL, token), token, bufio.NewReader(strings.NewReader(c.answer)), &out, 700*time.Millisecond)
			s, saved := telegram.Load(telegram.File())
			if c.paired {
				if err != nil || saved != nil || s.Chat != 9 || s.User != 8 || s.Bot != "example_bot" {
					t.Errorf("%v %v %+v", err, saved, s)
				}
			} else if err == nil || !errors.Is(saved, os.ErrNotExist) {
				t.Errorf("paired: %v %+v", err, s)
			}
			if strings.Contains(out.String(), "\x1b") || strings.Contains(out.String(), token) {
				t.Errorf("%q", out.String())
			}
		})
	}
}

type lockedText struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *lockedText) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedText) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}
