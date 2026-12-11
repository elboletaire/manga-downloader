// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package main

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// androidDocumentsPrefix opens a folder of the shared storage in DocumentsUI
const androidDocumentsPrefix = "content://com.android.externalstorage.documents/document/"

// androidUnreserved are the characters Android's Uri.encode leaves as they are,
// beside the letters and digits
const androidUnreserved = "_-!.~'()*"

// OpenInFiles opens the Files app at the folder the downloads went to, or the
// output folder before a run. Only a phone has the app; the window gets the
// http-only OpenURL otherwise.
func (a *App) OpenInFiles() error {
	if !isMobile() {
		return uiErr("errors.filesDesktop", nil, nil)
	}
	dir, err := a.filesFolder()
	if err != nil {
		return err
	}
	files := a.savedPaths()
	if platformName() == "ios" {
		// with nothing saved the share sheet still gets the folder itself
		if len(files) == 0 {
			files = []string{dir}
		}

		return a.sink.OpenFiles(iosFilesURL(dir), files)
	}
	folderURL, ok := androidFilesURI(androidStorageRoots(), dir)
	if !ok && len(files) == 0 {
		return uiErr("errors.nothingToShare", nil, nil)
	}

	return a.sink.OpenFiles(folderURL, files)
}

// filesFolder is the last run's folder while it's still there, else the output
// folder, made if missing so Files has somewhere to open
func (a *App) filesFolder() (string, error) {
	if s := a.ctrl.Summary(); s != nil && s.Dir != "" {
		if abs, err := folderPath(s.Dir); err == nil {
			return abs, nil
		}
	}
	abs, err := filepath.Abs(optionsOf(a.ctrl.Settings()).OutputDir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(abs, 0755); err != nil {
		return "", err
	}

	return abs, nil
}

// iosFilesURL is the shareddocuments link that opens the Files app at abs
func iosFilesURL(abs string) string {
	// Files only recognises the /var form of the container that FileManager reports
	if rest, ok := strings.CutPrefix(abs, "/private/var/"); ok {
		abs = "/var/" + rest
	}

	return "shareddocuments://" + (&url.URL{Path: abs}).EscapedPath()
}

// androidFilesURI is the DocumentsUI URI of dir, relative to the first of roots
// that contains it. It's false when no root does, as the app can't name the folder then.
func androidFilesURI(roots []string, dir string) (string, bool) {
	for _, root := range roots {
		rel, err := filepath.Rel(root, dir)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		docID := "primary:"
		if rel != "." {
			docID += filepath.ToSlash(rel)
		}

		return androidDocumentsPrefix + androidURIEncode(docID), true
	}

	return "", false
}

// androidURIEncode escapes s as android.net.Uri.encode does, which DocumentsUI
// URIs are built with: the UTF-8 bytes of anything else, in uppercase hex. url's
// PathEscape would leave the colon in the document ID as it is.
func androidURIEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if ('A' <= c && c <= 'Z') || ('a' <= c && c <= 'z') || ('0' <= c && c <= '9') || strings.IndexByte(androidUnreserved, c) >= 0 {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", c)
	}

	return b.String()
}
