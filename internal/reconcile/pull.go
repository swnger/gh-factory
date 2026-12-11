package reconcile

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/swnger/gh-factory/internal/githubapi"
	"github.com/swnger/gh-factory/internal/lockfile"
	"github.com/swnger/gh-factory/internal/ofs"
)

type source interface {
	ListIDs(context.Context, string) ([]string, error)
	Automation(context.Context, string, bool) (githubapi.Automation, error)
	Group(context.Context, string) (githubapi.Group, error)
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

type PullOptions struct {
	Group, Type           string
	Ungrouped, SkipGroups bool
}

func Pull(ctx context.Context, api source, repo githubapi.Repo, options PullOptions, dir string) error {
	group, kind := options.Group, options.Type
	return ofs.NewDirectory(dir, func(tmp string) error {
		f := &ofs.Factory{Repo: repo, Type: kind, Automations: map[string]githubapi.Spec{}}
		l := lockfile.New(repo.String())
		ids, err := api.ListIDs(ctx, group)
		if err != nil {
			return err
		}
		idToSlug := map[string]string{}
		var memberships []string
		slices.Sort(ids)
		for _, id := range ids {
			a, err := api.Automation(ctx, id, !options.SkipGroups)
			if err != nil {
				if !options.SkipGroups {
					return fmt.Errorf("reading automation and membership (if groups are unavailable, pull with --skip-groups): %w", err)
				}
				return err
			}
			if kind != "" && a.Type != kind {
				if group != "" {
					return fmt.Errorf("group %s contains %s automations, not %s", group, a.Type, kind)
				}
				continue
			}
			if options.SkipGroups {
				a.Tags, a.UnavailableTags = nil, nil
			}
			if options.Ungrouped && len(a.Tags)+len(a.UnavailableTags) > 0 {
				continue
			}
			if len(a.Tags) > 1 || len(a.UnavailableTags) > 0 {
				return fmt.Errorf("%s: cannot import unavailable or ambiguous group membership", id)
			}
			if group != "" && !slices.Contains(a.Tags, group) {
				return fmt.Errorf("%s: group membership changed during pull", id)
			}
			if len(idToSlug) == 0 {
				memberships = a.Tags
				f.Type = a.Type
			}
			if !slices.Equal(memberships, a.Tags) || f.Type != a.Type {
				return fmt.Errorf("mixed groups or ownership types; narrow pull with --group, --ungrouped or --type")
			}
			base := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(a.Name), "-"), "-")
			if !ofs.ValidSlug(base) {
				base = "automation"
			}
			slug := base
			for i := 2; l.Automations[slug] != ""; i++ {
				slug = fmt.Sprintf("%s-%d", base, i)
			}
			idToSlug[id], l.Automations[slug] = slug, id
			f.Automations[slug] = a.Spec
		}
		if len(memberships) > 0 {
			group = memberships[0]
		}
		if group != "" {
			g, err := api.Group(ctx, group)
			if err != nil {
				return err
			}
			f.Group, l.Group = &g.GroupSpec, g.ID
		}
		if f.Type == "" {
			f.Type = "personal"
		}
		for slug, s := range f.Automations {
			for _, opts := range s.Triggers {
				if refs, ok := opts["automation_ids"].([]any); ok {
					for i, ref := range refs {
						id, ok := ref.(string)
						if !ok || idToSlug[id] == "" {
							return fmt.Errorf("%s references an upstream outside this factory: %v", slug, ref)
						}
						refs[i] = idToSlug[id]
					}
				}
			}
		}
		if err := ofs.Write(tmp, f); err != nil {
			return err
		}
		return l.Save(tmp)
	})
}
