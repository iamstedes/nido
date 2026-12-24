package mock

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

var t0 = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

func claudeSession(t *testing.T, tr api.Tree) api.SessionTree {
	t.Helper()
	for _, s := range tr.Sessions {
		if s.Harness == api.HarnessClaude {
			return s
		}
	}
	t.Fatal("no claude session")
	return api.SessionTree{}
}

func kinds(evs []api.JournalEvent) string {
	var k []string
	for _, e := range evs {
		k = append(k, e.Kind+":"+e.Role)
	}
	return strings.Join(k, " ")
}

// stepTo walks the scenario to d in small steps, as Run would.
func stepTo(m *Mock, from, to time.Duration) {
	for d := from; d <= to; d += 250 * time.Millisecond {
		m.Step(at(d))
	}
}

func TestScenarioAllowedPermission(t *testing.T) {
	m := New(t0, 1)
	stepTo(m, 0, 7*time.Second)
	s := claudeSession(t, m.Tree())
	if len(s.Nodes) != 4 || s.Nodes[0].Role != api.RoleMain || s.Nodes[0].State != api.Working {
		t.Fatalf("after 7 s: %+v", s.Nodes)
	}
	for _, n := range s.Nodes[1:] {
		if n.ParentID != s.Key || n.Depth != 1 || n.State != api.Working || n.EndedAt != nil {
			t.Fatalf("subagent %+v", n)
		}
	}
	stepTo(m, 7*time.Second, 12*time.Second)
	tr := m.Tree()
	if len(tr.Permissions) != 1 {
		t.Fatalf("permissions %+v", tr.Permissions)
	}
	p := tr.Permissions[0]
	coder := claudeSession(t, tr).Nodes[2]
	if coder.State != api.NeedsAttention || coder.Attention == nil || coder.Attention.RequestID != p.ID || p.ExpiresAt.Sub(p.CreatedAt) != PermissionWait {
		t.Fatalf("coder %+v, permission %+v", coder, p)
	}
	if code, err := m.Decide(p.ID, api.Decision{Decision: "allow"}); code != http.StatusNoContent || err != nil {
		t.Fatalf("decide: %d %v", code, err)
	}
	if code, _ := m.Decide(p.ID, api.Decision{Decision: "deny"}); code != http.StatusConflict {
		t.Fatalf("second decision: %d, want 409", code)
	}
	stepTo(m, 12*time.Second, 40*time.Second)
	s = claudeSession(t, m.Tree())
	if s.Nodes[0].State != api.Completed || s.Nodes[0].EndedAt == nil {
		t.Fatalf("parent %+v", s.Nodes[0])
	}
	want := "subagent_started:explore subagent_started:coder subagent_started:reviewer needs_you:coder permission_closed:coder subagent_done:explore needs_you:reviewer subagent_done:coder attention_cleared:reviewer subagent_done:reviewer task_done:main"
	if got := kinds(m.JournalAfter(0)); got != want {
		t.Fatalf("journal\n got %s\nwant %s", got, want)
	}
	evs := m.JournalAfter(0)
	for i, e := range evs {
		if e.Seq != int64(i+1) || e.SessionKey != s.Key || e.Folder != "checkout-api" {
			t.Fatalf("event %d: %+v", i, e)
		}
	}
	if done := evs[len(evs)-1]; done.CostUSD <= 0 || done.DurationMs <= 0 {
		t.Fatalf("task_done %+v", done)
	}
	if s.CostUSD <= s.Nodes[0].CostUSD {
		t.Fatalf("session cost %f must include subagents (parent %f)", s.CostUSD, s.Nodes[0].CostUSD)
	}
	// Completed → idle → a new run.
	stepTo(m, 40*time.Second, 75*time.Second)
	tr = m.Tree()
	if tr.Sessions[0].Key == s.Key || tr.Sessions[0].Nodes[0].State != api.Working {
		t.Fatalf("no new run: %+v", tr.Sessions[0].Session)
	}
}

