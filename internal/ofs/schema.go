package ofs

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io"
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
	for _, name := range []string{"root", "settings", "trigger"} {
		paths[name] = "profile.json#/$defs/" + name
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
	}
	if dst == nil {
		return nil
	}
	return doc.Decode(dst)
}

func extensions(value any, path string) error {
	switch m := value.(type) {
	case map[string]any:
		for key, v := range m {
			if key == "x-copilot" {
				var schema string
				switch path {
				case "factory":
					schema = "root"
				case "factory.workerDefaults", "worker", "automation":
					schema = "settings"
				case "automation.triggers":
					schema = "trigger"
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
