package desk

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/inbox"
	runpkg "github.com/iamstedes/nido/backend/internal/desk/run"
)

// Direct send without `agentctl run`: a Claude Code session opened any way
// has an inbox of its own (package inbox). It takes text only: no slash
// command, no dialog's option, no unsent draft.

// Inboxes writes into sessions' own inboxes (inbox.Dir).
type Inboxes interface {
	Has(session string) bool
	// Send writes the message; nil does not say the session took it.
	Send(session, text string) error
	// List is the conversations open now (discover.go).
	List() []inbox.Open
	// Transcript is a session's conversation file, "" while there is none.
	Transcript(session string) string
	// Remember keeps what the session's own hook found in its environment
	// (the inbox socket and its token), for the systems whose inbox asks for it.
	Remember(session, socket, token string)
}

// InboxSocketHeader and InboxTokenHeader carry, from `agentctl hook` over the
// unix socket, CLAUDE_CODE_MESSAGING_SOCKET and CLAUDE_CODE_MESSAGING_TOKEN as
// the session's own hook sees them. The token is the key to the session's inbox
// (native Windows needs it to write there): the daemon keeps it in memory only
// and never returns, logs or journals it. Read only on the unix socket, never
// on the loopback listener, where any local program could post.
const (
	InboxSocketHeader = "X-Desk-Inbox-Socket"
	InboxTokenHeader  = "X-Desk-Inbox-Token"
)

// HeaderSafe reports whether v can travel as a header value: printable ASCII,
// bounded. A hook leaves out what fails, rather than lose its whole report.
func HeaderSafe(v string) bool {
	if v == "" || len(v) > 1024 {
		return false
	}
	for _, r := range v {
		if r < 0x20 || r > 0x7e {
			return false
		}
	}
	return true
}

// inboxWait is how long the deck waits to see the message in the transcript.
const inboxWait = 5 * time.Second

// slashCommand matches what the tool would run as a command when typed. A
// path such as /tmp/x is not one.
var slashCommand = regexp.MustCompile(`^/[A-Za-z][\w:-]*(\s|$)`)

// hasInbox reports whether s can be written to through its inbox. Called
// with d.mu held.
func (d *Desk) hasInbox(s *session) bool {
	id, ok := strings.CutPrefix(s.Key, api.HarnessClaude+":")
	return ok && d.inbox != nil && d.inbox.Has(id)
}

// holdsMessages: a session that skips its permission prompts keeps a
// message from elsewhere aside until someone allows it in the tool.
func holdsMessages(s *session) bool { return s.permMode == "bypassPermissions" }

// sendInbox writes t into the inbox of sess. handled is false when the
// session has none: the caller says why it can't be sent to.
func (d *Desk) sendInbox(sess api.Session, nodeID string, t api.TextRequest) (res api.TextResult, handled bool) {
	fallback := func(reason string) (api.TextResult, bool) {
		return api.TextResult{Status: "fallback", Fallback: "clipboard", Reason: reason}, true
	}
	d.inboxMu.Lock() // one at a time: each looks for its own line
	defer d.inboxMu.Unlock()

	d.mu.Lock()
	s := d.sessions[sess.Key]
	if s == nil || s.Ended || !d.hasInbox(s) {
		d.mu.Unlock()
		return api.TextResult{}, false
	}
	waiting, holds, transcript := d.awaitingAnswer(s), holdsMessages(s), s.root().transcript
	d.mu.Unlock()

	text, err := runpkg.Clean(t.Text)
	switch {
	case nodeID != sess.RootID:
		return fallback("this is a subagent: send to its main agent")
	case err != nil:
		return fallback(err.Error())
	case waiting:
		return fallback(errWaiting.Error())
	case holds:
		return fallback("this session skips permission prompts, so the tool would hold the message")
	case !t.Submit:
		return fallback("this session can't be given text without sending it")
	case slashCommand.MatchString(strings.TrimSpace(text)):
		return fallback("commands don't run in this session: start it with `agentctl run claude` to send them")
	}

	id := strings.TrimPrefix(sess.Key, api.HarnessClaude+":")
	if transcript == "" {
		transcript = d.inbox.Transcript(id)
	}
	var from int64
	if fi, err := os.Stat(transcript); err == nil {
		from = fi.Size()
	}
	if err := d.inbox.Send(id, text); err != nil && !errors.Is(err, inbox.ErrUnconfirmed) {
		return fallback(err.Error())
	}
	for deadline := time.Now().Add(d.inboxWait); ; time.Sleep(50 * time.Millisecond) {
		if transcript == "" { // its first message makes the file
			transcript = d.inbox.Transcript(id)
		}
		if tookIt(transcript, from, text) {
			return api.TextResult{Status: "sent"}, true
		}
		if !time.Now().Before(deadline) {
			return api.TextResult{Status: "fallback", Fallback: api.FallbackCheck,
				Reason: "the message was written but the session did not confirm it: check it before sending again"}, true
		}
	}
}

// tookIt reports whether the transcript, past offset from, records text as
// a message the session took into its queue.
func tookIt(transcript string, from int64, text string) bool {
	f, err := os.Open(transcript)
	if err != nil {
		return false
	}
	defer f.Close()
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return false
	}
	b, err := io.ReadAll(io.LimitReader(f, 8<<20))
	if err != nil {
		return false
	}
	for _, line := range bytes.Split(b, []byte("\n")) {
		var row struct {
			Type      string `json:"type"`
			Operation string `json:"operation"`
			Content   string `json:"content"`
		}
		if json.Unmarshal(line, &row) == nil && row.Type == "queue-operation" && row.Operation == "enqueue" &&
			strings.TrimSpace(row.Content) == strings.TrimSpace(text) {
			return true
		}
	}
	return false
}
