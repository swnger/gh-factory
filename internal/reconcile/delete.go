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
		return fmt.Errorf("deletion of %q (ID %s) was not confirmed; its lockfile entry is unchanged; inspect GitHub before retrying, and remove this slug's lockfile entry manually only after independently confirming deletion (a 404 can also mean missing access): %w", slug, id, err)
	}
	delete(l.Automations, slug)
	if err := l.Save(dir); err != nil {
		l.Automations[slug] = id
		return fmt.Errorf("deleted %q (ID %s), but could not save the lockfile; remove this confirmed-deleted ID from the lockfile before applying: %w", slug, id, err)
	}
	return nil
}