func TestScenarioPermissionExpires(t *testing.T) {
	m := New(t0, 1)
	stepTo(m, 0, 12*time.Second)
	p := m.Tree().Permissions[0]
	stepTo(m, 12*time.Second, 12*time.Second+PermissionWait)
	if len(m.Tree().Permissions) != 0 {
		t.Fatal("still open after the wait")
	}
	evs := m.JournalAfter(0)
	last := evs[len(evs)-1]
	if last.Kind != api.JournalPermissionClosed || last.Reason != api.PermExpired || last.RequestID != p.ID {
		t.Fatalf("last event %+v", last)
	}
	if code, _ := m.Decide(p.ID, api.Decision{Decision: "allow"}); code != http.StatusConflict {
		t.Fatalf("late decision: %d", code)
	}
}

func TestSpeed(t *testing.T) {
	m := New(t0, 10)
	stepTo(m, 0, 1300*time.Millisecond) // 13 s of scenario
	if len(m.Tree().Permissions) != 1 {
		t.Fatal("speed 10 should have reached the permission request")
	}
}

func TestHTTP(t *testing.T) {
	m := New(t0, 1)
	stepTo(m, 0, 12*time.Second)
	srv := httptest.NewServer(m.Handler())
	defer srv.Close()

	var tr api.Tree
	resp, err := http.Get(srv.URL + "/desk/v1/tree")
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(resp.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&tr); err != nil || tr.Server.APIVersion != api.Version {
		t.Fatalf("tree: %v %+v", err, tr.Server)
	}
	resp.Body.Close()

	coder := claudeSession(t, tr).Nodes[2]
	resp, _ = http.Post(srv.URL+"/desk/v1/nodes/"+coder.ID+"/focus-target", "application/json", nil)
	var ft api.FocusTarget
	if json.NewDecoder(resp.Body).Decode(&ft) != nil || ft.Kind != "claude-desktop" {
		t.Fatalf("focus target %+v", ft)
	}
	resp.Body.Close()
	resp, _ = http.Post(srv.URL+"/desk/v1/nodes/"+coder.ID+"/text", "application/json", strings.NewReader(`{"text":"approva"}`))
	var tx api.TextResult
	if json.NewDecoder(resp.Body).Decode(&tx) != nil || tx.Status != "fallback" || tx.Fallback != "clipboard" {
		t.Fatalf("text %+v", tx)
	}
	resp.Body.Close()

	resp, _ = http.Post(srv.URL+"/desk/v1/permissions/"+tr.Permissions[0].ID, "application/json", strings.NewReader(`{"decision":"deny","message":"no"}`))
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("decision: %d", resp.StatusCode)
	}
	resp, _ = http.Post(srv.URL+"/desk/v1/permissions/nope", "application/json", strings.NewReader(`{"decision":"allow"}`))
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown request: %d", resp.StatusCode)
	}

	// SSE: the tree at once, then the journal after Last-Event-ID 3.
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/desk/v1/events", nil)
	req.Header.Set("Last-Event-ID", "3")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	var events, ids []string
	for sc.Scan() && len(events) < 3 {
		line := sc.Text()
		if v, ok := strings.CutPrefix(line, "event: "); ok {
			events = append(events, v)
		}
		if v, ok := strings.CutPrefix(line, "id: "); ok {
			ids = append(ids, v)
		}
	}
	if strings.Join(events, ",") != "tree,journal,journal" || strings.Join(ids, ",") != "4,5" {
		t.Fatalf("events %v ids %v", events, ids)
	}
}

// A question (AskUserQuestion) has no request id: answered in the tool, it
// closes with attention_cleared (1.2), never permission_closed.
func TestScenarioQuestion(t *testing.T) {
	m := New(t0, 1)
	stepTo(m, 0, 19*time.Second)
	tr := m.Tree()
	rev := claudeSession(t, tr).Nodes[3]
	if rev.Role != api.RoleReviewer || rev.State != api.NeedsAttention || rev.Attention == nil ||
		rev.Attention.Kind != "question" || rev.Attention.RequestID != "" {
		t.Fatalf("reviewer %+v", rev)
	}
	for _, p := range tr.Permissions {
		if p.NodeID == rev.ID {
			t.Fatalf("the question is a permission request: %+v", p)
		}
	}
	var asked api.JournalEvent
	for _, e := range m.JournalAfter(0) {
		if e.NodeID == rev.ID && e.Kind == api.JournalNeedsYou {
			asked = e
		}
	}
	if asked.Reason != "question" || asked.RequestID != "" || asked.Detail == "" {
		t.Fatalf("needs_you %+v", asked)
	}
	stepTo(m, 19*time.Second, 22*time.Second)
	rev = claudeSession(t, m.Tree()).Nodes[3]
	if rev.State != api.Working || rev.Attention != nil {
		t.Fatalf("after the answer: %+v", rev)
	}
	evs := m.JournalAfter(asked.Seq)
	var cleared []api.JournalEvent
	for _, e := range evs {
		if e.NodeID == rev.ID {
			cleared = append(cleared, e)
		}
	}
	if len(cleared) != 1 || cleared[0].Kind != api.JournalAttentionCleared || cleared[0].Reason != "question" ||
		cleared[0].RequestID != "" || cleared[0].Role != api.RoleReviewer {
		t.Fatalf("after the needs_you: %+v", cleared)
	}
}

