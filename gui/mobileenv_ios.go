// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation
#include <stdlib.h>
#include <string.h>
#import <Foundation/Foundation.h>

static char *mdHomeDir(void) { return strdup(NSHomeDirectory().fileSystemRepresentation); }
static char *mdTempDir(void) { return strdup(NSTemporaryDirectory().fileSystemRepresentation); }
*/
import "C"

import (
	"os"
	"unsafe"

	"github.com/elboletaire/manga-downloader/notice"
)

// mobileEnv sets HOME and TMPDIR to the folders iOS reports. Go copies the
// environment the process was launched with, which can lack them, and an empty
// HOME makes os.UserHomeDir "/". main calls it first, before newSession reads them.
func mobileEnv() {
	for name, dir := range map[string]*C.char{"HOME": C.mdHomeDir(), "TMPDIR": C.mdTempDir()} {
		if path := C.GoString(dir); path != "" {
			if err := os.Setenv(name, path); err != nil {
				notice.Warn("%s: %v", name, err)
			}
		}
		C.free(unsafe.Pointer(dir))
	}
}
