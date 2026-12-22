package desk

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// diagHooks is an installer on temporary folders, with an agentctl that runs
// and a claude that says version ("" for no claude at all).
func diagHooks(t *testing.T, version string) *Hooks {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-ins are shell scripts")
	}
	h := testHooks(t)
	bin := t.TempDir()
	t.Setenv("HOME", t.TempDir()) // the usual folders of agentpath
	t.Setenv("PATH", bin)
	program := func(name string) string {
		p := filepath.Join(bin, name)
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	h.Agentctl = program("agentctl")
	if version != "" {
		program("claude")
	}
	h.ClaudeVersion = func() string { return version }
	return h
}

func claudeCheck(t *testing.T, h *Hooks) api.HooksCheck {
	t.Helper()
	d := h.Diagnose()
	if len(d.Hooks) == 0 || d.Hooks[0].Harness != api.HarnessClaude {
		t.Fatalf("no check of Claude's hooks: %+v", d)
	}
	return d.Hooks[0]
}

func write(t *testing.T, file, text string) {
	t.Helper()
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, file string) string {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func repair(t *testing.T, h *Hooks) {
	t.Helper()
	if ch, err := h.Run("claude", true, false); err != nil || !ch.Written {
		t.Fatalf("repair: %+v %v", ch, err)
	}
	if c := claudeCheck(t, h); c.Status != "installed" || c.Repairable || c.Reason != "" || c.MissingProgram != "" || c.Missing != nil {
		t.Errorf("after the repair: %+v", c)
	}
}

func TestDiagnoseHealthyAndMissing(t *testing.T) {
	h := diagHooks(t, "2.1.353")
	write(t, h.ClaudeFile(), userSettings)
	if c := claudeCheck(t, h); c.Status != "missing" || !c.Repairable {
		t.Errorf("missing hooks: %+v", c)
	}
	if read(t, h.ClaudeFile()) != userSettings {
		t.Error("the diagnosis changed the settings")
	}
	repair(t, h)
	d := h.Diagnose()
	if !d.Claude.Found || d.Claude.Version != "2.1.353" || d.Claude.VersionTested != "yes" || d.Agentctl != h.Agentctl {
		t.Errorf("healthy: %+v", d)
	}
	if len(d.Hooks) != 1 {
		t.Errorf("Codex isn't here and has no hooks, yet: %+v", d.Hooks)
	}
}

func TestDiagnoseWithoutClaude(t *testing.T) {
	h := diagHooks(t, "")
	if err := os.Remove(h.ClaudeDir); err != nil {
		t.Fatal(err)
	}
	if d := h.Diagnose(); d.Claude.Found || d.Claude.VersionTested != "" || d.Hooks[0].Repairable || !strings.Contains(d.Hooks[0].Reason, h.ClaudeDir) {
		t.Errorf("no claude, no folder: %+v", d)
	}
}

func TestDiagnosePartial(t *testing.T) {
	h := diagHooks(t, "2.1.353")
	some, err := edit([]byte(userSettings), "settings.json", "claude", ClaudeEvents[1:], h.claudeGroup, true)
	if err != nil {
		t.Fatal(err)
	}
	write(t, h.ClaudeFile(), string(some))
	if c := claudeCheck(t, h); c.Status != "partial" || !c.Repairable || strings.Join(c.Missing, ",") != ClaudeEvents[0] {
		t.Errorf("partial hooks: %+v", c)
	}
	repair(t, h)
}

func TestDiagnoseMissingAgentctl(t *testing.T) {
	h := diagHooks(t, "2.1.353")
	here := h.Agentctl
	// Both ways of writing a hook: a program with args, and a shell command.
	for name, install := range map[string]func(){
		"args": func() { h.Agentctl = "/gone away/agentctl"; _, _ = h.Run("claude", true, false) },
		"shell": func() {
			write(t, h.ClaudeFile(), `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"'/gone away/agentctl' hook claude"}]}]}}`)
		},
	} {
		install()
		h.Agentctl = here
		if c := claudeCheck(t, h); c.MissingProgram != "/gone away/agentctl" || !c.Repairable || c.Status != "outdated" {
			t.Errorf("%s: %+v", name, c)
		}
		repair(t, h)
	}
	// Nidō's own agentctl is gone: installing again would write the same dead path.
	if err := os.Remove(here); err != nil {
		t.Fatal(err)
	}
	if c := claudeCheck(t, h); c.Status != "installed" || c.MissingProgram != here || c.Repairable || !strings.Contains(c.Reason, here) {
		t.Errorf("own agentctl gone: %+v", c)
	}
}

func TestDiagnoseUnreadableSettingsAreLeftAlone(t *testing.T) {
	h := diagHooks(t, "2.1.353")
	for _, text := range []string{"{\n  // mine\n  \"model\": \"opus\"\n}", `{"hooks": []}`, `{"hooks": {"Stop": {}}}`, `[]`} {
		write(t, h.ClaudeFile(), text)
		if c := claudeCheck(t, h); c.Status != api.HooksUnreadable || c.Repairable || !strings.Contains(c.Reason, h.ClaudeFile()) {
			t.Errorf("%s: %+v", text, c)
		}
		if ch, err := h.Run("claude", true, false); err == nil || ch.Written {
			t.Errorf("%s: repaired anyway: %+v", text, ch)
		}
		if read(t, h.ClaudeFile()) != text {
			t.Errorf("%s: the file changed", text)
		}
	}
	files, _ := os.ReadDir(h.ClaudeDir)
	if len(files) != 1 {
		t.Errorf("something else was written: %v", files)
	}
	// An empty file is no settings yet, not broken ones.
	write(t, h.ClaudeFile(), "")
	if c := claudeCheck(t, h); c.Status != "missing" || !c.Repairable {
		t.Errorf("empty file: %+v", c)
	}
}

func TestRepairRefusedForAnOldClaude(t *testing.T) {
	h := diagHooks(t, "2.1.100")
	write(t, h.ClaudeFile(), userSettings)
	if c := claudeCheck(t, h); c.Status != "missing" || c.Repairable || !strings.Contains(c.Reason, "2.1.139") {
		t.Errorf("old claude: %+v", c)
	}
	if _, err := h.Run("claude", true, false); err == nil || read(t, h.ClaudeFile()) != userSettings {
		t.Errorf("repaired for an old claude: %v", err)
	}
}

// A folder that can't be written: the error is told and the settings stay.
func TestRepairFails(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root writes in any folder")
	}
	h := diagHooks(t, "2.1.353")
	write(t, h.ClaudeFile(), userSettings)
	if err := os.Chmod(h.ClaudeDir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(h.ClaudeDir, 0o700) })
	if ch, err := h.Run("claude", true, false); err == nil || ch.Written {
		t.Errorf("written: %+v", ch)
	}
	if c := claudeCheck(t, h); c.Status != "missing" || read(t, h.ClaudeFile()) != userSettings {
		t.Errorf("after a failed repair: %+v", c)
	}
}

