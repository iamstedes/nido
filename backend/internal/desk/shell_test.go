package desk

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func testShell(t *testing.T, name string) Shell {
	t.Helper()
	return Shell{Name: name, Agentctl: "/opt/nido app/agentctl", Home: t.TempDir(), GOOS: "linux"}
}

func TestInstallShell(t *testing.T) {
	s := testShell(t, "zsh")
	file := filepath.Join(s.Home, ".zshrc")
	old := "export A=1\n# claude() in a comment is nobody's\n"
	os.WriteFile(file, []byte(old), 0o600)

	ch, err := s.Run(true, true)
	if err != nil || !ch.Changed || ch.Written || !strings.Contains(ch.Diff, "+ function claude {") {
		t.Fatalf("preview: %+v, %v", ch, err)
	}
	if fileString(t, file) != old {
		t.Fatal("the preview wrote")
	}
	ch, err = s.Run(true, false)
	if err != nil || !ch.Written || fileString(t, ch.Backup) != old {
		t.Fatalf("install: %+v, %v", ch, err)
	}
	got := fileString(t, file)
	if !strings.HasPrefix(got, old+"\n"+shellBegin) || !strings.Contains(got, `'/opt/nido app/agentctl' run claude "$@"`) {
		t.Fatalf("installed:\n%s", got)
	}
	if fi, _ := os.Stat(file); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode().Perm())
	}
	if ch, err = s.Run(true, false); err != nil || ch.Changed {
		t.Fatalf("twice: %+v, %v", ch, err)
	}
	// agentctl moved: the block is replaced, not added again
	s.Agentctl = "/usr/local/bin/agentctl"
	if _, err = s.Run(true, false); err != nil || strings.Count(fileString(t, file), shellBegin) != 1 {
		t.Fatalf("update: %v\n%s", err, fileString(t, file))
	}
	os.WriteFile(file, []byte(fileString(t, file)+"export B=2\n"), 0o600)
	if _, err = s.Run(false, false); err != nil || fileString(t, file) != old+"export B=2\n" {
		t.Fatalf("uninstall: %v\n%q", err, fileString(t, file))
	}
	if ch, err = s.Run(false, false); err != nil || ch.Changed {
		t.Fatalf("uninstall twice: %+v, %v", ch, err)
	}
}

func TestInstallShellLeavesTheirOwnClaude(t *testing.T) {
	for _, line := range []string{`alias claude="$HOME/.claude/local/claude"`, "claude() {", "  function claude {", "alias -g claude=x"} {
		s := testShell(t, "zsh")
		file := filepath.Join(s.Home, ".zshrc")
		os.WriteFile(file, []byte(line+"\n"), 0o644)
		if _, err := s.Run(true, false); err == nil || fileString(t, file) != line+"\n" {
			t.Errorf("%q: %v", line, err)
		}
	}
}

func TestInstallShellFiles(t *testing.T) {
	s := testShell(t, "zsh")
	real := filepath.Join(s.Home, "dotfiles-zshrc")
	os.WriteFile(real, []byte("x=1\n"), 0o644)
	link := filepath.Join(s.Home, ".zshrc")
	if runtime.GOOS != "windows" {
		os.Symlink(real, link)
		if _, err := s.Run(true, false); err != nil {
			t.Fatal(err)
		}
		if fi, _ := os.Lstat(link); fi.Mode()&os.ModeSymlink == 0 || !strings.Contains(fileString(t, real), shellBegin) {
			t.Fatal("the link was replaced")
		}
	}
	s.ZDotDir = t.TempDir()
	if f, _ := s.File(); f != filepath.Join(s.ZDotDir, ".zshrc") {
		t.Errorf("ZDOTDIR: %s", f)
	}
	b := testShell(t, "bash")
	if f, _ := b.File(); f != filepath.Join(b.Home, ".bashrc") {
		t.Errorf("bash on linux: %s", f)
	}
	b.GOOS = "darwin"
	os.WriteFile(filepath.Join(b.Home, ".profile"), nil, 0o644)
	if f, _ := b.File(); f != filepath.Join(b.Home, ".profile") {
		t.Errorf("bash on macOS with .profile only: %s", f)
	}
	for _, bad := range []Shell{{Name: "fish", Home: "/h"}, {Name: "zsh", Home: "/h", GOOS: "windows"}} {
		if _, err := bad.File(); err == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
}

// The block, sourced by the real shells: in a pipe claude is plain claude.
func TestShellBlockInAPipe(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("zsh and bash")
	}
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\necho plain \"$@\"\n"), 0o755)
	wrapper := filepath.Join(bin, "agentctl")
	os.WriteFile(wrapper, []byte("#!/bin/sh\necho wrapped\n"), 0o755)
	s := Shell{Agentctl: wrapper}
	for _, sh := range []string{"zsh", "bash"} {
		path, err := exec.LookPath(sh)
		if err != nil {
			continue
		}
		cmd := exec.Command(path, "-c", s.Block()+"claude -p 'two words' </dev/null | cat")
		cmd.Env = []string{"PATH=" + bin + ":/usr/bin:/bin"}
		out, err := cmd.CombinedOutput()
		if err != nil || string(out) != "plain -p two words\n" {
			t.Errorf("%s: %q, %v", sh, out, err)
		}
	}
}

func fileString(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
