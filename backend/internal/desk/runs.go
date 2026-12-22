package desk

// Direct send to sessions the deck started (`agentctl run`, internal/desk/run):
// which session each run holds, and the daemon's connection to it.
//
// A run is tied to a session by the run id its SessionStart carries
// (X-Desk-Run, only from `agentctl hook` on the unix socket, and only for
// the program the run started: HookOwnsRun). A later SessionStart of the
// same run (/clear, /resume) moves the run to the new session. A daemon
// that starts while runs are already open asks each which session it holds
// (recover); it sends to such a run only after the session's next prompt or
// end of turn, since a dialog may have opened while nobody was listening.
// A session can be sent to only while exactly one live run holds it: none,
// or two (the same session resumed in two terminals), and the app gets
// fallback and keeps the draft.

import (
	"cmp"
	"errors"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
	runpkg "github.com/iamstedes/nido/backend/internal/desk/run"
)

// RunHeader carries, from `agentctl hook` over the unix socket, the run id
// of the `agentctl run` the tool runs in (NIDO_RUN). Read only on the
// unix socket.
const RunHeader = "X-Desk-Run"

// RunConn is the daemon's connection to one run (run.Client).
type RunConn interface {
	Send(text string, submit bool) error
	// Choose presses the key of option n (1 to 9): the answer to a question's dialog.
	Choose(option int) error
	// Reply types the person's own answer into that dialog's free-text field, then Enter.
	Reply(text string) error
	// Session is the session the run held when dialed, "" when unknown.
	Session() string
	Done() <-chan struct{}
	Close() error
}

// RunDialer connects to a run by its id.
type RunDialer func(id string) (RunConn, error)

// DialRun is the real dialer.
func DialRun(id string) (RunConn, error) {
	c, err := runpkg.Dial(id)
	if err != nil {
		return nil, err
	}
	return c, nil
}

type runLinks struct {
	dial     RunDialer
	onChange func() // the tree changed; called without mu held

	mu   sync.Mutex
	runs map[string]*runLink // run id -> link
	// recovering: the runs already open are still being asked for their
	// session, so no target is certain yet.
	recovering bool
}

type runLink struct {
	session string  // the session key the run holds now ("" after its SessionEnd)
	conn    RunConn // nil while dialing
	// unconfirmed: recovered after a restart; no prompt or end of turn of its
	// session seen since.
	unconfirmed bool

	// A run that announced itself and whose session has not reported yet
	// (Tree.PendingRuns): the first SessionStart ends it.
	pending bool
	program string
	cwd     string
	since   time.Time
}

func newRunLinks(dial RunDialer, onChange func()) *runLinks {
	return &runLinks{dial: dial, onChange: onChange, runs: map[string]*runLink{}}
}

// observe follows a hook event: SessionStart with a run id ties the run to
// the session; SessionEnd unties the session.
func (l *runLinks) observe(ev Event) {
	if l == nil || l.dial == nil {
		return
	}
	switch ev.Name {
	case "SessionStart":
		if runpkg.ValidID(ev.HookRun) {
			l.claim(ev.HookRun, ev.SessionKey())
		}
	case "UserPromptSubmit", "Stop":
		l.confirm(ev.SessionKey())
	case "SessionEnd":
		l.release(ev.SessionKey())
	}
}

// confirm trusts the recovered runs of session: it is at a prompt, so no
// dialog is open in its terminal.
func (l *runLinks) confirm(session string) {
	changed := false
	l.mu.Lock()
	for _, lk := range l.runs {
		if lk.session == session && lk.unconfirmed {
			lk.unconfirmed, changed = false, true
		}
	}
	l.mu.Unlock()
	if changed {
		l.onChange()
	}
}

// recover asks the runs already open (their ids) which session they hold.
// Runs a hook or an announcement reported meanwhile are left as they are.
func (l *runLinks) recover(ids []string) {
	defer func() {
		l.mu.Lock()
		l.recovering = false
		l.mu.Unlock()
		l.onChange()
	}()
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			conn, err := l.dial(id)
			if err != nil {
				return
			}
			session := conn.Session()
			l.mu.Lock()
			if l.runs[id] != nil || session == "" {
				l.mu.Unlock()
				conn.Close()
				return
			}
			lk := &runLink{session: session, conn: conn, unconfirmed: true}
			l.runs[id] = lk
			l.mu.Unlock()
			go l.follow(id, lk, conn)
		}()
	}
	wg.Wait()
}

