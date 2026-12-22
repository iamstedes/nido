package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/iamstedes/nido/backend/internal/desk"
	"github.com/iamstedes/nido/backend/internal/desk/home"
)

// hookSocketArg is the socket the installed hook commands name: none for
// the default data folder; a test deck's own (AGENTSTERM_HOME) otherwise.
// On Windows always: the hook finds the default folder from LOCALAPPDATA or
// USERPROFILE, and the tool that runs it may not pass them on.
func hookSocketArg() string { return hookSocketArgFor(runtime.GOOS) }

func hookSocketArgFor(goos string) string {
	if home.Separate() || goos == "windows" {
		return Socket()
	}
	return ""
}

// ---- install-hooks, uninstall-hooks, hooks status -------------------------

const hooksUsage = `agentctl install-hooks [claude|codex|all] [--dry-run] [--yes]
agentctl uninstall-hooks [claude|codex|all] [--dry-run] [--yes]
agentctl hooks status          (global hooks only; project settings aren't read)
  Nidō's global hooks: every Claude Code and Codex session on
  this computer reports to the deck, and the deck can answer permission
  requests. Only the deck's own entries are added or removed; a timestamped
  backup is made before any change. --dry-run shows the change and writes
  nothing; without --yes you are asked first.
`

// hooksCmd runs install-hooks (install), uninstall-hooks or hooks status.
func hooksCmd(cmd string, args []string) int {
	if cmd == "hooks" {
		if len(args) == 0 || args[0] != "status" {
			fmt.Fprint(os.Stderr, hooksUsage)
			return 2
		}
		return hooksStatus()
	}
	install := cmd == "install-hooks"
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "show what would change, write nothing")
	yes := fs.Bool("yes", false, "don't ask before writing")
	fs.Usage = func() { fmt.Fprint(os.Stderr, hooksUsage) }
	tool, rest := "all", args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		tool, rest = args[0], args[1:]
	}
	if err := fs.Parse(rest); err != nil {
		return 2
	}
	var tools []string
	switch tool {
	case "all":
		tools = []string{"claude", "codex"}
	case "claude", "codex":
		tools = []string{tool}
	default:
		fmt.Fprint(os.Stderr, hooksUsage)
		return 2
	}
	h, err := localHooks()
	if err != nil {
		fmt.Fprintln(os.Stderr, "agentctl:", err)
		return 1
	}
	code := 0
	for _, t := range tools {
		ch, err := h.Run(t, install, true)
		if err != nil {
			fmt.Fprintf(os.Stderr, "agentctl: %s: %v\n", t, err)
			code = 1
			continue
		}
		if !ch.Changed {
			fmt.Printf("%s: %s is already up to date\n", t, ch.File)
			continue
		}
		fmt.Printf("%s: %s\n%s", t, ch.File, ch.Diff)
		if *dry {
			continue
		}
		if !*yes && !confirm(fmt.Sprintf("write %s? [y/N] ", ch.File)) {
			fmt.Println("left unchanged")
			continue
		}
		ch, err = h.Run(t, install, false)
		if err != nil {
			fmt.Fprintf(os.Stderr, "agentctl: %s: %v\n", t, err)
			code = 1
			continue
		}
		if ch.Backup != "" {
			fmt.Printf("written (backup: %s)\n", ch.Backup)
		} else {
			fmt.Println("written")
		}
		if ch.Note != "" {
			fmt.Println(ch.Note)
		}
	}
	return code
}

func hooksStatus() int {
	h, err := localHooks()
	if err != nil {
		fmt.Fprintln(os.Stderr, "agentctl:", err)
		return 1
	}
	c, x := h.Status()
	fmt.Printf("claude: %s (%s)\ncodex:  %s (%s)\n", c, h.ClaudeFile(), x, h.CodexFile())
	return 0
}

// localHooks is the installer for this computer's tools, as the service
// would install them: this binary and the service's socket.
func localHooks() (*desk.Hooks, error) {
	if err := home.Ensure(); err != nil {
		return nil, err
	}
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	self, _ = filepath.EvalSymlinks(self)
	return Hooks(self), nil
}

// Hooks installs hooks that run the agentctl at path self.
func Hooks(self string) *desk.Hooks {
	return &desk.Hooks{Agentctl: self, Socket: hookSocketArg(), ClaudeVersion: desk.ClaudeVersion}
}

// ---- install-shell, uninstall-shell ----------------------------------------

const shellUsage = `agentctl install-shell [zsh|bash] [--dry-run] [--yes]
agentctl uninstall-shell [zsh|bash] [--dry-run] [--yes]
  Adds a claude function to your shell's startup file (default: your $SHELL),
  so that claude, typed by hand, starts through agentctl run and Nidō
  can send it the messages you confirm. Sessions already open don't change.
  Only the deck's marked block is added or removed; a timestamped backup is
  made first. --dry-run shows the change and writes nothing; without --yes you
  are asked first.
`

// shellCmd runs install-shell (install) or uninstall-shell.
func shellCmd(cmd string, args []string) int {
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "")
	yes := fs.Bool("yes", false, "")
	fs.Usage = func() { fmt.Fprint(os.Stderr, shellUsage) }
	name, rest := filepath.Base(os.Getenv("SHELL")), args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		name, rest = args[0], args[1:]
	}
	if err := fs.Parse(rest); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprint(os.Stderr, shellUsage)
		return 2
	}
	fail := func(err error) int {
		fmt.Fprintf(os.Stderr, "agentctl %s: %v\n", cmd, err)
		return 1
	}
	self, err := os.Executable()
	if err != nil {
		return fail(err)
	}
	self, _ = filepath.EvalSymlinks(self)
	home, _ := os.UserHomeDir()
	sh := desk.Shell{Name: name, Agentctl: self, Home: home, ZDotDir: os.Getenv("ZDOTDIR"), GOOS: runtime.GOOS}
	install := cmd == "install-shell"
	ch, err := sh.Run(install, true)
	if err != nil {
		return fail(err)
	}
	if !ch.Changed {
		fmt.Printf("%s is already up to date\n", ch.File)
		return 0
	}
	fmt.Printf("%s\n%s", ch.File, ch.Diff)
	if *dry {
		return 0
	}
	if !*yes && !confirm(fmt.Sprintf("write %s? [y/N] ", ch.File)) {
		fmt.Println("left unchanged")
		return 0
	}
	if ch, err = sh.Run(install, false); err != nil {
		return fail(err)
	}
	if ch.Backup != "" {
		fmt.Printf("written (backup: %s)\n", ch.Backup)
	} else {
		fmt.Println("written")
	}
	if ch.Note != "" {
		fmt.Println(ch.Note)
	}
	return 0
}
