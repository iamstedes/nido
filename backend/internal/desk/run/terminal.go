package run

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// Terminal is the input of the program's terminal, shared by the person's
// keys and the deck's messages: one writer at a time, so a message is
// never cut by a key and a key never lands inside a message.
type Terminal struct {
	w     io.Writer
	mu    sync.Mutex
	paste atomic.Bool // the program turned on bracketed paste (CSI ?2004h)
	// drawn counts the program's writes: how Reply knows a paste was taken.
	drawn atomic.Uint64
	// DrawTimeout is how long Reply waits for the program to redraw after a paste, KeyTimeout after
	// keys that may change nothing, Settle the quiet it leaves after a redraw.
	DrawTimeout, KeyTimeout, Settle time.Duration
	// SubmitDelay is the pause between a message and its Enter: some
	// programs read a paste and a key that arrive together as one input.
	SubmitDelay time.Duration
}

// NewTerminal writes to w (the pseudo-terminal).
func NewTerminal(w io.Writer) *Terminal {
	return &Terminal{w: w, SubmitDelay: 80 * time.Millisecond,
		DrawTimeout: 2 * time.Second, KeyTimeout: 200 * time.Millisecond, Settle: 60 * time.Millisecond}
}

// Keys writes what the person typed.
func (t *Terminal) Keys(b []byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	_, err := t.w.Write(b)
	return err
}

// ErrOption: a choice is one digit, 1 to 9.
var ErrOption = errors.New("an option is a number from 1 to 9")

// Choose writes the key of option n (1 to 9): one digit, no Enter, not as a paste. It is how a
// person picks an option in the dialog of a question (checked on Claude Code: the number alone
// selects it). Nothing is written for any other n.
func (t *Terminal) Choose(n int) error {
	if n < 1 || n > 9 {
		return ErrOption
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	_, err := t.w.Write([]byte{byte('0' + n)})
	return err
}

// ErrNoField: nothing was redrawn after a paste, so no text field took it. Enter is not pressed.
var ErrNoField = errors.New("the session didn't show the answer in a text field: look at its terminal")

// The keys that empty a text field wherever its cursor is: ctrl+k deletes forward, ctrl+u backward,
// both across line ends. Kept short: a long burst is read as a paste and dropped.
var (
	killAfter  = strings.Repeat("\x0b", 32)
	killBefore = strings.Repeat("\x15", 32)
)

// Reply types the person's own answer into the free-text field of a question's dialog ("Type
// something else") and presses Enter once. Checked on Claude Code 2.1.353: a paste goes to that
// field from any row of the dialog; the field keeps what was typed in it before, so it is emptied
// first; and it is never submitted with a digit, which on a filled field would send what it held.
// Each paste must make the program redraw, or nothing more is typed and Enter is not pressed.
func (t *Terminal) Reply(text string) error {
	text, err := Clean(text)
	if err != nil {
		return err
	}
	if !t.paste.Load() {
		return ErrNotReady
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	// A throwaway paste opens the field, so the keys that empty it act on it.
	if err := t.pasteSeen("."); err != nil {
		return err
	}
	for _, keys := range []string{killAfter, killBefore, killBefore} {
		if _, err := t.step(keys, t.KeyTimeout); err != nil {
			return err
		}
	}
	if err := t.pasteSeen(text); err != nil {
		return err
	}
	time.Sleep(t.SubmitDelay)
	_, err = io.WriteString(t.w, "\r")
	return err
}

// pasteSeen pastes s and fails with ErrNoField when nothing is redrawn. The caller holds t.mu.
func (t *Terminal) pasteSeen(s string) error {
	drawn, err := t.step(pasteStart+s+pasteEnd, t.DrawTimeout)
	if err == nil && !drawn {
		err = ErrNoField
	}
	return err
}

// step writes s and waits, at most wait, for the program to redraw. The caller holds t.mu.
func (t *Terminal) step(s string, wait time.Duration) (drawn bool, err error) {
	before := t.drawn.Load()
	if _, err := io.WriteString(t.w, s); err != nil {
		return false, err
	}
	for end := time.Now().Add(wait); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if t.drawn.Load() != before {
			time.Sleep(t.Settle)
			return true, nil
		}
	}
	return false, nil
}

// Type writes a message, whole, then Enter (once) when submit is set.
// Nothing is written when the message is refused.
func (t *Terminal) Type(text string, submit bool) error {
	text, err := Clean(text)
	if err != nil {
		return err
	}
	block, err := Encode(text, t.paste.Load())
	if err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, err := io.WriteString(t.w, block); err != nil {
		return err
	}
	if submit {
		time.Sleep(t.SubmitDelay)
		if _, err := io.WriteString(t.w, "\r"); err != nil {
			return err
		}
	}
	return nil
}

// Paste reports whether the program has bracketed paste on.
func (t *Terminal) Paste() bool { return t.paste.Load() }

// Watch is an io.Writer for the program's output: it follows the
// bracketed-paste mode the program sets.
func (t *Terminal) Watch() io.Writer { return &pasteWatch{t: t} }

type pasteWatch struct {
	t    *Terminal
	tail []byte // the end of the last write, for a sequence cut in two
}

var (
	pasteOn  = []byte("\x1b[?2004h")
	pasteOff = []byte("\x1b[?2004l")
)

func (p *pasteWatch) Write(b []byte) (int, error) {
	buf := append(p.tail, b...)
	on, off := bytes.LastIndex(buf, pasteOn), bytes.LastIndex(buf, pasteOff)
	switch {
	case on > off:
		p.t.paste.Store(true)
	case off > on:
		p.t.paste.Store(false)
	}
	keep := len(pasteOn) - 1
	if len(buf) < keep {
		keep = len(buf)
	}
	p.tail = append(p.tail[:0], buf[len(buf)-keep:]...)
	p.t.drawn.Add(1)
	return len(b), nil
}

// runeWriter holds back a UTF-8 sequence cut at the end of a write until
// the rest arrives (Windows' console writes a cut sequence as U+FFFD).
type runeWriter struct {
	w    io.Writer
	hold []byte
}

func (r *runeWriter) Write(b []byte) (int, error) {
	buf := append(r.hold, b...)
	cut := len(buf)
	// at most 3 bytes back: the start of the last rune, if incomplete
	for i := len(buf) - 1; i >= 0 && i >= len(buf)-3; i-- {
		if utf8.RuneStart(buf[i]) {
			if !utf8.FullRune(buf[i:]) {
				cut = i
			}
			break
		}
	}
	if _, err := r.w.Write(buf[:cut]); err != nil {
		return 0, err
	}
	r.hold = append(r.hold[:0], buf[cut:]...)
	return len(b), nil
}
