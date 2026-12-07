// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package cmd

import (
	"testing"
)

// --skip-pages takes a negative position as its value, with or without "=",
// since pflag reads a long flag's argument verbatim (see the flag's comment in options/flags.go)
func TestSkipPagesTakesNegativePositions(t *testing.T) {
	flags := rootCmd.Flags()
	t.Cleanup(func() {
		settings.SkipPages = ""
		flags.Lookup("skip-pages").Changed = false
	})

	for _, args := range [][]string{{"--skip-pages", "-1"}, {"--skip-pages=-1"}} {
		settings.SkipPages = ""
		if err := flags.Parse(args); err != nil {
			t.Fatalf("parsing %v: %v", args, err)
		}
		if settings.SkipPages != "-1" {
			t.Errorf("parsing %v: SkipPages = %q, want -1", args, settings.SkipPages)
		}
	}
}

// the flags a run reads from settings are bound to them; --volumes keeps "no"
// as typed, and core.Validate normalises it (core's TestValidateNoVolumes)
func TestRootFlagsSetTheirSettings(t *testing.T) {
	flags := rootCmd.Flags()
	for _, tc := range []struct {
		flag string
		args []string
		set  func() bool
	}{
		{"skip-existing", []string{"--skip-existing"}, func() bool { return settings.SkipExisting }},
		{"series-folder", []string{"--series-folder"}, func() bool { return settings.SeriesFolder }},
		{"volumes", []string{"--volumes", "no"}, func() bool { return settings.Volumes == "no" }},
	} {
		t.Run(tc.flag, func(t *testing.T) {
			t.Cleanup(func() {
				settings.SkipExisting, settings.SeriesFolder, settings.Volumes = false, false, ""
				flags.Lookup(tc.flag).Changed = false
			})
			if tc.set() {
				t.Fatalf("--%s is set before parsing", tc.flag)
			}
			if err := flags.Parse(tc.args); err != nil {
				t.Fatal(err)
			}
			if !tc.set() {
				t.Errorf("parsing %v didn't set its setting", tc.args)
			}
		})
	}
}
