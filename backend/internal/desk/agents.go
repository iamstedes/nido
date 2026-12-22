package desk

// Which tools are on this computer (Tree.Server.Agents, contract 1.4): the
// app shows what Claude Code and Codex can do before a session exists.

import (
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/agentpath"
	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// agentsEvery is how long an answer is kept: the tree is built often, the
// disk is asked once in a while.
const agentsEvery = 10 * time.Second

// agentCommands are the tools, in the order the app lists them.
var agentCommands = []struct{ harness, command string }{
	{api.HarnessClaude, "claude"},
	{api.HarnessCodex, "codex"},
}

// agents is Server.Agents. The caller holds d.mu.
func (d *Desk) agents() []api.AgentInfo {
	now := d.now()
	if d.found != nil && now.Sub(d.foundAt) < agentsEvery {
		return append([]api.AgentInfo(nil), d.found...)
	}
	which := d.which
	if which == nil {
		which = agentFound
	}
	out := make([]api.AgentInfo, 0, len(agentCommands))
	for _, a := range agentCommands {
		info := api.AgentInfo{Harness: a.harness, Found: which(a.command)}
		if a.harness == api.HarnessClaude {
			if !info.Found {
				d.claudeVer, d.verAsked = "", false // asked again when it comes back
			} else if d.claudeVer != "" {
				info.Version, info.VersionTested = d.claudeVer, VersionTested(d.claudeVer)
			}
		}
		out = append(out, info)
	}
	// A change is news for the connected apps: the tree is pushed only when dirty.
	if d.found != nil && !sameAgents(d.found, out) {
		d.dirty = true
	}
	d.found, d.foundAt = out, now
	return append([]api.AgentInfo(nil), out...)
}

// refreshAgents asks again once the cached answer is old, so that installing
// a tool while the app is open shows up without a reconnect: Run calls it every
// second, the disk is touched once per agentsEvery.
func (d *Desk) refreshAgents() {
	d.mu.Lock()
	d.agents()
	need := !d.verAsked && len(d.found) > 0 && d.found[0].Found
	d.mu.Unlock()
	if !need {
		return
	}
	// `claude --version` runs outside mu: it may take a moment.
	ask := d.askVersion
	if ask == nil {
		ask = func() string { return runVersion("claude") }
	}
	v := ask()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.claudeVer, d.verAsked = v, true
	d.foundAt = time.Time{} // rebuilt with the version; the change is pushed
	d.agents()
}

func sameAgents(a, b []api.AgentInfo) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// agentFound reports whether command can be run: on the PATH, or in a folder
// where these tools usually go (internal/desk/agentpath, shared with
// `agentctl run`, so what is reported found is what it can start).
func agentFound(command string) bool {
	_, ok := agentpath.Find(command)
	return ok
}
