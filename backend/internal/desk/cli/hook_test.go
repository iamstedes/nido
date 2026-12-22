package cli

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk"
	"github.com/iamstedes/nido/backend/internal/desk/api"
)

func TestForwardHook(t *testing.T) {
	dir, err := os.MkdirTemp("", "dk")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	sock := filepath.Join(dir, "s.sock")

	// No service: nothing printed, and quickly.
	start := time.Now()
	if out := forwardHook("codex", []byte(`{"session_id":"t1","hook_event_name":"PermissionRequest"}`), sock); out != nil {
		t.Errorf("answer without a service: %s", out)
	}
	if el := time.Since(start); el > 2500*time.Millisecond {
		t.Errorf("took %v without a service", el)
	}

	d := desk.New(desk.Options{})
	stop := make(chan struct{})
	defer close(stop)
	go d.Run(stop)
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: d.Handler(nil)}
	go srv.Serve(ln)
	defer srv.Close()

	if out := forwardHook("codex", []byte(`{"session_id":"t1","hook_event_name":"UserPromptSubmit","prompt":"ciao"}`), sock); out != nil {
		t.Errorf("printed %s for an event that asks nothing", out)
	}
	got := make(chan []byte, 1)
	go func() {
		got <- forwardHook("codex", []byte(`{"session_id":"t1","hook_event_name":"PermissionRequest","tool_name":"shell","tool_input":{"command":["ls"]}}`), sock)
	}()
	var id string
	for i := 0; i < 400 && id == ""; i++ {
		if p := d.Tree().Permissions; len(p) == 1 {
			id = p[0].ID
		}
		time.Sleep(5 * time.Millisecond)
	}
	if id == "" {
		t.Fatal("no request")
	}
	if code, err := d.Decide(id, api.Decision{Decision: "deny", Message: "no"}); code != 204 {
		t.Fatal(code, err)
	}
	out := string(<-got)
	msg, _ := json.Marshal(desk.DenyPrefix + "no\n\n" + desk.DenyNote)
	if out != `{"hookSpecificOutput":{"decision":{"behavior":"deny","message":`+string(msg)+`},"hookEventName":"PermissionRequest"}}` {
		t.Errorf("printed %s", out)
	}
	if strings.Contains(out, "updatedInput") {
		t.Error("Codex refuses updatedInput")
	}
}

