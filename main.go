package main

import (
	"bufio"
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/cli/go-gh/v2/pkg/repository"
	"github.com/spf13/cobra"
	"github.com/swnger/gh-factory/internal/evals"
	"github.com/swnger/gh-factory/internal/githubapi"
	"github.com/swnger/gh-factory/internal/lockfile"
	"github.com/swnger/gh-factory/internal/ofs"
	"github.com/swnger/gh-factory/internal/reconcile"
)

//go:embed examples/starter-factory/factory.yaml examples/starter-factory/README.md
//go:embed examples/starter-factory/workers/*/worker.md examples/starter-factory/automations/*/automation.md
//go:embed examples/starter-factory/stages/*.md examples/starter-factory/skills
var starter embed.FS

func initFactory(dir string, repo githubapi.Repo) (*ofs.Factory, error) {
	source, err := fs.Sub(starter, "examples/starter-factory")
	if err != nil {
		return nil, err
	}
	return ofs.Init(dir, repo, source)
}

const groupsUsage = "Enable the experimental group API (off by default; without it, group configuration is kept but not applied)"

func target(value string) (githubapi.Repo, error) {
	if value == "" {
		value = os.Getenv("GH_REPO")
	}
	if value != "" {
		return githubapi.ParseRepo(value)
	}
	// repository.Current filters out hosts without gh credentials. Parse local
	// Git remotes directly so init works before the first login.
	data, err := exec.Command("git", "remote", "-v").Output()
	if err != nil {
		return githubapi.Repo{}, fmt.Errorf("cannot infer repository. Use -R [HOST/]OWNER/REPO: %w", err)
	}
	var candidate githubapi.Repo
	ambiguous := false
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 || fields[2] != "(fetch)" {
			continue
		}
		url := fields[1]
		// go-gh only recognizes git@ in scp syntax. GHE.com uses tenant@tenant.ghe.com.
		if userHost, path, ok := strings.Cut(url, ":"); ok && strings.Contains(userHost, "@") {
			url = "ssh://" + userHost + "/" + path
		}
		remote, err := repository.ParseWithHost(url, "")
		if err != nil || remote.Host == "" {
			continue
		}
		repo, err := githubapi.NewRepo(remote.Host, remote.Owner, remote.Name)
		if err != nil {
			continue
		}
		if fields[0] == "origin" {
			return repo, nil
		}
		if candidate.Name != "" && candidate != repo {
			ambiguous = true
		}
		candidate = repo
	}
	if candidate.Name == "" || ambiguous {
		return githubapi.Repo{}, fmt.Errorf("cannot infer one GitHub repository. Use -R [HOST/]OWNER/REPO")
	}
	return candidate, nil
}

func directory(args []string) string {
	if len(args) > 0 {
		return filepath.Clean(args[0])
	}
	return filepath.FromSlash(ofs.DefaultDir)
}

