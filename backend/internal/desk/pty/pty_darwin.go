package pty

import (
	"bytes"
	"os"
	"syscall"
	"unsafe"
)

func openMaster() (*os.File, string, error) {
	m, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, "", err
	}
	// grantpt, unlockpt, ptsname
	if err := ioctl(m, syscall.TIOCPTYGRANT, nil); err != nil {
		m.Close()
		return nil, "", err
	}
	if err := ioctl(m, syscall.TIOCPTYUNLK, nil); err != nil {
		m.Close()
		return nil, "", err
	}
	var name [128]byte
	if err := ioctl(m, syscall.TIOCPTYGNAME, unsafe.Pointer(&name[0])); err != nil {
		m.Close()
		return nil, "", err
	}
	if i := bytes.IndexByte(name[:], 0); i >= 0 {
		return m, string(name[:i]), nil
	}
	m.Close()
	return nil, "", syscall.EINVAL
}
