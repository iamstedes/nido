package cli

import (
	"bufio"
	"bytes"
	"strings"
	"testing"

	"github.com/iamstedes/nido/backend/internal/desk/computers"
)

func TestComputersCommand(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	s := computers.At(t.TempDir())
	try := func(line, typed string) (int, string) {
		var out bytes.Buffer
		code := joined(s, strings.Fields(line), bufio.NewReader(strings.NewReader(typed)), &out, &out)
		return code, out.String()
	}
	for _, c := range []struct {
		line, typed string
		code        int
		want        string
	}{
		{"", "", 0, "non è condiviso"},
		{"nothing", "", 2, "agentctl computers"},
		{"revoke", "", 2, "agentctl computers"},
		{"invite now", "", 2, "agentctl computers"},
		{"invite", "", 1, "spenta"},
		{"share", "\n", 1, "non è cambiato niente"},
		{"", "", 0, "non è condiviso"},
		{"share example.com", "s\n", 1, "192.0.2.10"},
		{"share 127.0.0.1:7353", "s\n", 0, "nido-"},
		{"", "", 0, "è condiviso, su 127.0.0.1:7353"},
		{"revoke nobody", "", 1, "nessun computer"},
		{"add", "hello\n", 1, "codice non è valido"},
		{"stop", "", 0, "spenta"},
		{"", "", 0, "non è condiviso"},
	} {
		if code, out := try(c.line, c.typed); code != c.code || !strings.Contains(out, c.want) {
			t.Errorf("computers %s: %d %s", c.line, code, out)
		}
	}
}
