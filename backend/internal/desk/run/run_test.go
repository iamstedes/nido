package run

import (
	"bytes"
	"errors"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestClean(t *testing.T) {
	ok := map[string]string{
		"aggiungi il test":      "aggiungi il test",
		"due\r\nrighe\rtre":     "due\nrighe\ntre",
		"tab\tok · accenti è ü": "tab\tok · accenti è ü",
	}
	for in, want := range ok {
		got, err := Clean(in)
		if err != nil || got != want {
			t.Errorf("Clean(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := map[string]error{
		"":                        ErrEmpty,
		" \n\t":                   ErrEmpty,
		strings.Repeat("a", 4001): ErrTooLong,
		"esc \x1b[201~ out":       ErrControl,
		"bell\a":                  ErrControl,
		"del\x7f":                 ErrControl,
		"c1 csi \u009b2J":         ErrControl,
		"nul\x00":                 ErrControl,
		"bad utf8 \xff":           ErrEncoding,
	}
	for in, want := range bad {
		if _, err := Clean(in); !errors.Is(err, want) {
			t.Errorf("Clean(%q) err %v; want %v", in, err, want)
		}
	}
	if _, err := Clean(strings.Repeat("a", 4000)); err != nil {
		t.Errorf("4000 bytes refused: %v", err)
	}
}

func TestEncode(t *testing.T) {
	if got, _ := Encode("a\nb", true); got != "\x1b[200~a\nb\x1b[201~" {
		t.Errorf("paste: %q", got)
	}
	if got, _ := Encode("one line", false); got != "one line" {
		t.Errorf("no paste: %q", got)
	}
	if _, err := Encode("a\nb", false); !errors.Is(err, ErrNotReady) {
		t.Errorf("multi-line without paste: %v", err)
	}
}

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestTerminalPasteModeAndSubmit(t *testing.T) {
	var w syncBuf
	term := NewTerminal(&w)
	term.SubmitDelay = 0
	watch := term.Watch()
	// the sequence arrives cut in two writes
	watch.Write([]byte("hello \x1b[?20"))
	watch.Write([]byte("04h prompt"))
	if !term.Paste() {
		t.Fatal("bracketed paste not seen")
	}
	if err := term.Type("riga uno\nriga due", true); err != nil {
		t.Fatal(err)
	}
	if got := w.String(); got != "\x1b[200~riga uno\nriga due\x1b[201~\r" {
		t.Fatalf("typed %q", got)
	}
	watch.Write([]byte("\x1b[?2004l"))
	if term.Paste() {
		t.Fatal("bracketed paste still on")
	}
	if err := term.Type("x\ny", true); !errors.Is(err, ErrNotReady) {
		t.Fatalf("multi-line without paste: %v", err)
	}
	if err := term.Type("\x1b[31m", false); !errors.Is(err, ErrControl) {
		t.Fatalf("escape: %v", err)
	}
	if strings.Count(w.String(), "\r") != 1 {
		t.Fatalf("a refused message wrote something: %q", w.String())
	}
}

// Keys never land inside a message: Type holds the terminal through its
// Enter.
func TestTerminalNoInterleave(t *testing.T) {
	var w syncBuf
	term := NewTerminal(&w)
	term.paste.Store(true)
	term.SubmitDelay = 30 * time.Millisecond
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); term.Type("messaggio", true) }()
	time.Sleep(5 * time.Millisecond)
	term.Keys([]byte("K"))
	wg.Wait()
	if got := w.String(); got != "\x1b[200~messaggio\x1b[201~\rK" {
		t.Fatalf("got %q", got)
	}
}

func TestTerminalChooseIsOneBareDigit(t *testing.T) {
	var w syncBuf
	term := NewTerminal(&w)
	term.paste.Store(true) // even with bracketed paste on, a choice is not a paste
	for _, n := range []int{1, 5, 9} {
		if err := term.Choose(n); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range []int{-1, 0, 10, 100} {
		if err := term.Choose(n); !errors.Is(err, ErrOption) {
			t.Fatalf("option %d: %v", n, err)
		}
	}
	if got := w.String(); got != "159" {
		t.Fatalf("wrote %q, want 159", got)
	}
}

func TestRuneWriter(t *testing.T) {
	var out bytes.Buffer
	w := &runeWriter{w: &out}
	s := []byte("è€😀")
	for _, b := range s {
		w.Write([]byte{b})
		if !strings.HasPrefix(string(s), out.String()) || !utfOK(out.Bytes()) {
			t.Fatalf("wrote a cut rune: %q", out.Bytes())
		}
	}
	if out.String() != string(s) {
		t.Fatalf("got %q", out.String())
	}
}

func utfOK(b []byte) bool { return strings.ToValidUTF8(string(b), "?") == string(b) }

func TestIDs(t *testing.T) {
	id := NewID()
	if !ValidID(id) || id == NewID() {
		t.Fatalf("bad id %q", id)
	}
	for _, bad := range []string{"", "../../etc/passw", "ABCDEF0123456789", id + "0", "0123456789abcdeg"} {
		if ValidID(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
	if got := withRun([]string{"A=1", EnvRun + "=old"}, id); strings.Join(got, ",") != "A=1,"+EnvRun+"="+id {
		t.Errorf("withRun: %v", got)
	}
}

func TestSocketRoundTrip(t *testing.T) {
	home := shortTemp(t)
	t.Setenv("AGENTSTERM_HOME", home)
	id := NewID()
	srv, err := Listen(id)
	if err != nil {
		t.Fatal(err)
	}
	var w syncBuf
	term := NewTerminal(&w)
	term.SubmitDelay = 0
	term.paste.Store(true)
	go srv.Serve(term, 4242)

	c, err := Dial(id)
	if err != nil {
		t.Fatal(err)
	}
	if c.PID() != 4242 {
		t.Errorf("pid %d", c.PID())
	}
	if err := c.Send("ciao", true); err != nil {
		t.Fatal(err)
	}
	var ref *RefusedError
	if err := c.Send("esc\x1b", true); !errors.As(err, &ref) || ref.Code != "invalid" {
		t.Fatalf("escape: %v", err)
	}
	if got := w.String(); got != "\x1b[200~ciao\x1b[201~\r" {
		t.Fatalf("typed %q", got)
	}
	// an option of a question: one digit, no Enter, not a paste; anything else is refused and writes nothing
	if err := c.Choose(2); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []int{0, 10, -3} {
		if err := c.Choose(bad); !errors.As(err, &ref) || ref.Code != "invalid" {
			t.Fatalf("option %d: %v", bad, err)
		}
	}
	if got := w.String(); got != "\x1b[200~ciao\x1b[201~\r2" {
		t.Fatalf("after the choices typed %q", got)
	}
	// the person's own answer: here the program redraws nothing, so no Enter and the daemon hears why
	term.DrawTimeout = 50 * time.Millisecond
	term.paste.Store(true)
	if err := c.Reply("verde"); !errors.As(err, &ref) || ref.Code != "no_field" {
		t.Fatalf("reply: %v", err)
	}
	// another run's id at this socket is refused
	other := NewID()
	if err := os.Rename(srv.Path(), SocketPath(other)); err != nil {
		t.Fatal(err)
	}
	if _, err := Dial(other); err == nil || errors.Is(err, ErrGone) {
		t.Fatalf("a socket answering as another run was accepted: %v", err)
	}
	os.Rename(SocketPath(other), srv.Path())

	srv.Close()
	select {
	case <-c.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the client didn't see the run end")
	}
	if err := c.Send("dopo", true); !errors.Is(err, ErrGone) {
		t.Fatalf("send after the end: %v", err)
	}
	if _, err := os.Lstat(srv.Path()); !os.IsNotExist(err) {
		t.Fatalf("socket left behind: %v", err)
	}
	if _, err := Dial(id); !errors.Is(err, ErrGone) {
		t.Fatalf("dial after the end: %v", err)
	}
}

func TestCheckSocketRefusesOpenSocket(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes mean nothing on Windows")
	}
	t.Setenv("AGENTSTERM_HOME", shortTemp(t))
	id := NewID()
	srv, err := Listen(id)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	if err := CheckSocket(srv.Path()); err != nil {
		t.Fatalf("own socket refused: %v", err)
	}
	os.Chmod(srv.Path(), 0o666)
	if err := CheckSocket(srv.Path()); err == nil {
		t.Fatal("a socket open to everyone was accepted")
	}
	if _, err := Dial(id); err == nil {
		t.Fatal("dialed a socket open to everyone")
	}
}

// shortTemp is a temp folder with a short path (socket paths are capped).
func shortTemp(t *testing.T) string {
	d, err := os.MkdirTemp("", "dk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	return d
}
