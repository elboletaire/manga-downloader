// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package packer

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/elboletaire/manga-downloader/grabber"
)

func TestFilenameDefaultGroup(t *testing.T) {
	tests := []struct {
		name    string
		group   string
		version int
		want    string
	}{
		{"with group", "Alpha", 1, "Series 5 - Chapter 5 [Alpha]"},
		{"without group", "", 1, "Series 5 - Chapter 5"},
		{"duplicate", "Alpha", 2, "Series 5 - Chapter 5 [Alpha] v2"},
		{"duplicate without group", "", 2, "Series 5 - Chapter 5 v2"},
	}
	for _, tt := range tests {
		chapter := &grabber.Chapter{Number: 5, Title: "Chapter 5", Group: tt.group}
		parts := NewChapterFileTemplateParts("Series", chapter)
		parts.Version = tt.version
		got, err := NewFilenameFromTemplate(FilenameTemplateDefault, parts)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestVolumeTemplateDefaults(t *testing.T) {
	for _, templ := range []string{"", FilenameTemplateDefault, filenameTemplateLegacyDefault} {
		if got := VolumeTemplate(templ); got != FilenameVolumeTemplateDefault {
			t.Errorf("VolumeTemplate(%q) = %q, want the volume default", templ, got)
		}
	}

	parts := NewVolumeFileTemplateParts("Series", 1, "", []*grabber.Chapter{{Number: 1, Group: "Alpha"}})
	got, err := NewFilenameFromTemplate(VolumeTemplate(FilenameTemplateDefault), parts)
	if err != nil {
		t.Fatal(err)
	}
	if got != "Series Vol. 01 (1) [Alpha]" {
		t.Errorf("volume with group: got %q", got)
	}
}

func TestMigrateFilenameTemplate(t *testing.T) {
	if got := MigrateFilenameTemplate(filenameTemplateLegacyDefault); got != FilenameTemplateDefault {
		t.Errorf("legacy default: got %q, want the new default", got)
	}
	custom := "{{.Series}} {{.Number}}"
	if got := MigrateFilenameTemplate(custom); got != custom {
		t.Errorf("custom template: got %q, want it unchanged", got)
	}
}

// TestFilenameLabelUnchanged checks that a chapter with a composed label is named,
// labelled and keyed as one carrying that label as its title, and that
// {{.SiteTitle}} is the site's title alone
func TestFilenameLabelUnchanged(t *testing.T) {
	tests := []struct {
		name      string
		old       string
		chapter   grabber.Chapter
		file      string
		siteTitle string
	}{
		{"no title", "Chapter 12", grabber.Chapter{Number: 12, Label: grabber.Label{Style: grabber.LabelNumbered}}, "Series 12 - Chapter 12", ""},
		{"decimal", "Chapter 10.5", grabber.Chapter{Number: 10.5, Label: grabber.Label{Style: grabber.LabelNumbered}}, "Series 10.5 - Chapter 10.5", ""},
		{"titled", "Dead End", grabber.Chapter{Title: "Dead End", Number: 36, Label: grabber.Label{Style: grabber.LabelNumbered}}, "Series 36 - Dead End", "Dead End"},
		{"site's chapter word", "Capítulo 7: Foo", grabber.Chapter{Title: "Capítulo 7: Foo", Number: 7, Label: grabber.Label{Style: grabber.LabelNumbered}}, "Series 7 - Capítulo 7; Foo", "Capítulo 7; Foo"},
		{"group", "Chapter 3", grabber.Chapter{Number: 3, Group: "Alpha", Label: grabber.Label{Style: grabber.LabelNumbered}}, "Series 3 - Chapter 3 [Alpha]", ""},
		{"prefixed", "Chapter 5 - Foo", grabber.Chapter{Title: "Foo", Number: 5, Label: grabber.Label{Style: grabber.LabelPrefixed}}, "Series 5 - Chapter 5 - Foo", "Foo"},
		{"number first", "Chapter 1 Market", grabber.Chapter{Title: "Market", Number: 1, Label: grabber.Label{Style: grabber.LabelNumberFirst}}, "Series 1 - Chapter 1 Market", "Market"},
		{"number first, no title", "Chapter 10.5", grabber.Chapter{Number: 10.5, Label: grabber.Label{Style: grabber.LabelNumberFirst}}, "Series 10.5 - Chapter 10.5", ""},
		{"site's number text", "Chapter 05", grabber.Chapter{Number: 5, Label: grabber.Label{Style: grabber.LabelNumbered, Number: "05"}}, "Series 5 - Chapter 05", ""},
		{"part", "Chapter 364 Part 2", grabber.Chapter{Number: 364, Label: grabber.Label{Style: grabber.LabelNumbered, Part: "2"}}, "Series 364 - Chapter 364 Part 2", ""},
		{"one-shot", "Chapter", grabber.Chapter{Number: 4, Label: grabber.Label{Style: grabber.LabelUnnumbered}}, "Series 4 - Chapter", ""},
		{"another language", "Capítulo 5", grabber.Chapter{Number: 5, Label: grabber.Label{Style: grabber.LabelNumbered, Lang: "es"}}, "Series 5 - Capítulo 5", ""},
		{"another language, numbered", "Chapitre 3", grabber.Chapter{Number: 3, Label: grabber.Label{Style: grabber.LabelNumbered, Lang: "fr"}}, "Series 3 - Chapitre 3", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := tt.chapter
			before.Title, before.Label = tt.old, grabber.Label{}
			name := func(c *grabber.Chapter) string {
				got, err := NewFilenameFromTemplate(FilenameTemplateDefault, NewChapterFileTemplateParts("Series", c))
				if err != nil {
					t.Fatal(err)
				}
				return got
			}
			after := tt.chapter
			if got, want := name(&after), name(&before); got != want || got != tt.file {
				t.Errorf("file name = %q, want %q (before: %q)", got, tt.file, want)
			}
			if got, want := chapterLabel(&after), chapterLabel(&before); got != want {
				t.Errorf("EPUB label = %q, want %q", got, want)
			}
			if got, want := chapterKey(&after), chapterKey(&before); got != want {
				t.Errorf("EPUB key = %q, want %q", got, want)
			}
			got, err := NewFilenameFromTemplate("{{.SiteTitle}}", NewChapterFileTemplateParts("Series", &after))
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.siteTitle {
				t.Errorf("{{.SiteTitle}} = %q, want %q", got, tt.siteTitle)
			}
		})
	}
}

// oldPaddedTemplate names mangadex chapters as their padded labels did
const oldPaddedTemplate = `{{.Series}} {{.Number}} - Chapter {{pad .Number 4}}{{if .SiteTitle}} {{.SiteTitle}}{{end}}{{if .Group}} [{{.Group}}]{{end}}{{if gt .Version 1}} v{{.Version}}{{end}}`

// TestPadRecreatesPaddedNames checks that pad gives back the names mangadex and
// inmanga chapters got from their zero-padded labels
func TestPadRecreatesPaddedNames(t *testing.T) {
	inmanga := strings.Replace(oldPaddedTemplate, "Chapter", "Capítulo", 1)
	tests := []struct {
		templ   string
		chapter grabber.Chapter
		want    string
	}{
		{oldPaddedTemplate, grabber.Chapter{Title: "Market", Number: 1, Group: "Alpha", Label: grabber.Label{Style: grabber.LabelNumberFirst}}, "Series 1 - Chapter 0001 Market [Alpha]"},
		{oldPaddedTemplate, grabber.Chapter{Number: 5, Group: "O TRANSLATIONS", Label: grabber.Label{Style: grabber.LabelNumberFirst}}, "Series 5 - Chapter 0005 [O TRANSLATIONS]"},
		{oldPaddedTemplate, grabber.Chapter{Title: "La mare dels ous", Number: 1187, Label: grabber.Label{Style: grabber.LabelNumberFirst}}, "Series 1187 - Chapter 1187 La mare dels ous"},
		{inmanga, grabber.Chapter{Number: 999, Label: grabber.Label{Style: grabber.LabelNumbered, Lang: "es"}}, "Series 999 - Capítulo 0999"},
	}
	for _, tt := range tests {
		got, err := NewFilenameFromTemplate(tt.templ, NewChapterFileTemplateParts("Series", &tt.chapter))
		if err != nil {
			t.Fatal(err)
		}
		if got != tt.want {
			t.Errorf("file name = %q, want %q", got, tt.want)
		}
	}
}

func TestPadNumber(t *testing.T) {
	tests := []struct {
		number any
		width  int
		want   string
	}{
		{"5", 4, "0005"},
		{"0", 4, "0000"},
		{"10.5", 4, "0010.5"},
		{"12345", 4, "12345"},
		{"1234", 4, "1234"},
		{"1-7", 2, "01-7"},
		{3, 2, "03"},
		{"", 4, ""},
		{"5", 0, "5"},
	}
	for _, tt := range tests {
		if got := padNumber(tt.number, tt.width); got != tt.want {
			t.Errorf("padNumber(%v, %d) = %q, want %q", tt.number, tt.width, got, tt.want)
		}
	}
	got, err := NewFilenameFromTemplate("{{pad .Number 3}} {{pad .Volume 2}}", FilenameTemplateParts{Number: "7.5", Volume: 3})
	if err != nil || got != "007.5 03" {
		t.Errorf("template pad = %q (%v), want %q", got, err, "007.5 03")
	}
}

func TestBlankTemplateIsTheDefault(t *testing.T) {
	parts := FilenameTemplateParts{Series: "Series", Number: "5", Title: "Chapter 5", Version: 1}
	for _, templ := range []string{"", "  ", "\t\n"} {
		got, err := NewFilenameFromTemplate(templ, parts)
		if err != nil || got != "Series 5 - Chapter 5" {
			t.Errorf("NewFilenameFromTemplate(%q) = %q, %v", templ, got, err)
		}
		if VolumeTemplate(templ) != FilenameVolumeTemplateDefault {
			t.Errorf("VolumeTemplate(%q) is not the volume default", templ)
		}
	}
}

func TestTemplateWarning(t *testing.T) {
	for templ, warn := range map[string]bool{
		"":                              false,
		"  ":                            false,
		FilenameTemplateDefault:         false,
		"{{.Series}} {{.Title}}":        false,
		"{{.Series}} {{pad .Number 3}}": false,
		"{{.Series}} {{.SiteTitle}}":    false,
		"{{.Series}}":                   true,
		"fixed":                         true,
	} {
		if got := TemplateWarning(templ) != ""; got != warn {
			t.Errorf("TemplateWarning(%q) warns = %v, want %v", templ, got, warn)
		}
	}
}

func TestSeriesDirname(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"plain title", "One Piece", "One Piece"},
		{"unicode kept", "Ван-Пис", "Ван-Пис"},
		{"separators and parent dirs", "../../etc", "_._.._etc"},
		{"windows separators", `..\..\Windows`, "_._.._Windows"},
		{"absolute path", "/abs/path", "_abs_path"},
		{"drive letter", `C:\Users`, "C;_Users"},
		{"windows-invalid characters", `What?: "Yes" <No> | *`, `What¿; 'Yes' _No_ _ _`},
		{"control characters", "A\x01B", "A_B"},
		{"trailing dots and spaces", "The End. . ", "The End"},
		{"leading space kept", " Dr. Stone", " Dr. Stone"},
		{"leading dot", ".hack//Sign", "_hack__Sign"},
		{"leading dots", "...Hidden", "_..Hidden"},
		{"reserved name", "CON", "CON_"},
		{"reserved name in any case", "nul", "nul_"},
		{"reserved COM and LPT", "Com1", "Com1_"},
		{"reserved name with extension", "CON.txt", "CON_.txt"},
		{"reserved name with a space", "PRN ", "PRN_"},
		{"reserved name with spaces before the dot", "CON .txt", "CON_.txt"},
		{"reserved superscript COM", "COM¹", "COM¹_"},
		{"reserved superscript LPT with extension", "LPT³.log", "LPT³_.log"},
		{"reserved CONIN$", "CONIN$", "CONIN$_"},
		{"reserved CONOUT$ with extension", "conout$.txt", "conout$_.txt"},
		{"spaces before a dot kept when not reserved", "Dr . Stone", "Dr . Stone"},
		{"not reserved", "CONAN", "CONAN"},
		{"not reserved (COM10)", "COM10", "COM10"},
		{"empty", "", seriesDirnameUntitled},
		{"only spaces and dots", " . . ", seriesDirnameUntitled},
		{"dot", ".", seriesDirnameUntitled},
		{"dot dot", "..", seriesDirnameUntitled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SeriesDirname(tt.in); got != tt.want {
				t.Errorf("SeriesDirname(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// the longest folder is 150 bytes, cut on a rune boundary, and a short title
// is left alone
func TestSeriesDirnameLength(t *testing.T) {
	// 100 CJK runes are 300 UTF-8 bytes: too long
	long := strings.Repeat("話", 100)
	got := SeriesDirname(long)
	if len(got) > 150 || !utf8.ValidString(got) {
		t.Fatalf("len %d, valid %v", len(got), utf8.ValidString(got))
	}
	if want := strings.Repeat("話", 50); got != want {
		t.Errorf("SeriesDirname kept %d runes, want 50", utf8.RuneCountInString(got))
	}
	if short := SeriesDirname("One Piece"); short != "One Piece" {
		t.Errorf("short title changed to %q", short)
	}
}

// the reserved-name suffix and the cut both count against the cap, and a cut
// that ends on a space or dot is trimmed again
func TestSeriesDirnameCapHoldsAfterSuffix(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		// the suffix counts against the cap
		{"reserved name then a long rest", "CON." + strings.Repeat("a", 251), "CON_." + strings.Repeat("a", 145)},
		// the cut lands on a space, which is trimmed
		{"cut ends on a space", strings.Repeat("a", 149) + " bbbb", strings.Repeat("a", 149)},
		// the cut and trim leave a bare device name, which is suffixed too
		{"reserved only after the cut", "CON" + strings.Repeat(" ", 200) + "x", "CON_"},
		{"reserved with an extension after the cut", "NUL" + strings.Repeat(" ", 200) + "x.txt", "NUL_"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := SeriesDirname(tt.in)
			if len(got) > 150 {
				t.Errorf("len %d, want at most 150", len(got))
			}
			if got != tt.want {
				t.Errorf("SeriesDirname = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSanitizeFilenameWindowsCharacters(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		// the replacements upstream already made are unchanged
		{`a/b\c:d?e"f`, `a_b_c;d¿e'f`},
		// the rest of the characters Windows refuses
		{"a<b>c|d*e", "a_b_c_d_e"},
		// control characters, tab and newline included, and DEL
		{"a\x00b\x1fc\td\ne\x7ff", "a_b_c_d_e_f"},
		// names without any of them stay byte for byte
		{"One Piece 0001 [Group]", "One Piece 0001 [Group]"},
		{"Ван-Пис 第1話 원피스", "Ван-Пис 第1話 원피스"},
		// trailing dots and spaces are left to outputName
		{"Vol. 1...", "Vol. 1..."},
	}
	for _, tt := range tests {
		if got := SanitizeFilename(tt.in); got != tt.want {
			t.Errorf("SanitizeFilename(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestPortableName(t *testing.T) {
	tests := []struct {
		in      string
		trimEnd bool
		want    string
	}{
		{"One Piece", true, "One Piece"},
		{"Ван-Пис", true, "Ван-Пис"},
		// trailing dots and spaces go only with trimEnd
		{"The End. . ", true, "The End"},
		{"The End. . ", false, "The End. . "},
		{" Dr. Stone", true, " Dr. Stone"},
		// reserved device names, any case, with or without an extension
		{"CON", true, "CON_"},
		{"nul", true, "nul_"},
		{"Com1", true, "Com1_"},
		{"LPT9", true, "LPT9_"},
		{"CON.txt", false, "CON_.txt"},
		// a leading dot would hide the name on Linux, macOS and Android
		{"_hack__Sign", true, "_hack__Sign"},
		{".hack", true, "_hack"},
		{"...Hidden", true, "_..Hidden"},
		// not reserved
		{"CONAN", true, "CONAN"},
		{"COM10", true, "COM10"},
		{"Console Wars", true, "Console Wars"},
	}
	for _, tt := range tests {
		if got := portableName(tt.in, MaxNameBytes, tt.trimEnd); got != tt.want {
			t.Errorf("portableName(%q, %v) = %q, want %q", tt.in, tt.trimEnd, got, tt.want)
		}
	}
}

func TestPortableNameLength(t *testing.T) {
	// 100 CJK runes are 300 UTF-8 bytes: too long for ext4/f2fs
	long := strings.Repeat("話", 100)
	got := portableName(long, 240, true)
	if len(got) > 240 || !utf8.ValidString(got) {
		t.Fatalf("len %d, valid %v", len(got), utf8.ValidString(got))
	}
	if !strings.Contains(got, "…") || !strings.HasPrefix(got, "話") || !strings.HasSuffix(got, "話") {
		t.Errorf("shortened to %q, want start…end", got)
	}
	if again := portableName(long, 240, true); again != got {
		t.Errorf("not deterministic: %q then %q", got, again)
	}
}

func TestOutputNameIsPortable(t *testing.T) {
	tests := []struct {
		format, in, want string
	}{
		// unchanged when already fine
		{FormatCBZ, "One Piece 1 - Chapter 1", "One Piece 1 - Chapter 1.cbz"},
		{FormatEPUB, "One Piece 1 - Chapter 1", "One Piece 1 - Chapter 1.epub"},
		// the template's own text and a bundle's title are sanitized too
		{FormatCBZ, "Re:Zero <1-10> | bundle", "Re;Zero _1-10_ _ bundle.cbz"},
		{FormatCBR, "a/b", "a_b.cbr"},
		// a dot before the extension is fine, but a raw folder can't end in one
		{FormatCBZ, "Dr. Stone Vol. 1.", "Dr. Stone Vol. 1..cbz"},
		{FormatRaw, "Dr. Stone Vol. 1. ", "Dr. Stone Vol. 1"},
		// hidden and reserved names
		{FormatCBZ, ".hack 1 - Chapter 1", "_hack 1 - Chapter 1.cbz"},
		{FormatCBZ, "CON", "CON_.cbz"},
		{FormatRaw, "nul", "nul_"},
	}
	for _, tt := range tests {
		if got := outputName(tt.format, tt.in); got != tt.want {
			t.Errorf("outputName(%q, %q) = %q, want %q", tt.format, tt.in, got, tt.want)
		}
	}
}

func TestOutputNameLengthKeepsTheVersion(t *testing.T) {
	long := strings.Repeat("長い題名", 30) // 360 bytes
	first := outputName(FormatCBZ, "Series 12 - "+long)
	second := outputName(FormatCBZ, "Series 12 - "+long+" v2")
	for _, name := range []string{first, second} {
		if len(name) > MaxNameBytes || !utf8.ValidString(name) || !strings.HasSuffix(name, ".cbz") {
			t.Fatalf("%q: %d bytes, valid %v", name, len(name), utf8.ValidString(name))
		}
		if !strings.HasPrefix(name, "Series 12 - ") {
			t.Errorf("%q lost the series and number", name)
		}
	}
	if !strings.HasSuffix(second, " v2.cbz") || first == second {
		t.Errorf("version suffix lost: %q vs %q", first, second)
	}
}

// TestSeriesDirnameIsStable pins the folder names --series-folder has always
// given, recorded from SeriesDirname before the file-name rules were unified:
// a later change to those rules must not rename an existing folder.
func TestSeriesDirnameIsStable(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"One Piece", "One Piece"},
		{"ワンピース", "ワンピース"},
		{"Ван-Пис 第1話 원피스", "Ван-Пис 第1話 원피스"},
		{"a<b>c|d*e", "a_b_c_d_e"},
		{"a\x00b\x1fc\td\ne\x7ff", "a_b_c_d_e_f"},
		{".hack", "_hack"},
		{"CON", "CON_"},
		{"con.txt", "con_.txt"},
		{"CON .txt", "CON_.txt"},
		{"CONIN$", "CONIN$_"},
		{"COM¹", "COM¹_"},
		{"COM0", "COM0"},
		{"LPT0", "LPT0"},
		{"COM10", "COM10"},
		{"CONAN", "CONAN"},
		{"NUL.tar.gz", "NUL_.tar.gz"},
		{"Dr. Stone. . ", "Dr. Stone"},
		{"The End...", "The End"},
		{"...Hidden", "_..Hidden"},
		{" Dr. Stone", " Dr. Stone"},
		{"a/b\\c:d?e\"f", "a_b_c;d¿e'f"},
		{"Re:Zero <1-10> | bundle", "Re;Zero _1-10_ _ bundle"},
		{strings.Repeat("話", 100), "話話話話話話話話話話話話話話話話話話話話話話話話話話話話話話話話話話話話話話話話話話話話話話話話話話"},
		{strings.Repeat("long title ", 30), "long title long title long title long title long title long title long title long title long title long title long title long title long title long ti"},
		{"   ", "Untitled"},
		{"", "Untitled"},
	}
	for _, tt := range tests {
		got := SeriesDirname(tt.in)
		if got != tt.want {
			t.Errorf("SeriesDirname(%q) = %q, want %q", tt.in, got, tt.want)
		}
		if again := SeriesDirname(got); again != got {
			t.Errorf("SeriesDirname is not idempotent: %q then %q", got, again)
		}
	}
}

func TestOutputNameCutKeepsChaptersApart(t *testing.T) {
	// the two chapters differ only where the cut falls, so the hash tells them apart
	series := strings.Repeat("a", 210)
	const group = " [Some Very Long Scanlation Group Name Team]"
	first := outputName(FormatCBZ, series+" 1 - Chapter 1"+group)
	second := outputName(FormatCBZ, series+" 1 - Chapter 2"+group)
	if first == second {
		t.Fatalf("chapters 1 and 2 both named %q", first)
	}
	for _, name := range []string{first, second} {
		if len(name) > MaxNameBytes || !utf8.ValidString(name) {
			t.Errorf("%q: %d bytes, valid %v", name, len(name), utf8.ValidString(name))
		}
	}
	if again := outputName(FormatCBZ, series+" 1 - Chapter 1"+group); again != first {
		t.Errorf("not deterministic: %q then %q", first, again)
	}
}

func TestOutputNameUntitled(t *testing.T) {
	if got := outputName(FormatCBZ, ""); got != "Untitled.cbz" {
		t.Errorf("outputName of an empty name = %q, want Untitled.cbz", got)
	}
	if got := outputName(FormatRaw, " . "); got != seriesDirnameUntitled {
		t.Errorf("raw outputName of blank dots = %q, want %q", got, seriesDirnameUntitled)
	}
}
