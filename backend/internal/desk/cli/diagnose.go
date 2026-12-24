package cli

// agentctl desk-diagnose: one file that says how Nidō reads the sessions of
// this computer (docs/windows-prove.md, prova 18). Read-only: it writes no
// settings, installs no hook, sends nothing to a session, opens no port.
// It keeps no prompt, answer, transcript, session title, token or
// environment variable; paths lose the home folder and the user name.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/iamstedes/nido/backend/internal/desk/home"
	"github.com/iamstedes/nido/backend/internal/desk/lang"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk"
	"github.com/iamstedes/nido/backend/internal/desk/agentpath"
	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/procs"
	"github.com/iamstedes/nido/backend/internal/desk/secrets"
)

const diagHeaderIT = "Diagnosi di Nidō. Contiene: sistema, percorso e versione di Claude Code, stato degli hook, " +
	"sessioni viste dal daemon (senza titoli), catene di processi (solo nomi e PID), tipi degli ultimi eventi. " +
	"Tolti: testo di prompt e risposte, transcript, titoli delle sessioni (al posto c'è un hash breve), token, " +
	"variabili d'ambiente; nei percorsi la cartella utente è ~ e il nome utente è <utente>."

const diagHeaderEN = "Nidō diagnosis. It contains: system, path and version of Claude Code, state of the hooks, " +
	"the sessions the daemon sees (without titles), process chains (names and PIDs only), kinds of the latest events. " +
	"Left out: text of prompts and answers, transcripts, session titles (a short hash takes their place), tokens, " +
	"environment variables; in paths the user's folder is ~ and the user name is <utente>."

// ---- the report ------------------------------------------------------------

type diagReport struct {
	Note      string        `json:"note"`
	Generated time.Time     `json:"generated"`
	System    diagSystem    `json:"system"`
	Claude    diagClaude    `json:"claude"`
	Hooks     diagHooks     `json:"hooks"`
	Daemon    diagDaemon    `json:"daemon"`
	Processes diagProcesses `json:"processes"`
	History   diagHistory   `json:"history"`
}

type diagSystem struct {
	GOOS     string `json:"goos"`
	GOARCH   string `json:"goarch"`
	OS       string `json:"os,omitempty"`
	Agentctl string `json:"agentctl"`
	NA       string `json:"unavailable,omitempty"`
}

type diagClaude struct {
	Path    string `json:"path,omitempty"`
	Version string `json:"version,omitempty"`
	NA      string `json:"unavailable,omitempty"`
}

type diagHookFile struct {
	Scope   string   `json:"scope"` // global | project
	Tool    string   `json:"tool"`
	File    string   `json:"file"`
	State   string   `json:"state"` // installed | partial | missing | no-file | invalid
	Found   []string `json:"found,omitempty"`
	Missing []string `json:"missing,omitempty"`
}

type diagHooks struct {
	Files []diagHookFile `json:"files"`
	NA    string         `json:"unavailable,omitempty"`
}

type diagFocus struct {
	Kind  string   `json:"kind"`
	PID   int      `json:"pid,omitempty"`
	Chain []string `json:"chain,omitempty"` // "name(pid)"
}

type diagSession struct {
	Key       string           `json:"key"`
	Harness   string           `json:"harness"`
	Surface   string           `json:"surface"`
	Tracking  string           `json:"tracking"`
	State     string           `json:"state"`
	Title     string           `json:"title"` // a short hash
	Cwd       string           `json:"cwd"`
	PID       int              `json:"pid,omitempty"`
	Caps      api.Capabilities `json:"capabilities"`
	Focus     *diagFocus       `json:"focusTarget,omitempty"`
	FocusNote string           `json:"focusTargetUnavailable,omitempty"`
	cwdRaw    string           // the folder as read: only for finding project settings, never printed
}

