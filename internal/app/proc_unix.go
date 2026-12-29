//go:build !windows

package app

import (
	"os/exec"
	"syscall"
)

// killTree makes cancelling the command stop what it started too, as ffmpeg.
func killTree(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
