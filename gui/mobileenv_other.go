// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build !android && !ios

package main

// mobileEnv is a no-op on the desktop, where the process already has its folders.
func mobileEnv() {}