type diagDaemon struct {
	Socket      string        `json:"socket"`
	APIVersion  string        `json:"apiVersion,omitempty"`
	Version     string        `json:"version,omitempty"`
	HooksClaude string        `json:"hooksClaude,omitempty"`
	HooksCodex  string        `json:"hooksCodex,omitempty"`
	Agents      []string      `json:"agents,omitempty"`
	Sessions    []diagSession `json:"sessions,omitempty"`
	NA          string        `json:"unavailable,omitempty"`
}

type diagProc struct {
	Chain []string `json:"chain"` // "name(pid)", the claude process first
	Owner string   `json:"windowOwner,omitempty"`
	Under string   `json:"under,omitempty"` // the VS Code program above it, if any
}

type diagProcesses struct {
	Claude []diagProc `json:"claude"`
	NA     string     `json:"unavailable,omitempty"`
}

type diagEvent struct {
	Seq     int64     `json:"seq"`
	At      time.Time `json:"at"`
	Kind    string    `json:"kind"`
	Session string    `json:"session"`
	Harness string    `json:"harness"`
}

type diagHistory struct {
	Total  int         `json:"total"`
	Events []diagEvent `json:"events,omitempty"`
	NA     string      `json:"unavailable,omitempty"`
}

// ---- scrubbing ---------------------------------------------------------------

type scrubber struct {
	home, user, goos string
}

func newScrubber() scrubber {
	s := scrubber{goos: runtime.GOOS}
	s.home, _ = os.UserHomeDir()
	if u, err := user.Current(); err == nil {
		s.user = u.Username
	}
	if s.user == "" {
		s.user = os.Getenv("USER")
	}
	if s.user == "" {
		s.user = os.Getenv("USERNAME")
	}
	if i := strings.LastIndexAny(s.user, `\/`); i >= 0 {
		s.user = s.user[i+1:] // DOMAIN\name
	}
	return s
}

