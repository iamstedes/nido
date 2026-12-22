package cli

import (
	"bytes"
	"encoding/json"
	"flag"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk"
	"github.com/iamstedes/nido/backend/internal/desk/api"
	deskrun "github.com/iamstedes/nido/backend/internal/desk/run"
)

// ---- agentctl hook claude|codex ----------------------------------------

// deskHookCmd is `agentctl hook claude|codex`: a command hook. It sends the
// payload on stdin to the service; for a PermissionRequest it waits for the
// deck's decision and prints it. It never fails: it always exits 0, within
// 2 seconds when the service isn't there, and prints nothing but a decision.
func deskHookCmd(args []string) int {
	tool := args[0]
	fs := flag.NewFlagSet("hook "+tool, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	sock := fs.String("socket", "", "the service's unix socket (default: the data folder's)")
	_ = fs.Parse(args[1:])
	body := readHookPayload(os.Stdin)
	if len(bytes.TrimSpace(body)) == 0 {
		return 0
	}
	if out := forwardHook(tool, body, *sock); len(out) > 0 {
		os.Stdout.Write(out)
		os.Stdout.Write([]byte("\n"))
	}
	return 0
}

// maxHookInput bounds what a hook reads of its payload.
const maxHookInput = 64 << 20

// readHookPayload reads a hook's payload and makes it fit the service's limit
// (desk.MaxPayload): a tool's answer can hold an image, its input a whole
// file, and cut JSON would lose the event. nil: nothing to send. A permission
// request keeps its input or isn't sent: the tool asks in its own dialog.
func readHookPayload(r io.Reader) []byte {
	body, _ := io.ReadAll(io.LimitReader(r, maxHookInput))
	if len(body) <= desk.MaxPayload {
		return body
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(body, &m) != nil {
		return nil
	}
	drop := []string{"tool_response", "tool_input"}
	if string(m["hook_event_name"]) == `"PermissionRequest"` {
		drop = nil
	}
	for _, k := range drop {
		delete(m, k)
		if b, err := json.Marshal(m); err == nil && len(b) <= desk.MaxPayload {
			return b
		}
	}
	return nil
}

// forwardHook posts a hook payload to the service and returns its answer
// (empty: nothing to print).
func forwardHook(tool string, body []byte, sock string) []byte {
	var head struct {
		Name    string `json:"hook_event_name"`
		Session string `json:"session_id"`
	}
	_ = json.Unmarshal(body, &head)
	// A permission request waits for the deck (45 s by default, D5); the
	// tool's own hook timeout (90 s, set by install-hooks) is the bound.
	wait := 2 * time.Second
	if head.Name == "PermissionRequest" {
		wait = 10 * time.Minute
	}
	claim := func(run, chain string) bool { return claimRun(run, tool, head.Session, chain) }
	answer, err := serviceClient(sock, wait).Do(hookRequest(tool, head.Name, body, desk.HookChain, claim))
	if err != nil {
		return nil // no service: the tool goes on by itself
	}
	defer answer.Body.Close()
	decision, err := io.ReadAll(io.LimitReader(answer.Body, 64<<10))
	if err != nil || answer.StatusCode != http.StatusOK || !json.Valid(decision) {
		return nil
	}
	return bytes.TrimSpace(decision)
}

// hookRequest is the POST of a hook payload to the service. At the start
// of a session, and for Codex of a prompt (reading the process table is slow
// on a Mac, and Claude waits for the hook), it names the processes above the hook, read now
// while the hook's shell still runs (chain: desk.HookChain), so the deck
// finds the session's process even when `claude agents` can't say (a test
// deck, Codex). Under `agentctl run`, a SessionStart also names the run, if
// claim says the run is this program's (claimRun).
func hookRequest(tool, event string, body []byte, chain func() string, claim func(run, chain string) bool) *http.Request {
	req, _ := http.NewRequest(http.MethodPost, "http://agentd/desk/v1/hooks/"+tool, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	var above string
	if event == "SessionStart" || event == "UserPromptSubmit" && tool != api.HarnessClaude {
		if above = chain(); above != "" {
			req.Header.Set(desk.HookChainHeader, above)
		}
	}
	// The session's inbox socket and key, which only its own hooks are given
	// (cross-session messaging: native Windows writes to the inbox with them).
	if tool == api.HarnessClaude {
		sock, tok := os.Getenv("CLAUDE_CODE_MESSAGING_SOCKET"), os.Getenv("CLAUDE_CODE_MESSAGING_TOKEN")
		if desk.HeaderSafe(sock) && desk.HeaderSafe(tok) {
			req.Header.Set(desk.InboxSocketHeader, sock)
			req.Header.Set(desk.InboxTokenHeader, tok)
		}
	}
	// under agentctl run (run.go)
	if id := os.Getenv(deskrun.EnvRun); event == "SessionStart" && deskrun.ValidID(id) && claim(id, above) {
		req.Header.Set(desk.RunHeader, id)
	}
	return req
}

// claimRun ties run id to the session whose SessionStart this is: only when
// the hook is of the program the run started (not of a `claude -p` that
// Claude runs inside it). It also tells the run its session, so a daemon
// started later learns it.
func claimRun(id, tool, sessionID, chain string) bool {
	c, err := deskrun.Dial(id)
	if err != nil {
		return false
	}
	defer c.Close()
	if !desk.HookOwnsRun(chain, c.PID(), tool) {
		return false
	}
	_ = c.Report(tool + ":" + sessionID) // a run of an older agentctl refuses it
	return true
}
