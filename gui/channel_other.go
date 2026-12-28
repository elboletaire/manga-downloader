// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build !ios

package main

// bundleInstallChannel is "" off iOS: only the iOS build is distributed by AltStore PAL
func bundleInstallChannel() string { return "" }
