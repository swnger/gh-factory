package ofs

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	agentsStart = "<!-- gh-factory:begin -->"
	agentsEnd   = "<!-- gh-factory:end -->"
)

// ReconcileAgents returns the proposed block when it differs, writing only on
// apply. Imported worker-only automations have no blueprint to publish.
func (f *Factory) ReconcileAgents(apply bool) (string, error) {
	if f.source.Blueprint == nil {
		return "", nil
	}
	root, err := repositoryRoot(f.source.dir)
	if err != nil {
		return "", err
	}
	if err := safeParents(root); err != nil {
		return "", err
	}
	path := filepath.Join(root, "AGENTS.md")
	var old string
	mode := os.FileMode(0644)
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("%s: expected a regular file, refuse symlinks", path)
		}
		mode = info.Mode().Perm()
		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		if !utf8.Valid(data) {
			return "", fmt.Errorf("%s: expected UTF-8", path)
		}
		old = string(data)
	} else if !os.IsNotExist(err) {
		return "", err
	}
	block := f.factoryMap()
	if strings.Contains(block, "<!-- gh-factory:") {
		return "", fmt.Errorf("factory source contains a reserved AGENTS.md marker")
	}
	block = agentsStart + "\n" + block + agentsEnd
	nl := "\n"
	if strings.Contains(old, "\r\n") {
		nl = "\r\n"
		block = strings.ReplaceAll(block, "\n", nl)
	}
	before, rest, start := strings.Cut(old, agentsStart)
	_, after, end := strings.Cut(rest, agentsEnd)
	switch {
	case !strings.Contains(old, "<!-- gh-factory:"):
		if old != "" {
			before += nl
			if !strings.HasSuffix(old, "\n") {
				before += nl
			}
		}
		after = nl
	case !start || !end || strings.Count(old, "<!-- gh-factory:") != 2 ||
		(before != "" && !strings.HasSuffix(before, "\n")) || !strings.HasPrefix(rest, nl) ||
		!strings.Contains(rest, "\n"+agentsEnd) || (after != "" && !strings.HasPrefix(after, nl)):
		return "", fmt.Errorf("%s: expected one pair of standalone gh-factory markers in order", path)
	}
	next := before + block + after
	if next == old {
		return "", nil
	}
	if apply {
		tmp, err := os.CreateTemp(root, ".gh-factory-*")
		if err != nil {
			return "", err
		}
		defer os.Remove(tmp.Name())
		_, err = tmp.WriteString(next)
		if err = errors.Join(err, tmp.Chmod(mode), tmp.Close()); err != nil {
			return "", err
		}
		if err := os.Rename(tmp.Name(), path); err != nil {
			return "", err
		}
	}
	return block, nil
}

func (f *Factory) factoryMap() string {
	var b, graph strings.Builder
	b.WriteString("## How this factory works\n\n")
	if description := strings.TrimSpace(f.source.Description); description != "" {
		b.WriteString(description + "\n\n")
	}
	order := map[string]int{}
	for i, st := range f.source.Blueprint.Stages {
		order[st.Name] = i
	}
	order[""] = len(order)
	var active []*run
	for _, slug := range f.Slugs() {
		if r := f.runs[slug]; r.spec.Enabled {
			active = append(active, r)
		}
	}
	if len(active) == 0 {
		return b.String() + "No enabled automations.\n"
	}
	slices.SortStableFunc(active, func(a, b *run) int { return cmp.Compare(order[a.Stage], order[b.Stage]) })
	// Use automation slugs, since several automations can enter one stage.
	escape := strings.NewReplacer("#", "#35;", `"`, "#34;", "|", "#124;", "<", "#60;", ">", "#62;", "\n", " ", "\r", " ")
	for _, r := range active {
		var events []string
		for _, t := range r.Triggers {
			event := strings.ReplaceAll(t.Event, "_", " ")
			if t.Schedule != nil {
				event = "schedule " + t.Schedule.Cron + " UTC"
			}
			if labels := labelNames(t); len(labels) > 0 {
				event += " " + strings.Join(labels, ", ")
			}
			if q, ok := t.Filter["query"].(string); ok && q != "is:open" {
				event += " " + q
			}
			if ids, ok := t.Filter["automation_ids"].([]any); ok {
				event += fmt.Sprint(" ", ids)
			}
			events = append(events, "`"+event+"`")
		}
		fmt.Fprintf(&b, "- **%s**", r.slug)
		if r.Worker != r.slug {
			fmt.Fprintf(&b, " (%s worker)", r.Worker)
		}
		b.WriteString(": ")
		if st := f.source.stages[r.Stage]; st != nil {
			b.WriteString(strings.TrimSpace(st.Outputs) + " ")
			fmt.Fprintf(&graph, "  a_%s[\"%s\"]\n", r.slug, r.slug)
		}
		b.WriteString(strings.Join(events, ", ") + "\n")
	}
	if graph.Len() == 0 {
		return b.String()
	}
	for _, r := range active {
		if r.Stage == "" {
			continue
		}
		for _, rt := range r.routes {
			label := rt.label
			if f.runs[rt.slug].gated {
				label = "human: " + label
			}
			fmt.Fprintf(&graph, "  a_%s -->|\"%s\"| a_%s\n", r.slug, escape.Replace(label), rt.slug)
		}
		event := PublicationEvent(r.spec.Tools)
		if event == "" {
			continue
		}
		for _, dest := range active {
			if dest.Stage != "" && dest.spec.Triggers[event]["allow_copilot_triggers"] == true {
				fmt.Fprintf(&graph, "  a_%s -. %s .-> a_%s\n", r.slug, event, dest.slug)
			}
		}
	}
	return b.String() + "\nSolid arrows show label handoffs. Dotted arrows show possible PR events.\n\n```mermaid\nflowchart TD\n" + graph.String() + "```\n"
}

// PublicationEvent identifies a possible new entry point after a stage ends.
// Permission to publish doesn't mean the worker actually did so.
func PublicationEvent(tools []string) string {
	if slices.Contains(tools, "create_pull_request") {
		return "pull_request_opened"
	}
	if slices.Contains(tools, "report_progress") {
		return "pull_request_synchronize"
	}
	return ""
}
