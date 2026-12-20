package ofs

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

//go:embed schemas/*.json profile.json triggers.json
var schemas embed.FS

var compile = sync.OnceValues(func() (map[string]*jsonschema.Schema, error) {
	const base = "https://gh-factory.local/"
	c := jsonschema.NewCompiler()
	files, _ := schemas.ReadDir("schemas")
	paths := map[string]string{"triggers": "triggers.json"}
	// Prefix the Copilot profile schemas so OFS schema names cannot replace them.
	for _, name := range []string{"root", "settings", "trigger"} {
		paths["copilot-"+name] = "profile.json#/$defs/" + name
	}
	resources := []string{"profile.json", "triggers.json"}
	for _, file := range files {
		path := "schemas/" + file.Name()
		resources = append(resources, path)
		paths[strings.TrimSuffix(file.Name(), ".schema.json")] = path
	}
	for _, file := range resources {
		b, err := schemas.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var doc any
		if err := json.Unmarshal(b, &doc); err != nil {
			return nil, err
		}
		if err := c.AddResource(base+file, doc); err != nil {
			return nil, err
		}
	}
	out := make(map[string]*jsonschema.Schema)
	for name, path := range paths {
		s, err := c.Compile(base + path)
		if err != nil {
			return nil, err
		}
		out[name] = s
	}
	return out, nil
})

func validate(name string, v any) error {
	s, err := compile()
	if err != nil {
		return err
	}
	return s[name].Validate(v)
}

// MissionControl is local metadata. Both validation and the historical
// revision reader decode it without adding anything to worker settings.
type MissionControl struct {
	CandidateLabel string `yaml:"candidate_label"`
}

func (m *MissionControl) UnmarshalYAML(node *yaml.Node) error {
	var fields map[string]any
	if err := node.Decode(&fields); err != nil {
		return fmt.Errorf("x-mission-control: %w", err)
	}
	for key, value := range fields {
		if key != "candidate_label" {
			return fmt.Errorf("x-mission-control: unknown setting %q", key)
		}
		label, ok := value.(string)
		if !ok || strings.TrimSpace(label) == "" {
			return fmt.Errorf("x-mission-control.candidate_label: expected a nonblank label name")
		}
		m.CandidateLabel = strings.TrimSpace(label)
	}
	return nil
}

// Validate the JSON data model, then decode the same node so that ordered
// mappings retain their source order. The upstream schemas leave extensions open.
func decode(data []byte, kind string, dst any) error {
	d := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := d.Decode(&doc); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("expected a single YAML document")
	}
	var value any
	if err := doc.Decode(&value); err != nil {
		return err
	}
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &value); err != nil {
		return err
	}
	if kind != "skill" {
		if err := validate(kind, value); err != nil {
			if m, ok := value.(map[string]any); ok && kind == "factory" && m["schemaVersion"] == "0.1" {
				return fmt.Errorf(`schemaVersion: gh-factory supports only OFS "0.2.0"`)
			}
			if kind == "automation" {
				if m, ok := value.(map[string]any); ok && m["stage"] != nil {
					for _, k := range []string{"worker", "model", "harness", "runner", "secrets", "mcpServers", "requiredRepos"} {
						if _, exists := m[k]; exists {
							return fmt.Errorf("stage target forbids %s; remove it from this automation", k)
						}
					}
				}
			}
			return err
		}
		if err := extensions(value, kind); err != nil {
			return &targetError{err}
		}
		if err := unshared(value, kind); err != nil {
			return &targetError{err}
		}
	}
	if dst == nil {
		return nil
	}
	return doc.Decode(dst)
}

// unshared rejects the OFS 0.2.0 fields that this profile cannot resolve,
// so that a valid declaration never compiles without its effect.
func unshared(value any, kind string) error {
	m, _ := value.(map[string]any)
	const shared = "remove it; gh-factory does not resolve shared Factory components, so define the component locally"
	perWorker := "remove it or leave it empty; Copilot cannot limit hooks to one worker, so use the top-level hooks list in factory.yaml"
	if list, _ := m["hooks"].([]any); kind == "worker" && len(list) > 0 {
		return fmt.Errorf("hooks: %s", perWorker)
	}
	if _, ok := m["extends"]; ok {
		return fmt.Errorf("extends: %s", shared)
	}
	if _, ok := m["params"]; ok && kind == "worker" {
		return fmt.Errorf("params: %s", shared)
	}
	if model, _ := m["model"].(string); strings.HasPrefix(model, "router:") {
		return fmt.Errorf("model: %s", shared)
	}
	if kind != "factory" {
		return nil
	}
	if _, ok := m["agentDefaults"]; ok {
		return fmt.Errorf("agentDefaults: rename it to workerDefaults")
	}
	defaults, _ := m["workerDefaults"].(map[string]any)
	if model, _ := defaults["model"].(string); strings.HasPrefix(model, "router:") {
		return fmt.Errorf("workerDefaults.model: %s", shared)
	}
	if list, _ := defaults["hooks"].([]any); len(list) > 0 {
		return fmt.Errorf("workerDefaults.hooks: %s", perWorker)
	}
	var scope func(path string, s map[string]any) error
	scope = func(path string, s map[string]any) error {
		if _, ok := s["extends"]; ok {
			return fmt.Errorf("%s.extends: %s", path, shared)
		}
		stages, _ := s["stages"].(map[string]any)
		for _, name := range slices.Sorted(maps.Keys(stages)) {
			if st, ok := stages[name].(map[string]any); ok {
				if err := scope(path+".stages."+name, st); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if b, ok := m["blueprint"].(map[string]any); ok {
		return scope("blueprint", b)
	}
	return nil
}

func extensions(value any, path string) error {
	switch m := value.(type) {
	case map[string]any:
		for key, v := range m {
			if key == "x-copilot" {
				var schema string
				switch path {
				case "factory":
					schema = "copilot-root"
				case "factory.workerDefaults", "worker", "automation":
					schema = "copilot-settings"
				case "automation.triggers":
					schema = "copilot-trigger"
				default:
					return fmt.Errorf("%s: remove misplaced x-copilot", path)
				}
				if err := validate(schema, v); err != nil {
					return fmt.Errorf("%s.x-copilot: correct the GitHub settings: %w", path, err)
				}
			} else if !strings.HasPrefix(key, "x-") {
				if err := extensions(v, path+"."+key); err != nil {
					return err
				}
			}
		}
	case []any:
		for _, v := range m {
			if err := extensions(v, path); err != nil {
				return err
			}
		}
	}
	return nil
}
