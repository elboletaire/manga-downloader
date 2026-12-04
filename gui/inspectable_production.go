// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build production

package main

// The release app's web view isn't inspectable, so the App Store build can't be
// debugged through Safari's Web Inspector.
const iosDisableInspectable = true
