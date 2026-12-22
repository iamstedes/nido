package lang

import "testing"

func TestPick(t *testing.T) {
	for _, c := range []struct {
		nido, lcAll, lang string
		italian           bool
	}{
		{"it", "en_US.UTF-8", "", true},
		{"en", "it_IT.UTF-8", "it_IT.UTF-8", false},
		{"", "it_IT.UTF-8", "en_US.UTF-8", true},
		{"", "", "it", true},
		{"", "", "it.UTF-8", true},
		{"", "", "C.UTF-8", false},
		{"", "", "fr_FR", false},
	} {
		t.Setenv("NIDO_LANG", c.nido)
		t.Setenv("LC_ALL", c.lcAll)
		t.Setenv("LC_MESSAGES", "")
		t.Setenv("LANG", c.lang)
		if got := Pick("sì", "yes"); (got == "sì") != c.italian {
			t.Errorf("%+v: %q", c, got)
		}
	}
}
