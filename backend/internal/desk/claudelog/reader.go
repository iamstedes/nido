package claudelog

import (
	"bytes"
	"encoding/json"
	"io"
	"os"

	"github.com/iamstedes/nido/backend/internal/desk/rates"
)

// Reader adds up what a conversation used. Each Read takes only what was
// written since the one before.
type Reader struct {
	Path string

	Used    map[rates.Tariff]rates.Tokens
	Model   string // of the latest answer
	Version string // of the Claude Code that writes the file

	aiTitle, customTitle string

	offset int64
	// answers: what is counted for each message. Claude Code writes a line
	// per block of an answer, each with the usage so far: the last one counts.
	answers map[string]answer
}

type answer struct {
	of   rates.Tariff
	used rates.Tokens
}

// Title is the name the person gave the session, else Claude's own.
func (r *Reader) Title() string {
	if r.customTitle != "" {
		return r.customTitle
	}
	return r.aiTitle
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
	n, _ := eachLine(f, r.take)
	r.offset += n
	return n > 0
}

func (r *Reader) take(line []byte) {
	// Most of a long file is tool output, which holds nothing for us: don't
	// decode it.
	if !bytes.Contains(line, []byte(`"assistant"`)) && !bytes.Contains(line, []byte(`Title"`)) &&
		(r.Version != "" || !bytes.Contains(line, []byte(`"version"`))) {
		return
	}
	var l row
	if json.Unmarshal(line, &l) != nil {
		return
	}
	if l.Version != "" {
		r.Version = l.Version
	}
	switch l.Type {
	case "ai-title":
		r.aiTitle = l.AITitle
	case "custom-title":
		r.customTitle = l.CustomTitle
	case "assistant":
		r.answer(l)
	}
}

func (r *Reader) answer(l row) {
	m := l.Message
	if m.Model == "" || m.Model == "<synthetic>" { // written by Claude Code itself: an error, say
		return
	}
	r.Model = m.Model
	if m.Usage == nil {
		return
	}
	u := m.Usage
	used := rates.Tokens{Input: u.Input, Output: u.Output, CacheRead: u.CacheRead, Write1h: u.ByAge.Hour}
	used.Write5m = max(u.CacheWrite-used.Write1h, 0)
	now := answer{rates.Tariff{Model: m.Model, Long: used.Prompt() > rates.LongPrompt, Fast: u.Speed == "fast"}, used}

	if r.Used == nil {
		r.Used, r.answers = map[rates.Tariff]rates.Tokens{}, map[string]answer{}
	}
	if m.ID != "" {
		if old, ok := r.answers[m.ID]; ok {
			if left := r.Used[old.of].Minus(old.used); left == (rates.Tokens{}) {
				delete(r.Used, old.of)
			} else {
				r.Used[old.of] = left
			}
		}
		r.answers[m.ID] = now
	}
	r.Used[now.of] = r.Used[now.of].Plus(now.used)
}
