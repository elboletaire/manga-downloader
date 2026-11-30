// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elboletaire/manga-downloader/grabber"
	"github.com/elboletaire/manga-downloader/packer"
	"github.com/elboletaire/manga-downloader/ranges"
)

// chapters builds a sorted listing out of number/volume pairs
func chapters(pairs ...float64) grabber.Filterables {
	var out grabber.Filterables
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, &grabber.Chapter{Number: pairs[i], Volume: int(pairs[i+1])})
	}
	return out
}

func numbers(f grabber.Filterables) []float64 {
	out := []float64{}
	for _, c := range f {
		out = append(out, c.GetNumber())
	}
	return out
}

func TestParseVolumesSpec(t *testing.T) {
	if spec, err := ParseVolumes(" "); spec != nil || err != nil {
		t.Errorf("empty: got %v, %v; want nil, nil", spec, err)
	}
	if spec, err := ParseVolumes("AUTO"); err != nil || !spec.Auto {
		t.Errorf("auto: got %+v, %v", spec, err)
	}
	if spec, err := ParseVolumes("Parts"); err != nil || !spec.Parts {
		t.Errorf("parts: got %+v, %v", spec, err)
	}
	if spec, err := ParseVolumes("1-7/8"); err != nil || len(spec.Groups) != 2 {
		t.Errorf("groups: got %+v, %v", spec, err)
	}
	if _, err := ParseVolumes("1-7/5"); err == nil {
		t.Error("overlap: want an error")
	}
}

func TestGroupVolumes(t *testing.T) {
	list := chapters(1, 1, 2, 1, 2.5, 0, 3, 2, 4, 2, 5, 0, 6, 4)
	tests := []struct {
		name    string
		spec    string
		want    map[int][]float64
		loose   []float64
		wantErr error
	}{
		{"auto", "auto", map[int][]float64{1: {1, 2}, 2: {3, 4}, 4: {6}}, []float64{2.5, 5}, nil},
		{"explicit", "1-2/3-4", map[int][]float64{1: {1, 2}, 2: {3, 4}}, []float64{2.5, 5, 6}, nil},
		{"decimals and commas", "1-2.5,6/3", map[int][]float64{1: {1, 2, 2.5, 6}, 2: {3}}, []float64{4, 5}, nil},
		{"empty group keeps numbering", "1-2//3-6", map[int][]float64{1: {1, 2}, 3: {3, 4, 5, 6}}, []float64{2.5}, nil},
		{"group matching nothing", "1-2/100-200", map[int][]float64{1: {1, 2}}, []float64{2.5, 3, 4, 5, 6}, nil},
	}
	for _, tt := range tests {
		spec, err := ParseVolumes(tt.spec)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		vols, loose, err := GroupVolumes(list, spec)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		got := map[int][]float64{}
		var order []int
		for _, v := range vols {
			got[v.Number] = numbers(v.Chapters)
			order = append(order, v.Number)
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: volumes = %v, want %v", tt.name, got, tt.want)
		}
		if !sort.IntsAreSorted(order) {
			t.Errorf("%s: volumes out of order: %v", tt.name, order)
		}
		if !reflect.DeepEqual(numbers(loose), tt.loose) {
			t.Errorf("%s: loose = %v, want %v", tt.name, numbers(loose), tt.loose)
		}
	}

	if _, _, err := GroupVolumes(chapters(1, 0, 2, 0), &VolumeSpec{Auto: true}); !errors.Is(err, ErrNoVolumes) {
		t.Errorf("auto without volumes: got %v, want ErrNoVolumes", err)
	}
}

// part is a listing entry for one part of a chapter made by group
func part(number float64, name, group string) *grabber.Chapter {
	c := &grabber.Chapter{Number: number, Label: grabber.Label{Style: grabber.LabelNumbered, Part: name}}
	c.SetGroups(group)
	return c
}

func TestGroupVolumesParts(t *testing.T) {
	list := grabber.Filterables{
		part(18, "", "A"),
		part(19, "1", "A"),
		part(19, "2", "A"),
		part(19, "1", "B"),
		part(20, "", "A"),
		part(21, "1", "A"),
		part(21, "2", "A"),
	}
	vols, loose, err := GroupVolumes(list, &VolumeSpec{Parts: true})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range vols {
		if !v.Parts {
			t.Errorf("volume %d isn't marked as parts", v.Number)
		}
		got = append(got, fmt.Sprintf("%d:%v", v.Number, numbers(v.Chapters)))
	}
	if want := []string{"19:[19 19]", "21:[21 21]"}; !reflect.DeepEqual(got, want) {
		t.Errorf("volumes = %v, want %v", got, want)
	}
	// a chapter no other shares its number and group with, the other group's
	// 19 included, is packed on its own
	if want := []float64{18, 19, 20}; !reflect.DeepEqual(numbers(loose), want) {
		t.Errorf("loose = %v, want %v", numbers(loose), want)
	}
	// the parts come in part order
	if v := vols[0]; v.Chapters[0].(*grabber.Chapter).Label.Part != "1" || v.Chapters[1].(*grabber.Chapter).Label.Part != "2" {
		t.Errorf("parts out of listing order: %v", v.Chapters)
	}
}

