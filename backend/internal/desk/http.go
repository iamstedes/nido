package desk

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/change"
	"github.com/iamstedes/nido/backend/internal/desk/webio"
)

// TokenHeader carries the hook token on the loopback listener.
const TokenHeader = "X-Desk-Token"

// Installer installs and checks the deck's hooks (install.go has the real
// one): /hooks/v1 on the unix socket.
type Installer interface {
	Status() (claude, codex string)
	Run(tool string, install, dryRun bool) (Change, error)
	Diagnose() api.Diagnosis
}

// Change is what an install or uninstall did (or, dry, would do).
type Change struct {
	Tool    string `json:"tool"`
	File    string `json:"file"`
	Changed bool   `json:"changed"`          // the file is (or would be) different
	Written bool   `json:"written"`          // …and it was written
	Backup  string `json:"backup,omitempty"` // the copy made before writing
	Diff    string `json:"diff,omitempty"`   // the lines that change
	Note    string `json:"note,omitempty"`   // what the person should know (Codex trust)
}

// Handler serves /desk/v1 and /hooks/v1 for the unix socket: the app, and
// `agentctl hook claude|codex`. Being able to reach the socket is the trust.
func (d *Desk) Handler(inst Installer) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /desk/v1/tree", func(w http.ResponseWriter, r *http.Request) {
		webio.JSON(w, http.StatusOK, d.Tree())
	})
	mux.HandleFunc("GET /desk/v1/events", d.events)
	mux.HandleFunc("GET /desk/v1/history", func(w http.ResponseWriter, r *http.Request) {
		q, err := api.ParseHistoryQuery(r.URL.Query())
		if err != nil {
			webio.Fail(w, http.StatusBadRequest, err.Error())
			return
		}
		webio.JSON(w, http.StatusOK, d.History(q))
	})
	mux.HandleFunc("POST /desk/v1/permissions/{id}", d.orRemote(d.decide))
	mux.HandleFunc("POST /desk/v1/hooks/claude", func(w http.ResponseWriter, r *http.Request) {
		d.serveHook(w, r, api.HarnessClaude, hookMetaOf(r))
	})
	mux.HandleFunc("POST /desk/v1/hooks/codex", func(w http.ResponseWriter, r *http.Request) {
		d.serveHook(w, r, api.HarnessCodex, hookMetaOf(r))
	})
	mux.HandleFunc("POST /desk/v1/runs", func(w http.ResponseWriter, r *http.Request) {
		var a api.RunAnnounce
		if err := json.NewDecoder(io.LimitReader(r.Body, 16384)).Decode(&a); err != nil {
			webio.Fail(w, http.StatusBadRequest, "bad json")
			return
		}
		if err := d.AnnounceRun(a); err != nil {
			webio.Fail(w, http.StatusBadRequest, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /desk/v1/nodes/{id...}", d.orRemote(d.nodeAction))
	mux.HandleFunc("GET /desk/v1/nodes/{id...}", d.orRemote(d.nodeGet))
	mux.HandleFunc("GET /desk/v1/diagnosis", func(w http.ResponseWriter, r *http.Request) {
		if inst == nil {
			webio.Fail(w, http.StatusNotImplemented, "nothing to diagnose from here")
			return
		}
		webio.JSON(w, http.StatusOK, inst.Diagnose())
	})
	mux.HandleFunc("GET /hooks/v1/status", func(w http.ResponseWriter, r *http.Request) {
		c, x := "missing", "missing"
		if inst != nil {
			c, x = inst.Status()
		}
		webio.JSON(w, http.StatusOK, map[string]string{"claude": c, "codex": x})
	})
	install := func(on bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Tool   string `json:"tool"`
				DryRun bool   `json:"dryRun"`
			}
			if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil ||
				body.Tool != api.HarnessClaude && body.Tool != api.HarnessCodex {
				webio.Fail(w, http.StatusBadRequest, `body must be {"tool": "claude"|"codex", "dryRun": bool}`)
				return
			}
			if inst == nil {
				webio.Fail(w, http.StatusNotImplemented, "hooks can't be installed from here")
				return
			}
			ch, err := inst.Run(body.Tool, on, body.DryRun)
			if err != nil {
				webio.Fail(w, http.StatusInternalServerError, err.Error())
				return
			}
			if ch.Written {
				d.touch()
			}
			webio.JSON(w, http.StatusOK, ch)
		}
	}
	mux.HandleFunc("POST /hooks/v1/install", install(true))
	mux.HandleFunc("POST /hooks/v1/uninstall", install(false))
	return mux
}

// HookHandler serves POST /desk/v1/hooks/claude on the loopback listener,
// for Claude Code's http hooks. The caller (internal/server) has checked
// the host and that Origin is absent or the listener's own; this checks
// the token. The token can only report hooks: it reads and decides nothing.
func (d *Desk) HookHandler(token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			webio.Fail(w, http.StatusMethodNotAllowed, "POST only")
			return
		}
		got := r.Header.Get(TokenHeader)
		if token == "" || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			webio.Fail(w, http.StatusUnauthorized, "bad or missing "+TokenHeader)
			return
		}
		d.serveHook(w, r, api.HarnessClaude, hookMeta{}) // anything local can post here: no process taken from it
	})
}

