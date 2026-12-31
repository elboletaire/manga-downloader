// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package iosscene

import (
	"os"
	"regexp"
	"testing"
)

// scene_ios.m subclasses Wails 3.2.0's scene and app delegates, build/ios/main.m names
// the app delegate, and webview_ios.m wraps its viewDidLayoutSubviews and
// viewSafeAreaInsetsDidChange. This test fails on a Wails upgrade until all of them are
// checked against it.
func TestWailsVersionCheckedForSceneDelegate(t *testing.T) {
	mod, err := os.ReadFile("../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`github\.com/wailsapp/wails/v3 (\S+)`).FindSubmatch(mod)
	if m == nil {
		t.Fatal("go.mod has no Wails v3 requirement")
	}
	if got := string(m[1]); got != "v3.2.0" {
		t.Errorf("Wails is %s, not v3.2.0: re-check WailsSceneDelegate and WailsAppDelegate's configurationForConnectingSceneSession (iosscene/scene_ios.m), build/ios/main.m against Wails' main.m template (wails3 ios xcode:gen), and WailsViewController's viewDidLayoutSubviews and viewSafeAreaInsetsDidChange, which iosscene/webview_ios.m wraps, then update this test", got)
	}
}