// TestGroupVolumesPartsUnnumbered keeps the chapters without a number apart,
// where they'd all share the number 0, and still merges a numbered 0's parts
func TestGroupVolumesPartsUnnumbered(t *testing.T) {
	unnumbered := func(title string) *grabber.Chapter {
		c := part(0, "", "A")
		c.Title = title
		c.Label.Style = grabber.LabelUnnumbered
		return c
	}
	list := grabber.Filterables{
		unnumbered("特別イラスト"),
		unnumbered("単行本告知"),
		part(0, "1", "A"),
		part(0, "2", "A"),
	}
	vols, loose, err := GroupVolumes(list, &VolumeSpec{Parts: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(vols) != 1 || !reflect.DeepEqual(numbers(vols[0].Chapters), []float64{0, 0}) {
		t.Errorf("volumes = %v, want the numbered 0's two parts", vols)
	}
	if len(loose) != 2 || loose[0] != list[0] || loose[1] != list[1] {
		t.Errorf("loose = %v, want the two unnumbered chapters", loose)
	}
}

// TestGroupVolumesPartsShared runs the parts cases gui/frontend/src/volumes.test.ts
// runs too
func TestGroupVolumesPartsShared(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "ranges", "testdata", "volumes.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases struct {
		Parts []struct {
			Name     string `json:"name"`
			Chapters []struct {
				Number     float64 `json:"number"`
				Part       string  `json:"part"`
				Title      string  `json:"title"`
				Group      string  `json:"group"`
				Language   string  `json:"language"`
				Unnumbered bool    `json:"unnumbered"`
			} `json:"chapters"`
			Want [][]int `json:"want"`
		} `json:"parts"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tt := range cases.Parts {
		var list grabber.Filterables
		for _, c := range tt.Chapters {
			style := grabber.LabelNumbered
			if c.Unnumbered {
				style = grabber.LabelUnnumbered
			}
			ch := &grabber.Chapter{Number: c.Number, Title: c.Title, Language: c.Language, Label: grabber.Label{Style: style, Part: c.Part}}
			ch.SetGroups(c.Group)
			list = append(list, ch)
		}
		vols, loose, err := GroupVolumes(list, &VolumeSpec{Parts: true})
		if err != nil {
			t.Fatalf("%s: %v", tt.Name, err)
		}
		// each file as the indices of its chapters in file order, a loose chapter being a file of its own
		var files [][]int
		index := func(f grabber.Filterable) int {
			for i, ch := range list {
				if ch == f {
					return i
				}
			}
			return -1
		}
		for _, v := range vols {
			var file []int
			for _, ch := range v.Chapters {
				file = append(file, index(ch))
			}
			files = append(files, file)
		}
		for _, ch := range loose {
			files = append(files, []int{index(ch)})
		}
		sort.Slice(files, func(i, j int) bool { return files[i][0] < files[j][0] })
		if !reflect.DeepEqual(files, tt.Want) {
			t.Errorf("%s: files = %v, want %v", tt.Name, files, tt.Want)
		}
	}
}

func TestSiteVolumes(t *testing.T) {
	tests := []struct {
		name string
		list grabber.Filterables
		want string
	}{
		{"none", chapters(1, 0, 2, 0), ""},
		{"contiguous", chapters(1, 1, 2, 1, 3, 2, 4, 2), "1-2/3-4"},
		{"single chapter volume", chapters(1, 1, 2, 2), "1/2"},
		{"loose chapter breaks the run", chapters(1, 1, 1.5, 0, 2, 1, 3, 2), "1,2/3"},
		{"missing volume is named", chapters(1, 1, 2, 3, 3, 4), "1/3:2/3"},
		{"first volume isn't 1", chapters(112, 16, 113, 16, 114, 16), "16:112-114"},
		{"late start and a gap", chapters(1, 2, 2, 3, 3, 6), "2:1/2/6:3"},
		{"loose tail", chapters(1, 1, 2, 1, 3, 0, 4, 0), "1-2"},
		{"repeated number across volumes", chapters(1, 1, 1, 2, 2, 1, 2, 2), ""},
		{"mixed volume tags on one number", chapters(1, 1, 2, 1, 2, 0, 3, 1), ""},
	}
	for _, tt := range tests {
		got := SiteVolumes(tt.list)
		if got != tt.want {
			t.Errorf("%s: SiteVolumes = %q, want %q", tt.name, got, tt.want)
			continue
		}
		if got == "" {
			continue
		}
		// what it writes must parse back into the same grouping
		spec, err := ParseVolumes(got)
		if err != nil {
			t.Errorf("%s: %q doesn't parse: %v", tt.name, got, err)
		}
		// each chapter lands in its site volume (the first one, for a number
		// listed twice, as groups can't overlap)
		owner := map[float64]int{}
		for _, chap := range tt.list {
			if v := grabber.VolumeOf(chap); v > 0 {
				if _, ok := owner[chap.GetNumber()]; !ok {
					owner[chap.GetNumber()] = v
				}
			}
		}
		for _, chap := range tt.list {
			if g := groupOf(chap.GetNumber(), spec.Groups); g != owner[chap.GetNumber()] {
				t.Errorf("%s: %q puts chapter %v in volume %d, the site in %d", tt.name, got, chap.GetNumber(), g, owner[chap.GetNumber()])
			}
		}
	}
}

func TestValidateVolumes(t *testing.T) {
	tests := []struct {
		volumes string
		bundle  bool
		ok      bool
	}{
		{"", true, true},
		{"auto", false, true},
		{"1-7/8-16", false, true},
		{"1-7/6-16", false, false},
		{"1-7/x", false, false},
		{"auto", true, false},
		{"1-7", true, false},
	}
	for _, tt := range tests {
		s := &grabber.Settings{Format: packer.FormatCBZ, ConvertImages: grabber.ConvertImagesDefault, JPEGQuality: grabber.JPEGQualityDefault, Volumes: tt.volumes, Bundle: tt.bundle}
		_, err := Validate(s)
		if (err == nil) != tt.ok {
			t.Errorf("Validate(volumes %q, bundle %v) = %v, want ok %v", tt.volumes, tt.bundle, err, tt.ok)
		}
		var se *SettingError
		if err != nil && (!errors.As(err, &se) || se.Setting != "volumes") {
			t.Errorf("Validate(volumes %q): %v is not a volumes SettingError", tt.volumes, err)
		}
	}
}

// The one-file-per-chapter spellings are the empty value after Validate, which
// refuses true, on and yes with a message pointing at auto
func TestValidateNoVolumes(t *testing.T) {
	tests := []struct {
		volumes string
		want    string
	}{
		{"no", ""},
		{" No ", ""},
		{"NONE", ""},
		{"off", ""},
		{"False", ""},
		{"", ""},
		{"auto", "auto"},
		{"parts", "parts"},
		{"1-7/8-16", "1-7/8-16"},
		{"16:112-114", "16:112-114"},
	}
	for _, tt := range tests {
		s := &grabber.Settings{Format: packer.FormatCBZ, ConvertImages: grabber.ConvertImagesDefault, JPEGQuality: grabber.JPEGQualityDefault, Volumes: tt.volumes}
		if _, err := Validate(s); err != nil {
			t.Errorf("Validate(volumes %q): %v", tt.volumes, err)
		}
		if s.Volumes != tt.want {
			t.Errorf("Validate(volumes %q) left %q, want %q", tt.volumes, s.Volumes, tt.want)
		}
	}

	// bundling refuses a volume spec, not one of the no spellings
	bundle := &grabber.Settings{Format: packer.FormatCBZ, ConvertImages: grabber.ConvertImagesDefault, JPEGQuality: grabber.JPEGQualityDefault, Volumes: "No", Bundle: true}
	if _, err := Validate(bundle); err != nil {
		t.Errorf("Validate(volumes no, bundle) = %v", err)
	}

	for _, value := range []string{"true", "on", "yes"} {
		s := &grabber.Settings{Format: packer.FormatCBZ, ConvertImages: grabber.ConvertImagesDefault, JPEGQuality: grabber.JPEGQualityDefault, Volumes: value}
		_, err := Validate(s)
		var se *SettingError
		if !errors.As(err, &se) || se.Setting != "volumes" {
			t.Fatalf("Validate(volumes %q) = %v, want a volumes SettingError", value, err)
		}
		if !strings.Contains(err.Error(), `use "auto" for the site's volumes`) {
			t.Errorf("Validate(volumes %q) = %q, want it to point at auto", value, err)
		}
	}
}

