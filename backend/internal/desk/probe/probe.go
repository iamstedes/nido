// Package probe records raw hook payloads from Claude Code (HTTP hooks) and
// Codex (command hooks) for phase 0 of Nidō: what each tool
// really sends, from which surface (desktop app, CLI), on which OS. It is a
// diagnostic tool: nothing here feeds the deck's state.
//
// Records are JSON lines (one per hook call) in a folder of the user's
// choosing. They hold prompts, commands and paths as the tools sent them, so
// they stay on the computer; Anonymize makes fixtures out of them.
package probe

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Record is one hook call as received.
type Record struct {
	At       time.Time         `json:"at"`
	Source   string            `json:"source"` // claude-http | codex-command
	Event    string            `json:"event"`  // hook_event_name, "" if missing
	Session  string            `json:"session,omitempty"`
	AgentID  string            `json:"agentId,omitempty"`
	Path     string            `json:"path,omitempty"`    // HTTP: the request path
	Headers  map[string]string `json:"headers,omitempty"` // HTTP: request headers (values of secret-looking ones hidden)
	Env      map[string]string `json:"env,omitempty"`     // command: CODEX_* / CLAUDE_* variables seen
	OS       string            `json:"os"`
	Body     json.RawMessage   `json:"body"`               // the payload, verbatim (or as a JSON string when it isn't JSON)
	Response string            `json:"response,omitempty"` // what the probe answered (permission requests)
	HeldMs   int64             `json:"heldMs,omitempty"`   // how long the answer was held back
}

// Policy is how the probe answers a PermissionRequest: wait Hold, then give
// Decision ("" or "empty": no decision, the tool's own dialog should take
// over; "allow"; "deny").
type Policy struct {
	Decision string
	Hold     time.Duration
	Message  string // deny message
}

// ParsePolicy checks a decision name.
func ParsePolicy(decision string, hold time.Duration) (Policy, error) {
	switch decision {
	case "", "empty", "allow", "deny":
	default:
		return Policy{}, fmt.Errorf("permission must be empty, allow or deny, not %q", decision)
	}
	if hold < 0 || hold > 10*time.Minute {
		return Policy{}, errors.New("hold must be between 0 and 10m")
	}
	return Policy{Decision: decision, Hold: hold, Message: "Denied by the Nidō hook probe"}, nil
}

// Answer is the hook output for a PermissionRequest under p: the same shape
// for Claude Code and Codex. Empty for no decision.
func (p Policy) Answer() []byte {
	switch p.Decision {
	case "allow":
		return []byte(`{"hookSpecificOutput":{"hookEventName":"PermissionRequest","decision":{"behavior":"allow"}}}`)
	case "deny":
		b, _ := json.Marshal(map[string]any{"hookSpecificOutput": map[string]any{
			"hookEventName": "PermissionRequest",
			"decision":      map[string]any{"behavior": "deny", "message": p.Message},
		}})
		return b
	}
	return nil
}

// head is the part of a payload the probe reads itself.
type head struct {
	Event   string `json:"hook_event_name"`
	Session string `json:"session_id"`
	AgentID string `json:"agent_id"`
}

// NewRecord fills the fields every source shares from the raw payload.
func NewRecord(source, goos string, body []byte, now time.Time) Record {
	r := Record{At: now.UTC(), Source: source, OS: goos}
	var h head
	if json.Valid(body) {
		r.Body = append(json.RawMessage(nil), body...)
		_ = json.Unmarshal(body, &h)
	} else {
		r.Body, _ = json.Marshal(string(body))
	}
	r.Event, r.Session, r.AgentID = h.Event, h.Session, h.AgentID
	return r
}

// Recorder appends records to <dir>/hooks-YYYYMMDD.jsonl, one Write per
// record, so concurrent hook processes don't interleave lines.
type Recorder struct {
	Dir string
	mu  sync.Mutex
}

// File is the log for the day of t.
func (r *Recorder) File(t time.Time) string {
	return filepath.Join(r.Dir, "hooks-"+t.Local().Format("20060102")+".jsonl")
}

