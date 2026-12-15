// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package packer

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveRawBundleFolders(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bundle")

	files := []File{
		{Name: "000.jpg", Data: []byte("top-level")},
		{Name: "Chapter 0001/000.jpg", Data: []byte("ch1-p0")},
		{Name: "Chapter 0002/000.jpg", Data: []byte("ch2-p0")},
	}

	if err := SaveRaw(dir, files, func(page, progress int) {}); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	for _, file := range files {
		got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(file.Name)))
		if err != nil {
			t.Fatalf("expected file %s to exist: %s", file.Name, err)
		}
		if string(got) != string(file.Data) {
			t.Errorf("file %s content mismatch", file.Name)
		}
	}
}

func TestSaveRawNoFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "chapter")
	if err := SaveRaw(dir, nil, func(page, progress int) {}); err == nil {
		t.Fatal("expected an error when no files are provided")
	}
}

func TestExtFromContentFallsBackToJPG(t *testing.T) {
	cases := []struct {
		data []byte
		want string
	}{
		{append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, []byte("png-data")...), "png"},
		{[]byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), "svg"},
		{[]byte("not a recognisable image"), "jpg"}, // unrecognised content falls back to jpg
	}

	for _, c := range cases {
		if got := extFromContent(c.data); got != c.want {
			t.Errorf("extFromContent(%q...) = %q, want %q", c.data[:4], got, c.want)
		}
	}
}