// The auto hint only follows a lone word; a range error keeps its own text
func TestParseVolumesHint(t *testing.T) {
	for _, value := range []string{"yes", "atuo"} {
		if _, err := ParseVolumes(value); err == nil || !strings.Contains(err.Error(), `(use "auto" for the site's volumes)`) {
			t.Errorf("ParseVolumes(%q) = %v, want the auto hint", value, err)
		}
	}
	for _, value := range []string{"1-x", "1-7/1-9"} {
		if _, err := ParseVolumes(value); err == nil || strings.Contains(err.Error(), "auto") {
			t.Errorf("ParseVolumes(%q) = %v, want no auto hint", value, err)
		}
	}
	if _, err := ParseVolumes("1-5/5-9"); err == nil || err.Error() != "volumes 1 and 2 overlap (1-5 and 5-9)" {
		t.Errorf("ParseVolumes(overlap) = %v", err)
	}
}

// --volumes no packs one file per chapter, exactly as the empty value does
func TestDownloadVolumesNo(t *testing.T) {
	var written [][]string
	for _, volumes := range []string{"", "no", " None ", "off", "FALSE"} {
		site := newFakeSite(t,
			fakeChapter{number: 1, pages: 2},
			fakeChapter{number: 2, pages: 1},
			fakeChapter{number: 3, pages: 1},
		)
		series, dir := newSeries(t, site, false)
		site.Settings.Volumes = volumes
		if _, err := Validate(site.Settings); err != nil {
			t.Fatalf("Validate(volumes %q): %v", volumes, err)
		}
		rec := &recorder{}
		if _, err := series.Download(context.Background(), listed(site), nil, "", rec); err != nil {
			t.Fatalf("Download(volumes %q): %v", volumes, err)
		}
		if rec.count("volume-") != 0 {
			t.Errorf("volume events for volumes %q: %q", volumes, rec.events)
		}
		written = append(written, basenames(cbzFiles(t, dir)))
	}
	want := []string{"Test Series 1 - Chapter 1.cbz", "Test Series 2 - Chapter 2.cbz", "Test Series 3 - Chapter 3.cbz"}
	for i, files := range written {
		if !reflect.DeepEqual(files, want) {
			t.Errorf("spelling %d wrote %q, want %q", i, files, want)
		}
	}
}

