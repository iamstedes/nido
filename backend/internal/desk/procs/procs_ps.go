//go:build !linux && !windows

package procs

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// List asks ps, which every Mac and BSD has. /bin/ps by its path: the PATH of
// a program started from the Dock is short.
func List() ([]Process, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/bin/ps", "-A", "-o", "pid=", "-o", "ppid=", "-o", "comm=").Output()
	if err != nil {
		return nil, err
	}
	return parsePS(string(out)), nil
}

// parsePS reads lines of "pid parent path"; the path may hold spaces.
func parsePS(out string) []Process {
	var list []Process
	for line := range strings.Lines(out) {
		pid, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		parent, name, _ := strings.Cut(strings.TrimSpace(rest), " ")
		id, err1 := strconv.Atoi(pid)
		up, err2 := strconv.Atoi(parent)
		if err1 == nil && err2 == nil {
			list = append(list, Process{PID: id, Parent: up, Name: strings.TrimSpace(name)})
		}
	}
	return list
}
