// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package iosscene

import (
	"os"
	"regexp"
	"testing"
)

// scene_ios.m works around Wails 3.1.0's window creation. A Wails upgrade must
// re-check it, so this test fails until the version it was checked against is
// confirmed; drop the package once Wails ships scene support.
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
		t.Errorf("Wails is %s, not v3.1.0: re-check the window adoption in iosscene/scene_ios.m (wailsapp/wails#6377), then update this test; drop the package if Wails ships scene support", got)
	}
}
