package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk"
	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/client"
)

const testToken = "12345678:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

const me, chat = 42, 42

// fakeTelegram answers the bot's calls and keeps what it did.
type fakeTelegram struct {
	*httptest.Server
	mu      sync.Mutex
	queue   []map[string]any
	lastID  int64 // of updates
	msgID   int64
	sent    []sentMessage
	edits   map[int64]string
	notes   []string
	offsets []int64
}

type sentMessage struct {
	id      int64
	text    string
	buttons []string
}

func newFake(t *testing.T) *fakeTelegram {
	f := &fakeTelegram{edits: map[int64]string{}}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeTelegram) serve(w http.ResponseWriter, r *http.Request) {
	method, ok := strings.CutPrefix(r.URL.Path, "/bot"+testToken+"/")
	if !ok {
		w.WriteHeader(401)
		_, _ = io.WriteString(w, `{"ok":false,"error_code":401,"description":"Unauthorized"}`)
		return
	}
	var a struct {
		Offset, Timeout int64
		Chat            int64 `json:"chat_id"`
		Message         int64 `json:"message_id"`
		Text            string
		Markup          *markup `json:"reply_markup"`
	}
	_ = json.NewDecoder(r.Body).Decode(&a)
	var result any = true
	f.mu.Lock()
	switch method {
	case "getMe":
		result = map[string]any{"id": 1, "username": "example_bot"}
	case "getUpdates":
		f.offsets = append(f.offsets, a.Offset)
		var left []map[string]any
		for _, u := range f.queue {
			if u["update_id"].(int64) >= a.Offset {
				left = append(left, u)
			}
		}
		f.queue = left
		if len(left) == 0 {
			f.mu.Unlock()
			time.Sleep(min(time.Duration(a.Timeout)*time.Second, 5*time.Millisecond))
			f.mu.Lock()
			left = []map[string]any{}
		}
		result = left
	case "sendMessage":
		f.msgID++
		m := sentMessage{id: f.msgID, text: a.Text}
		if a.Markup != nil {
			for _, row := range a.Markup.Rows {
				for _, b := range row {
					m.buttons = append(m.buttons, b.Data)
				}
			}
		}
		if a.Chat != chat {
			m.text = "WRONG CHAT " + m.text
		}
		f.sent = append(f.sent, m)
		result = map[string]any{"message_id": f.msgID}
	case "editMessageText":
		f.edits[a.Message] = a.Text
	case "answerCallbackQuery":
		f.notes = append(f.notes, a.Text)
	}
	f.mu.Unlock()
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": result})
}

func (f *fakeTelegram) push(u map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastID++
	u["update_id"] = f.lastID
	f.queue = append(f.queue, u)
}

func (f *fakeTelegram) press(from, chatID, message int64, data string) {
	f.push(map[string]any{"callback_query": map[string]any{"id": "q", "from": map[string]any{"id": from}, "data": data,
		"message": map[string]any{"message_id": message, "chat": map[string]any{"id": chatID, "type": "private"}}}})
}

func (f *fakeTelegram) write(from int64, kind, text string, replyTo int64, at time.Time) {
	m := map[string]any{"message_id": 900, "from": map[string]any{"id": from}, "chat": map[string]any{"id": chat, "type": kind},
		"date": at.Unix(), "text": text}
	if replyTo != 0 {
		m["reply_to_message"] = map[string]any{"message_id": replyTo}
	}
	f.push(map[string]any{"message": m})
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 1000 {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("never happened: %s", what)
}

// message waits for one that holds part.
func (f *fakeTelegram) message(t *testing.T, part string) (m sentMessage) {
	t.Helper()
	eventually(t, "a message with "+part, func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		for _, s := range f.sent {
			if strings.Contains(s.text, part) {
				m = s
				return true
			}
		}
		return false
	})
	return m
}

func (f *fakeTelegram) edited(t *testing.T, id int64, part string) {
	t.Helper()
	eventually(t, "an edit with "+part, func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return strings.Contains(f.edits[id], part)
	})
}

func (f *fakeTelegram) idle(t *testing.T) { // every update pushed so far was dealt with
	t.Helper()
	f.press(me, chat, 9999, "allow")
	f.mu.Lock()
	n := len(f.notes)
	f.mu.Unlock()
	eventually(t, "the updates' end", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return len(f.notes) > n })
}

func (f *fakeTelegram) count() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.sent) }