// basenames returns the sorted file names of paths
func basenames(paths []string) []string {
	out := []string{}
	for _, p := range paths {
		out = append(out, filepath.Base(p))
	}
	sort.Strings(out)
	return out
}

func TestDownloadVolumes(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 2},
		fakeChapter{number: 2, pages: 1},
		fakeChapter{number: 3, pages: 1},
		fakeChapter{number: 4, pages: 1},
		fakeChapter{number: 5, pages: 1},
	)
	series, dir := newSeries(t, site, false)
	site.Settings.Volumes = "1-2/3-4"
	rec := &recorder{}

	name, err := series.Download(context.Background(), listed(site), nil, "", rec)
	if err != nil || name != "" {
		t.Fatalf("Download = %q, %v", name, err)
	}

	// no totals loop: each chapter is fetched once, unlike a bundle's
	if site.fetches != 5 {
		t.Errorf("FetchChapter called %d times, want 5", site.fetches)
	}
	if got := rec.events[:2]; !reflect.DeepEqual(got, []string{"volume-start 1", "volume-start 2"}) {
		t.Errorf("first events %q, want both volumes announced first", got)
	}
	want := []string{
		"volume-start 1", "volume-start 2",
		// each chapter is half of its volume's download share (0.8), whatever its pages
		"volume-chapter 1 1", "started 1", "page 1 0", "volume-progress 1 0.200", "page 1 1", "volume-progress 1 0.400", "downloaded 1",
		"volume-chapter 1 2", "started 2", "page 2 0", "volume-progress 1 0.800", "downloaded 2",
		"volume-packing 1", "volume-progress 1 0.867", "volume-progress 1 0.933", "volume-progress 1 1.000", "volume-packed 1 Test Series Vol. 01 (1-2).cbz",
		"volume-chapter 2 3", "started 3", "page 3 0", "volume-progress 2 0.400", "downloaded 3",
		"volume-chapter 2 4", "started 4", "page 4 0", "volume-progress 2 0.800", "downloaded 4",
		"volume-packing 2", "volume-progress 2 0.900", "volume-progress 2 1.000", "volume-packed 2 Test Series Vol. 02 (3-4).cbz",
		"started 5", "page 5 0", "archived 5", "packed 5",
	}
	if strings.Join(rec.events, "|") != strings.Join(want, "|") {
		t.Errorf("events:\n got %q\nwant %q", rec.events, want)
	}

	files := basenames(cbzFiles(t, dir))
	if wantFiles := []string{"Test Series 5 - Chapter 5.cbz", "Test Series Vol. 01 (1-2).cbz", "Test Series Vol. 02 (3-4).cbz"}; !reflect.DeepEqual(files, wantFiles) {
		t.Errorf("wrote %q, want %q", files, wantFiles)
	}
	entries := zipEntries(t, filepath.Join(dir, "Test Series Vol. 01 (1-2).cbz"))
	if wantEntries := []string{"Chapter 0001/000.png", "Chapter 0001/001.png", "Chapter 0002/000.png"}; !reflect.DeepEqual(entries, wantEntries) {
		t.Errorf("volume 1 holds %q, want %q", entries, wantEntries)
	}
}

func TestDownloadVolumesParts(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 18, pages: 1, group: "A"},
		fakeChapter{number: 19, part: "1", pages: 1, group: "A"},
		fakeChapter{number: 19, part: "2", pages: 2, group: "A"},
		fakeChapter{number: 20, pages: 1, group: "A"},
	)
	series, dir := newSeries(t, site, false)
	site.Settings.Volumes = "parts"
	rec := &recorder{}

	if _, err := series.Download(context.Background(), listed(site), nil, "", rec); err != nil {
		t.Fatal(err)
	}
	// the parts of 19 make one file named as their chapter, the chapters on
	// their own keep their chapter names
	files := basenames(cbzFiles(t, dir))
	if want := []string{"Test Series 18 - Chapter 18 [A].cbz", "Test Series 19 - Chapter 19 [A].cbz", "Test Series 20 - Chapter 20 [A].cbz"}; !reflect.DeepEqual(files, want) {
		t.Errorf("wrote %q, want %q", files, want)
	}
	if n := rec.count("volume-start"); n != 1 {
		t.Errorf("%d volumes started, want the one of the parts", n)
	}
	// each part is a folder, in the order the site lists them
	entries := zipEntries(t, filepath.Join(dir, "Test Series 19 - Chapter 19 [A].cbz"))
	if want := []string{"Chapter 0019/000.png", "Chapter 0019 (2)/000.png", "Chapter 0019 (2)/001.png"}; !reflect.DeepEqual(entries, want) {
		t.Errorf("parts file holds %q, want %q", entries, want)
	}
}

