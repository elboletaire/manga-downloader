// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build ios

package main

/*
#cgo CFLAGS: -x objective-c -fmodules -fobjc-arc
#cgo LDFLAGS: -framework UIKit
#include <stdlib.h>
void ios_share_files(const char* newlineSeparatedPaths);
*/
import "C"

import (
	"strings"
	"unsafe"
)

// shareFiles opens the iOS share sheet with the files. Wails' Share takes one
// URL beside the text, so share_ios.m presents the file URLs itself.
func shareFiles(paths []string) error {
	c := C.CString(strings.Join(paths, "\n"))
	defer C.free(unsafe.Pointer(c))
	C.ios_share_files(c)

	return nil
}
