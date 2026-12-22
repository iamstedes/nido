package run

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"time"
)

type request struct {
	Op      string `json:"op"` // hello | send | choose | reply | session
	Text    string `json:"text,omitempty"`
	Submit  bool   `json:"submit,omitempty"`
	Option  int    `json:"option,omitempty"`  // choose: 1 to 9
	Session string `json:"session,omitempty"` // session: the key the program's hook reported
}

type reply struct {
	OK      bool   `json:"ok"`
	Run     string `json:"run,omitempty"`
	PID     int    `json:"pid,omitempty"`
	Session string `json:"session,omitempty"` // hello: the session the run holds, if known
	Code    string `json:"code,omitempty"`    // invalid | not_ready | write
	Error   string `json:"error,omitempty"`
}

const maxLine = 64 << 10

// Server is a run's socket: it types the daemon's messages into Terminal.
type Server struct {
	id   string
	path string
	pid  int
	term *Terminal
	ln   net.Listener

	mu      sync.Mutex
	conns   map[net.Conn]bool
	closed  bool
	session string // the session the program holds, as its SessionStart hook said
}

// Listen opens run id's socket, readable and writable by this user only.
func Listen(id string) (*Server, error) {
	if !ValidID(id) {
		return nil, fmt.Errorf("bad run id %q", id)
	}
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		return nil, err
	}
	_ = os.Chmod(Dir(), 0o700)
	path := SocketPath(id)
	if _, err := os.Lstat(path); err == nil {
		return nil, fmt.Errorf("%s already exists", path)
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil && !isWindows {
		ln.Close()
		os.Remove(path)
		return nil, err
	}
	return &Server{id: id, path: path, ln: ln, conns: map[net.Conn]bool{}}, nil
}

// Path is the socket's file.
func (s *Server) Path() string { return s.path }

// Serve answers the daemon until Close: messages go to term, hello
// reports pid (the program's).
func (s *Server) Serve(term *Terminal, pid int) {
	s.mu.Lock()
	s.term, s.pid = term, pid
	s.mu.Unlock()
	for {
		c, err := s.ln.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			c.Close()
			return
		}
		s.conns[c] = true
		s.mu.Unlock()
		go s.handle(c)
	}
}

func (s *Server) handle(c net.Conn) {
	defer func() {
		s.mu.Lock()
		delete(s.conns, c)
		s.mu.Unlock()
		c.Close()
	}()
	sc := bufio.NewScanner(c)
	sc.Buffer(make([]byte, 4096), maxLine)
	enc := json.NewEncoder(c)
	for sc.Scan() {
		var req request
		var rep reply
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			rep = reply{Code: "invalid", Error: "bad request"}
		} else {
			switch req.Op {
			case "hello":
				s.mu.Lock()
				rep = reply{OK: true, Run: s.id, PID: s.pid, Session: s.session}
				s.mu.Unlock()
			case "session":
				if !ValidSession(req.Session) {
					rep = reply{Code: "invalid", Error: "bad session key"}
					break
				}
				s.mu.Lock()
				s.session = req.Session
				s.mu.Unlock()
				rep = reply{OK: true}
			case "send":
				rep = s.send(req)
			case "choose":
				rep = s.choose(req)
			case "reply":
				rep = s.typeAnswer(req)
			default:
				rep = reply{Code: "invalid", Error: "unknown op " + req.Op}
			}
		}
		_ = c.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if err := enc.Encode(rep); err != nil {
			return
		}
	}
}

func (s *Server) send(req request) reply {
	err := s.term.Type(req.Text, req.Submit)
	switch {
	case err == nil:
		return reply{OK: true}
	case errors.Is(err, ErrNotReady):
		return reply{Code: "not_ready", Error: err.Error()}
	case errors.Is(err, ErrEmpty), errors.Is(err, ErrTooLong), errors.Is(err, ErrEncoding), errors.Is(err, ErrControl):
		return reply{Code: "invalid", Error: err.Error()}
	}
	return reply{Code: "write", Error: err.Error()}
}

func (s *Server) choose(req request) reply {
	switch err := s.term.Choose(req.Option); {
	case err == nil:
		return reply{OK: true}
	case errors.Is(err, ErrOption):
		return reply{Code: "invalid", Error: err.Error()}
	default:
		return reply{Code: "write", Error: err.Error()}
	}
}

func (s *Server) typeAnswer(req request) reply {
	err := s.term.Reply(req.Text)
	switch {
	case err == nil:
		return reply{OK: true}
	case errors.Is(err, ErrNotReady):
		return reply{Code: "not_ready", Error: err.Error()}
	case errors.Is(err, ErrNoField):
		return reply{Code: "no_field", Error: err.Error()}
	case errors.Is(err, ErrEmpty), errors.Is(err, ErrTooLong), errors.Is(err, ErrEncoding), errors.Is(err, ErrControl):
		return reply{Code: "invalid", Error: err.Error()}
	}
	return reply{Code: "write", Error: err.Error()}
}

// Close stops listening, ends every connection (the daemon learns the run
// is over) and removes the socket file.
func (s *Server) Close() {
	s.mu.Lock()
	s.closed = true
	for c := range s.conns {
		c.Close()
	}
	s.mu.Unlock()
	s.ln.Close()
	os.Remove(s.path)
}
