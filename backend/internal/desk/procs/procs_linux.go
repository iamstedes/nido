package procs

import (
	"bytes"
	"os"
	"strconv"
)

// List reads /proc. A process that ends meanwhile is left out.
func List() ([]Process, error) {
	dir, err := os.Open("/proc")
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	names, err := dir.Readdirnames(-1)
	if err != nil {
		return nil, err
	}
	var list []Process
	for _, name := range names {
		pid, err := strconv.Atoi(name)
		if err != nil {
			continue
		}
		stat, err := os.ReadFile("/proc/" + name + "/stat")
		if err != nil {
			continue
		}
		if p, ok := parseStat(pid, stat); ok {
			list = append(list, p)
		}
	}
	return list, nil
}

// parseStat reads "pid (name) state parent …" (man 5 proc_pid_stat). The name
// may hold spaces and parentheses: it ends at the last one.
func parseStat(pid int, stat []byte) (Process, bool) {
	open, end := bytes.IndexByte(stat, '('), bytes.LastIndexByte(stat, ')')
	if open < 0 || end < open {
		return Process{}, false
	}
	rest := bytes.Fields(stat[end+1:])
	if len(rest) < 2 {
		return Process{}, false
	}
	parent, err := strconv.Atoi(string(rest[1]))
	if err != nil {
		return Process{}, false
	}
	return Process{PID: pid, Parent: parent, Name: string(stat[open+1 : end])}, true
}
