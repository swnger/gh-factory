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
	"strings"

	"github.com/cli/go-gh/v2/pkg/repository"
	"github.com/spf13/cobra"
	"github.com/swnger/gh-factory/internal/evals"
	"github.com/swnger/gh-factory/internal/githubapi"
	"github.com/swnger/gh-factory/internal/lockfile"
	"github.com/swnger/gh-factory/internal/ofs"
	"github.com/swnger/gh-factory/internal/reconcile"
)

//go:embed examples/reference-factory/factory.yaml examples/reference-factory/README.md
//go:embed examples/reference-factory/workers/*/worker.md examples/reference-factory/automations/*/automation.md
//go:embed examples/reference-factory/stages/*.md examples/reference-factory/skills
var reference embed.FS

func initFactory(dir string, repo githubapi.Repo) (*ofs.Factory, error) {
	source, err := fs.Sub(reference, "examples/reference-factory")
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
	return ".copilot-factory"
}

func command() *cobra.Command {
	root := &cobra.Command{
		Use: "factory", Short: "Manage GitHub Copilot automations from a factory directory",
		Annotations:  map[string]string{cobra.CommandDisplayNameAnnotation: "gh factory"},
		SilenceUsage: true, SilenceErrors: true,
	}
	root.CompletionOptions.DisableDefaultCmd = true
	cobra.EnableCommandSorting = false // List commands in workflow order.
	var initRepo, pullRepo string
	var pull reconcile.PullOptions
	var live, groups bool
	var confirmDelete bool
	initCmd := &cobra.Command{Use: "init [dir]", Short: "Create the editable OFS factory and install its repository skills offline", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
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
		fmt.Fprintf(cmd.OutOrStdout(), "Initialized %s for %s (%s ownership, %d enabled automations). Applying shared automations can incur charges.\nRead the prompts in %s and the installed skills in %s.\nNext local commands\n  gh factory validate %q\n  gh factory build %q --check\n", dir, repo, f.Type, enabled, filepath.Join(dir, "prompts"), f.SkillsDir(), dir, dir)
		return nil
	}}
	initCmd.Flags().StringVarP(&initRepo, "repo", "R", "", "Target GitHub repository ([HOST/]OWNER/REPO)")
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
	pullCmd.Flags().StringVarP(&pullRepo, "repo", "R", "", "Source GitHub repository ([HOST/]OWNER/REPO)")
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
		fmt.Fprintf(cmd.OutOrStdout(), "OFS validity — passed\nTarget support — passed for %s (%d automations)\n", f.Repo, len(f.Automations))
		if groups && !live {
			return fmt.Errorf("--experimental-groups only applies to --live validation")
		}
		if _, _, err := buildFiles(f, dir, "", "", true); err != nil {
			fmt.Fprintf(cmd.OutOrStdout(), "Generated files — out of date. Run gh factory build %q\n", dir)
			fmt.Fprintln(cmd.ErrOrStderr(), "warning:", err)
		} else {
			fmt.Fprintln(cmd.OutOrStdout(), "Generated files — current")
		}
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
	deleteCmd := &cobra.Command{Use: "delete <slug> [dir]", Short: "Delete one automation by its saved ID, keeping its local definition", Args: cobra.RangeArgs(1, 2), RunE: func(cmd *cobra.Command, args []string) error {
		if !confirmDelete {
			return fmt.Errorf("deletion requires --yes; only the automation ID saved for this slug will be deleted")
		}
		return runDelete(cmd, directory(args[1:]), args[0])
	}}
	deleteCmd.Flags().BoolVar(&confirmDelete, "yes", false, "Confirm deletion of the remote automation and its dedicated data")
	var skillsDir, hooksDir string
	var check bool
	build := &cobra.Command{Use: "build [dir]", Short: "Write or check the factory's prompts, skills and hooks offline", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		dir := directory(args)
		f, err := ofs.Load(dir)
		if err != nil {
			return err
		}
		skills, hooks, err := buildFiles(f, dir, skillsDir, hooksDir, check)
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		fmt.Fprintf(out, "Prompts are current in %s\nSkills are current in %s for %s\n", filepath.Join(dir, "prompts"), skills, f.Repo)
		if hooks != "" {
			fmt.Fprintf(out, "Hooks are current in %s for %s\n", hooks, f.Repo)
		}
		return nil
	}}
	build.Flags().BoolVar(&check, "check", false, "Report missing, stale or unexpected files without writing")
	build.Flags().StringVar(&skillsDir, "skills-dir", "", "Skill directory (default .github/skills in the factory's repository)")
	build.Flags().StringVar(&hooksDir, "hooks-dir", "", "Directory for gh-factory.json (default .github/hooks in the factory's Git repository)")
	root.AddGroup(&cobra.Group{ID: "build", Title: "Build a factory:"}, &cobra.Group{ID: "ship", Title: "Ship it to GitHub:"}, &cobra.Group{ID: "watch", Title: "Watch it run:"})
	for _, c := range []*cobra.Command{initCmd, pullCmd, build, validate} {
		c.GroupID = "build"
	}
	root.AddCommand(initCmd, pullCmd, build, validate)
	for _, action := range []string{"plan", "apply"} {
		var opts applyOptions
		c := &cobra.Command{Use: action + " [dir]", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			return runReconcile(cmd, directory(args), action == "apply", opts)
		}}
		c.Flags().BoolVar(&opts.groups, "experimental-groups", false, groupsUsage)
		c.GroupID = "ship"
		if action == "plan" {
			c.Short = "Preview GitHub and local AGENTS.md changes without writing"
		} else {
			c.Short = "Show the plan, ask for confirmation, then update GitHub and local AGENTS.md"
			c.Flags().BoolVar(&opts.yes, "yes", false, "Apply without asking; stops if the plan deletes an automation")
			c.Flags().BoolVar(&opts.allowDelete, "allow-delete", false, "With --yes, also permit permanent deletions")
		}
		root.AddCommand(c)
	}
	var linkID string
	linkCmd := &cobra.Command{Use: "link <slug> [dir]", Short: "Save the ID of an automation that already exists on GitHub", Args: cobra.RangeArgs(1, 2), RunE: func(cmd *cobra.Command, args []string) error {
		return runRecover(cmd, directory(args[1:]), args[0], linkID, true)
	}}
	linkCmd.Flags().StringVar(&linkID, "id", "", "Automation ID; omit it to list the automations without a saved ID")
	forgetCmd := &cobra.Command{Use: "forget <slug> [dir]", Short: "Drop a saved ID or unconfirmed creation without changing GitHub", Args: cobra.RangeArgs(1, 2), RunE: func(cmd *cobra.Command, args []string) error {
		return runRecover(cmd, directory(args[1:]), args[0], "", false)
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

// buildFiles writes or checks the prompts, skills and hooks generated from f
// and returns the skill and hook directories it used. Empty directories mean
// the defaults in the factory's repository.
func buildFiles(f *ofs.Factory, dir, skills, hooks string, check bool) (string, string, error) {
	if skills == "" {
		skills = f.SkillsDir()
	}
	// Without hooks, a factory still builds outside a Git checkout, as after offline init.
	if hooks == "" {
		var err error
		if hooks, err = f.HooksDir(); err != nil && f.HasHooks() {
			return skills, "", err
		}
	}
	err := errors.Join(f.GeneratePrompts(dir, check), f.GenerateSkills(skills, check))
	if hooks != "" {
		err = errors.Join(err, f.GenerateHooks(hooks, check))
	}
	return skills, hooks, err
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

type applyOptions struct{ groups, yes, allowDelete bool }

func runReconcile(cmd *cobra.Command, dir string, apply bool, opts applyOptions) (err error) {
	f, err := ofs.Load(dir)
	if err != nil {
		return err
	}
	// Apply sends only prompts a reviewer could read in prompts/.
	if err := f.GeneratePrompts(dir, true); err != nil {
		err = fmt.Errorf("the written prompts differ from the source. Run gh factory build %q and review the diff: %w", dir, err)
		if apply {
			return err
		}
		fmt.Fprintln(cmd.ErrOrStderr(), "warning:", err)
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
	if block != "" {
		fmt.Fprintln(cmd.OutOrStdout(), "Update local AGENTS.md:")
		fmt.Fprintln(cmd.OutOrStdout(), block)
	} else if len(plan.Changes) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), "No changes.")
		if apply {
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
		if err := confirm(cmd, f.Repo); err != nil {
			return err
		}
		if err := plan.Recheck(cmd.Context()); err != nil {
			return fmt.Errorf("nothing was changed: %w", err)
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

func confirm(cmd *cobra.Command, repo githubapi.Repo) error {
	fmt.Fprintf(cmd.OutOrStdout(), "Apply this plan to %s? Deletions cannot be undone. Only \"yes\" is accepted: ", repo)
	answer := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
		answer <- line
	}()
	// The signal handler only cancels the context, so do not block on the read.
	select {
	case <-cmd.Context().Done():
		fmt.Fprintln(cmd.OutOrStdout())
		return fmt.Errorf("apply canceled; nothing was changed")
	case line := <-answer:
		if strings.TrimSpace(line) != "yes" {
			return fmt.Errorf("apply canceled; nothing was changed. Answer yes, or pass --yes when no one can answer")
		}
		return nil
	}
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

// runRecover repairs saved IDs. It reads GitHub but writes only the lockfile.
func runRecover(cmd *cobra.Command, dir, slug, id string, link bool) (err error) {
	f, err := ofs.Load(dir)
	if err != nil {
		return err
	}
	unlock, err := lockFactory(dir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	l, err := lockfile.ReadPending(dir, f.Repo.String())
	if err != nil {
		return err
	}
	api, err := githubapi.New(f.Repo)
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	if !link {
		advice, err := reconcile.Forget(cmd.Context(), api, f, l, dir, slug)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Removed %s from the lockfile. GitHub is unchanged.\n%s\n", slug, advice)
		return nil
	}
	if id == "" {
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
	}
	a, err := reconcile.Link(cmd.Context(), api, f, l, dir, slug, id)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Linked %s to %q (ID %s). GitHub is unchanged. Run gh factory plan to see what apply would update.\n", slug, a.Name, id)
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
