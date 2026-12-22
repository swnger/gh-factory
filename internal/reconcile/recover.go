package reconcile

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/swnger/gh-factory/internal/githubapi"
	"github.com/swnger/gh-factory/internal/lockfile"
	"github.com/swnger/gh-factory/internal/ofs"
)

type reader interface {
	ListIDs(context.Context, string) ([]string, error)
	Automation(context.Context, string, bool) (githubapi.Automation, error)
}

func notFound(err error) bool {
	var httpErr *api.HTTPError
	return errors.As(err, &httpErr) && httpErr.StatusCode == 404
}

// Unlinked lists the automations on GitHub whose IDs are not in the lockfile.
func Unlinked(ctx context.Context, api reader, l *lockfile.Lock) ([]githubapi.Automation, error) {
	ids, err := api.ListIDs(ctx, "")
	if err != nil {
		return nil, err
	}
	saved := map[string]bool{}
	for _, id := range l.Automations {
		saved[id] = true
	}
	var out []githubapi.Automation
	for _, id := range ids {
		if saved[id] {
			continue
		}
		a, err := api.Automation(ctx, id, false)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	slices.SortFunc(out, func(a, b githubapi.Automation) int { return strings.Compare(a.Name+a.ID, b.Name+b.ID) })
	return out, nil
}

// Link saves the ID of an existing automation for a local definition. It never writes to GitHub.
func Link(ctx context.Context, api reader, f *ofs.Factory, l *lockfile.Lock, dir, slug, id string) (githubapi.Automation, error) {
	var a githubapi.Automation
	if err := linkable(f, l, slug); err != nil {
		return a, err
	}
	for other, saved := range l.Automations {
		if saved == id {
			return a, fmt.Errorf("ID %s is already saved for %q", id, other)
		}
	}
	a, err := api.Automation(ctx, id, false)
	if err != nil {
		return a, fmt.Errorf("cannot read automation %s on GitHub: %w", id, err)
	}
	if a.Type != f.Type {
		return a, fmt.Errorf("automation %s is %s, but this factory is %s; GitHub cannot change the type", id, a.Type, f.Type)
	}
	l.Automations[slug], l.Applied[slug] = id, fingerprint(a.Spec)
	if l.Pending == slug {
		l.Pending = ""
	}
	return a, l.Save(dir)
}

func linkable(f *ofs.Factory, l *lockfile.Lock, slug string) error {
	// Without a definition, the next apply would plan to delete the automation.
	if _, ok := f.Automations[slug]; !ok {
		return fmt.Errorf("no local automation %q; add automations/%s/automation.md first", slug, slug)
	}
	if id := l.Automations[slug]; id != "" {
		return fmt.Errorf("%q already has the saved ID %s; run gh factory forget %s first to replace it", slug, id, slug)
	}
	return nil
}

// Forget drops the saved ID or unconfirmed creation of slug and returns advice
// for the next apply. It never writes to GitHub.
func Forget(ctx context.Context, api reader, f *ofs.Factory, l *lockfile.Lock, dir, slug string) (string, error) {
	id := l.Automations[slug]
	if id == "" && l.Pending != slug {
		return "", fmt.Errorf("automation %q has no ID or unconfirmed creation in the lockfile", slug)
	}
	spec, local := f.Automations[slug]
	var advice string
	if id != "" {
		_, err := api.Automation(ctx, id, false)
		switch {
		case notFound(err):
			advice = fmt.Sprintf("GitHub did not find ID %s. It was deleted, or your token cannot access it.", id)
			if local {
				advice += " The next apply creates a new automation."
			}
		case err != nil:
			return "", fmt.Errorf("cannot check automation %s on GitHub; the lockfile is unchanged: %w", id, err)
		default:
			advice = fmt.Sprintf("ID %s still exists on GitHub and is no longer managed here.", id)
			if local {
				advice += fmt.Sprintf(" The next apply creates a duplicate unless you run gh factory link %s --id %s.", slug, id)
			}
		}
	} else {
		unlinked, err := Unlinked(ctx, api, l)
		if err != nil {
			return "", fmt.Errorf("cannot check GitHub for the unconfirmed automation; the lockfile is unchanged: %w", err)
		}
		advice = "No unsaved automation on GitHub has its name."
		for _, a := range unlinked {
			if local && a.Name == spec.Name {
				advice = fmt.Sprintf("GitHub has an unsaved automation with the same name. If it is this one, run gh factory link %s --id %s before you apply, or apply creates a duplicate.", slug, a.ID)
			}
		}
		if !local {
			advice = "It has no local definition, so the next apply ignores it. Check GitHub for an automation you no longer need."
		}
	}
	delete(l.Automations, slug)
	delete(l.Applied, slug)
	if l.Pending == slug {
		l.Pending = ""
	}
	return advice, l.Save(dir)
}