func TestMockSilentRun(t *testing.T) {
	m := New(time.Now(), 1)
	if got := m.Tree().PendingRuns; got == nil || len(got) != 0 {
		t.Fatalf("pendingRuns without the option: %#v", got)
	}
	m.SilentRun = true
	p := m.Tree().PendingRuns
	if len(p) != 1 || p[0].Program != "claude" || p[0].Folder != "nuova-cartella" {
		t.Fatalf("silent run: %+v", p)
	}
	if age := m.Tree().Server.Time.Sub(p[0].Since); age != SilentFor {
		t.Fatalf("silent for %v, want %v", age, SilentFor)
	}
}

func TestMockAgents(t *testing.T) {
	m := New(time.Now(), 1)
	a := m.Tree().Server.Agents
	if len(a) != 2 || a[0].Harness != "claude" || !a[0].Found || a[1].Harness != "codex" || !a[1].Found {
		t.Fatalf("agents %+v", a)
	}
	m.NoCodex = true
	if a := m.Tree().Server.Agents; a[1].Found {
		t.Fatalf("codex found with NoCodex: %+v", a)
	}
}

func TestMockHooksInstall(t *testing.T) {
	m := New(time.Now(), 1)
	if got := m.Tree().Server.HooksClaude; got != "installed" {
		t.Fatalf("default hooks %q", got)
	}
	m.HooksMissing = true
	if got := m.Tree().Server.HooksClaude; got != "missing" {
		t.Fatalf("HooksMissing: %q", got)
	}
	if n := len(m.Tree().Sessions); n != 0 {
		t.Fatalf("%d sessions without hooks", n)
	}
	m.Step(m.simNow.Add(40 * time.Second))
	if n := len(m.Tree().Sessions); n != 0 {
		t.Fatalf("%d sessions after a while without hooks", n)
	}
	// A dry run shows the change and writes nothing.
	code, v := m.installHooks("claude", true, true)
	ch := v.(map[string]any)
	if code != 200 || ch["changed"] != true || ch["written"] != nil || m.Tree().Server.HooksClaude != "missing" {
		t.Fatalf("dry run: %d %+v", code, ch)
	}
	code, v = m.installHooks("claude", true, false)
	ch = v.(map[string]any)
	if code != 200 || ch["written"] != true || m.Tree().Server.HooksClaude != "installed" {
		t.Fatalf("install: %d %+v", code, ch)
	}
	hasClaude := false
	for _, st := range m.Tree().Sessions {
		hasClaude = hasClaude || st.Harness == "claude"
	}
	if !hasClaude {
		t.Fatal("no Claude session after the install")
	}
	// Installing again changes nothing; codex stays missing.
	_, v = m.installHooks("claude", true, false)
	if v.(map[string]any)["changed"] != false || m.Tree().Server.HooksCodex != "missing" {
		t.Fatalf("again: %+v codex %q", v, m.Tree().Server.HooksCodex)
	}
	if code, _ := m.installHooks("nope", true, false); code != 400 {
		t.Fatalf("unknown tool: %d", code)
	}
}

