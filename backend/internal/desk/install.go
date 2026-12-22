package desk

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/jsondoc"
	"github.com/iamstedes/nido/backend/internal/desk/lang"
)

// The deck's global hooks. install-hooks adds the deck's own entries to
// Claude Code's settings.json and Codex's hooks.json, uninstall-hooks takes
// them out again; nothing else in either file changes. Every write is
// atomic, after a timestamped backup, and only when asked (the CLI asks or
// takes --yes; the app asks before it calls /hooks/v1/install).

// ClaudeEvents are the Claude Code events the deck listens to (docs/PLAN.md
// §3.1). SessionStart reaches command hooks only (F2).
var ClaudeEvents = []string{
	"SessionStart", "UserPromptSubmit", "PreToolUse", "PermissionRequest", "PermissionDenied",
	"PostToolUse", "PostToolUseFailure", "Notification", "SubagentStart", "SubagentStop",
	"Stop", "StopFailure", "PreCompact", "PostCompact", "SessionEnd",
}

// claudeToolEvents take a tool matcher ("*": every tool).
var claudeToolEvents = map[string]bool{
	"PreToolUse": true, "PermissionRequest": true, "PermissionDenied": true,
	"PostToolUse": true, "PostToolUseFailure": true,
}

// CodexEvents are the Codex events the deck listens to (F14, minus the
// model-request ones, which fire on every model call).
var CodexEvents = []string{
	"SessionStart", "UserPromptSubmit", "PreToolUse", "PermissionRequest", "PostToolUse",
	"PreCompact", "PostCompact", "SubagentStart", "SubagentStop", "Stop", "Interrupt", "SessionEnd",
}

// hookPath is the path the deck's http hooks post to. The deck installed
// those for Claude until December 2026; now it runs agentctl for every event,
// because Claude shows an error at each one when nobody answers an http hook,
// and has no way to turn that off. The path still marks the old entries.
const hookPath = "/desk/v1/hooks/claude"

// Hook timeouts in seconds: a permission request waits up to the deck's
// wait (45 s) and must not be cut short by the tool; the rest answer at once.
const (
	permissionTimeout = 90
	eventTimeout      = 10
)

// hookArgsSince is the first Claude Code whose command hooks take args.
var hookArgsSince = semver{2, 1, 139}

// Hooks installs the deck's hooks for this computer.
type Hooks struct {
	Agentctl  string // absolute path of agentctl: every hook runs it
	Socket    string // the service's socket, for a test deck ("" for the default)
	ClaudeDir string // "": $CLAUDE_CONFIG_DIR, else ~/.claude
	CodexDir  string // "": $CODEX_HOME, else ~/.codex
	GOOS      string // "": this computer's (quoting of commands)
	Now       func() time.Time
	// ClaudeVersion is Claude Code's version ("" when unknown); nil: not asked.
	ClaudeVersion func() string

	mu       sync.Mutex
	cachedAt time.Time
	cached   [2]string
}

func (h *Hooks) goos() string {
	if h.GOOS != "" {
		return h.GOOS
	}
	return runtime.GOOS
}

func (h *Hooks) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

// ClaudeFile is the settings.json the Claude hooks go in.
func (h *Hooks) ClaudeFile() string {
	dir := h.ClaudeDir
	if dir == "" {
		dir = os.Getenv("CLAUDE_CONFIG_DIR")
	}
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".claude")
	}
	return filepath.Join(dir, "settings.json")
}

func (h *Hooks) codexDir() string {
	dir := h.CodexDir
	if dir == "" {
		dir = os.Getenv("CODEX_HOME")
	}
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".codex")
	}
	return dir
}

// CodexFile is the hooks.json the Codex hooks go in.
func (h *Hooks) CodexFile() string { return filepath.Join(h.codexDir(), "hooks.json") }

// command is `"<agentctl>" hook <tool>`, quoted for the shell the tool runs
// it with (sh -lc, cmd.exe /C on Windows: F15).
func (h *Hooks) command(tool string) string {
	c := quoteArg(h.Agentctl, h.goos()) + " hook " + tool
	if h.Socket != "" {
		c += " --socket " + quoteArg(h.Socket, h.goos())
	}
	return c
}

