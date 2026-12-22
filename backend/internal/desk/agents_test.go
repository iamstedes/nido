package desk

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

func TestServerAgentsAreListedInOrder(t *testing.T) {
	d := New(Options{Version: "test", Which: func(name string) bool { return name == "claude" }})
	got := d.Tree().Server.Agents
	want := []api.AgentInfo{{Harness: "claude", Found: true}, {Harness: "codex", Found: false}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("agents %+v, want %+v", got, want)
	}
}

// The disk is asked once in a while, not at every tree.
func TestAgentsAreKeptForAWhile(t *testing.T) {
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	asked := 0
	found := false
	d := New(Options{Version: "test", Now: func() time.Time { return now },
		Which: func(string) bool { asked++; return found }})
	d.Tree()
	d.Tree()
	if asked != 2 { // two tools, asked once
		t.Fatalf("asked %d times for two trees, want 2 (one per tool)", asked)
	}
	found = true
	now = now.Add(agentsEvery - time.Second)
	if d.Tree().Server.Agents[0].Found {
		t.Fatal("the answer changed before it expired")
	}
	now = now.Add(2 * time.Second)
	if !d.Tree().Server.Agents[0].Found || !d.Tree().Server.Agents[1].Found {
		t.Fatal("the answer did not refresh after it expired")
	}
}

func fakeTool(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := name
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	if err := os.WriteFile(filepath.Join(dir, file), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestAgentFoundOnThePathAndInUsualFolders(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PATH", t.TempDir()) // nothing on it

	if agentFound("claude") || agentFound("codex") {
		t.Fatal("found a tool that is nowhere")
	}
	// the native installer of Claude Code puts it in ~/.local/bin: not on an app's PATH
	fakeTool(t, filepath.Join(home, ".local", "bin"), "claude")
	if !agentFound("claude") {
		t.Fatal("missed claude in ~/.local/bin")
	}
	if agentFound("codex") {
		t.Fatal("found codex that is not there")
	}
	// on the PATH
	bin := t.TempDir()
	fakeTool(t, bin, "codex")
	t.Setenv("PATH", bin)
	if !agentFound("codex") {
		t.Fatal("missed codex on the PATH")
	}
}

// A folder with the tool's name is not the tool.
func TestAgentFoundIgnoresDirectories(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PATH", t.TempDir())
	name := "claude"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.MkdirAll(filepath.Join(home, ".local", "bin", name), 0o755); err != nil {
		t.Fatal(err)
	}
	if agentFound("claude") {
		t.Fatal("a folder counted as the tool")
	}
}

// Installing a tool while the app is open must reach it: a change in what is
// found makes the tree dirty, so it is pushed without a reconnect.
func TestAgentsChangeMakesTheTreeDirty(t *testing.T) {
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	found := false
	d := New(Options{Version: "test", Now: func() time.Time { return now },
		Which: func(string) bool { return found }})
	d.refreshAgents() // the first answer is not news
	dirty := func() bool { d.mu.Lock(); defer d.mu.Unlock(); return d.dirty }
	if dirty() {
		t.Fatal("the first answer made the tree dirty")
	}
	now = now.Add(agentsEvery + time.Second)
	d.refreshAgents() // asked again, nothing changed
	if dirty() {
		t.Fatal("an unchanged answer made the tree dirty")
	}
	found = true
	now = now.Add(agentsEvery - time.Second)
	d.refreshAgents() // not expired yet: the disk is not asked
	if dirty() {
		t.Fatal("the disk was asked before the answer expired")
	}
	now = now.Add(2 * time.Second)
	d.refreshAgents()
	if !dirty() {
		t.Fatal("a tool that appeared did not make the tree dirty")
	}
	if !d.Tree().Server.Agents[0].Found {
		t.Fatal("the tree does not say the tool is found")
	}
}
