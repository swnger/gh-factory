package ofs

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/swnger/gh-factory/internal/githubapi"
)

type Factory struct {
	Repo        githubapi.Repo
	Type        string
	Group       *githubapi.GroupSpec
	Automations map[string]githubapi.Spec
}

func (f *Factory) Slugs() []string { return slices.Sorted(maps.Keys(f.Automations)) }

type settings struct {
	Effort  *string  `json:"reasoning_effort" yaml:"reasoning_effort,omitempty"`
	Tools   []string `json:"tools" yaml:"tools,omitempty"`
	History *bool    `json:"continuous_history" yaml:"continuous_history,omitempty"`
	Actor   *bool    `json:"require_actor_write_permission" yaml:"require_actor_write_permission,omitempty"`
	Scope   string   `json:"write_scope" yaml:"write_scope,omitempty"`
}

type layer struct {
	Model    string   `json:"model" yaml:"model,omitempty"`
	Settings settings `json:"x-copilot" yaml:"x-copilot,omitempty"`
}

type harness struct {
	Type  string `json:"type" yaml:"type"`
	Model string `json:"model" yaml:"model"`
}

type manifest struct {
	Version  string           `json:"schemaVersion" yaml:"schemaVersion"`
	Name     string           `json:"name" yaml:"name"`
	Repos    []githubapi.Repo `json:"repositories" yaml:"repositories"`
	Defaults struct {
		layer   `yaml:",inline"`
		Harness *harness `json:"harness" yaml:"harness,omitempty"`
	} `json:"defaults" yaml:"defaults,omitempty"`
	Copilot struct {
		Type  string               `json:"type" yaml:"type"`
		Group *githubapi.GroupSpec `json:"group" yaml:"group,omitempty"`
		Actor *bool                `json:"require_actor_write_permission" yaml:"require_actor_write_permission,omitempty"`
		Scope string               `json:"write_scope" yaml:"write_scope,omitempty"`
	} `json:"x-copilot" yaml:"x-copilot"`
}

type automation struct {
	layer    `yaml:",inline"`
	Name     string    `json:"displayName" yaml:"displayName,omitempty"`
	Enabled  *bool     `json:"enabled" yaml:"enabled,omitempty"`
	Triggers []trigger `json:"triggers" yaml:"triggers"`
}

var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

func ValidSlug(s string) bool { return slugPattern.MatchString(s) && filepath.IsLocal(s) }

var lineEndings = strings.NewReplacer("\r\n", "\n", "\r", "\n")

func NormalizeLineEndings(text string) string { return lineEndings.Replace(text) }

func readDoc(path, kind string, dst any) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(b) {
		return "", fmt.Errorf("%s: expected UTF-8", path)
	}
	text := NormalizeLineEndings(strings.TrimPrefix(string(b), "\uFEFF"))
	header, body := text, ""
	if kind == "automation" {
		if !strings.HasPrefix(text, "---\n") {
			return "", fmt.Errorf("%s: missing frontmatter", path)
		}
		head, tail, found := strings.Cut(text[3:]+"\n", "\n---\n")
		if !found {
			return "", fmt.Errorf("%s: missing closing frontmatter fence", path)
		}
		header, body = head, strings.TrimSuffix(tail, "\n")
		if strings.TrimSpace(header) == "" {
			header = "{}"
		}
	}
	if err := decode([]byte(header), kind, dst); err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	return body, nil
}

func checkTree(dir string) error {
	return filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s: symlinks are not supported", path)
		}
		if !d.IsDir() && !d.Type().IsRegular() {
			return fmt.Errorf("%s: expected a regular file", path)
		}
		if filepath.Dir(path) == filepath.Clean(dir) {
			switch d.Name() {
			case "workers", "runners", "webhooks", "benchmarks", "blueprint", "stages", "scorers", "skills":
				return fmt.Errorf("%s: not supported in the Copilot factory profile", path)
			}
		}
		return nil
	})
}

func Load(dir string) (*Factory, error) {
	if err := checkTree(dir); err != nil {
		return nil, err
	}
	var m manifest
	if _, err := readDoc(filepath.Join(dir, "factory.yaml"), "factory", &m); err != nil {
		return nil, err
	}
	repo, err := githubapi.ParseRepo(m.Repos[0].String())
	if err != nil {
		return nil, err
	}
	f := &Factory{Repo: repo, Group: m.Copilot.Group, Type: m.Copilot.Type, Automations: make(map[string]githubapi.Spec)}
	if f.Type == "" {
		f.Type = "personal"
	}
	if m.Defaults.Harness != nil {
		m.Defaults.Model = m.Defaults.Harness.Model
	}
	root := filepath.Join(dir, "automations")
	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return f, nil
	}
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		slug := entry.Name()
		if !entry.IsDir() || !ValidSlug(slug) {
			return nil, fmt.Errorf("%s: expected slug directory, got %q", root, slug)
		}
		path := filepath.Join(root, slug, "automation.md")
		var a automation
		body, err := readDoc(path, "automation", &a)
		if err != nil {
			return nil, err
		}
		spec, err := a.resolve(slug, body, m)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		f.Automations[slug] = spec
	}
	if err := checkReferences(f); err != nil {
		return nil, err
	}
	return f, nil
}

func (a automation) resolve(slug, body string, m manifest) (githubapi.Spec, error) {
	spec := githubapi.Spec{Name: slug, Prompt: body, Enabled: true, ActorWrite: true, Tools: []string{}}
	if strings.TrimSpace(body) == "" || utf8.RuneCountInString(body) > 10000 {
		return spec, fmt.Errorf("automation prompt must be nonblank and at most 10000 characters")
	}
	if a.Name != "" {
		spec.Name = a.Name
	}
	if a.Enabled != nil {
		spec.Enabled = *a.Enabled
	}
	scope := m.Copilot.Scope
	if m.Copilot.Actor != nil {
		spec.ActorWrite = *m.Copilot.Actor
	}
	for _, l := range []layer{m.Defaults.layer, a.layer} {
		if l.Model != "" {
			spec.Model = l.Model
		}
		s := l.Settings
		if s.Scope != "" {
			scope = s.Scope
		}
		if s.Tools != nil {
			spec.Tools = s.Tools
		}
		if s.Effort != nil {
			spec.Effort = *s.Effort
		}
		if s.History != nil {
			spec.History = *s.History
		}
		if s.Actor != nil {
			spec.ActorWrite = *s.Actor
		}
	}
	var err error
	spec.Triggers, err = buildTriggers(a.Triggers, scope)
	return spec, err
}
