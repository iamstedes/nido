package desk

import (
	"strings"
	"testing"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// The options of a question are one line each, in the tool's order: the app shows them with the
// numbers the tool's dialog uses, and a newline inside an option must not add a number.
func TestQuestionOptionsStayOneLineEach(t *testing.T) {
	d, _, unix, hook := startRunDesk(t)
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "sq", "SessionStart")))
	post(t, unix.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "sq", "UserPromptSubmit", "prompt", "vai")))
	post(t, hook.URL+"/desk/v1/hooks/claude", string(hookJSON(t, "sq", "PreToolUse", "tool_name", "AskUserQuestion",
		"tool_input", map[string]any{"questions": []any{map[string]any{"question": "Quale?", "options": []any{
			map[string]any{"label": "Test", "description": "Run unit tests\nSkip integration tests"},
			map[string]any{"label": "   ", "description": ""},
			map[string]any{"label": "Build\r\nall", "description": "  a   b  "},
		}}}})), TokenHeader, "tok-123")
	var detail string
	waitFor(t, func() bool {
		for _, s := range d.Tree().Sessions {
			if s.Key == "claude:sq" && s.Nodes[0].State == api.NeedsAttention && s.Nodes[0].Attention != nil {
				detail = s.Nodes[0].Attention.Detail
				return true
			}
		}
		return false
	})
	lines := strings.Split(detail, "\n")
	if len(lines) != 3 {
		t.Fatalf("3 options came as %d lines: %q", len(lines), detail)
	}
	want := []string{"Test — Run unit tests Skip integration tests", "(no text)", "Build all — a b"}
	for i, w := range want {
		if lines[i] != w {
			t.Errorf("option %d = %q, want %q", i+1, lines[i], w)
		}
	}
}
