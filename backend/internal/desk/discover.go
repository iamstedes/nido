package desk

import (
	"bytes"
	"io"
	"os"
	"strings"

	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/claudelog"
	"github.com/iamstedes/nido/backend/internal/desk/inbox"
	"github.com/iamstedes/nido/backend/internal/desk/secrets"
	"github.com/iamstedes/nido/backend/internal/desk/wording"
)

// Sessions already open. A hook tells of a session only when something
// happens in it, so one opened before the deck, or idle since the daemon
// started, would be missing: Claude Code's own list of open sessions names
// it. Such a session is "seen": the deck knows it is there, whether it
// works, and can write to its inbox; approvals and subagents come with hooks.

// discover brings the seen sessions up to date.
func (d *Desk) discover() {
	if d.inbox == nil {
		return
	}
	open := d.inbox.List()
	d.exec(func() {
		now := d.now()
		live := map[string]bool{}
		for _, o := range open {
			key := api.HarnessClaude + ":" + o.ID
			live[key] = true
			d.mu.Lock()
			s := d.sessions[key]
			d.mu.Unlock()
			if s == nil {
				s = d.newSeen(key, o) // reads files: without d.mu
				d.mu.Lock()
				d.sessions[key], d.dirty = s, true
				d.mu.Unlock()
				continue
			}
			d.mu.Lock()
			read := false
			if o.PID > 0 && s.PID != o.PID { // the list knows the session's process, hooks or not
				s.PID, d.dirty = o.PID, true
			}
			if s.seen {
				s.lastEvent = now // open: not to be dropped as quiet
				// The transcript appears with the first message, and its
				// permission mode may change from one turn to the next.
				read = d.seenState(s, o) || s.root().transcript == ""
			}
			d.mu.Unlock()
			if read {
				d.readSeen(s, o.ID)
			}
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		for key, s := range d.sessions {
			if s.seen && !live[key] { // closed: nothing is left to say about it
				for _, n := range s.nodes {
					delete(d.usage, n.ID) // its transcript reader, as sweep does
				}
				delete(d.sessions, key)
				d.dirty = true
			}
		}
	})
}

// seenState is what the list says of a session no hook has told of; true
// when it changed. Call with mu held.
func (d *Desk) seenState(s *session, o inbox.Open) bool {
	state := api.Idle
	if o.Busy {
		state = api.Working
	}
	at := o.Updated
	if at.IsZero() {
		at = d.now()
	}
	root := s.root()
	if root.State == state {
		return false
	}
	setState(root, state, at)
	s.LastActive, d.dirty = at, true
	return true
}

// newSeen is a session found open, named from its transcript.
func (d *Desk) newSeen(key string, o inbox.Open) *session {
	now := d.now()
	started, at := o.Started, o.Updated
	if started.IsZero() {
		started = now
	}
	if at.IsZero() {
		at = started
	}
	s := &session{Session: api.Session{Key: key, Harness: api.HarnessClaude, Surface: surfaceOfEntrypoint(o.Entrypoint),
		RootID: key, StartedAt: started, LastActive: at, Cwd: o.Cwd, Folder: baseName(o.Cwd), PID: o.PID},
		byID: map[string]*node{}, launched: map[string]spawn{}, archived: map[string]archivedUse{},
		seen: true, lastEvent: now, entrypoint: o.Entrypoint}
	root := &node{Node: api.Node{ID: key, SessionKey: key, AgentType: "main", Role: api.RoleMain,
		State: api.Idle, StateSince: at, CostExact: true, StartedAt: started}}
	if o.Busy {
		root.State = api.Working
	}
	s.nodes = []*node{root}
	s.byID[key] = root
	d.readSeen(s, o.ID)
	return s
}

// readSeen names a seen session from its transcript, once it has one. Call
// without mu: it reads files.
func (d *Desk) readSeen(s *session, id string) {
	path := d.inbox.Transcript(id)
	about, ok := claudelog.ReadAbout(path)
	if !ok {
		return
	}
	mode := lastPermissionMode(path)
	title := wording.Clip(secrets.String(wording.OneLine(about.Title)), 200)
	// A message from the inbox is no task the person typed.
	task := wording.OneLine(about.Prompt)
	if strings.HasPrefix(task, "Another Claude session") {
		task = ""
	}
	task = wording.Clip(secrets.String(task), 200)

	d.mu.Lock()
	defer d.mu.Unlock()
	root := s.root()
	if root.transcript != path {
		root.transcript, d.dirty = path, true
	}
	if mode != "" {
		s.permMode = mode
	}
	if title != "" && s.Title == "" {
		s.Title, d.dirty = title, true
	}
	if task != "" && root.Title != task {
		root.Title, d.dirty = task, true
	}
}

// lastPermissionMode is the last permission mode the transcript records.
func lastPermissionMode(transcript string) string {
	f, err := os.Open(transcript)
	if err != nil {
		return ""
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > entrypointScan {
		if _, err := f.Seek(-entrypointScan, io.SeekEnd); err != nil {
			return ""
		}
	}
	b, err := io.ReadAll(io.LimitReader(f, entrypointScan))
	if err != nil {
		return ""
	}
	const field = `"permissionMode":"`
	i := bytes.LastIndex(b, []byte(field))
	if i < 0 {
		return ""
	}
	v, _, ok := bytes.Cut(b[i+len(field):], []byte(`"`))
	if !ok || len(v) > 64 {
		return ""
	}
	return string(v)
}
