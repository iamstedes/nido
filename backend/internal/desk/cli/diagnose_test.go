package cli

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk"
	"github.com/iamstedes/nido/backend/internal/desk/api"
)

const (
	diagTitle = "Sistema la fattura di Marta Rossi"
	diagToken = "adk_SYNTHETICtoken0123456789abcdef"
)

// diagFixture is a fake daemon on a unix socket, a project with hooks that
// hold a token, and a scrubber for a synthetic home.
func diagFixture(t *testing.T) (diagOpts, scrubber, string) {
	t.Helper()
	home := t.TempDir()
	proj := filepath.Join(home, "lavoro", "alfa")
	if err := os.MkdirAll(filepath.Join(proj, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	hooks := `{"hooks":{"Stop":[{"hooks":[{"type":"http","url":"http://127.0.0.1:1` + "/desk/v1/hooks/claude" +
		`","headers":{"X-Desk-Token":"` + diagToken + `"}}]}]}}`
	if err := os.WriteFile(filepath.Join(proj, ".claude", "settings.json"), []byte(hooks), 0o600); err != nil {
		t.Fatal(err)
	}
	sess := api.SessionTree{
		Session: api.Session{Key: "claude:s1", Harness: "claude", Surface: "unknown", Cwd: proj, Title: diagTitle,
			PID: 4321, Tracking: api.TrackingHooks, Capabilities: api.Capabilities{Status: true, Focus: true, SendBlock: api.BlockNotRun}},
		Nodes: []api.Node{{ID: "claude:s1", State: api.Working, Title: "prompt riservato", LastMessage: "risposta riservata"}},
	}
	// A session that finished a turn nobody has looked at: asking its focus target would
	// mark it seen in the real daemon, so diagnose must not.
	done := api.SessionTree{
		Session: api.Session{Key: "claude:s2", Harness: "claude", Surface: "cli", Cwd: proj, Title: diagTitle,
			Tracking: api.TrackingHooks},
		Nodes: []api.Node{{ID: "claude:s2", State: api.Completed}},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /desk/v1/tree", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(api.Tree{Server: api.Server{Version: "test", APIVersion: "1.10", HooksClaude: "installed"},
			Sessions: []api.SessionTree{sess, done}})
	})
	mux.HandleFunc("POST /desk/v1/nodes/{id...}", func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "claude:s2") {
			t.Errorf("focus-target asked for a completed session: %s", r.URL.Path)
		}
		if !strings.HasSuffix(r.URL.Path, "/focus-target") {
			http.Error(w, "no", http.StatusNotFound) // diagnose must call nothing else
			return
		}
		json.NewEncoder(w).Encode(api.FocusTarget{Kind: "terminal", PID: 4321, Cwd: proj,
			ProcessChain: []api.Process{{PID: 4321, Name: "claude.exe"}, {PID: 900, Name: "Code.exe"}}})
	})
	mux.HandleFunc("GET /desk/v1/history", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(api.History{Total: 1, Events: []api.JournalEvent{{Seq: 7, At: time.Unix(1700000000, 0),
			Kind: api.JournalNeedsYou, SessionKey: "claude:s1", Harness: "claude", Folder: "alfa", Title: diagTitle,
			Detail: "rm -rf ~/segreto", Reason: "permission"}}})
	})
	sock := filepath.Join(t.TempDir(), "d.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Skip("no unix sockets here:", err)
	}
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return diagOpts{socket: sock, history: 10}, scrubber{home: home, user: "marta", goos: "linux"}, proj
}

func TestDiagnoseReport(t *testing.T) {
	o, sc, proj := diagFixture(t)
	t.Chdir(proj)
	rep := collectDiagnosis(o, sc)
	for _, as := range []string{rep.text(), mustJSON(t, rep)} {
		for _, want := range []string{"== Sistema ==", "== Claude Code ==", "== Hook ==", "== Daemon ==", "claude:s1",
			"sendBlock", "not_run", "Code.exe", "needs_you", "~/lavoro/alfa"} {
			if as == rep.text() && !strings.Contains(as, want) {
				t.Errorf("text report lacks %q:\n%s", want, as)
			}
		}
		for _, bad := range []string{diagTitle, diagToken, "prompt riservato", "risposta riservata", "segreto", sc.home, "marta", "Rossi"} {
			if strings.Contains(as, bad) {
				t.Errorf("report leaks %q:\n%s", bad, as)
			}
		}
	}
	if !strings.Contains(rep.text(), "titolo#") {
		t.Error("the title should show as a short hash")
	}
	var proj1 *diagHookFile
	for i, f := range rep.Hooks.Files {
		if f.Scope == "project" {
			proj1 = &rep.Hooks.Files[i]
		}
	}
	if proj1 == nil || proj1.State != "partial" || len(proj1.Found) != 1 || proj1.Found[0] != "Stop" {
		t.Errorf("project hooks: %+v", proj1)
	}
}

func mustJSON(t *testing.T, r diagReport) string {
	t.Helper()
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestDiagnoseWithoutDaemon(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "d.txt")
	if code := deskDiagnose([]string{"--socket", filepath.Join(dir, "none.sock"), "--out", out}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "non disponibile: il daemon non risponde") || !strings.Contains(string(b), "== Cronologia") {
		t.Errorf("report without daemon:\n%s", b)
	}
	if code := deskDiagnose([]string{"--socket", filepath.Join(dir, "none.sock"), "--json", "--out", out}); code != 0 {
		t.Fatalf("json exit %d", code)
	}
	b, _ = os.ReadFile(out)
	var back diagReport
	if err := json.Unmarshal(b, &back); err != nil || back.Daemon.NA == "" {
		t.Errorf("json without daemon: %v %s", err, b)
	}
}

func TestScrubberPaths(t *testing.T) {
	sc := scrubber{home: `C:\Users\Marta`, user: "Marta", goos: "windows"}
	if got := sc.path(`c:\users\marta\Code\x and C:/Users/Marta/y`); strings.Contains(strings.ToLower(got), "marta") || !strings.Contains(got, `%USERPROFILE%`) {
		t.Errorf("windows path: %q", got)
	}
	u := scrubber{home: "/home/marta", user: "marta", goos: "linux"}
	if got := u.path("/home/marta/dev/app"); got != "~/dev/app" {
		t.Errorf("unix path: %q", got)
	}
	if got := u.text("token=SYNTHETICvalue123456 in /home/marta/x"); strings.Contains(got, "SYNTHETIC") || strings.Contains(got, "marta") {
		t.Errorf("text: %q", got)
	}
}

func TestHooksInFileReadOnly(t *testing.T) {
	f := filepath.Join(t.TempDir(), "settings.json")
	if h := desk.HooksInFile(f, "claude"); h.Exists || len(h.Missing) == 0 {
		t.Errorf("missing file: %+v", h)
	}
	if _, err := os.Stat(f); err == nil {
		t.Error("HooksInFile created the file")
	}
	os.WriteFile(f, []byte("{nope"), 0o600)
	if h := desk.HooksInFile(f, "claude"); !h.Invalid {
		t.Errorf("invalid json: %+v", h)
	}
}
