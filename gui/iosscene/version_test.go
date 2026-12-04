// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package iosscene

import (
	"os"
	"regexp"
	"testing"
)

// scene_ios.m works around Wails 3.1.0's window creation, and webview_ios.m
// replaces its viewDidLayoutSubviews and wraps its viewSafeAreaInsetsDidChange. A Wails upgrade must re-check both, so
// this test fails until the version they were checked against is confirmed.
func TestWailsVersionCheckedForSceneDelegate(t *testing.T) {
	mod, err := os.ReadFile("../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`github\.com/wailsapp/wails/v3 (\S+)`).FindSubmatch(mod)
	if m == nil {
		t.Fatal("go.mod has no Wails v3 requirement")
	}
	if got := string(m[1]); got != "v3.1.0" {
		t.Errorf("Wails is %s, not v3.1.0: re-check the window adoption in iosscene/scene_ios.m (wailsapp/wails#6377; drop it if Wails ships scene support) and WailsViewController's viewDidLayoutSubviews and viewSafeAreaInsetsDidChange, which iosscene/webview_ios.m replaces and wraps, then update this test", got)
	}
}
