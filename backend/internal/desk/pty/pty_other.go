//go:build !linux && !darwin && !windows

package pty

import "os"

type Proc struct{}

func Start(Cmd) (*Proc, error)                        { return nil, ErrUnsupported }
func (*Proc) Read([]byte) (int, error)                { return 0, ErrUnsupported }
func (*Proc) Write([]byte) (int, error)               { return 0, ErrUnsupported }
func (*Proc) Resize(int, int) error                   { return ErrUnsupported }
func (*Proc) Pid() int                                { return 0 }
func (*Proc) Signal(os.Signal) error                  { return ErrUnsupported }
func (*Proc) Wait() (int, error)                      { return 1, ErrUnsupported }
func (*Proc) Close() error                            { return nil }
func IsTerminal(*os.File) bool                        { return false }
func MakeRaw(_, _ *os.File) (func(), error)           { return nil, ErrUnsupported }
func Size(*os.File) (int, int, bool)                  { return 0, 0, false }
func OnResize(_, _ *os.File, _ func(int, int)) func() { return func() {} }
