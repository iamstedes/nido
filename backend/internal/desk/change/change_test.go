package change

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

var sign = map[string]string{api.LineSame: " ", api.LineAdd: "+", api.LineRemove: "-", api.LineGap: "@"}

func text(c *api.Change) string {
	var l []string
	for _, x := range c.Lines {
		l = append(l, sign[x.Op]+x.Text)
	}
	return strings.Join(l, "\n")
}

func of(t *testing.T, tool string, in map[string]any) *api.Change {
	t.Helper()
	b, _ := json.Marshal(in)
	c := Of(tool, b)
	if c == nil {
		t.Fatalf("%s: no change", tool)
	}
	return c
}

func TestEdit(t *testing.T) {
	for _, c := range []struct{ name, old, new, want string }{
		{"one line", "a\nb\nc", "a\nB\nc", " a\n-b\n+B\n c"},
		{"far apart", "1\nx\n3\n4\n5\n6\n7\n8\ny\n0", "1\nX\n3\n4\n5\n6\n7\n8\nY\n0", " 1\n-x\n+X\n 3\n 4\n@\n 7\n 8\n-y\n+Y\n 0"},
		{"inserted", "a\nc", "a\nb\nc", " a\n+b\n c"},
		{"deleted", "a\nb\n", "", "-a\n-b"},
		{"nothing before", "", "a", "+a"},
		{"line ends alone", "a\r\nb\r\n", "a\nb\n", "@"},
		{"hidden text", "x", "a\u202eb\u200b\x1b[2J\tc", "-x\n+a<U+202E>b<U+200B><U+001B>[2J\tc"},
		// A changed secret still shows as a change.
		{"secret", "PASSWORD=hunter2", "PASSWORD=hunter3", "-PASSWORD=[redacted:secret]\n+PASSWORD=[redacted:secret]"},
		// A key over several lines doesn't shift what follows it.
		{"key", "k\n-----BEGIN PRIVATE KEY-----\nabc\n-----END PRIVATE KEY-----\nz", "k\n-----BEGIN PRIVATE KEY-----\nabc\n-----END PRIVATE KEY-----\nZ", "@\n \n \n-z\n+Z"},
	} {
		got := of(t, "Edit", map[string]any{"file_path": "/x", "old_string": c.old, "new_string": c.new})
		if text(got) != c.want || got.Kind != api.ChangeEdit || got.Hidden != 0 {
			t.Errorf("%s: %s, %d hidden\n%s\nwant\n%s", c.name, got.Kind, got.Hidden, text(got), c.want)
		}
	}
	if got := of(t, "Edit", map[string]any{"old_string": "a", "new_string": "b", "replace_all": true}); got.Kind != api.ChangeEditAll || got.Added != 1 || got.Removed != 1 {
		t.Errorf("everywhere: %+v", got)
	}
}

func TestWrite(t *testing.T) {
	dir := t.TempDir()
	file := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, c := range []struct{ name, path, kind, want string }{
		{"new file", filepath.Join(dir, "no"), api.ChangeCreate, "+a\n+b"},
		{"over another", file("old", "a\r\nc\r\n"), api.ChangeOverwrite, " a\n-c\n+b"},
		{"over an empty one", file("empty", ""), api.ChangeOverwrite, "+a\n+b"},
		{"binary", file("bin", "a\x00"), api.ChangeWrite, "+a\n+b"},
		{"too large", file("large", strings.Repeat("a", maxFile+1)), api.ChangeWrite, "+a\n+b"},
		{"a folder", dir, api.ChangeWrite, "+a\n+b"},
		{"relative", "old", api.ChangeWrite, "+a\n+b"},
		{"network", `\\server\share\a`, api.ChangeWrite, "+a\n+b"},
	} {
		got := of(t, "Write", map[string]any{"file_path": c.path, "content": "a\nb\n"})
		if got.Kind != c.kind || text(got) != c.want {
			t.Errorf("%s: %s\n%s", c.name, got.Kind, text(got))
		}
	}
}

// Only this computer's files are looked at, however the path is written.
func TestNetwork(t *testing.T) {
	for path, want := range map[string]bool{
		`\\server\share\a`: true, `//server/share/a`: true, `/\server\share\a`: true, `\/server/share/a`: true,
		`\\?\UNC\server\share\a`: true, `\??\UNC\server\share\a`: true, `/??/UNC/server/share/a`: true,
		`C:\work\a`: false, `C:/work/a`: false, `/home/me/a`: false, `/home/me//a`: false,
	} {
		if got := network(path); got != want {
			t.Errorf("%s: %v", path, got)
		}
	}
}

// What isn't shown is counted: nobody should think they read it all.
func TestHidden(t *testing.T) {
	got := of(t, "Edit", map[string]any{"old_string": "", "new_string": strings.Repeat("x\n", 5000)})
	if len(got.Lines) != maxLines || got.Added != 5000 || got.Hidden != 5000-maxLines {
		t.Errorf("many lines: %d shown, %d added, %d hidden", len(got.Lines), got.Added, got.Hidden)
	}
	got = of(t, "Edit", map[string]any{"old_string": "", "new_string": strings.Repeat("x", maxLine+1)})
	if got.Hidden != 1 || !strings.HasSuffix(got.Lines[0].Text, "…") {
		t.Errorf("a long line: %d hidden", got.Hidden)
	}
	// Too much to compare: all out, all in.
	a, b := strings.Repeat("a\n", 1500), strings.Repeat("b\n", 1500)
	if got = of(t, "Edit", map[string]any{"old_string": a, "new_string": b}); got.Removed != 1500 || got.Added != 1500 {
		t.Errorf("large: -%d +%d", got.Removed, got.Added)
	}
}

func TestOthers(t *testing.T) {
	if got := of(t, "NotebookEdit", map[string]any{"new_source": "a"}); got.Kind != api.ChangeCell || text(got) != "+a" {
		t.Errorf("cell: %+v", got)
	}
	for _, c := range [][2]string{
		{"Bash", `{"command":"ls"}`}, {"Edit", `{}`}, {"Edit", `null`}, {"Edit", ``}, {"Write", `{"content":[1]}`},
		{"NotebookEdit", `{"new_source":"","edit_mode":"delete"}`}, {"mcp__x__Edit", `{"old_string":"a","new_string":"b"}`},
	} {
		if got := Of(c[0], json.RawMessage(c[1])); got != nil {
			t.Errorf("%s %s: %+v", c[0], c[1], got)
		}
	}
}
