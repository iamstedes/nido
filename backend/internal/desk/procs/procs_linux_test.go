package procs

import "testing"

func TestParseStat(t *testing.T) {
	p, ok := parseStat(7, []byte("7 (a (b) c) S 3 7 7 0 -1\n"))
	if !ok || p != (Process{PID: 7, Parent: 3, Name: "a (b) c"}) {
		t.Errorf("%v %+v", ok, p)
	}
	for _, s := range []string{"", "7 x S 3", "7 (x)", "7 (x) S y"} {
		if _, ok := parseStat(7, []byte(s)); ok {
			t.Errorf("%q read", s)
		}
	}
}
