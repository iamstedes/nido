// Package launch is `agentctl open-terminal`: it opens a new window of the
// system's terminal running `agentctl run <program> [args]` in a folder, so
// a session the deck can send to starts without typing anything.
//
// The folder and the arguments never pass through a shell, Terminal.app,
// wt.exe or cmd.exe: open-terminal writes them to a private file
// (<data>/launch/<id>.json, 0600, in a 0700 folder) and the new window runs
// only `<agentctl> run --launch <id>`, the id being 16 hex characters.
// `agentctl run --launch` takes the file (once: it deletes it, and refuses
// one older than MaxAge), moves to the folder and runs the program. A
// folder named `"; rm -rf ~ #` is just a folder name.
package launch

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/home"
)

// Spec is what the new window runs.
type Spec struct {
	Cwd     string    `json:"cwd"`
	Args    []string  `json:"args"` // the program and its arguments
	Created time.Time `json:"created"`
}

// MaxAge: a launch file older than this is refused (a window that never
// opened leaves one behind; it must not run later).
const MaxAge = 2 * time.Minute

// Dir is the private folder of launch files and scripts.
func Dir() string { return filepath.Join(home.Data(), "launch") }

func newID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// ValidID reports whether s has the form of a launch id.
func ValidID(s string) bool {
	if len(s) != 16 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func specPath(id string) string { return filepath.Join(Dir(), id+".json") }

func ensureDir() error {
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		return err
	}
	return os.Chmod(Dir(), 0o700)
}

// Write stores a launch for cwd (an existing folder, made absolute) and
// args, and returns its id.
func Write(cwd string, args []string) (string, error) {
	if len(args) == 0 || args[0] == "" {
		return "", errors.New("no program to run")
	}
	abs, err := filepath.Abs(cwd)
	if err != nil {
		return "", err
	}
	fi, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if !fi.IsDir() {
		return "", fmt.Errorf("%s is not a folder", abs)
	}
	if err := ensureDir(); err != nil {
		return "", err
	}
	sweep()
	b, err := json.Marshal(Spec{Cwd: abs, Args: args, Created: time.Now().UTC()})
	if err != nil {
		return "", err
	}
	id := newID()
	f, err := os.OpenFile(specPath(id), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		os.Remove(specPath(id))
		return "", err
	}
	return id, f.Close()
}

// Take claims launch id, reads it and deletes it: a launch runs once.
// The claim is a rename, which only one of several windows asking at the
// same moment can win; the others find no file and are refused. A launch
// that is refused after the claim (not private, damaged, too old) is
// gone too: it is opened again from the deck.
func Take(id string) (Spec, error) {
	if !ValidID(id) {
		return Spec{}, fmt.Errorf("bad launch id %q", id)
	}
	p := specPath(id)
	claimed := filepath.Join(Dir(), id+"."+newID()+".taken")
	if err := os.Rename(p, claimed); err != nil {
		return Spec{}, fmt.Errorf("no such launch (already used, or opened elsewhere)")
	}
	defer os.Remove(claimed)
	if err := checkPrivate(claimed); err != nil {
		return Spec{}, err
	}
	b, err := os.ReadFile(claimed)
	if err != nil {
		return Spec{}, err
	}
	var s Spec
	if err := json.Unmarshal(b, &s); err != nil || len(s.Args) == 0 || s.Cwd == "" {
		return Spec{}, errors.New("the launch file is damaged")
	}
	if age := time.Since(s.Created); age > MaxAge || age < -time.Minute {
		return Spec{}, errors.New("the launch is too old: open the session again from the deck")
	}
	return s, nil
}

// sweep removes launch files and scripts left behind by windows that never
// opened (they would be refused anyway).
func sweep() {
	ents, _ := os.ReadDir(Dir())
	for _, e := range ents {
		if fi, err := e.Info(); err == nil && time.Since(fi.ModTime()) > 5*MaxAge {
			os.Remove(filepath.Join(Dir(), e.Name()))
		}
	}
}
