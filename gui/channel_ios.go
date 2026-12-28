// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build ios

package main

/*
#cgo CFLAGS: -x objective-c -fmodules -fobjc-arc
#cgo LDFLAGS: -framework Foundation
#include <stdlib.h>
#include <string.h>
#import <Foundation/Foundation.h>

// bundleString is the Info.plist string under key, NULL when there's none (free it)
static char *bundleString(const char *key) {
    @autoreleasepool {
        id value = [[NSBundle mainBundle] objectForInfoDictionaryKey:[NSString stringWithUTF8String:key]];
        if (![value isKindOfClass:[NSString class]]) return NULL;
        const char *utf8 = [value UTF8String];
        return utf8 ? strdup(utf8) : NULL;
    }
}
*/
import "C"

import "unsafe"

// bundleInstallChannel is the MDDistribution key scripts/ios-pal.sh writes into
// Info.plist for AltStore PAL's build; the release IPA has none
func bundleInstallChannel() string {
	key := C.CString("MDDistribution")
	defer C.free(unsafe.Pointer(key))
	value := C.bundleString(key)
	if value == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(value))

	return C.GoString(value)
}
