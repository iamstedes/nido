// Package inbox writes into the message socket a running Claude Code session
// opens for itself (cross-session messaging,
// https://code.claude.com/docs/en/cross-session-messaging). It reaches a
// session however it was started, without typing into its terminal.
//
// Claude reads such a message as coming from another session, not from the
// person: it approves nothing and a slash command in it does not run.
//
// The socket is found in <config>/sessions/<pid>.json, one file per live
// session. A session can be open with no inbox this package can write to (on
// Windows none has one yet): it is listed, and never sent to. That file is not documented: when it is missing or its shape
// changes, no session is found and the deck falls back to the clipboard.
package inbox

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// ErrGone: no single live session with that id has an inbox.
var ErrGone = errors.New("the session's inbox is gone")

// ErrUnconfirmed: writing stopped after it began. The session may have the
// message, whole or not: nobody may take it for not sent.
var ErrUnconfirmed = errors.New("the session's inbox did not take the message in time")

// cacheFor is how long one reading of the sessions folder answers Has.
const cacheFor = time.Second

// Open is one session Claude Code has open now.
type Open struct {
	ID         string
	PID        int
	Cwd        string
	Entrypoint string // "cli", "claude-desktop", …
	Busy       bool   // it is working
	Started    time.Time
	Updated    time.Time // its status changed
	socket     string
	kind       string
}

// The two questions about a session's file, apart: is the session open, and
// can its inbox be written to. Tests replace them.
var isOpen, canWrite = sessionOpen, usable

// startSlack is how much later than its session's start a process may be born
// and still be that session's: the two times are not taken together.
const startSlack = 5 * time.Second

// bornFor reports whether a process born at created can be the one of a
// session started at startedMs: a later one only took over the same pid.
func bornFor(created time.Time, startedMs int64) bool {
	return startedMs > 0 && !created.IsZero() && !created.After(time.UnixMilli(startedMs).Add(startSlack))
}

// maxCreds bounds how many sessions' credentials are kept.
const maxCreds = 256

// cred is what a session's own hook handed over: where its inbox is and the
// key that opens it.
type cred struct {
	socket, token string
	at            time.Time
}

// Dir reads the sessions of one Claude Code config folder.
type Dir struct {
	dir      string // the sessions folder
	projects string // the transcripts

	// needToken: the inbox answers only to a connection that opens with the
	// session's token (native Windows). Tests set it.
	needToken bool
	dial      func(path string, timeout time.Duration) (io.WriteCloser, error)

	mu    sync.Mutex
	found map[string]Open // session id -> session
	at    time.Time

	credMu sync.Mutex      // apart from mu: scan runs with mu held and asks for creds
	creds  map[string]cred // session id -> what its hook said
}

// Remember keeps what a session's own hook saw in its environment
// (CLAUDE_CODE_MESSAGING_SOCKET and CLAUDE_CODE_MESSAGING_TOKEN), so Send can
// open a socket that asks for the token. A call without both is ignored.
func (d *Dir) Remember(session, socket, token string) {
	if !idRe.MatchString(session) || socket == "" || token == "" || len(token) > 512 || len(socket) > 1024 {
		return
	}
	d.credMu.Lock()
	if d.creds == nil {
		d.creds = map[string]cred{}
	}
	if _, ok := d.creds[session]; !ok && len(d.creds) >= maxCreds {
		oldest, first := "", true
		for id, c := range d.creds {
			if first || c.at.Before(d.creds[oldest].at) {
				oldest, first = id, false
			}
		}
		delete(d.creds, oldest)
	}
	d.creds[session] = cred{socket: socket, token: token, at: time.Now()}
	d.credMu.Unlock()
	d.mu.Lock()
	d.at = time.Time{} // read the sessions again at the next question
	d.mu.Unlock()
}

// credFor is what the hook of session said, if it is of the session as it is
// now: a resumed or restarted session has a new socket and token, and what
// was said before it started is not its.
func (d *Dir) credFor(session string, started time.Time) (cred, bool) {
	d.credMu.Lock()
	defer d.credMu.Unlock()
	c, ok := d.creds[session]
	if !ok || started.IsZero() || c.at.Add(startSlack).Before(started) {
		return cred{}, false
	}
	return c, true
}

