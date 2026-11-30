// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package library

import (
	"os"
	"path/filepath"
)

// writeFileAtomic replaces path with data, which gets mode perm. It goes through
// a temp file in the same folder and a rename, so an interrupted write keeps the
// old file.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once renamed

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	// sync before the rename, or a power cut can leave the new name pointing
	// at data that never reached the disk
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), perm); err != nil {
		return err
	}

	return os.Rename(tmp.Name(), path)
}
