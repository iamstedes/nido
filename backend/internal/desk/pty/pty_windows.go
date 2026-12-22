//go:build windows

package pty

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	kernel32                          = syscall.NewLazyDLL("kernel32.dll")
	procCreatePseudoConsole           = kernel32.NewProc("CreatePseudoConsole")
	procResizePseudoConsole           = kernel32.NewProc("ResizePseudoConsole")
	procClosePseudoConsole            = kernel32.NewProc("ClosePseudoConsole")
	procInitializeProcThreadAttrList  = kernel32.NewProc("InitializeProcThreadAttributeList")
	procUpdateProcThreadAttribute     = kernel32.NewProc("UpdateProcThreadAttribute")
	procDeleteProcThreadAttributeList = kernel32.NewProc("DeleteProcThreadAttributeList")
)

const (
	procThreadAttributePseudoconsole = 0x00020016
	extendedStartupinfoPresent       = 0x00080000
	createUnicodeEnvironment         = 0x00000400
)

// startupInfoEx is STARTUPINFOEXW.
type startupInfoEx struct {
	syscall.StartupInfo
	attributeList *byte
}

// Proc is a program running in a pseudo console (ConPTY). Read is its
// output (VT sequences, UTF-8), Write its input (as if typed).
type Proc struct {
	hpc     uintptr
	in      *os.File // our end of the console's input
	out     *os.File // our end of the console's output
	process syscall.Handle
	pid     int

	closeOnce sync.Once
}

// Available reports whether this Windows has ConPTY (10 1809 and later).
func Available() bool { return procCreatePseudoConsole.Find() == nil }

func coord(cols, rows int) uintptr {
	return uintptr(uint32(uint16(rows))<<16 | uint32(uint16(cols)))
}

// Start creates a pseudo console of the given size and starts c in it.
func Start(c Cmd) (*Proc, error) {
	if !Available() {
		return nil, ErrUnsupported
	}
	var inR, inW, outR, outW syscall.Handle
	if err := syscall.CreatePipe(&inR, &inW, nil, 0); err != nil {
		return nil, err
	}
	if err := syscall.CreatePipe(&outR, &outW, nil, 0); err != nil {
		syscall.CloseHandle(inR)
		syscall.CloseHandle(inW)
		return nil, err
	}
	// The console holds its own copies of inR and outW once created.
	defer syscall.CloseHandle(inR)
	defer syscall.CloseHandle(outW)
	cols, rows := size(c)
	var hpc uintptr
	hr, _, _ := procCreatePseudoConsole.Call(coord(cols, rows), uintptr(inR), uintptr(outW), 0, uintptr(unsafe.Pointer(&hpc)))
	if hr != 0 {
		syscall.CloseHandle(inW)
		syscall.CloseHandle(outR)
		return nil, errors.New("CreatePseudoConsole failed: HRESULT 0x" + hex32(uint32(hr)))
	}
	p := &Proc{hpc: hpc, in: os.NewFile(uintptr(inW), "conpty-in"), out: os.NewFile(uintptr(outR), "conpty-out")}
	if err := p.spawn(c); err != nil {
		p.Close()
		return nil, err
	}
	return p, nil
}

func (p *Proc) spawn(c Cmd) error {
	var size uintptr
	procInitializeProcThreadAttrList.Call(0, 1, 0, uintptr(unsafe.Pointer(&size)))
	if size == 0 {
		return errors.New("InitializeProcThreadAttributeList: no size")
	}
	list := make([]byte, size)
	if ok, _, err := procInitializeProcThreadAttrList.Call(uintptr(unsafe.Pointer(&list[0])), 1, 0, uintptr(unsafe.Pointer(&size))); ok == 0 {
		return err
	}
	defer procDeleteProcThreadAttributeList.Call(uintptr(unsafe.Pointer(&list[0])))
	// The attribute's value is the HPCON itself, not a pointer to it.
	if ok, _, err := procUpdateProcThreadAttribute.Call(uintptr(unsafe.Pointer(&list[0])), 0,
		procThreadAttributePseudoconsole, p.hpc, unsafe.Sizeof(p.hpc), 0, 0); ok == 0 {
		return err
	}
	var si startupInfoEx
	si.Cb = uint32(unsafe.Sizeof(si))
	// No standard handles: the program must not inherit ours (it would
	// write past the pseudo console); it gets the console's.
	si.Flags = syscall.STARTF_USESTDHANDLES
	si.attributeList = &list[0]

	app, line, err := commandLine(c)
	if err != nil {
		return err
	}
	appP, err := syscall.UTF16PtrFromString(app)
	if err != nil {
		return err
	}
	lineP, err := syscall.UTF16PtrFromString(line)
	if err != nil {
		return err
	}
	var dirP *uint16
	if c.Dir != "" {
		if dirP, err = syscall.UTF16PtrFromString(c.Dir); err != nil {
			return err
		}
	}
	env := envBlock(c.Env)
	var pi syscall.ProcessInformation
	if err := syscall.CreateProcess(appP, lineP, nil, nil, false,
		extendedStartupinfoPresent|createUnicodeEnvironment, &env[0], dirP,
		(*syscall.StartupInfo)(unsafe.Pointer(&si)), &pi); err != nil {
		return err
	}
	syscall.CloseHandle(pi.Thread)
	p.process, p.pid = pi.Process, int(pi.ProcessId)
	return nil
}