// path hides the home folder and the user name in a path or a line of text.
func (s scrubber) path(p string) string {
	if p == "" {
		return p
	}
	mark := "~"
	if s.goos == "windows" {
		mark = "%USERPROFILE%"
	}
	if s.home != "" {
		for _, h := range []string{s.home, filepath.ToSlash(s.home), strings.ReplaceAll(s.home, `\`, `\\`)} {
			p = replaceFold(p, h, mark, s.goos == "windows")
		}
	}
	if len(s.user) >= 3 {
		p = replaceFold(p, s.user, "<utente>", s.goos == "windows")
	}
	return p
}

// text is for free text that may carry a secret or a path (a command's output).
func (s scrubber) text(t string) string { return s.path(secrets.String(t)) }

func replaceFold(s, old, new string, fold bool) string {
	if old == "" {
		return s
	}
	if !fold {
		return strings.ReplaceAll(s, old, new)
	}
	lo, lold := strings.ToLower(s), strings.ToLower(old)
	var b strings.Builder
	for {
		i := strings.Index(lo, lold)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:i])
		b.WriteString(new)
		s, lo = s[i+len(old):], lo[i+len(old):]
	}
}

func shortHash(s string) string {
	if s == "" {
		return "(vuoto)"
	}
	sum := sha256.Sum256([]byte(s))
	return "titolo#" + hex.EncodeToString(sum[:3])
}

// ---- collecting ----------------------------------------------------------------

type diagOpts struct {
	socket  string
	history int
	cwds    []string // folders whose project settings are read, besides the current one
}

func deskDiagnose(args []string) int {
	fs := flag.NewFlagSet("desk-diagnose", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	out := fs.String("out", "", "write the report to FILE (default: print it)")
	asJSON := fs.Bool("json", false, "structured JSON instead of text")
	n := fs.Int("history", 50, "how many of the latest history events to list")
	checks := fs.Bool("checks", false, "only the checks the app shows, as JSON, without asking the daemon (GET /desk/v1/diagnosis)")
	sock := fs.String("socket", "", "the daemon's unix socket (default: the one `agentctl desk-socket` prints)")
	fs.Usage = func() {}
	if err := fs.Parse(args); err != nil {
		fmt.Fprintln(os.Stderr, "agentctl desk-diagnose [--out FILE] [--json] [--history N] [--socket PATH] [--checks]\n"+
			"  read-only: how Nidō sees the sessions on this computer; no prompt, answer, title or token is kept")
		return 2
	}
	if *checks { // for the app, when no service answers it
		self, err := os.Executable()
		if err != nil {
			fmt.Fprintln(os.Stderr, "agentctl desk-diagnose:", err)
			return 1
		}
		self, _ = filepath.EvalSymlinks(self)
		_ = json.NewEncoder(os.Stdout).Encode(Hooks(self).Diagnose())
		return 0
	}
	if *sock == "" {
		*sock = Socket()
	}
	rep := collectDiagnosis(diagOpts{socket: *sock, history: *n}, newScrubber())
	var body []byte
	if *asJSON {
		body, _ = json.MarshalIndent(rep, "", "  ")
		body = append(body, '\n')
	} else {
		body = []byte(rep.text())
	}
	if *out == "" {
		os.Stdout.Write(body)
		return 0
	}
	if err := os.WriteFile(*out, body, 0o600); err != nil {
		fmt.Fprintln(os.Stderr, "agentctl desk-diagnose:", err)
		return 1
	}
	fmt.Println("Diagnosi scritta in", *out)
	return 0
}

func collectDiagnosis(o diagOpts, sc scrubber) diagReport {
	rep := diagReport{Note: lang.Pick(diagHeaderIT, diagHeaderEN), Generated: time.Now().UTC().Truncate(time.Second)}
	rep.System = diagSystemInfo()
	rep.Claude = diagClaudeInfo(sc)
	rep.Daemon = diagDaemonInfo(o, sc)
	for _, s := range rep.Daemon.Sessions {
		if s.Cwd != "" {
			o.cwds = append(o.cwds, s.rawCwd())
		}
	}
	rep.Hooks = diagHooksInfo(o, sc)
	rep.Processes = diagProcessInfo()
	rep.History = diagHistoryInfo(o, sc)
	return rep
}

// rawCwd is the folder as the daemon gave it (the scrubbed one cannot be opened).
func (s diagSession) rawCwd() string { return s.cwdRaw }

func diagSystemInfo() diagSystem {
	s := diagSystem{GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, Agentctl: Version}
	switch runtime.GOOS {
	case "windows":
		if out, err := runShort("cmd", "/c", "ver"); err == nil {
			s.OS = strings.TrimSpace(out)
		}
	case "darwin":
		if out, err := runShort("sw_vers", "-productVersion"); err == nil {
			s.OS = "macOS " + strings.TrimSpace(out)
		}
	default:
		if b, err := os.ReadFile("/etc/os-release"); err == nil {
			for _, l := range strings.Split(string(b), "\n") {
				if v, ok := strings.CutPrefix(l, "PRETTY_NAME="); ok {
					s.OS = strings.Trim(v, `"`)
				}
			}
		}
	}
	if s.OS == "" {
		s.NA = lang.Pick("versione del sistema non ottenibile", "system version not available")
	}
	return s
}

// runShort runs a program with a short timeout and returns its output.
func runShort(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	procs.Quiet(cmd)
	b, err := cmd.CombinedOutput()
	return string(b), err
}

func diagClaudeInfo(sc scrubber) diagClaude {
	p, ok := agentpath.Find("claude")
	if !ok {
		return diagClaude{NA: lang.Pick("claude non trovato (né nel PATH né nelle cartelle usuali)", "claude not found (neither in PATH nor in the usual folders)")}
	}
	c := diagClaude{Path: sc.path(p)}
	out, err := runShort(p, "--version")
	if err != nil {
		c.NA = lang.Pick("claude --version non è riuscito: ", "claude --version failed: ") + sc.text(firstLine(err.Error()))
		return c
	}
	c.Version = sc.text(firstLine(strings.TrimSpace(out)))
	return c
}

