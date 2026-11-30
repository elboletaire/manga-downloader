// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package library

import (
	"fmt"
	"reflect"
	"sort"
	"testing"

	"github.com/spf13/pflag"

	"github.com/elboletaire/manga-downloader/downloadflags"
	"github.com/elboletaire/manga-downloader/grabber"
)

// fields is every field of s by its path ("MaxConcurrency.Chapters"), as text
func fields(s grabber.Settings) map[string]string {
	out := map[string]string{}
	var walk func(prefix string, v reflect.Value)
	walk = func(prefix string, v reflect.Value) {
		for i := 0; i < v.NumField(); i++ {
			name := prefix + v.Type().Field(i).Name
			if f := v.Field(i); f.Kind() == reflect.Struct {
				walk(name+".", f)
			} else {
				out[name] = fmt.Sprint(f.Interface())
			}
		}
	}
	walk("", reflect.ValueOf(s))

	return out
}

// the file's keys are the download command's flags, all of them
func TestKeysAreTheDownloadFlags(t *testing.T) {
	var s grabber.Settings
	fs := pflag.NewFlagSet("download", pflag.ContinueOnError)
	downloadflags.Add(fs, &s)
	downloadflags.AddOutputDir(fs, &s)
	var flags []string
	fs.VisitAll(func(f *pflag.Flag) { flags = append(flags, f.Name) })
	keys := Keys()
	sort.Strings(keys)
	if !reflect.DeepEqual(keys, flags) {
		t.Errorf("Keys() = %v, want the download flags %v", keys, flags)
	}
}

// a key sets what its flag sets on the command line, and leaves every other
// setting as it was
func TestKeySetsWhatItsFlagSets(t *testing.T) {
	samples := map[string]string{"bool": "true", "int": "42", "uint8": "3", "string": "x y"}
	base := grabber.Settings{OutputDir: "/base", Format: "pdf", Language: "es", JPEGQuality: 77, Retry: 2, SkipExisting: true}
	for _, k := range Keys() {
		kind := keySet.Lookup(k).Value.Type()
		v, ok := samples[kind]
		if !ok {
			t.Errorf("%s: no sample value of a %s", k, kind)
			continue
		}

		// the fields the flag writes: the ones its parse changes
		var defaults grabber.Settings
		fs := pflag.NewFlagSet("download", pflag.ContinueOnError)
		downloadflags.Add(fs, &defaults)
		downloadflags.AddOutputDir(fs, &defaults)
		before := fields(defaults)
		if err := fs.Parse([]string{"--" + k + "=" + v}); err != nil {
			t.Fatalf("--%s=%s: %v", k, v, err)
		}
		parsed := fields(defaults)
		written := map[string]bool{}
		for name := range parsed {
			if parsed[name] != before[name] {
				written[name] = true
			}
		}
		if len(written) == 0 {
			t.Fatalf("--%s=%s changed nothing; pick another sample", k, v)
		}

		got := base
		if err := (Options{k: {Text: v, Line: 1}}).Apply(&got); err != nil {
			t.Errorf("%s: %s: %v", k, v, err)
			continue
		}
		gotFields, baseFields := fields(got), fields(base)
		for name := range gotFields {
			want := baseFields[name]
			if written[name] {
				want = parsed[name]
			}
			if gotFields[name] != want {
				t.Errorf("%s: %s: %s = %q, want %q", k, v, name, gotFields[name], want)
			}
		}
	}
}

// a value of the wrong kind names what its key takes, by the flag's kind
func TestKeyValueOfTheWrongKind(t *testing.T) {
	tests := []struct{ key, value, code string }{
		{"bundle", "maybe", "notBool"},
		{"jpeg-quality", "high", "notNumber"},
		{"retry", "300", "notSmall"},
		{"concurrency", "-1", "notSmall"},
	}
	for _, tt := range tests {
		f, err := Parse([]byte("series:\n  - url: a\n    " + tt.key + ": " + tt.value + "\n"))
		if err != nil {
			t.Fatalf("%s: Parse = %v", tt.key, err)
		}
		p, ok := f.Series[0].Err.(*Problem)
		if !ok || p.Code != tt.code || p.Key != tt.key {
			t.Errorf("%s: %s: Err = %#v, want code %s", tt.key, tt.value, f.Series[0].Err, tt.code)
		}
	}
}
