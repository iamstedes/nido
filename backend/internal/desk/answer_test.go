package desk

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

func get(t *testing.T, url string) (int, []byte) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

// TestAnswerWholeAndCapabilities: the Stop hook's last message is served
// whole by GET …/answer (LastMessage stays a 1000-char preview), and the
// session says what the deck can do with it.
func TestAnswerWholeAndCapabilities(t *testing.T) {
	d, unix, hook := startDesk(t, Config{})
	send := func(b []byte) {
		if resp, _ := post(t, hook.URL+"/desk/v1/hooks/claude", string(b), TokenHeader, "tok-123"); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("hook: %d", resp.StatusCode)
		}
	}
	long := "## Fatto\n\n" + strings.Repeat("Il controllo del token ora avviene dopo il login. ", 60)
	send(hookJSON(t, "s1", "UserPromptSubmit", "prompt", "correggi la race"))
	send(hookJSON(t, "s1", "Stop", "last_assistant_message", long))
	waitFor(t, func() bool {
		tr := d.Tree()
		return len(tr.Sessions) == 1 && tr.Sessions[0].Nodes[0].LastMessage != ""
	})

	tr := d.Tree()
	s := tr.Sessions[0]
	if s.Tracking != api.TrackingHooks {
		t.Errorf("tracking %q", s.Tracking)
	}
	want := api.Capabilities{Status: true, Answer: true, Copy: true, SendBlock: api.BlockNotRun}
	if s.Capabilities != want {
		t.Errorf("capabilities %+v, want %+v", s.Capabilities, want)
	}
	if n := len(s.Nodes[0].LastMessage); n > 1000+3 {
		t.Errorf("preview is %d bytes", n)
	}

	code, b := get(t, unix.URL+"/desk/v1/nodes/claude:s1/answer")
	var a api.Answer
	if code != http.StatusOK || json.Unmarshal(b, &a) != nil {
		t.Fatalf("answer: %d %s", code, b)
	}
	if a.Source != api.AnswerHook || !a.Complete || a.Text != strings.TrimSpace(long) || a.At == nil {
		t.Errorf("answer: source %q complete %v at %v, %d bytes", a.Source, a.Complete, a.At, len(a.Text))
	}
	if strings.Contains(a.Plain, "##") || !strings.HasPrefix(a.Plain, "Fatto") {
		t.Errorf("plain: %.40q", a.Plain)
	}
	if code, _ := get(t, unix.URL+"/desk/v1/nodes/claude:nope/answer"); code != http.StatusNotFound {
		t.Errorf("unknown node: %d", code)
	}
	if code, _ := get(t, unix.URL+"/desk/v1/nodes/claude:s1/other"); code != http.StatusNotFound {
		t.Errorf("unknown action: %d", code)
	}
}

// TestAnswerCut: an answer over MaxAnswer is cut on a rune boundary and
// says so.
func TestAnswerCut(t *testing.T) {
	n := &node{}
	keepAnswer(n, strings.Repeat("è", api.MaxAnswer), time.Now())
	if !n.answerCut || len(n.answer) > api.MaxAnswer || !strings.HasSuffix(n.answer, "è") {
		t.Errorf("cut %v, %d bytes", n.answerCut, len(n.answer))
	}
}

// TestJournalToolAndCostExact: needs_you for a permission names the tool;
// subagent_done and task_done say whether their cost is exact.
func TestJournalToolAndCostExact(t *testing.T) {
	d, _, _ := startDesk(t, Config{})
	d.Submit(evOf(t, hookJSON(t, "s2", "UserPromptSubmit", "prompt", "lancia i test")))
	d.Submit(evOf(t, hookJSON(t, "s2", "PreToolUse", "tool_name", "Bash", "tool_input", map[string]any{"command": "npm test"})))
	d.Submit(evOf(t, hookJSON(t, "s2", "Notification", "notification_type", "permission_prompt", "message", "Claude needs your permission to use Bash")))
	d.Submit(evOf(t, hookJSON(t, "s2", "Stop")))
	waitFor(t, func() bool { return len(d.JournalAfter(0)) >= 2 })
	var needs, done *api.JournalEvent
	for _, ev := range d.JournalAfter(0) {
		switch ev.Kind {
		case api.JournalNeedsYou:
			needs = &ev
		case api.JournalTaskDone:
			done = &ev
		}
	}
	if needs == nil || needs.Tool != "Bash" {
		t.Errorf("needs_you: %+v", needs)
	}
	if done == nil || done.CostExact == nil {
		t.Errorf("task_done: %+v", done)
	}
}

func evOf(t *testing.T, b []byte) Event {
	t.Helper()
	ev, err := ParseClaude(b)
	if err != nil {
		t.Fatal(err)
	}
	return ev
}