// pairUp runs the bridge between f and the service at h.
func pairUp(t *testing.T, f *fakeTelegram, h http.Handler) (file string) {
	t.Helper()
	file = filepath.Join(t.TempDir(), "telegram.json")
	if err := Save(file, Settings{Token: testToken, Bot: "example_bot", Chat: chat, User: me}); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		run(ctx, file, &client.Client{HTTP: srv.Client(), Base: srv.URL}, func(tok string) *Bot { return NewBotAt(f.URL, tok) })
	}()
	t.Cleanup(func() {
		cancel()
		<-done
		srv.CloseClientConnections()
		srv.Close()
	})
	return file
}

// ---- with the real service -------------------------------------------------------

func hook(t *testing.T, h http.Handler, fields map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	fields["session_id"], fields["cwd"] = "s1", "/tmp/checkout-api"
	body, _ := json.Marshal(fields)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/desk/v1/hooks/claude", strings.NewReader(string(body))))
	return w
}

func startDesk(t *testing.T) http.Handler {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Setenv("CODEX_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	d := desk.New(desk.Options{Config: desk.Config{PermissionWaitSeconds: 20}})
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	go d.Run(stop)
	return d.Handler(nil)
}

func ask(t *testing.T, h http.Handler, command string) chan string {
	answer := make(chan string, 1)
	go func() {
		answer <- hook(t, h, map[string]any{"hook_event_name": "PermissionRequest", "tool_name": "Bash",
			"tool_input": map[string]any{"command": command}}).Body.String()
	}()
	return answer
}

func TestPermissionFromTelegram(t *testing.T) {
	h, f := startDesk(t), newFake(t)
	hook(t, h, map[string]any{"hook_event_name": "UserPromptSubmit", "prompt": "try it"})
	pairUp(t, f, h)

	for _, c := range []struct{ command, press, want, end string }{
		{"npm run first", "allow", `"allow"`, "Approvato"},
		{"npm run second", "deny", `"deny"`, "Negato"},
	} {
		answer := ask(t, h, c.command)
		m := f.message(t, c.command)
		if !strings.Contains(m.text, "checkout-api") || strings.Join(m.buttons, ",") != "allow,deny" {
			t.Fatalf("%+v", m)
		}
		// not the paired person, nor the paired chat
		f.press(7, chat, m.id, "allow")
		f.press(me, 7, m.id, "allow")
		f.idle(t)
		select {
		case a := <-answer:
			t.Fatalf("a stranger decided: %s", a)
		default:
		}
		f.press(me, chat, m.id, c.press)
		select {
		case a := <-answer:
			if !strings.Contains(a, c.want) {
				t.Errorf("%s: the hook got %s", c.press, a)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the hook got no answer")
		}
		f.edited(t, m.id, c.end)
		f.press(me, chat, m.id, "allow") // the buttons are over
		f.idle(t)
	}
}

func TestLongCommandIsNotApprovedUnread(t *testing.T) {
	h, f := startDesk(t), newFake(t)
	hook(t, h, map[string]any{"hook_event_name": "UserPromptSubmit", "prompt": "try it"})
	pairUp(t, f, h)
	answer := ask(t, h, "echo start "+strings.Repeat("x ", 3000)+"; rm -r build")
	m := f.message(t, "echo start")
	if strings.Join(m.buttons, ",") != "deny" || !strings.Contains(m.text, "si approva dal computer") {
		t.Errorf("%v", m.buttons)
	}
	f.press(me, chat, m.id, "allow")
	f.idle(t)
	select {
	case a := <-answer:
		t.Fatalf("approved: %s", a)
	default:
	}
	f.press(me, chat, m.id, "deny")
	<-answer
}

func TestDoneAndAnswer(t *testing.T) {
	h, f := startDesk(t), newFake(t)
	hook(t, h, map[string]any{"hook_event_name": "UserPromptSubmit", "prompt": "try it"})
	pairUp(t, f, h)
	f.write(me, "private", "/sessioni", 0, time.Now())
	f.message(t, "1. checkout-api")
	hook(t, h, map[string]any{"hook_event_name": "Stop", "last_assistant_message": "All *fine* <b>here</b>."})
	m := f.message(t, "Finito")
	if strings.Contains(m.text, "fine") {
		t.Error("the answer left the computer unasked")
	}
	f.press(me, chat, m.id, "answer")
	f.message(t, "All *fine* <b>here</b>.")
	// opened without Nidō: a reply says why it isn't delivered
	f.write(me, "private", "and now?", m.id, time.Now())
	f.message(t, "Non mandato")
}

// ---- with a service made up here ---------------------------------------------------

type fakeDesk struct {
	mu     sync.Mutex
	tree   api.Tree
	texts  []string
	choice []api.ChoiceRequest
	result api.TextResult
	events chan string
}

func (d *fakeDesk) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	tree, _ := json.Marshal(d.tree)
	result := d.result
	d.mu.Unlock()
	switch {
	case r.URL.Path == "/desk/v1/tree":
		_, _ = w.Write(tree)
	case r.URL.Path == "/desk/v1/events":
		_, _ = io.WriteString(w, ": hello\n\nevent: tree\ndata: "+string(tree)+"\n\n")
		w.(http.Flusher).Flush()
		for {
			select {
			case <-r.Context().Done():
				return
			case e := <-d.events:
				_, _ = io.WriteString(w, e)
				w.(http.Flusher).Flush()
			}
		}
	case strings.HasSuffix(r.URL.Path, "/text"):
		var t api.TextRequest
		_ = json.NewDecoder(r.Body).Decode(&t)
		d.mu.Lock()
		d.texts = append(d.texts, r.URL.Path+" "+t.Text)
		d.mu.Unlock()
		_ = json.NewEncoder(w).Encode(result)
	case strings.HasSuffix(r.URL.Path, "/choice"):
		var c api.ChoiceRequest
		_ = json.NewDecoder(r.Body).Decode(&c)
		d.mu.Lock()
		d.choice = append(d.choice, c)
		d.mu.Unlock()
		_, _ = io.WriteString(w, `{"status":"sent"}`)
	default:
		w.WriteHeader(404)
	}
}

func (d *fakeDesk) journal(ev api.JournalEvent) {
	line, _ := json.Marshal(ev)
	d.events <- "id: 1\nevent: journal\ndata: " + string(line) + "\n\n"
}

func session(key, folder string, a *api.Attention, caps api.Capabilities) api.SessionTree {
	return api.SessionTree{Session: api.Session{Key: key, RootID: key, Folder: folder, Capabilities: caps},
		Nodes: []api.Node{{ID: key, SessionKey: key, AgentType: "main", State: api.Idle, Attention: a}}}
}

func TestTextGoesToTheChosenSessionOnce(t *testing.T) {
	send := api.Capabilities{Send: true}
	d := &fakeDesk{events: make(chan string), result: api.TextResult{Status: "sent"}, tree: api.Tree{Sessions: []api.SessionTree{
		session("claude:a", "alpha", nil, send), session("claude:b", "beta", nil, send),
		session("claude:c", "gamma", nil, api.Capabilities{SendBlock: api.BlockNotRun})}}}
	f := newFake(t)
	pairUp(t, f, d)

	f.write(me, "private", "to nobody", 0, time.Now())
	f.message(t, "Non so a quale sessione")
	f.write(me, "private", "/sessioni", 0, time.Now())
	list := f.message(t, "Sessioni aperte")
	f.press(me, chat, list.id, "pick 2")
	f.message(t, "aperta senza Nidō")
	f.press(me, chat, list.id, "pick 1")
	target := f.message(t, "per scrivere a beta")

	f.write(7, "private", "stranger", target.id, time.Now())
	f.write(me, "group", "in a group", target.id, time.Now())
	f.write(me, "private", "too old", target.id, time.Now().Add(-time.Hour))
	f.write(me, "private", strings.Repeat("a", 4001), target.id, time.Now())
	f.write(me, "private", "unknown message", 12345, time.Now())
	f.write(me, "private", "/compact now", target.id, time.Now())
	f.message(t, "Consegnato a beta")
	f.idle(t)
	d.mu.Lock()
	got := strings.Join(d.texts, "|")
	d.result = api.TextResult{Status: "fallback", Fallback: api.FallbackCheck}
	d.mu.Unlock()
	if got != "/desk/v1/nodes/claude:b/text /compact now" {
		t.Errorf("sent: %s", got)
	}
	f.write(me, "private", "again", target.id, time.Now())
	f.message(t, "Non so se è arrivato")
}

func TestQuestion(t *testing.T) {
	q := &api.Attention{Kind: "question", Title: "which style?", Detail: "Table — one test\nMany tests"}
	d := &fakeDesk{events: make(chan string), tree: api.Tree{Sessions: []api.SessionTree{
		session("claude:a", "alpha", q, api.Capabilities{Choose: true, ChooseText: true})}}}
	f := newFake(t)
	pairUp(t, f, d)
	ev := api.JournalEvent{Seq: 1, Kind: api.JournalNeedsYou, Reason: "question", NodeID: "claude:a", SessionKey: "claude:a"}
	d.journal(ev)
	m := f.message(t, "2. Many tests")
	if strings.Join(m.buttons, ",") != "option 1,option 2" {
		t.Errorf("%v", m.buttons)
	}
	f.press(me, chat, m.id, "option 2")
	f.write(me, "private", "neither", m.id, time.Now())
	f.message(t, "Consegnato")
	want := []api.ChoiceRequest{{Question: q.Title, Detail: q.Detail, Option: 2}, {Question: q.Title, Detail: q.Detail, Text: "neither"}}
	d.mu.Lock()
	if len(d.choice) != 2 || d.choice[0] != want[0] || d.choice[1] != want[1] {
		t.Errorf("%+v", d.choice)
	}
	d.mu.Unlock()
	ev.Kind = api.JournalAttentionCleared
	d.journal(ev)
	f.edited(t, m.id, "Non è più in attesa")
	f.press(me, chat, m.id, "option 1")
	f.idle(t)
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.choice) != 2 {
		t.Error("answered a question that was over")
	}
}

