package desk

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

func post(t *testing.T, url, body string, hdr ...string) (*http.Response, []byte) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, b
}

// startDesk runs a desk behind its unix-socket handler (here on a test
// HTTP server) and, separately, the loopback hook handler.
func startDesk(t *testing.T, cfg Config) (*Desk, *httptest.Server, *httptest.Server) {
	t.Helper()
	d := New(Options{Config: cfg, Version: "test"})
	stop := make(chan struct{})
	go d.Run(stop)
	for !d.running() {
		time.Sleep(time.Millisecond)
	}
	unix := httptest.NewServer(d.Handler(nil))
	hook := httptest.NewServer(d.HookHandler("tok-123"))
	t.Cleanup(func() { unix.Close(); hook.Close(); close(stop) })
	return d, unix, hook
}

func TestHookEndpoints(t *testing.T) {
	d, unix, hook := startDesk(t, Config{})
	body := string(hookJSON(t, "s1", "UserPromptSubmit", "prompt", "ciao"))
	if resp, _ := post(t, hook.URL+"/desk/v1/hooks/claude", body); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("no token: %d", resp.StatusCode)
	}
	if resp, _ := post(t, hook.URL+"/desk/v1/hooks/claude", body, TokenHeader, "wrong"); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("bad token: %d", resp.StatusCode)
	}
	start := time.Now()
	if resp, _ := post(t, hook.URL+"/desk/v1/hooks/claude", body, TokenHeader, "tok-123"); resp.StatusCode != http.StatusNoContent {
		t.Errorf("hook: %d", resp.StatusCode)
	}
	if el := time.Since(start); el > 200*time.Millisecond {
		t.Errorf("a hook that asks nothing took %v", el)
	}
	if resp, _ := post(t, unix.URL+"/desk/v1/hooks/codex", string(hookJSON(t, "t1", "SessionStart", "source", "startup"))); resp.StatusCode != http.StatusNoContent {
		t.Errorf("codex hook: %d", resp.StatusCode)
	}
	if resp, _ := post(t, unix.URL+"/desk/v1/hooks/codex", `{"nope":1}`); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("bad payload: %d", resp.StatusCode)
	}
	waitFor(t, func() bool { return len(d.Tree().Sessions) == 2 })

	// A permission request over HTTP, answered from the deck.
	pr := string(hookJSON(t, "s1", "PermissionRequest", "tool_name", "Bash", "tool_input", map[string]any{"command": "make"}))
	type result struct {
		code int
		body []byte
	}
	got := make(chan result, 1)
	go func() {
		resp, b := post(t, hook.URL+"/desk/v1/hooks/claude", pr, TokenHeader, "tok-123")
		got <- result{resp.StatusCode, b}
	}()
	var id string
	waitFor(t, func() bool {
		p := d.Tree().Permissions
		if len(p) == 1 {
			id = p[0].ID
		}
		return id != ""
	})
	if resp, b := post(t, unix.URL+"/desk/v1/permissions/"+id, `{"decision":"allow"}`); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("decide: %d %s", resp.StatusCode, b)
	}
	r := <-got
	if r.code != http.StatusOK || !bytes.Contains(r.body, []byte(`"behavior":"allow"`)) {
		t.Errorf("hook answer: %d %s", r.code, r.body)
	}
	if resp, _ := post(t, unix.URL+"/desk/v1/permissions/"+id, `{"decision":"deny"}`); resp.StatusCode != http.StatusConflict {
		t.Errorf("second decision: %d", resp.StatusCode)
	}

	// An edit comes with what it would change (1.14); a command has none.
	pr = string(hookJSON(t, "s1", "PermissionRequest", "tool_name", "Edit", "tool_input",
		map[string]any{"file_path": "/x/a.go", "old_string": "a", "new_string": "b"}))
	go func() {
		resp, b := post(t, hook.URL+"/desk/v1/hooks/claude", pr, TokenHeader, "tok-123")
		got <- result{resp.StatusCode, b}
	}()
	waitFor(t, func() bool { return len(d.Tree().Permissions) == 1 })
	p := d.Tree().Permissions[0]
	if p.Change == nil || p.Change.Kind != api.ChangeEdit || p.Change.Added != 1 || p.Change.Removed != 1 {
		t.Errorf("change: %+v", p.Change)
	}
	post(t, unix.URL+"/desk/v1/permissions/"+p.ID, `{"decision":"deny"}`)
	<-got

	// Node actions: the id holds "/", the action is the last segment.
	if resp, b := post(t, unix.URL+"/desk/v1/nodes/claude:s1/focus-target", ""); resp.StatusCode != http.StatusOK ||
		!strings.Contains(string(b), `"kind":"unknown"`) {
		t.Errorf("focus-target: %d %s", resp.StatusCode, b)
	}
	if resp, b := post(t, unix.URL+"/desk/v1/nodes/codex:t1/focus-target", ""); !strings.Contains(string(b), `"deepLink":"codex://threads/t1"`) {
		t.Errorf("codex focus-target: %d %s", resp.StatusCode, b)
	}
	if resp, b := post(t, unix.URL+"/desk/v1/nodes/claude:s1/text", `{"text":"aggiungi un test"}`); resp.StatusCode != http.StatusOK ||
		!strings.Contains(string(b), `"fallback":"clipboard"`) {
		t.Errorf("text: %d %s", resp.StatusCode, b)
	}
	if resp, _ := post(t, unix.URL+"/desk/v1/nodes/claude:s1/text", `{"text":""}`); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("empty text: %d", resp.StatusCode)
	}
	if resp, _ := post(t, unix.URL+"/desk/v1/nodes/claude:nope/text", `{"text":"x"}`); resp.StatusCode != http.StatusNotFound {
		t.Errorf("unknown node: %d", resp.StatusCode)
	}
	resp, err := http.Get(unix.URL + "/hooks/v1/status")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("status: %v %v", resp, err)
	}
	resp.Body.Close()
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for i := 0; i < 400; i++ {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("timed out")
}

