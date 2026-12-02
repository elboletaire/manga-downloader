// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build !darwin

package main

// macOSVersion is "" off macOS, which macOSSupported takes as supported
func macOSVersion() string { return "" }