// Claude's permission request through the command hook: approved, left to
// expire, and with the service gone in the middle. Only the first says
// something; after the others Claude asks in its own way.
func TestForwardHookClaudePermission(t *testing.T) {
	ask := []byte(`{"session_id":"c1","hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"ls"}}`)
	for _, how := range []string{"allow", "expire", "gone"} {
		t.Run(how, func(t *testing.T) {
			dir, err := os.MkdirTemp("", "dk")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(dir)
			sock := filepath.Join(dir, "s.sock")
			cfg := desk.Config{}
			if how == "expire" {
				cfg.PermissionWaitSeconds = 1
			}
			d := desk.New(desk.Options{Config: cfg})
			stop := make(chan struct{})
			defer close(stop)
			go d.Run(stop)
			ln, err := net.Listen("unix", sock)
			if err != nil {
				t.Fatal(err)
			}
			srv := &http.Server{Handler: d.Handler(nil)}
			go srv.Serve(ln)
			defer srv.Close()

			got := make(chan []byte, 1)
			go func() { got <- forwardHook("claude", ask, sock) }()
			var id string
			for i := 0; i < 400 && id == ""; i++ {
				if p := d.Tree().Permissions; len(p) == 1 {
					id = p[0].ID
				}
				time.Sleep(5 * time.Millisecond)
			}
			if id == "" {
				t.Fatal("no request")
			}
			switch how {
			case "allow":
				if code, err := d.Decide(id, api.Decision{Decision: "allow"}); code != 204 {
					t.Fatal(code, err)
				}
			case "gone":
				srv.Close()
			}
			select {
			case out := <-got:
				if how == "allow" != strings.Contains(string(out), `"behavior":"allow"`) || how != "allow" && len(out) > 0 {
					t.Errorf("printed %q", out)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("the hook is still waiting")
			}
		})
	}
}

// On Windows the hook commands always name the socket: the hook doesn't
// depend on LOCALAPPDATA or USERPROFILE reaching it through the tool.
func TestHookSocketArg(t *testing.T) {
	t.Setenv("AGENTSTERM_HOME", "")
	if got := hookSocketArgFor("linux"); got != "" {
		t.Errorf("linux, default folder: %q", got)
	}
	if got := hookSocketArgFor("windows"); got == "" || got != Socket() {
		t.Errorf("windows, default folder: %q, want %q", got, Socket())
	}
	dir := t.TempDir()
	t.Setenv("AGENTSTERM_HOME", dir)
	if got := hookSocketArgFor("linux"); got != Socket() {
		t.Errorf("linux, test deck: %q", got)
	}
}

// At the start of a session or a prompt the hook names the processes above
// it (W3); other events don't pay for reading the process table.
func TestHookRequestNamesChain(t *testing.T) {
	chain := func() string { return `[{"pid":700,"name":"codex.exe"}]` }
	claim := func(string, string) bool { return true }
	req := hookRequest("codex", "SessionStart", []byte(`{}`), chain, claim)
	if got := req.Header.Get(desk.HookChainHeader); got != chain() || req.URL.Path != "/desk/v1/hooks/codex" {
		t.Errorf("header %q, path %s", got, req.URL.Path)
	}
	if got := hookRequest("codex", "PostToolUse", []byte(`{}`), chain, claim).Header.Get(desk.HookChainHeader); got != "" {
		t.Errorf("PostToolUse sent a chain: %q", got)
	}
	// Claude waits for its prompt hook: only the session's start pays.
	if got := hookRequest("claude", "UserPromptSubmit", []byte(`{}`), chain, claim).Header.Get(desk.HookChainHeader); got != "" {
		t.Errorf("claude, UserPromptSubmit sent a chain: %q", got)
	}
	if got := hookRequest("claude", "SessionStart", []byte(`{}`), chain, claim).Header.Get(desk.HookChainHeader); got != chain() {
		t.Errorf("claude, SessionStart: %q", got)
	}
	if c := desk.HookChain(); c == "" {
		t.Error("no chain from this test's own process table")
	}
}

// A Claude hook hands over its session's inbox socket and key, which only the
// session's own hooks are given; an unsafe value is left out, not the report.
func TestHookRequestInboxKey(t *testing.T) {
	chain := func() string { return "" }
	claim := func(string, string) bool { return false }
	t.Setenv("CLAUDE_CODE_MESSAGING_SOCKET", `\\.\pipe\synthetic-alfa`)
	t.Setenv("CLAUDE_CODE_MESSAGING_TOKEN", "synthetic-token")
	req := hookRequest("claude", "PostToolUse", []byte(`{}`), chain, claim)
	if req.Header.Get(desk.InboxSocketHeader) != `\\.\pipe\synthetic-alfa` || req.Header.Get(desk.InboxTokenHeader) != "synthetic-token" {
		t.Errorf("headers %v", req.Header)
	}
	if h := hookRequest("codex", "PostToolUse", []byte(`{}`), chain, claim).Header; h.Get(desk.InboxTokenHeader) != "" {
		t.Errorf("codex hook sent a key: %v", h)
	}
	t.Setenv("CLAUDE_CODE_MESSAGING_TOKEN", "bad\ntoken")
	if h := hookRequest("claude", "PostToolUse", []byte(`{}`), chain, claim).Header; h.Get(desk.InboxTokenHeader) != "" || h.Get(desk.InboxSocketHeader) != "" {
		t.Errorf("unsafe value sent: %v", h)
	}
	t.Setenv("CLAUDE_CODE_MESSAGING_TOKEN", "")
	if h := hookRequest("claude", "PostToolUse", []byte(`{}`), chain, claim).Header; h.Get(desk.InboxTokenHeader) != "" {
		t.Errorf("no key set, one sent: %v", h)
	}
}

// A hook payload over the service's limit (the image a Read gave back, a big
// file written) still tells its event: only what the deck doesn't need goes.
func TestBigHookPayload(t *testing.T) {
	big := strings.Repeat("x", desk.MaxPayload)
	for _, c := range []struct{ name, body, input string }{
		{"small", `{"hook_event_name":"PostToolUse","session_id":"t1","tool_name":"Read","tool_use_id":"tu","tool_input":{"a":"b"},"tool_response":"y"}`, `{"a":"b"}`},
		{"response", `{"hook_event_name":"PostToolUse","session_id":"t1","tool_name":"Read","tool_use_id":"tu","tool_input":{"a":"b"},"tool_response":"` + big + `"}`, `{"a":"b"}`},
		{"input", `{"hook_event_name":"PostToolUse","session_id":"t1","tool_name":"Read","tool_use_id":"tu","tool_input":{"content":"` + big + `"},"tool_response":"y"}`, ""},
	} {
		body := readHookPayload(strings.NewReader(c.body))
		ev, err := desk.ParseClaude(body)
		if err != nil || len(body) > desk.MaxPayload {
			t.Errorf("%s: %d bytes, %v", c.name, len(body), err)
			continue
		}
		if ev.Name != "PostToolUse" || ev.SessionID != "t1" || ev.ToolUseID != "tu" || string(ev.ToolInput) != c.input {
			t.Errorf("%s: event %s of %s, call %s, input %.40s", c.name, ev.Name, ev.SessionID, ev.ToolUseID, ev.ToolInput)
		}
	}
	// A request is never told without what it asks.
	ask := `{"hook_event_name":"PermissionRequest","session_id":"t1","tool_name":"Write","tool_input":{"content":"` + big + `"}}`
	if body := readHookPayload(strings.NewReader(ask)); body != nil {
		t.Errorf("a cut request of %d bytes", len(body))
	}
}