// follow drops the link when its run ends (or its socket breaks).
func (l *runLinks) follow(id string, lk *runLink, conn RunConn) {
	<-conn.Done()
	l.mu.Lock()
	if l.runs[id] == lk {
		delete(l.runs, id)
	}
	l.mu.Unlock()
	l.onChange()
}

func (l *runLinks) claim(id, session string) {
	l.mu.Lock()
	if lk := l.runs[id]; lk != nil {
		lk.session, lk.pending, lk.unconfirmed = session, false, false
		l.mu.Unlock()
		l.onChange()
		return
	}
	lk := &runLink{session: session}
	l.runs[id] = lk
	l.mu.Unlock()
	l.connect(id, lk)
}

// announce records a run that started and has not reported a session yet,
// and connects to it (its end is then known). A run already known (it
// announced twice, or its SessionStart was quicker) is left as it is.
func (l *runLinks) announce(id, program, cwd string, at time.Time) {
	if l == nil || l.dial == nil {
		return
	}
	l.mu.Lock()
	if l.runs[id] != nil {
		l.mu.Unlock()
		return
	}
	lk := &runLink{pending: true, program: program, cwd: cwd, since: at}
	l.runs[id] = lk
	l.mu.Unlock()
	l.onChange()
	l.connect(id, lk)
}