func TestPauseAndUnpair(t *testing.T) {
	d := &fakeDesk{events: make(chan string), tree: api.Tree{Sessions: []api.SessionTree{session("claude:a", "alpha", nil, api.Capabilities{})}}}
	f := newFake(t)
	file := pairUp(t, f, d)
	f.write(me, "private", "/pausa", 0, time.Now())
	f.message(t, "Avvisi fermi")
	if s, err := Load(file); err != nil || !s.Paused {
		t.Errorf("%+v %v", s, err)
	}
	done := api.JournalEvent{Seq: 1, Kind: api.JournalTaskDone, NodeID: "claude:a", SessionKey: "claude:a"}
	d.journal(done)
	f.write(me, "private", "/riprendi", 0, time.Now())
	f.message(t, "Avvisi accesi")
	n := f.count()
	d.journal(done)
	f.message(t, "Finito")
	if f.count() != n+1 {
		t.Error("a notice came during the pause")
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	time.Sleep(lookEvery + 500*time.Millisecond)
	n = f.count()
	f.write(me, "private", "/aiuto", 0, time.Now())
	time.Sleep(100 * time.Millisecond)
	if f.count() != n {
		t.Error("still listening after the pairing ended")
	}
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Error("the pairing came back")
	}
}

// ---- small parts -------------------------------------------------------------------

