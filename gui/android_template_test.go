// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// gui/build/android is forked from Wails' Android template, so a Wails upgrade must port
// that template's changes there. This hash is of the v3.2.0 template and changes with it.
const wailsAndroidTemplateHash = "73c6713d3aad92f1fed3145cb69ad1b7b8640f7a47bf32bf11a43b8f0c14553a"

func TestWailsAndroidTemplateUnchanged(t *testing.T) {
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/wailsapp/wails/v3").Output()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(strings.TrimSpace(string(out)), "internal", "commands", "build_assets", "android")
	got, err := hashTree(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got != wailsAndroidTemplateHash {
		t.Errorf("Wails' Android template changed: port the diff to gui/build/android, then update this hash (now %s)", got)
	}
}

// hashTree hashes every file under dir, in sorted slash-separated path order, so the
// result is the same on every OS. It fails on a missing or empty folder.
func hashTree(dir string) (string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "", fmt.Errorf("no files under %s", dir)
	}
	slices.Sort(files)
	h := sha256.New()
	for _, rel := range files {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s\x00%d\x00", rel, len(data))
		h.Write(data)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
