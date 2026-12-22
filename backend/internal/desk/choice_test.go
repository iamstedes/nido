package desk

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iamstedes/nido/backend/internal/desk/api"
	runpkg "github.com/iamstedes/nido/backend/internal/desk/run"
)

func chooseReq(t *testing.T, url, node string, q, detail string, option int) (int, api.ChoiceResult) {
	t.Helper()
	b, _ := json.Marshal(api.ChoiceRequest{Question: q, Detail: detail, Option: option})
	resp, body := post(t, url+"/desk/v1/nodes/"+node+"/choice", string(b))
	var r api.ChoiceResult
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(body, &r); err != nil {
			t.Fatal(err)
		}
	}
	return resp.StatusCode, r
}

func canChoose(d *Desk, key string) bool {
	for _, s := range d.Tree().Sessions {
		if s.Key == key {
			return s.Capabilities.Choose
		}
	}
	return false
}

// The deck presses the key of an option only when the exact question the person saw is the only thing
// waiting in the session: the same digit approves a tool in a permission dialog.
func TestChoiceOnlyForTheOpenQuestion(t *testing.T) {
	d, runs, unix, hook := startRunDesk(t)
	link := func(sid string) *fakeRun {
		t.Helper()
		id := runpkg.NewID()
		r := runs.add(id)
		post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, sid, "SessionStart")), RunHeader, id)
		post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, sid, "UserPromptSubmit", "prompt", "vai")))
		waitFor(t, func() bool { return sendable(d, "claude:"+sid) })
		return r
	}
	ask := func(sid string, labels ...string) {
		var opts []any
		for _, l := range labels {
			opts = append(opts, map[string]any{"label": l})
		}
		post(t, hook.URL+"/desk/v1/hooks/claude", string(hookJSON(t, sid, "PreToolUse", "tool_name", "AskUserQuestion",
			"tool_input", map[string]any{"questions": []any{map[string]any{"question": "Quale stile?", "options": opts}}})), TokenHeader, "tok-123")
	}
	waiting := func(sid string) bool {
		for _, s := range d.Tree().Sessions {
			if s.Key == "claude:"+sid {
				return s.Nodes[0].State == api.NeedsAttention
			}
		}
		return false
	}
	const q = "quale stile?" // as the daemon sends it (lower case)
	const det = "uno\ndue\ntre"

	run := link("s1")
	// no question: nothing is pressed
	if _, r := chooseReq(t, unix.URL, "claude:s1", q, det, 1); r.Status != "not_sent" {
		t.Fatalf("no question: %+v", r)
	}
	if canChoose(d, "claude:s1") {
		t.Fatal("choose=true with no question")
	}

	ask("s1", "uno", "due", "tre")
	waitFor(t, func() bool { return waiting("s1") && canChoose(d, "claude:s1") })

	// the question changed since the person looked
	if _, r := chooseReq(t, unix.URL, "claude:s1", "un'altra domanda?", det, 2); r.Status != "not_sent" {
		t.Fatalf("stale question: %+v", r)
	}
	// the same question with other options (or in another order) than the person saw
	if _, r := chooseReq(t, unix.URL, "claude:s1", q, "tre\ndue\nuno", 2); r.Status != "not_sent" || !strings.Contains(r.Reason, "options") {
		t.Fatalf("reordered options: %+v", r)
	}
	if _, r := chooseReq(t, unix.URL, "claude:s1", q, "", 2); r.Status != "not_sent" {
		t.Fatalf("no options sent: %+v", r)
	}
	// an option that is not in the list
	if _, r := chooseReq(t, unix.URL, "claude:s1", q, det, 4); r.Status != "not_sent" {
		t.Fatalf("option 4 of 3: %+v", r)
	}
	// a number that is not an option at all: a bad request
	for _, o := range []int{0, 10, -1} {
		if code, _ := chooseReq(t, unix.URL, "claude:s1", q, det, o); code != http.StatusBadRequest {
			t.Fatalf("option %d: %d, want 400", o, code)
		}
	}
	// an unknown node
	if code, _ := chooseReq(t, unix.URL, "claude:nope", q, det, 1); code != http.StatusNotFound {
		t.Fatalf("unknown node: %d", code)
	}
	if got := run.sent(); len(got) != 0 {
		t.Fatalf("pressed on a refusal: %q", got)
	}

	// the exact question, a real option: pressed once
	if code, r := chooseReq(t, unix.URL, "claude:s1", q, det, 2); code != 200 || r.Status != "sent" {
		t.Fatalf("choice: %d %+v", code, r)
	}
	if got := run.sent(); len(got) != 1 || got[0] != "choose:2" {
		t.Fatalf("pressed %q, want one choose:2", got)
	}
}

