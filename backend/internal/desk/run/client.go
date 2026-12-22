package run

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"
)

var (
	// ErrGone: the run isn't there (ended, or its socket doesn't answer).
	ErrGone = errors.New("the session's terminal (agentctl run) is gone")
	// ErrUnconfirmed: the message was handed over but no answer came: it
	// may or may not have arrived. The client is closed: never resend.
	ErrUnconfirmed = errors.New("delivery not confirmed: check the session before sending again")
)

// RefusedError: the run refused the message; nothing was typed.
type RefusedError struct{ Code, Msg string }

func (e *RefusedError) Error() string { return e.Msg }

// Client is the daemon's connection to one run.
type Client struct {
	id      string
	conn    net.Conn
	pid     int
	session string

	mu      sync.Mutex // one request at a time
	replies chan reply
	done    chan struct{}
	once    sync.Once
}

// Timeouts (tests shorten them).
var (
	DialTimeout  = 2 * time.Second
	ReplyTimeout = 10 * time.Second
)

// Dial connects to run id: its socket must be this user's, and must say
// it is that run.
func Dial(id string) (*Client, error) {
	if !ValidID(id) {
		return nil, fmt.Errorf("bad run id %q", id)
	}
	path := SocketPath(id)
	if err := CheckSocket(path); err != nil {
		return nil, err
	}
	conn, err := net.DialTimeout("unix", path, DialTimeout)
	if err != nil {
		return nil, ErrGone
	}
	c := &Client{id: id, conn: conn, replies: make(chan reply, 1), done: make(chan struct{})}
	go c.read()
	rep, err := c.do(request{Op: "hello"}, DialTimeout)
	if err != nil {
		c.Close()
		return nil, err
	}
	if !rep.OK || rep.Run != id {
		c.Close()
		return nil, fmt.Errorf("%s answers as run %q, not %q", path, rep.Run, id)
	}
	c.pid = rep.PID
	if ValidSession(rep.Session) {
		c.session = rep.Session
	}
	return c, nil
}

func (c *Client) read() {
	defer c.Close()
	sc := bufio.NewScanner(c.conn)
	sc.Buffer(make([]byte, 4096), maxLine)
	for sc.Scan() {
		var rep reply
		if json.Unmarshal(sc.Bytes(), &rep) != nil {
			return
		}
		select {
		case c.replies <- rep:
		default:
			return // an answer nobody asked for
		}
	}
}

func (c *Client) do(req request, wait time.Duration) (reply, error) {
	select {
	case <-c.done:
		return reply{}, ErrGone
	default:
	}
	b, _ := json.Marshal(req)
	_ = c.conn.SetWriteDeadline(time.Now().Add(wait))
	if _, err := c.conn.Write(append(b, '\n')); err != nil {
		c.Close()
		return reply{}, ErrGone // nothing (whole) reached the run: a line is read whole or not at all
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case rep := <-c.replies:
		return rep, nil
	case <-c.done:
	case <-t.C:
	}
	c.Close()
	if req.Op == "send" || req.Op == "choose" || req.Op == "reply" {
		return reply{}, ErrUnconfirmed
	}
	return reply{}, ErrGone
}

// Send types text into the run's session (then Enter when submit), once.
func (c *Client) Send(text string, submit bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	rep, err := c.do(request{Op: "send", Text: text, Submit: submit}, ReplyTimeout)
	if err != nil {
		return err
	}
	if !rep.OK {
		return &RefusedError{Code: rep.Code, Msg: rep.Error}
	}
	return nil
}

// Choose presses the key of option n (1 to 9) in the run's session, once: how a question's
// option is picked. No Enter, nothing else is typed.
func (c *Client) Choose(option int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	rep, err := c.do(request{Op: "choose", Option: option}, ReplyTimeout)
	if err != nil {
		return err
	}
	if !rep.OK {
		return &RefusedError{Code: rep.Code, Msg: rep.Error}
	}
	return nil
}

// Reply types the person's own answer into the question's free-text field and presses Enter, once.
// A run of an older agentctl refuses it ("unknown op").
func (c *Client) Reply(text string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	rep, err := c.do(request{Op: "reply", Text: text}, ReplyTimeout)
	if err != nil {
		return err
	}
	if !rep.OK {
		return &RefusedError{Code: rep.Code, Msg: rep.Error}
	}
	return nil
}

// PID is the program's process id, as the run reported it.
func (c *Client) PID() int { return c.pid }

// Session is the session the run held when dialed: "" before its
// SessionStart hook, or for a run of an older agentctl.
func (c *Client) Session() string { return c.session }

// Report tells the run which session its program holds, so a daemon that
// starts later can learn it. A run of an older agentctl refuses it.
func (c *Client) Report(session string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	rep, err := c.do(request{Op: "session", Session: session}, ReplyTimeout)
	if err != nil {
		return err
	}
	if !rep.OK {
		return &RefusedError{Code: rep.Code, Msg: rep.Error}
	}
	return nil
}

// Done is closed when the connection ends (the run is over).
func (c *Client) Done() <-chan struct{} { return c.done }

// Close ends the connection.
func (c *Client) Close() error {
	c.once.Do(func() {
		close(c.done)
		c.conn.Close()
	})
	return nil
}
