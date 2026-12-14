package main

import (
	"os/exec"
	"syscall"
)

// detach lets cmd outlive this process: a process group of its own, no window.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000200 | 0x08000000}
}
