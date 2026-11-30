// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package cmd

import (
	"testing"

	"github.com/spf13/pflag"

	"github.com/elboletaire/manga-downloader/library"
)

// series.yaml's keys are the download command's long flags, so a key means
// what its flag means
func TestLibraryKeysAreFlags(t *testing.T) {
	for _, k := range library.Keys() {
		f := rootCmd.Flags().Lookup(k)
		if f == nil {
			f = rootCmd.PersistentFlags().Lookup(k)
		}
		if f == nil {
			t.Errorf("series.yaml takes %q, which isn't a flag of the download command", k)
		}
	}
}

// every download flag is a series.yaml key, so a flag added to the download
// command goes through downloadflags; only the actions aren't keys
func TestDownloadFlagsAreLibraryKeys(t *testing.T) {
	keys := map[string]bool{}
	for _, k := range library.Keys() {
		keys[k] = true
	}
	actions := map[string]bool{"version": true, "help": true}
	for _, fs := range []*pflag.FlagSet{rootCmd.Flags(), rootCmd.PersistentFlags()} {
		fs.VisitAll(func(f *pflag.Flag) {
			if !actions[f.Name] && !keys[f.Name] {
				t.Errorf("--%s isn't a series.yaml key: register it in downloadflags", f.Name)
			}
		})
	}
}
