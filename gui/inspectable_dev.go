// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build !production

package main

// Without the production tag (debug builds, IOS_DEBUG=1) the web view stays inspectable.
const iosDisableInspectable = false
