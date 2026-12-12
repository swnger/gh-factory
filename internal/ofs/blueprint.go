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
	siblings := map[string]*stage{}
	for _, item := range b.Stages {
		name, st := item.Name, item.Value
		field := path + ".stages." + name
		if s.stages[name] != nil {
			return fmt.Errorf("%s: choose a globally unique stage name", field)
		}
		s.stages[name], siblings[name] = st, st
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
	// Validate every sibling edge, including disconnected entry points. Compute
	// reachability backwards from end so a loop with an exit is legal.
	reverse := map[string][]string{}
	check := func(from, field string, to edges) error {
		for i, e := range to {
			if siblings[e.Stage] == nil && (from == "start" || e.Stage != "end") {
				return fmt.Errorf("%s.to[%d]: %q is not a sibling stage; select a stage in this scope", field, i, e.Stage)
			}
			reverse[e.Stage] = append(reverse[e.Stage], from)
		}
		return nil
	}
	if err := check("start", path+".start", b.Start.To); err != nil {
		return err
	}
	for _, item := range b.Stages {
		if err := check(item.Name, path+".stages."+item.Name, item.Value.To); err != nil {
			return err
		}
	}
	queue := []string{"end"}
	seen := map[string]bool{}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		if !seen[name] {
			seen[name] = true
			queue = append(queue, reverse[name]...)
		}
	}
	if !seen["start"] {
		return fmt.Errorf("%s.start.to: end is unreachable; add an exit", path)
	}
	for _, item := range b.Stages {
		if !seen[item.Name] {
			return &targetError{fmt.Errorf("%s.stages.%s.to: add a reachable end for this entry", path, item.Name)}
		}
	}
	return nil
}
