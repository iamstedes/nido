package claudelog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/rates"
)

func write(t *testing.T, path string, lines ...string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, l := range lines {
		if _, err := f.WriteString(l); err != nil {
			t.Fatal(err)
		}
	}
}

func reply(id, model, usage string) string {
	return fmt.Sprintf(`{"type":"assistant","version":"2.1.346","message":{"id":%q,"model":%q,"usage":{%s},"content":[]}}`+"\n", id, model, usage)
}

func TestReader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	r := &Reader{Path: path}
	if r.Read() {
		t.Error("read a file that isn't there")
	}
	opus := rates.Tariff{Model: "claude-opus-5-5"}
	write(t, path, `{"type":"user","message":{"content":"ciao"}}`+"\n", "not json\n",
		reply("m1", opus.Model, `"input_tokens":1,"output_tokens":2`),
		// the same message again, with its final count: not a second one
		reply("m1", opus.Model, `"input_tokens":1,"output_tokens":20,"cache_read_input_tokens":3,"cache_creation_input_tokens":10,"cache_creation":{"ephemeral_1h_input_tokens":4}`),
		reply("e", "<synthetic>", `"output_tokens":99`))
	if !r.Read() || r.Read() {
		t.Error("first read, or a second one with nothing new")
	}
	want := rates.Tokens{Input: 1, Output: 20, CacheRead: 3, Write5m: 6, Write1h: 4}
	if len(r.Used) != 1 || r.Used[opus] != want || r.Model != opus.Model || r.Version != "2.1.346" {
		t.Errorf("%+v", r)
	}

	// a line still being written counts once it is whole
	next := reply("m2", opus.Model, `"output_tokens":5`)
	write(t, path, next[:40])
	r.Read()
	if r.Used[opus].Output != 20 {
		t.Errorf("half a line counted: %+v", r.Used)
	}
	write(t, path, next[40:], reply("m3", "claude-haiku-5-5", `"input_tokens":100001,"output_tokens":7,"speed":"fast"`))
	r.Read()
	if r.Used[opus].Output != 25 || r.Used[rates.Tariff{Model: "claude-haiku-5-5", Long: true, Fast: true}].Output != 7 {
		t.Errorf("%+v", r.Used)
	}

	if r.Title() != "" {
		t.Errorf("title %q", r.Title())
	}
	write(t, path, `{"type":"custom-title","customTitle":"Mio"}`+"\n", `{"type":"ai-title","aiTitle":"Suo"}`+"\n")
	if r.Read(); r.Title() != "Mio" {
		t.Errorf("title %q", r.Title())
	}

	// the file starts over
	if err := os.WriteFile(path, []byte(reply("n", opus.Model, `"output_tokens":1`)), 0o600); err != nil {
		t.Fatal(err)
	}
	if r.Read(); r.Used[opus].Output != 1 || r.Title() != "" {
		t.Errorf("started over: %+v", r)
	}
}

func TestReadTurn(t *testing.T) {
	at := time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)
	line := func(kind, extra, content string) string {
		at = at.Add(time.Second)
		return fmt.Sprintf(`{"type":%q,"timestamp":%q,"message":{%s"content":%s}}`+"\n", kind, at.Format(time.RFC3339Nano), extra, content)
	}
	prompt := func() string { return line("user", "", `"fai i test"`) }
	call := func() string {
		return line("assistant", `"stop_reason":"tool_use",`, `[{"type":"tool_use","id":"t1","name":"Bash"}]`)
	}
	result := func() string { return line("user", "", `[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]`) }
	says := func(stop string) string {
		return line("assistant", stop, `[{"type":"text","text":"ok"}]`)
	}
	end := `"stop_reason":"end_turn",`
	for name, c := range map[string]struct {
		lines        []string
		over, inTool bool
	}{
		"empty":           {},
		"prompt":          {lines: []string{prompt()}},
		"text, more":      {lines: []string{prompt(), says("")}},
		"answered":        {lines: []string{prompt(), says(end)}, over: true},
		"cut at the max":  {lines: []string{prompt(), says(`"stop_reason":"max_tokens",`)}},
		"in a tool":       {lines: []string{prompt(), call()}, inTool: true},
		"after the tool":  {lines: []string{prompt(), call(), result()}},
		"next prompt":     {lines: []string{prompt(), says(end), prompt()}},
		"interrupted":     {lines: []string{prompt(), line("user", "", `"[Request interrupted by user]"`)}, over: true},
		"in a tool, Esc":  {lines: []string{prompt(), call(), line("user", "", `[{"type":"text","text":"[Request interrupted by user for tool use]"}]`)}, over: true},
		"then other rows": {lines: []string{prompt(), says(end), line("system", "", `""`), `{"type":"user","isSidechain":true,"message":{"content":"x"}}` + "\n", `{"type":"user","isMeta":true,"message":{"content":"x"}}` + "\n"}, over: true},
	} {
		path := filepath.Join(t.TempDir(), "s.jsonl")
		write(t, path, append([]string{""}, c.lines...)...)
		got, ok := ReadTurn(path)
		if !ok || got.Over != c.over || got.InTool != c.inTool || got.At.IsZero() != (len(c.lines) == 0) {
			t.Errorf("%s: %v %+v", name, ok, got)
		}
	}
	if _, ok := ReadTurn(filepath.Join(t.TempDir(), "no")); ok {
		t.Error("read a file that isn't there")
	}
	// only the end of a long file is read
	path := filepath.Join(t.TempDir(), "long.jsonl")
	write(t, path, line("user", "", `"`+strings.Repeat("x", turnTail)+`"`), says(end))
	if got, ok := ReadTurn(path); !ok || !got.Over {
		t.Errorf("long: %v %+v", ok, got)
	}
}

func TestReadAbout(t *testing.T) {
	user := func(text string) string { return fmt.Sprintf(`{"type":"user","message":{"content":%q}}`+"\n", text) }
	path := filepath.Join(t.TempDir(), "s.jsonl")
	if _, ok := ReadAbout(path); ok {
		t.Error("read a file that isn't there")
	}
	write(t, path, `{"type":"ai-title","aiTitle":"Suo"}`+"\n", user("primo"), user("secondo"), user("<command-name>/clear</command-name>"),
		user("[Request interrupted by user]"), `{"type":"user","isMeta":true,"message":{"content":"meta"}}`+"\n",
		`{"type":"user","message":{"content":[{"type":"tool_result","content":"x"}]}}`+"\n")
	if a, ok := ReadAbout(path); !ok || a != (About{Title: "Suo", Prompt: "secondo"}) {
		t.Errorf("%v %+v", ok, a)
	}
	// a title far from the end is still found, the prompt stays the latest
	write(t, path, `{"type":"system","x":"`+strings.Repeat("x", namesTail)+`"}`+"\n", user("terzo"))
	if a, _ := ReadAbout(path); a != (About{Title: "Suo", Prompt: "terzo"}) {
		t.Errorf("long: %+v", a)
	}
}