func command() *cobra.Command {
	root := &cobra.Command{
		Use: "factory", Short: "Manage GitHub Copilot automations from a factory directory",
		Annotations:  map[string]string{cobra.CommandDisplayNameAnnotation: "gh factory"},
		SilenceUsage: true, SilenceErrors: true,
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		root.Version = info.Main.Version
	}
	root.CompletionOptions.DisableDefaultCmd = true
	cobra.EnableCommandSorting = false // List commands in workflow order.
	var initRepo, importRepo string
	var selection reconcile.ImportOptions
	var live, groups bool
	var confirmDelete bool
	initCmd := &cobra.Command{Use: "init [dir]", Short: "Create the starter factory and install its skills, offline", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		repo, err := target(initRepo)
		if err != nil {
			return err
		}
		dir := directory(args)
		f, err := initFactory(dir, repo)
		if err != nil {
			return err
		}
		enabled := 0
		for _, a := range f.Automations {
			if a.Enabled {
				enabled++
			}
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Initialized starter factory %s for %s (%s ownership, %d enabled automations). Applying shared automations can incur charges.\nRead the automations in %s and the installed skills in %s. Adapt them or write your own factory; see https://github.com/swnger/gh-factory/blob/main/docs/copilot-profile.md.\nNext commands\n  gh factory plan %q\n  gh factory validate %q\n", dir, repo, f.Type, enabled, f.AutomationsDir(), f.SkillsDir(), dir, dir)
		return nil
	}}
	initCmd.Flags().StringVarP(&initRepo, "repo", "R", "", "Target repository in the `[HOST/]OWNER/REPO` format")
	importCmd := &cobra.Command{Use: "import [dir]", Short: "Import automations from GitHub into a new factory directory", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		repo, err := target(importRepo)
		if err != nil {
			return err
		}
		if selection.Type != "" && selection.Type != "shared" && selection.Type != "personal" {
			return fmt.Errorf("--type must be personal or shared")
		}
		c, err := githubapi.New(repo)
		if err != nil {
			return err
		}
		dir := directory(args)
		selection.Groups = groups
		if err := reconcile.Import(cmd.Context(), c, repo, selection, dir); err != nil {
			return err
		}
		if !groups {
			fmt.Fprintln(cmd.ErrOrStderr(), "warning: group membership was not read, so the import is ungrouped; pass --experimental-groups to import groups")
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Imported %s into %s\n", repo, dir)
		return nil
	}}
	importCmd.Flags().StringVarP(&importRepo, "repo", "R", "", "Source repository in the `[HOST/]OWNER/REPO` format")
	importCmd.Flags().StringVar(&selection.Group, "group", "", "Import a single group by `id` (requires --experimental-groups)")
	importCmd.Flags().StringVar(&selection.Type, "type", "", "Filter by ownership: `{personal|shared}`")
	importCmd.Flags().BoolVar(&selection.Ungrouped, "ungrouped", false, "Import only ungrouped automations (requires --experimental-groups)")
	importCmd.Flags().BoolVar(&groups, "experimental-groups", false, groupsUsage)
	importCmd.MarkFlagsMutuallyExclusive("group", "ungrouped")
	validate := &cobra.Command{Use: "validate [dir]", Short: "Check the factory and its generated files offline, without writing", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		dir := directory(args)
		f, err := ofs.Load(dir)
		if err != nil {
			return err
		}
		printFactoryWarnings(cmd, f)
		unit := "automations"
		if len(f.Automations) == 1 {
			unit = "automation"
		}
		fmt.Fprintf(cmd.OutOrStdout(), "File structure — passed\nAutomation settings — passed for %s (%d %s)\n", f.Repo, len(f.Automations), unit)
		if groups && !live {
			return fmt.Errorf("--experimental-groups only applies to --live validation")
		}
		if err := generate(cmd, f, true); err != nil {
			fmt.Fprintln(cmd.OutOrStdout(), "Generated files — out of date")
			return fmt.Errorf("run gh factory plan %q --offline to update the generated files, then review and commit them: %w", dir, err)
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Generated files — current")
		if !live {
			fmt.Fprintln(cmd.OutOrStdout(), "Live availability — unchecked")
			return nil
		}
		l, err := lockfile.Read(dir, f.Repo.String())
		if err != nil {
			return err
		}
		client, err := githubapi.NewForSetup(cmd.Context(), f.Repo)
		if err != nil {
			return fmt.Errorf("live availability: %w", err)
		}
		if groups && f.Group != nil {
			if err := client.CheckGroupAccess(cmd.Context()); err != nil {
				return fmt.Errorf("live availability: %w", err)
			}
		} else if !groups {
			if msg := reconcile.GroupsSkipped(f, l); msg != "" {
				fmt.Fprintln(cmd.ErrOrStderr(), "warning:", msg)
			}
		}
		if err := checkLive(cmd, client, f, false); err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Live availability — repository policy, triggers and tools passed")
		return nil
	}}
	validate.Flags().BoolVar(&live, "live", false, "Also check GitHub policy and trigger/tool catalogs")
	validate.Flags().BoolVar(&groups, "experimental-groups", false, groupsUsage+"; with --live, also checks group API access")
	deleteCmd := &cobra.Command{Use: "delete <slug> [dir]", Short: "Ask for confirmation, then delete one automation on GitHub, keeping its local files", Args: cobra.RangeArgs(1, 2), RunE: func(cmd *cobra.Command, args []string) error {
		return runDelete(cmd, directory(args[1:]), args[0], confirmDelete)
	}}
	deleteCmd.Flags().BoolVar(&confirmDelete, "yes", false, "Delete without asking")
	root.AddGroup(&cobra.Group{ID: "build", Title: "Build a factory:"}, &cobra.Group{ID: "ship", Title: "Ship it to GitHub:"}, &cobra.Group{ID: "watch", Title: "Watch it run:"})
	for _, c := range []*cobra.Command{initCmd, importCmd, validate} {
		c.GroupID = "build"
	}
	root.AddCommand(initCmd, importCmd, validate)
	for _, action := range []string{"plan", "apply"} {
		var opts applyOptions
		c := &cobra.Command{Use: action + " [dir]", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			return runReconcile(cmd, directory(args), action == "apply", opts)
		}}
		c.Flags().BoolVar(&opts.groups, "experimental-groups", false, groupsUsage)
		c.GroupID = "ship"
		if action == "plan" {
			c.Short = "Update the generated files, then preview the changes on GitHub"
			c.Long = "Update the generated automations, skills and hooks from their source. Then compare the factory with GitHub and show what apply would change.\n\nplan writes only generated files in the local checkout. It never changes GitHub.\n\nWith --offline, plan stops after it updates the generated files. It needs no login or network."
			c.Flags().BoolVar(&opts.offline, "offline", false, "Only update the generated files; skip the comparison with GitHub")
			c.MarkFlagsMutuallyExclusive("offline", "experimental-groups")
		} else {
			c.Short = "Show the plan, ask for confirmation, then update GitHub and the local files"
			c.Flags().BoolVar(&opts.yes, "yes", false, "Apply without asking; stops if the plan deletes an automation")
			c.Flags().BoolVar(&opts.allowDelete, "allow-delete", false, "With --yes, also permit permanent deletions")
		}
		root.AddCommand(c)
	}
	var linkID string
	linkCmd := &cobra.Command{Use: "link <slug> [dir]", Short: "Save the ID of an automation that already exists on GitHub", Args: cobra.RangeArgs(1, 2), RunE: func(cmd *cobra.Command, args []string) error {
		return runLink(cmd, directory(args[1:]), args[0], linkID)
	}}
	linkCmd.Flags().StringVar(&linkID, "id", "", "Automation `id`; omit it to list the automations without a saved ID")
	forgetCmd := &cobra.Command{Use: "forget <slug> [dir]", Short: "Drop a saved ID or unconfirmed creation without changing GitHub", Args: cobra.RangeArgs(1, 2), RunE: func(cmd *cobra.Command, args []string) error {
		return runForget(cmd, directory(args[1:]), args[0])
	}}
	for _, c := range []*cobra.Command{deleteCmd, linkCmd, forgetCmd} {
		c.GroupID = "ship"
		root.AddCommand(c)
	}
	for _, c := range evals.Commands(target) {
		c.GroupID = "watch"
		root.AddCommand(c)
	}
	return root
}

