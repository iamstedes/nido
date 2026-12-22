package claudelog

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"time"
)

// Settle is how long a conversation must be quiet before its last line is
// believed: the hook that says the same may still be on its way.
const Settle = 30 * time.Second

// turnTail is how much of a file's end is read to see where the turn is.
const turnTail = 2 << 20

// Turn is where a session's latest turn stands.
type Turn struct {
	Over   bool      // Claude answered, or the person interrupted it
	InTool bool      // a tool call has no result yet
	At     time.Time // the time of the latest line
}

// ReadTurn reads it from the end of the session's own file; false when the
// file can't be read.
func ReadTurn(path string) (Turn, bool) {
	var t Turn
	open := map[string]bool{} // calls without a result, by id
	err := tail(path, turnTail, func(line []byte) {
		var l row
		if json.Unmarshal(line, &l) != nil || l.Sidechain {
			return
		}
		if l.At.After(t.At) {
			t.At = l.At
		}
		if l.Meta || l.Type != "user" && l.Type != "assistant" {
			return
		}
		blocks := l.Message.blocks()
		if l.Type == "assistant" {
			for _, b := range blocks {
				if b.Type == "tool_use" {
					open[b.ID] = true
				}
			}
			switch l.Message.StopReason {
			case "end_turn", "stop_sequence", "refusal":
				t.Over = true
				clear(open)
			default: // more to come: a tool, another block, a pause
				t.Over = false
			}
			return
		}
		t.Over = false
		for _, b := range blocks {
			switch {
			case b.Type == "tool_result":
				delete(open, b.ToolUseID)
			case b.Type == "text" && interrupted(b.Text):
				t.Over = true
				clear(open)
			}
		}
	})
	t.InTool = len(open) > 0
	return t, err == nil
}

// namesTail is how much of each end of a file is read for a session's name.
const namesTail = 4 << 20

// About is what a conversation says of itself.
type About struct {
	Title  string // the person's name for it, else Claude's
	Prompt string // the latest prompt the person typed
}

// ReadAbout reads the end of a session's file, and the start when the end
// holds no title; false when the file can't be read.
func ReadAbout(path string) (About, bool) {
	var custom, ai, prompt string
	take := func(line []byte) {
		isPrompt := bytes.Contains(line, []byte(`"user"`)) && !bytes.Contains(line, []byte(`"tool_result"`))
		if !isPrompt && !bytes.Contains(line, []byte(`Title"`)) {
			return
		}
		var l row
		if json.Unmarshal(line, &l) != nil {
			return
		}
		switch {
		case l.Type == "custom-title":
			custom = l.CustomTitle
		case l.Type == "ai-title":
			ai = l.AITitle
		case l.Type == "user" && !l.Sidechain && !l.Meta:
			if p := typed(l.Message); p != "" {
				prompt = p
			}
		}
	}
	if tail(path, namesTail, take) != nil {
		return About{}, false
	}
	if custom == "" && ai == "" {
		if fi, err := os.Stat(path); err == nil && fi.Size() > namesTail {
			latest := prompt
			head(path, namesTail, take)
			if latest != "" {
				prompt = latest
			}
		}
	}
	if custom == "" {
		custom = ai
	}
	return About{Title: custom, Prompt: prompt}, true
}

// head gives take the whole lines in the first n bytes.
func head(path string, n int64, take func([]byte)) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = eachLine(io.LimitReader(f, n), take)
}

// typed is the text of a prompt, "" for what Claude Code writes in the
// person's place: commands and their output, notes between tags, an interrupt.
func typed(m message) string {
	for _, b := range m.blocks() {
		text := strings.TrimSpace(b.Text)
		if b.Type == "text" && text != "" && text[0] != '<' && !interrupted(text) {
			return text
		}
	}
	return ""
}
