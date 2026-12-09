package site

import (
	_ "embed"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Starter is the site file a new installation starts from.
//
//go:embed starter.yaml
var Starter []byte

// Seed writes the starter site to path if there is no file there yet and its
// folder exists. It reports whether it wrote one.
func Seed(path string) (bool, error) {
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if fi, err := os.Stat(filepath.Dir(path)); err != nil || !fi.IsDir() {
		return false, nil
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return false, err
	}
	if _, err := f.Write(Starter); err != nil {
		f.Close()
		return false, err
	}
	return true, f.Close()
}
