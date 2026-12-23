package ofs

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/swnger/gh-factory/internal/githubapi"
	"go.yaml.in/yaml/v3"
)

// DefaultDir is the factory's place in a repository, relative to its root.
const DefaultDir = ".github/factory"

// checkout finds the factory's repository. Offline init with -R also works
// before git init, so without one it assumes where the root will be.
func (f *Factory) checkout() string {
	if root, err := repositoryRoot(f.source.dir); err == nil {
		return root
	}
	dir := absolute(f.source.dir)
	if root, ok := strings.CutSuffix(filepath.ToSlash(dir), "/"+DefaultDir); ok {
		return filepath.FromSlash(root + "/")
	}
	return filepath.Dir(dir)
}

func absolute(dir string) string {
	if abs, err := filepath.Abs(dir); err == nil {
		return abs
	}
	return filepath.Clean(dir)
}

func (f *Factory) SkillsDir() string {
	return filepath.Join(f.checkout(), ".github", "skills")
}

// AutomationsDir is .github/automations for a factory in .github/factory. One
// elsewhere keeps its output inside its own folder, because a repository can
// hold several factories with the same automation names.
func (f *Factory) AutomationsDir() string {
	root := f.checkout()
	if absolute(f.source.dir) == filepath.Join(root, filepath.FromSlash(DefaultDir)) {
		return filepath.Join(root, ".github", "automations")
	}
	return filepath.Join(f.source.dir, "rendered")
}

func (f *Factory) skillFiles() (map[string]map[string]string, error) {
	foreman, err := f.foremanSkill()
	if err != nil {
		return nil, err
	}
	sets := map[string]map[string]string{orchestrationSkill: {"SKILL.md": f.mark(foreman)}}
	for name, files := range f.source.skills {
		sets[name] = maps.Clone(files)
		sets[name]["SKILL.md"] = f.mark(files["SKILL.md"])
	}
	return sets, nil
}

// Separate repairable drift from errors that make an output unsafe. Inspect
// all destinations before changing any of them, including repository hooks.
type generation struct {
	drift  []error
	writes []func() error
}

func (g *generation) finish(check bool, err error) error {
	if check {
		return errors.Join(append(g.drift, err)...)
	}
	if err != nil {
		return err
	}
	for _, write := range g.writes {
		if err := write(); err != nil {
			return err
		}
	}
	return nil
}

// Generate writes or checks every generated file. A repository has one set of
// skills and hooks, so if another factory already provides them, Generate
// leaves them alone and returns that factory's path.
func (f *Factory) Generate(check bool) (string, error) {
	var g generation
	err := g.automations(f)
	provider := f.otherProvider()
	// An import has an empty Foreman and nothing to publish.
	lead := f.source.workers[f.source.foreman]
	imported := strings.TrimSpace(lead.Body+lead.Description) == "" && len(f.source.skills) == 0 && !f.HasHooks()
	if provider != "" || imported {
		return provider, g.finish(check, err)
	}
	err = errors.Join(err, g.skills(f, f.SkillsDir()))
	if hooks, hookErr := f.HooksDir(); hookErr == nil {
		err = errors.Join(err, g.hooks(f, hooks))
	} else if f.HasHooks() { // Offline init also works outside a Git checkout.
		err = errors.Join(err, hookErr)
	}
	return "", g.finish(check, err)
}

// otherProvider returns the path of another existing factory that generated
// the repository's skills. A moved or deleted factory no longer counts.
func (f *Factory) otherProvider() string {
	root := f.SkillsDir()
	if safeParents(root) != nil {
		return "" // Generation will report the unsafe destination.
	}
	entries, _ := os.ReadDir(root)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		owner, ok := strings.CutPrefix(marker(filepath.Join(root, entry.Name())), markerFrom)
		owner, _, _ = strings.Cut(owner, markerEnd)
		if !ok || owner == f.path() || !filepath.IsLocal(filepath.FromSlash(owner)) {
			continue
		}
		if _, err := os.Stat(filepath.Join(f.checkout(), filepath.FromSlash(owner), "factory.yaml")); err == nil {
			return owner
		}
	}
	return ""
}

// GenerateSkills writes the factory orchestration skill and each shared skill into its own
// folder under root, such as .github/skills. It manages only folders whose
// SKILL.md carries the generated marker: it refuses to write into any other
// nonempty folder and removes marked folders whose source is gone. Folders
// it does not own stay unchanged.
func (f *Factory) GenerateSkills(root string, check bool) error {
	var g generation
	return g.finish(check, g.skills(f, root))
}

