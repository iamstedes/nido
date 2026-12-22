package procs

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

// Quiet keeps cmd from opening a console window: the service has no console,
// and Windows would make a new one for every program it starts. It is for
// helpers with no other attributes: those would be lost.
func Quiet(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