// pipePrefix starts the path of a Windows named pipe.
const pipePrefix = `\\.\pipe\`

// isPipeName reports whether p is the name of a local named pipe: the only
// kind of path the deck opens on Windows.
func isPipeName(p string) bool {
	rest, ok := strings.CutPrefix(p, pipePrefix)
	return ok && rest != "" && len(p) <= 256 && !strings.ContainsAny(rest, "/\x00") && !strings.Contains(rest, "..")
}

// New reads configDir's sessions; "": $CLAUDE_CONFIG_DIR, else ~/.claude.
func New(configDir string) *Dir {
	if configDir == "" {
		configDir = os.Getenv("CLAUDE_CONFIG_DIR")
	}
	if configDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return &Dir{needToken: tokenRequired}
		}
		configDir = filepath.Join(home, ".claude")
	}
	return &Dir{dir: filepath.Join(configDir, "sessions"), projects: filepath.Join(configDir, "projects"), needToken: tokenRequired}
}

// Has reports whether session has an inbox now.
func (d *Dir) Has(session string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.found == nil || time.Since(d.at) >= cacheFor {
		d.found, d.at = d.scan(), time.Now()
	}
	return d.found[session].socket != ""
}

// List is the conversations a person has open: not the ones a program runs.
func (d *Dir) List() []Open {
	var out []Open
	for _, s := range d.scan() {
		if (s.kind == "" || s.kind == "interactive") && !strings.HasPrefix(s.Entrypoint, "sdk") {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Transcript is the file session's conversation is written to, "" while
// there is none (a session with no message yet).
func (d *Dir) Transcript(session string) string {
	if d.projects == "" || !idRe.MatchString(session) {
		return ""
	}
	m, err := filepath.Glob(filepath.Join(d.projects, "*", session+".jsonl"))
	if err != nil || len(m) != 1 {
		return ""
	}
	return m[0]
}

// Send writes text as one message into session's inbox. A nil error says it
// was written, not that the session took it: the caller checks that.
// ErrUnconfirmed says it may have been; with any other error it was not.
func (d *Dir) Send(session, text string) error {
	open := d.scan()[session] // read again: never to where the session was
	sock := open.socket
	if sock == "" {
		return ErrGone
	}
	line, err := json.Marshal(map[string]any{"type": "user",
		"message": map[string]string{"role": "user", "content": text}})
	if err != nil {
		return err
	}
	line = append(line, '\n')
	if d.needToken {
		c, ok := d.credFor(session, open.Started)
		if !ok {
			return ErrGone
		}
		auth, err := json.Marshal(map[string]string{"type": "auth", "token": c.token})
		if err != nil {
			return err
		}
		line = append(append(auth, '\n'), line...)
	}
	dial := d.dial
	if dial == nil {
		dial = dialInbox
	}
	c, err := dial(sock, 2*time.Second)
	if err != nil {
		return ErrGone
	}
	defer c.Close()
	n, err := c.Write(line)
	if err != nil && n > 0 {
		return ErrUnconfirmed
	}
	return err
}

// scan is every open session with exactly one live process; socket is "" for
// one whose inbox can't be written to.
func (d *Dir) scan() map[string]Open {
	out := map[string]Open{}
	if d.dir == "" {
		return out
	}
	files, err := os.ReadDir(d.dir)
	if err != nil {
		return out
	}
	twice := map[string]bool{}
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(d.dir, f.Name()))
		if err != nil {
			continue
		}
		var s struct {
			PID        int    `json:"pid"`
			ID         string `json:"sessionId"`
			Socket     string `json:"messagingSocketPath"`
			Cwd        string `json:"cwd"`
			Entrypoint string `json:"entrypoint"`
			Kind       string `json:"kind"`
			Status     string `json:"status"`
			StartedAt  int64  `json:"startedAt"`
			UpdatedAt  int64  `json:"statusUpdatedAt"`
		}
		if json.Unmarshal(b, &s) != nil || !idRe.MatchString(s.ID) || s.PID <= 0 || !isOpen(s.PID, s.Socket, s.StartedAt) {
			continue
		}
		started := millis(s.StartedAt)
		if d.needToken { // the hook's own socket and token, or nothing
			c, ok := d.credFor(s.ID, started)
			s.Socket = c.socket
			if !ok {
				s.Socket = ""
			}
		}
		if s.Socket != "" && !canWrite(s.PID, s.Socket) {
			s.Socket = ""
		}
		if _, ok := out[s.ID]; ok {
			twice[s.ID] = true
		}
		out[s.ID] = Open{ID: s.ID, PID: s.PID, Cwd: s.Cwd, Entrypoint: s.Entrypoint, Busy: s.Status == "busy",
			Started: started, Updated: millis(s.UpdatedAt), socket: s.Socket, kind: s.Kind}
	}
	for id := range twice { // two processes on one conversation: which one is not certain
		delete(out, id)
	}
	return out
}

func millis(ms int64) time.Time {
	if ms <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms).UTC()
}

var idRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
