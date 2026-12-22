package inbox

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A session that is open and has no inbox to write to (Windows) is listed,
// and can never be sent to.
func TestOpenWithoutAnInbox(t *testing.T) {
	defer func(o func(int, string, int64) bool, w func(int, string) bool) { isOpen, canWrite = o, w }(isOpen, canWrite)
	isOpen = func(pid int, _ string, _ int64) bool { return pid == 10 }
	canWrite = func(int, string) bool { return false }

	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sessions"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, s := range []struct {
		id  string
		pid int
	}{{"alfa", 10}, {"chiusa", 11}} {
		b := fmt.Sprintf(`{"pid":%d,"sessionId":%q,"messagingSocketPath":"pipe","cwd":"x"}`, s.pid, s.id)
		if err := os.WriteFile(filepath.Join(dir, "sessions", s.id+".json"), []byte(b), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	d := New(dir)
	if got := d.List(); len(got) != 1 || got[0].ID != "alfa" {
		t.Fatalf("listed %+v", got)
	}
	if d.Has("alfa") {
		t.Error("alfa has an inbox")
	}
	if err := d.Send("alfa", "x"); err != ErrGone {
		t.Errorf("send = %v", err)
	}
}

func TestBornFor(t *testing.T) {
	started := time.UnixMilli(1_000_000_000)
	ms := started.UnixMilli()
	for _, c := range []struct {
		name    string
		created time.Time
		ms      int64
		want    bool
	}{
		{"born before its session", started.Add(-time.Hour), ms, true},
		{"the clocks differ a little", started.Add(time.Second), ms, true},
		{"another process with the same pid", started.Add(time.Minute), ms, false},
		{"no start in the file", started, 0, false},
		{"Windows gave no time", time.Time{}, ms, false},
	} {
		if got := bornFor(c.created, c.ms); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}