// parts listed out of order (newest first, and "10" before "2") still merge in
// part order, which reversing the listing alone wouldn't give
func TestDownloadVolumesPartsListingOrder(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 19, part: "2", pages: 2, group: "A"},
		fakeChapter{number: 19, part: "10", pages: 3, group: "A"},
		fakeChapter{number: 19, part: "1", pages: 1, group: "A"},
	)
	series, dir := newSeries(t, site, false)
	site.Settings.Volumes = "parts"

	if _, err := series.Download(context.Background(), listed(site), nil, "", &recorder{}); err != nil {
		t.Fatal(err)
	}
	entries := zipEntries(t, filepath.Join(dir, "Test Series 19 - Chapter 19 [A].cbz"))
	want := []string{
		"Chapter 0019/000.png",
		"Chapter 0019 (2)/000.png", "Chapter 0019 (2)/001.png",
		"Chapter 0019 (3)/000.png", "Chapter 0019 (3)/001.png", "Chapter 0019 (3)/002.png",
	}
	if !reflect.DeepEqual(entries, want) {
		t.Errorf("parts file holds %q, want %q", entries, want)
	}
}

// the parts of a chapter are named by their shared title, or by the number
// alone when the parts' titles differ
func TestDownloadVolumesPartsTitle(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 19, part: "1", title: "Shared", pages: 1, group: "A"},
		fakeChapter{number: 19, part: "2", title: "Shared", pages: 1, group: "A"},
		fakeChapter{number: 21, part: "1", title: "First", pages: 1, group: "A"},
		fakeChapter{number: 21, part: "2", title: "Second", pages: 1, group: "A"},
	)
	series, dir := newSeries(t, site, false)
	site.Settings.Volumes = "parts"

	if _, err := series.Download(context.Background(), listed(site), nil, "", &recorder{}); err != nil {
		t.Fatal(err)
	}
	files := basenames(cbzFiles(t, dir))
	if want := []string{"Test Series 19 - Shared [A].cbz", "Test Series 21 - Chapter 21 [A].cbz"}; !reflect.DeepEqual(files, want) {
		t.Errorf("wrote %q, want %q", files, want)
	}
}

func TestDownloadVolumesAuto(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 1, volume: 3},
		fakeChapter{number: 2, pages: 1, volume: 3},
		fakeChapter{number: 3, pages: 1},
	)
	series, dir := newSeries(t, site, false)
	site.Settings.Volumes = "auto"
	// the loose chapter's name gets the volume its listing has, none here
	site.Settings.FilenameTemplate = "{{.Series}} v{{.Volume}} c{{.Number}}"

	if _, err := series.Download(context.Background(), listed(site), nil, "", &recorder{}); err != nil {
		t.Fatal(err)
	}
	// a custom template names the volumes too, with the volume's chapters as .Number
	files := basenames(cbzFiles(t, dir))
	if want := []string{"Test Series v0 c3.cbz", "Test Series v3 c1-2.cbz"}; !reflect.DeepEqual(files, want) {
		t.Errorf("wrote %q, want %q", files, want)
	}
}

func TestDownloadChapterNameGetsListedVolume(t *testing.T) {
	site := newFakeSite(t, fakeChapter{number: 7, pages: 1, volume: 2})
	series, dir := newSeries(t, site, false)
	site.Settings.FilenameTemplate = `{{.Series}} v{{printf "%02d" .Volume}} c{{.Number}}`

	if _, err := series.Download(context.Background(), listed(site), nil, "", &recorder{}); err != nil {
		t.Fatal(err)
	}
	if files := basenames(cbzFiles(t, dir)); !reflect.DeepEqual(files, []string{"Test Series v02 c7.cbz"}) {
		t.Errorf("wrote %q, want the listed volume in the chapter's name", files)
	}
}

func TestDownloadVolumesAutoWithoutVolumes(t *testing.T) {
	site := newFakeSite(t, fakeChapter{number: 1, pages: 1})
	series, dir := newSeries(t, site, false)
	site.Settings.Volumes = "auto"
	rec := &recorder{}

	_, err := series.Download(context.Background(), listed(site), nil, "", rec)
	var se *SettingError
	if !errors.As(err, &se) || !errors.Is(err, ErrNoVolumes) {
		t.Fatalf("got %v, want a SettingError wrapping ErrNoVolumes", err)
	}
	if site.fetches != 0 || len(rec.events) != 0 || len(cbzFiles(t, dir)) != 0 {
		t.Errorf("failed after starting: %d fetches, events %q", site.fetches, rec.events)
	}
}

func TestDownloadVolumesBrokenTemplate(t *testing.T) {
	site := newFakeSite(t, fakeChapter{number: 1, pages: 1})
	series, _ := newSeries(t, site, false)
	site.Settings.Volumes = "1"
	site.Settings.FilenameTemplate = "{{.Nope}}"

	_, err := series.Download(context.Background(), listed(site), nil, "", &recorder{})
	var se *SettingError
	if !errors.As(err, &se) || se.Setting != "filename-template" || site.fetches != 0 {
		t.Fatalf("got %v after %d fetches, want a filename-template SettingError before any", err, site.fetches)
	}
}