// generate writes or checks the generated files.
func generate(cmd *cobra.Command, f *ofs.Factory, check bool) error {
	provider, err := f.Generate(check)
	if provider != "" && check {
		fmt.Fprintf(cmd.ErrOrStderr(), "note: the factory in %s provides this repository's skills and hooks, so they stay unchanged\n", provider)
	}
	return err
}

func writeGenerated(cmd *cobra.Command, f *ofs.Factory) error {
	if err := generate(cmd, f, false); err != nil {
		return err
	}
	fmt.Fprintln(cmd.ErrOrStderr(), "Updated the generated files. Review and commit them with their source.")
	return nil
}

func checkLive(cmd *cobra.Command, client *githubapi.Client, f *ofs.Factory, apply bool) error {
	catalog, err := client.Catalog(cmd.Context())
	if catalog != nil {
		if catalog.Effective.Enabled && !catalog.Effective.Manage {
			msg := "the current token cannot manage automations"
			if apply {
				err = errors.Join(err, errors.New(msg))
			} else {
				fmt.Fprintln(cmd.ErrOrStderr(), "warning:", msg)
			}
		}
		for _, slug := range f.Slugs() {
			if issue := catalog.Check(f.Automations[slug]); issue != nil {
				err = errors.Join(err, fmt.Errorf("automations/%s/automation.md: %w", slug, issue))
			}
		}
	}
	if err != nil {
		return fmt.Errorf("live availability for %s: %w", f.Repo, err)
	}
	return nil
}