func firstLine(s string) string {
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

func diagHooksInfo(o diagOpts, sc scrubber) diagHooks {
	var h diagHooks
	inst := &desk.Hooks{}
	add := func(scope, tool, file string) {
		f := desk.HooksInFile(file, tool)
		e := diagHookFile{Scope: scope, Tool: tool, File: sc.path(file), Found: f.Found, Missing: f.Missing}
		switch {
		case !f.Exists:
			e.State = "no-file"
		case f.Invalid:
			e.State = "invalid"
		case len(f.Found) == 0:
			e.State = "missing"
		case len(f.Missing) > 0:
			e.State = "partial"
		default:
			e.State = "installed"
		}
		if e.State == "installed" {
			e.Missing = nil
		}
		h.Files = append(h.Files, e)
	}
	add("global", api.HarnessClaude, inst.ClaudeFile())
	add("global", api.HarnessCodex, inst.CodexFile())
	seen := map[string]bool{}
	dirs := o.cwds
	if wd, err := os.Getwd(); err == nil {
		dirs = append([]string{wd}, dirs...)
	}
	for _, d := range dirs {
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		for _, name := range []string{"settings.json", "settings.local.json"} {
			f := filepath.Join(d, ".claude", name)
			if _, err := os.Stat(f); err == nil { // only project files that exist
				add("project", api.HarnessClaude, f)
			}
		}
	}
	return h
}

func diagClient(sock string) *http.Client {
	return &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return home.Dial(ctx, sock, 2*time.Second)
		},
	}}
}

func diagDo(c *http.Client, method, path string, out any) error {
	req, _ := http.NewRequest(method, "http://nido"+path, nil)
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return json.Unmarshal(b, out)
}

func chainNames(ps []api.Process) []string {
	out := make([]string, 0, len(ps))
	for _, p := range ps {
		out = append(out, fmt.Sprintf("%s(%d)", p.Name, p.PID))
	}
	return out
}

func diagDaemonInfo(o diagOpts, sc scrubber) diagDaemon {
	d := diagDaemon{Socket: sc.path(o.socket)}
	c := diagClient(o.socket)
	var tree api.Tree
	if err := diagDo(c, "GET", "/desk/v1/tree", &tree); err != nil {
		d.NA = lang.Pick("il daemon non risponde sul socket: ", "the daemon does not answer on the socket: ") + sc.text(firstLine(err.Error()))
		return d
	}
	d.APIVersion, d.Version = tree.Server.APIVersion, tree.Server.Version
	d.HooksClaude, d.HooksCodex = tree.Server.HooksClaude, tree.Server.HooksCodex
	for _, a := range tree.Server.Agents {
		d.Agents = append(d.Agents, fmt.Sprintf("%s found=%v", a.Harness, a.Found))
	}
	for _, st := range tree.Sessions {
		s := diagSession{Key: st.Key, Harness: st.Harness, Surface: st.Surface, Tracking: st.Tracking,
			Title: shortHash(st.Title), Cwd: sc.path(st.Cwd), cwdRaw: st.Cwd, PID: st.PID, Caps: st.Capabilities}
		for _, n := range st.Nodes {
			if n.ParentID == "" {
				s.State = string(n.State)
				break
			}
		}
		// The daemon's focus-target also marks the node as seen, which turns a completed
		// session idle: a read-only report must not clear "finished, not looked at yet".
		if s.State == string(api.Completed) {
			s.FocusNote = lang.Pick("non chiesto: la sessione ha finito un turno non ancora visto, e chiederlo lo segnerebbe come visto", "not asked: the session finished a turn nobody has looked at, and asking would mark it as seen")
			d.Sessions = append(d.Sessions, s)
			continue
		}
		var ft api.FocusTarget
		if err := diagDo(c, "POST", "/desk/v1/nodes/"+(&url.URL{Path: st.Key}).EscapedPath()+"/focus-target", &ft); err != nil {
			s.FocusNote = lang.Pick("non disponibile: ", "not available: ") + sc.text(firstLine(err.Error()))
		} else {
			s.Focus = &diagFocus{Kind: ft.Kind, PID: ft.PID, Chain: chainNames(ft.ProcessChain)}
		}
		d.Sessions = append(d.Sessions, s)
	}
	return d
}

