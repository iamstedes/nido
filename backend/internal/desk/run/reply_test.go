package run

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// dialog is a program that redraws when something is pasted into it, like the field of a question.
type dialog struct {
	syncBuf
	watch interface{ Write([]byte) (int, error) }
	deaf  bool // takes nothing: no paste redraws it
	after int  // pastes it still redraws when not deaf
}

func (d *dialog) Write(b []byte) (int, error) {
	n, err := d.syncBuf.Write(b)
	if !d.deaf && strings.HasPrefix(string(b), pasteStart) && d.after > 0 {
		d.after--
		d.watch.Write([]byte("drawn"))
	}
	return n, err
}

func replyTerm(d *dialog) *Terminal {
	term := NewTerminal(d)
	term.DrawTimeout, term.KeyTimeout, term.Settle, term.SubmitDelay = 100*time.Millisecond, time.Millisecond, time.Millisecond, time.Millisecond
	d.watch = term.Watch()
	term.paste.Store(true)
	return term
}

func TestReplyEmptiesTheFieldThenTypesOnce(t *testing.T) {
	d := &dialog{after: 2}
	if err := replyTerm(d).Reply("verde, 2 toni\r\nchiaro"); err != nil {
		t.Fatal(err)
	}
	want := pasteStart + "." + pasteEnd + killAfter + killBefore + killBefore +
		pasteStart + "verde, 2 toni\nchiaro" + pasteEnd + "\r"
	if got := d.String(); got != want {
		t.Fatalf("typed %q, want %q", got, want)
	}
}

// No redraw after a paste: no field took it, and Enter would pick the highlighted option.
func TestReplyNeverPressesEnterBlind(t *testing.T) {
	for name, d := range map[string]*dialog{"no field": {deaf: true}, "gone before the answer": {after: 1}} {
		if err := replyTerm(d).Reply("ciao"); !errors.Is(err, ErrNoField) {
			t.Fatalf("%s: %v", name, err)
		}
		if got := d.String(); strings.Contains(got, "\r") {
			t.Fatalf("%s: Enter pressed: %q", name, got)
		}
	}
}

func TestReplyRefusals(t *testing.T) {
	d := &dialog{after: 9}
	term := replyTerm(d)
	for _, bad := range []string{"", "   ", "esc\x1b[A", strings.Repeat("a", MaxText+1)} {
		if err := term.Reply(bad); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
	term.paste.Store(false)
	if err := term.Reply("una riga"); !errors.Is(err, ErrNotReady) {
		t.Fatalf("without bracketed paste: %v", err)
	}
	if got := d.String(); got != "" {
		t.Fatalf("typed on a refusal: %q", got)
	}
}