type applyOptions struct{ groups, yes, allowDelete, offline bool }

func printFactoryWarnings(cmd *cobra.Command, f *ofs.Factory) {
	for _, warning := range f.Warnings() {
		fmt.Fprintln(cmd.ErrOrStderr(), "warning:", warning)
	}
}

func runReconcile(cmd *cobra.Command, dir string, apply bool, opts applyOptions) (err error) {
	f, err := ofs.Load(dir)
	if err != nil {
		return err
	}
	printFactoryWarnings(cmd, f)
	outdated := generate(cmd, f, true)
	if outdated != nil {
		if !apply {
			// Write before contacting GitHub, so this also works offline.
			if err := writeGenerated(cmd, f); err != nil {
				return err
			}
		} else if opts.yes {
			return fmt.Errorf("the generated files are out of date, so nobody could review what --yes would send; nothing was changed. Run gh factory plan %q, then review and commit them: %w", dir, outdated)
		}
	}
	if opts.offline {
		fmt.Fprintln(cmd.OutOrStdout(), "The generated files are current. The factory was not compared with GitHub.")
		return nil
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
	api, err := githubapi.NewForSetup(cmd.Context(), f.Repo)
	if err != nil {
		return err
	}
	if opts.groups {
		if f.Group != nil {
			if err := api.CheckGroupAccess(cmd.Context()); err != nil {
				return err
			}
		}
	} else if msg := reconcile.GroupsSkipped(f, l); msg != "" {
		fmt.Fprintln(cmd.ErrOrStderr(), "warning:", msg)
	}
	if apply {
		if err := checkLive(cmd, api, f, true); err != nil {
			return err
		}
	}
	plan, err := reconcile.Build(cmd.Context(), api, f, l, reconcile.Options{Groups: opts.groups})
	if err != nil {
		return err
	}
	block, err := f.ReconcileAgents(false)
	if err != nil {
		return err
	}
	if apply && outdated != nil && (block != "" || len(plan.Changes) > 0) {
		fmt.Fprintf(cmd.OutOrStdout(), "Update the generated files:\n%v\n", outdated)
	}
	if block != "" {
		fmt.Fprintln(cmd.OutOrStdout(), "Update local AGENTS.md:")
		fmt.Fprintln(cmd.OutOrStdout(), block)
	} else if len(plan.Changes) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), "No changes.")
		if apply {
			if outdated != nil {
				if err := writeGenerated(cmd, f); err != nil {
					return err
				}
			}
			// Nothing to send, but the lockfile may lack a record of this state.
			return plan.Apply(cmd.Context(), dir)
		}
		return nil
	}
	fmt.Fprintln(cmd.OutOrStdout(), plan)
	if !apply {
		return nil
	}
	if opts.yes {
		if plan.Deletes() && !opts.allowDelete {
			return fmt.Errorf("the plan deletes automations, which --yes does not cover; nothing was changed. Check the plan, then add --allow-delete")
		}
	} else {
		if err := confirm(cmd, fmt.Sprintf("Apply this plan to %s? Deletions cannot be undone.", f.Repo)); err != nil {
			return err
		}
		if err := plan.Recheck(cmd.Context()); err != nil {
			return fmt.Errorf("nothing was changed: %w", err)
		}
	}
	if outdated != nil {
		if err := writeGenerated(cmd, f); err != nil {
			return err
		}
	}
	if block != "" {
		if _, err := f.ReconcileAgents(true); err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Updated local AGENTS.md. Review and commit it to the default branch for Copilot.")
	}
	if err := plan.Apply(cmd.Context(), dir); err != nil {
		return err
	}
	fmt.Fprintln(cmd.OutOrStdout(), "Apply complete.")
	return nil
}

