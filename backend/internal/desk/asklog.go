package desk

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
)

// logTail is how much of a transcript's end is searched for an open question.
const logTail = 4 << 20

// questionInLog looks for the AskUserQuestion call id in a Claude Code transcript: asked when the
// call is there, closed when it has its result. A question the person closes with Esc in the
// terminal gets a result (an error) and fires no hook, so this is the only place that says so.
// An unreadable log, or no id, is neither.
func questionInLog(path, id string) (asked, closed bool) {
	if path == "" || id == "" {
		return false, false
	}
	f, err := os.Open(path)
	if err != nil {
		return false, false
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > logTail {
		if _, err := f.Seek(-logTail, io.SeekEnd); err != nil {
			return false, false
		}
	}
	b, err := io.ReadAll(f)
	if err != nil {
		return false, false
	}
	for _, line := range bytes.Split(b, []byte("\n")) {
		if !bytes.Contains(line, []byte(id)) {
			continue
		}
		var e struct {
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		var blocks []struct {
			Type      string `json:"type"`
			ID        string `json:"id"`
			ToolUseID string `json:"tool_use_id"`
		}
		if json.Unmarshal(line, &e) != nil || json.Unmarshal(e.Message.Content, &blocks) != nil {
			continue
		}
		for _, x := range blocks {
			switch {
			case x.Type == "tool_use" && x.ID == id:
				asked = true
			case x.Type == "tool_result" && x.ToolUseID == id:
				closed = true
			}
		}
	}
	return asked, closed
}