// Something is there but isn't a file that can be read.
func TestDiagnoseSettingsThatCantBeRead(t *testing.T) {
	h := diagHooks(t, "2.1.353")
	if err := os.Mkdir(h.ClaudeFile(), 0o700); err != nil {
		t.Fatal(err)
	}
	if c := claudeCheck(t, h); c.Status != api.HooksUnreadable || c.Repairable || c.Reason == "" {
		t.Errorf("a folder in place of the settings: %+v", c)
	}
}

// Other tools' hooks stay as they were written, also in a group they share with Nidō's.
func TestRepairKeepsOtherHooks(t *testing.T) {
	h := diagHooks(t, "2.1.353")
	mine := `{"type":"command","command":"a && b > \"c\"","timeout":12345678901234567890}`
	deck := `{"type":"command","command":"/gone/agentctl","args":["hook","claude"],"timeout":10}`
	write(t, h.ClaudeFile(), `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[`+mine+`,`+deck+`]}],"Stop":[{"hooks":[`+deck+`]},{"hooks":[`+mine+`]}]}}`)
	repair(t, h)
	var doc struct {
		Hooks map[string][]json.RawMessage `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(read(t, h.ClaudeFile())), &doc); err != nil {
		t.Fatal(err)
	}
	for ev, want := range map[string]string{"PreToolUse": `{"matcher":"Bash","hooks":[` + mine + `]}`, "Stop": `{"hooks":[` + mine + `]}`} {
		groups := doc.Hooks[ev]
		if len(groups) != 2 || !same(groups[0], []byte(want)) || !isDeckGroup(groups[1], "claude") {
			t.Errorf("%s: %s", ev, groups)
		}
	}
	if !strings.Contains(read(t, h.ClaudeFile()), `a && b > \"c\"`) {
		t.Error("the command of another hook was written in another way")
	}
	if _, err := h.Run("claude", false, false); err != nil || strings.Contains(read(t, h.ClaudeFile()), "agentctl") || strings.Count(read(t, h.ClaudeFile()), "a && b") != 2 {
		t.Errorf("uninstall: %v\n%s", err, read(t, h.ClaudeFile()))
	}
}

func TestDiagnoseCodex(t *testing.T) {
	h := diagHooks(t, "2.1.353")
	if _, err := h.Run("codex", true, false); err != nil {
		t.Fatal(err)
	}
	d := h.Diagnose()
	if len(d.Hooks) != 2 || d.Hooks[1].Status != "untrusted" || d.Hooks[1].Repairable {
		t.Errorf("Codex's hooks wait for its approval: %+v", d.Hooks)
	}
}

func TestDiagnosisEndpoint(t *testing.T) {
	h := diagHooks(t, "2.1.353")
	d := New(Options{})
	for inst, want := range map[Installer]int{h: http.StatusOK, nil: http.StatusNotImplemented} {
		w := httptest.NewRecorder()
		d.Handler(inst).ServeHTTP(w, httptest.NewRequest("GET", "/desk/v1/diagnosis", nil))
		if w.Code != want {
			t.Errorf("status %d, want %d", w.Code, want)
		}
	}
	// It names files of this computer: not for the paired ones.
	w := httptest.NewRecorder()
	d.SharedHandler().ServeHTTP(w, httptest.NewRequest("GET", "/desk/v1/diagnosis", nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("a paired computer got %d", w.Code)
	}
}
