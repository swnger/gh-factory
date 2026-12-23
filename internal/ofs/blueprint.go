package ofs

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

// OFS defines gates as an ordered mapping. Retain the same order for stages.
type named[T any] struct {
	Name  string
	Value T
}
type ordered[T any] []named[T]

func (o *ordered[T]) UnmarshalYAML(node *yaml.Node) error {
	for i := 0; i < len(node.Content); i += 2 {
		var item named[T]
		if node.Content[i].ShortTag() != "!!str" {
			return fmt.Errorf("use explicit string keys in ordered mappings")
		}
		item.Name = node.Content[i].Value
		if err := node.Content[i+1].Decode(&item.Value); err != nil {
			return err
		}
		*o = append(*o, item)
	}
	return nil
}

type edge struct{ Stage, When string }
type edges []edge

func (e *edges) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*e = edges{{Stage: n.Value}}
		return nil
	}
	return n.Decode((*[]edge)(e))
}

type gate struct{ When, Prompt, Outputs string }
type scope struct {
	Worker string
	Start  struct{ To edges }
	Stages ordered[*stage]
}
type stage struct {
	scope           `yaml:",inline"`
	Inputs, Outputs string
	Prompt          any
	Gates           ordered[gate]
	To              edges
	File, Procedure string `yaml:"-"`
}

func (s *source) checkScope(dir, path string, b *scope, ancestors []string) error {
	if _, ok := s.workers[b.Worker]; !ok {
		return fmt.Errorf("%s.worker: define worker %q", path, b.Worker)
	}
	for _, name := range ancestors {
		if b.Worker == name {
			return fmt.Errorf("%s.worker: remove recursive scope for %s", path, name)
		}
	}
	for _, item := range b.Stages {
		name, st := item.Name, item.Value
		field := path + ".stages." + name
		if s.stages[name] != nil {
			return fmt.Errorf("%s: choose a globally unique stage name", field)
		}
		s.stages[name] = st
		if _, ok := s.workers[st.Worker]; !ok {
			return fmt.Errorf("%s.worker: define worker %q", field, st.Worker)
		}
		if len(ancestors) > 0 && st.Worker == s.foreman {
			return fmt.Errorf("%s.worker: remove foreman from nested scope", field)
		}
		switch p := st.Prompt.(type) {
		case string:
			st.Procedure = p
		case map[string]any:
			st.File = p["file"].(string)
			if strings.EqualFold(filepath.Base(st.File), ".copilot-factory.lock.json") || !fs.ValidPath(strings.TrimPrefix(st.File, "./")) || strings.ContainsAny(st.File, `\:`) || !filepath.IsLocal(st.File) {
				return fmt.Errorf("%s.prompt.file: use a relative path inside the factory", field)
			}
			text, err := readText(filepath.Join(dir, filepath.FromSlash(st.File)))
			if err != nil {
				return fmt.Errorf("%s.prompt.file: %w", field, err)
			}
			st.Procedure = text
		default:
			if err := s.checkScope(dir, field, &st.scope, append(ancestors, b.Worker)); err != nil {
				return err
			}
		}
	}
	return nil
}
