//go:build windows

package launch

import (
	"os/exec"
	"syscall"
)

const createNewConsole = 0x00000010

func newConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewConsole}
}
