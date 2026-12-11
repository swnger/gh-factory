package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/cli/go-gh/v2/pkg/repository"
	"github.com/spf13/cobra"
	"github.com/swnger/gh-factory/internal/githubapi"
	"github.com/swnger/gh-factory/internal/lockfile"
	"github.com/swnger/gh-factory/internal/ofs"
	"github.com/swnger/gh-factory/internal/reconcile"
)

const groupsUsage = "Enable the experimental group API (off by default; without it, group configuration is kept but not applied)"

func target(value string) (githubapi.Repo, error) {
	if value != "" {
		return githubapi.ParseRepo(value)
	}
	r, err := repository.Current()
	if err != nil {
		return githubapi.Repo{}, fmt.Errorf("cannot infer repository; use --repo OWNER/REPO: %w", err)
	}
	if r.Host != "github.com" {
		return githubapi.Repo{}, fmt.Errorf("only github.com repositories are supported")
	}
	return githubapi.ParseRepo(r.Owner + "/" + r.Name)
}

func directory(args []string) string {
	if len(args) > 0 {
		return filepath.Clean(args[0])
	}
	return ".copilot-factory"
}

func command() *cobra.Command {
	root := &cobra.Command{
		Use: "factory", Short: "Manage GitHub Copilot automations from a factory directory",
		Annotations:  map[string]string{cobra.CommandDisplayNameAnnotation: "gh factory"},
		SilenceUsage: true, SilenceErrors: true,
	}
	root.CompletionOptions.DisableDefaultCmd = true
	var initRepo, pullRepo string
	var pull reconcile.PullOptions
	var live, groups bool
	var confirmDelete bool
	initCmd := &cobra.Command{Use: "init [dir]", Short: "Scaffold a manual-only factory in a new directory", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		repo, err := target(initRepo)
		if err != nil {
			return err
		}
		dir := directory(args)
		if err := ofs.Init(dir, repo); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Initialized %s for %s\n", dir, repo)
		return nil
	}}
	initCmd.Flags().StringVarP(&initRepo, "repo", "R", "", "Target GitHub repository (OWNER/REPO)")
	pullCmd := &cobra.Command{Use: "pull [dir]", Short: "Import live automations into a new factory directory", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		repo, err := target(pullRepo)
		if err != nil {
			return err
		}
		if pull.Type != "" && pull.Type != "shared" && pull.Type != "personal" {
			return fmt.Errorf("--type must be personal or shared")
		}
		c, err := githubapi.New(repo)
		if err != nil {
			return err
		}
		dir := directory(args)
		pull.Groups = groups
		if err := reconcile.Pull(cmd.Context(), c, repo, pull, dir); err != nil {
			return err
		}
		if !groups && !pull.SkipGroups {
			fmt.Fprintln(cmd.ErrOrStderr(), "warning: group membership was not read, so the import is ungrouped; pass --experimental-groups to import groups")
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Imported %s into %s\n", repo, dir)
		return nil
	}}
	pullCmd.Flags().StringVarP(&pullRepo, "repo", "R", "", "Source GitHub repository (OWNER/REPO)")
	pullCmd.Flags().StringVar(&pull.Group, "group", "", "Import a single group by ID (requires --experimental-groups)")
	pullCmd.Flags().StringVar(&pull.Type, "type", "", "Filter by personal or shared ownership")
	pullCmd.Flags().BoolVar(&pull.Ungrouped, "ungrouped", false, "Import only ungrouped automations (requires --experimental-groups)")
	pullCmd.Flags().BoolVar(&pull.SkipGroups, "skip-groups", false, "Import automations without reading or managing group membership (the default unless --experimental-groups is set)")
	pullCmd.Flags().BoolVar(&groups, "experimental-groups", false, groupsUsage)
	pullCmd.MarkFlagsMutuallyExclusive("group", "ungrouped", "skip-groups")
	pullCmd.MarkFlagsMutuallyExclusive("experimental-groups", "skip-groups")
	validate := &cobra.Command{Use: "validate [dir]", Short: "Validate the local factory without credentials", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		dir := directory(args)
		f, err := ofs.Load(dir)
		if err != nil {
			return err
		}
		l, err := lockfile.Read(dir, f.Repo.String())
		if err != nil {
			return err
		}
		if groups && !live {
			return fmt.Errorf("--experimental-groups only applies to --live validation")
		}
		if live {
			client, err := githubapi.New(f.Repo)
			if err != nil {
				return err
			}
			if groups {
				if f.Group != nil {
					if err := client.CheckGroupAccess(cmd.Context()); err != nil {
						return err
					}
				}
			} else if msg := reconcile.GroupsSkipped(f, l); msg != "" {
				fmt.Fprintln(cmd.ErrOrStderr(), "warning:", msg)
			}
			catalog, err := client.Catalog(cmd.Context())
			if err != nil {
				return err
			}
			for _, slug := range f.Slugs() {
				if err := catalog.Check(f.Automations[slug]); err != nil {
					return fmt.Errorf("%s: %w", slug, err)
				}
			}
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Valid factory for %s (%d automations)\n", f.Repo, len(f.Automations))
		return nil
	}}
	validate.Flags().BoolVar(&live, "live", false, "Also check GitHub policy and trigger/tool catalogs")
	validate.Flags().BoolVar(&groups, "experimental-groups", false, groupsUsage+"; with --live, also checks group API access")
	deleteCmd := &cobra.Command{Use: "delete <slug> [dir]", Short: "Delete one automation by its saved ID, keeping its local definition", Args: cobra.RangeArgs(1, 2), RunE: func(cmd *cobra.Command, args []string) error {
		if !confirmDelete {
			return fmt.Errorf("deletion requires --yes; only the automation ID saved for this slug will be deleted")
		}
		return runDelete(cmd, directory(args[1:]), args[0])
	}}
	deleteCmd.Flags().BoolVar(&confirmDelete, "yes", false, "Confirm deletion of the remote automation and its dedicated data")
	root.AddCommand(initCmd, validate, pullCmd, deleteCmd)
	for _, action := range []string{"plan", "apply"} {
		var groups bool
		c := &cobra.Command{Use: action + " [dir]", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			return runReconcile(cmd, directory(args), action == "apply", groups)
		}}
		c.Flags().BoolVar(&groups, "experimental-groups", false, groupsUsage)
		if action == "plan" {
			c.Short = "Show changes without modifying GitHub or the lockfile"
		} else {
			c.Short = "Reconcile GitHub and checkpoint managed IDs"
		}
		root.AddCommand(c)
	}
	return root
}

