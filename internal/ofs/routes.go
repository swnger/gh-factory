package ofs

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// An entry is an actual trigger, never an action inferred from a stage name.
type entry struct {
	run     *run
	trigger trigger
	index   int
}

func (e entry) path() string {
	return fmt.Sprintf("%s triggers[%d]", automationPath(e.run.slug), e.index)
}
func (e entry) copilot() bool { return e.trigger.Copilot["allow_copilot_triggers"] == true }
func labelNames(t trigger) []string {
	raw, _ := t.Filter["labels"].([]any)
	var names []string
	for _, label := range raw {
		names = append(names, label.(string))
	}
	return names
}
func (e entry) label() string {
	labels, _ := e.trigger.Filter["labels"].([]any)
	if len(labels) != 1 {
		return ""
	}
	label, _ := labels[0].(string)
	if label != strings.TrimSpace(label) {
		return ""
	}
	return label
}
func resource(event string) string {
	for _, prefix := range []string{"issue", "pull_request"} {
		if strings.HasPrefix(event, prefix+"_") {
			return prefix
		}
	}
	return ""
}

// A route is one ordered transition out of a stage. Prompts and the Foreman
// skill describe it for different readers.
type route struct {
	when, stage, label, item string
	approval                 *named[gate]
}

func noun(event string) string { return strings.ReplaceAll(resource(event), "_", " ") }
func (r *run) require(tools ...string) error {
	for _, tool := range tools {
		if !slices.Contains(r.spec.Tools, tool) {
			return fmt.Errorf("%s x-copilot.tools: %s is required for this action; change the action or explicitly authorize the tool", automationPath(r.slug), tool)
		}
	}
	return nil
}

func (f *Factory) mapRoutes() error {
	b := f.source.Blueprint
	if b == nil {
		return nil
	}
	index := map[string][]entry{}
	labels := map[string]entry{}
	for _, slug := range f.Slugs() {
		r := f.runs[slug]
		if r.Stage == "" {
			continue
		}
		for i, t := range r.Triggers {
			e := entry{r, t, i}
			if r.spec.Enabled && strings.HasSuffix(t.Event, "_labeled") {
				for _, v := range labelNames(t) {
					key := t.Event + " " + strings.ToLower(v)
					if prev, ok := labels[key]; ok && prev.run.Stage != r.Stage {
						return fmt.Errorf("%s filter.labels: conflicts with %s; use distinct labels for different stages", e.path(), prev.path())
					}
					labels[key] = e
				}
			}
			index[r.Stage] = append(index[r.Stage], e)
		}
	}
	for _, item := range b.Stages {
		name, st := item.Name, item.Value
		path := "factory.yaml blueprint.stages." + name
		if st.Worker == b.Worker {
			return fmt.Errorf("%s.worker: Copilot cannot guarantee an inline Foreman session. Use an independent worker", path)
		}
		if st.Stages != nil {
			return fmt.Errorf("%s.stages: nested sessions are unsupported; use independent event targets", path)
		}
		if len(index[name]) == 0 {
			return fmt.Errorf("%s: add an automation with stage %q", path, name)
		}
		if strings.TrimSpace(st.Procedure) == "" {
			return fmt.Errorf("%s.prompt: supply a nonblank procedure", path)
		}
		if len(st.Gates) > 1 {
			return fmt.Errorf("%s.gates: multiple ordered pauses cannot resume safely; use one gate per stage", path)
		}
		for _, slug := range f.Slugs() {
			r := f.runs[slug]
			if r.Stage != name {
				continue
			}
			if err := mapDecisions(r, st, index); err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
		}
	}
	for _, slug := range f.Slugs() {
		r := f.runs[slug]
		if r.Stage == "" {
			continue
		}
		if err := f.checkEntry(r); err != nil {
			return fmt.Errorf("%s stage %s: %w", automationPath(slug), r.Stage, err)
		}
	}
	return nil
}

