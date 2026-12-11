package ofs

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/swnger/gh-factory/internal/githubapi"
	"go.yaml.in/yaml/v3"
)

// NewDirectory publishes only a complete, locally valid factory and never merges
// generated documents with a user's authored prompts.
func NewDirectory(dir string, populate func(string) error) error {
	if _, err := os.Lstat(dir); err == nil {
		return fmt.Errorf("%s already exists; choose a new directory", dir)
	} else if !os.IsNotExist(err) {
		return err
	}
	parent := filepath.Dir(filepath.Clean(dir))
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
	if _, err := Load(tmp); err != nil {
		return err
	}
	return os.Rename(tmp, dir)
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
	m := manifest{Version: "0.1", Name: f.Repo.Name + " factory", Repos: []githubapi.Repo{f.Repo}}
	m.Defaults.Harness = &harness{Type: "github-copilot"} // Empty model selects GitHub's default.
	m.Copilot.Type, m.Copilot.Group = f.Type, f.Group
	if err := writeDoc(filepath.Join(dir, "factory.yaml"), m, false, ""); err != nil {
		return err
	}
	if err := writeDoc(filepath.Join(dir, "workers", "foreman", "worker.md"), worker{Role: "foreman"}, true, ""); err != nil {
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
			a.Settings.Effort = &s.Effort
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

func Init(dir string, repo githubapi.Repo) error {
	f := Factory{Repo: repo, Type: "personal", Automations: map[string]githubapi.Spec{
		"hello": {Name: "Factory hello", Prompt: "Reply with a one-sentence greeting. Do not modify the repository.", Enabled: true, ActorWrite: true},
	}}
	return NewDirectory(dir, func(tmp string) error { return Write(tmp, &f) })
}