// commandLine is the program and the command line CreateProcess runs. A
// .cmd or .bat (an npm install of claude) runs through cmd.exe.
func commandLine(c Cmd) (app, line string, err error) {
	args := make([]string, 0, len(c.Args)+1)
	args = append(args, syscall.EscapeArg(c.Path))
	for _, a := range c.Args {
		args = append(args, syscall.EscapeArg(a))
	}
	switch strings.ToLower(filepath.Ext(c.Path)) {
	case ".cmd", ".bat":
		comspec := os.Getenv("ComSpec")
		if comspec == "" {
			if comspec, err = exec.LookPath("cmd.exe"); err != nil {
				return "", "", err
			}
		}
		return comspec, syscall.EscapeArg(comspec) + ` /d /s /c "` + strings.Join(args, " ") + `"`, nil
	}
	return c.Path, strings.Join(args, " "), nil
}

// envBlock is the environment as CreateProcess takes it (UTF-16,
// NUL-separated, two NULs at the end).
func envBlock(env []string) []uint16 {
	if len(env) == 0 {
		return []uint16{0, 0}
	}
	var b []uint16
	for _, kv := range env {
		if strings.IndexByte(kv, 0) >= 0 {
			continue
		}
		b = append(b, utf16.Encode([]rune(kv))...)
		b = append(b, 0)
	}
	return append(b, 0)
}

func (p *Proc) Read(b []byte) (int, error) {
	n, err := p.out.Read(b)
	if err != nil && n == 0 {
		return 0, errEOF // the console was closed (ERROR_BROKEN_PIPE)
	}
	return n, nil
}

func (p *Proc) Write(b []byte) (int, error) { return p.in.Write(b) }

// Resize sets the pseudo console's size.
func (p *Proc) Resize(cols, rows int) error {
	hr, _, _ := procResizePseudoConsole.Call(p.hpc, coord(cols, rows))
	if hr != 0 {
		return errors.New("ResizePseudoConsole failed: HRESULT 0x" + hex32(uint32(hr)))
	}
	return nil
}

// Pid is the program's process id.
func (p *Proc) Pid() int { return p.pid }

// Signal ends the program (Windows has no signals to send it).
func (p *Proc) Signal(sig os.Signal) error {
	if sig == os.Kill {
		return syscall.TerminateProcess(p.process, 1)
	}
	return nil // the program reads Ctrl+C from the console as input
}

// Wait waits for the program and returns its exit code. It closes the
// pseudo console then, so the output reader reaches its end.
func (p *Proc) Wait() (int, error) {
	if _, err := syscall.WaitForSingleObject(p.process, syscall.INFINITE); err != nil {
		return 1, err
	}
	var code uint32
	err := syscall.GetExitCodeProcess(p.process, &code)
	syscall.CloseHandle(p.process)
	p.closeConsole()
	if err != nil {
		return 1, err
	}
	return int(code), nil
}

func (p *Proc) closeConsole() {
	p.closeOnce.Do(func() {
		// ClosePseudoConsole waits for the console's last output to be
		// read: the output reader must still be running.
		procClosePseudoConsole.Call(p.hpc)
		p.in.Close()
	})
}

// Close closes the console and both pipes.
func (p *Proc) Close() error {
	p.closeConsole()
	return p.out.Close()
}

func hex32(v uint32) string {
	const digits = "0123456789abcdef"
	b := make([]byte, 8)
	for i := 7; i >= 0; i-- {
		b[i] = digits[v&0xf]
		v >>= 4
	}
	return string(b)
}