func TestMockHistory(t *testing.T) {
	now := time.Now()
	m := New(now, 8)
	for i := 0; i < 400; i++ {
		m.Step(now.Add(time.Duration(i) * time.Second))
	}
	h := m.History(api.HistoryQuery{})
	if !h.StartedAt.Equal(now) || h.Total == 0 || len(h.Events) == 0 {
		t.Fatalf("history after a scenario: %+v", h)
	}
	for i := 1; i < len(h.Events); i++ {
		if h.Events[i].Seq <= h.Events[i-1].Seq {
			t.Fatal("events are not oldest first")
		}
	}
	only := m.History(api.HistoryQuery{Kinds: []string{api.JournalNeedsYou}})
	for _, e := range only.Events {
		if e.Kind != api.JournalNeedsYou {
			t.Fatalf("kind filter let %s through", e.Kind)
		}
	}
	if one := m.History(api.HistoryQuery{Limit: 1}); len(one.Events) != 1 || one.Total != h.Total {
		t.Fatalf("limit: %d events of %d", len(one.Events), one.Total)
	}
}

func TestMockChoiceFollowsTheDaemonsRules(t *testing.T) {
	m := New(time.Now(), 8)
	now := time.Now()
	var cli *api.SessionTree
	var node *api.Node
	m.mu.Lock()
	for _, st := range m.sessions {
		if st.Surface == api.SurfaceCLI {
			cli, node = st, &st.Nodes[0]
		}
	}
	if cli == nil {
		m.mu.Unlock()
		t.Skip("the scenario has no CLI session")
	}
	setState(node, api.NeedsAttention, now)
	node.Attention = &api.Attention{Kind: "question", Title: "quale?", Detail: "uno\ndue"}
	id := node.ID
	m.mu.Unlock()

	if r := m.Choose(id, api.ChoiceRequest{Question: "quale?", Detail: "uno\ndue", Option: 2}); r.Status != "sent" {
		t.Fatalf("right question, option 2 of 2: %+v", r)
	}
	for name, c := range map[string]api.ChoiceRequest{
		"another question": {Question: "altra?", Detail: "uno\ndue", Option: 1},
		"other options":    {Question: "quale?", Detail: "due\nuno", Option: 1},
		"option past list": {Question: "quale?", Detail: "uno\ndue", Option: 3},
		"option zero":      {Question: "quale?", Detail: "uno\ndue", Option: 0},
	} {
		if r := m.Choose(id, c); r.Status != "not_sent" || r.Reason == "" {
			t.Fatalf("%s: %+v", name, r)
		}
	}
	if r := m.Choose("claude:nope/x", api.ChoiceRequest{Question: "quale?", Option: 1}); r.Status != "not_sent" {
		t.Fatalf("unknown node: %+v", r)
	}
	if r := m.Choose(id, api.ChoiceRequest{Question: "quale?", Detail: "uno\ndue", Text: "tre"}); r.Status != "not_sent" {
		t.Fatalf("a second answer to the same question: %+v", r)
	}
	q := New(time.Now(), 1)
	q.AddQuestion()
	var open string
	for _, st := range q.Tree().Sessions {
		if st.Key == "claude:mock-question" && st.Capabilities.ChooseText {
			open = st.RootID
		}
	}
	if r := q.Choose(open, api.ChoiceRequest{Question: "quale colore preferisci?",
		Detail: "Rosso — il colore caldo del marchio\nBlu — più calmo, come i collegamenti", Text: "verde"}); r.Status != "sent" {
		t.Fatalf("own words: %+v", r)
	}
}

// The scenario has a session with a tried Claude Code version and one without.
func TestMockVersions(t *testing.T) {
	m := New(time.Now(), 1)
	m.AddQuestion()
	got := map[string]string{}
	for _, st := range m.Tree().Sessions {
		if st.Harness == api.HarnessClaude {
			got[st.AgentVersion] = st.VersionTested
		}
	}
	if got[TestedVersion] != "yes" || got[UntestedVersion] != "no" {
		t.Fatalf("versions %v", got)
	}
	srv := m.Tree().Server
	if srv.ClaudeTested == "" || srv.Agents[0].Version != TestedVersion || srv.Agents[0].VersionTested != "yes" || srv.Agents[1].Version != "" {
		t.Fatalf("server %+v", srv)
	}
	m.ClaudeVersion = UntestedVersion
	if a := m.Tree().Server.Agents[0]; a.VersionTested != "no" {
		t.Fatalf("%+v", a)
	}
}