func TestDownloadVolumesFailingChapters(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 1, fail: map[int]bool{0: true}},
		fakeChapter{number: 2, pages: 1},
		fakeChapter{number: 3, pages: 1, fail: map[int]bool{0: true}},
	)
	series, dir := newSeries(t, site, false)
	site.Settings.Volumes = "1-2/3"
	rec := &recorder{}

	if _, err := series.Download(context.Background(), listed(site), nil, "", rec); err != nil {
		t.Fatal(err)
	}
	// volume 1 goes on without its failed chapter; volume 2 has nothing left
	if rec.count("volume-packed 1") != 1 {
		t.Errorf("volume 1 not packed: %q", rec.events)
	}
	if rec.count("volume-failed 2 "+ErrEmptyVolume.Error()) != 1 {
		t.Errorf("volume 2 not reported empty: %q", rec.events)
	}
	if rec.count("volume-packing 2") != 0 {
		t.Errorf("empty volume 2 was packed: %q", rec.events)
	}
	if files := basenames(cbzFiles(t, dir)); !reflect.DeepEqual(files, []string{"Test Series Vol. 01 (2).cbz"}) {
		t.Errorf("wrote %q, want volume 1 alone", files)
	}
	if entries := zipEntries(t, filepath.Join(dir, "Test Series Vol. 01 (2).cbz")); !reflect.DeepEqual(entries, []string{"Chapter 0002/000.png"}) {
		t.Errorf("volume 1 holds %q", entries)
	}
}

func TestDownloadVolumesCancelled(t *testing.T) {
	site := newFakeSite(t, fakeChapter{number: 1, pages: 1}, fakeChapter{number: 2, pages: 1})
	series, dir := newSeries(t, site, false)
	site.Settings.Volumes = "1-2"
	rec := &recorder{}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := series.Download(ctx, listed(site), nil, "", rec); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
	// the volume is announced, then closed as cancelled, never packed
	want := []string{"volume-start 1", "volume-failed 1 " + context.Canceled.Error()}
	if !reflect.DeepEqual(rec.events, want) {
		t.Errorf("events %q, want %q", rec.events, want)
	}
	if len(cbzFiles(t, dir)) != 0 {
		t.Error("a cancelled volume was written")
	}
}

// cancelOnDownloaded cancels the run once a chapter is downloaded
type cancelOnDownloaded struct {
	*recorder
	cancel context.CancelFunc
}

func (r *cancelOnDownloaded) Downloaded(c *grabber.Chapter) {
	r.recorder.Downloaded(c)
	r.cancel()
}

// A run cancelled while one of a volume's chapters is still going packs no
// part of the volume: the other chapter fails with the cancel, which would
// otherwise complete the volume with a gap
func TestDownloadVolumesCancelledMidRunPacksNothing(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 1},
		// a 429 waits out its Retry-After, which only the cancel ends
		fakeChapter{number: 2, pages: 1, limited: map[int]bool{0: true}})
	site.Settings.MaxConcurrency = grabber.MaxConcurrency{Chapters: 2, Pages: 1}
	site.Settings.Volumes = "1-2"
	site.Settings.Retry = 1
	series, dir := newSeries(t, site, false)

	ctx, cancel := context.WithCancel(context.Background())
	rec := &cancelOnDownloaded{recorder: &recorder{}, cancel: cancel}
	if _, err := series.Download(ctx, listed(site), nil, "", rec); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
	if rec.count("volume-packing 1") != 0 {
		t.Errorf("cancelled volume was packed: %q", rec.events)
	}
	if len(cbzFiles(t, dir)) != 0 {
		t.Errorf("a cancelled run wrote a volume with a gap: %q", rec.events)
	}
}

// cancelOnStarted cancels the run once want chapters have started
type cancelOnStarted struct {
	*recorder
	cancel  context.CancelFunc
	want    int32
	started atomic.Int32
}

func (r *cancelOnStarted) Started(c *grabber.Chapter) {
	r.recorder.Started(c)
	if r.started.Add(1) == r.want {
		r.cancel()
	}
}

// A cancel after both chapters of a volume have started doesn't cost it: they
// finish, so the volume is packed, and the run still reports the cancel
func TestDownloadVolumesCancelledAfterChaptersStartedPacksCompleteVolume(t *testing.T) {
	site := newFakeSite(t, fakeChapter{number: 1, pages: 1}, fakeChapter{number: 2, pages: 1})
	site.Settings.MaxConcurrency = grabber.MaxConcurrency{Chapters: 2, Pages: 1}
	site.Settings.Volumes = "1-2"
	series, dir := newSeries(t, site, false)

	ctx, cancel := context.WithCancel(context.Background())
	rec := &cancelOnStarted{recorder: &recorder{}, cancel: cancel, want: 2}
	if _, err := series.Download(ctx, listed(site), nil, "", rec); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
	if rec.count("volume-packed 1 Test Series Vol. 01 (1-2).cbz") != 1 {
		t.Errorf("complete volume not packed: %q", rec.events)
	}
	if files := basenames(cbzFiles(t, dir)); !reflect.DeepEqual(files, []string{"Test Series Vol. 01 (1-2).cbz"}) {
		t.Errorf("wrote %q, want the complete volume", files)
	}
}

func TestDownloadVolumesIgnoredWhenBundling(t *testing.T) {
	// Validate refuses the pair; Download, given it anyway, bundles as asked
	site := newFakeSite(t, fakeChapter{number: 1, pages: 1})
	series, _ := newSeries(t, site, true)
	site.Settings.Volumes = "1"
	rec := &recorder{}

	if _, err := series.Download(context.Background(), listed(site), nil, "1", rec); err != nil {
		t.Fatal(err)
	}
	if rec.count("volume-") != 0 {
		t.Errorf("volume events in bundle mode: %q", rec.events)
	}
}

