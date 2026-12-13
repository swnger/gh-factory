package evals

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"go.yaml.in/yaml/v3"
)

type Automation struct {
	Name     string `yaml:"displayName"`
	Stage    string
	Triggers []map[string]any
}

type Revision struct {
	SHA       string `yaml:"-"`
	Summary   string `yaml:"-"`
	Name      string
	Blueprint struct {
		Start  map[string]any
		Stages map[string]map[string]any
	}
	Automations []Automation      `yaml:"-"`
	Files       map[string]string `yaml:"-"`
}

func revision(ctx context.Context, ref string) (Revision, error) {
	r := Revision{Files: map[string]string{}}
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
	b, err = exec.CommandContext(ctx, "git", "ls-tree", "--full-tree", "-r", "--name-only", r.SHA+":.copilot-factory").Output()
	if err != nil {
		return r, fmt.Errorf("no .copilot-factory at %s", ref)
	}
	for path := range strings.Lines(string(b)) {
		path = strings.TrimSpace(path)
		if path != "factory.yaml" && !strings.HasPrefix(path, "automations/") && !strings.HasPrefix(path, "workers/") && !strings.HasPrefix(path, "stages/") {
			continue
		}
		data, err := exec.CommandContext(ctx, "git", "cat-file", "blob", r.SHA+":.copilot-factory/"+path).Output()
		if err != nil {
			return r, err
		}
		r.Files[path] = string(data)
		if path == "factory.yaml" {
			if err := yaml.Unmarshal(data, &r); err != nil {
				return r, err
			}
		}
		if strings.HasSuffix(path, "/automation.md") {
			_, front, ok := strings.Cut(strings.ReplaceAll(string(data), "\r\n", "\n"), "---\n")
			front, _, end := strings.Cut(front, "\n---")
			var a Automation
			if !ok || !end || yaml.Unmarshal([]byte(front), &a) != nil {
				return r, fmt.Errorf("invalid automation %s", path)
			}
			r.Automations = append(r.Automations, a)
		}
	}
	if len(r.Blueprint.Stages) == 0 {
		return r, fmt.Errorf("no blueprint stages at %s", ref)
	}
	return r, nil
}
