package reconcile

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"

	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/swnger/gh-factory/internal/githubapi"
)

func (p *Plan) Apply(ctx context.Context, dir string) error {
	order, err := p.factory.CreationOrder()
	if err != nil {
		return err
	}
	if p.managed {
		if err := p.ensureGroup(ctx, dir); err != nil {
			return err
		}
	}
	for _, slug := range order {
		if p.lock.Automations[slug] == "" {
			if err := p.create(ctx, dir, slug); err != nil {
				return err
			}
		}
	}
	for _, slug := range order {
		a := p.live[slug]
		if p.managed && !slices.Contains(a.Tags, p.lock.Group) {
			if err := p.moveToGroup(ctx, a); err != nil {
				return fmt.Errorf("%s: %w", slug, err)
			}
		}
		want, resolved := resolve(p.factory.Automations[slug], p.lock.Automations)
		if !resolved {
			return fmt.Errorf("%s: unresolved dependencies after creation", slug)
		}
		if !equal(want, a.Spec) {
			if err := p.client.UpdateAutomation(ctx, a.ID, want); err != nil {
				return fmt.Errorf("%s: %w", slug, err)
			}
		}
		if applied := fingerprint(want); p.lock.Applied[slug] != applied {
			p.lock.Applied[slug] = applied
			if err := p.lock.Save(dir); err != nil {
				return fmt.Errorf("%s is current on GitHub, but the lockfile could not record it: %w", slug, err)
			}
		}
	}
	// Updates above drop references to these IDs, so delete last.
	for _, slug := range p.deletes {
		if err := Delete(ctx, p.client, dir, p.lock, slug); err != nil {
			return err
		}
	}
	return nil
}

func (p *Plan) ensureGroup(ctx context.Context, dir string) error {
	f, l := p.factory, p.lock
	if l.Group == "" {
		fresh := l.GroupKey == ""
		if fresh {
			l.GroupKey = rand.Text()
			if err := l.Save(dir); err != nil {
				return err
			}
		}
		g, err := p.client.CreateGroup(ctx, *f.Group, l.GroupKey)
		if err != nil {
			var httpErr *api.HTTPError
			permanent := errors.As(err, &httpErr) &&
				httpErr.StatusCode >= 400 && httpErr.StatusCode < 500 &&
				httpErr.StatusCode != 408 && httpErr.StatusCode != 429
			deleted := errors.Is(err, githubapi.ErrGroupDeleted)
			// A rejected replay says nothing about whether an earlier create succeeded.
			if deleted || (fresh && permanent) {
				l.GroupKey = ""
				if saveErr := l.Save(dir); saveErr != nil {
					return errors.Join(err, fmt.Errorf("clearing rejected group create key: %w", saveErr))
				}
			}
			if deleted {
				return fmt.Errorf("retry apply to create a new group: %w", err)
			}
			return err
		}
		p.group, l.Group, l.GroupKey = g, g.ID, ""
		if err := l.Save(dir); err != nil {
			return err
		}
	}
	if p.group.GroupSpec != *f.Group {
		return p.client.UpdateGroup(ctx, p.group, *f.Group)
	}
	return nil
}

func (p *Plan) create(ctx context.Context, dir, slug string) error {
	f, l := p.factory, p.lock
	spec, resolved := resolve(f.Automations[slug], l.Automations)
	if !resolved {
		return fmt.Errorf("%s: resolve upstream IDs before creation", slug)
	}
	if p.managed {
		spec.Enabled = false
	}
	// Unlike tags, automation POST has no idempotency key. Journal before sending.
	l.Pending = slug
	if err := l.Save(dir); err != nil {
		return err
	}
	id, err := p.client.CreateAutomation(ctx, githubapi.Create{Spec: spec, Type: f.Type})
	if err != nil {
		var httpErr *api.HTTPError
		if errors.As(err, &httpErr) && httpErr.StatusCode >= 400 && httpErr.StatusCode < 500 && httpErr.StatusCode != 408 {
			l.Pending = ""
			return errors.Join(err, l.Save(dir))
		}
		return fmt.Errorf("%s: create outcome unknown; inspect GitHub and the lockfile: %w", slug, err)
	}
	l.Automations[slug], l.Pending = id, ""
	if err := l.Save(dir); err != nil {
		return fmt.Errorf("created %s with ID %s but could not save lockfile: %w", slug, id, err)
	}
	a, err := p.client.Automation(ctx, id, p.managed)
	if err != nil {
		return err
	}
	p.live[slug] = a
	return nil
}

func (p *Plan) moveToGroup(ctx context.Context, a githubapi.Automation) error {
	if len(a.UnavailableTags) > 0 || len(a.Tags) > 1 {
		return fmt.Errorf("cannot replace unavailable or ambiguous membership")
	}
	version := a.MembershipVersion
	if len(a.Tags) == 1 {
		var err error
		version, err = p.client.Membership(ctx, a.ID, a.Tags[0], version, false)
		if err != nil {
			return err
		}
	}
	_, err := p.client.Membership(ctx, a.ID, p.lock.Group, version, true)
	return err
}
