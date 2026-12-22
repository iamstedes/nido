//go:build linux || darwin

package pty

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"unsafe"
)

// Proc is a program running in a pseudo-terminal. Read is its output,
// Write its input (as if typed).
type Proc struct {
	master *os.File
	cmd    *exec.Cmd
}

// Start opens a pseudo-terminal and starts c in it, as the session leader
// with the terminal as its controlling terminal.
func Start(c Cmd) (*Proc, error) {
	master, slaveName, err := openMaster()
	if err != nil {
		return nil, err
	}
	slave, err := os.OpenFile(slaveName, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		master.Close()
		return nil, err
	}
	defer slave.Close()
	cols, rows := size(c)
	_ = setWinsize(master, cols, rows)
	cmd := exec.Command(c.Path, c.Args...)
	cmd.Args[0] = c.Path
	cmd.Env, cmd.Dir = c.Env, c.Dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := cmd.Start(); err != nil {
		master.Close()
		return nil, err
	}
	return &Proc{master: master, cmd: cmd}, nil
}

func (p *Proc) Read(b []byte) (int, error) {
	n, err := p.master.Read(b)
	if err != nil && errors.Is(err, syscall.EIO) {
		err = errEOF // Linux: every slave descriptor is closed
	}
	return n, err
}

func (p *Proc) Write(b []byte) (int, error) { return p.master.Write(b) }

// Resize sets the terminal's size; the program gets SIGWINCH.
func (p *Proc) Resize(cols, rows int) error { return setWinsize(p.master, cols, rows) }

// Pid is the program's process id.
func (p *Proc) Pid() int { return p.cmd.Process.Pid }

// Signal sends sig to the program.
func (p *Proc) Signal(sig os.Signal) error { return p.cmd.Process.Signal(sig) }

// Wait waits for the program and returns its exit code (128+n when a
// signal n ended it, as shells do).
func (p *Proc) Wait() (int, error) {
	err := p.cmd.Wait()
	if err == nil {
		return 0, nil
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return 128 + int(ws.Signal()), nil
		}
		return ee.ExitCode(), nil
	}
	return 1, err
}

// Close closes the terminal (a Read in progress returns).
func (p *Proc) Close() error { return p.master.Close() }

type winsize struct{ Row, Col, X, Y uint16 }

func setWinsize(f *os.File, cols, rows int) error {
	ws := winsize{Row: uint16(rows), Col: uint16(cols)}
	return ioctl(f, syscall.TIOCSWINSZ, unsafe.Pointer(&ws))
}

// ioctl runs one ioctl on f without putting it in blocking mode (f.Fd would).
func ioctl(f *os.File, req uintptr, arg unsafe.Pointer) error {
	rc, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var errno syscall.Errno
	if err := rc.Control(func(fd uintptr) {
		_, _, errno = syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(arg))
	}); err != nil {
		return err
	}
	if errno != 0 {
		return errno
	}
	return nil
}
