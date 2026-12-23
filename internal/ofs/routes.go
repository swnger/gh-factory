package ofs

import (
	"fmt"
	"strings"
)

func labelNames(t trigger) []string {
	raw, _ := t.Filter["labels"].([]any)
	var names []string
	for _, label := range raw {
		names = append(names, label.(string))
	}
	return names
}

// Warnings describes declared workflow metadata that cannot be verified or
// executed by the adapter. Automations remain independently executable.
func (f *Factory) Warnings() []string {
	if f.source.Blueprint == nil {
		return nil
	}
	var warnings []string
	stageRuns := map[string]int{}
	stageEnabled := map[string]bool{}
	anyEnabled := false
	for _, r := range f.runs {
		if r.Stage != "" {
			stageRuns[r.Stage]++
			stageEnabled[r.Stage] = stageEnabled[r.Stage] || r.spec.Enabled
			anyEnabled = anyEnabled || r.spec.Enabled
		}
	}
	var inspect func(string, *scope)
	inspect = func(path string, b *scope) {
		siblings := map[string]*stage{}
		reverse := map[string][]string{}
		for _, item := range b.Stages {
			siblings[item.Name] = item.Value
			for _, edge := range item.Value.To {
				reverse[edge.Stage] = append(reverse[edge.Stage], item.Name)
			}
		}
		seen := map[string]bool{"end": true}
		queue := []string{"end"}
		for len(queue) > 0 {
			current := queue[0]
			queue = queue[1:]
			for _, previous := range reverse[current] {
				if !seen[previous] {
					seen[previous] = true
					queue = append(queue, previous)
				}
			}
		}
		check := func(field string, edges edges, start, active bool) {
			for _, e := range edges {
				if e.Stage == "end" && !start {
					continue
				}
				if siblings[e.Stage] == nil {
					warnings = append(warnings, fmt.Sprintf("%s: destination stage %q does not exist in this scope", field, e.Stage))
					continue
				}
				if active && stageRuns[e.Stage] > 0 && !stageEnabled[e.Stage] {
					warnings = append(warnings, fmt.Sprintf("%s: all automations for stage %q are disabled", field, e.Stage))
				}
			}
		}
		check(path+".start", b.Start.To, true, anyEnabled)
		for _, item := range b.Stages {
			field := path + ".stages." + item.Name
			check(field, item.Value.To, false, stageEnabled[item.Name])
			if !seen[item.Name] {
				warnings = append(warnings, fmt.Sprintf("%s: no declared path to end", field))
			}
			if item.Value.Stages == nil && stageRuns[item.Name] == 0 {
				warnings = append(warnings, fmt.Sprintf("%s: stage has no automation", field))
			}
			if stageRuns[item.Name] > 0 && strings.TrimSpace(item.Value.Procedure) == "" {
				warnings = append(warnings, fmt.Sprintf("%s: stage procedure is empty; its automation uses only worker and automation instructions", field))
			}
			if item.Value.Stages != nil {
				warnings = append(warnings, fmt.Sprintf("%s: nested orchestration is not executed by Copilot automations", field))
				inspect(field, &item.Value.scope)
			}
		}
	}
	inspect("factory.yaml blueprint", f.source.Blueprint)
	return warnings
}