func (f *Factory) checkEntry(r *run) error {
	role := f.source.workers[r.Worker].Role
	publish := slices.Contains(r.spec.Tools, "report_progress") || slices.Contains(r.spec.Tools, "create_pull_request")
	if role == "triage" || role == "spec" {
		if err := r.require("github/issue_read", "github/add_issue_comment"); err != nil {
			return err
		}
		for _, t := range r.Triggers {
			if t.Event == "issue_labeled" {
				if err := r.require("github/update_issue_labels"); err != nil {
					return err
				}
			}
		}
	}
	if role == "implement" || publish {
		if !r.spec.ActorWrite || len(r.Triggers) != 1 {
			return fmt.Errorf("require_actor_write_permission must be true with a single human label event")
		}
		e := entry{r, r.Triggers[0], 0}
		if e.copilot() || e.label() == "" {
			return fmt.Errorf("triggers: require a single label and exclude Copilot for publication")
		}
		if e.trigger.Event == "issue_labeled" && len(r.approvals) > 0 {
			return r.require("github/issue_read", "github/search_pull_requests", "github/pull_request_read", "github/add_issue_comment", "report_progress", "create_pull_request")
		}
		if e.trigger.Event == "pull_request_labeled" && !slices.Contains(r.spec.Tools, "create_pull_request") {
			return r.require("github/pull_request_read", "github/issue_read", "github/add_issue_comment", "report_progress")
		}
		return fmt.Errorf("triggers: require an issue approval gate or a human PR revision request before publication")
	}
	if role == "review" || role == "verify" {
		for i, t := range r.Triggers {
			if t.Event != "pull_request_opened" && t.Event != "pull_request_synchronize" {
				continue
			}
			for _, other := range f.runs {
				if other.Stage != "" && other.spec.Enabled && r.spec.Enabled && slices.Contains(other.spec.Tools, "report_progress") && t.Copilot["allow_copilot_triggers"] != true {
					return fmt.Errorf("triggers[%d]: allow_copilot_triggers excludes the published PR event; enable it or remove the dependency", i)
				}
			}
		}
		if err := r.require("github/pull_request_read", "github/issue_read", "github/add_issue_comment"); err != nil {
			return err
		}
	}
	return nil
}

func mapDecisions(r *run, st *stage, index map[string][]entry) error {
	usedGate := false
	for i, e := range st.To {
		if e.Stage == "end" {
			r.routes = append(r.routes, route{when: e.When, stage: e.Stage})
			continue
		}
		var approval *named[gate]
		if len(st.Gates) == 1 {
			g := &st.Gates[0]
			mention, err := regexp.Compile(`(^|[^[:alnum:]_])` + regexp.QuoteMeta(g.Name) + `($|[^[:alnum:]_])`)
			if err != nil {
				return fmt.Errorf("gates: use a shorter gate name")
			}
			if g.Value.When == "" || mention.MatchString(e.When) {
				approval = g
				usedGate = true
			}
		}
		dest, err := handoff(r, index[e.Stage], approval != nil)
		if err != nil {
			return fmt.Errorf("to[%d] -> %s: %w", i, e.Stage, err)
		}
		label := dest.label()
		if approval != nil {
			if err := r.require("github/add_issue_comment"); err != nil {
				return err
			}
			read := "github/issue_read"
			if dest.trigger.Event == "pull_request_labeled" {
				read = "github/pull_request_read"
			}
			if err := dest.run.require(read); err != nil {
				return err
			}
			if len(index[e.Stage]) != 1 || !dest.run.spec.ActorWrite {
				return fmt.Errorf("to[%d] -> %s at %s: use one label entry and require_actor_write_permission for this gate", i, e.Stage, dest.path())
			}
			decision := fmt.Sprintf("- %s, asked by %s: \"%s\" Expected answer: %s", approval.Name, r.Stage, approval.Value.Prompt, approval.Value.Outputs)
			if !slices.Contains(dest.run.approvals, decision) {
				dest.run.approvals = append(dest.run.approvals, decision)
			}
		} else if err := r.require("github/update_issue_labels"); err != nil {
			return err
		}
		r.routes = append(r.routes, route{when: e.When, stage: e.Stage, label: label, item: noun(dest.trigger.Event), approval: approval})
	}
	if len(st.Gates) > 0 && !usedGate {
		return fmt.Errorf("gates.%s: reference the gate in a transition to a human label event", st.Gates[0].Name)
	}
	return nil
}

// mentions reports whether text names the label as a whole word.
func mentions(text, label string) bool {
	pattern := `(^|[^[:alnum:]_:-])` + regexp.QuoteMeta(label) + `($|[^[:alnum:]_:-])`
	return regexp.MustCompile(pattern).MatchString(text)
}