func hookChain(r *http.Request) []procInfo { return decodeChain(r.Header.Get(HookChainHeader)) }

// hookMeta is what `agentctl hook` adds to a payload on the unix socket:
// the processes above it and the `agentctl run` it runs in. Zero for the
// loopback listener, which reads neither.
type hookMeta struct {
	chain []procInfo
	run   string
	// the session's own inbox socket and key (InboxSocketHeader)
	inboxSocket, inboxToken string
}

func hookMetaOf(r *http.Request) hookMeta {
	return hookMeta{chain: hookChain(r), run: r.Header.Get(RunHeader),
		inboxSocket: r.Header.Get(InboxSocketHeader), inboxToken: r.Header.Get(InboxTokenHeader)}
}

// hookChainSeen sees every hook's chain (tests).
var hookChainSeen func([]procInfo)

// serveHook takes one hook call. Every event but PermissionRequest is
// answered at once with 204 and applied in the background, in order; a
// PermissionRequest is held until the deck decides or the wait ends, and
// answered with the decision (or 204: no decision, the tool decides).
func (d *Desk) serveHook(w http.ResponseWriter, r *http.Request, harness string, meta hookMeta) {
	body, err := io.ReadAll(io.LimitReader(r.Body, MaxPayload+1))
	if err != nil || len(body) > MaxPayload {
		webio.Fail(w, http.StatusBadRequest, "payload missing or too large")
		return
	}
	ev, err := parse(harness, body)
	if err != nil {
		webio.Fail(w, http.StatusBadRequest, "not a hook payload: "+err.Error())
		return
	}
	ev.HookChain, ev.HookRun = meta.chain, meta.run
	if harness == api.HarnessClaude && d.inbox != nil && meta.inboxToken != "" {
		d.inbox.Remember(ev.SessionID, meta.inboxSocket, meta.inboxToken)
	}
	if hookChainSeen != nil {
		hookChainSeen(meta.chain)
	}
	if ev.Name != "PermissionRequest" {
		d.Submit(ev)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	ev.change = change.Of(ev.ToolName, ev.ToolInput) // here, before any lock: it may read the file
	answer := d.Await(r.Context(), d.SubmitWait(ev))
	if answer == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(answer)
}

// decide is POST /desk/v1/permissions/{id}.
func (d *Desk) decide(w http.ResponseWriter, r *http.Request) {
	var dec api.Decision
	if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&dec); err != nil {
		webio.Fail(w, http.StatusBadRequest, "bad json")
		return
	}
	code, err := d.Decide(r.PathValue("id"), dec)
	if err != nil {
		webio.Fail(w, code, err.Error())
		return
	}
	w.WriteHeader(code)
}

// nodeAction is POST /desk/v1/nodes/{id}/{action}: node ids hold "/", the
// action is the last segment.
func (d *Desk) nodeAction(w http.ResponseWriter, r *http.Request) {
	full := r.PathValue("id")
	i := strings.LastIndex(full, "/")
	if i < 0 {
		webio.Fail(w, http.StatusNotFound, "unknown action")
		return
	}
	id, action := full[:i], full[i+1:]
	d.mu.Lock()
	s, _ := d.find(id)
	var sess api.Session
	if s != nil {
		sess = s.Session
	}
	d.mu.Unlock()
	if s == nil {
		webio.Fail(w, http.StatusNotFound, "unknown node "+id)
		return
	}
	switch action {
	case "focus-target":
		ft := d.focusTarget(sess)
		d.Seen(id)
		webio.JSON(w, http.StatusOK, ft)
	case "seen":
		d.Seen(id)
		w.WriteHeader(http.StatusNoContent)
	case "text":
		var t api.TextRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 3*4000)).Decode(&t); err != nil || t.Text == "" || len(t.Text) > 4000 {
			webio.Fail(w, http.StatusBadRequest, "text must be 1 to 4000 bytes")
			return
		}
		// The deck types only into terminals it owns (`agentctl run`, runs.go);
		// every other session takes it through the clipboard.
		webio.JSON(w, http.StatusOK, d.sendText(sess, id, t))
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
		webio.JSON(w, http.StatusOK, d.chooseOption(sess, id, c))
	default:
		webio.Fail(w, http.StatusNotFound, "unknown action "+action)
	}
}

// touch marks the tree changed (the hooks' status, say).
func (d *Desk) touch() {
	d.mu.Lock()
	d.dirty = true
	d.mu.Unlock()
}

// afterSubscribe runs right after a stream subscribes (tests: an event in
// the gap before the replay).
var afterSubscribe func()
