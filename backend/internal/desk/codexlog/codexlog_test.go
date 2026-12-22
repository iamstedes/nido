package codexlog

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/iamstedes/nido/backend/internal/desk/rates"
)

func TestReader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rollout.jsonl")
	r := &Reader{Path: path}
	if r.Read() {
		t.Error("read a file that isn't there")
	}
	text := `{"type":"turn_context","payload":{"model":"gpt-5.1-codex"}}
{"type":"event_msg","payload":{"type":"token_count","info":null}}
{"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":30,"cached_input_tokens":10,"output_tokens":4}}}}
{"type":"response_item","payload":{"type":"message","text":"\"token_count\""}}
`
	total := `{"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":50,"cached_input_tokens":10,"output_tokens":9}}}}`
	step := func(content string, changed bool, want rates.Tokens) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := r.Read(); got != changed || r.Used != want || r.Model != "gpt-5.1-codex" {
			t.Errorf("%v %+v", got, r)
		}
	}
	first := rates.Tokens{Input: 20, CacheRead: 10, Output: 4}
	step(text, true, first)
	step(text+total, false, first) // no newline yet
	step(text+total+"\n", true, rates.Tokens{Input: 40, CacheRead: 10, Output: 9})
	step(text, true, first) // started over
}
