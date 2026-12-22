package reconcile

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/swnger/gh-factory/internal/githubapi"
	"github.com/swnger/gh-factory/internal/lockfile"
	"github.com/swnger/gh-factory/internal/ofs"
)

type remote interface {
	Automation(context.Context, string, bool) (githubapi.Automation, error)
	CreateAutomation(context.Context, githubapi.Create) (string, error)
	UpdateAutomation(context.Context, string, githubapi.Spec) error
	DeleteAutomation(context.Context, string) error
	Group(context.Context, string) (githubapi.Group, error)
	CreateGroup(context.Context, githubapi.GroupSpec, string) (githubapi.Group, error)
	UpdateGroup(context.Context, githubapi.Group, githubapi.GroupSpec) error
	Membership(context.Context, string, string, string, bool) (string, error)
}

// Options selects experimental behavior. The zero value never calls a group or
// membership API, even when the factory and lockfile still describe a group.
type Options struct {
	Groups bool
}

type Plan struct {
	client  remote
	factory *ofs.Factory
	lock    *lockfile.Lock
	live    map[string]githubapi.Automation
	group   githubapi.Group
	managed bool
	deletes []string // Saved automations with no local definition, dependents first.
	Changes []string
	details map[string][]string // Indented lines below a change.
}

// GroupsSkipped describes configured or saved group state that a run without
// Options.Groups leaves untouched, or "" when there is none.
func GroupsSkipped(f *ofs.Factory, l *lockfile.Lock) string {
	if f.Group == nil && l.Group == "" && l.GroupKey == "" {
		return ""
	}
	msg := "group management is experimental and off: the configured group is not being applied, and existing groups, memberships and lockfile IDs are left unchanged"
	if l.GroupKey != "" {
		msg += " (including the pending group_create_key)"
	}
	return msg + "; pass --experimental-groups to manage groups"
}

func Build(ctx context.Context, api remote, f *ofs.Factory, l *lockfile.Lock, opts Options) (*Plan, error) {
	p := &Plan{client: api, factory: f, lock: l, live: map[string]githubapi.Automation{}, details: map[string][]string{}, managed: opts.Groups && f.Group != nil}
	if opts.Groups && f.Group == nil && l.GroupKey != "" {
		return nil, fmt.Errorf("group creation is unconfirmed; restore the group configuration and retry apply with the saved group_create_key")
	}
	if opts.Groups && f.Group == nil && l.Group != "" {
		return nil, fmt.Errorf("locked group removed locally; refusing to delete it")
	}
	if p.managed {
		if l.Group == "" {
			p.Changes = append(p.Changes, "create group: "+f.Group.Name)
		} else {
			g, err := api.Group(ctx, l.Group)
			if err != nil {
				return nil, err
			}
			p.group = g
			if g.GroupSpec != *f.Group {
				p.Changes = append(p.Changes, "update group: "+f.Group.Name)
			}
		}
	}
	for _, slug := range f.Slugs() {
		id := l.Automations[slug]
		if id == "" {
			p.add("create automation: "+slug, describeCreate(slug, f.Automations[slug])...)
		} else {
			a, err := api.Automation(ctx, id, p.managed)
			if notFound(err) {
				return nil, fmt.Errorf("%s: GitHub did not find ID %s; if it was deleted, run gh factory forget %s and apply creates it again (a 404 can also mean missing access): %w", slug, id, slug, err)
			}
			if err != nil {
				return nil, fmt.Errorf("%s: %w", slug, err)
			}
			if a.Type != f.Type {
				return nil, fmt.Errorf("%s: cannot change immutable type %s to %s", slug, a.Type, f.Type)
			}
			p.live[slug] = a
			want, resolved := resolve(f.Automations[slug], l.Automations)
			if !resolved || !equal(want, a.Spec) {
				p.add("update automation: "+slug, append(p.drift(slug), describeUpdate(p.named(a.Spec), f.Automations[slug])...)...)
			}
			if p.managed && (len(a.UnavailableTags) > 0 || len(a.Tags) > 1) {
				return nil, fmt.Errorf("%s: cannot manage unavailable or ambiguous group membership", slug)
			}
		}
		if p.managed && !slices.Contains(p.live[slug].Tags, l.Group) {
			if id != "" && p.live[slug].MembershipVersion == "" {
				return nil, fmt.Errorf("%s: missing group membership version", slug)
			}
			if tags := p.live[slug].Tags; len(tags) > 0 {
				p.Changes = append(p.Changes, "detach "+slug+" from group: "+tags[0])
			}
			p.Changes = append(p.Changes, "attach "+slug+" to group: "+f.Group.Name)
		}
	}
	if err := p.planDeletes(ctx); err != nil {
		return nil, err
	}
	return p, nil
}

// planDeletes covers only IDs in the lockfile. Other automations on GitHub are not managed here.
func (p *Plan) planDeletes(ctx context.Context) error {
	removed := map[string]githubapi.Automation{}
	for slug, id := range p.lock.Automations {
		if _, ok := p.factory.Automations[slug]; ok {
			continue
		}
		a, err := p.client.Automation(ctx, id, false)
		if err != nil {
			return fmt.Errorf("%s is no longer defined locally, but its automation (ID %s) could not be read; run gh factory forget %s only after confirming on GitHub that it was deleted (a 404 can also mean missing access): %w", slug, id, slug, err)
		}
		removed[slug], p.live[slug] = a, a
	}
	// Delete an automation before the ones its triggers watch.
	slugs := slices.Sorted(maps.Keys(removed))
	seen := map[string]bool{}
	var visit func(string)
	visit = func(slug string) {
		if seen[slug] {
			return
		}
		seen[slug] = true
		for _, other := range slugs {
			for _, opts := range removed[other].Triggers {
				if ids, _ := opts["automation_ids"].([]any); slices.Contains(ids, any(removed[slug].ID)) {
					visit(other)
				}
			}
		}
		p.deletes = append(p.deletes, slug)
		p.add(fmt.Sprintf("delete automation: %s (%q, ID %s) and its data on GitHub", slug, removed[slug].Name, removed[slug].ID), p.drift(slug)...)
	}
	for _, slug := range slugs {
		visit(slug)
	}
	return nil
}

