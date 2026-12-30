// Package scan walks one directory and hands each file it recognizes to the
// extractor that reads it. It is the only place that reads the files.
package scan

import (
	"io/fs"
	"os"
	"path/filepath"
)

// Dir reads every file in dir, and below it, that an extractor recognizes.
// Paths are reported relative to dir, so a row reads the same whether the
// directory was named absolutely or as a dot.
func Dir(dir string) (Found, error) {
	// The directory a caller names may be a symlink, and WalkDir does not
	// follow one, so it is resolved here: a checkout reached through a link
	// is the checkout. Links met further down are left alone, which is what
	// keeps a loop from being possible.
	root, err := filepath.EvalSymlinks(filepath.Clean(dir))
	if err != nil {
		return Found{}, err
	}
	var parts []Found
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if isNeeded(root, path) {
				return err
			}
			parts = append(parts, unopened(root, path, err))
			return nil
		}
		switch stepAt(root, path, d.Type()) {
		case stayOut:
			return fs.SkipDir
		case readIt:
			parts = append(parts, readFile(root, path))
		}
		return nil
	})
	if err != nil {
		return Found{}, err
	}
	return join(parts...), nil
}

func readFile(root, path string) Found {
	data, err := os.ReadFile(path)
	if err != nil {
		return unopened(root, path, err)
	}
	return read(root, path, data)
}
