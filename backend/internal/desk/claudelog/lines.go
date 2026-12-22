// Package claudelog reads the conversations Claude Code keeps on disk: a file
// of JSON lines per session, and one per subagent. The format isn't
// documented. What is read here is what Nidō saw in real sessions
// (docs/phase0/report.md, docs/desk-backend.md); a line of another shape is
// skipped, never an error.
package claudelog

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"time"
)

// row is one line, in the fields read here.
type row struct {
	Type        string    `json:"type"`
	Subtype     string    `json:"subtype"`
	Sidechain   bool      `json:"isSidechain"` // a subagent's
	Meta        bool      `json:"isMeta"`      // put there by Claude Code, not typed
	At          time.Time `json:"timestamp"`
	Version     string    `json:"version"`
	AITitle     string    `json:"aiTitle"`
	CustomTitle string    `json:"customTitle"`
	Message     message   `json:"message"`
}

type message struct {
	ID         string          `json:"id"`
	Model      string          `json:"model"`
	StopReason string          `json:"stop_reason"`
	Usage      *usage          `json:"usage"`
	Content    json.RawMessage `json:"content"` // text, or a list of blocks
}

// usage is the API's (https://platform.claude.com/docs/en/api/messages).
type usage struct {
	Input      int64  `json:"input_tokens"`
	Output     int64  `json:"output_tokens"`
	CacheRead  int64  `json:"cache_read_input_tokens"`
	CacheWrite int64  `json:"cache_creation_input_tokens"`
	Speed      string `json:"speed"`
	ByAge      struct {
		Hour int64 `json:"ephemeral_1h_input_tokens"`
	} `json:"cache_creation"`
}

type block struct {
	Type      string `json:"type"`
	Text      string `json:"text"`
	ID        string `json:"id"`
	ToolUseID string `json:"tool_use_id"`
}

// blocks is a message's content; plain text is one text block.
func (m message) blocks() []block {
	var text string
	if json.Unmarshal(m.Content, &text) == nil {
		return []block{{Type: "text", Text: text}}
	}
	var list []block
	_ = json.Unmarshal(m.Content, &list)
	return list
}

// eachLine gives take every whole line of r and returns how many bytes they
// were. An unfinished last line is left for the next reading.
func eachLine(r io.Reader, take func([]byte)) (int64, error) {
	in := bufio.NewReaderSize(r, 256<<10)
	var done int64
	for {
		line, err := in.ReadBytes('\n')
		if errors.Is(err, io.EOF) {
			return done, nil
		}
		if err != nil {
			return done, err
		}
		done += int64(len(line))
		if line = bytes.TrimSpace(line); len(line) > 0 {
			take(line)
		}
	}
}

// tail gives take the lines in the last n bytes of the file, the last one
// too when it has no newline yet.
func tail(path string, n int64, take func([]byte)) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	from := max(fi.Size()-n, 0)
	b, err := io.ReadAll(io.NewSectionReader(f, from, fi.Size()-from))
	if err != nil {
		return err
	}
	if from > 0 { // the first line is cut
		_, b, _ = bytes.Cut(b, []byte("\n"))
	}
	for line := range bytes.SplitSeq(b, []byte("\n")) {
		if line = bytes.TrimSpace(line); len(line) > 0 {
			take(line)
		}
	}
	return nil
}

// interrupted: the line Claude Code writes when the person presses Esc.
func interrupted(text string) bool {
	return strings.HasPrefix(strings.TrimSpace(text), "[Request interrupted by user")
}
