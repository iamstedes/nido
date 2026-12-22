package wording

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

const project = "/srv/work/shop-web"

func TestPermission(t *testing.T) {
	for _, c := range []struct {
		tool, input string
		want        Ask
	}{
		{"Bash", `{"command":"npm test\nnpm run lint","description":"x"}`, Ask{"run this command?", "npm test\nnpm run lint", "bash · " + project}},
		{"PowerShell", `{"command":"dir"}`, Ask{"run this command?", "dir", "powershell · " + project}},
		{"Write", `{"file_path":"/srv/work/shop-web/src/a.go","content":"x"}`, Ask{"write this file?", "src/a.go", "write · " + project}},
		{"Read", `{"file_path":"/etc/hosts"}`, Ask{"read this file?", "/etc/hosts", "read · " + project}},
		{"WebFetch", `{"url":"https://example.com/a","prompt":"x"}`, Ask{"open this page?", "https://example.com/a", "webfetch · " + project}},
		{"ExitPlanMode", `{"plan":"1. x\n2. y\n"}`, Ask{"go ahead with this plan?", "1. x\n2. y", "plan · " + project}},
		{"mcp__tracker__create_issue", `{"title":"x"}`, Ask{"use create_issue?", "", "mcp · tracker · " + project}},
		{"Weird", `null`, Ask{"allow Weird?", "", "weird · " + project}},
		{"Bash", `{"command":["ls","-la"]}`, Ask{"run this command?", "", "bash · " + project}},
	} {
		if got := Permission(c.tool, json.RawMessage(c.input), project); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.tool, got, c.want)
		}
	}
	if got := Permission("Bash", nil, "").Context; got != "bash" {
		t.Errorf("no folder: %q", got)
	}
}

func TestDoing(t *testing.T) {
	for _, c := range [][3]string{
		{"Bash", `{"command":"npm test\n  npm run lint"}`, "npm test npm run lint"},
		{"Edit", `{"file_path":"/srv/work/shop-web/a.go"}`, "a.go"},
		{"Agent", `{"description":"cerca i test","prompt":"long"}`, "cerca i test"},
		{"Grep", `{"pattern":"TODO","path":"src"}`, "TODO"},
		{"Weird", `{"a":1}`, ""},
	} {
		if got := Doing(c[0], json.RawMessage(c[1]), project); got != c[2] {
			t.Errorf("%s: %q, want %q", c[0], got, c[2])
		}
	}
	long := Doing("Bash", json.RawMessage(`{"command":"`+strings.Repeat("è", 500)+`"}`), project)
	if n := len([]rune(long)); n != 160 {
		t.Errorf("%d characters", n)
	}
}

func TestFirstQuestion(t *testing.T) {
	q, ok := FirstQuestion(json.RawMessage(`{"questions":[{"question":"Quale\n database?","options":[
		{"label":"Uno","description":"il\nprimo"},{"label":" ","description":""},{"label":"Due"},{"description":"solo testo"}]}]}`))
	want := []string{"Uno — il primo", "(no text)", "Due", "solo testo"}
	if !ok || q.Title != "quale database?" || q.Context != "question · 1 of 1" || !slices.Equal(q.Options, want) {
		t.Errorf("%v %+v", ok, q)
	}
	q, ok = FirstQuestion(json.RawMessage(`{"questions":[{"question":"API o CLI?","options":[{"label":"a"}]},{"question":"E poi?"}]}`))
	if !ok || q.Title != "API o CLI?" || q.Context != "question · 1 of 2" || len(q.Options) != 0 {
		t.Errorf("form: %v %+v", ok, q)
	}
	for _, s := range []string{``, `null`, `{}`, `{"questions":[]}`, `{"questions":[{"question":" "}]}`} {
		if q, ok := FirstQuestion(json.RawMessage(s)); ok {
			t.Errorf("%q: %+v", s, q)
		}
	}
}

func TestFolder(t *testing.T) {
	for _, c := range []struct {
		path, user string
		ignoreCase bool
		want       string
	}{
		{"/home/user/dev/app", "/home/user", false, "~/dev/app"},
		{"/home/user", "/home/user/", false, "~"},
		{"/home/user2/dev", "/home/user", false, "/home/user2/dev"},
		{`c:\Users\user\dev`, `C:\Users\user`, true, `~\dev`},
		{`c:\Users\user\dev`, `C:\Users\user`, false, `c:\Users\user\dev`},
		{"/srv/x", "", false, "/srv/x"},
	} {
		if got := folder(c.path, c.user, c.ignoreCase); got != c.want {
			t.Errorf("%s in %s: %q, want %q", c.path, c.user, got, c.want)
		}
	}
}

func TestPlain(t *testing.T) {
	for _, c := range [][2]string{
		{"## Fatto\n\nHo corretto il **login** e il `token`.", "Fatto Ho corretto il login e il token."},
		{"- uno\n- [ ] due\n1. tre", "• uno • due 1. tre"},
		{"Vedi [la guida](https://example.com/x \"t\") o ![foto](a.png).", "Vedi la guida o foto."},
		{"```go\nx := a_b_c // **no**\n```\nfine", "x := a_b_c // **no** fine"},
		{"| a | b |\n|---|:-:|\n| 1 | 2 |", "a · b 1 · 2"},
		{"> citato\n\n---\n*corsivo*, snake_case_name, 2 * 3 * 4", "citato corsivo, snake_case_name, 2 * 3 * 4"},
		{"", ""},
	} {
		if got := Plain(c[0]); got != c[1] {
			t.Errorf("%q: %q, want %q", c[0], got, c[1])
		}
	}
}
