package agentpath

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func fake(t *testing.T, dir, name string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFindAndLookPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PATH", t.TempDir())
	if _, ok := Find("claude"); ok {
		t.Fatal("found a tool that is nowhere")
	}
	if _, err := LookPath("claude"); err == nil {
		t.Fatal("LookPath found a tool that is nowhere")
	}
	want := fake(t, filepath.Join(home, ".local", "bin"), "claude")
	if got, ok := Find("claude"); !ok || got != want {
		t.Fatalf("Find = %q, %v; want %q", got, ok, want)
	}
	if got, err := LookPath("claude"); err != nil || got != want {
		t.Fatalf("LookPath = %q, %v; want %q", got, err, want)
	}
	// the PATH wins over a usual folder
	bin := t.TempDir()
	onPath := fake(t, bin, "claude")
	t.Setenv("PATH", bin)
	if got, _ := LookPath("claude"); got != onPath {
		t.Fatalf("LookPath = %q, want the one on the PATH %q", got, onPath)
	}
}

// A name with a separator is exec.LookPath's alone: no fallback to a usual folder.
func TestFindDoesNotSearchPaths(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PATH", t.TempDir())
	fake(t, filepath.Join(home, ".local", "bin"), "claude")
	for _, c := range []string{"", "sub/claude", `sub\claude`, "../claude"} {
		if p, ok := Find(c); ok {
			t.Errorf("Find(%q) = %q, want not found", c, p)
		}
	}
}