// sseEvent is one event of the stream.
type sseEvent struct{ name, id, data string }

func readEvents(t *testing.T, r *bufio.Reader, n int) []sseEvent {
	t.Helper()
	var out []sseEvent
	cur := sseEvent{}
	for len(out) < n {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("stream: %v (got %d events)", err, len(out))
		}
		line = strings.TrimRight(line, "\n")
		switch {
		case line == "":
			if cur.name != "" {
				out = append(out, cur)
			}
			cur = sseEvent{}
		case strings.HasPrefix(line, "event: "):
			cur.name = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "id: "):
			cur.id = strings.TrimPrefix(line, "id: ")
		case strings.HasPrefix(line, "data: "):
			cur.data = strings.TrimPrefix(line, "data: ")
		}
	}
	return out
}

func TestEventsStream(t *testing.T) {
	d, unix, hook := startDesk(t, Config{})
	for _, b := range [][]byte{
		hookJSON(t, "s1", "UserPromptSubmit", "prompt", "ciao"),
		hookJSON(t, "s1", "SubagentStart", "agent_id", "a1", "agent_type", "Explore"),
		hookJSON(t, "s1", "SubagentStart", "agent_id", "a2", "agent_type", "Plan"),
	} {
		post(t, hook.URL+"/desk/v1/hooks/claude", string(b), TokenHeader, "tok-123")
	}
	waitFor(t, func() bool { return d.Tree().JournalSeq == 2 })

	req, _ := http.NewRequest(http.MethodGet, unix.URL+"/desk/v1/events", nil)
	req.Header.Set("Last-Event-ID", "1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("content type %q", ct)
	}
	r := bufio.NewReader(resp.Body)
	evs := readEvents(t, r, 2)
	if evs[0].name != "tree" {
		t.Fatalf("first event %q", evs[0].name)
	}
	var tr api.Tree
	if err := json.Unmarshal([]byte(evs[0].data), &tr); err != nil || len(tr.Sessions) != 1 || len(tr.Sessions[0].Nodes) != 3 {
		t.Fatalf("tree: %v %s", err, evs[0].data)
	}
	if evs[1].name != "journal" || evs[1].id != "2" { // only what came after Last-Event-ID
		t.Fatalf("resumed: %+v", evs[1])
	}
	// A change: its journal event at once, then the tree (debounced).
	post(t, hook.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s1", "SubagentStop", "agent_id", "a1")), TokenHeader, "tok-123")
	evs = readEvents(t, r, 2)
	if evs[0].name != "journal" || evs[0].id != "3" || !strings.Contains(evs[0].data, `"kind":"subagent_done"`) {
		t.Errorf("journal: %+v", evs[0])
	}
	if evs[1].name != "tree" {
		t.Errorf("then %+v", evs[1])
	}
}