// checkHandoffs compares each stage prompt with the triggers and gates, since
// the prompt is source text that the compiler never extends. A stage prompt
// names the labels that start it, the label of each next stage and the
// question of each gate, and no label of a stage it does not route to.
func (f *Factory) checkHandoffs() error {
	starts := map[string]string{}
	for _, slug := range f.Slugs() {
		r := f.runs[slug]
		if r.Stage == "" {
			continue
		}
		for _, t := range r.Triggers {
			for _, label := range labelNames(t) {
				starts[label] = r.Stage
			}
		}
	}
	for _, slug := range f.Slugs() {
		r := f.runs[slug]
		st := f.source.stages[r.Stage]
		if st == nil {
			continue
		}
		procedure := st.File
		if procedure == "" {
			procedure = "factory.yaml blueprint.stages." + r.Stage + ".prompt"
		}
		where := fmt.Sprintf("%s: in %s or %s, ", automationPath(slug), procedure, workerPath(r.Worker))
		text := strings.Join(strings.Fields(r.spec.Prompt), " ")
		allowed := map[string]bool{}
		for _, t := range r.Triggers {
			for _, label := range labelNames(t) {
				allowed[label] = true
				if !mentions(text, label) {
					return fmt.Errorf("%sname %q, the label that starts stage %s", where, label, r.Stage)
				}
			}
		}
		for _, rt := range r.routes {
			if rt.label == "" {
				continue
			}
			allowed[rt.label] = true
			if !mentions(text, rt.label) {
				return fmt.Errorf("%sname %q, the label that starts stage %s", where, rt.label, rt.stage)
			}
		}
		for _, g := range st.Gates {
			question := strings.Join(strings.Fields(g.Value.Prompt), " ")
			if !strings.Contains(text, question) {
				return fmt.Errorf("%squote the question of gate %s: %q", where, g.Name, question)
			}
		}
		for _, label := range slices.Sorted(maps.Keys(starts)) {
			if !allowed[label] && mentions(text, label) {
				return fmt.Errorf("%sremove %q: it starts stage %s, and stage %s does not route there", where, label, starts[label], r.Stage)
			}
		}
	}
	return nil
}

func handoff(from *run, entries []entry, human bool) (entry, error) {
	kind := resource(from.Triggers[0].Event)
	for _, t := range from.Triggers {
		if kind == "" || resource(t.Event) != kind {
			if !human && from.spec.Triggers[t.Event]["write_scope"] != "repository" {
				return entry{}, fmt.Errorf("%s triggers: trigger write_scope cannot change labels on a different resource; use a same-item event", automationPath(from.slug))
			}
			return entry{}, fmt.Errorf("%s triggers: use one resource for trigger-scoped handoffs", automationPath(from.slug))
		}
	}
	var matches []entry
	var reasons []string
	for _, e := range entries {
		t := e.trigger
		var reason string
		switch {
		case from.spec.Enabled && !e.run.spec.Enabled:
			reason = "enable the destination"
		case t.Event != kind+"_labeled":
			reason = "use a " + kind + "_labeled event"
		case e.label() == "":
			reason = "specify exactly one filter.labels value"
		case e.copilot() == human:
			reason = fmt.Sprintf("set allow_copilot_triggers to %t for this actor", !human)
		case t.Filter["paths"] != nil:
			reason = "remove paths or use an external entry"
		default:
			if q := t.Filter["query"]; q != nil {
				for _, src := range from.Triggers {
					if q == "is:open" && !strings.HasSuffix(src.Event, "_closed") && src.Filter["query"] == nil {
						continue
					}
					if src.Filter["query"] != q {
						reason = "use matching query filters or is:open"
					}
				}
			}
		}
		if reason == "" {
			matches = append(matches, e)
		} else {
			reasons = append(reasons, e.path()+" "+reason)
		}
	}
	if len(matches) == 0 {
		return entry{}, fmt.Errorf("no compatible handoff. %s", strings.Join(reasons, ". "))
	}
	if len(matches) > 1 {
		return entry{}, fmt.Errorf("ambiguous handoff at %s and %s; keep one compatible trigger", matches[0].path(), matches[1].path())
	}
	return matches[0], nil
}
