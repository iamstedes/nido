package launch

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// hostile folder names: each would run a command if it reached a shell,
// AppleScript, wt.exe or cmd.exe unquoted.
var hostile = []string{
	`it's "quoted"`,
	`a; touch pwned`,
	`b && touch pwned & c`,
	`$(touch pwned)`,
	"`touch pwned`",
	`d | calc.exe`,
	`%PATH% ^& echo`,
	`e\"; do shell script "touch pwned" --`,
	"nl\nrm -rf x",
	`-d C:\ ; new-tab cmd`,
	`space and 'single' and ünïcode`,
}

func testHome(t *testing.T) string {
	t.Helper()
	d, err := os.MkdirTemp("", "dkl")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	t.Setenv("AGENTSTERM_HOME", d)
	return d
}

func TestHostileFoldersRoundTrip(t *testing.T) {
	h := testHome(t)
	for _, name := range hostile {
		if runtime.GOOS == "windows" && strings.ContainsAny(name, "\"|\n<>*?") {
			continue // not a valid folder name there
		}
		dir := filepath.Join(h, name)
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		args := []string{"claude", "--append-system-prompt", name}
		id, err := Write(dir, args)
		if err != nil {
			t.Fatal(err)
		}
		for _, goos := range []string{"darwin", "windows", "linux"} {
			p, err := For(goos, "/opt/agentctl", id, func(n string) (string, error) { return "/bin/" + n, nil })
			if err != nil {
				t.Fatal(err)
			}
			all := strings.Join(p.Argv, "\x00") + p.Script
			if strings.Contains(all, name) {
				t.Fatalf("%s: the folder name reached the %s command: %q", goos, p.Terminal, all)
			}
		}
		s, err := Take(id)
		if err != nil {
			t.Fatal(err)
		}
		if s.Cwd != dir || strings.Join(s.Args, "\x00") != strings.Join(args, "\x00") {
			t.Fatalf("round trip: %+v", s)
		}
		if _, err := Take(id); err == nil {
			t.Fatal("a launch ran twice")
		}
	}
}

func TestPlans(t *testing.T) {
	testHome(t)
	id := "0123456789abcdef"
	found := func(n string) (string, error) { return `C:\Users\x\AppData\Local\Microsoft\WindowsApps\` + n, nil }
	none := func(string) (string, error) { return "", exec.ErrNotFound }

	p, _ := For("darwin", "/Users/x/bin/agentctl", id, none)
	if p.Terminal != "Terminal.app" || p.Argv[0] != "/usr/bin/open" || p.Argv[3] != p.ScriptPath ||
		!strings.HasSuffix(p.ScriptPath, id+".command") || !strings.HasPrefix(p.ScriptPath, Dir()) {
		t.Fatalf("darwin: %+v", p)
	}
	want := "#!/bin/sh\nrm -f -- '" + p.ScriptPath + "'\nexec '/Users/x/bin/agentctl' run --launch " + id + "\n"
	if p.Script != want {
		t.Fatalf("darwin script:\n%s\nwant\n%s", p.Script, want)
	}

	p, _ = For("windows", `C:\tools;x\agentctl.exe`, id, found)
	if p.Terminal != "Windows Terminal" || strings.Join(p.Argv[1:], " ") !=
		`-w new new-tab C:\tools\;x\agentctl.exe run --launch `+id {
		t.Fatalf("windows terminal: %q", p.Argv)
	}
	p, _ = For("windows", `C:\tools\agentctl.exe`, id, none)
	if p.Terminal != "console" || !p.NewConsole || strings.Join(p.Argv, " ") != `C:\tools\agentctl.exe run --launch `+id {
		t.Fatalf("console: %+v", p)
	}
	p, _ = For("linux", "/usr/bin/agentctl", id, func(n string) (string, error) { return "/usr/bin/" + n, nil })
	if strings.Join(p.Argv, " ") != "/usr/bin/x-terminal-emulator -e /usr/bin/agentctl run --launch "+id {
		t.Fatalf("linux: %q", p.Argv)
	}
	if _, err := For("linux", "/a", id, none); !errors.Is(err, ErrNoTerminal) {
		t.Fatalf("no terminal: %v", err)
	}
	if _, err := For("darwin", "/a", "../../x", none); err == nil {
		t.Fatal("bad id accepted")
	}
}

// agentctl's own path, however odd, is one word for sh: checked by
// letting sh print it (printf only, nothing else runs).
func TestShQuote(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no sh")
	}
	for _, s := range append(hostile, `/Applications/Nido App.app/Contents/MacOS/agentctl`, `'`, `''`, `\`) {
		out, err := exec.Command("/bin/sh", "-c", "printf '%s' "+shQuote(s)).Output()
		if err != nil || string(out) != s {
			t.Fatalf("shQuote(%q): sh read %q (%v)", s, out, err)
		}
	}
}

