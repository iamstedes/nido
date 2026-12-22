package desk

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// The user's own settings: other keys and a hook of theirs, in their order.
const userSettings = `{
  "model": "opus",
  "hooks": {
    "PreToolUse": [
      {"matcher": "Bash", "hooks": [{"type": "command", "command": "~/bin/guard.sh"}]}
    ],
    "Stop": [
      {"hooks": [{"type": "command", "command": "say done"}]}
    ]
  },
  "permissions": {"allow": ["Bash(ls:*)"]}
}
`

func testHooks(t *testing.T) *Hooks {
	t.Helper()
	dir := t.TempDir()
	cd, xd := filepath.Join(dir, "claude"), filepath.Join(dir, "codex")
	for _, d := range []string{cd, xd} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return &Hooks{Agentctl: "/opt/nido app/agentctl",
		ClaudeDir: cd, CodexDir: xd, GOOS: "darwin",
		Now: func() time.Time { return time.Date(2026, 12, 10, 14, 3, 11, 0, time.UTC) }}
}

func TestInstallClaude(t *testing.T) {
	h := testHooks(t)
	file := h.ClaudeFile()
	if err := os.WriteFile(file, []byte(userSettings), 0o644); err != nil {
		t.Fatal(err)
	}
	// Set the initial mode explicitly even under a restrictive umask.
	if err := os.Chmod(file, 0o644); err != nil {
		t.Fatal(err)
	}
	if c, _ := h.Status(); c != "missing" {
		t.Errorf("status before: %s", c)
	}
	// Dry run: says what changes, writes nothing.
	ch, err := h.Run("claude", true, true)
	if err != nil || !ch.Changed || ch.Written || !strings.Contains(ch.Diff, "+ ") {
		t.Fatalf("dry run: %+v %v", ch, err)
	}
	if b, _ := os.ReadFile(file); string(b) != userSettings {
		t.Fatal("dry run wrote the file")
	}
	ch, err = h.Run("claude", true, false)
	if err != nil || !ch.Written || ch.Backup != file+".desk-20261210-140311.bak" {
		t.Fatalf("install: %+v %v", ch, err)
	}
	if b, _ := os.ReadFile(ch.Backup); string(b) != userSettings {
		t.Error("the backup isn't the old file")
	}
	// Windows has no Unix modes (a written file reads as 0666): only elsewhere.
	if fi, _ := os.Stat(file); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o644 {
		t.Errorf("mode %v", fi.Mode().Perm())
	}
	b, _ := os.ReadFile(file)
	var doc hookSettings
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Model != "opus" || len(doc.Permissions) == 0 {
		t.Error("the user's keys are gone")
	}
	if pre := doc.Hooks["PreToolUse"]; len(pre) != 2 || pre[0].Hooks[0].Command != "~/bin/guard.sh" ||
		pre[1].Matcher != "*" || pre[1].Hooks[0].Type != "command" ||
		pre[1].Hooks[0].Command != h.Agentctl || strings.Join(pre[1].Hooks[0].Args, " ") != "hook claude" {
		t.Errorf("PreToolUse: %+v", pre)
	}
	if p := doc.Hooks["PermissionRequest"]; len(p) != 1 || p[0].Hooks[0].Timeout != permissionTimeout {
		t.Errorf("PermissionRequest: %+v", p)
	}
	var compactB bytes.Buffer
	json.Compact(&compactB, b)
	if !strings.Contains(compactB.String(), `{"type":"command","command":"/opt/nido app/agentctl","args":["hook","claude"],"timeout":10}`) {
		t.Errorf("SessionStart hook keys out of order:\n%s", b)
	}
	// No http hook and no token anywhere: closed, Nidō must not make Claude fail.
	if strings.Contains(string(b), `"http"`) || strings.Contains(string(b), TokenHeader) {
		t.Errorf("an http hook was written:\n%s", b)
	}
	if len(doc.Hooks) != len(ClaudeEvents) {
		t.Errorf("%d events", len(doc.Hooks))
	}
	// Key order kept: model, hooks, permissions.
	if i, j, k := strings.Index(string(b), `"model"`), strings.Index(string(b), `"hooks"`), strings.Index(string(b), `"permissions"`); !(i < j && j < k) {
		t.Errorf("key order changed:\n%s", b)
	}
	if c, _ := h.Status(); c != "installed" {
		t.Errorf("status: %s", c)
	}

	// Again: nothing to do.
	if ch, err := h.Run("claude", true, false); err != nil || ch.Changed || ch.Written {
		t.Errorf("second install: %+v %v", ch, err)
	}
	// Another agentctl: the deck's entries are replaced, not added.
	h.Agentctl = "/opt/nido/agentctl"
	if c, _ := h.Status(); c != "outdated" {
		t.Errorf("status with another agentctl: %s", c)
	}
	if ch, err := h.Run("claude", true, false); err != nil || !ch.Written {
		t.Fatalf("reinstall: %+v %v", ch, err)
	}
	b, _ = os.ReadFile(file)
	if n := strings.Count(string(b), "agentctl"); n != len(ClaudeEvents) {
		t.Errorf("%d deck entries", n)
	}

	// Uninstall: back to the user's file (same values, same order). Its
	// backup, in the same second, doesn't take the first one's place.
	ch, err = h.Run("claude", false, false)
	if err != nil || !ch.Written || ch.Backup != file+".desk-20261210-140311-3.bak" {
		t.Fatalf("uninstall: %+v %v", ch, err)
	}
	if b, _ := os.ReadFile(file + ".desk-20261210-140311.bak"); string(b) != userSettings {
		t.Error("the first backup was overwritten")
	}
	b, _ = os.ReadFile(file)
	if !same(b, []byte(userSettings)) {
		t.Errorf("after uninstall:\n%s", b)
	}
	if c, _ := h.Status(); c != "missing" {
		t.Errorf("status after: %s", c)
	}
	if ch, _ := h.Run("claude", false, false); ch.Changed {
		t.Error("second uninstall changed the file")
	}
}

