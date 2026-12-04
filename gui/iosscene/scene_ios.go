// Copyright (C) 2023-2026 Òscar Casajuana Alonso

//go:build ios

package iosscene

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework UIKit -framework WebKit
*/
import "C"

// mdSharedText is called from native code with the text of a share, which
// deliver hands to the app or keeps until it's registered.
//
//export mdSharedText
func mdSharedText(text *C.char) {
	deliver(C.GoString(text))
}
