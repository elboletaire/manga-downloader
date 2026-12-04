// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build ios

package main

/*
#cgo CFLAGS: -x objective-c -fmodules -fobjc-arc
#cgo LDFLAGS: -framework UIKit
#include <stdlib.h>
void ios_share_files(const char* newlineSeparatedPaths, unsigned long long id);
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
	return shareNative(paths, 0)
}

// shareFilesForBooks is shareFiles that reports the outcome to mdShareFinished
// under id, which must not be 0
func shareFilesForBooks(paths []string, id uint64) error {
	return shareNative(paths, id)
}

func shareNative(paths []string, id uint64) error {
	c := C.CString(strings.Join(paths, "\n"))
	defer C.free(unsafe.Pointer(c))
	C.ios_share_files(c, C.ulonglong(id))

	return nil
}

// mdShareFinished is called by share_ios.m on the UIKit main thread. Only the id
// and the activity cross, never paths, and the goroutine returns the thread at once.
//
//export mdShareFinished
func mdShareFinished(id C.ulonglong, activity *C.char, completed C.int) {
	go shareFinished(uint64(id), C.GoString(activity), completed != 0)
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