func TestInstallClaudeNewFile(t *testing.T) {
	h := testHooks(t)
	if _, err := h.Run("claude", true, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(h.ClaudeFile() + ".desk-20261210-140311.bak"); err == nil {
		t.Error("a backup of a file that didn't exist")
	}
	if _, err := h.Run("claude", false, false); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(h.ClaudeFile()); strings.TrimSpace(string(b)) != "{}" {
		t.Errorf("after uninstall: %s", b)
	}
	// No Claude folder at all: refuse rather than invent one.
	h.ClaudeDir = filepath.Join(t.TempDir(), "none")
	if _, err := h.Run("claude", true, false); err == nil {
		t.Error("installed into a missing Claude folder")
	}
	// A file that isn't JSON is left alone.
	h = testHooks(t)
	os.WriteFile(h.ClaudeFile(), []byte("{ broken"), 0o600)
	if _, err := h.Run("claude", true, false); err == nil {
		t.Error("edited a broken file")
	}
}

func TestInstallCodex(t *testing.T) {
	h := testHooks(t)
	h.GOOS = "windows"
	h.Agentctl = `C:\Program Files\Nido App\agentctl.exe`
	user := `{"description": "mine", "hooks": {"Stop": [{"hooks": [{"type": "command", "command": "notify.exe"}]}]}}`
	os.WriteFile(h.CodexFile(), []byte(user), 0o600)
	ch, err := h.Run("codex", true, false)
	if err != nil || !ch.Written || ch.Note == "" {
		t.Fatalf("install: %+v %v", ch, err)
	}
	b, _ := os.ReadFile(h.CodexFile())
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	for k := range doc { // Codex refuses unknown fields at the root (F13)
		if k != "description" && k != "hooks" {
			t.Errorf("root field %q", k)
		}
	}
	var hooks map[string][]struct {
		Matcher *string `json:"matcher"`
		Hooks   []struct {
			Type    string `json:"type"`
			Command string `json:"command"`
			Timeout int    `json:"timeout"`
			Async   bool   `json:"async"`
		} `json:"hooks"`
	}
	json.Unmarshal(doc["hooks"], &hooks)
	if len(hooks) != len(CodexEvents) {
		t.Errorf("%d events", len(hooks))
	}
	want := `"C:\Program Files\Nido App\agentctl.exe" hook codex`
	if p := hooks["PermissionRequest"]; len(p) != 1 || p[0].Hooks[0].Command != want || p[0].Hooks[0].Async ||
		p[0].Hooks[0].Timeout != permissionTimeout || p[0].Matcher != nil {
		t.Errorf("PermissionRequest: %+v", p)
	}
	if s := hooks["Stop"]; len(s) != 2 || s[0].Hooks[0].Command != "notify.exe" || !s[1].Hooks[0].Async {
		t.Errorf("Stop: %+v", s)
	}
	if _, x := h.Status(); x != "untrusted" {
		t.Errorf("status before Codex trusts them: %s", x)
	}
	// Codex trusts them: one [hooks.state."…"] table per handler (F17).
	var toml strings.Builder
	toml.WriteString("model = \"gpt-5.1-codex\"\n\n[hooks.state.\"file:other/hooks.json:Stop:0:0\"]\ntrusted_hash = \"x\"\n")
	for _, ev := range CodexEvents {
		g := 0
		if ev == "Stop" {
			g = 1
		}
		toml.WriteString("\n[hooks.state.\"file:" + filepath.ToSlash(h.CodexFile()) + ":" + ev + ":" + string(rune('0'+g)) + ":0\"]\n")
		toml.WriteString("trusted_hash = \"sha256:abc\"\nenabled = true\n")
	}
	os.WriteFile(filepath.Join(h.CodexDir, "config.toml"), []byte(toml.String()), 0o600)
	if _, x := h.Status(); x != "installed" {
		t.Errorf("status once trusted: %s", x)
	}
	if _, err := h.Run("codex", false, false); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(h.CodexFile())
	if !same(b, []byte(user)) {
		t.Errorf("after uninstall: %s", b)
	}
}

func TestLineDiff(t *testing.T) {
	d := lineDiff("a\nb\nc\nd\ne\nf\ng\n", "a\nb\nc\nX\ne\nf\ng\n")
	want := "  b\n  c\n- d\n+ X\n  e\n  f\n"
	if d != want {
		t.Errorf("diff:\n%s\nwant:\n%s", d, want)
	}
}

// oldClaudeSettings is userSettings with the hooks an older Nidō installed:
// http for every event, a shell command for SessionStart.
func oldClaudeSettings(t *testing.T, token string) []byte {
	t.Helper()
	b, err := edit([]byte(userSettings), "settings.json", "claude", ClaudeEvents, func(ev string) json.RawMessage {
		g := map[string]any{"hooks": []any{map[string]any{"type": "http", "url": "http://127.0.0.1:7350" + hookPath,
			"headers": map[string]string{TokenHeader: token}, "timeout": 10}}}
		if ev == "SessionStart" {
			g["hooks"] = []any{map[string]any{"type": "command", "command": `'/opt/nido app/agentctl' hook claude`}}
		}
		if claudeToolEvents[ev] {
			g["matcher"] = "*"
		}
		b, _ := json.Marshal(g)
		return b
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// From the http hooks to the command ones: shown first without the token,
// with a backup, no copy left behind; and uninstall takes out either kind.
func TestMoveFromHTTPHooks(t *testing.T) {
	h := testHooks(t)
	old := oldClaudeSettings(t, "tok-abc")
	write := func() {
		if err := os.WriteFile(h.ClaudeFile(), old, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write()
	if c, _ := h.Status(); c != "outdated" {
		t.Errorf("status of the old hooks: %s", c)
	}
	for _, install := range []bool{true, false} {
		ch, err := h.Run("claude", install, true)
		if err != nil || !ch.Changed || ch.Written {
			t.Fatalf("preview, install %v: %+v %v", install, ch, err)
		}
		if strings.Contains(ch.Diff, "tok-abc") || !strings.Contains(ch.Diff, `"`+TokenHeader+`": "…"`) {
			t.Errorf("preview, install %v, shows the token:\n%s", install, ch.Diff)
		}
	}
	ch, err := h.Run("claude", true, false)
	if err != nil || !ch.Written {
		t.Fatalf("install: %+v %v", ch, err)
	}
	if b, _ := os.ReadFile(ch.Backup); !bytes.Equal(b, old) {
		t.Error("the backup isn't the old file")
	}
	b, _ := os.ReadFile(h.ClaudeFile())
	if strings.Contains(string(b), hookPath) || strings.Contains(string(b), "tok-abc") {
		t.Errorf("an http hook is left:\n%s", b)
	}
	if n := strings.Count(string(b), "agentctl"); n != len(ClaudeEvents) {
		t.Errorf("%d deck entries, want %d", n, len(ClaudeEvents))
	}
	if c, _ := h.Status(); c != "installed" {
		t.Errorf("status: %s", c)
	}
	uninstall := func(what string) {
		if _, err := h.Run("claude", false, false); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(h.ClaudeFile()); !same(b, []byte(userSettings)) {
			t.Errorf("after uninstall of the %s hooks:\n%s", what, b)
		}
	}
	uninstall("command")
	write()
	uninstall("http")
}

// A Claude Code that ignores args would run agentctl alone: exit code 2,
// which blocks the tool. Refused; unknown versions are not.
func TestInstallNeedsHookArgs(t *testing.T) {
	for v, ok := range map[string]bool{"2.1.138": false, "2.1.139": true, "2.1.353": true, "": true} {
		h := testHooks(t)
		h.ClaudeVersion = func() string { return v }
		_, err := h.Run("claude", true, false)
		if (err == nil) != ok {
			t.Errorf("version %q: %v", v, err)
		}
		if _, statErr := os.Stat(h.ClaudeFile()); (statErr == nil) != ok {
			t.Errorf("version %q: file written %v", v, statErr == nil)
		}
	}
}

// A file from before 20 December 2026 has the deck's PreToolUse as an http
// hook: it reads as outdated, and installing again puts agentctl in its
// place, without a second entry.
func TestInstallClaudeReplacesTheOldHttpPreToolUse(t *testing.T) {
	h := testHooks(t)
	old := `{"hooks":{"PreToolUse":[{"matcher":"*","hooks":[{"type":"http",` +
		`"url":"http://127.0.0.1:7350/desk/v1/hooks/claude","headers":{"X-Desk-Token":"tok-abc"},"timeout":10}]}]}}`
	if err := os.WriteFile(h.ClaudeFile(), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if c, _ := h.Status(); c != "outdated" {
		t.Errorf("status: %s", c)
	}
	if _, err := h.Run("claude", true, false); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(h.ClaudeFile())
	var doc struct {
		Hooks map[string][]struct {
			Hooks []struct{ Type, URL, Command string } `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if pre := doc.Hooks["PreToolUse"]; len(pre) != 1 || pre[0].Hooks[0].Type != "command" || pre[0].Hooks[0].URL != "" {
		t.Errorf("PreToolUse: %+v", pre)
	}
	if c, _ := h.Status(); c != "installed" {
		t.Errorf("status after install: %s", c)
	}
}

// hookSettings is the part of Claude Code's settings.json these tests check.
type hookSettings struct {
	Permissions json.RawMessage
	Model       string
	Hooks       map[string][]hookGroup
}

type hookGroup struct {
	Matcher string
	Hooks   []struct {
		Type, URL, Command string
		Args               []string
		Headers            map[string]string
		Timeout            int
	}
}
