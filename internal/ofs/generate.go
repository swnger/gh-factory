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

// SkillsDir follows the factory's checkout. Offline init with -R also works
// before git init, with the factory's parent as the future repository root.
func (f *Factory) SkillsDir() string {
	root, err := repositoryRoot(f.source.dir)
	if err != nil {
		root = filepath.Dir(f.source.dir)
	}
	return filepath.Join(root, ".github", "skills")
}

func (f *Factory) skillFiles() (map[string]map[string]string, error) {
	foreman, err := f.foremanSkill()
	if err != nil {
		return nil, err
	}
	sets := map[string]map[string]string{"foreman": {"SKILL.md": foreman}}
	maps.Copy(sets, f.source.skills)
	return sets, nil
}

// GenerateSkills writes the Foreman skill and each shared skill into its own
// folder under root, such as .github/skills. It manages only folders whose
// SKILL.md carries the generated marker: it refuses to write into any other
// nonempty folder and removes marked folders whose source is gone. Folders
// it does not own stay unchanged.
func (f *Factory) GenerateSkills(root string, check bool) error {
	sets, err := f.skillFiles()
	if err != nil {
		return err
	}
	root = filepath.Clean(root)
	if err := safeParents(root); err != nil {
		return err
	}
	entries, err := os.ReadDir(root)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var drift, refused []error
	var stale []string
	for _, entry := range entries {
		name := entry.Name()
		if _, ok := sets[name]; ok || !entry.IsDir() {
			continue
		}
		if marked(filepath.Join(root, name)) {
			drift = append(drift, fmt.Errorf("unexpected %s", filepath.Join(root, name)))
			stale = append(stale, name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(sets)) {
		dir := filepath.Join(root, name)
		if err := publish(dir, sets[name], true); err != nil {
			drift = append(drift, err)
		}
		files, err := os.ReadDir(dir)
		if err == nil && len(files) > 0 && !marked(dir) {
			refused = append(refused, fmt.Errorf("%s: this folder has no generated SKILL.md. Move it, or choose a preview directory with --output-dir", dir))
		}
	}
	if check || len(drift) == 0 {
		return errors.Join(drift...)
	}
	if len(refused) > 0 {
		return errors.Join(refused...)
	}
	for _, name := range slices.Sorted(maps.Keys(sets)) {
		if err := publish(filepath.Join(root, name), sets[name], false); err != nil {
			return err
		}
	}
	for _, name := range stale {
		if err := os.RemoveAll(filepath.Join(root, name)); err != nil {
			return err
		}
	}
	return nil
}

// marked reports whether dir holds a SKILL.md that the generator wrote.
func marked(dir string) bool {
	info, err := os.Lstat(filepath.Join(dir, "SKILL.md"))
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	text, err := readText(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		return false
	}
	if strings.HasPrefix(text, "---\n") {
		_, text, _ = strings.Cut(text[3:], "\n---\n")
	}
	return strings.HasPrefix(text, markerPrefix)
}

// GeneratePrompts writes each composed prompt to prompts/<slug>.md in the
// factory directory, byte for byte as apply sends it. The generator owns
// that folder.
func (f *Factory) GeneratePrompts(factoryDir string, check bool) error {
	docs := map[string]string{}
	for _, slug := range f.Slugs() {
		docs[slug+".md"] = f.Automations[slug].Prompt
	}
	return publish(filepath.Join(factoryDir, "prompts"), docs, check)
}

// publish makes dir hold exactly docs, keyed by slash-separated relative paths.
// The check path only reads. A write stages every file first and restores the
// original files if any rename fails.
func publish(dir string, docs map[string]string, check bool) error {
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
	// Remove folders that only held removed files. Remove fails on a
	// nonempty folder, which ends the walk up for that file.
	for _, name := range removals {
		for p := filepath.Dir(filepath.Join(dir, filepath.FromSlash(name))); p != dir; p = filepath.Dir(p) {
			if os.Remove(p) != nil {
				break
			}
		}
	}
	return nil
}
