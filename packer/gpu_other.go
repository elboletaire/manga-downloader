// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build !windows

package packer

import "os/exec"

func hideGPUHelper(cmd *exec.Cmd) {}
