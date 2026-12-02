// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build darwin

package main

import "golang.org/x/sys/unix"

// macOSVersion is the system's product version, as "14.5"; "" when it can't be
// read
func macOSVersion() string {
	version, err := unix.Sysctl("kern.osproductversion")
	if err != nil {
		return ""
	}

	return version
}
