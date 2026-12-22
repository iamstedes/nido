package desk

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// subagentMeta is Claude Code's <session>/subagents/agent-<id>.meta.json (F6).
type subagentMeta struct {
	AgentType    string `json:"agentType"`
	Description  string `json:"description"`
	ToolUseID    string `json:"toolUseId"`
	SpawnDepth   int    `json:"spawnDepth"`
	RequestShape string `json:"requestShape"` // "background" for a background subagent
	Model        string `json:"model"`
}

// subagentDir is where a Claude session keeps its subagents' files: next
// to the main transcript, in a folder named after the session.
func subagentDir(mainTranscript, sessionID string) string {
	if mainTranscript == "" || sessionID == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(mainTranscript), sessionID, "subagents")
}

func subagentTranscript(mainTranscript, sessionID, agentID string) string {
	dir := subagentDir(mainTranscript, sessionID)
	if dir == "" || !safeID(agentID) {
		return ""
	}
	return filepath.Join(dir, "agent-"+agentID+".jsonl")
}

// readMeta reads a subagent's meta.json; zero when it isn't there (yet).
func readMeta(mainTranscript, sessionID, agentID string) subagentMeta {
	var m subagentMeta
	t := subagentTranscript(mainTranscript, sessionID, agentID)
	if t == "" {
		return m
	}
	b, err := os.ReadFile(strings.TrimSuffix(t, ".jsonl") + ".meta.json")
	if err != nil || len(b) > 1<<20 {
		return m
	}
	_ = json.Unmarshal(b, &m)
	return m
}

// safeID: an id that can go in a file name.
func safeID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// entrypointOf is the "entrypoint" of a Claude transcript ("cli",
// "claude-desktop", …), from its first lines; "" when none is there yet.
func entrypointOf(transcript string) string {
	f, err := os.Open(transcript)
	if err != nil {
		return ""
	}
	defer f.Close()
	buf := make([]byte, entrypointScan)
	n, _ := io.ReadFull(f, buf)
	_, rest, ok := strings.Cut(string(buf[:n]), `"entrypoint":"`)
	if !ok {
		return ""
	}
	v, _, ok := strings.Cut(rest, `"`)
	if !ok || len(v) > 64 {
		return ""
	}
	return v
}

// entrypointScan: how much of a transcript's head entrypointOf reads.
const entrypointScan = 256 << 10

// surfaceOfEntrypoint maps a transcript entrypoint to a surface.
func surfaceOfEntrypoint(e string) string {
	switch e {
	case "claude-desktop":
		return api.SurfaceDesktop
	case "cli":
		return api.SurfaceCLI
	case "claude-vscode": // the plugin, in VS Code and in editors built on it
		return api.SurfaceEditor
	}
	return api.SurfaceUnknown
}
