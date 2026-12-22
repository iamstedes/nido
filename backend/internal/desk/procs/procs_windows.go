package procs

import (
	"errors"
	"syscall"
	"time"
	"unsafe"
)

const queryLimited = 0x1000 // PROCESS_QUERY_LIMITED_INFORMATION

// List takes a snapshot of the process table (Tool Help). It starts no other
// program, so a hook can afford it.
func List() ([]Process, error) {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(snap)
	entry := syscall.ProcessEntry32{}
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := syscall.Process32First(snap, &entry); err != nil {
		return nil, err
	}
	var list []Process
	for {
		list = append(list, Process{
			PID:    int(entry.ProcessID),
			Parent: int(entry.ParentProcessID),
			Name:   syscall.UTF16ToString(entry.ExeFile[:]),
		})
		if err := syscall.Process32Next(snap, &entry); errors.Is(err, syscall.ERROR_NO_MORE_FILES) {
			return list, nil
		} else if err != nil {
			return nil, err
		}
	}
}

// ListStarted is List with the start times. Windows gives a new process the
// number of one that ended, and a table keeps the number of a parent long
// gone: the times tell such a parent from a real one. A process of another
// user may keep its time to itself (zero).
func ListStarted() ([]Process, error) {
	list, err := List()
	for i := range list {
		list[i].Started = started(uint32(list[i].PID))
	}
	return list, err
}

func started(pid uint32) time.Time {
	h, err := syscall.OpenProcess(queryLimited, false, pid)
	if err != nil {
		return time.Time{}
	}
	defer syscall.CloseHandle(h)
	var created, exited, kernel, user syscall.Filetime
	if syscall.GetProcessTimes(h, &created, &exited, &kernel, &user) != nil {
		return time.Time{}
	}
	return time.Unix(0, created.Nanoseconds()).UTC()
}
