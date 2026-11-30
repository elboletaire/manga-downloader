// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package cmd

import (
	"testing"

	"github.com/elboletaire/manga-downloader/core"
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

// --skip-existing is off unless the flag is given
func TestSkipExistingFlag(t *testing.T) {
	flags := rootCmd.Flags()
	t.Cleanup(func() {
		settings.SkipExisting = false
		flags.Lookup("skip-existing").Changed = false
	})

	if settings.SkipExisting {
		t.Fatal("SkipExisting is on before the flag")
	}
	if err := flags.Parse([]string{"--skip-existing"}); err != nil {
		t.Fatal(err)
	}
	if !settings.SkipExisting {
		t.Error("--skip-existing didn't set SkipExisting")
	}
}

// --series-folder is off unless the flag is given
func TestSeriesFolderFlag(t *testing.T) {
	flags := rootCmd.Flags()
	t.Cleanup(func() {
		settings.SeriesFolder = false
		flags.Lookup("series-folder").Changed = false
	})

	if settings.SeriesFolder {
		t.Fatal("SeriesFolder is on before the flag")
	}
	if err := flags.Parse([]string{"--series-folder"}); err != nil {
		t.Fatal(err)
	}
	if !settings.SeriesFolder {
		t.Error("--series-folder didn't set SeriesFolder")
	}
}

// --volumes no parses, and Validate turns it into the empty value
func TestVolumesNoFlag(t *testing.T) {
	flags := rootCmd.Flags()
	t.Cleanup(func() {
		settings.Volumes = ""
		flags.Lookup("volumes").Changed = false
	})

	if err := flags.Parse([]string{"--volumes", "no"}); err != nil {
		t.Fatal(err)
	}
	if settings.Volumes != "no" {
		t.Errorf("--volumes no: Volumes = %q, want no", settings.Volumes)
	}
	if _, err := core.Validate(&settings); err != nil {
		t.Fatalf("Validate with --volumes no: %v", err)
	}
	if settings.Volumes != "" {
		t.Errorf("Validate left Volumes = %q, want the empty value", settings.Volumes)
	}
}
