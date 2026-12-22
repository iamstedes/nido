package service

import (
	"net"
	"syscall"
)

// listenPrivate: on Windows the socket has the access rights of its folder,
// and the data folder is in the person's own profile.
func listenPrivate(path string) (net.Listener, error) { return net.Listen("unix", path) }

const sharingViolation = syscall.Errno(32) // ERROR_SHARING_VIOLATION

// lock opens file so that no other process can; the system lets go of it when
// this one ends, however it ends.
func lock(file string) (unlock func(), err error) {
	name, err := syscall.UTF16PtrFromString(file)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil,
		syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err == sharingViolation {
		return nil, ErrRunning
	}
	if err != nil {
		return nil, err
	}
	return func() { syscall.CloseHandle(h) }, nil
}
