package home

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestLongSocketGoesInThePrivateFolder(t *testing.T) {
	defer func(before string) { runtimeFolders = before }(runtimeFolders)
	runtimeFolders = t.TempDir()
	t.Setenv(Env, "/"+strings.Repeat("a", 120))
	own := filepath.Join(runtimeFolders, strconv.Itoa(os.Getuid()))

	in := func(when, want string) {
		t.Helper()
		if got := filepath.Dir(Socket()); got != want {
			t.Errorf("%s: the socket is in %s, want %s", when, got, want)
		}
		if got := filepath.Dir(ShortSocket("x")); got != want {
			t.Errorf("%s: a run's socket is in %s, want %s", when, got, want)
		}
	}
	in("no such folder", os.TempDir())
	if err := os.Mkdir(own, 0o700); err != nil {
		t.Fatal(err)
	}
	in("private folder", own)
	t.Setenv("XDG_RUNTIME_DIR", "/elsewhere")
	in("whatever the variable says", own)
	if err := os.Chmod(own, 0o755); err != nil {
		t.Fatal(err)
	}
	in("open to others", os.TempDir())
	if err := os.Chmod(own, 0o700); err != nil {
		t.Fatal(err)
	}
	defer func(before func() int) { uid = before }(uid)
	uid = func() int { return os.Getuid() + 1 }
	in("of another user", os.TempDir())
}
