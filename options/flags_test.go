// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package options

import (
	"testing"

	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/spf13/pflag"
)

// TestFlagsMatchRoot pins the names, shorthands, defaults and types the CLI
// has always declared, so moving the declarations can't change them
func TestFlagsMatchRoot(t *testing.T) {
	var s grabber.Settings
	fs := Flags(&s)
	AddOutputDir(fs, &s)

	want := []struct{ name, shorthand, defValue, typ string }{
		{"browser-visible", "", "false", "bool"},
		{"bundle", "b", "false", "bool"},
		{"compress", "", "false", "bool"},
		{"concurrency", "c", "5", "uint8"},
		{"concurrency-pages", "C", "10", "uint8"},
		{"convert-images", "", "avif,svg", "string"},
		{"filename-template", "t", "{{.Series}} {{.Number}} - {{.Title}}{{if .Group}} [{{.Group}}]{{end}}{{if gt .Version 1}} v{{.Version}}{{end}}", "string"},
		{"format", "f", "cbz", "string"},
		{"jpeg-quality", "", "90", "int"},
		{"language", "l", "", "string"},
		{"output-dir", "o", "./", "string"},
		{"reading-direction", "", "rtl", "string"},
		{"retry", "r", "3", "uint8"},
		{"scanlator", "s", "", "string"},
		{"skip-existing", "", "false", "bool"},
		{"series-folder", "", "false", "bool"},
		{"skip-pages", "", "", "string"},
		{"volumes", "", "", "string"},
	}

	got := map[string]*pflag.Flag{}
	fs.VisitAll(func(f *pflag.Flag) { got[f.Name] = f })

	if len(got) != len(want) {
		t.Errorf("declared %d flags, want %d", len(got), len(want))
	}
	for _, w := range want {
		f, ok := got[w.name]
		if !ok {
			t.Errorf("flag --%s is not declared", w.name)
			continue
		}
		if f.Shorthand != w.shorthand {
			t.Errorf("--%s shorthand = %q, want %q", w.name, f.Shorthand, w.shorthand)
		}
		if f.DefValue != w.defValue {
			t.Errorf("--%s default = %q, want %q", w.name, f.DefValue, w.defValue)
		}
		if f.Value.Type() != w.typ {
			t.Errorf("--%s type = %q, want %q", w.name, f.Value.Type(), w.typ)
		}
	}
}
