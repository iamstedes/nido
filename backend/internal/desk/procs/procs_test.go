package procs

import (
	"os"
	"testing"
)

// The table holds this test, with its parent.
func TestListHasThisProcess(t *testing.T) {
	for name, list := range map[string]func() ([]Process, error){"List": List, "ListStarted": ListStarted} {
		table, err := list()
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, p := range table {
			if p.PID == os.Getpid() {
				found = true
				if p.Parent != os.Getppid() || p.Name == "" {
					t.Errorf("%s: %+v, parent %d", name, p, os.Getppid())
				}
			}
		}
		if !found {
			t.Errorf("%s: %d processes, not this one", name, len(table))
		}
	}
}
