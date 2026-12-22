//go:build !windows

package procs

// ListStarted is List: here a process whose parent ends gets a new parent, so
// nobody needs the times.
func ListStarted() ([]Process, error) { return List() }
