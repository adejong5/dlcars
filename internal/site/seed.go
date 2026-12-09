package site

import (
	_ "embed"
	"os"
	"path/filepath"
)

// Starter is the site file a new installation starts from.
//
//go:embed starter.yaml
var Starter []byte

// StarterName is the file a new installation's starter site is written to,
// in its folder of sites: its pages are at /home/<page>.
const StarterName = "home" + Ext

// Seed readies the folder of sites at dir, if it has no site files yet and
// its parent folder exists: it moves the one site file from before sites
// had a folder (old, if given and there) into it as StarterName, or else
// writes the starter there. It reports which it did.
func Seed(dir, old string) (wrote, moved bool, err error) {
	if files, err := Files(dir); err != nil || len(files) > 0 {
		return false, false, err
	}
	if fi, err := os.Stat(filepath.Dir(dir)); err != nil || !fi.IsDir() {
		return false, false, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false, false, err
	}
	path := filepath.Join(dir, StarterName)
	if old != "" {
		if _, err := os.Stat(old); err == nil {
			return false, true, os.Rename(old, path)
		}
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return false, false, err
	}
	if _, err := f.Write(Starter); err != nil {
		f.Close()
		return false, false, err
	}
	return true, false, f.Close()
}