func TestDownloadVolumesAllSkipped(t *testing.T) {
	site := newFakeSite(t, fakeChapter{number: 1, pages: 1}, fakeChapter{number: 2, pages: 1})
	series, dir := newSeries(t, site, false)
	site.Settings.Volumes = "1-2"
	rec := &recorder{}

	// every page of both chapters is excluded: the volume is skipped, not failed
	if _, err := series.Download(context.Background(), listed(site), []ranges.Range{{Begin: 1, End: 1}}, "", rec); err != nil {
		t.Fatal(err)
	}
	if rec.count("volume-failed 1 "+ErrSkippedVolume.Error()) != 1 || rec.count("skipped") != 2 {
		t.Errorf("events %q, want both chapters skipped and the volume reported skipped", rec.events)
	}
	if len(cbzFiles(t, dir)) != 0 {
		t.Error("an empty volume was written")
	}
}

// TestDownloadVolumesProgressNeverGoesBack replays a concurrent multi-volume
// run, with chapters of uneven length, one that fails to download and one
// that can't be fetched, and checks each volume's progress only ever moves
// forward. Its total used to grow as each chapter started, which pulled the
// bars back every time.
func TestDownloadVolumesProgressNeverGoesBack(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 7, volume: 1},
		fakeChapter{number: 2, pages: 2, volume: 1},
		fakeChapter{number: 3, pages: 5, volume: 1, fail: map[int]bool{4: true}},
		fakeChapter{number: 4, pages: 1, volume: 2},
		fakeChapter{number: 5, pages: 9, volume: 2},
		fakeChapter{number: 6, pages: 3, volume: 3},
	)
	site.Settings.MaxConcurrency = grabber.MaxConcurrency{Chapters: 3, Pages: 4}
	series, _ := newSeries(t, site, false)
	site.Settings.Volumes = "auto"
	rec := &recorder{}

	// chapter 7 is listed in volume 3 but the site can't fetch it
	chapters := append(listed(site), &grabber.Chapter{Number: 7, Volume: 3})
	if _, err := series.Download(context.Background(), chapters, nil, "", rec); err != nil {
		t.Fatal(err)
	}

	last := map[int]float64{}
	ended := map[int]string{}
	for _, e := range rec.events {
		var vol int
		var f float64
		if n, _ := fmt.Sscanf(e, "volume-progress %d %f", &vol, &f); n == 2 {
			if ended[vol] != "" {
				t.Errorf("volume %d moved to %.3f after it ended", vol, f)
			}
			if f <= last[vol] || f > 1 {
				t.Errorf("volume %d went from %.3f to %.3f", vol, last[vol], f)
			}
			last[vol] = f
			continue
		}
		if n, _ := fmt.Sscanf(e, "volume-packed %d", &vol); n == 1 {
			ended[vol] = "packed"
		}
		if n, _ := fmt.Sscanf(e, "volume-failed %d", &vol); n == 1 {
			ended[vol] = "failed"
		}
	}
	for vol := 1; vol <= 3; vol++ {
		if ended[vol] != "packed" || last[vol] != 1 {
			t.Errorf("volume %d ended %q at %.3f, want packed at 1", vol, ended[vol], last[vol])
		}
	}
}