// quoteArg quotes one argument. On Windows always in double quotes: the
// same command must survive cmd.exe /C (Codex, F15) and Git Bash (where a
// bare backslash is an escape); a Windows path holds no double quote.
func quoteArg(s, goos string) string {
	if goos == "windows" {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	if s != "" && !strings.ContainsAny(s, " \t\n'\"\\$`&|;<>()*?[]{}~#!") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// ---- the deck's entries ----------------------------------------------------

// claudeGroup is the deck's group for one Claude event.
func (h *Hooks) claudeGroup(ev string) json.RawMessage {
	timeout := eventTimeout
	if ev == "PermissionRequest" {
		timeout = permissionTimeout
	}
	// Always a command: agentctl answers nothing when the service is down,
	// while an http hook that cannot connect shows an error at every event
	// and makes a session served to claude.ai (Remote Control, a cloud
	// session using this computer) refuse every tool call ("gave no
	// verdict", seen on macOS on 20 December 2026).
	// With args Claude starts agentctl itself, without a shell: nothing to
	// quote, no Git Bash or PowerShell to start on Windows, and a hook it
	// cancels is really gone. The socket's permissions are the trust: no token.
	args := []string{"hook", "claude"}
	if h.Socket != "" {
		args = append(args, "--socket", h.Socket)
	}
	hook := orderedHook{{"type", "command"}, {"command", h.Agentctl}, {"args", args}, {"timeout", timeout}}
	g := orderedHook{}
	if claudeToolEvents[ev] {
		g = append(g, kv{"matcher", "*"})
	}
	g = append(g, kv{"hooks", []any{hook}})
	b, _ := json.Marshal(g)
	return b
}

// codexGroup is the deck's group for one Codex event (F13): async for the
// events that ask nothing back.
func (h *Hooks) codexGroup(ev string) json.RawMessage {
	hook := orderedHook{{"type", "command"}, {"command", h.command("codex")}}
	if ev == "PermissionRequest" {
		hook = append(hook, kv{"timeout", permissionTimeout})
	} else {
		hook = append(hook, kv{"timeout", eventTimeout}, kv{"async", true})
	}
	b, _ := json.Marshal(orderedHook{{"hooks", []any{hook}}})
	return b
}

// kv and orderedHook marshal an object with its keys in order.
type kv struct {
	k string
	v any
}
type orderedHook []kv

func (o orderedHook) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, p := range o {
		if i > 0 {
			buf.WriteByte(',')
		}
		k, _ := json.Marshal(p.k)
		v, err := json.Marshal(p.v)
		if err != nil {
			return nil, err
		}
		buf.Write(k)
		buf.WriteByte(':')
		buf.Write(v)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// isDeckGroup: a hooks group that holds one of the deck's hooks (any
// version of it: http, a shell command, another path of agentctl).
func isDeckGroup(raw json.RawMessage, tool string) bool {
	for _, x := range groupHooks(raw) {
		if isDeckHook(x, tool) {
			return true
		}
	}
	return false
}

// groupHooks is a group's hooks as they are written (nil: not a group).
func groupHooks(raw json.RawMessage) []json.RawMessage {
	var g struct {
		Hooks []json.RawMessage `json:"hooks"`
	}
	if json.Unmarshal(raw, &g) != nil {
		return nil
	}
	return g.Hooks
}

// hookEntry is what tells one of the deck's hooks from the others.
type hookEntry struct {
	URL     string   `json:"url"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

func isDeckHook(raw json.RawMessage, tool string) bool {
	var x hookEntry
	if json.Unmarshal(raw, &x) != nil {
		return false
	}
	if tool == api.HarnessClaude && strings.HasSuffix(x.URL, hookPath) {
		return true
	}
	if !strings.Contains(x.Command, "agentctl") {
		return false
	}
	return len(x.Args) >= 2 && x.Args[0] == "hook" && x.Args[1] == tool || strings.Contains(x.Command, " hook "+tool)
}

// withoutDeck is a group without the deck's hooks: nil when nothing else was
// in it. A hook the person put in the same group stays, as it was written.
func withoutDeck(raw json.RawMessage, tool string) (json.RawMessage, error) {
	var kept []json.RawMessage
	for _, x := range groupHooks(raw) {
		if !isDeckHook(x, tool) {
			kept = append(kept, x)
		}
	}
	if len(kept) == 0 {
		return nil, nil
	}
	g, err := jsondoc.Parse(raw, "hooks")
	if err != nil {
		return nil, err
	}
	g.Set("hooks", rawList(kept))
	return g.Bytes()
}

// rawList is a JSON list of values as they are written (json.Marshal would
// escape the & and > of someone else's command).
func rawList(items []json.RawMessage) json.RawMessage {
	out := json.RawMessage{'['}
	for i, x := range items {
		if i > 0 {
			out = append(out, ',')
		}
		out = append(out, x...)
	}
	return append(out, ']')
}

// ---- editing a file ------------------------------------------------------

// edit is the new content of a hooks file: the deck's groups taken out of
// every event, then (install) one put back at the end of each of its
// events. Everything else keeps its place.
func edit(old []byte, name, tool string, events []string, group func(string) json.RawMessage, install bool) ([]byte, error) {
	doc, err := jsondoc.Parse(old, name)
	if err != nil {
		return nil, err
	}
	hraw, had := doc.Get("hooks")
	hooks, err := jsondoc.Parse(hraw, name+": hooks")
	if !had {
		hooks, err = jsondoc.Parse(nil, name)
	}
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, ev := range events {
		want[ev] = install
	}
	names := hooks.Keys()
	for _, ev := range events {
		if _, ok := hooks.Get(ev); !ok && install {
			names = append(names, ev)
		}
	}
	for _, ev := range names {
		raw, _ := hooks.Get(ev)
		var groups []json.RawMessage
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &groups); err != nil {
				return nil, fmt.Errorf("%s: hooks.%s is not a list; left alone", name, ev)
			}
		}
		kept, ours := groups[:0:0], false
		for _, g := range groups {
			if isDeckGroup(g, tool) {
				ours = true
				if g, err = withoutDeck(g, tool); err != nil {
					return nil, err
				}
			}
			if g != nil {
				kept = append(kept, g)
			}
		}
		if want[ev] {
			kept = append(kept, group(ev))
		}
		switch {
		case !ours && !want[ev]:
			continue // nothing of ours: leave the bytes as they are
		case len(kept) == 0:
			hooks.Delete(ev)
		default:
			hooks.Set(ev, rawList(kept))
		}
	}
	if hooks.Len() == 0 {
		doc.Delete("hooks")
	} else {
		b, err := hooks.Bytes()
		if err != nil {
			return nil, err
		}
		doc.Set("hooks", b)
	}
	return doc.Bytes()
}

// same reports whether two JSON documents hold the same values in the
// same key order (formatting aside).
func same(a, b []byte) bool {
	var x, y bytes.Buffer
	if json.Compact(&x, a) != nil || json.Compact(&y, b) != nil {
		return bytes.Equal(a, b)
	}
	return bytes.Equal(x.Bytes(), y.Bytes())
}

// Run installs (or uninstalls) one tool's hooks. dryRun only says what
// would change.
func (h *Hooks) Run(tool string, install, dryRun bool) (Change, error) {
	var file string
	var events []string
	var group func(string) json.RawMessage
	switch tool {
	case api.HarnessClaude:
		file, events, group = h.ClaudeFile(), ClaudeEvents, h.claudeGroup
		if install && h.ClaudeVersion != nil {
			// An older Claude ignores args and would run agentctl alone,
			// whose exit code 2 blocks the tool.
			if v, ok := parseVersion(h.ClaudeVersion()); ok && v.cmp(hookArgsSince) < 0 {
				return Change{}, fmt.Errorf(lang.Pick("Claude Code %d.%d.%d è troppo vecchio per gli hook di Nidō: aggiornalo alla %d.%d.%d o successiva",
					"Claude Code %d.%d.%d is too old for Nidō's hooks: update it to %d.%d.%d or later"),
					v[0], v[1], v[2], hookArgsSince[0], hookArgsSince[1], hookArgsSince[2])
			}
		}
	case api.HarnessCodex:
		file, events, group = h.CodexFile(), CodexEvents, h.codexGroup
	default:
		return Change{}, fmt.Errorf("unknown tool %q", tool)
	}
	if install && h.Agentctl == "" {
		return Change{}, errors.New("agentctl's path is unknown")
	}
	ch := Change{Tool: tool, File: file}
	old, err := os.ReadFile(file)
	exists := err == nil
	if err != nil && !os.IsNotExist(err) {
		return ch, err
	}
	if !exists && !install {
		return ch, nil
	}
	if !exists && install && tool == api.HarnessClaude {
		if fi, err := os.Stat(filepath.Dir(file)); err != nil || !fi.IsDir() {
			return ch, fmt.Errorf(lang.Pick("la cartella %s non c'è: Claude Code è installato? Avvialo una volta, poi riprova",
				"%s doesn't exist: is Claude Code installed? Start it once, then try again"), filepath.Dir(file))
		}
	}
	next, err := edit(stripBOM(old), file, tool, events, group, install)
	if err != nil {
		return ch, err
	}
	if exists && same(old, next) || !exists && !install {
		return ch, nil
	}
	ch.Changed = true
	ch.Diff = hideTokens(lineDiff(string(old), string(next)))
	if tool == api.HarnessCodex && install {
		ch.Note = "Codex runs hooks only once you trust them: open Codex and approve the deck's hooks " +
			"(agentctl hooks status says when it has)."
	}
	if dryRun {
		return ch, nil
	}
	mode := os.FileMode(0o600)
	if exists {
		if fi, err := os.Stat(file); err == nil {
			mode = fi.Mode().Perm()
		}
		ch.Backup = backupName(file, h.now())
		if err := jsondoc.WriteFile(ch.Backup, old, mode); err != nil {
			return ch, err
		}
	}
	if err := jsondoc.WriteFile(file, next, mode); err != nil {
		return ch, err
	}
	ch.Written = true
	h.mu.Lock()
	h.cachedAt = time.Time{}
	h.mu.Unlock()
	return ch, nil
}

// stripBOM drops a UTF-8 byte order mark (an older Windows Notepad saves
// one). The file is written back without it; the backup keeps the original.
func stripBOM(b []byte) []byte { return bytes.TrimPrefix(b, []byte("\uFEFF")) }

// backupName is a backup file name not taken yet:
// <file>.desk-YYYYMMDD-HHMMSS.bak, with -2, -3… for more in the same second.
func backupName(file string, at time.Time) string {
	base := fmt.Sprintf("%s.desk-%s", file, at.Format("20060102-150405"))
	name := base + ".bak"
	for i := 2; ; i++ {
		if _, err := os.Lstat(name); os.IsNotExist(err) {
			return name
		}
		name = fmt.Sprintf("%s-%d.bak", base, i)
	}
}

// ---- status ---------------------------------------------------------------

// Status says whether each tool's global settings file (ClaudeFile,
// CodexFile) has the deck's hooks. Hooks in a project's own settings
// (.claude/settings.local.json, .codex/hooks.json) are not looked at: a
// project-only setup reads as "missing" or "partial". "installed",
// "missing", "partial" (some events only) or "outdated" (the http hooks of
// an older Nidō, or another agentctl path: run install-hooks again); for
// Codex also "untrusted" (installed, not approved in Codex yet).
func (h *Hooks) Status() (claudeStatus, codexStatus string) {
	return h.status(api.HarnessClaude), h.status(api.HarnessCodex)
}

// CachedStatus is Status, read again at most every 30 seconds (for the tree).
func (h *Hooks) CachedStatus() (string, string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if time.Since(h.cachedAt) > 30*time.Second {
		h.cached[0], h.cached[1] = h.Status()
		h.cachedAt = time.Now()
	}
	return h.cached[0], h.cached[1]
}

func (h *Hooks) status(tool string) string {
	file, events, group := h.ClaudeFile(), ClaudeEvents, h.claudeGroup
	if tool == api.HarnessCodex {
		file, events, group = h.CodexFile(), CodexEvents, h.codexGroup
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return "missing"
	}
	b = stripBOM(b)
	var doc struct {
		Hooks map[string][]json.RawMessage `json:"hooks"`
	}
	if json.Unmarshal(b, &doc) != nil {
		return "missing"
	}
	current, ours, stale := 0, 0, 0
	where := map[string][2]int{} // event -> group, handler index of the deck's hook
	for _, ev := range events {
		for gi, g := range doc.Hooks[ev] {
			if !isDeckGroup(g, tool) {
				continue
			}
			ours++
			if same(g, group(ev)) {
				current++
				where[ev] = [2]int{gi, 0}
			} else {
				stale++ // the deck's, of another kind or for another binary
			}
			break
		}
	}
	switch {
	case ours == 0:
		return "missing"
	case stale > 0:
		return "outdated"
	case current < len(events):
		return "partial"
	case tool == api.HarnessCodex && !h.codexTrusts(where):
		return "untrusted"
	}
	return "installed"
}

// codexTrusts reports whether Codex approved every one of the deck's hooks:
// config.toml keeps one [hooks.state."<key>"] table per trusted hook, its
// key ending in "hooks.json:<event>:<group>:<handler>" (F17), with a
// trusted_hash. (Whether the hash still matches the command is Codex's to
// tell: a changed command needs approving again.)
func (h *Hooks) codexTrusts(where map[string][2]int) bool {
	states := codexHookStates(filepath.Join(h.codexDir(), "config.toml"))
	norm := func(s string) string { return strings.ReplaceAll(strings.ToLower(s), "_", "") }
	for ev, at := range where {
		suffix := norm(fmt.Sprintf("hooks.json:%s:%d:%d", ev, at[0], at[1]))
		ok := false
		for key, st := range states {
			if strings.HasSuffix(norm(key), suffix) && st.trusted && st.enabled {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return len(where) > 0
}

type hookState struct{ trusted, enabled bool }

// codexHookStates reads the [hooks.state."<key>"] tables of a config.toml:
// just enough TOML for them (a missing file has none).
func codexHookStates(file string) map[string]hookState {
	out := map[string]hookState{}
	f, err := os.Open(file)
	if err != nil {
		return out
	}
	defer f.Close()
	cur := ""
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			cur = ""
			const pre = `[hooks.state.`
			if strings.HasPrefix(line, pre) && strings.HasSuffix(line, "]") {
				key := strings.TrimSuffix(strings.TrimPrefix(line, pre), "]")
				if k, err := strconv.Unquote(key); err == nil {
					key = k
				} else if strings.HasPrefix(key, "'") && strings.HasSuffix(key, "'") && len(key) >= 2 {
					key = key[1 : len(key)-1]
				}
				cur = key
				out[cur] = hookState{enabled: true}
			}
			continue
		}
		if cur == "" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		st := out[cur]
		switch k {
		case "trusted_hash":
			st.trusted = strings.Trim(v, `"'`) != ""
		case "enabled":
			st.enabled = v != "false"
		}
		out[cur] = st
	}
	return out
}

// ---- diff -------------------------------------------------------------------

// tokenValue matches the value of the hooks' token header, whichever it is (an
// older install may have left another one).
var tokenValue = regexp.MustCompile(`("` + TokenHeader + `"\s*:\s*")[^"]*(")`)

// hideTokens: a preview is read on screen and pasted into reports.
func hideTokens(diff string) string { return tokenValue.ReplaceAllString(diff, "${1}…${2}") }

// lineDiff shows the lines that change from a to b ("- " gone, "+ " new),
// with two lines of context around each change.
func lineDiff(a, b string) string {
	x, y := splitLines(a), splitLines(b)
	if len(x)*len(y) > 4_000_000 {
		return "(the file is too long to show the change)\n"
	}
	// Longest common subsequence, then a walk that emits the edits.
	lcs := make([][]int, len(x)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(y)+1)
	}
	for i := len(x) - 1; i >= 0; i-- {
		for j := len(y) - 1; j >= 0; j-- {
			if x[i] == y[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	type op struct {
		kind byte
		text string
	}
	var ops []op
	i, j := 0, 0
	for i < len(x) || j < len(y) {
		switch {
		case i < len(x) && j < len(y) && x[i] == y[j]:
			ops = append(ops, op{' ', x[i]})
			i, j = i+1, j+1
		case i < len(x) && (j == len(y) || lcs[i+1][j] >= lcs[i][j+1]):
			ops = append(ops, op{'-', x[i]})
			i++
		default:
			ops = append(ops, op{'+', y[j]})
			j++
		}
	}
	const ctx = 2
	show := make([]bool, len(ops))
	for k, o := range ops {
		if o.kind != ' ' {
			for m := max(0, k-ctx); m <= min(len(ops)-1, k+ctx); m++ {
				show[m] = true
			}
		}
	}
	var out strings.Builder
	gap := false
	for k, o := range ops {
		if !show[k] {
			gap = true
			continue
		}
		if gap && out.Len() > 0 {
			out.WriteString("  …\n")
		}
		gap = false
		out.WriteByte(o.kind)
		out.WriteByte(' ')
		out.WriteString(o.text)
		out.WriteByte('\n')
	}
	return out.String()
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}
