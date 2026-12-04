// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build ios

package main

/*
#cgo CFLAGS: -x objective-c -fmodules -fobjc-arc
#cgo LDFLAGS: -framework UIKit
#include <stdlib.h>
void ios_share_files(const char* newlineSeparatedPaths);
void ios_open_files(const char* folderURL, const char* newlineSeparatedPaths);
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

// shareFilesForBooks is a stand-in until the native callback lands: it shares
// without reporting back
func shareFilesForBooks(paths []string, _ uint64) error {
	return shareFiles(paths)
}

// openFilesNative opens the Files app at folderURL, or the share sheet with the
// files when the link can't be opened (share_ios.m)
func openFilesNative(folderURL string, files []string) error {
	u := C.CString(folderURL)
	defer C.free(unsafe.Pointer(u))
	c := C.CString(strings.Join(files, "\n"))
	defer C.free(unsafe.Pointer(c))
	C.ios_open_files(u, c)

	return nil
}
