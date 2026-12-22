package desk

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

func announce(t *testing.T, url, run, program, cwd string) *http.Response {
	t.Helper()
	b, _ := json.Marshal(api.RunAnnounce{Run: run, Program: program, Cwd: cwd})
	resp, _ := post(t, url+"/desk/v1/runs", string(b))
	return resp
}

func pendingIDs(d *Desk) []string {
	ids := []string{}
	for _, p := range d.Tree().PendingRuns {
		ids = append(ids, p.ID)
	}
	return ids
}

// A run that has started and whose session has not reported is listed;
// the session's first hook takes it off the list, and the run keeps
// holding the session (direct send still works).
func TestPendingRunLifecycle(t *testing.T) {
	d, runs, unix, _ := startRunDesk(t)
	runs.add(runA)
	cwd := filepath.Join(t.TempDir(), "proj")

	if got := d.Tree().PendingRuns; got == nil || len(got) != 0 {
		t.Fatalf("pendingRuns must be an empty array at first, got %#v", got)
	}
	if r := announce(t, unix.URL, runA, "/usr/bin/claude", cwd); r.StatusCode != http.StatusNoContent {
		t.Fatalf("announce: %d", r.StatusCode)
	}
	waitFor(t, func() bool { return len(d.Tree().PendingRuns) == 1 })
	p := d.Tree().PendingRuns[0]
	if p.ID != runA || p.Program != "claude" || p.Cwd != cwd || p.Folder != "proj" || p.Since.IsZero() {
		t.Fatalf("pending run: %+v", p)
	}
	// said twice: still one
	announce(t, unix.URL, runA, "claude", cwd)
	if n := len(d.Tree().PendingRuns); n != 1 {
		t.Fatalf("%d pending runs after a second announce", n)
	}

	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s1", "SessionStart", "source", "startup")), RunHeader, runA)
	waitFor(t, func() bool { return len(d.Tree().PendingRuns) == 0 && sendable(d, "claude:s1") })

	// a session that ends (or is cleared) does not bring the run back
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s1", "SessionEnd", "reason", "clear")))
	waitFor(t, func() bool { return !sendable(d, "claude:s1") })
	if n := len(d.Tree().PendingRuns); n != 0 {
		t.Fatalf("a cleared session's run is pending again: %d", n)
	}
}

// A run that ends before any hook (the person answered "No, exit") leaves the list.
func TestPendingRunEndsWithTheRun(t *testing.T) {
	d, runs, unix, _ := startRunDesk(t)
	r := runs.add(runA)
	announce(t, unix.URL, runA, "claude", t.TempDir())
	waitFor(t, func() bool { return len(d.Tree().PendingRuns) == 1 })
	// wait until it is connected: its end is then seen
	waitFor(t, func() bool {
		d.runs.mu.Lock()
		defer d.runs.mu.Unlock()
		return d.runs.runs[runA] != nil && d.runs.runs[runA].conn != nil
	})
	r.Close()
	waitFor(t, func() bool { return len(d.Tree().PendingRuns) == 0 })
}

// A run whose socket doesn't answer is not listed for long.
func TestPendingRunNobodyAnswers(t *testing.T) {
	d, _, unix, _ := startRunDesk(t) // no fake run for runB: the dial fails
	announce(t, unix.URL, runB, "claude", t.TempDir())
	waitFor(t, func() bool { return len(d.Tree().PendingRuns) == 0 })
}

// Oldest first.
func TestPendingRunsOldestFirst(t *testing.T) {
	d, runs, unix, _ := startRunDesk(t)
	runs.add(runA)
	runs.add(runB)
	announce(t, unix.URL, runB, "claude", t.TempDir())
	waitFor(t, func() bool { return len(d.Tree().PendingRuns) == 1 })
	announce(t, unix.URL, runA, "codex", t.TempDir())
	waitFor(t, func() bool { return len(d.Tree().PendingRuns) == 2 })
	if got := pendingIDs(d); got[0] != runB || got[1] != runA {
		t.Fatalf("order %v", got)
	}
}

func TestAnnounceRefusals(t *testing.T) {
	d, _, unix, hook := startRunDesk(t)
	abs := t.TempDir()
	for name, body := range map[string]string{
		"not a run id":      `{"run":"../../x","program":"claude","cwd":"` + filepath.ToSlash(abs) + `"}`,
		"relative folder":   `{"run":"` + runA + `","program":"claude","cwd":"proj"}`,
		"no folder":         `{"run":"` + runA + `","program":"claude"}`,
		"no program":        `{"run":"` + runA + `","cwd":"` + filepath.ToSlash(abs) + `"}`,
		"program is a path": `{"run":"` + runA + `","program":"/","cwd":"` + filepath.ToSlash(abs) + `"}`,
		"bad json":          `{`,
	} {
		resp, _ := post(t, unix.URL+"/desk/v1/runs", body)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", name, resp.StatusCode)
		}
	}
	// the loopback listener, which a hook token opens, has no such endpoint
	resp, _ := post(t, hook.URL+"/desk/v1/runs", `{"run":"`+runA+`","program":"claude","cwd":"`+filepath.ToSlash(abs)+`"}`, TokenHeader, "tok-123")
	if resp.StatusCode == http.StatusNoContent {
		t.Fatal("the loopback listener took a run announcement")
	}
	if n := len(d.Tree().PendingRuns); n != 0 {
		t.Fatalf("%d pending runs after refusals", n)
	}
}

func TestCleanProgram(t *testing.T) {
	for in, want := range map[string]string{
		"claude":                "claude",
		"/usr/local/bin/claude": "claude",
		`C:\Users\x\claude.exe`: "claude.exe",
		"cla\x1b[31mude":        "cla[31mude",
		"  codex \n":            "codex",
		"/":                     "",
		"a/b/":                  "",
	} {
		if got := cleanProgram(in); got != want {
			t.Errorf("cleanProgram(%q) = %q, want %q", in, got, want)
		}
	}
	long := ""
	for range 60 {
		long += "é"
	}
	if got := []rune(cleanProgram(long)); len(got) != 40 {
		t.Errorf("long name: %d runes", len(got))
	}
}
