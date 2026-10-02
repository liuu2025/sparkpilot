//go:build windows

package process

import (
	"os/exec"
	"time"
)

func configureProcessGroup(_ *exec.Cmd) {}

func terminateProcess(cmd *exec.Cmd, wait <-chan error, grace time.Duration) {
	if cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
	select {
	case <-wait:
	case <-time.After(grace):
	}
}
