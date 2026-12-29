package core

import (
	"os/exec"
	"syscall"
)

// hideConsole keeps a console program from flashing a window.
func hideConsole(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
