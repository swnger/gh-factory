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

	"github.com/swnger/gh-factory/internal/githubapi"
	"go.yaml.in/yaml/v3"
)

// NewDirectory publishes only a complete, locally valid factory with its
// rendered automations, and never merges them with a user's own files.
func NewDirectory(dir string, populate func(string) error) error {
	return newDirectory(dir, populate, nil)
}
func newDirectory(dir string, populate func(string) error, check func(*Factory) error) error {
	dir = filepath.Clean(dir)
	if err := safeParents(dir); err != nil {
		return err
	}
	if _, err := os.Lstat(dir); err == nil {
		return fmt.Errorf("%s already exists; choose a new directory", dir)
	} else if !os.IsNotExist(err) {
		return err
	}
	parent := filepath.Dir(filepath.Clean(dir))
	var missing []string
	for p := parent; ; p = filepath.Dir(p) {
		if _, err := os.Lstat(p); !os.IsNotExist(err) {
			break
		}
		missing = append(missing, p)
	}
	defer func() {
		for _, p := range missing {
			_ = os.Remove(p)
		}
	}()
	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, ".factory-import-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := populate(tmp); err != nil {
		return err
	}
	f, err := Load(tmp)
	if err != nil {
		return err
	}
	f.source.dir = dir // Output paths follow the final folder.
	if check != nil {
		if err := check(f); err != nil {
			return err
		}
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		return fmt.Errorf("%s: destination is no longer available", dir)
	}
	if err := os.Rename(tmp, dir); err != nil {
		return err
	}
	if err := f.GenerateAutomations(false); err != nil {
		return errors.Join(err, os.RemoveAll(dir))
	}
	return nil
}

// Keep temporary files out of Copilot's *.json hook discovery.
func replaceFile(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".gh-factory-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err = errors.Join(err, tmp.Chmod(mode), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func writeDoc(path string, header any, markdown bool, body string) error {
	data, err := yaml.Marshal(header)
	if err != nil {
		return err
	}
	if markdown {
		data = []byte("---\n" + string(data) + "---\n" + body)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func Write(dir string, f *Factory) error {
	m := manifest{Version: "0.2.0", Name: f.Repo.Name + " factory", Repos: []repository{{Repo: f.Repo}}}
	m.Defaults.Harness = map[string]any{"type": "github-copilot", "model": ""}
	if err := writeDoc(filepath.Join(dir, workerPath("foreman")), worker{Role: "foreman"}, true, ""); err != nil {
		return err
	}
	m.Copilot.Host = f.Repo.Host
	m.Copilot.Type, m.Copilot.Group = f.Type, f.Group
	if err := writeDoc(filepath.Join(dir, "factory.yaml"), m, false, ""); err != nil {
		return err
	}
	for _, slug := range f.Slugs() {
		if !ValidSlug(slug) {
			return fmt.Errorf("invalid automation slug %q", slug)
		}
		s := f.Automations[slug]
		a := automation{Name: s.Name, Enabled: &s.Enabled}
		a.Model = s.Model
		a.Settings = settings{Tools: s.Tools, Actor: &s.ActorWrite}
		if s.History {
			a.Settings.History = &s.History
		}
		if s.Effort != "" {
			a.Model = ""
			a.Harness = map[string]any{"model": s.Model, "reasoningLevel": s.Effort}
		}
		for _, event := range slices.Sorted(maps.Keys(s.Triggers)) {
			t := trigger{Provider: "github", Event: event, Filter: githubapi.Options{}, Copilot: githubapi.Options{}}
			for key, v := range s.Triggers[event] {
				if v == nil {
					continue
				}
				if key == "write_scope" || key == "allow_copilot_triggers" {
					t.Copilot[key] = v
				} else {
					t.Filter[key] = v
				}
			}
			if event == "interval" {
				cron, err := cronForInterval(t.Filter)
				if err != nil {
					return fmt.Errorf("%s: %w", slug, err)
				}
				t.Provider, t.Event, t.Filter, t.Schedule = "schedule", "cron_fired", nil, &schedule{Cron: cron}
			}
			a.Triggers = append(a.Triggers, t)
		}
		if len(a.Triggers) == 0 {
			a.Triggers = []trigger{{Provider: "github", Event: "manual"}}
		}
		if err := writeDoc(filepath.Join(dir, "automations", slug, "automation.md"), a, true, s.Prompt); err != nil {
			return err
		}
	}
	return nil
}

// Edit the YAML nodes so init preserves comments and the order of stages and gates.
func targetManifest(data []byte, repo githubapi.Repo) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("factory.yaml: expected a mapping in the template")
	}
	for pair := range slices.Chunk(doc.Content[0].Content, 2) {
		key, value := pair[0].Value, pair[1]
		switch {
		case key == "repositories":
			if err := value.Encode([]githubapi.Repo{repo}); err != nil {
				return nil, err
			}
		case key == "x-copilot" && repo.Host != "":
			value.Content = append(value.Content,
				&yaml.Node{Kind: yaml.ScalarNode, Value: "host"},
				&yaml.Node{Kind: yaml.ScalarNode, Value: repo.Host})
		}
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Init installs the reference factory and its repository skills. Unlike
// regeneration, initialization must never replace or prune existing skills.
func Init(dir string, repo githubapi.Repo, template fs.FS) (*Factory, error) {
	var f *Factory
	var installed []string
	err := newDirectory(dir, func(tmp string) error {
		return fs.WalkDir(template, ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := fs.ReadFile(template, path)
			if err != nil {
				return err
			}
			if path == "factory.yaml" {
				data, err = targetManifest(data, repo)
				if err != nil {
					return err
				}
			}
			dest := filepath.Join(tmp, filepath.FromSlash(path))
			if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
				return err
			}
			return os.WriteFile(dest, data, 0644)
		})
	}, func(compiled *Factory) error {
		if compiled.Repo != repo || compiled.Type != "shared" || len(compiled.Automations) != 7 || compiled.source.Blueprint == nil {
			return fmt.Errorf("incomplete reference template for %s", repo)
		}
		f = compiled
		if f.otherProvider() != "" {
			return nil
		}
		sets, err := f.skillFiles()
		if err != nil {
			return err
		}
		root := f.SkillsDir()
		if err := safeParents(root); err != nil {
			return err
		}
		if err := os.MkdirAll(root, 0755); err != nil {
			return err
		}
		for _, name := range slices.Sorted(maps.Keys(sets)) {
			path := filepath.Join(root, name)
			err := os.Mkdir(path, 0755)
			exists := os.IsExist(err)
			if err == nil {
				installed = append(installed, path)
			} else if !exists {
				return err
			}
			var g generation
			if err := g.finish(exists, g.directory(path, sets[name], nil)); err != nil {
				if exists {
					return fmt.Errorf("refusing to replace existing skill %s: %w", path, err)
				}
				return err
			}
		}
		return nil
	})
	if err != nil {
		for _, path := range installed {
			_ = os.RemoveAll(path)
			_ = os.Remove(filepath.Dir(path)) // Only if now empty.
		}
		return nil, err
	}
	return f, nil
}

func safeParents(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	for p := abs; ; p = filepath.Dir(p) {
		info, err := os.Lstat(p)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s: refuse to follow a symlink", p)
		}
		if filepath.Dir(p) == p {
			return nil
		}
	}
}
