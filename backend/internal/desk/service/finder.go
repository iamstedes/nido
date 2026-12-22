package service

import (
	"context"
	"encoding/json"
	"os/exec"
	"sync"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/agentpath"
	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/inbox"
	"github.com/iamstedes/nido/backend/internal/desk/procs"
)

// finder finds the process of a session whose hooks didn't name it: in Claude
// Code's session files, else by asking `claude agents --json`
// (docs/phase0/report.md).
type finder struct {
	open func() []inbox.Open
	ask  func() map[string]int // session id -> pid

	mu    sync.Mutex
	asked time.Time
	pids  map[string]int
}

// askAgain is how long an answer of Claude Code's is good for: each one starts
// a program.
const askAgain = 3 * time.Second

// SessionPID is the session's process, 0 when unknown.
func (f *finder) SessionPID(harness, sessionID string) int {
	if harness != api.HarnessClaude {
		return 0
	}
	for _, o := range f.open() {
		if o.ID == sessionID {
			return o.PID
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.asked.IsZero() || time.Since(f.asked) >= askAgain {
		f.pids, f.asked = f.ask(), time.Now()
	}
	return f.pids[sessionID]
}

// ClaudeHook and DeckID are for a service that keeps sessions of its own.
func (*finder) ClaudeHook([]byte) string     { return "" }
func (*finder) DeckID(string, string) string { return "" }

func askClaude() map[string]int {
	claude, ok := agentpath.Find("claude")
	if !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, claude, "agents", "--json")
	procs.Quiet(cmd)
	cmd.WaitDelay = time.Second // what a launcher started may keep the output open
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	return parseAgents(out)
}

func parseAgents(out []byte) map[string]int {
	var list []struct {
		PID     int    `json:"pid"`
		Session string `json:"sessionId"`
	}
	if json.Unmarshal(out, &list) != nil {
		return nil
	}
	pids := map[string]int{}
	for _, a := range list {
		if a.PID > 0 && a.Session != "" {
			pids[a.Session] = a.PID
		}
	}
	return pids
}