func TestChoiceNeverWithAnotherThingWaiting(t *testing.T) {
	d, runs, unix, hook := startRunDesk(t)
	id := runpkg.NewID()
	run := runs.add(id)
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s2", "SessionStart")), RunHeader, id)
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s2", "UserPromptSubmit", "prompt", "vai")))
	waitFor(t, func() bool { return sendable(d, "claude:s2") })
	post(t, hook.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s2", "PreToolUse", "tool_name", "AskUserQuestion",
		"tool_input", map[string]any{"questions": []any{map[string]any{"question": "Scegli?", "options": []any{map[string]any{"label": "a"}, map[string]any{"label": "b"}}}}})), TokenHeader, "tok-123")
	waitFor(t, func() bool { return canChoose(d, "claude:s2") })

	// a tool approval opens next to the question: the digit could approve it
	held := make(chan struct{})
	go func() {
		defer close(held)
		post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s2", "PermissionRequest",
			"tool_name", "Bash", "tool_input", map[string]any{"command": "make"})))
	}()
	waitFor(t, func() bool { return len(d.Tree().Permissions) == 1 })
	if canChoose(d, "claude:s2") {
		t.Fatal("choose=true with a permission open next to the question")
	}
	if _, r := chooseReq(t, unix.URL, "claude:s2", "scegli?", "a\nb", 1); r.Status != "not_sent" {
		t.Fatalf("with a permission open: %+v", r)
	}
	if got := run.sent(); len(got) != 0 {
		t.Fatalf("pressed with a permission open: %q", got)
	}
	d.Decide(d.Tree().Permissions[0].ID, api.Decision{Decision: "deny"})
	<-held
}

func TestChoiceNeedsOneLiveRun(t *testing.T) {
	d, runs, unix, hook := startRunDesk(t)
	// a session the deck does not own (no `agentctl run`): the question is read, not answered
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s3", "SessionStart")))
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s3", "UserPromptSubmit", "prompt", "vai")))
	post(t, hook.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s3", "PreToolUse", "tool_name", "AskUserQuestion",
		"tool_input", map[string]any{"questions": []any{map[string]any{"question": "Scegli?", "options": []any{map[string]any{"label": "a"}}}}})), TokenHeader, "tok-123")
	waitFor(t, func() bool {
		for _, s := range d.Tree().Sessions {
			if s.Key == "claude:s3" {
				return s.Nodes[0].State == api.NeedsAttention
			}
		}
		return false
	})
	if canChoose(d, "claude:s3") {
		t.Fatal("choose=true without a run")
	}
	if _, r := chooseReq(t, unix.URL, "claude:s3", "scegli?", "a", 1); r.Status != "not_sent" {
		t.Fatalf("without a run: %+v", r)
	}
	_ = runs
}

// A run that fails is not reported as sent.
func TestChoiceReportsAFailedKey(t *testing.T) {
	d, runs, unix, hook := startRunDesk(t)
	id := runpkg.NewID()
	run := runs.add(id)
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s4", "SessionStart")), RunHeader, id)
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s4", "UserPromptSubmit", "prompt", "vai")))
	waitFor(t, func() bool { return sendable(d, "claude:s4") })
	post(t, hook.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s4", "PreToolUse", "tool_name", "AskUserQuestion",
		"tool_input", map[string]any{"questions": []any{map[string]any{"question": "Scegli?", "options": []any{map[string]any{"label": "a"}}}}})), TokenHeader, "tok-123")
	waitFor(t, func() bool { return canChoose(d, "claude:s4") })
	run.mu.Lock()
	run.err = runpkg.ErrUnconfirmed
	run.mu.Unlock()
	if _, r := chooseReq(t, unix.URL, "claude:s4", "scegli?", "a", 1); r.Status != "not_sent" || r.Reason == "" {
		t.Fatalf("unconfirmed key: %+v", r)
	}
}

