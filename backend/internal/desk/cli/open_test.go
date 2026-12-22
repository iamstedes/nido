//go:build linux

package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestOpenTerminalRunsInHostileFolder: `agentctl open-terminal --cwd DIR --
// prog args` with a stand-in x-terminal-emulator (it runs what follows -e)
// reaches `agentctl run --launch`, which runs prog in DIR with args intact,
// whatever DIR is called; nothing else runs.
func TestOpenTerminalRunsInHostileFolder(t *testing.T) {
	if testing.Short() {
		t.Skip("builds agentctl")
	}
	home, err := os.MkdirTemp("", "dkot")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	t.Setenv("AGENTSTERM_HOME", home)
	bin := filepath.Join(home, "bin")
	if b, err := exec.Command("go", "build", "-o", filepath.Join(bin, "agentctl"), "../../../cmd/nido/agentctl").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, b)
	}
	os.WriteFile(filepath.Join(bin, "x-terminal-emulator"),
		[]byte("#!/bin/sh\n[ \"$1\" = -e ] || exit 9\nshift\nexec \"$@\" </dev/null >/dev/null 2>&1\n"), 0o700)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	dir := filepath.Join(home, `it's "x"; touch pwned & $(touch pwned2)`)
	os.Mkdir(dir, 0o700)
	out := filepath.Join(home, "out")
	cmd := exec.Command(filepath.Join(bin, "agentctl"), "open-terminal", "--cwd", dir, "--",
		"sh", "-c", `pwd > "$0"; printf '%s' "$1" >> "$0"`, out, "arg; with `quotes'")
	cmd.Dir = home
	start := time.Now()
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("open-terminal: %v\n%s", err, b)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("open-terminal waited for the session")
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		b, _ := os.ReadFile(out)
		if got := string(b); got == dir+"\narg; with `quotes'" {
			break
		} else if time.Now().After(deadline) {
			t.Fatalf("the session wrote %q", got)
		}
		time.Sleep(20 * time.Millisecond)
	}
	for _, p := range []string{"pwned", "pwned2"} {
		if _, err := os.Stat(filepath.Join(home, p)); err == nil {
			t.Fatal("a folder name ran a command")
		}
	}
	if left, _ := filepath.Glob(filepath.Join(home, "launch", "*")); len(left) != 0 {
		t.Fatalf("launch files left: %v", left)
	}

	// --print opens nothing and writes no launch
	b, err := exec.Command(filepath.Join(bin, "agentctl"), "open-terminal", "--print", "--cwd", dir).Output()
	if err != nil || !strings.Contains(string(b), `"terminal": "x-terminal-emulator"`) || strings.Contains(string(b), "pwned") {
		t.Fatalf("--print: %v\n%s", err, b)
	}
	if left, _ := filepath.Glob(filepath.Join(home, "launch", "*.json")); len(left) != 0 {
		t.Fatalf("--print wrote a launch: %v", left)
	}
}
