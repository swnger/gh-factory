package evals

import (
	"context"
	"fmt"
	"io/fs"
	"os/exec"
	"path"
	"strings"

	"github.com/swnger/gh-factory/internal/ofs"
	"go.yaml.in/yaml/v3"
)

const (
	// Commits from before the move to ofs.DefaultDir keep their factory here.
	legacyDir    = ".copilot-factory"
	referenceDir = "examples/reference-factory"
)

type toolSettings struct {
	Tools []string
}

type Automation struct {
	Slug          string `yaml:"-"`
	Name          string `yaml:"displayName"`
	Stage, Worker string
	Enabled       bool
	Triggers      []map[string]any
	Copilot       toolSettings `yaml:"x-copilot" json:"-"`
	Publishes     string       `yaml:"-"`
}

type Blueprint struct {
	Start     map[string]any
	Stages    map[string]map[string]any
	Order     []string
	Parent    map[string]string
	GateOrder map[string][]string
}

// OFS stage names are globally unique, including in nested scopes. Keep
// their parents and the YAML order that JSON objects would otherwise lose.
func (b *Blueprint) UnmarshalYAML(node *yaml.Node) error {
	b.Stages = map[string]map[string]any{}
	b.Parent = map[string]string{}
	b.GateOrder = map[string][]string{}
	return b.scope(node, "")
}

func (b *Blueprint) scope(node *yaml.Node, parent string) error {
	var fields map[string]yaml.Node
	if err := node.Decode(&fields); err != nil {
		return err
	}
	for _, key := range []string{"stages", "gates"} {
		if n, ok := fields[key]; ok && n.Kind != yaml.MappingNode {
			return fmt.Errorf("expected a mapping for %s at line %d", key, n.Line)
		}
	}
	if parent == "" {
		start := fields["start"]
		if err := start.Decode(&b.Start); err != nil {
			return err
		}
	}
	gates := fields["gates"].Content
	for i := 0; i < len(gates); i += 2 {
		b.GateOrder[parent] = append(b.GateOrder[parent], gates[i].Value)
	}
	stages := fields["stages"].Content
	for i := 0; i < len(stages); i += 2 {
		key, value := stages[i].Value, stages[i+1]
		var definition map[string]any
		if err := value.Decode(&definition); err != nil {
			return err
		}
		delete(definition, "stages")
		b.Order = append(b.Order, key)
		b.Parent[key], b.Stages[key] = parent, definition
		if err := b.scope(value, key); err != nil {
			return err
		}
	}
	return nil
}

type Revision struct {
	SHA            string `yaml:"-"`
	Directory      string `yaml:"-"`
	Summary        string `yaml:"-"`
	Name           string
	Blueprint      Blueprint
	MissionControl ofs.MissionControl `yaml:"x-mission-control"`
	Defaults       struct {
		Copilot toolSettings `yaml:"x-copilot"`
	} `yaml:"workerDefaults" json:"-"`
	Automations []Automation      `yaml:"-"`
	Files       map[string]string `yaml:"-"`
}

func revision(ctx context.Context, ref, dir string) (Revision, error) {
	r := Revision{Files: map[string]string{}}
	r.MissionControl.CandidateLabel = "eval: candidate"
	b, err := exec.CommandContext(ctx, "git", "rev-parse", "--verify", "--end-of-options", ref+"^{commit}").Output()
	if err != nil {
		return r, fmt.Errorf("cannot resolve local commit %q. Run inside the factory's Git checkout and check that the commit exists", ref)
	}
	r.SHA = strings.TrimSpace(string(b))
	b, err = exec.CommandContext(ctx, "git", "show", "-s", "--format=%cs · %s", r.SHA).Output()
	if err != nil {
		return r, err
	}
	r.Summary = strings.TrimSpace(string(b))
	// Resolve each commit independently so comparisons can span a directory move.
	dirs := []string{ofs.DefaultDir, legacyDir, ".", referenceDir}
	if dir != "" {
		dir = path.Clean(dir)
		if !fs.ValidPath(dir) {
			return r, fmt.Errorf("use a repository-relative factory directory")
		}
		dirs = []string{dir}
	}
	var tree string
	for _, root := range dirs {
		tree = r.SHA + ":"
		if root != "." {
			tree += root + "/"
		}
		b, err = exec.CommandContext(ctx, "git", "cat-file", "blob", tree+"factory.yaml").Output()
		if err == nil {
			r.Directory = root
			break
		}
	}
	if err != nil {
		return r, fmt.Errorf("no factory.yaml in %s at %s; give a committed factory directory", strings.Join(dirs, ", "), ref)
	}
	r.Files["factory.yaml"] = string(b)
	if err := yaml.Unmarshal(b, &r); err != nil {
		return r, err
	}
	procedures := map[string]bool{}
	for _, stage := range r.Blueprint.Stages {
		prompt, _ := stage["prompt"].(map[string]any)
		if file, ok := prompt["file"].(string); ok {
			procedures[path.Clean(file)] = true
		}
	}
	b, err = exec.CommandContext(ctx, "git", "ls-tree", "--full-tree", "-rz", "--name-only", strings.TrimSuffix(tree, "/")).Output()
	if err != nil {
		return r, err
	}
	workers := map[string]toolSettings{}
	var foreman string
	for file := range strings.SplitSeq(string(b), "\x00") {
		kind, rest, _ := strings.Cut(file, "/")
		slug, name, _ := strings.Cut(rest, "/")
		automation := kind == "automations" && name == "automation.md"
		if !automation && kind != "workers" && kind != "stages" && kind != "skills" && !procedures[file] {
			continue
		}
		data, err := exec.CommandContext(ctx, "git", "cat-file", "blob", tree+file).Output()
		if err != nil {
			return r, err
		}
		r.Files[file] = string(data)
		if automation || kind == "workers" && name == "worker.md" {
			text := ofs.NormalizeLineEndings(strings.TrimPrefix(string(data), "\uFEFF"))
			front, ok := strings.CutPrefix(text, "---\n")
			front, _, end := strings.Cut("\n"+front+"\n", "\n---\n")
			if !ok || !end {
				return r, fmt.Errorf("missing frontmatter in %s", file)
			}
			if !automation {
				var worker struct {
					Role    string       `yaml:"workerRole"`
					Copilot toolSettings `yaml:"x-copilot"`
				}
				if err := yaml.Unmarshal([]byte(front), &worker); err != nil {
					return r, fmt.Errorf("%s: %w", file, err)
				}
				workers[slug] = worker.Copilot
				if worker.Role == "foreman" {
					foreman = slug
				}
				continue
			}
			a := Automation{Slug: slug, Enabled: true}
			if err := yaml.Unmarshal([]byte(front), &a); err != nil {
				return r, fmt.Errorf("%s: %w", file, err)
			}
			if a.Name == "" {
				a.Name = slug
			}
			r.Automations = append(r.Automations, a)
		}
	}
	for i := range r.Automations {
		a := &r.Automations[i]
		if a.Stage != "" {
			a.Worker, _ = r.Blueprint.Stages[a.Stage]["worker"].(string)
		} else if a.Worker == "" {
			a.Worker = foreman
		}
		tools := a.Copilot.Tools
		if tools == nil {
			tools = workers[a.Worker].Tools
		}
		if tools == nil {
			tools = r.Defaults.Copilot.Tools
		}
		a.Publishes = ofs.PublicationEvent(tools)
	}
	return r, nil
}
