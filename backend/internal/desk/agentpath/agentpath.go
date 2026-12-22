// Package agentpath finds the coding tools (claude, codex) the way the deck
// needs to: on the PATH, and in the folders where they usually go. A daemon or
// an app started from the Dock or the start menu often has a shorter PATH than a
// terminal, and the native installer of Claude Code puts it in ~/.local/bin.
//
// Both sides use it, so what the daemon reports as found is what
// `agentctl run` can then start: discovery (internal/desk/agents.go) and the
// run wrapper (internal/desk/run).
package agentpath

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Find returns the path of command, and whether it was found. A name with a
// path separator is not searched for: it is exec.LookPath's job alone.
func Find(command string) (string, bool) {
	if p, err := exec.LookPath(command); err == nil {
		return p, true
	}
	if command == "" || strings.ContainsAny(command, `/\`) {
		return "", false
	}
	names := []string{command}
	if runtime.GOOS == "windows" {
		names = []string{command + ".exe", command + ".cmd", command + ".bat"}
	}
	for _, dir := range usualDirs() {
		for _, n := range names {
			p := filepath.Join(dir, n)
			if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
				return p, true
			}
		}
	}
	return "", false
}

// LookPath is exec.LookPath with the usual folders as a fallback. When nothing
// is found it returns exec.LookPath's own error.
func LookPath(command string) (string, error) {
	p, err := exec.LookPath(command)
	if err == nil {
		return p, nil
	}
	if q, ok := Find(command); ok {
		return q, nil
	}
	return "", err
}

func usualDirs() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	var dirs []string
	if home != "" {
		dirs = append(dirs,
			filepath.Join(home, ".local", "bin"),
			filepath.Join(home, ".claude", "local"),
			filepath.Join(home, ".npm-global", "bin"),
			filepath.Join(home, ".bun", "bin"),
			filepath.Join(home, ".volta", "bin"),
		)
	}
	switch runtime.GOOS {
	case "darwin", "linux":
		dirs = append(dirs, "/opt/homebrew/bin", "/usr/local/bin")
	case "windows":
		if ad := os.Getenv("APPDATA"); ad != "" {
			dirs = append(dirs, filepath.Join(ad, "npm"))
		}
	}
	return dirs
}