func (g *generation) skills(f *Factory, root string) error {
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
	var refused []error
	for _, name := range slices.Sorted(maps.Keys(sets)) {
		dir := filepath.Join(root, name)
		if err := g.directory(dir, sets[name], nil); err != nil {
			refused = append(refused, err)
			continue
		}
		files, err := os.ReadDir(dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			refused = append(refused, err)
		} else if len(files) > 0 && !marked(dir) {
			refused = append(refused, fmt.Errorf("%s: this folder has no generated SKILL.md. Move it, then run gh factory plan", dir))
		}
	}
	for _, entry := range entries {
		if _, wanted := sets[entry.Name()]; wanted || !entry.IsDir() {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		if marked(dir) {
			g.drift = append(g.drift, fmt.Errorf("unexpected %s", dir))
			g.writes = append(g.writes, func() error { return os.RemoveAll(dir) })
		}
	}
	return errors.Join(refused...)
}

// marked reports whether dir holds a SKILL.md that the generator wrote.
func marked(dir string) bool { return marker(dir) != "" }

// marker returns the text from the generated marker on, or "".
func marker(dir string) string {
	info, err := os.Lstat(filepath.Join(dir, "SKILL.md"))
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	text, err := readText(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		return ""
	}
	if _, body, err := Frontmatter(text); err == nil {
		text = body
	}
	if !strings.HasPrefix(text, markerPrefix) {
		return ""
	}
	return text
}

const renderedPrefix = "---\n# Generated by gh factory."

// render shows one automation as apply sends it: the resolved settings, then
// the prompt byte for byte after the closing fence.
func (f *Factory) render(slug string) (string, error) {
	s := f.Automations[slug]
	var b bytes.Buffer
	b.WriteString(renderedPrefix + " Do not edit this file.\n" +
		"# Edit the factory's source files, then run gh factory plan.\n" +
		"# GitHub does not read this file. Only gh factory apply updates the automation.\n")
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	err := enc.Encode(struct {
		Name       string
		Type       string
		Enabled    bool
		Model      string
		Effort     string `yaml:"reasoning_effort"`
		ActorWrite bool   `yaml:"require_actor_write_permission"`
		History    bool   `yaml:"continuous_history"`
		Tools      []string
		Triggers   githubapi.Triggers
	}{s.Name, f.Type, s.Enabled, s.Model, s.Effort, s.ActorWrite, s.History, s.Tools, s.Triggers})
	if err != nil {
		return "", err
	}
	return b.String() + "---\n" + s.Prompt, nil
}

// GenerateAutomations writes each automation to <slug>.md in AutomationsDir.
// It manages only files that carry the generated header.
func (f *Factory) GenerateAutomations(check bool) error {
	var g generation
	return g.finish(check, g.automations(f))
}

func (g *generation) automations(f *Factory) error {
	docs := map[string]string{}
	for _, slug := range f.Slugs() {
		doc, err := f.render(slug)
		if err != nil {
			return fmt.Errorf("%s: %w", automationPath(slug), err)
		}
		docs[slug+".md"] = doc
	}
	return g.directory(f.AutomationsDir(), docs, func(path string) bool {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			return false
		}
		text, err := readText(path)
		return err == nil && strings.HasPrefix(text, renderedPrefix)
	})
}

// directory plans to make dir hold docs, keyed by slash-separated relative paths.
// With owned, it ignores other files and refuses to replace them.
func (g *generation) directory(dir string, docs map[string]string, owned func(string) bool) error {
	dir = filepath.Clean(dir)
	if err := safeParents(dir); err != nil {
		return err
	}
	existing := map[string]bool{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if path == dir && !d.IsDir() {
			return fmt.Errorf("%s: expected a directory", path)
		}
		if _, wanted := docs[rel]; wanted && d.IsDir() {
			return fmt.Errorf("%s: expected a file, found a directory", path)
		}
		foreign := owned != nil && !d.IsDir() && !owned(path)
		if _, wanted := docs[rel]; foreign && !wanted {
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 || !d.IsDir() && !d.Type().IsRegular() {
			return fmt.Errorf("%s: expected a regular file, refuse symlinks", path)
		}
		if foreign {
			return fmt.Errorf("%s: gh factory did not generate this file. Move it, then run gh factory plan", path)
		}
		if !d.IsDir() {
			existing[rel] = true
		}
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var changes, removals []string
	for _, name := range slices.Sorted(maps.Keys(docs)) {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if !existing[name] {
			g.drift = append(g.drift, fmt.Errorf("missing %s", path))
			changes = append(changes, name)
			continue
		}
		old, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if string(old) != docs[name] {
			g.drift = append(g.drift, fmt.Errorf("stale %s", path))
			changes = append(changes, name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(existing)) {
		if _, ok := docs[name]; !ok {
			g.drift = append(g.drift, fmt.Errorf("unexpected %s", filepath.Join(dir, filepath.FromSlash(name))))
			removals = append(removals, name)
		}
	}
	if len(changes)+len(removals) > 0 {
		g.writes = append(g.writes, func() error {
			return publish(dir, docs, existing, changes, removals)
		})
	}
	return nil
}

// Stage every file first and restore the originals if a rename fails.
func publish(dir string, docs map[string]string, existing map[string]bool, changes, removals []string) error {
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
