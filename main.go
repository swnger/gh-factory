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
	var live bool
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
		if err := reconcile.Pull(cmd.Context(), c, repo, pull, dir); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Imported %s into %s\n", repo, dir)
		return nil
	}}
	pullCmd.Flags().StringVarP(&pullRepo, "repo", "R", "", "Source GitHub repository (OWNER/REPO)")
	pullCmd.Flags().StringVar(&pull.Group, "group", "", "Import a single group by ID")
	pullCmd.Flags().StringVar(&pull.Type, "type", "", "Filter by personal or shared ownership")
	pullCmd.Flags().BoolVar(&pull.Ungrouped, "ungrouped", false, "Import only ungrouped automations")
	pullCmd.Flags().BoolVar(&pull.SkipGroups, "skip-groups", false, "Import automations without reading or managing group membership")
	pullCmd.MarkFlagsMutuallyExclusive("group", "ungrouped", "skip-groups")
	validate := &cobra.Command{Use: "validate [dir]", Short: "Validate the local factory without credentials", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		dir := directory(args)
		f, err := ofs.Load(dir)
		if err != nil {
			return err
		}
		if _, err := lockfile.Read(dir, f.Repo.String()); err != nil {
			return err
		}
		if live {
			client, err := githubapi.New(f.Repo)
			if err != nil {
				return err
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
	root.AddCommand(initCmd, validate, pullCmd)
	for _, action := range []string{"plan", "apply"} {
		c := &cobra.Command{Use: action + " [dir]", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			return runReconcile(cmd, directory(args), action == "apply")
		}}
		if action == "plan" {
			c.Short = "Show changes without modifying GitHub or the lockfile"
		} else {
			c.Short = "Reconcile GitHub and checkpoint managed IDs"
		}
		root.AddCommand(c)
	}
	return root
}

func runReconcile(cmd *cobra.Command, dir string, apply bool) (err error) {
	f, err := ofs.Load(dir)
	if err != nil {
		return err
	}
	if apply {
		path := filepath.Join(dir, ".factory-applying")
		guard, openErr := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if os.IsExist(openErr) {
			return fmt.Errorf("apply already in progress; remove %s only after confirming no apply is running", path)
		}
		if openErr != nil {
			return openErr
		}
		defer func() { err = errors.Join(err, os.Remove(path)) }()
		if err := guard.Close(); err != nil {
			return err
		}
	}
	l, err := lockfile.Read(dir, f.Repo.String())
	if err != nil {
		return err
	}
	api, err := githubapi.New(f.Repo)
	if err != nil {
		return err
	}
	plan, err := reconcile.Build(cmd.Context(), api, f, l)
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

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := command().ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "gh factory:", err)
		os.Exit(1)
	}
}
