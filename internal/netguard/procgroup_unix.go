//go:build !windows

package netguard

import (
	"os/exec"
	"syscall"
	"time"
)

// ConfigureSubprocess puts cmd in its own process group so cancelling the context kills the entire
// process tree (preventing orphaned browser/plugin grandchildren) and bounds Wait() via WaitDelay.
func ConfigureSubprocess(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if err == syscall.ESRCH {
			return nil
		}
		return err
	}
	if cmd.WaitDelay == 0 {
		cmd.WaitDelay = 3 * time.Second
	}
}
