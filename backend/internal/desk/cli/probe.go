package cli

// agentctl hook-probe: phase 0 of Nidō (docs/PLAN.md). It
// records what Claude Code and Codex really send to hooks. It never changes
// a settings file: `config` prints the block to paste into a test profile.

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/probe"
)

const probeUsage = `agentctl hook-probe: records raw hook events (phase 0, diagnostics only)

  agentctl hook-probe serve [--addr 127.0.0.1:7359] [--dir DIR] [--permission empty|allow|deny] [--hold 0s]
        listen for Claude Code http hooks and record every call
  agentctl hook-probe codex [--dir DIR] [--permission empty|allow|deny] [--hold 0s]
        (Codex command hook) record the event read on stdin
  agentctl hook-probe config claude [--addr ADDR] [--hold 0s]
  agentctl hook-probe config codex  [--dir DIR] [--permission P] [--hold 0s]
        print the hooks block to paste into a TEST profile (nothing is written)
  agentctl hook-probe setup-project NEWDIR [--addr ADDR] [--dir DIR] [--permission P] [--hold 0s]
        make a NEW test folder whose project settings (.claude/settings.local.json,
        .codex/hooks.json) send its sessions' events to the probe; your own
        ~/.claude and ~/.codex files are not touched
  agentctl hook-probe summary [--dir DIR]
        which events arrived, from which source and OS, with which fields
  agentctl hook-probe anonymize --in FILE --out FILE [--home H] [--user U] [--host N] [--replace from=to]...
        a copy safe for the repository's fixtures

  --permission / --hold: how a PermissionRequest is answered: wait --hold, then
  allow, deny, or answer nothing (empty: the app's own dialog should take over).
  DIR defaults to ~/nido-probe. Records hold prompts and paths: keep them local.
`

func defaultProbeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "nido-probe"
	}
	return filepath.Join(home, "nido-probe")
}

// hookProbe runs the command and returns the exit code.
func hookProbe(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, probeUsage)
		return 2
	}
	var err error
	switch args[0] {
	case "serve":
		err = probeServe(args[1:])
	case "codex":
		probeCodex(args[1:]) // a hook: always exits 0, prints only a decision
		return 0
	case "config":
		err = probeConfig(args[1:])
	case "setup-project":
		err = probeSetupProject(args[1:])
	case "summary":
		err = probeSummary(args[1:])
	case "anonymize":
		err = probeAnonymize(args[1:])
	case "help", "-h", "--help":
		fmt.Print(probeUsage)
		return 0
	default:
		err = fmt.Errorf("unknown hook-probe command %q", args[0])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "agentctl hook-probe:", err)
		return 1
	}
	return 0
}

type probeFlags struct {
	fs         *flag.FlagSet
	addr, dir  string
	permission string
	hold       time.Duration
}

func newProbeFlags(name string) *probeFlags {
	p := &probeFlags{fs: flag.NewFlagSet("hook-probe "+name, flag.ContinueOnError)}
	p.fs.StringVar(&p.addr, "addr", "127.0.0.1:7359", "listen address (loopback only)")
	p.fs.StringVar(&p.dir, "dir", defaultProbeDir(), "folder for the records")
	p.fs.StringVar(&p.permission, "permission", "empty", "answer to PermissionRequest: empty, allow or deny")
	p.fs.DurationVar(&p.hold, "hold", 0, "how long to hold a PermissionRequest before answering")
	return p
}

func (p *probeFlags) policy() (probe.Policy, error) { return probe.ParsePolicy(p.permission, p.hold) }

func probeServe(args []string) error {
	p := newProbeFlags("serve")
	if err := p.fs.Parse(args); err != nil {
		return err
	}
	pol, err := p.policy()
	if err != nil {
		return err
	}
	host, _, err := net.SplitHostPort(p.addr)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return errors.New("--addr must be a loopback address (127.0.0.1:PORT)")
	}
	dir, err := filepath.Abs(p.dir)
	if err != nil {
		return err
	}
	rec := &probe.Recorder{Dir: dir}
	logger := log.New(os.Stdout, "", 0)
	mux := http.NewServeMux()
	mux.Handle("/", probe.Handler(rec, pol, runtime.GOOS, logger.Printf))
	srv := &http.Server{Addr: p.addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	fmt.Printf("hook probe on %s, records in %s\nPermissionRequest: hold %s, then %s. Ctrl+C to stop.\n",
		probe.ProbeURL(p.addr), rec.File(time.Now()), pol.Hold, p.permission)
	return srv.ListenAndServe()
}

// probeCodex is the Codex command hook. Whatever happens it prints nothing
// but a decision, and exits 0, so it never gets in the agent's way.
func probeCodex(args []string) {
	p := newProbeFlags("codex")
	p.fs.SetOutput(new(bytes.Buffer))
	if p.fs.Parse(args) != nil {
		return
	}
	body, err := probe.ReadPayload(os.Stdin)
	if err != nil {
		return
	}
	start := time.Now()
	rec := probe.NewRecord("codex-command", runtime.GOOS, body, start)
	rec.Env = probe.EnvOf(os.Environ())
	var answer []byte
	if rec.Event == "PermissionRequest" {
		if pol, err := p.policy(); err == nil {
			time.Sleep(pol.Hold)
			answer = pol.Answer()
			rec.Response = p.permission
			rec.HeldMs = time.Since(start).Milliseconds()
		}
	}
	if err := (&probe.Recorder{Dir: p.dir}).Write(rec); err != nil {
		fmt.Fprintln(os.Stderr, "hook-probe:", err)
	}
	if len(answer) > 0 {
		os.Stdout.Write(answer)
	}
}

