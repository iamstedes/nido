// Package change says what a file tool's call would do to its file, as a
// short diff: the person reads it before allowing the call.
package change

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/secrets"
)

const (
	around   = 2       // unchanged lines shown on each side of a change
	maxLines = 200     // lines shown
	maxText  = 12000   // characters shown, all lines together
	maxLine  = 400     // characters of one line
	maxFile  = 1 << 20 // a larger file on disk is not compared
	maxCells = 1 << 20 // the comparison's table; beyond it all is removed, then added
)

// Of reads a call's input; nil when the tool changes no file, or the input
// isn't one this package knows. For a Write it reads the file on disk.
func Of(tool string, raw json.RawMessage) *api.Change {
	var in struct {
		File    string  `json:"file_path"`
		Old     *string `json:"old_string"`
		New     *string `json:"new_string"`
		All     bool    `json:"replace_all"`
		Content *string `json:"content"`
		Source  *string `json:"new_source"`
		Mode    string  `json:"edit_mode"`
	}
	switch tool {
	case "Edit", "Write", "NotebookEdit":
	default:
		return nil
	}
	if json.Unmarshal(raw, &in) != nil {
		return nil
	}
	switch {
	case tool == "Edit" && in.Old != nil && in.New != nil:
		kind := api.ChangeEdit
		if in.All {
			kind = api.ChangeEditAll
		}
		return diff(kind, *in.Old, *in.New)
	case tool == "Write" && in.Content != nil:
		kind, old := onDisk(in.File)
		return diff(kind, old, *in.Content)
	case tool == "NotebookEdit" && in.Source != nil && in.Mode != "delete":
		return diff(api.ChangeCell, "", *in.Source)
	}
	return nil
}

// onDisk is the file a Write would replace. Only a plain local text file is
// read; a network path isn't even looked at, since on Windows that alone
// signs in to the other computer.
func onDisk(path string) (kind, text string) {
	if !filepath.IsAbs(path) || network(path) {
		return api.ChangeWrite, ""
	}
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return api.ChangeCreate, ""
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxFile {
		return api.ChangeWrite, ""
	}
	f, err := os.Open(path)
	if err != nil {
		return api.ChangeWrite, ""
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil || len(b) > maxFile || !utf8.Valid(b) || strings.ContainsRune(string(b), 0) {
		return api.ChangeWrite, ""
	}
	return api.ChangeOverwrite, string(b)
}

// network says whether Windows could take path to another computer. It reads
// both slashes alike, also mixed, and "\??\" can stand before such a path.
func network(path string) bool {
	path = strings.ReplaceAll(path, `\`, "/")
	return strings.HasPrefix(path, "//") || strings.HasPrefix(path, "/??/")
}

// split is a text's lines as compared (the line's own end left out: a file
// of Windows and the tool's text differ there on every line) and as shown.
func split(s string) (raw, shown []string) {
	if s == "" {
		return nil, nil
	}
	s = strings.TrimSuffix(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	return strings.Split(s, "\n"), secrets.Lines(s)
}

func diff(kind, old, text string) *api.Change {
	a, aShown := split(old)
	b, bShown := split(text)
	c := &api.Change{Kind: kind, Lines: []api.ChangeLine{}}
	ops := compare(a, b)
	near := make([]bool, len(ops)) // a change, or close to one
	for i, op := range ops {
		if op == api.LineSame {
			continue
		}
		for j := max(0, i-around); j <= min(len(ops)-1, i+around); j++ {
			near[j] = true
		}
	}
	i, j, size := 0, 0, 0
	for k, op := range ops {
		var line string
		switch op {
		case api.LineSame:
			line, i, j = bShown[j], i+1, j+1
		case api.LineRemove:
			line, i, c.Removed = aShown[i], i+1, c.Removed+1
		case api.LineAdd:
			line, j, c.Added = bShown[j], j+1, c.Added+1
		}
		if !near[k] {
			if n := len(c.Lines); n == 0 || c.Lines[n-1].Op != api.LineGap {
				c.Lines = append(c.Lines, api.ChangeLine{Op: api.LineGap})
			}
			continue
		}
		line, cut := show(line)
		size += utf8.RuneCountInString(line)
		full := len(c.Lines) >= maxLines || size > maxText
		if op != api.LineSame && (full || cut) {
			c.Hidden++
		}
		if !full {
			c.Lines = append(c.Lines, api.ChangeLine{Op: op, Text: line})
		} else {
			size = maxText + 1 // nothing after the first line left out
		}
	}
	return c
}

// show makes a line safe to read: characters that hide or reorder text are
// spelled out, and a very long line is cut.
func show(s string) (line string, cut bool) {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n == maxLine {
			b.WriteString("…")
			return b.String(), true
		}
		n++
		if r != '\t' && (unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == '\u200b' || r == '\ufeff') {
			fmt.Fprintf(&b, "<U+%04X>", r)
			continue
		}
		b.WriteRune(r)
	}
	return b.String(), false
}

// compare is the lines of a and b in order, each one same, remove or add:
// a longest common subsequence, removed lines before added ones.
func compare(a, b []string) []string {
	var ops, tail []string
	for len(a) > 0 && len(b) > 0 && a[0] == b[0] {
		ops, a, b = append(ops, api.LineSame), a[1:], b[1:]
	}
	for len(a) > 0 && len(b) > 0 && a[len(a)-1] == b[len(b)-1] {
		tail, a, b = append(tail, api.LineSame), a[:len(a)-1], b[:len(b)-1]
	}
	i, j := 0, 0
	if w := len(b) + 1; (len(a)+1)*w <= maxCells {
		common := make([]int32, (len(a)+1)*w) // of a[i:] and b[j:]
		for i := len(a) - 1; i >= 0; i-- {
			for j := len(b) - 1; j >= 0; j-- {
				if a[i] == b[j] {
					common[i*w+j] = common[(i+1)*w+j+1] + 1
				} else {
					common[i*w+j] = max(common[(i+1)*w+j], common[i*w+j+1])
				}
			}
		}
		for i < len(a) && j < len(b) {
			switch {
			case a[i] == b[j]:
				ops, i, j = append(ops, api.LineSame), i+1, j+1
			case common[(i+1)*w+j] >= common[i*w+j+1]:
				ops, i = append(ops, api.LineRemove), i+1
			default:
				ops, j = append(ops, api.LineAdd), j+1
			}
		}
	}
	for ; i < len(a); i++ {
		ops = append(ops, api.LineRemove)
	}
	for ; j < len(b); j++ {
		ops = append(ops, api.LineAdd)
	}
	return append(ops, tail...)
}
