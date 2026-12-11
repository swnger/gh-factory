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
	Changes []string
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
	p := &Plan{client: api, factory: f, lock: l, live: map[string]githubapi.Automation{}, managed: opts.Groups && f.Group != nil}
	for slug := range l.Automations {
		if _, ok := f.Automations[slug]; !ok {
			return nil, fmt.Errorf("locked automation %q is missing locally; refusing to prune it", slug)
		}
	}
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
			p.Changes = append(p.Changes, "create automation: "+slug)
		} else {
			a, err := api.Automation(ctx, id, p.managed)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", slug, err)
			}
			if a.Type != f.Type {
				return nil, fmt.Errorf("%s: cannot change immutable type %s to %s", slug, a.Type, f.Type)
			}
			p.live[slug] = a
			want, resolved := resolve(f.Automations[slug], l.Automations)
			if !resolved || !equal(want, a.Spec) {
				p.Changes = append(p.Changes, "update automation: "+slug)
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
	return p, nil
}

// Missing upstreams are omitted entirely in phase one, never replaced with an empty filter.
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
