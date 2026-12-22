package inbox

import (
	"errors"
	"io"
	"os"
	"syscall"
	"time"
)

const (
	processQueryLimitedInformation = 0x1000
	stillActive                    = 259
)

// sessionOpen: the process of the session's file lives, and was born before
// the session started (Windows gives the pid of an ended process to another).
// A process this user can't ask about is not taken for open.
func sessionOpen(pid int, _ string, startedMs int64) bool {
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	var code uint32
	if err := syscall.GetExitCodeProcess(h, &code); err != nil || code != stillActive {
		return false
	}
	var created, exited, kernel, user syscall.Filetime
	if err := syscall.GetProcessTimes(h, &created, &exited, &kernel, &user); err != nil {
		return false
	}
	return bornFor(time.Unix(0, created.Nanoseconds()), startedMs)
}

// usable: on Windows a socket is a named pipe, and only a local one (isPipeName).
// A pipe can't be looked at without opening it, which the inbox would take for
// a message: the deck sees it only when it sends.
func usable(_ int, sock string) bool { return isPipeName(sock) }

// tokenRequired: the pipe closes a connection that does not open with the
// session's token.
const tokenRequired = true

// errPipeBusy is ERROR_PIPE_BUSY: the session is serving another connection.
const errPipeBusy syscall.Errno = 231

// dialInbox opens the named pipe at path for writing, trying again for up to
// timeout while the session is busy with another sender.
func dialInbox(path string, timeout time.Duration) (io.WriteCloser, error) {
	if !isPipeName(path) {
		return nil, errors.New("not a local named pipe")
	}
	var f *os.File
	var err error
	for end := time.Now().Add(timeout); ; time.Sleep(25 * time.Millisecond) {
		if f, err = os.OpenFile(path, os.O_WRONLY, 0); err == nil {
			break
		}
		if !errors.Is(err, errPipeBusy) || !time.Now().Before(end) {
			return nil, err
		}
	}
	return &pipeWriter{f: f}, nil
}

// pipeWriter writes to a pipe with a bound: a handle opened without overlapped
// I/O has no deadline, so a session that does not read must not hold the deck.
type pipeWriter struct{ f *os.File }

func (p *pipeWriter) Write(b []byte) (int, error) {
	type result struct {
		n   int
		err error
	}
	done := make(chan result, 1)
	go func() { n, err := p.f.Write(b); done <- result{n, err} }()
	select {
	case r := <-done:
		return r.n, r.err
	case <-time.After(5 * time.Second):
		go p.f.Close() // may stay blocked until the session reads; the deck has moved on
		return 0, ErrUnconfirmed
	}
}

func (p *pipeWriter) Close() error { return p.f.Close() }
