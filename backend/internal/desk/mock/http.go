package mock

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/webio"
)

// Handler serves /desk/v1 as docs/desk-protocol.md describes it.
func (m *Mock) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /desk/v1/tree", func(w http.ResponseWriter, r *http.Request) {
		webio.JSON(w, http.StatusOK, m.Tree())
	})
	mux.HandleFunc("GET /desk/v1/events", m.events)
	mux.HandleFunc("GET /desk/v1/history", func(w http.ResponseWriter, r *http.Request) {
		q, err := api.ParseHistoryQuery(r.URL.Query())
		if err != nil {
			webio.Fail(w, http.StatusBadRequest, err.Error())
			return
		}
		webio.JSON(w, http.StatusOK, m.History(q))
	})
	mux.HandleFunc("POST /desk/v1/permissions/{id}", func(w http.ResponseWriter, r *http.Request) {
		var d api.Decision
		if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&d); err != nil {
			webio.Fail(w, http.StatusBadRequest, "bad json")
			return
		}
		code, err := m.Decide(r.PathValue("id"), d)
		if err != nil {
			webio.Fail(w, code, err.Error())
			return
		}
		w.WriteHeader(code)
	})
	mux.HandleFunc("POST /desk/v1/nodes/{id...}", func(w http.ResponseWriter, r *http.Request) {
		// Node ids hold "/" (session/agent): the action is the last segment.
		full := r.PathValue("id")
		i := strings.LastIndex(full, "/")
		if i < 0 {
			webio.Fail(w, http.StatusNotFound, "unknown action")
			return
		}
		id, action := full[:i], full[i+1:]
		st, ok := m.sessionOf(id)
		if !ok {
			webio.Fail(w, http.StatusNotFound, "unknown node "+id)
			return
		}
		switch action {
		case "focus-target":
			webio.JSON(w, http.StatusOK, m.focusTarget(st))
		case "seen":
			m.Seen(id)
			w.WriteHeader(http.StatusNoContent)
		case "text":
			var t api.TextRequest
			if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&t); err != nil || t.Text == "" || len(t.Text) > 4000 {
				webio.Fail(w, http.StatusBadRequest, "text must be 1 to 4000 bytes")
				return
			}
			// The desktop session stands for one reached through its inbox: its
			// main agent takes text, but no slash command.
			inbox := st.Harness == api.HarnessClaude && st.Surface != api.SurfaceEditor && id == st.Key && !strings.HasPrefix(t.Text, "/")
			if !st.Ended && (st.Surface == api.SurfaceCLI || inbox) {
				webio.JSON(w, http.StatusOK, api.TextResult{Status: "sent"})
				return
			}
			webio.JSON(w, http.StatusOK, api.TextResult{Status: "fallback", Fallback: api.FallbackClipboard,
				Reason: "the deck can't send this there: the app copies the text, you paste it"})
		case "choice":
			var c api.ChoiceRequest
			err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&c)
			if err == nil {
				err = c.Check()
			}
			if err != nil {
				webio.Fail(w, http.StatusBadRequest, err.Error())
				return
			}
			webio.JSON(w, http.StatusOK, m.Choose(id, c))
		default:
			webio.Fail(w, http.StatusNotFound, "unknown action "+action)
		}
	})
	mux.HandleFunc("GET /desk/v1/nodes/{id...}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := strings.CutSuffix(r.PathValue("id"), "/answer")
		if !ok {
			webio.Fail(w, http.StatusNotFound, "unknown action")
			return
		}
		a, ok := m.answer(id)
		if !ok {
			webio.Fail(w, http.StatusNotFound, "unknown node "+id)
			return
		}
		webio.JSON(w, http.StatusOK, a)
	})
	mux.HandleFunc("GET /desk/v1/diagnosis", func(w http.ResponseWriter, r *http.Request) {
		webio.JSON(w, http.StatusOK, m.diagnosis())
	})
	mux.HandleFunc("GET /hooks/v1/status", func(w http.ResponseWriter, r *http.Request) {
		t := m.Tree()
		webio.JSON(w, http.StatusOK, map[string]string{"claude": t.Server.HooksClaude, "codex": t.Server.HooksCodex})
	})
	hooks := func(install bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Tool   string `json:"tool"`
				DryRun bool   `json:"dryRun"`
			}
			if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil {
				webio.Fail(w, http.StatusBadRequest, "bad json")
				return
			}
			code, v := m.installHooks(body.Tool, install, body.DryRun)
			webio.JSON(w, code, v)
		}
	}
	mux.HandleFunc("POST /hooks/v1/install", hooks(true))
	mux.HandleFunc("POST /hooks/v1/uninstall", hooks(false))
	return mux
}

// answer: the mock's final answers are short, so the whole one is LastMessage.
func (m *Mock) answer(nodeID string) (api.Answer, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, st := range m.sessions {
		if n := m.node(st, nodeID); n != nil {
			a := api.Answer{NodeID: nodeID, Text: n.LastMessage, Plain: n.LastMessage, Source: api.AnswerNone}
			if n.LastMessage != "" {
				a.Complete, a.Source, a.At = true, api.AnswerHook, n.EndedAt
			}
			return a, true
		}
	}
	return api.Answer{}, false
}

func (m *Mock) sessionOf(nodeID string) (api.Session, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, st := range m.sessions {
		if m.node(st, nodeID) != nil {
			return st.Session, true
		}
	}
	return api.Session{}, false
}

// events is GET /desk/v1/events, as the daemon serves it.
func (m *Mock) events(w http.ResponseWriter, r *http.Request) {
	out, err := webio.OpenStream(w)
	if err != nil {
		return
	}
	news, cancel := m.subscribe()
	defer cancel()
	tree, _ := json.Marshal(m.Tree())
	err = out.Send("tree", "", tree)
	if last, bad := strconv.ParseInt(r.Header.Get("Last-Event-ID"), 10, 64); bad == nil {
		for _, ev := range m.JournalAfter(last) {
			if err == nil {
				line, _ := json.Marshal(ev)
				err = out.Send("journal", strconv.FormatInt(ev.Seq, 10), line)
			}
		}
	}
	ping := time.NewTicker(webio.PingEvery)
	defer ping.Stop()
	for err == nil {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			err = out.Ping()
		case msg, open := <-news:
			if !open {
				return
			}
			err = out.Send(msg.event, msg.id, msg.data)
		}
	}
}
