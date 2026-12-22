// Package codexlog reads what a Codex session used from its rollout, the file
// of JSON lines Codex keeps for each session. The format isn't documented:
// only the two lines described in Reader are read, any other is skipped.
package codexlog

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"

	"github.com/iamstedes/nido/backend/internal/desk/rates"
)

// Reader follows one rollout. Each Read takes only what was written since the
// one before.
//
// A "turn_context" line names the model. An "event_msg" of type "token_count"
// holds the session's total so far, so the last one is the answer; its input
// includes the cached part.
type Reader struct {
	Path  string
	Model string
	Used  rates.Tokens

	offset int64
}

// Read takes what was added to the file; false when there was nothing.
func (r *Reader) Read() bool {
	f, err := os.Open(r.Path)
	if err != nil {
		return false
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	if fi.Size() < r.offset { // written again from the start
		*r = Reader{Path: r.Path}
	}
	if _, err := f.Seek(r.offset, io.SeekStart); err != nil {
		return false
	}
	before := r.offset
	for in := bufio.NewReaderSize(f, 64<<10); ; {
		line, err := in.ReadBytes('\n')
		if err != nil { // the end, or a line still being written
			return r.offset > before
		}
		r.offset += int64(len(line))
		if bytes.Contains(line, []byte(`"turn_context"`)) || bytes.Contains(line, []byte(`"token_count"`)) {
			r.take(line)
		}
	}
}

func (r *Reader) take(line []byte) {
	var l struct {
		Type    string `json:"type"`
		Payload struct {
			Type  string `json:"type"`
			Model string `json:"model"`
			Info  struct {
				Total map[string]int64 `json:"total_token_usage"`
			} `json:"info"`
		} `json:"payload"`
	}
	if json.Unmarshal(line, &l) != nil {
		return
	}
	switch p := l.Payload; {
	case l.Type == "turn_context" && p.Model != "":
		r.Model = p.Model
	case l.Type == "event_msg" && p.Type == "token_count" && p.Info.Total != nil:
		cached := p.Info.Total["cached_input_tokens"]
		r.Used = rates.Tokens{
			Input:     max(p.Info.Total["input_tokens"]-cached, 0),
			CacheRead: cached,
			Output:    p.Info.Total["output_tokens"],
		}
	}
}
