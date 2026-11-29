// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package packer

import (
	"os/exec"
	"syscall"
)

func hideGPUHelper(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
