package ofs

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/swnger/gh-factory/internal/githubapi"
)

type settings struct {
	Tools   []string `yaml:"tools,omitempty"`
	History *bool    `yaml:"continuous_history,omitempty"`
	Actor   *bool    `yaml:"require_actor_write_permission,omitempty"`
	Scope   string   `yaml:"write_scope,omitempty"`
}
type layer struct {
	Model    string         `yaml:"model,omitempty"`
	Harness  map[string]any `yaml:"harness,omitempty"`
	Runner   string         `yaml:"runner,omitempty"`
	Secrets  []string       `yaml:"secrets,omitempty"`
	Servers  map[string]any `yaml:"mcpServers,omitempty"`
	Required []repository   `yaml:"requiredRepos,omitempty"`
	Network  map[string]any `yaml:"networkPolicy,omitempty"`
	Settings settings       `yaml:"x-copilot,omitempty"`
}

// A run retains provenance alongside the API payload. Keep explicit clears
// distinguishable from omitted fields until all three layers have been applied.
type run struct {
	*automation
	slug      string
	spec      githubapi.Spec
	origin    map[string]string
	scope     string
	harness   string
	auth      any
	secrets   []string
	servers   map[string]any
	routes    []route
	approvals []string
}

func (r *run) inherit(path string, l layer) {
	h := l.Harness
	if l.Model != "" {
		r.spec.Model = l.Model
		r.harness = "github-copilot"
		r.origin["model"] = path + ".model"
		r.origin["type"] = path + ".model"
	}
	if v, ok := h["type"].(string); ok {
		r.harness = v
		r.origin["type"] = path + ".harness.type"
	}
	if v, ok := h["model"].(string); ok {
		r.spec.Model = v
		r.origin["model"] = path + ".harness.model"
	}
	if v, ok := h["reasoningLevel"]; ok {
		r.spec.Effort, _ = v.(string)
		r.origin["reasoningLevel"] = path + ".harness.reasoningLevel"
	}
	if v, ok := h["auth"]; ok {
		r.auth = v
		r.origin["auth"] = path + ".harness.auth"
	}
	if l.Secrets != nil {
		r.secrets = l.Secrets
		r.origin["secrets"] = path + ".secrets"
	}
	if l.Servers != nil {
		r.servers = l.Servers
		r.origin["mcpServers"] = path + ".mcpServers"
	}
	x := l.Settings
	if x.Scope != "" {
		r.scope = x.Scope
		r.origin["write_scope"] = path + ".x-copilot.write_scope"
	}
	if x.Tools != nil {
		r.spec.Tools = x.Tools
		r.origin["tools"] = path + ".x-copilot.tools"
	}
	if x.Actor != nil {
		r.spec.ActorWrite = *x.Actor
		r.origin["actor"] = path + ".x-copilot.require_actor_write_permission"
	}
	if x.History != nil {
		r.spec.History = *x.History
		r.origin["history"] = path + ".x-copilot.continuous_history"
	}
}

func (s *source) resolve(slug string, a *automation) (*run, error) {
	path := automationPath(slug)
	w := s.workers[a.Worker]
	r := &run{slug: slug, automation: a, origin: map[string]string{}, spec: githubapi.Spec{Name: slug, ActorWrite: true, Enabled: true, Tools: []string{}}}
	if a.Name != "" {
		r.spec.Name = a.Name
	}
	if a.Enabled != nil {
		r.spec.Enabled = *a.Enabled
	}
	r.inherit("factory.yaml", layer{Settings: settings{Actor: s.Copilot.Actor, Scope: s.Copilot.Scope}})
	r.inherit("factory.yaml.workerDefaults", s.Defaults)
	r.inherit(workerPath(a.Worker), w.layer)
	r.inherit(path, a.layer)
	if r.harness != "github-copilot" {
		return nil, fmt.Errorf("%s: select github-copilot", r.origin["type"])
	}
	if !slices.Contains([]string{"", "none", "low", "medium", "high", "xhigh", "max"}, r.spec.Effort) {
		return nil, fmt.Errorf("%s: choose a supported reasoning level or clear it", r.origin["reasoningLevel"])
	}
	for _, item := range []struct {
		name string
		set  bool
	}{{"auth", r.auth != nil}, {"secrets", len(r.secrets) > 0}, {"mcpServers", len(r.servers) > 0}} {
		if item.set {
			return nil, fmt.Errorf("%s: unsupported by Copilot; clear this setting", r.origin[item.name])
		}
	}
	var err error
	r.spec.Triggers, err = buildTriggers(a.Triggers, r.scope)
	if err != nil {
		return nil, fmt.Errorf("%s triggers: correct the event or filter: %w", path, err)
	}
	return r, nil
}

func (s *source) compile() (*Factory, error) {
	if s.unsupported != "" {
		return nil, fmt.Errorf("%s: remove this resource; Copilot cannot execute it", s.unsupported)
	}
	if len(s.Repos) != 1 || len(s.Forges) > 1 || len(s.Forges) == 1 && s.Forges[0] != "github" {
		return nil, fmt.Errorf("factory.yaml repositories: use one repository on GitHub")
	}
	if r := s.Repos[0]; r.Deferred || r.Forge != "" && r.Forge != "github" {
		return nil, fmt.Errorf("factory.yaml repositories: use one GitHub repository without deferred checkout")
	}
	repo, err := githubapi.ParseRepo(s.Repos[0].Repo.String())
	if err != nil {
		return nil, fmt.Errorf("factory.yaml repositories: %w", err)
	}
	if len(s.Secrets) > 0 || len(s.Servers) > 0 || s.Network != nil || s.Cloud != nil || len(s.Integrations) > 0 || s.ScorerDefaults != nil {
		return nil, fmt.Errorf("factory.yaml: remove unsupported secrets, mcpServers, networkPolicy, cloudProviders, integrations or scorerDefaults")
	}
	for name, w := range s.workers {
		if w.Network != nil || len(w.Spawn) > 0 {
			return nil, fmt.Errorf("%s: remove unsupported networkPolicy or child spawning (spawnableBy)", workerPath(name))
		}
	}
	f := &Factory{Repo: repo, Type: s.Copilot.Type, Group: s.Copilot.Group, source: s, Automations: map[string]githubapi.Spec{}, runs: map[string]*run{}}
	if f.Type == "" {
		f.Type = "personal"
	}
	for _, slug := range slices.Sorted(maps.Keys(s.automations)) {
		if !ValidSlug(slug) {
			return nil, fmt.Errorf("%s: use a lowercase automation slug", automationPath(slug))
		}
		r, err := s.resolve(slug, s.automations[slug])
		if err != nil {
			return nil, err
		}
		f.runs[slug] = r
		f.Automations[slug] = r.spec
	}
	if _, err := f.CreationOrder(); err != nil {
		return nil, err
	}
	if err := f.mapRoutes(); err != nil {
		return nil, err
	}
	for _, slug := range f.Slugs() {
		r := f.runs[slug]
		r.spec.Prompt, err = f.prompt(r)
		if err != nil {
			return nil, err
		}
		f.Automations[slug] = r.spec
	}
	if err := f.checkHandoffs(); err != nil {
		return nil, err
	}
	return f, nil
}

func (w *worker) instructions() string {
	parts := []string{strings.TrimSpace(w.Body)}
	for _, name := range slices.Sorted(maps.Keys(w.Skills)) {
		parts = append(parts, w.Skills[name])
	}
	return strings.Join(parts, "\n\n")
}