func diagProcessInfo() diagProcesses {
	groups, err := desk.ProcessChains("claude")
	if err != nil {
		return diagProcesses{NA: lang.Pick("tabella dei processi non leggibile: ", "process table not readable: ") + firstLine(err.Error())}
	}
	var out diagProcesses
	for _, g := range groups {
		p := diagProc{Chain: chainNames(g.Chain)}
		for _, x := range g.Chain[min(1, len(g.Chain)):] {
			if o := desk.WindowOwner(x.Name); o != "" && p.Owner == "" {
				p.Owner = o
			}
			if n := strings.ToLower(strings.TrimSuffix(x.Name, ".exe")); n == "code" || n == "code - insiders" || n == "cursor" || n == "windsurf" {
				p.Under = x.Name
				break
			}
		}
		out.Claude = append(out.Claude, p)
	}
	return out
}

func diagHistoryInfo(o diagOpts, sc scrubber) diagHistory {
	var h diagHistory
	var hist api.History
	limit := o.history
	if limit < 1 {
		limit = 50
	}
	if err := diagDo(diagClient(o.socket), "GET", fmt.Sprintf("/desk/v1/history?limit=%d", limit), &hist); err != nil {
		h.NA = lang.Pick("non disponibile: ", "not available: ") + sc.text(firstLine(err.Error()))
		return h
	}
	h.Total = hist.Total
	for _, e := range hist.Events { // kind, session, time and harness only: no title, folder or detail
		h.Events = append(h.Events, diagEvent{Seq: e.Seq, At: e.At.UTC(), Kind: e.Kind, Session: e.SessionKey, Harness: e.Harness})
	}
	return h
}

// ---- text ---------------------------------------------------------------------------

func na(b *strings.Builder, reason string) {
	fmt.Fprintf(b, lang.Pick("  non disponibile: %s\n", "  not available: %s\n"), reason)
}