// pendingRuns are the runs announced and not reported yet, oldest first.
func (l *runLinks) pendingRuns() []api.PendingRun {
	out := []api.PendingRun{}
	if l == nil {
		return out
	}
	l.mu.Lock()
	for id, lk := range l.runs {
		if lk.pending {
			out = append(out, api.PendingRun{ID: id, Program: lk.program, Cwd: lk.cwd,
				Folder: filepath.Base(lk.cwd), Since: lk.since})
		}
	}
	l.mu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Since.Equal(out[j].Since) {
			return out[i].Since.Before(out[j].Since)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// cleanProgram is the file name of what a run runs, for display: no path,
// no control characters, at most 40 runes. "" when nothing is left.
func cleanProgram(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if i := strings.LastIndexAny(s, `/\`); i >= 0 {
		s = s[i+1:]
	}
	if r := []rune(s); len(r) > 40 {
		s = string(r[:40])
	}
	return s
}

// connect dials run id for lk and follows it until it ends.
func (l *runLinks) connect(id string, lk *runLink) {
	go func() {
		conn, err := l.dial(id)
		l.mu.Lock()
		if err != nil || l.runs[id] != lk {
			// A failed dial drops its link: it no longer makes the
			// session's target uncertain (target counts pending links).
			if l.runs[id] == lk {
				delete(l.runs, id)
			}
			l.mu.Unlock()
			if conn != nil {
				conn.Close()
			}
			l.onChange()
			return
		}
		lk.conn = conn
		l.mu.Unlock()
		l.onChange()
		l.follow(id, lk, conn)
	}()
}

func (l *runLinks) release(session string) {
	changed := false
	l.mu.Lock()
	for _, lk := range l.runs {
		if lk.session == session {
			lk.session, changed = "", true
		}
	}
	l.mu.Unlock()
	if changed {
		l.onChange()
	}
}

var (
	errNoRun = errors.New("the deck can't send to this session yet: the app copies the text, you paste it. " +
		"Sessions started with `agentctl run claude` take it directly")
	// errWaiting: typing now could answer a dialog in the terminal (a "1"
	// and Enter approve a tool): approvals stay apart from dictated text.
	errWaiting    = errors.New("a tool approval or a question is waiting in this session: answer it first, then send")
	errConnecting = errors.New("a terminal is connecting to this session: try again in a moment")
	errTwoRuns    = errors.New("this session is open in two `agentctl run` terminals: the deck can't tell which one to type into")
	errRecovered  = errors.New("the deck restarted: it sends to this session again after its next prompt or end of turn")
)

// blockOf is the SendBlock of an error of target.
func blockOf(err error) string {
	switch {
	case errors.Is(err, errTwoRuns):
		return api.BlockTwoRuns
	case errors.Is(err, errConnecting):
		return api.BlockConnecting
	case errors.Is(err, errRecovered):
		return api.BlockRestarted
	}
	return api.BlockNotRun
}

// target is the one live run that holds session. A run still connecting
// (its SessionStart came, its dial hasn't finished) counts: while one is,
// the target isn't certain and nothing is sent.
func (l *runLinks) target(session string) (RunConn, error) {
	if l == nil {
		return nil, errNoRun
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.recovering {
		return nil, errConnecting
	}
	var found RunConn
	live, pending := 0, 0
	unconfirmed := false
	for _, lk := range l.runs {
		if lk.session != session {
			continue
		}
		if lk.conn == nil {
			pending++
			continue
		}
		select {
		case <-lk.conn.Done():
			continue
		default:
		}
		found, unconfirmed = lk.conn, lk.unconfirmed
		live++
	}
	switch {
	case live > 1 || live == 1 && pending > 0:
		return nil, errTwoRuns
	case pending > 0:
		return nil, errConnecting
	case live == 0:
		return nil, errNoRun
	case unconfirmed:
		return nil, errRecovered
	}
	return found, nil
}

// sendable reports whether target would find the run.
func (l *runLinks) sendable(session string) bool {
	_, err := l.target(session)
	return err == nil
}

// awaitingAnswer reports whether the session shows a tool approval or a
// question: an open request in the broker, or a node in needs_attention
// for a permission (also once the deck's hold expired: the dialog is still
// in the terminal) or a question. "input" and "error" don't block. The
// caller holds d.mu.
func (d *Desk) awaitingAnswer(s *session) bool {
	if s.waitingOnYou() {
		return true
	}
	for _, p := range d.perms {
		if p.State == api.PermOpen && p.SessionKey == s.Key {
			return true
		}
	}
	return false
}

// sendText gives a confirmed message to the session of node id: typed through
// its run, or else written into its inbox. Only "sent" means it arrived, once.
func (d *Desk) sendText(sess api.Session, nodeID string, t api.TextRequest) api.TextResult {
	fallback := func(reason string) api.TextResult {
		return api.TextResult{Status: "fallback", Fallback: "clipboard", Reason: reason}
	}
	if sess.Ended {
		return fallback("the session has ended")
	}
	conn, err := d.runs.target(sess.Key)
	if err != nil {
		// No run holds it: its own inbox, if it has one. A command for a run
		// not yet confirmed again waits for that run, which can type it.
		if !errors.Is(err, errRecovered) || !slashCommand.MatchString(strings.TrimSpace(t.Text)) {
			if r, handled := d.sendInbox(sess, nodeID, t); handled {
				return r
			}
		}
		return fallback(err.Error())
	}
	if nodeID != sess.RootID {
		return fallback("this is a subagent: send to its main agent")
	}
	if _, err := runpkg.Clean(t.Text); err != nil {
		return fallback(err.Error())
	}
	// The session as it is now (sess is a copy taken before), checked last
	// so the gap to the write is small. d.mu is not held during Send.
	d.mu.Lock()
	s := d.sessions[sess.Key]
	ended, waiting := s == nil || s.Ended, s != nil && d.awaitingAnswer(s)
	d.mu.Unlock()
	switch {
	case ended:
		return fallback("the session has ended")
	case waiting:
		return fallback(errWaiting.Error())
	}
	err = conn.Send(t.Text, t.Submit)
	var refused *runpkg.RefusedError
	switch {
	case err == nil:
		return api.TextResult{Status: "sent"}
	case errors.Is(err, runpkg.ErrUnconfirmed):
		return fallback(err.Error())
	case errors.As(err, &refused):
		return fallback("the session's terminal refused the text: " + refused.Msg)
	}
	return fallback(runpkg.ErrGone.Error())
}

// choiceBlock says why the answer c cannot be typed now, or "" when it can. It is the guard of the
// one thing the deck types that is not a message: the answer to a question's dialog. The same
// keys approve a tool in a permission dialog, so every doubt is a no: the exact question
// the person saw must still be the one open, it must be the only thing waiting in the session, and
// no tool approval may be open. Call with d.mu held.
func (d *Desk) choiceBlock(s *session, nodeID string, c api.ChoiceRequest) string {
	if s == nil || s.Ended {
		return "the session has ended"
	}
	n := s.byID[nodeID]
	if n == nil || n.State != api.NeedsAttention || n.Attention == nil || n.Attention.Kind != "question" {
		return "this agent is not asking a question now"
	}
	if n.Attention.Title != c.Question {
		return "the question changed: look at it again"
	}
	if n.Attention.Detail != c.Detail {
		return "the options changed: look at them again"
	}
	if !n.pickOne {
		return "this question has several parts or takes several answers: answer it in the tool"
	}
	options := 0
	for _, l := range strings.Split(n.Attention.Detail, "\n") {
		if strings.TrimSpace(l) != "" {
			options++
		}
	}
	switch {
	case options == 0:
		return "the question came with no options: answer it in the tool"
	case c.Text == "" && (c.Option < 1 || c.Option > options || c.Option > 9):
		return "that option is not in the list"
	case c.Text != "" && (!n.freeText || n.askID == ""):
		return "this question can't be given an answer of your own from here: answer it in the tool"
	}
	for _, x := range s.nodes {
		if len(x.asks) > 0 {
			return "a tool approval is open in this session: answer it first"
		}
		if x.ID != nodeID && x.State == api.NeedsAttention {
			return "more than one thing waits in this session: answer in the tool"
		}
	}
	for _, p := range d.perms {
		if p.State == api.PermOpen && p.SessionKey == s.Key {
			return "a tool approval is open in this session: answer it first"
		}
	}
	return ""
}

// chooseOption answers the question that node nodeID asks, in the terminal of its session
// (`agentctl run`): the key of an option, or the person's own text. Only "sent" means it arrived,
// once; the answer to the question shows when the tool reports it.
func (d *Desk) chooseOption(sess api.Session, nodeID string, c api.ChoiceRequest) api.ChoiceResult {
	no := func(reason string) api.ChoiceResult { return api.ChoiceResult{Status: "not_sent", Reason: reason} }
	if sess.Ended {
		return no("the session has ended")
	}
	if c.Text != "" {
		text, err := runpkg.Clean(c.Text)
		if err != nil {
			return no(err.Error())
		}
		c.Text = text
	}
	conn, err := d.runs.target(sess.Key)
	if err != nil {
		return no(err.Error())
	}
	d.mu.Lock()
	s := d.sessions[sess.Key]
	reason := d.choiceBlock(s, nodeID, c)
	var log, askID string
	if reason == "" {
		n := s.byID[nodeID]
		log, askID = cmp.Or(n.transcript, s.root().transcript), n.askID
	}
	d.mu.Unlock()
	if reason != "" {
		return no(reason)
	}
	// A question closed with Esc in the terminal tells no hook: only the session's log does. Read
	// outside the lock. Text needs the log to show the question open: with Enter after it, it would
	// otherwise go to the session as a new message.
	switch asked, closed := questionInLog(log, askID); {
	case closed:
		return no("the question is no longer open: it was answered or closed in the terminal")
	case c.Text != "" && !asked:
		return no("the deck can't check that the question is still open: answer in the terminal")
	}
	// The session as it is now, checked last so the gap to the write is small. One answer per
	// question: a second press would land in the session's prompt.
	d.mu.Lock()
	reason = d.choiceBlock(d.sessions[sess.Key], nodeID, c)
	var n *node
	if reason == "" {
		n = d.sessions[sess.Key].byID[nodeID]
		switch {
		case n.askID != askID:
			reason = "the question changed: look at it again"
		case n.answered:
			reason = "an answer to this question was already sent: look at the terminal"
		default:
			n.answered = true
		}
	}
	d.mu.Unlock()
	if reason != "" {
		return no(reason)
	}
	if c.Text != "" {
		err = conn.Reply(c.Text)
	} else {
		err = conn.Choose(c.Option)
	}
	var refused *runpkg.RefusedError
	switch {
	case err == nil:
		return api.ChoiceResult{Status: "sent"}
	case errors.Is(err, runpkg.ErrUnconfirmed):
		return no(err.Error())
	}
	// Nothing was submitted: the person can try again.
	d.mu.Lock()
	if n.askID == askID {
		n.answered = false
	}
	d.mu.Unlock()
	switch {
	case errors.As(err, &refused) && strings.HasPrefix(refused.Msg, "unknown op"):
		return no("this terminal was opened by an older version: answer there")
	case errors.As(err, &refused):
		return no("the session's terminal refused the answer: " + refused.Msg)
	}
	return no(runpkg.ErrGone.Error())
}

// AnnounceRun takes what `agentctl run` says when it starts (POST
// /desk/v1/runs): the run is listed as pending until its session reports.
// It refuses an id that is not a run id and a folder that is not absolute.
func (d *Desk) AnnounceRun(a api.RunAnnounce) error {
	cwd := filepath.Clean(a.Cwd)
	prog := cleanProgram(a.Program)
	switch {
	case !runpkg.ValidID(a.Run):
		return errors.New("run must be a run id")
	case a.Cwd == "" || len(a.Cwd) > 4096 || !filepath.IsAbs(cwd) || strings.ContainsAny(a.Cwd, "\x00\n\r"):
		return errors.New("cwd must be an absolute folder")
	case prog == "":
		return errors.New("program is missing")
	}
	d.runs.announce(a.Run, prog, cwd, d.now())
	return nil
}
