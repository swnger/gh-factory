package ofs

import (
	"errors"
	"fmt"
	"io/fs"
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

// GeneratePrompts writes each composed prompt to prompts/<slug>.md in the
// factory directory, byte for byte as apply sends it. The generator owns
// that folder.
func (f *Factory) GeneratePrompts(factoryDir string, check bool) error {
	docs := map[string]string{}
	for _, slug := range f.Slugs() {
		docs[slug+".md"] = f.Automations[slug].Prompt
	}
	return publish(filepath.Join(factoryDir, "prompts"), docs, check, nil)
}

// publish makes dir hold exactly docs, keyed by slash-separated relative paths.
// The check path only reads. A write stages every file first and restores the
// original files if any rename fails.
func publish(dir string, docs map[string]string, check bool, claim func(existing map[string]bool) error) error {
	dir = filepath.Clean(dir)
	if err := safeParents(dir); err != nil {
		return err
	}
	existing := map[string]bool{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 || !d.IsDir() && !d.Type().IsRegular() {
			return fmt.Errorf("%s: expected a regular file, refuse symlinks", path)
		}
		if !d.IsDir() {
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			existing[filepath.ToSlash(rel)] = true
		}
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var drift []error
	var changes, removals []string
	for _, name := range slices.Sorted(maps.Keys(docs)) {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if !existing[name] {
			drift = append(drift, fmt.Errorf("missing %s", path))
			changes = append(changes, name)
			continue
		}
		old, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if string(old) != docs[name] {
			drift = append(drift, fmt.Errorf("stale %s", path))
			changes = append(changes, name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(existing)) {
		if _, ok := docs[name]; !ok {
			drift = append(drift, fmt.Errorf("unexpected %s", filepath.Join(dir, filepath.FromSlash(name))))
			removals = append(removals, name)
		}
	}
	if check || len(drift) == 0 {
		return errors.Join(drift...)
	}
	if claim != nil {
		if err := claim(existing); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(dir, ".generate-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	stage := func(root, name string) string { return filepath.Join(tmp, root, filepath.FromSlash(name)) }
	for _, name := range changes {
		if err := os.MkdirAll(filepath.Dir(stage("new", name)), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(stage("new", name), []byte(docs[name]), 0644); err != nil {
			return err
		}
	}
	// Move every replaced or removed file aside until all renames succeed.
	var installed, backups []string
	rollback := func(cause error) error {
		errs := []error{cause}
		for _, name := range installed {
			errs = append(errs, os.Remove(filepath.Join(dir, filepath.FromSlash(name))))
		}
		for _, name := range backups {
			errs = append(errs, os.Rename(stage("old", name), filepath.Join(dir, filepath.FromSlash(name))))
		}
		return errors.Join(errs...)
	}
	for _, name := range append(slices.Clone(changes), removals...) {
		if !existing[name] {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(stage("old", name)), 0755); err != nil {
			return rollback(err)
		}
		if err := os.Rename(filepath.Join(dir, filepath.FromSlash(name)), stage("old", name)); err != nil {
			return rollback(err)
		}
		backups = append(backups, name)
	}
	for _, name := range changes {
		dest := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return rollback(err)
		}
		if err := os.Rename(stage("new", name), dest); err != nil {
			return rollback(err)
		}
		installed = append(installed, name)
	}
	return nil
}