func runReconcile(cmd *cobra.Command, dir string, apply, groups bool) (err error) {
	f, err := ofs.Load(dir)
	if err != nil {
		return err
	}
	if apply {
		unlock, lockErr := lockFactory(dir)
		if lockErr != nil {
			return lockErr
		}
		defer func() { err = errors.Join(err, unlock()) }()
	}
	l, err := lockfile.Read(dir, f.Repo.String())
	if err != nil {
		return err
	}
	api, err := githubapi.New(f.Repo)
	if err != nil {
		return err
	}
	if groups {
		if f.Group != nil {
			if err := api.CheckGroupAccess(cmd.Context()); err != nil {
				return err
			}
		}
	} else if msg := reconcile.GroupsSkipped(f, l); msg != "" {
		fmt.Fprintln(cmd.ErrOrStderr(), "warning:", msg)
	}
	plan, err := reconcile.Build(cmd.Context(), api, f, l, reconcile.Options{Groups: groups})
	if err != nil {
		return err
	}
	if len(plan.Changes) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), "No changes.")
		return nil
	}
	for _, change := range plan.Changes {
		fmt.Fprintln(cmd.OutOrStdout(), change)
	}
	if apply {
		return plan.Apply(cmd.Context(), dir)
	}
	return nil
}

func lockFactory(dir string) (func() error, error) {
	path := filepath.Join(dir, ".factory-applying")
	guard, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(err) {
		return nil, fmt.Errorf("factory write already in progress; remove %s only after confirming no apply or delete is running", path)
	}
	if err != nil {
		return nil, err
	}
	if err := guard.Close(); err != nil {
		return nil, errors.Join(err, os.Remove(path))
	}
	return func() error { return os.Remove(path) }, nil
}

func runDelete(cmd *cobra.Command, dir, slug string) (err error) {
	f, err := ofs.Load(dir)
	if err != nil {
		return err
	}
	unlock, err := lockFactory(dir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	l, err := lockfile.Read(dir, f.Repo.String())
	if err != nil {
		return err
	}
	api, err := githubapi.New(f.Repo)
	if err != nil {
		return err
	}
	id := l.Automations[slug]
	if err := reconcile.Delete(cmd.Context(), api, dir, l, slug); err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Deleted automation %s (ID %s) from %s\n", slug, id, f.Repo)
	fmt.Fprintln(cmd.OutOrStdout(), "Local definitions are unchanged; apply will recreate any automation still defined locally.")
	return nil
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := command().ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "gh factory:", err)
		os.Exit(1)
	}
}
