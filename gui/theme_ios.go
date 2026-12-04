// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework UIKit
#import <UIKit/UIKit.h>

// Wails calls this off the main thread, and UIKit is read only on the main thread.
static int mdPrefersDark(void) {
    __block int dark = 0;
    void (^read)(void) = ^{
        dark = UIScreen.mainScreen.traitCollection.userInterfaceStyle == UIUserInterfaceStyleDark;
    };
    if ([NSThread isMainThread]) {
        read();
    } else {
        dispatch_sync(dispatch_get_main_queue(), read);
    }
    return dark;
}
*/
import "C"

// systemPrefersDark reads the screen's appearance: Wails colours its window
// before the page paints, and the light colour would flash after a dark launch screen
func systemPrefersDark() bool { return C.mdPrefersDark() != 0 }