// TestSiteVolumesShared runs the cases gui/frontend/src/volumes.ts runs too
func TestSiteVolumesShared(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "ranges", "testdata", "volumes.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases struct {
		Site []struct {
			Name     string       `json:"name"`
			Chapters [][2]float64 `json:"chapters"`
			Want     string       `json:"want"`
			Listed   int          `json:"listed"`
		} `json:"site"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tt := range cases.Site {
		var pairs []float64
		for _, c := range tt.Chapters {
			pairs = append(pairs, c[0], c[1])
		}
		if got := SiteVolumes(chapters(pairs...)); got != tt.Want {
			t.Errorf("%s: SiteVolumes = %q, want %q", tt.Name, got, tt.Want)
		}
		if got := ListedVolumes(chapters(pairs...)); got != tt.Listed {
			t.Errorf("%s: ListedVolumes = %d, want %d", tt.Name, got, tt.Listed)
		}
	}
}

// pacedFakeSite is a fakeSite that paces its pages, like a site whose image
// servers limit the request rate
type pacedFakeSite struct {
	*fakeSite
	waits atomic.Int32
}

func (p *pacedFakeSite) WaitPage() { p.waits.Add(1) }

// Volume runs download through the same page path as the others: a
// PagePacer site paces every page of every volume
func TestDownloadVolumesPacesPages(t *testing.T) {
	site := newFakeSite(t,
		fakeChapter{number: 1, pages: 2},
		fakeChapter{number: 2, pages: 1},
		fakeChapter{number: 3, pages: 3},
	)
	_, dir := newSeries(t, site, false)
	site.Settings.Volumes = "1-2/3"
	paced := &pacedFakeSite{fakeSite: site}
	series := &Series{Site: paced, Title: "Test Series", settings: site.Settings}

	if _, err := series.Download(context.Background(), listed(site), nil, "", &recorder{}); err != nil {
		t.Fatalf("Download: %v", err)
	}
	if got := paced.waits.Load(); got != 6 {
		t.Errorf("WaitPage called %d times, want once per page (6)", got)
	}
	if n := len(cbzFiles(t, dir)); n != 2 {
		t.Errorf("wrote %d volumes, want 2", n)
	}
}

// A volume chapter waiting out a 429's Retry-After stops waiting when the
// run is cancelled, instead of holding Download for a minute
func TestDownloadVolumesCancelDuringRateLimit(t *testing.T) {
	site := newFakeSite(t, fakeChapter{number: 1, pages: 1, limited: map[int]bool{0: true}})
	_, dir := newSeries(t, site, false)
	site.Settings.Volumes = "1"
	site.Settings.Retry = 1
	series := &Series{Site: site, Title: "Test Series", settings: site.Settings}

	rec := &failureRecorder{recorder: &recorder{}}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(200*time.Millisecond, cancel)
	start := time.Now()
	if _, err := series.Download(ctx, listed(site), nil, "", rec); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Errorf("Download returned after %v, want right after the cancel", elapsed)
	}
	// the chapter failed in the wait, not on a second 429 after a short one
	if !errors.Is(rec.err, context.Canceled) {
		t.Errorf("chapter failed with %v, want context.Canceled", rec.err)
	}
	if len(cbzFiles(t, dir)) != 0 {
		t.Error("a cancelled volume was written")
	}
}

// failureRecorder keeps the error a chapter's download failed with
type failureRecorder struct {
	*recorder
	err error
}

func (r *failureRecorder) DownloadFailed(c *grabber.Chapter, err error) {
	r.err = err
	r.recorder.DownloadFailed(c, err)
}

// between lists the whole numbers from to to
func between(from, to int) []float64 {
	var out []float64
	for n := from; n <= to; n++ {
		out = append(out, float64(n))
	}
	return out
}

// TestVolumeRangeText writes the packed chapters as the runs they form in the listing
func TestVolumeRangeText(t *testing.T) {
	tests := []struct {
		name    string
		listing []float64
		packed  []float64
		want    string
	}{
		{"typed gap", between(1, 28), append(between(1, 10), between(13, 28)...), "1-10,13-28"},
		{"site has no 11-12", append(between(1, 10), between(13, 28)...), append(between(1, 10), between(13, 28)...), "1-28"},
		{"failed middle chapter", between(1, 3), []float64{1, 3}, "1,3"},
		{"decimals", []float64{1, 2, 3, 7.5, 8}, []float64{1, 2, 3, 7.5}, "1-7.5"},
		{"decimal after a gap", []float64{1, 2, 3, 4, 7.5}, []float64{1, 2, 3, 7.5}, "1-3,7.5"},
		{"one chapter", between(1, 12), []float64{12}, "12"},
		{"two languages share a number", []float64{1, 2, 2, 3}, []float64{1, 2, 3}, "1-3"},
		{"packed chapter not listed", []float64{1, 2}, []float64{1, 5}, ""},
		{"nothing packed", []float64{1, 2}, nil, ""},
	}
	for _, tt := range tests {
		var listing grabber.Filterables
		for _, n := range tt.listing {
			listing = append(listing, &grabber.Chapter{Number: n})
		}
		if got := volumeRangeText(listing, tt.packed); got != tt.want {
			t.Errorf("%s: volumeRangeText = %q, want %q", tt.name, got, tt.want)
		}
	}
}

// TestDownloadVolumeRangeName names the volume file by the runs it packed
func TestDownloadVolumeRangeName(t *testing.T) {
	tests := []struct {
		name     string
		chapters []fakeChapter
		volumes  string
		fail     float64
		want     []string
	}{
		// 11 and 12 are listed but outside the volume, so each is a file of its own
		{"typed gap", fakeRange(1, 28), "1-10,13-28", 0, []string{
			"Test Series 11 - Chapter 11.cbz", "Test Series 12 - Chapter 12.cbz", "Test Series Vol. 01 (1-10,13-28).cbz",
		}},
		{"site has no 11-12", fakeRange(1, 28, 11, 12), "1-28", 0, []string{"Test Series Vol. 01 (1-28).cbz"}},
		{"failed middle chapter", fakeRange(1, 3), "1-3", 2, []string{"Test Series Vol. 01 (1,3).cbz"}},
	}
	for _, tt := range tests {
		chapters := slices.Clone(tt.chapters)
		for i := range chapters {
			if chapters[i].number == tt.fail {
				chapters[i].failFetch = map[int]bool{1: true}
			}
		}
		site := newFakeSite(t, chapters...)
		series, dir := newSeries(t, site, false)
		site.Settings.Volumes = tt.volumes
		series.Chapters = listed(site)

		if _, err := series.Download(context.Background(), listed(site), nil, "", &recorder{}); err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if files := basenames(cbzFiles(t, dir)); !reflect.DeepEqual(files, tt.want) {
			t.Errorf("%s: wrote %q, want %q", tt.name, files, tt.want)
		}
	}
}

// fakeRange returns one-page chapters from to to, without the skipped numbers
func fakeRange(from, to int, skip ...int) []fakeChapter {
	var out []fakeChapter
	for n := from; n <= to; n++ {
		if slices.Contains(skip, n) {
			continue
		}
		out = append(out, fakeChapter{number: float64(n), pages: 1})
	}
	return out
}
