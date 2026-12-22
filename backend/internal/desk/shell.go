package desk

// `agentctl install-shell`: a claude function in the shell's startup file, so
// that a Claude typed by hand in a terminal starts through `agentctl run` and
// the deck can send to it. Only the deck's marked block is added or removed,
// after a timestamped backup, and only when asked (the CLI shows the change
// and asks, or takes --yes).

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/jsondoc"
)

const (
	shellBegin = "# >>> nido (agentctl install-shell) >>>"
	shellEnd   = "# <<< nido <<<"
)

// claudeDefined finds a claude alias or function the person wrote.
var claudeDefined = regexp.MustCompile(`^\s*(alias\s+(-\S+\s+)*claude=|claude\s*\(\)|function\s+claude(\s|\(|\{|$))`)

// Shell is the startup file of one shell of the person's.
type Shell struct {
	Name     string // zsh | bash
	Agentctl string // absolute path of agentctl
	Home     string
	ZDotDir  string // $ZDOTDIR, "" for Home
	GOOS     string
	Now      func() time.Time
}

// File is the startup file a new terminal reads.
func (s Shell) File() (string, error) {
	if s.GOOS == "windows" {
		return "", errors.New("this command writes zsh and bash files: on Windows add the function " +
			"to your PowerShell profile yourself (docs/desk-protocol.md)")
	}
	if s.Home == "" {
		return "", errors.New("the home folder is unknown")
	}
	switch s.Name {
	case "zsh":
		dir := s.ZDotDir
		if dir == "" {
			dir = s.Home
		}
		return filepath.Join(dir, ".zshrc"), nil
	case "bash":
		if s.GOOS != "darwin" {
			return filepath.Join(s.Home, ".bashrc"), nil
		}
		// Terminal on macOS starts a login shell, which reads the first of
		// these that exists: making .bash_profile would hide the others.
		for _, n := range []string{".bash_profile", ".bash_login", ".profile"} {
			if _, err := os.Stat(filepath.Join(s.Home, n)); err == nil {
				return filepath.Join(s.Home, n), nil
			}
		}
		return filepath.Join(s.Home, ".bash_profile"), nil
	}
	return "", fmt.Errorf("shell %q: only zsh and bash (docs/desk-protocol.md has the others)", s.Name)
}

// Block is the text added: a function, not an alias, so that a pipe or a
// script gets plain claude, and claude keeps working if agentctl goes away.
func (s Shell) Block() string {
	a := quoteArg(s.Agentctl, "linux")
	return shellBegin + `
# claude typed here goes through ` + "`agentctl run`" + `, so Nidō can send it a message
# you confirm. In a pipe or a script it is plain claude.
# Remove it with: agentctl uninstall-shell
function claude {
  if [ -t 0 ] && [ -t 1 ] && [ -x ` + a + ` ]; then
    ` + a + ` run claude "$@"
  else
    command claude "$@"
  fi
}
` + shellEnd + "\n"
}

// Run adds (install) or removes the block. With dryRun it writes nothing.
func (s Shell) Run(install, dryRun bool) (Change, error) {
	file, err := s.File()
	if err != nil {
		return Change{}, err
	}
	ch := Change{Tool: s.Name, File: file}
	if install && !filepath.IsAbs(s.Agentctl) {
		return ch, errors.New("agentctl's path is unknown")
	}
	// A dotfile that is a link stays a link: the file it points to changes.
	target := file
	if t, err := filepath.EvalSymlinks(file); err == nil {
		target = t
	} else if _, lerr := os.Lstat(file); lerr == nil {
		return ch, err
	}
	old, err := os.ReadFile(target)
	exists := err == nil
	if err != nil && !os.IsNotExist(err) {
		return ch, err
	}
	next, err := s.edit(string(old), install)
	if err != nil {
		return ch, fmt.Errorf("%s: %w", file, err)
	}
	if next == string(old) {
		return ch, nil
	}
	ch.Changed = true
	ch.Diff = lineDiff(string(old), next)
	if install {
		ch.Note = "Open a new terminal (or `source " + file + "`), then type claude as usual. " +
			"A Claude already open stays as it is: close it and `claude --resume`."
	}
	if dryRun {
		return ch, nil
	}
	mode := os.FileMode(0o644)
	if exists {
		if fi, err := os.Stat(target); err == nil {
			mode = fi.Mode().Perm()
		}
		now := time.Now
		if s.Now != nil {
			now = s.Now
		}
		ch.Backup = backupName(file, now())
		if err := jsondoc.WriteFile(ch.Backup, old, mode); err != nil {
			return ch, err
		}
	}
	if err := jsondoc.WriteFile(target, []byte(next), mode); err != nil {
		return ch, err
	}
	ch.Written = true
	return ch, nil
}

// edit returns old with the block added, updated or removed.
func (s Shell) edit(old string, install bool) (string, error) {
	before, after, found := old, "", false
	if i := strings.Index(old, shellBegin); i >= 0 {
		j := strings.Index(old[i:], shellEnd)
		if j < 0 {
			return "", fmt.Errorf("the line %q has no %q after it: edit the file by hand", shellBegin, shellEnd)
		}
		rest := old[i+j+len(shellEnd):]
		before, after, found = old[:i], strings.TrimPrefix(rest, "\n"), true
	}
	if !install {
		if !found {
			return old, nil
		}
		if strings.HasSuffix(before, "\n\n") { // the blank line added with it
			before = before[:len(before)-1]
		}
		return before + after, nil
	}
	for _, line := range strings.Split(before+after, "\n") {
		if claudeDefined.MatchString(line) {
			return "", fmt.Errorf("it already defines claude (%q): the deck doesn't replace it. "+
				"Remove it, or make it run `agentctl run claude` yourself", strings.TrimSpace(line))
		}
	}
	if !found && before != "" {
		if !strings.HasSuffix(before, "\n") {
			before += "\n"
		}
		before += "\n"
	}
	return before + s.Block() + after, nil
}
