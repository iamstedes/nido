package probe

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// ClaudeEvents are the Claude Code hook events the probe listens to: every
// one the deck may use (docs/PLAN.md, section 3.1).
var ClaudeEvents = []string{
	"SessionStart", "UserPromptSubmit", "PreToolUse", "PermissionRequest", "PermissionDenied",
	"PostToolUse", "PostToolUseFailure", "Notification", "SubagentStart", "SubagentStop",
	"Stop", "StopFailure", "PreCompact", "PostCompact", "SessionEnd",
}

// claudeToolEvents take a tool-name matcher; "*" matches every tool.
var claudeToolEvents = map[string]bool{
	"PreToolUse": true, "PermissionRequest": true, "PermissionDenied": true,
	"PostToolUse": true, "PostToolUseFailure": true,
}

// CodexEvents are every hook event Codex has (codex-rs/protocol hooks.rs),
// minus the model-request ones, which say nothing about agents.
var CodexEvents = []string{
	"SessionStart", "UserPromptSubmit", "PreToolUse", "PermissionRequest", "PostToolUse",
	"PreCompact", "PostCompact", "SubagentStart", "SubagentStop", "Stop", "Interrupt", "SessionEnd",
}

// permissionTimeout is the hook timeout for permission requests: past the
// probe's own hold, so the probe decides, not the tool's timer.
func permissionTimeout(hold time.Duration) int {
	return int(hold/time.Second) + 60
}

// ClaudeSettings is the "hooks" block for a Claude Code settings.json that
// sends every event to the probe at url. Merge it into a test profile by
// hand; the probe never writes it.
func ClaudeSettings(url string, hold time.Duration) ([]byte, error) {
	hooks := map[string]any{}
	for _, ev := range ClaudeEvents {
		timeout := 10
		if ev == "PermissionRequest" {
			timeout = permissionTimeout(hold)
		}
		group := map[string]any{"hooks": []map[string]any{{"type": "http", "url": url, "timeout": timeout}}}
		if claudeToolEvents[ev] {
			group["matcher"] = "*"
		}
		hooks[ev] = []any{group}
	}
	return json.MarshalIndent(map[string]any{"hooks": hooks}, "", "  ")
}

// CodexHooks is a whole hooks.json for Codex (CODEX_HOME/hooks.json) whose
// every event runs `<agentctl> hook-probe codex` with the given arguments.
// goos picks the quoting: Codex runs the command with cmd.exe /C on Windows
// and sh -lc elsewhere.
func CodexHooks(agentctl string, args []string, goos string, hold time.Duration) ([]byte, error) {
	cmd := quote(agentctl, goos) + " hook-probe codex"
	for _, a := range args {
		cmd += " " + quote(a, goos)
	}
	hooks := map[string]any{}
	for _, ev := range CodexEvents {
		timeout := 10
		if ev == "PermissionRequest" {
			timeout = permissionTimeout(hold)
		}
		hooks[ev] = []any{map[string]any{"hooks": []map[string]any{{"type": "command", "command": cmd, "timeout": timeout}}}}
	}
	return json.MarshalIndent(map[string]any{
		"description": "Nidō hook probe (phase 0): records every event, remove after testing",
		"hooks":       hooks,
	}, "", "  ")
}

// quote makes one argument safe for the shell Codex runs hooks with.
func quote(s, goos string) string {
	if goos == "windows" {
		if s != "" && !strings.ContainsAny(s, " \t\"&|<>^()%!") {
			return s
		}
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	if s != "" && !strings.ContainsAny(s, " \t\n'\"\\$`&|;<>()*?[]{}~#!") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// ProbeURL is the address Claude's http hooks post to.
func ProbeURL(addr string) string {
	return fmt.Sprintf("http://%s/hook/claude", addr)
}
