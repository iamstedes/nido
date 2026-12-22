// Package procs reads this computer's process table, and starts helper
// programs without a console window of their own.
package procs

import "time"

// Process is one running program.
type Process struct {
	PID, Parent int
	Name        string    // the program's file name, or its path where the system gives that
	Started     time.Time // zero where the system's table doesn't say
}
