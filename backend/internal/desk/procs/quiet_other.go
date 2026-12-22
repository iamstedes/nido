//go:build !windows

package procs

import "os/exec"

// Quiet does nothing here: only Windows opens a console for a new program.
func Quiet(*exec.Cmd) {}
