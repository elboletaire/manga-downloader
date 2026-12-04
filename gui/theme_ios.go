// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework UIKit
#import <UIKit/UIKit.h>

static int mdPrefersDark(void) {
    return UIScreen.mainScreen.traitCollection.userInterfaceStyle == UIUserInterfaceStyleDark;
}
*/
import "C"

// systemPrefersDark reads the screen's appearance: Wails colours its window
// before the page paints, and the light colour would flash after a dark launch screen
func systemPrefersDark() bool { return C.mdPrefersDark() != 0 }