// Write appends one record.
func (r *Recorder) Write(rec Record) error {
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := os.MkdirAll(r.Dir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(r.File(rec.At), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(b)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	return werr
}

// secretHeader reports whether a header's value should not be written down.
func secretHeader(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "auth") || strings.Contains(n, "token") || strings.Contains(n, "key") ||
		strings.Contains(n, "cookie") || strings.Contains(n, "secret")
}

// Handler is the HTTP endpoint Claude Code's http hooks post to. Every POST
// is recorded; a PermissionRequest is answered by policy, anything else
// with 200 and an empty body (success, no output). logf gets one line per
// call (nil: silent).
func Handler(rec *Recorder, policy Policy, goos string, logf func(string, ...any)) http.Handler {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		body, err := readLimited(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
			return
		}
		start := time.Now()
		x := NewRecord("claude-http", goos, body, start)
		x.Path = r.URL.Path
		x.Headers = map[string]string{}
		for k, v := range r.Header {
			val := strings.Join(v, ", ")
			if secretHeader(k) {
				val = fmt.Sprintf("[hidden, %d bytes]", len(val))
			}
			x.Headers[k] = val
		}
		var answer []byte
		if x.Event == "PermissionRequest" {
			logf("%s PermissionRequest session=%s agent=%s: holding %s, then %s",
				start.Format("15:04:05"), short(x.Session), x.AgentID, policy.Hold, decisionName(policy))
			select {
			case <-time.After(policy.Hold):
			case <-r.Context().Done():
				x.Response = "client gave up (" + r.Context().Err().Error() + ")"
			}
			answer = policy.Answer()
			x.HeldMs = time.Since(start).Milliseconds()
			if x.Response == "" {
				x.Response = decisionName(policy)
			}
		} else {
			logf("%s %s session=%s agent=%s", start.Format("15:04:05"), orDash(x.Event), short(x.Session), x.AgentID)
		}
		if err := rec.Write(x); err != nil {
			logf("write: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(answer)
	})
}

// MaxBody is the largest payload recorded (a long prompt or a big tool input).
const MaxBody = 4 << 20

func readLimited(r *http.Request) ([]byte, error) {
	b, err := readAllLimit(r.Body, MaxBody)
	if err != nil {
		return nil, err
	}
	return b, nil
}

func decisionName(p Policy) string {
	if p.Decision == "" {
		return "empty"
	}
	return p.Decision
}

func short(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return orDash(s)
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// EnvOf keeps the environment variables that say which tool and surface ran
// a command hook (CODEX_*, CLAUDE_*), never ones that look secret.
func EnvOf(environ []string) map[string]string {
	out := map[string]string{}
	for _, kv := range environ {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		u := strings.ToUpper(k)
		if !strings.HasPrefix(u, "CODEX_") && !strings.HasPrefix(u, "CLAUDE_") {
			continue
		}
		if secretHeader(u) {
			v = "[hidden]"
		}
		out[k] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// Summary is what a set of records shows: per source and event, how many
// calls, and every top-level payload field seen with how often.
type Summary struct {
	Rows []SummaryRow `json:"rows"`
}

type SummaryRow struct {
	Source string         `json:"source"`
	OS     string         `json:"os"`
	Event  string         `json:"event"`
	Count  int            `json:"count"`
	Sub    int            `json:"fromSubagent"` // calls with an agent_id
	Fields map[string]int `json:"fields"`
}

// Summarize reads every hooks-*.jsonl in dir.
func Summarize(dir string) (Summary, error) {
	files, err := filepath.Glob(filepath.Join(dir, "hooks-*.jsonl"))
	if err != nil {
		return Summary{}, err
	}
	rows := map[string]*SummaryRow{}
	for _, f := range files {
		if err := eachRecord(f, func(r Record) {
			k := r.Source + "\x00" + r.OS + "\x00" + r.Event
			row := rows[k]
			if row == nil {
				row = &SummaryRow{Source: r.Source, OS: r.OS, Event: r.Event, Fields: map[string]int{}}
				rows[k] = row
			}
			row.Count++
			if r.AgentID != "" {
				row.Sub++
			}
			var m map[string]json.RawMessage
			if json.Unmarshal(r.Body, &m) == nil {
				for name := range m {
					row.Fields[name]++
				}
			}
		}); err != nil {
			return Summary{}, err
		}
	}
	var s Summary
	for _, r := range rows {
		s.Rows = append(s.Rows, *r)
	}
	sort.Slice(s.Rows, func(i, j int) bool {
		a, b := s.Rows[i], s.Rows[j]
		if a.Source != b.Source {
			return a.Source < b.Source
		}
		if a.OS != b.OS {
			return a.OS < b.OS
		}
		return a.Event < b.Event
	})
	return s, nil
}

// Text renders a summary as a plain table.
func (s Summary) Text() string {
	var b strings.Builder
	for _, r := range s.Rows {
		fmt.Fprintf(&b, "%-14s %-8s %-20s %5d calls (%d from subagents)\n", r.Source, r.OS, orDash(r.Event), r.Count, r.Sub)
		names := make([]string, 0, len(r.Fields))
		for n := range r.Fields {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			fmt.Fprintf(&b, "    %-28s %d/%d\n", n, r.Fields[n], r.Count)
		}
	}
	return b.String()
}