// A form (several questions) and a pick-any question are not answered by one digit: it picks and moves
// on, or ticks a box that a later key submits. The deck shows them but never presses a key for them.
func TestChoiceNotForFormsOrPickAny(t *testing.T) {
	for name, input := range map[string]map[string]any{
		"pick any": {"questions": []any{map[string]any{"question": "Scegli?", "multiSelect": true,
			"options": []any{map[string]any{"label": "a"}, map[string]any{"label": "b"}}}}},
		"two questions": {"questions": []any{
			map[string]any{"question": "Scegli?", "options": []any{map[string]any{"label": "a"}, map[string]any{"label": "b"}}},
			map[string]any{"question": "E poi?", "options": []any{map[string]any{"label": "c"}}}}},
	} {
		t.Run(name, func(t *testing.T) {
			d, runs, unix, hook := startRunDesk(t)
			id := runpkg.NewID()
			run := runs.add(id)
			post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s5", "SessionStart")), RunHeader, id)
			post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s5", "UserPromptSubmit", "prompt", "vai")))
			waitFor(t, func() bool { return sendable(d, "claude:s5") })
			post(t, hook.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s5", "PreToolUse", "tool_name", "AskUserQuestion",
				"tool_input", input)), TokenHeader, "tok-123")
			waitFor(t, func() bool {
				for _, s := range d.Tree().Sessions {
					if s.Key == "claude:s5" {
						return s.Nodes[0].State == api.NeedsAttention
					}
				}
				return false
			})
			var detail string
			for _, s := range d.Tree().Sessions {
				if s.Key == "claude:s5" {
					detail = s.Nodes[0].Attention.Detail
				}
			}
			if canChoose(d, "claude:s5") {
				t.Fatal("choose=true")
			}
			if _, r := chooseReq(t, unix.URL, "claude:s5", "scegli?", detail, 1); r.Status != "not_sent" || r.Reason == "" {
				t.Fatalf("%+v", r)
			}
			if got := run.sent(); len(got) != 0 {
				t.Fatalf("pressed: %q", got)
			}
		})
	}
}

// An answer of one's own goes in only when the session's log shows the question still open, once;
// a question closed with Esc in the terminal fires no hook, and then nothing is typed at all.
func TestChoiceOwnWords(t *testing.T) {
	d, runs, unix, hook := startRunDesk(t)
	log := filepath.Join(t.TempDir(), "session.jsonl")
	write := func(lines ...string) {
		t.Helper()
		if err := os.WriteFile(log, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	asked := func(id string) string {
		return `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"` + id + `","name":"AskUserQuestion"}]}}`
	}
	closed := func(id string) string {
		return `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"` + id + `","is_error":true}]}}`
	}
	id := runpkg.NewID()
	run := runs.add(id)
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s6", "SessionStart", "transcript_path", log)), RunHeader, id)
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s6", "UserPromptSubmit", "prompt", "vai")))
	waitFor(t, func() bool { return sendable(d, "claude:s6") })
	const q, det = "quale?", "a\nb"
	ask := func(toolUse string, options ...any) {
		if options == nil {
			options = []any{map[string]any{"label": "a"}, map[string]any{"label": "b"}}
		}
		in := map[string]any{"questions": []any{map[string]any{"question": "Quale?", "options": options}}}
		post(t, hook.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s6", "PreToolUse", "tool_name", "AskUserQuestion",
			"tool_use_id", toolUse, "tool_input", in)), TokenHeader, "tok-123")
		// the permission hook tells of the same question, without the call's id
		post(t, hook.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s6", "PermissionRequest", "tool_name", "AskUserQuestion",
			"tool_input", in)), TokenHeader, "tok-123")
	}
	chooseText := func() bool {
		for _, s := range d.Tree().Sessions {
			if s.Key == "claude:s6" {
				return s.Capabilities.ChooseText
			}
		}
		return false
	}
	reply := func(text string) api.ChoiceResult {
		t.Helper()
		b, _ := json.Marshal(api.ChoiceRequest{Question: q, Detail: det, Text: text})
		_, body := post(t, unix.URL+"/desk/v1/nodes/claude:s6/choice", string(b))
		var r api.ChoiceResult
		if err := json.Unmarshal(body, &r); err != nil {
			t.Fatalf("%s: %s", err, body)
		}
		return r
	}

	// the log doesn't show the call: no text, the deck can't tell
	write(`{"type":"user","message":{"content":"ciao toolu_a"}}`)
	ask("toolu_a")
	waitFor(t, chooseText)
	if r := reply("verde"); r.Status != "not_sent" || !strings.Contains(r.Reason, "can't check") {
		t.Fatalf("call not in the log: %+v", r)
	}
	// closed in the terminal: neither a text nor a digit
	write(asked("toolu_a"), closed("toolu_a"))
	if r := reply("verde"); r.Status != "not_sent" || !strings.Contains(r.Reason, "no longer open") {
		t.Fatalf("closed, text: %+v", r)
	}
	if _, r := chooseReq(t, unix.URL, "claude:s6", q, det, 1); r.Status != "not_sent" || !strings.Contains(r.Reason, "no longer open") {
		t.Fatalf("closed, option: %+v", r)
	}
	if got := run.sent(); len(got) != 0 {
		t.Fatalf("typed on a refusal: %q", got)
	}

	// a new, open question: typed once; a second answer is refused
	write(asked("toolu_a"), closed("toolu_a"), asked("toolu_b"))
	ask("toolu_b")
	waitFor(t, chooseText)
	run.mu.Lock()
	run.err = &runpkg.RefusedError{Code: "invalid", Msg: "unknown op reply"}
	run.mu.Unlock()
	if r := reply("verde"); r.Status != "not_sent" || !strings.Contains(r.Reason, "older version") {
		t.Fatalf("older run: %+v", r)
	}
	run.mu.Lock()
	run.err = nil
	run.mu.Unlock()
	if r := reply("  verde chiaro\n"); r.Status != "sent" {
		t.Fatalf("own words: %+v", r)
	}
	if r := reply("di nuovo"); r.Status != "not_sent" || !strings.Contains(r.Reason, "already sent") {
		t.Fatalf("second answer: %+v", r)
	}
	if _, r := chooseReq(t, unix.URL, "claude:s6", q, det, 2); r.Status != "not_sent" {
		t.Fatalf("option after the answer: %+v", r)
	}
	if got := run.sent(); len(got) != 1 || got[0] != "reply:  verde chiaro\n" {
		t.Fatalf("typed %q", got)
	}
	// both, or neither, is a bad request
	for _, body := range []string{`{"question":"quale?","detail":"a\nb","option":1,"text":"x"}`, `{"question":"quale?","detail":"a\nb"}`} {
		if resp, _ := post(t, unix.URL+"/desk/v1/nodes/claude:s6/choice", body); resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: %d", body, resp.StatusCode)
		}
	}
	// options with previews: the dialog has another layout, no field to type into
	write(asked("toolu_c"))
	ask("toolu_c", map[string]any{"label": "a", "preview": "x"}, map[string]any{"label": "b"})
	waitFor(t, func() bool { return canChoose(d, "claude:s6") })
	if chooseText() {
		t.Fatal("chooseText with previews")
	}
}

