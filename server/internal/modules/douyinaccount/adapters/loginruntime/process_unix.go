//go:build !windows

package loginruntime

import (
	"os/exec"
	"syscall"
)

func configureProcessGroup(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGTERM}
}

func terminateProcessGroup(command *exec.Cmd) {
	if command.Process == nil {
		return
	}
	// websockify forks a connection handler. Killing the process group removes
	// both the listener and any active handlers before the port is reused.
	_ = syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
}