func confirm(cmd *cobra.Command, question string) error {
	fmt.Fprintf(cmd.OutOrStdout(), "%s Only \"yes\" is accepted: ", question)
	answer := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
		answer <- line
	}()
	// The signal handler only cancels the context, so do not block on the read.
	select {
	case <-cmd.Context().Done():
		fmt.Fprintln(cmd.OutOrStdout())
		return fmt.Errorf("canceled; nothing was changed")
	case line := <-answer:
		if strings.TrimSpace(line) != "yes" {
			return fmt.Errorf("canceled; nothing was changed. Answer yes, or pass --yes when no one can answer")
		}
		return nil
	}
}

func lockFactory(dir string) (func() error, error) {
	path := filepath.Join(dir, ".factory-applying")
	guard, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(err) {
		return nil, fmt.Errorf("factory write already in progress; remove %s only after confirming no apply, delete, link or forget is running", path)
	}
	if err != nil {
		return nil, err
	}
	if err := guard.Close(); err != nil {
		return nil, errors.Join(err, os.Remove(path))
	}
	return func() error { return os.Remove(path) }, nil
}

// withLock runs edit on a factory's saved IDs while no other local command can write them.
func withLock(dir string,
	read func(dir, repo string) (*lockfile.Lock, error),
	edit func(*ofs.Factory, *lockfile.Lock, *githubapi.Client) error,
) (err error) {
	f, err := ofs.Load(dir)
	if err != nil {
		return err
	}
	unlock, err := lockFactory(dir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	l, err := read(dir, f.Repo.String())
	if err != nil {
		return err
	}
	api, err := githubapi.New(f.Repo)
	if err != nil {
		return err
	}
	return edit(f, l, api)
}

func runDelete(cmd *cobra.Command, dir, slug string, yes bool) error {
	return withLock(dir, lockfile.Read, func(f *ofs.Factory, l *lockfile.Lock, api *githubapi.Client) error {
		id := l.Automations[slug]
		if !yes && id != "" {
			if err := confirm(cmd, fmt.Sprintf("Delete automation %s (ID %s) and its data from %s? This cannot be undone.", slug, id, f.Repo)); err != nil {
				return err
			}
		}
		if err := reconcile.Delete(cmd.Context(), api, dir, l, slug); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Deleted automation %s (ID %s) from %s\n", slug, id, f.Repo)
		fmt.Fprintln(cmd.OutOrStdout(), "Local definitions are unchanged; apply will recreate any automation still defined locally.")
		return nil
	})
}

// runLink reads GitHub but writes only the lockfile, as does runForget.
func runLink(cmd *cobra.Command, dir, slug, id string) error {
	return withLock(dir, lockfile.ReadPending, func(f *ofs.Factory, l *lockfile.Lock, api *githubapi.Client) error {
		out := cmd.OutOrStdout()
		if id != "" {
			a, err := reconcile.Link(cmd.Context(), api, f, l, dir, slug, id)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "Linked %s to %q (ID %s). GitHub is unchanged. Run gh factory plan to see what apply would update.\n", slug, a.Name, id)
			return nil
		}
		unlinked, err := reconcile.Unlinked(cmd.Context(), api, l)
		if err != nil {
			return err
		}
		if len(unlinked) == 0 {
			fmt.Fprintf(out, "Every automation in %s already has a saved ID.\n", f.Repo)
			return nil
		}
		fmt.Fprintf(out, "Automations in %s without a saved ID:\n", f.Repo)
		for _, a := range unlinked {
			fmt.Fprintf(out, "  %s  %q (%s, enabled: %t)\n", a.ID, a.Name, a.Type, a.Enabled)
		}
		fmt.Fprintf(out, "To save one, run gh factory link %s --id ID\n", slug)
		return nil
	})
}

func runForget(cmd *cobra.Command, dir, slug string) error {
	return withLock(dir, lockfile.ReadPending, func(f *ofs.Factory, l *lockfile.Lock, api *githubapi.Client) error {
		advice, err := reconcile.Forget(cmd.Context(), api, f, l, dir, slug)
		if err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "Removed %s from the lockfile. GitHub is unchanged.\n%s\n", slug, advice)
		return nil
	})
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := command().ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "gh factory:", err)
		os.Exit(1)
	}
}
