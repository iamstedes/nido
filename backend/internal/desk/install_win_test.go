package desk

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Windows (F15): Codex runs a hook command as cmd.exe /C "<command>" (its
// command_runner.rs adds the outer quotes). The command must survive it, and
// Git Bash. Claude Code starts agentctl itself, with args: no shell.

// cmdSlashC is what cmd.exe /C does with the line after /C when it starts
// with a quote: it keeps the quotes only when there are exactly two around
// the name of a program and nothing else; else (always here: the line has
// arguments) it drops the first and the last quote (cmd /?). Then the
// program parses its arguments.
func cmdSlashC(t *testing.T, line string) []string {
	t.Helper()
	if strings.HasPrefix(line, `"`) {
		line = line[1:]
		i := strings.LastIndex(line, `"`)
		line = line[:i] + line[i+1:]
	}
	in := false
	for _, r := range line {
		if r == '"' {
			in = !in
		} else if !in && strings.ContainsRune("&|<>^", r) {
			t.Fatalf("cmd.exe would read %q in %s", r, line)
		}
	}
	return argvWindows(line)
}

// argvWindows splits a command line as CommandLineToArgvW does (the
// backslash rules included); the first word takes no backslash rules.
func argvWindows(line string) []string {
	var out []string
	var cur strings.Builder
	in, have, first := false, false, true
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case c == '\\' && !first:
			n := 0
			for i < len(line) && line[i] == '\\' {
				n++
				i++
			}
			if i < len(line) && line[i] == '"' {
				cur.WriteString(strings.Repeat(`\`, n/2))
				if n%2 == 1 {
					cur.WriteByte('"')
				} else {
					in = !in
				}
				have = true
			} else {
				cur.WriteString(strings.Repeat(`\`, n))
				i--
				have = true
			}
		case c == '"':
			in, have = !in, true
		case (c == ' ' || c == '\t') && !in:
			if have {
				out = append(out, cur.String())
				cur.Reset()
				have, first = false, false
			}
		default:
			cur.WriteByte(c)
			have = true
		}
	}
	if have {
		out = append(out, cur.String())
	}
	return out
}

// bashC is the words bash -c makes of a command (Git Bash on Windows).
func bashC(t *testing.T, command string) []string {
	t.Helper()
	bash := testBash(t)
	out, err := exec.Command(bash, "-c", `printf '%s\n' `+command).Output()
	if err != nil {
		t.Fatalf("bash -c: %v", err)
	}
	return strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
}

func TestWindowsHookCommands(t *testing.T) {
	for _, c := range []struct{ exe, sock string }{
		{`C:\Users\Ada\AppData\Local\Programs\nido\agentctl.exe`, ""},
		{`C:\Program Files\Nido App\agentctl.exe`, ""},
		{`C:\Users\Ada\AppData\Local\Programs\nido\agentctl.exe`, `C:\Users\Ada\deck-test\agentd.sock`},
		{`C:\Program Files\Nido App\agentctl.exe`, `C:\Users\Ada Lovelace\deck test\agentd.sock`},
	} {
		h := &Hooks{Agentctl: c.exe, Socket: c.sock, GOOS: "windows"}
		for _, tool := range []string{"claude", "codex"} {
			want := []string{c.exe, "hook", tool}
			if c.sock != "" {
				want = append(want, "--socket", c.sock)
			}
			cmd := h.command(tool)
			// Codex: cmd.exe /C "<command>".
			if got := cmdSlashC(t, `"`+cmd+`"`); strings.Join(got, "|") != strings.Join(want, "|") {
				t.Errorf("cmd.exe /C %s:\n got %q\nwant %q", cmd, got, want)
			}
			// Git Bash.
			if got := bashC(t, cmd); strings.Join(got, "|") != strings.Join(want, "|") {
				t.Errorf("bash -c %s:\n got %q\nwant %q", cmd, got, want)
			}
		}
	}
}

// Claude gets the program and its arguments apart, as they are.
func TestWindowsClaudeArgs(t *testing.T) {
	h := &Hooks{Agentctl: `C:\Program Files\Nido App\agentctl.exe`, Socket: `C:\Users\Ada Lovelace\deck test\agentd.sock`, GOOS: "windows"}
	for _, ev := range ClaudeEvents {
		var g struct {
			Hooks []struct {
				Command string
				Args    []string
			}
		}
		if err := json.Unmarshal(h.claudeGroup(ev), &g); err != nil {
			t.Fatal(err)
		}
		if x := g.Hooks[0]; x.Command != h.Agentctl || strings.Join(x.Args, "|") != "hook|claude|--socket|"+h.Socket {
			t.Errorf("%s: %+v", ev, x)
		}
	}
}

// The Windows paths go through JSON untouched (backslashes escaped).
func TestWindowsInstallCodexJSON(t *testing.T) {
	h := testHooks(t)
	h.GOOS, h.Agentctl = "windows", `C:\Program Files\Nido App\agentctl.exe`
	if _, err := h.Run("codex", true, false); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(h.CodexFile())
	if !strings.Contains(string(b), `C:\\Program Files\\Nido App\\agentctl.exe`) {
		t.Errorf("hooks.json: %s", b)
	}
	var doc struct {
		Hooks map[string][]struct {
			Hooks []struct{ Command string } `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if got := doc.Hooks["PermissionRequest"][0].Hooks[0].Command; got != `"C:\Program Files\Nido App\agentctl.exe" hook codex` {
		t.Errorf("command %s", got)
	}
	if c, x := h.Status(); x != "untrusted" {
		t.Errorf("status %s %s", c, x)
	}
}

// A settings.json saved by a Windows editor: CRLF line ends, maybe a
// UTF-8 byte order mark. install-hooks keeps the user's settings and leaves
// a file Claude Code reads.
func TestWindowsSettingsCRLFAndBOM(t *testing.T) {
	for _, bom := range []bool{false, true} {
		h := testHooks(t)
		h.GOOS, h.Agentctl = "windows", `C:\Program Files\Nido App\agentctl.exe`
		in := strings.ReplaceAll(userSettings, "\n", "\r\n")
		if bom {
			in = "\uFEFF" + in
		}
		if err := os.WriteFile(h.ClaudeFile(), []byte(in), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := h.Run("claude", true, false); err != nil {
			t.Fatalf("bom=%v: %v", bom, err)
		}
		b, _ := os.ReadFile(h.ClaudeFile())
		var doc map[string]any
		if err := json.Unmarshal(b, &doc); err != nil {
			t.Fatalf("bom=%v: not JSON after install: %v", bom, err)
		}
		if doc["model"] != "opus" || doc["permissions"] == nil {
			t.Errorf("bom=%v: user settings lost: %v", bom, doc)
		}
		if c, _ := h.Status(); c != "installed" {
			t.Errorf("bom=%v: status %s", bom, c)
		}
		if _, err := h.Run("claude", false, false); err != nil {
			t.Fatalf("bom=%v: uninstall: %v", bom, err)
		}
	}
}

// testBash is the bash Claude Code would run a hook with. On Windows that
// is Git Bash (CLAUDE_CODE_GIT_BASH_PATH, else Git's own folder): the bash
// of WSL in System32 runs Linux paths and is no stand-in, so the test skips.
func testBash(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "windows" {
		bash, err := exec.LookPath("bash")
		if err != nil {
			t.Skip("no bash")
		}
		return bash
	}
	candidates := []string{os.Getenv("CLAUDE_CODE_GIT_BASH_PATH")}
	for _, env := range []string{"ProgramFiles", "ProgramW6432", "LOCALAPPDATA"} {
		if dir := os.Getenv(env); dir != "" {
			candidates = append(candidates, filepath.Join(dir, "Git", "bin", "bash.exe"),
				filepath.Join(dir, "Programs", "Git", "bin", "bash.exe"))
		}
	}
	if p, err := exec.LookPath("bash"); err == nil && !isWSLBash(p) {
		candidates = append(candidates, p)
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
			return c
		}
	}
	t.Skip("no Git Bash (the bash in System32 is WSL's, not the one Claude Code runs hooks with)")
	return ""
}

// isWSLBash: the bash.exe Windows ships for WSL, in System32 (or SysWOW64).
func isWSLBash(path string) bool {
	p := strings.ToLower(filepath.Clean(path))
	return strings.Contains(p, `\windows\system32\`) || strings.Contains(p, `\windows\syswow64\`)
}

func TestIsWSLBash(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows paths: filepath.Clean is the Windows one only there")
	}
	for p, want := range map[string]bool{
		`C:\Windows\System32\bash.exe`:      true,
		`C:\WINDOWS\system32\bash.exe`:      true,
		`C:\Program Files\Git\bin\bash.exe`: false,
	} {
		if isWSLBash(p) != want {
			t.Errorf("%s: %v", p, !want)
		}
	}
}