func probeConfig(args []string) error {
	if len(args) == 0 {
		return errors.New("config claude or config codex")
	}
	p := newProbeFlags("config")
	if err := p.fs.Parse(args[1:]); err != nil {
		return err
	}
	if _, err := p.policy(); err != nil {
		return err
	}
	var out []byte
	var err error
	switch args[0] {
	case "claude":
		out, err = probe.ClaudeSettings(probe.ProbeURL(p.addr), p.hold)
	case "codex":
		self, e := os.Executable()
		if e != nil {
			return e
		}
		dir, e := filepath.Abs(p.dir)
		if e != nil {
			return e
		}
		hookArgs := []string{"--dir", dir, "--permission", p.permission, "--hold", p.hold.String()}
		out, err = probe.CodexHooks(self, hookArgs, runtime.GOOS, p.hold)
	default:
		return fmt.Errorf("unknown tool %q: claude or codex", args[0])
	}
	if err != nil {
		return err
	}
	fmt.Println(string(out))
	return nil
}

// probeSetupProject makes a new test folder for phase 0. Only that folder
// is written; it must not exist yet (or be empty).
func probeSetupProject(args []string) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return errors.New("setup-project NEWDIR [flags]")
	}
	target, err := filepath.Abs(args[0])
	if err != nil {
		return err
	}
	p := newProbeFlags("setup-project")
	if err := p.fs.Parse(args[1:]); err != nil {
		return err
	}
	if _, err := p.policy(); err != nil {
		return err
	}
	if ents, err := os.ReadDir(target); err == nil && len(ents) > 0 {
		return fmt.Errorf("%s exists and is not empty: pick a new folder", target)
	}
	dir, err := filepath.Abs(p.dir)
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	claude, err := probe.ClaudeSettings(probe.ProbeURL(p.addr), p.hold)
	if err != nil {
		return err
	}
	codex, err := probe.CodexHooks(self, []string{"--dir", dir, "--permission", p.permission, "--hold", p.hold.String()}, runtime.GOOS, p.hold)
	if err != nil {
		return err
	}
	files := map[string][]byte{
		filepath.Join(".claude", "settings.local.json"): append(claude, '\n'),
		filepath.Join(".codex", "hooks.json"):           append(codex, '\n'),
	}
	for name, body := range probe.ProjectFiles() {
		files[name] = body
	}
	for name, body := range files {
		path := filepath.Join(target, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(path, body, 0o600); err != nil {
			return err
		}
	}
	fmt.Printf("test project ready in %s\n"+
		"  1. start the probe:   %s hook-probe serve --dir %q --permission %s --hold %s\n"+
		"  2. open the folder in Claude (CLI or desktop app) and in Codex, trust it, and follow PROBE.md\n"+
		"  3. records go to %s\n", target, self, dir, p.permission, p.hold, dir)
	return nil
}

func probeSummary(args []string) error {
	p := newProbeFlags("summary")
	if err := p.fs.Parse(args); err != nil {
		return err
	}
	s, err := probe.Summarize(p.dir)
	if err != nil {
		return err
	}
	if len(s.Rows) == 0 {
		fmt.Println("no records in", p.dir)
		return nil
	}
	fmt.Print(s.Text())
	return nil
}

type replaceFlags map[string]string

func (r replaceFlags) String() string { return "" }
func (r replaceFlags) Set(v string) error {
	from, to, ok := strings.Cut(v, "=")
	if !ok || from == "" {
		return errors.New("--replace wants from=to")
	}
	r[from] = to
	return nil
}

func probeAnonymize(args []string) error {
	fs := flag.NewFlagSet("hook-probe anonymize", flag.ContinueOnError)
	home, _ := os.UserHomeDir()
	host, _ := os.Hostname()
	user := os.Getenv("USER")
	if user == "" {
		user = os.Getenv("USERNAME")
	}
	in := fs.String("in", "", "probe log to read")
	out := fs.String("out", "", "anonymized copy to write")
	a := probe.Anonymizer{Extra: replaceFlags{}}
	fs.StringVar(&a.Home, "home", home, "home folder to hide")
	fs.StringVar(&a.User, "user", user, "user name to hide")
	fs.StringVar(&a.Host, "host", host, "computer name to hide")
	fs.Var(replaceFlags(a.Extra), "replace", "extra from=to replacement (repeatable)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *in == "" || *out == "" {
		return errors.New("--in and --out are required")
	}
	n, err := a.AnonymizeFile(*in, *out)
	if err != nil {
		return err
	}
	fmt.Printf("%d records written to %s: read it through before committing\n", n, *out)
	return nil
}
