package ofs

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// GenerateForeman checks every destination before it stages any file.
// The check path only reads. Publication leaves unrelated files in place.
func (f *Factory) GenerateForeman(dir string, check bool) error {
	docs, err := f.documents()
	if err != nil {
		return err
	}
	dir = filepath.Clean(dir)
	if err := safeParents(dir); err != nil {
		return err
	}
	var changes []string
	var drift []error
	existing := map[string]bool{}
	for _, name := range slices.Sorted(maps.Keys(docs)) {
		path := filepath.Join(dir, name)
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			drift = append(drift, fmt.Errorf("missing %s", path))
		} else {
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				return fmt.Errorf("%s: expected a regular file, refuse symlinks", path)
			}
			old, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if string(old) == docs[name] {
				continue
			}
			existing[name] = true
			marked := NormalizeLineEndings(string(old))
			if strings.HasPrefix(marked, "---\n") {
				_, marked, _ = strings.Cut(marked[3:], "\n---\n")
			}
			if !check && !strings.HasPrefix(marked, generated) {
				return fmt.Errorf("%s: unmarked file. Choose a preview directory with --output-dir", path)
			}
			drift = append(drift, fmt.Errorf("stale %s", path))
		}
		changes = append(changes, name)
	}
	if check || len(changes) == 0 {
		return errors.Join(drift...)
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(dir, ".foreman-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	for _, name := range changes {
		if err := os.WriteFile(filepath.Join(tmp, name), []byte(docs[name]), 0644); err != nil {
			return err
		}
	}
	// Keep the original files until all renames succeed.
	var installed []string
	var backups []string
	rollback := func(cause error) error {
		errs := []error{cause}
		for _, name := range installed {
			errs = append(errs, os.Remove(filepath.Join(dir, name)))
		}
		for _, name := range backups {
			errs = append(errs, os.Rename(filepath.Join(tmp, name+".bak"), filepath.Join(dir, name)))
		}
		return errors.Join(errs...)
	}
	for _, name := range changes {
		dest := filepath.Join(dir, name)
		if existing[name] {
			if err := os.Rename(dest, filepath.Join(tmp, name+".bak")); err != nil {
				return rollback(err)
			}
			backups = append(backups, name)
		}
		if err := os.Rename(filepath.Join(tmp, name), dest); err != nil {
			return rollback(err)
		}
		installed = append(installed, name)
	}
	return nil
}