func TestTakeRefuses(t *testing.T) {
	h := testHome(t)
	if _, err := Take("../../etc/passwd"); err == nil {
		t.Fatal("bad id")
	}
	if _, err := Take("0123456789abcdef"); err == nil {
		t.Fatal("missing launch")
	}
	if _, err := Write(filepath.Join(h, "nope"), []string{"claude"}); err == nil {
		t.Fatal("a missing folder")
	}
	if _, err := Write(h, nil); err == nil {
		t.Fatal("no program")
	}
	// too old
	id, _ := Write(h, []string{"claude"})
	old := time.Now().Add(-MaxAge - time.Minute)
	b, _ := os.ReadFile(specPath(id))
	b = []byte(strings.Replace(string(b), `"created":"`, `"created":"`+old.UTC().Format(time.RFC3339Nano)+`","x":"`, 1))
	os.WriteFile(specPath(id), b, 0o600)
	if _, err := Take(id); err == nil || !strings.Contains(err.Error(), "too old") {
		t.Fatalf("an old launch: %v", err)
	}
	if runtime.GOOS != "windows" {
		id, _ := Write(h, []string{"claude"})
		os.Chmod(specPath(id), 0o644)
		if _, err := Take(id); err == nil {
			t.Fatal("a launch file others can read was taken")
		}
		if fi, _ := os.Stat(Dir()); fi.Mode().Perm() != 0o700 {
			t.Fatalf("launch folder mode %v", fi.Mode().Perm())
		}
	}
}

// Start writes the macOS script 0700 and starts the command, without
// waiting (here a harmless true).
func TestStartWritesScript(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("posix")
	}
	testHome(t)
	ensureDir()
	path := filepath.Join(Dir(), "0123456789abcdef.command")
	if err := Start(Plan{Script: "#!/bin/sh\n", ScriptPath: path, Argv: []string{"true"}}); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("script: %v %v", fi, err)
	}
}

// A launch runs once, even when several windows ask for it at the same
// moment: only the one that claims the file may go on.
func TestTakeRunsOnceUnderConcurrency(t *testing.T) {
	h := testHome(t)
	for round := 0; round < 100; round++ {
		id, err := Write(h, []string{"claude"})
		if err != nil {
			t.Fatal(err)
		}
		const askers = 16
		var won atomic.Int32
		var ready, done sync.WaitGroup
		start := make(chan struct{})
		ready.Add(askers)
		done.Add(askers)
		for i := 0; i < askers; i++ {
			go func() {
				defer done.Done()
				ready.Done()
				<-start
				if _, err := Take(id); err == nil {
					won.Add(1)
				}
			}()
		}
		ready.Wait()
		close(start)
		done.Wait()
		if n := won.Load(); n != 1 {
			t.Fatalf("round %d: %d of %d concurrent Take calls got the launch; want exactly 1", round, n, askers)
		}
		if ents, _ := os.ReadDir(Dir()); len(ents) != 0 {
			t.Fatalf("round %d: files left behind: %v", round, ents)
		}
	}
}