func (r diagReport) text() string {
	var b strings.Builder
	b.WriteString(r.Note + "\n")
	fmt.Fprintf(&b, lang.Pick("Generata: %s\n", "Generated: %s\n"), r.Generated.Format(time.RFC3339))

	b.WriteString(lang.Pick("\n== Sistema ==\n", "\n== System ==\n"))
	fmt.Fprintf(&b, "  %s/%s\n  agentctl: %s\n", r.System.GOOS, r.System.GOARCH, r.System.Agentctl)
	if r.System.OS != "" {
		fmt.Fprintf(&b, lang.Pick("  sistema: %s\n", "  system: %s\n"), r.System.OS)
	}
	if r.System.NA != "" {
		na(&b, r.System.NA)
	}

	b.WriteString("\n== Claude Code ==\n")
	if r.Claude.Path != "" {
		fmt.Fprintf(&b, lang.Pick("  percorso: %s\n", "  path: %s\n"), r.Claude.Path)
	}
	if r.Claude.Version != "" {
		fmt.Fprintf(&b, lang.Pick("  versione: %s\n", "  version: %s\n"), r.Claude.Version)
	}
	if r.Claude.NA != "" {
		na(&b, r.Claude.NA)
	}

	b.WriteString("\n== Hook ==\n")
	for _, f := range r.Hooks.Files {
		fmt.Fprintf(&b, "  %s %s: %s  (%s)\n", f.Scope, f.Tool, f.State, f.File)
		if len(f.Missing) > 0 && f.State != "no-file" {
			fmt.Fprintf(&b, lang.Pick("    eventi mancanti: %s\n", "    missing events: %s\n"), strings.Join(f.Missing, ", "))
		}
	}
	if r.Hooks.NA != "" {
		na(&b, r.Hooks.NA)
	}

	b.WriteString("\n== Daemon ==\n")
	fmt.Fprintf(&b, "  socket: %s\n", r.Daemon.Socket)
	if r.Daemon.NA != "" {
		na(&b, r.Daemon.NA)
	} else {
		fmt.Fprintf(&b, lang.Pick("  contratto: %s  agentctl del daemon: %s\n  hook secondo il daemon: claude=%s codex=%s\n", "  contract: %s  daemon's agentctl: %s\n  hooks according to the daemon: claude=%s codex=%s\n"),
			r.Daemon.APIVersion, r.Daemon.Version, r.Daemon.HooksClaude, r.Daemon.HooksCodex)
		if len(r.Daemon.Agents) > 0 {
			fmt.Fprintf(&b, lang.Pick("  agenti: %s\n", "  agents: %s\n"), strings.Join(r.Daemon.Agents, ", "))
		}
		fmt.Fprintf(&b, lang.Pick("  sessioni: %d\n", "  sessions: %d\n"), len(r.Daemon.Sessions))
		for _, s := range r.Daemon.Sessions {
			fmt.Fprintf(&b, lang.Pick("  - %s  harness=%s surface=%s tracking=%s stato=%s pid=%d\n", "  - %s  harness=%s surface=%s tracking=%s state=%s pid=%d\n"), s.Key, s.Harness, s.Surface, s.Tracking, s.State, s.PID)
			fmt.Fprintf(&b, "    %s  cwd=%s\n", s.Title, s.Cwd)
			c := s.Caps
			fmt.Fprintf(&b, "    capabilities: status=%v answer=%v focus=%v copy=%v send=%v choose=%v chooseText=%v\n",
				c.Status, c.Answer, c.Focus, c.Copy, c.Send, c.Choose, c.ChooseText)
			fmt.Fprintf(&b, "    sendVia=%q sendBlock=%q\n", c.SendVia, c.SendBlock)
			if s.Focus != nil {
				fmt.Fprintf(&b, lang.Pick("    focus-target: kind=%s pid=%d catena=%s\n", "    focus-target: kind=%s pid=%d chain=%s\n"), s.Focus.Kind, s.Focus.PID, strings.Join(s.Focus.Chain, " < "))
			} else if s.FocusNote != "" {
				fmt.Fprintf(&b, "    focus-target: %s\n", s.FocusNote)
			}
		}
	}

	b.WriteString(lang.Pick("\n== Processi claude ==\n", "\n== claude processes ==\n"))
	if r.Processes.NA != "" {
		na(&b, r.Processes.NA)
	} else if len(r.Processes.Claude) == 0 {
		b.WriteString(lang.Pick("  nessun processo claude in esecuzione\n", "  no claude process running\n"))
	}
	for _, p := range r.Processes.Claude {
		fmt.Fprintf(&b, "  %s\n", strings.Join(p.Chain, " < "))
		if p.Under != "" {
			fmt.Fprintf(&b, lang.Pick("    sotto l'editor: %s\n", "    under the editor: %s\n"), p.Under)
		} else if p.Owner != "" {
			fmt.Fprintf(&b, lang.Pick("    proprietario della finestra: %s\n", "    window owner: %s\n"), p.Owner)
		}
	}

	fmt.Fprint(&b, lang.Pick("\n== Cronologia (ultimi eventi, solo tipo, sessione, ora, harness) ==\n", "\n== History (latest events: kind, session, time and harness only) ==\n"))
	if r.History.NA != "" {
		na(&b, r.History.NA)
	} else {
		fmt.Fprintf(&b, lang.Pick("  eventi in memoria: %d, elencati: %d\n", "  events in memory: %d, listed: %d\n"), r.History.Total, len(r.History.Events))
		evs := append([]diagEvent(nil), r.History.Events...)
		sort.SliceStable(evs, func(i, j int) bool { return evs[i].Seq < evs[j].Seq })
		for _, e := range evs {
			fmt.Fprintf(&b, "  #%d %s %s %s %s\n", e.Seq, e.At.Format("15:04:05"), e.Kind, e.Session, e.Harness)
		}
	}
	return b.String()
}