// A question covered by a permission that ran out can be answered from the
// deck once that permission's call ends, and not before.
func TestChoiceAfterAnExpiredPermission(t *testing.T) {
	d, runs, unix, _ := startRunDesk(t)
	id := runpkg.NewID()
	run := runs.add(id)
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s7", "SessionStart")), RunHeader, id)
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "s7", "UserPromptSubmit", "prompt", "vai")))
	waitFor(t, func() bool { return sendable(d, "claude:s7") })
	send := func(name string, kv ...any) *Wait {
		ev, err := ParseClaude(hookJSON(t, "s7", name, kv...))
		if err != nil {
			t.Fatal(err)
		}
		return d.Apply(ev)
	}
	fetch := map[string]any{"url": "https://a.example"}
	send("PreToolUse", "tool_name", "WebFetch", "tool_use_id", "tu_a", "tool_input", fetch)
	send("PreToolUse", "tool_name", "AskUserQuestion", "tool_use_id", "tu_q",
		"tool_input", map[string]any{"questions": []any{map[string]any{"question": "Scegli?", "options": []any{map[string]any{"label": "a"}, map[string]any{"label": "b"}}}}})
	w := send("PermissionRequest", "tool_name", "WebFetch", "tool_input", fetch)
	d.settle(w.ID, api.PermExpired, "timeout")
	if _, r := chooseReq(t, unix.URL, "claude:s7", "scegli?", "a\nb", 2); r.Status != "not_sent" || len(run.sent()) != 0 {
		t.Fatalf("with the tool's own dialog open: %+v, pressed %q", r, run.sent())
	}
	send("PostToolUse", "tool_name", "WebFetch", "tool_use_id", "tu_a", "tool_input", fetch)
	if !canChoose(d, "claude:s7") {
		t.Fatal("choose=false with only the question open")
	}
	if _, r := chooseReq(t, unix.URL, "claude:s7", "scegli?", "a\nb", 2); r.Status != "sent" {
		t.Fatalf("choice: %+v", r)
	}
	if got := run.sent(); len(got) != 1 || got[0] != "choose:2" {
		t.Fatalf("pressed %q, want one choose:2", got)
	}
}