func (p *Plan) add(change string, details ...string) {
	p.Changes = append(p.Changes, change)
	p.details[change] = details
}

// drift reports whether GitHub changed since the last apply this lockfile recorded.
func (p *Plan) drift(slug string) []string {
	switch p.lock.Applied[slug] {
	case fingerprint(p.live[slug].Spec):
		return nil
	case "":
		return []string{"note: the lockfile has no record of the last apply, so edits made on GitHub cannot be detected"}
	}
	return []string{"WARNING: changed on GitHub since the last apply recorded in this lockfile; apply discards that change"}
}

// named replaces saved upstream IDs with their slugs, as in local definitions.
func (p *Plan) named(spec githubapi.Spec) githubapi.Spec {
	slugs := map[string]string{}
	for slug, id := range p.lock.Automations {
		slugs[id] = slug
	}
	spec.Triggers = maps.Clone(spec.Triggers)
	for event, opts := range spec.Triggers {
		refs, ok := opts["automation_ids"].([]any)
		if !ok {
			continue
		}
		refs = slices.Clone(refs)
		for i, ref := range refs {
			if id, _ := ref.(string); slugs[id] != "" {
				refs[i] = slugs[id]
			}
		}
		opts = maps.Clone(opts)
		opts["automation_ids"] = refs
		spec.Triggers[event] = opts
	}
	return spec
}

// Deletes reports whether applying the plan removes any automation.
func (p *Plan) Deletes() bool { return len(p.deletes) > 0 }

// String lists each change with its details, then the totals.
func (p *Plan) String() string {
	var b strings.Builder
	for _, change := range p.Changes {
		fmt.Fprintln(&b, change)
		for _, line := range p.details[change] {
			fmt.Fprintln(&b, "    "+line)
		}
	}
	return b.String() + p.Summary()
}

// Recheck fails if any automation changed on GitHub since Build read it.
func (p *Plan) Recheck(ctx context.Context) error {
	for _, slug := range slices.Sorted(maps.Keys(p.live)) {
		a, err := p.client.Automation(ctx, p.live[slug].ID, false)
		if err != nil {
			return fmt.Errorf("checking %s again before applying: %w", slug, err)
		}
		if !equal(a.Spec, p.live[slug].Spec) {
			return fmt.Errorf("%s changed on GitHub after the plan was shown; run apply again to see the new plan", slug)
		}
	}
	return nil
}

// Summary counts the planned changes. Group membership changes count as updates.
func (p *Plan) Summary() string {
	var created, deleted int
	for _, change := range p.Changes {
		switch {
		case strings.HasPrefix(change, "create "):
			created++
		case strings.HasPrefix(change, "delete "):
			deleted++
		}
	}
	return fmt.Sprintf("Plan: %d to create, %d to update, %d to delete.", created, len(p.Changes)-created-deleted, deleted)
}

// A partial result indicates pending creations. It must never be sent to GitHub.
func resolve(spec githubapi.Spec, ids map[string]string) (githubapi.Spec, bool) {
	out := githubapi.Triggers{}
	resolved := true
	for event, opts := range spec.Triggers {
		refs, ok := opts["automation_ids"].([]any)
		if ok {
			values := make([]any, 0, len(refs))
			for _, ref := range refs {
				if id := ids[ref.(string)]; id != "" {
					values = append(values, id)
				}
			}
			if len(values) != len(refs) {
				resolved = false
				continue
			}
			opts = maps.Clone(opts)
			opts["automation_ids"] = values
		}
		out[event] = opts
	}
	spec.Triggers = out
	return spec, resolved
}

func equal(a, b githubapi.Spec) bool {
	return reflect.DeepEqual(normalize(a), normalize(b))
}

// Field order, set-valued lists and explicit REST defaults are not drift.
func normalize(s githubapi.Spec) githubapi.Spec {
	s.Prompt = ofs.NormalizeLineEndings(s.Prompt)
	s.Tools = slices.Sorted(slices.Values(s.Tools))
	triggers := githubapi.Triggers{}
	for event, opts := range s.Triggers {
		cp := maps.Clone(opts)
		if cp == nil {
			cp = githubapi.Options{}
		}
		for k, v := range cp {
			if v == nil || (k == "allow_copilot_triggers" && v == false) || (k == "write_scope" && v == "trigger") {
				delete(cp, k)
				continue
			}
			switch vs := v.(type) {
			case int:
				cp[k] = float64(vs) // REST JSON numbers decode as float64.
			case []any:
				sorted := slices.Clone(vs)
				slices.SortFunc(sorted, func(a, b any) int { return strings.Compare(fmt.Sprint(a), fmt.Sprint(b)) })
				cp[k] = sorted
			}
		}
		if event == "interval" {
			delete(cp, "write_scope")
			cadence, _ := cp["cadence"].([]any)
			weekly := slices.Contains(cadence, "weekly")
			if weekly || slices.Contains(cadence, "daily") {
				if cp["hour_utc"] == float64(0) {
					delete(cp, "hour_utc")
				}
				if cp["minute_utc"] == float64(0) {
					delete(cp, "minute_utc")
				}
			}
			if weekly && cp["day_of_week"] == float64(1) {
				delete(cp, "day_of_week")
			}
		}
		triggers[event] = cp
	}
	s.Triggers = triggers
	return s
}