// The editor's plugin can be copied to, not sent to (1.12).
func TestCapabilitiesOfAnEditorSession(t *testing.T) {
	c := capabilitiesOf(api.Session{Harness: api.HarnessClaude, Surface: api.SurfaceEditor})
	if c.Send || c.Choose || c.SendBlock != api.BlockNotRun || !c.Copy {
		t.Errorf("capabilities %+v", c)
	}
}

// AddEdit's request carries the change to read, and can be answered (1.14).
func TestMockEdit(t *testing.T) {
	now := time.Now()
	m := New(now, 1)
	m.AddEdit()
	m.Step(now.Add(5 * time.Second))
	p := m.Tree().Permissions
	if len(p) != 1 || p[0].Change == nil || p[0].Change.Added != 3 || p[0].Change.Removed != 2 {
		t.Fatalf("%+v", p)
	}
	if code, err := m.Decide(p[0].ID, api.Decision{Decision: "allow"}); err != nil || len(m.Tree().Permissions) != 0 {
		t.Fatalf("%d %v", code, err)
	}
}

// AddLoop's session shows the hint at once, counts up, drops it after an edit
// and never needs the person (1.13).
func TestMockLoop(t *testing.T) {
	now := time.Now()
	m := New(now, 1)
	m.AddLoop()
	var got []int
	for i := range loopMax + 2 {
		m.Step(now.Add(time.Duration(i) * loopStep))
		n := m.Tree().Sessions[0].Nodes[0]
		if n.ID != loopKey || n.State != api.Working || n.Attention != nil {
			t.Fatalf("step %d: %+v", i, n)
		}
		f := 0
		if n.Repeat != nil {
			f = n.Repeat.Failures
		}
		got = append(got, f)
	}
	if want := []int{3, 4, 5, 6, 7, 8, 0, 0, 0, 0}; !slices.Equal(got, want) {
		t.Errorf("failures %v, want %v", got, want)
	}
	for _, e := range m.JournalAfter(0) {
		if e.SessionKey == loopKey {
			t.Errorf("the loop was journaled: %+v", e)
		}
	}
}

func TestBrokenHooks(t *testing.T) {
	for _, kind := range BrokenHooksKinds {
		m := New(time.Unix(1700000000, 0), 1)
		m.BrokenHooks = kind
		before := m.diagnosis().Hooks[0]
		if before.Status == "installed" || before.Repairable == (kind == "unreadable") {
			t.Errorf("%s: %+v", kind, before)
		}
		code, _ := m.installHooks("claude", true, false)
		after := m.diagnosis().Hooks[0]
		if fixed := kind == "partial" || kind == "moved"; fixed != (code == 200) || fixed != (after.Status == "installed") {
			t.Errorf("%s: repair %d, then %+v", kind, code, after)
		}
	}
	if h := New(time.Unix(1700000000, 0), 1).diagnosis().Hooks[0]; h.Status != "installed" || h.Repairable {
		t.Errorf("healthy: %+v", h)
	}
}

// AddClosedError's session is closed, takes nothing, and gives its reason
// until it is read; the history keeps it (1.16).
func TestMockClosedError(t *testing.T) {
	m := New(time.Now(), 1)
	m.AddClosedError()
	find := func() api.SessionTree {
		for _, s := range m.Tree().Sessions {
			if s.Ended {
				return s
			}
		}
		t.Fatal("no closed session")
		return api.SessionTree{}
	}
	s := find()
	if n := s.Nodes[0]; n.Attention == nil || n.Attention.Kind != "error" || n.State != api.Completed || s.Capabilities.Send || s.Capabilities.SendBlock != api.BlockEnded {
		t.Fatalf("%+v", s)
	}
	srv := httptest.NewServer(m.Handler())
	defer srv.Close()
	res, err := http.Post(srv.URL+"/desk/v1/nodes/"+s.Key+"/seen", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNoContent || find().Nodes[0].Attention != nil {
		t.Errorf("%d: still unread", res.StatusCode)
	}
	if h := m.History(api.HistoryQuery{Session: s.Key}); len(h.Events) != 2 {
		t.Errorf("%+v", h.Events)
	}
}
