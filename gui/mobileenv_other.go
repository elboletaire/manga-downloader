// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build !android

package main

// mobileEnv is a no-op off Android, where the process already has its folders.
func mobileEnv() {}
