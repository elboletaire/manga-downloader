// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package ranges

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestParseVolumes(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    [][]Range
		wantErr string
	}{
		{"commas within a volume", "1-8,10/9", [][]Range{{{1, 8}, {10, 10}}, {{9, 9}}}, ""},
		{"decimals", "168.1-170/262.5", [][]Range{{{168.1, 170}}, {{262.5, 262.5}}}, ""},
		{"single volume", "1-10", [][]Range{{{1, 10}}}, ""},
		{"leading empty group", "/5-9", [][]Range{nil, {{5, 9}}}, ""},
		{"overlap within a group is fine", "1-5,3-7/8", [][]Range{{{1, 5}, {3, 7}}, {{8, 8}}}, ""},
		{"empty", "", nil, "no volumes"},
		{"invalid group", "1-7/abc", nil, "volume 2"},
		{"negative", "1-7/-3", nil, "volume 2"},
		{"overlap with a later group", "1-3/5/2.5", nil, "volumes 1 and 3 overlap"},
		{"naming the implicit number", "1: 1-7/2: 8", [][]Range{{{1, 7}}, {{8, 8}}}, ""},
		{"text volume number", "v1: 3", nil, `invalid volume number "v1"`},
	}
	for _, tt := range tests {
		got, err := ParseVolumes(tt.in)
		if tt.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("%s: ParseVolumes(%q) error = %v, want one containing %q", tt.name, tt.in, err, tt.wantErr)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: ParseVolumes(%q) error = %v", tt.name, tt.in, err)
			continue
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: ParseVolumes(%q) = %v, want %v", tt.name, tt.in, got, tt.want)
		}
	}
}

func TestFormatRoundTrip(t *testing.T) {
	for _, in := range []string{"1-10,12,15-20", "5", "10.5-12", "0-", "1-10,12,1000-", "1.5-"} {
		rngs, err := Parse(in)
		if err != nil {
			t.Fatalf("Parse(%q): %s", in, err)
		}
		if got := Format(rngs); got != in {
			t.Errorf("Format(Parse(%q)) = %q", in, got)
		}
	}
}

// TestParseVolumesShared runs the cases gui/frontend/src/volumes.ts runs too
func TestParseVolumesShared(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "volumes.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases struct {
		Parse []struct {
			In      string                  `json:"in"`
			Volumes map[string][][2]float64 `json:"volumes"`
			Error   string                  `json:"error"`
		} `json:"parse"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tt := range cases.Parse {
		got, err := ParseVolumes(tt.In)
		if tt.Error != "" {
			if err == nil || !strings.Contains(err.Error(), tt.Error) {
				t.Errorf("ParseVolumes(%q) error = %v, want one containing %q", tt.In, err, tt.Error)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseVolumes(%q) error = %v", tt.In, err)
			continue
		}
		want := map[string][][2]float64{}
		for i, g := range got {
			for _, r := range g {
				n := strconv.Itoa(i + 1)
				want[n] = append(want[n], [2]float64{r.Begin, r.End})
			}
		}
		if !reflect.DeepEqual(want, tt.Volumes) {
			t.Errorf("ParseVolumes(%q) = %v, want %v", tt.In, want, tt.Volumes)
		}
	}
}
