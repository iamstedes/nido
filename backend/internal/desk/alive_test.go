package desk

import (
	"os"
	"os/exec"
	"sync/atomic"
	"testing"
)

func TestProcessGone(t *testing.T) {
	if processGone(os.Getpid()) {
		t.Error("this process is running")
	}
	c := exec.Command(os.Args[0], "-test.run=^$")
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	if !processGone(c.Process.Pid) {
		t.Errorf("process %d has exited", c.Process.Pid)
	}
}

// A Claude killed runs no SessionEnd hook: the session is closed when its
// process is gone, and said so once.
func TestSessionEndsWithItsProcess(t *testing.T) {
	const sid = "5e551011-0000-4000-8000-000000000020"
	defer func(f func() ([]procInfo, error)) { processTable = f }(processTable)
	var looks atomic.Int32
	processTable = func() ([]procInfo, error) { looks.Add(1); return nil, nil }

	d := New(Options{})
	gone := map[int]bool{}
	d.gone = func(pid int) bool { return gone[pid] }
	send := func(name string, pid int) {
		t.Helper()
		ev, err := ParseClaude(hookJSON(t, sid, name, "prompt", "ciao", "source", "resume"))
		if err != nil {
			t.Fatal(err)
		}
		if pid > 0 {
			ev.HookChain = []procInfo{{PID: pid, Name: "claude"}}
		}
		before := looks.Load()
		d.Apply(ev)
		if pid > 0 {
			// The surface is looked up in the background: wait for it
			// before processTable goes back (no race).
			waitFor(t, func() bool { return looks.Load() > before })
		}
	}
	session := func() (ended bool, pid int) {
		s := d.Tree().Sessions[0]
		return s.Ended, s.PID
	}
	closings := func() (n int) {
		for _, e := range d.journal.after(0) {
			if e.Kind == "session_ended" {
				n++
			}
		}
		return n
	}

	send("SessionStart", 700)
	d.sweep(d.now())
	if ended, pid := session(); ended || pid != 700 {
		t.Fatalf("running process: ended %v pid %d", ended, pid)
	}

	gone[700] = true
	d.sweep(d.now())
	d.sweep(d.now())
	send("SessionEnd", 0) // late: nothing more to say
	if ended, _ := session(); !ended || closings() != 1 {
		t.Fatalf("dead process: ended %v, %d closings", ended, closings())
	}

	// Resumed in another process: open again, and that one is watched.
	send("SessionStart", 900)
	d.sweep(d.now())
	if ended, pid := session(); ended || pid != 900 {
		t.Fatalf("resumed: ended %v pid %d", ended, pid)
	}

	// The process looked gone but the session goes on: it was not that one.
	gone[900] = true
	d.sweep(d.now())
	send("UserPromptSubmit", 0)
	d.sweep(d.now())
	if ended, pid := session(); ended || pid != 0 {
		t.Fatalf("still in use: ended %v pid %d", ended, pid)
	}
	if at := d.Tree().Sessions[0].Nodes[0].EndedAt; at != nil {
		t.Fatalf("reopened, yet its main agent ended at %v", at)
	}

	// Ended by one window, used from another: the first one's process is no
	// longer the session's, and must not close it again.
	send("SessionStart", 901)
	send("SessionEnd", 0)
	gone[901] = true
	send("UserPromptSubmit", 0)
	d.sweep(d.now())
	if ended, pid := session(); ended || pid != 0 {
		t.Fatalf("other window: ended %v pid %d", ended, pid)
	}
}
