//go:build windows

package main

import (
	"os"
	"os/exec"
	"syscall"
)

func detach(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP | 0x00000008} // DETACHED_PROCESS
}

func alive(pid int) bool {
	_, err := os.FindProcess(pid) // on Windows FindProcess fails for a dead pid
	return err == nil
}
