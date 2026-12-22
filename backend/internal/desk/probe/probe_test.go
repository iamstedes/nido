package probe

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func post(t *testing.T, h http.Handler, body string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/hook/claude", strings.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func records(t *testing.T, rec *Recorder) []Record {
	t.Helper()
	var out []Record
	files, _ := filepath.Glob(filepath.Join(rec.Dir, "hooks-*.jsonl"))
	for _, f := range files {
		if err := eachRecord(f, func(r Record) { out = append(out, r) }); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func TestHandlerRecordsAndAnswersEmpty(t *testing.T) {
	rec := &Recorder{Dir: t.TempDir()}
	h := Handler(rec, Policy{}, "windows", nil)
	w := post(t, h, `{"hook_event_name":"SubagentStart","session_id":"s1","agent_id":"agent-1","agent_type":"Explore"}`,
		map[string]string{"X-Desk-Token": "abc123", "Content-Type": "application/json"})
	if w.Code != 200 || w.Body.Len() != 0 {
		t.Fatalf("got %d %q, want 200 and an empty body", w.Code, w.Body.String())
	}
	rs := records(t, rec)
	if len(rs) != 1 {
		t.Fatalf("got %d records", len(rs))
	}
	r := rs[0]
	if r.Event != "SubagentStart" || r.Session != "s1" || r.AgentID != "agent-1" || r.OS != "windows" || r.Source != "claude-http" {
		t.Fatalf("record %+v", r)
	}
	if strings.Contains(r.Headers["X-Desk-Token"], "abc123") {
		t.Fatal("a token header was written down")
	}
	if r.Headers["Content-Type"] != "application/json" {
		t.Fatalf("headers %v", r.Headers)
	}
}

func TestHandlerPermissionPolicies(t *testing.T) {
	for _, tc := range []struct {
		decision, want string
	}{
		{"empty", ""},
		{"allow", `"behavior":"allow"`},
		{"deny", `"behavior":"deny"`},
	} {
		pol, err := ParsePolicy(tc.decision, 20*time.Millisecond)
		if err != nil {
			t.Fatal(err)
		}
		rec := &Recorder{Dir: t.TempDir()}
		w := post(t, Handler(rec, pol, "darwin", nil), `{"hook_event_name":"PermissionRequest","session_id":"s","tool_name":"Bash"}`, nil)
		if tc.want == "" && w.Body.Len() != 0 || !strings.Contains(w.Body.String(), tc.want) {
			t.Fatalf("%s: body %q", tc.decision, w.Body.String())
		}
		if w.Body.Len() > 0 {
			var out struct {
				H struct {
					Event    string `json:"hookEventName"`
					Decision struct {
						Behavior string `json:"behavior"`
					} `json:"decision"`
				} `json:"hookSpecificOutput"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || out.H.Event != "PermissionRequest" || out.H.Decision.Behavior != tc.decision {
				t.Fatalf("%s: %q (%v)", tc.decision, w.Body.String(), err)
			}
		}
		r := records(t, rec)[0]
		if r.HeldMs < 20 || r.Response != tc.decision {
			t.Fatalf("%s: held %d ms, response %q", tc.decision, r.HeldMs, r.Response)
		}
	}
}

func TestParsePolicyRejects(t *testing.T) {
	if _, err := ParsePolicy("maybe", 0); err == nil {
		t.Fatal("accepted an unknown decision")
	}
	if _, err := ParsePolicy("allow", time.Hour); err == nil {
		t.Fatal("accepted an hour-long hold")
	}
}

func TestNonJSONBodyIsKept(t *testing.T) {
	r := NewRecord("codex-command", "linux", []byte("not json"), time.Now())
	var s string
	if json.Unmarshal(r.Body, &s) != nil || s != "not json" || r.Event != "" {
		t.Fatalf("record %+v", r)
	}
}

func TestSummarize(t *testing.T) {
	rec := &Recorder{Dir: t.TempDir()}
	now := time.Now()
	for _, b := range []string{
		`{"hook_event_name":"Stop","session_id":"a"}`,
		`{"hook_event_name":"Stop","session_id":"b","last_assistant_message":"done"}`,
		`{"hook_event_name":"SubagentStop","session_id":"a","agent_id":"x"}`,
	} {
		if err := rec.Write(NewRecord("codex-command", "windows", []byte(b), now)); err != nil {
			t.Fatal(err)
		}
	}
	s, err := Summarize(rec.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Rows) != 2 {
		t.Fatalf("rows %+v", s.Rows)
	}
	stop := s.Rows[0]
	if stop.Event != "Stop" || stop.Count != 2 || stop.Fields["last_assistant_message"] != 1 || stop.Fields["session_id"] != 2 {
		t.Fatalf("stop row %+v", stop)
	}
	if s.Rows[1].Sub != 1 {
		t.Fatalf("subagent row %+v", s.Rows[1])
	}
	if !strings.Contains(s.Text(), "SubagentStop") {
		t.Fatal(s.Text())
	}
}

func TestClaudeSettingsShape(t *testing.T) {
	b, err := ClaudeSettings(ProbeURL("127.0.0.1:7359"), 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Hooks map[string][]struct {
			Matcher string
			Hooks   []struct {
				Type, URL string
				Timeout   int
			}
		}
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Hooks) != len(ClaudeEvents) {
		t.Fatalf("%d events", len(doc.Hooks))
	}
	pr := doc.Hooks["PermissionRequest"][0]
	if pr.Matcher != "*" || pr.Hooks[0].Type != "http" || pr.Hooks[0].Timeout != 90 || pr.Hooks[0].URL != "http://127.0.0.1:7359/hook/claude" {
		t.Fatalf("PermissionRequest %+v", pr)
	}
	if doc.Hooks["SessionStart"][0].Matcher != "" {
		t.Fatal("SessionStart got a tool matcher")
	}
}

func TestCodexHooksQuoting(t *testing.T) {
	b, err := CodexHooks(`C:\Program Files\nido\agentctl.exe`, []string{"--dir", `C:\Users\user\probe dir`}, "windows", 0)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Hooks map[string][]struct {
			Hooks []struct{ Type, Command string } `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	got := doc.Hooks["Stop"][0].Hooks[0]
	want := `"C:\Program Files\nido\agentctl.exe" hook-probe codex --dir "C:\Users\user\probe dir"`
	if got.Type != "command" || got.Command != want {
		t.Fatalf("got %q", got.Command)
	}
	if len(doc.Hooks) != len(CodexEvents) {
		t.Fatalf("%d events", len(doc.Hooks))
	}
	if q := quote("/Users/user/it's here", "darwin"); q != `'/Users/user/it'\''s here'` {
		t.Fatalf("posix quote %s", q)
	}
}

func TestAnonymizer(t *testing.T) {
	a := Anonymizer{Home: `C:\Users\sam`, User: "sam", Host: "SAM-PC", Extra: map[string]string{"acme": "example"}}
	r := NewRecord("claude-http", "windows", []byte(`{"cwd":"C:\\Users\\sam\\dev\\acme-api","transcript_path":"C:/Users/sam/.claude/x.jsonl","prompt":"ciao sam su SAM-PC"}`), time.Now())
	out := a.Record(r)
	s := string(out.Body)
	for _, bad := range []string{"sam", "SAM-PC", "acme"} {
		if strings.Contains(strings.ToLower(s), strings.ToLower(bad)) {
			t.Fatalf("%q left in %s", bad, s)
		}
	}
	for _, good := range []string{`C:\\Users\\user\\dev\\example-api`, `C:/Users/user/.claude`, "workstation"} {
		if !strings.Contains(s, good) {
			t.Fatalf("%q missing in %s", good, s)
		}
	}
	in := filepath.Join(t.TempDir(), "in.jsonl")
	rec := &Recorder{Dir: filepath.Dir(in)}
	_ = rec.Write(r)
	files, _ := filepath.Glob(filepath.Join(rec.Dir, "hooks-*.jsonl"))
	outPath := filepath.Join(t.TempDir(), "fixture.jsonl")
	n, err := a.AnonymizeFile(files[0], outPath)
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	b, _ := os.ReadFile(outPath)
	if strings.Contains(string(b), `Users\\sam`) {
		t.Fatal(string(b))
	}
}

func TestAnonymizerLongestReplacementWins(t *testing.T) {
	for range 20 { // map order is random: try it many times
		a := Anonymizer{Extra: map[string]string{"/tmp/x/": "/tmp/", "/tmp/x/proj": "/home/user/dev/proj"}}
		if got := a.String("cd /tmp/x/proj/src"); got != "cd /home/user/dev/proj/src" {
			t.Fatalf("got %q", got)
		}
	}
}
