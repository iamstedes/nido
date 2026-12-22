// Package pty starts a program in a pseudo-terminal of its own and puts the
// person's terminal in raw mode, for `agentctl run`: the program sees a
// real terminal, the person types to it through agentctl, and the deck can
// write a confirmed message into that same terminal.
//
// Go standard library only: /dev/ptmx with ioctls on Linux and macOS,
// ConPTY (kernel32) on Windows.
package pty

import "errors"

// Cmd is the program to start.
type Cmd struct {
	Path string   // the program (resolved with exec.LookPath by the caller)
	Args []string // its arguments, without the program itself
	Env  []string // its whole environment
	Dir  string   // "": the current directory
	Cols int      // the terminal's size (0: 80×24)
	Rows int
}

// ErrUnsupported: no pseudo-terminal on this system.
var ErrUnsupported = errors.New("pseudo-terminals are not supported on this system")

func size(c Cmd) (int, int) {
	cols, rows := c.Cols, c.Rows
	if cols <= 0 || rows <= 0 {
		cols, rows = 80, 24
	}
	return cols, rows
}
