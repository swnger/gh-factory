package reconcile

import (
	"context"
	"fmt"

	"github.com/swnger/gh-factory/internal/lockfile"
)

type deleter interface {
	DeleteAutomation(context.Context, string) error
}

func Delete(ctx context.Context, api deleter, dir string, l *lockfile.Lock, slug string) error {
	id := l.Automations[slug]
	if id == "" {
		return fmt.Errorf("automation %q has no ID in the lockfile; refusing to delete by name", slug)
	}
	if err := api.DeleteAutomation(ctx, id); err != nil {
		return fmt.Errorf("deletion of %q (ID %s) was not confirmed; its lockfile entry is unchanged; inspect GitHub before retrying, and run gh factory forget %s only after confirming that it is gone (a 404 can also mean missing access): %w", slug, id, slug, err)
	}
	applied, recorded := l.Applied[slug]
	delete(l.Automations, slug)
	delete(l.Applied, slug)
	if err := l.Save(dir); err != nil {
		l.Automations[slug] = id
		if recorded {
			l.Applied[slug] = applied
		}
		return fmt.Errorf("deleted %q (ID %s), but could not save the lockfile; run gh factory forget %s before applying: %w", slug, id, slug, err)
	}
	return nil
}
