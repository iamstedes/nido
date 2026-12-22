package desk

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

func TestVersionTested(t *testing.T) {
	for v, want := range map[string]string{
		"2.1.346":               versionYes,
		"2.1.352":               versionYes,
		"2.1.353":               versionYes,
		"2.1.353 (Claude Code)": versionYes,
		"v2.1.353":              versionYes,
		"2.1.345":               versionNo, // older than the oldest tried
		"2.1.354":               versionNo, // newer than the newest
		"2.1.350":               versionNo, // between two tried ones, not tried itself
		"2.1.1000":              versionNo, // compared as numbers, not as text
		"2.2.0":                 versionNo,
		"10.0.0":                versionNo,
		"":                      "",
		"nightly":               "",
	} {
		if got := VersionTested(v); got != want {
			t.Errorf("VersionTested(%q) = %q, want %q", v, got, want)
		}
	}
}

func TestSemanticComparisonIsNotTextual(t *testing.T) {
	a, _ := parseVersion("2.1.99")
	b, _ := parseVersion("2.1.100")
	if a.cmp(b) >= 0 || b.cmp(a) <= 0 || a.cmp(a) != 0 {
		t.Fatalf("2.1.99 vs 2.1.100: %d, %d", a.cmp(b), b.cmp(a))
	}
}

func TestClaudeTestedIsShownAsTheList(t *testing.T) {
	if got := ClaudeTested(); got != "2.1.346, 2.1.352, 2.1.353" {
		t.Fatalf("ClaudeTested() = %q", got)
	}
	old := testedClaude
	defer func() { testedClaude = old }()
	testedClaude = []string{"2.1.346", "2.1.348", "2.1.352", "2.1.353"}
	if got := ClaudeTested(); got != "2.1.346–2.1.353" {
		t.Fatalf("a long list: %q", got)
	}
}

func versionLine(version string) string {
	return fmt.Sprintf(`{"type":"user","version":%q,"timestamp":"2026-12-10T14:00:00Z","message":{"role":"user","content":"x"}}`+"\n", version)
}

// A session's version comes from its transcript, and tells tried from not tried.
func TestSessionVersionFromTranscript(t *testing.T) {
	for _, tc := range []struct {
		name, version, want string
	}{
		{"tried", "2.1.353", versionYes},
		{"not tried", "2.2.0", versionNo},
		{"no field", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			sid := "6b1d7c1e-1111-4222-8333-944455556666"
			main := filepath.Join(dir, sid+".jsonl")
			if tc.version != "" {
				appendFile(t, main, versionLine(tc.version))
			}
			appendFile(t, main, assistantLine("m1", "claude-opus-5-5", 1, 1, 0, 0, false)) // a line with no version
			c := &clock{t: time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)}
			d := New(Options{Now: c.now})
			run(t, d, c, api.HarnessClaude, sid, []step{
				{"UserPromptSubmit", []any{"prompt", "x", "transcript_path", main}, nil},
			})
			d.tailWorking()
			s := d.Tree().Sessions[0]
			if s.AgentVersion != tc.version || s.VersionTested != tc.want {
				t.Fatalf("version %q tested %q, want %q %q", s.AgentVersion, s.VersionTested, tc.version, tc.want)
			}
		})
	}
}

// Codex has no version: the fields stay empty.
func TestCodexSessionHasNoVersion(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)}
	d := New(Options{Now: c.now})
	run(t, d, c, api.HarnessCodex, "codex-1", []step{{"UserPromptSubmit", []any{"prompt", "x"}, nil}})
	if s := d.Tree().Sessions[0]; s.AgentVersion != "" || s.VersionTested != "" {
		t.Fatalf("codex session: %q %q", s.AgentVersion, s.VersionTested)
	}
}

// `claude --version` is run with a stand-in executable, once.
func TestRunVersionWithAFakeClaude(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script stand-in")
	}
	dir := t.TempDir()
	script := "#!/bin/sh\necho '2.1.353 (Claude Code)'\n"
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if got := runVersion("claude"); got != "2.1.353" {
		t.Fatalf("runVersion = %q", got)
	}
	os.WriteFile(filepath.Join(dir, "claude"), []byte("#!/bin/sh\nexit 3\n"), 0o755)
	if got := runVersion("claude"); got != "" {
		t.Fatalf("a failing command gave %q", got)
	}
	os.WriteFile(filepath.Join(dir, "claude"), []byte("#!/bin/sh\necho no number here\n"), 0o755)
	if got := runVersion("claude"); got != "" {
		t.Fatalf("no number gave %q", got)
	}
}

func TestInstalledVersionIsAskedOnceAndShown(t *testing.T) {
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	asked := 0
	d := New(Options{Version: "test", Now: func() time.Time { return now },
		Which:         func(name string) bool { return name == "claude" },
		ClaudeVersion: func() string { asked++; return "2.2.0" }})
	for i := 0; i < 3; i++ {
		d.refreshAgents()
		now = now.Add(agentsEvery + time.Second)
	}
	if asked != 1 {
		t.Fatalf("claude --version asked %d times, want 1", asked)
	}
	tr := d.Tree().Server
	a := tr.Agents[0]
	if a.Version != "2.2.0" || a.VersionTested != versionNo {
		t.Fatalf("claude: %+v", a)
	}
	if x := tr.Agents[1]; x.Version != "" || x.VersionTested != "" {
		t.Fatalf("codex: %+v", x)
	}
	if tr.ClaudeTested != "2.1.346, 2.1.352, 2.1.353" {
		t.Fatalf("claudeTested %q", tr.ClaudeTested)
	}
	d.mu.Lock()
	dirty := d.dirty
	d.mu.Unlock()
	if !dirty {
		t.Fatal("learning the version did not make the tree dirty")
	}
}

func TestNoVersionWhenClaudeIsNotFound(t *testing.T) {
	d := New(Options{Version: "test", Which: func(string) bool { return false },
		ClaudeVersion: func() string { t.Fatal("asked with no claude"); return "" }})
	d.refreshAgents()
	if a := d.Tree().Server.Agents[0]; a.Version != "" || a.VersionTested != "" {
		t.Fatalf("%+v", a)
	}
}