func TestUpdatesAreTakenBeforeActing(t *testing.T) {
	d, f := &fakeDesk{events: make(chan string)}, newFake(t)
	f.write(me, "private", "/aiuto", 0, time.Now())
	pairUp(t, f, d)
	f.message(t, "/sessioni")
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.offsets) < 2 || f.offsets[1] != 2 {
		t.Errorf("offsets %v", f.offsets)
	}
}

func TestTokenStaysOutOfErrors(t *testing.T) {
	f := newFake(t)
	bot := NewBotAt(f.URL, testToken)
	f.Close()
	if _, err := bot.Me(context.Background()); err == nil || strings.Contains(err.Error(), testToken) {
		t.Errorf("%v", err)
	}
	if _, err := NewBotAt("http://127.0.0.1", "bad\ntoken").Me(context.Background()); err == nil || strings.Contains(err.Error(), "bad") {
		t.Errorf("%v", err)
	}
}

func TestSettings(t *testing.T) {
	file := filepath.Join(t.TempDir(), "t.json")
	if _, err := Load(file); !errors.Is(err, os.ErrNotExist) {
		t.Error(err)
	}
	if err := Save(file, Settings{Token: testToken, User: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(file); err == nil || strings.Contains(err.Error(), testToken) {
		t.Errorf("a pairing with no chat: %v", err)
	}
	if fi, _ := os.Stat(file); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Error(fi.Mode())
	}
}

func TestSplit(t *testing.T) {
	s := strings.Repeat("🙂", 10)
	if head, rest := split(s, 5); head != "🙂🙂" || len(head)+len(rest) != len(s) {
		t.Errorf("%q %q", head, rest)
	}
	if got := cut(s, 5); units(got) > 5 || cut("ok", 5) != "ok" {
		t.Errorf("%q", got)
	}
}
