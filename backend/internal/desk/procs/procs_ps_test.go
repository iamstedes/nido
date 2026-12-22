//go:build !linux && !windows

package procs

import "testing"

func TestParsePS(t *testing.T) {
	got := parsePS("    1     0 /sbin/launchd\n  400     1 /Applications/Visual Studio Code.app/Contents/MacOS/Electron\n\nx y z\n")
	if len(got) != 2 || got[1] != (Process{PID: 400, Parent: 1, Name: "/Applications/Visual Studio Code.app/Contents/MacOS/Electron"}) {
		t.Errorf("%+v", got)
	}
}
