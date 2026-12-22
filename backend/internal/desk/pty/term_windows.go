//go:build windows

package pty

import (
	"os"
	"syscall"
	"time"
	"unsafe"
)

var (
	procSetConsoleMode             = kernel32.NewProc("SetConsoleMode")
	procGetConsoleScreenBufferInfo = kernel32.NewProc("GetConsoleScreenBufferInfo")
	procGetConsoleCP               = kernel32.NewProc("GetConsoleCP")
	procSetConsoleCP               = kernel32.NewProc("SetConsoleCP")
	procGetConsoleOutputCP         = kernel32.NewProc("GetConsoleOutputCP")
	procSetConsoleOutputCP         = kernel32.NewProc("SetConsoleOutputCP")
)

const (
	enableProcessedInput         = 0x0001
	enableLineInput              = 0x0002
	enableEchoInput              = 0x0004
	enableVirtualTerminalInput   = 0x0200
	enableProcessedOutput        = 0x0001
	enableVirtualTerminalProcess = 0x0004
	disableNewlineAutoReturn     = 0x0008
	cpUTF8                       = 65001
)

type coordT struct{ X, Y int16 }
type smallRect struct{ Left, Top, Right, Bottom int16 }
type screenBufferInfo struct {
	Size, Cursor coordT
	Attributes   uint16
	Window       smallRect
	MaxSize      coordT
}

// IsTerminal reports whether f is a console.
func IsTerminal(f *os.File) bool {
	var m uint32
	return syscall.GetConsoleMode(syscall.Handle(f.Fd()), &m) == nil
}

func setMode(h syscall.Handle, m uint32) error {
	if ok, _, err := procSetConsoleMode.Call(uintptr(h), uintptr(m)); ok == 0 {
		return err
	}
	return nil
}

// MakeRaw puts the console in VT mode: keys arrive as VT sequences, with no
// echo, no line editing and no Ctrl+C signal (it reaches the program as a
// byte); output is interpreted as VT. It returns what restores the modes
// and code pages as they were.
func MakeRaw(in, out *os.File) (restore func(), err error) {
	hin, hout := syscall.Handle(in.Fd()), syscall.Handle(out.Fd())
	var inMode, outMode uint32
	if err := syscall.GetConsoleMode(hin, &inMode); err != nil {
		return nil, err
	}
	haveOut := syscall.GetConsoleMode(hout, &outMode) == nil
	cp, _, _ := procGetConsoleCP.Call()
	ocp, _, _ := procGetConsoleOutputCP.Call()
	raw := inMode&^(enableProcessedInput|enableLineInput|enableEchoInput) | enableVirtualTerminalInput
	if err := setMode(hin, raw); err != nil {
		return nil, err
	}
	if haveOut {
		if err := setMode(hout, outMode|enableProcessedOutput|enableVirtualTerminalProcess|disableNewlineAutoReturn); err != nil {
			_ = setMode(hin, inMode)
			return nil, err
		}
	}
	procSetConsoleCP.Call(cpUTF8)
	procSetConsoleOutputCP.Call(cpUTF8)
	return func() {
		_ = setMode(hin, inMode)
		if haveOut {
			_ = setMode(hout, outMode)
		}
		if cp != 0 {
			procSetConsoleCP.Call(cp)
		}
		if ocp != 0 {
			procSetConsoleOutputCP.Call(ocp)
		}
	}, nil
}

// Size is the console window's size in columns and rows.
func Size(f *os.File) (cols, rows int, ok bool) {
	var info screenBufferInfo
	if r, _, _ := procGetConsoleScreenBufferInfo.Call(f.Fd(), uintptr(unsafe.Pointer(&info))); r == 0 {
		return 0, 0, false
	}
	cols = int(info.Window.Right-info.Window.Left) + 1
	rows = int(info.Window.Bottom-info.Window.Top) + 1
	return cols, rows, cols > 0 && rows > 0
}

// OnResize polls the console's window size (out: the screen buffer) every
// 250 ms and calls fn when it changes, until stop is called.
func OnResize(in, out *os.File, fn func(cols, rows int)) (stop func()) {
	done := make(chan struct{})
	go func() {
		lc, lr, _ := Size(out)
		t := time.NewTicker(250 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				if c, r, ok := Size(out); ok && (c != lc || r != lr) {
					lc, lr = c, r
					fn(c, r)
				}
			}
		}
	}()
	return func() { close(done) }
}
