// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// TestBackgroundsMatchTheStylesheet reads the page's --bg from styles.css (the
// light one from :root, the dark one from the prefers-color-scheme block), so
// the window's startup colours can't drift from the page's.
func TestBackgroundsMatchTheStylesheet(t *testing.T) {
	raw, err := os.ReadFile("frontend/src/styles.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(raw)
	dark := strings.Index(css, "@media (prefers-color-scheme: dark)")
	if dark < 0 {
		t.Fatal("styles.css has no dark scheme block")
	}
	bg := regexp.MustCompile(`--bg:\s*#([0-9a-fA-F]{6});`)
	light := bg.FindStringSubmatch(css[:dark])
	darkBG := bg.FindStringSubmatch(css[dark:])
	if light == nil || darkBG == nil {
		t.Fatal("styles.css has no --bg in one of the schemes")
	}

	check := func(name string, c application.RGBA, m []string) {
		t.Helper()
		if got := fmt.Sprintf("%02x%02x%02x", c.Red, c.Green, c.Blue); got != strings.ToLower(m[1]) {
			t.Errorf("%s background is #%s, styles.css --bg is #%s", name, got, m[1])
		}
	}
	check("light", lightBackground, light)
	check("dark", darkBackground, darkBG)
}

// TestLaunchScreensMatchTheBackgrounds ties the colours the phones show before
// the page paints (Android's window and splash, iOS's launch screen) to the
// same two backgrounds, so a launch never flashes another colour.
func TestLaunchScreensMatchTheBackgrounds(t *testing.T) {
	hex := func(c application.RGBA) string {
		return fmt.Sprintf("%02x%02x%02x", c.Red, c.Green, c.Blue)
	}

	android := regexp.MustCompile(`<color name="wails_background">#FF([0-9a-fA-F]{6})</color>`)
	for file, want := range map[string]application.RGBA{
		"build/android/app/src/main/res/values/colors.xml":       lightBackground,
		"build/android/app/src/main/res/values-night/colors.xml": darkBackground,
	} {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		m := android.FindSubmatch(raw)
		if m == nil {
			t.Fatalf("%s has no wails_background", file)
		}
		if got := strings.ToLower(string(m[1])); got != hex(want) {
			t.Errorf("%s: wails_background is #%s, want #%s", file, got, hex(want))
		}
	}

	raw, err := os.ReadFile("build/ios/Assets.xcassets/LaunchBackground.colorset/Contents.json")
	if err != nil {
		t.Fatal(err)
	}
	var set struct {
		Colors []struct {
			Appearances []struct{ Value string }
			Color       struct{ Components map[string]string }
		}
	}
	if err := json.Unmarshal(raw, &set); err != nil {
		t.Fatal(err)
	}
	if len(set.Colors) != 2 {
		t.Fatalf("LaunchBackground has %d colours, want a light and a dark one", len(set.Colors))
	}
	for _, c := range set.Colors {
		want, name := lightBackground, "light"
		if len(c.Appearances) > 0 && c.Appearances[0].Value == "dark" {
			want, name = darkBackground, "dark"
		}
		// the catalog holds each component as a fraction to three decimals
		for key, v := range map[string]uint8{"red": want.Red, "green": want.Green, "blue": want.Blue} {
			f, err := strconv.ParseFloat(c.Color.Components[key], 64)
			if err != nil {
				t.Fatalf("LaunchBackground %s %s: %v", name, key, err)
			}
			if got := uint8(math.Round(f * 255)); got != v {
				t.Errorf("LaunchBackground %s %s is %d, want %d", name, key, got, v)
			}
		}
	}
}
