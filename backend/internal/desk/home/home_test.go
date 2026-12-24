package home

import (
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDefaultData(t *testing.T) {
	user := func() (string, error) { return "/home/user", nil }
	none := func(string) string { return "" }
	for _, goos := range []string{"linux", "darwin"} {
		if got, want := defaultData(goos, none, user), filepath.Join("/home/user", ".local", "share", "nido"); got != want {
			t.Errorf("%s: %q, want %q", goos, got, want)
		}
	}
	env := map[string]string{"LOCALAPPDATA": "L", "USERPROFILE": "P"}
	get := func(k string) string { return env[k] }
	if got := defaultData("windows", get, user); got != filepath.Join("L", "nido") {
		t.Errorf("windows: %q", got)
	}
	delete(env, "LOCALAPPDATA")
	if got := defaultData("windows", get, user); got != filepath.Join("P", "AppData", "Local", "nido") {
		t.Errorf("windows without LOCALAPPDATA: %q", got)
	}
	lost := func() (string, error) { return "", errors.New("no home") }
	if got := defaultData("linux", none, lost); !strings.HasPrefix(got, os.TempDir()) {
		t.Errorf("no home folder: %q", got)
	}
}

func TestSeparateDeck(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "deck")
	t.Setenv(Env, dir)
	if !Separate() || Data() != dir || Config() != filepath.Join(dir, "config.json") {
		t.Fatalf("data %q config %q", Data(), Config())
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Ensure(); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(dir); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o700 {
		t.Errorf("mode %v, want 0700", fi.Mode().Perm())
	}
}

func TestSocketFits(t *testing.T) {
	if got := socketIn("/d", "/tmp"); got != filepath.Join("/d", "agentd.sock") {
		t.Errorf("short: %q", got)
	}
	a, b := socketIn("/"+strings.Repeat("a", 120), "/tmp"), socketIn("/"+strings.Repeat("b", 120), "/tmp")
	if a == b || len(a) > maxSocketPath || filepath.Dir(a) != filepath.Clean("/tmp") {
		t.Errorf("long: %q %q", a, b)
	}
}

func TestDataWithoutHOME(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows doesn't use HOME")
	}
	me, err := user.Current()
	if err != nil || me.HomeDir == "" {
		t.Skip("the system doesn't know this user's home folder")
	}
	t.Setenv(Env, "")
	t.Setenv("HOME", "")
	if got, want := Data(), filepath.Join(me.HomeDir, ".local", "share", "nido"); got != want {
		t.Errorf("%q, want %q", got, want)
	}
}
