# Operate a factory

Use this page when you select a GitHub host, change generated files or manage
the automations on GitHub. For setup, see [First deployment](deploy.md).

All commands use `.github/factory/` by default. To use a different folder,
give it to each command, for example `gh factory plan ./factory`.

## Choose a GitHub host

GitHub.com is the default. For GitHub Enterprise Cloud with data residency,
use the web hostname of your tenant:

```sh
gh auth login --hostname octocorp.ghe.com
gh factory init -R octocorp.ghe.com/acme/payments
gh factory validate
```

`gh factory` sends API requests to `https://api.octocorp.ghe.com`. Our tests
check this address, but not whether your tenant offers Copilot automations.
Ask your administrator. GitHub Enterprise Server is not supported.

`init`, `import`, `control` and `evals` look for the repository in this order:

1. The `-R [HOST/]OWNER/REPO` option.
2. The [`GH_REPO`](https://cli.github.com/manual/gh_help_environment)
   environment variable.
3. The Git remote. `origin` has priority. The remote URL also supplies the
   host, for example `octocorp@octocorp.ghe.com:acme/payments.git`.

If `-R` or `GH_REPO` gives no host, `GH_HOST` supplies it. Without `GH_HOST`,
the host is GitHub.com.

`init` and `import` save the host in `factory.yaml` under `x-copilot.host`.
`validate`, `plan`, `apply` and `delete` read the repository and host only
from that file. Use a separate factory folder for each repository. The tool
rejects a lockfile that belongs to a different repository or host.

`gh` uses `GH_TOKEN` or `GITHUB_TOKEN` before a stored login. Unset these
variables when you change between stored accounts.

## Manage generated files

Edit the source files. Do not edit the generated files. `gh factory plan`
updates them from the source, and `gh factory apply` does the same after you
type `yes`. To update them without a login or network, run
`gh factory plan --offline`. Commit the source and the generated files together.

In a pull request check, run `gh factory validate`. It needs no login, writes
nothing and fails if a generated file is out of date.
`validate`, `plan` and `apply` warn about missing or disabled destinations and other
declared workflow problems. These warnings do not block isolated stages.
OFS gates are metadata: Copilot automations do not enforce them. Configure
and verify any required approval separately.

| Generated file | Source |
| --- | --- |
| `.github/automations/<automation>.md` | `factory.yaml`, the worker, the automation and the stage instructions |
| `.github/skills/factory-orchestration/SKILL.md` | The Foreman worker |
| Other marked folders in `.github/skills/` | `skills/` in the factory folder |
| `.github/hooks/gh-factory.json` | The folders under `hooks` in `factory.yaml` |

- **Automations:** Each file shows the settings and the exact prompt that
  `apply` sends. **GitHub does not read these files.** The tool marks the
  files that it generates and changes only those.
- **Skills:** Copilot decides when to load a skill. Put mandatory rules in
  the worker or stage. For a reusable example, see
  [technical writing](../examples/starter-factory/skills/technical-writing/SKILL.md).
  The generator manages only marked folders. A conflicting handwritten skill
  or a symlink in a generated skill blocks the update before any files change.
- **Hooks:** Copilot loads hooks only from the default branch. It runs them
  in each session in the repository, not only in the factory. See
  [Add hooks](copilot-profile.md#add-hooks).

Before updating generated files, the tool checks all destinations it owns.
For example, an invalid hook path stops the update before it changes the
automations. The writes are separate. If a write fails, inspect `git diff`
and `git status`, fix the cause, then run `gh factory plan --offline` again.

### Use more than one factory

A factory outside `.github/factory/` writes its automations to `rendered/` in
its own folder. Skills and hooks apply to the complete repository, so only one
factory can provide them. The first factory that writes them keeps them. The
marker in each generated `SKILL.md` names that factory. Other factories leave
the skills and hooks unchanged and tell you so.

## Update the automations on GitHub

`gh factory plan` updates the generated files, then compares the factory with
GitHub. It never changes GitHub. If `factory.yaml` has a
`blueprint`, `plan` also shows the new section for `AGENTS.md`. Edit the
`description` and the stage `outputs` in `factory.yaml` to change that text.

`gh factory apply` shows the same plan and asks you to confirm it. Only `yes`
starts the changes. `apply` then reads GitHub again and stops if an automation
changed while you read the plan.

For each update, the plan shows the old and new settings and the changed prompt
lines. It marks a change that can start paid runs. **A warning tells you if
someone edited the automation on GitHub** after the last `apply` that your
lockfile recorded. `apply` replaces that edit with your local files. An old
checkout can cause the same warning, so pull the latest commit first.

In a script or CI job, add `--yes`. It stops before any change if a generated
file is out of date or the plan contains a deletion. To permit deletions too,
add `--yes --allow-delete`.

The files describe what you want. Only GitHub knows what runs, so a person
or an agent that reads only the files can report the wrong state. Use
`gh factory plan` or **Agents → Automations** to check the live state.

`apply` does not commit or push files. It updates `AGENTS.md` before it writes
to GitHub. If a write to GitHub fails, `AGENTS.md` can describe automations
that do not exist yet. Look at **Agents → Automations** in the repository to
see the real state.

Run only one `apply`, `delete`, `link` or `forget` at a time across all
checkouts and CI jobs. The lock protects only your local factory directory.

If you do not know whether a write was successful, do not run it again. First
compare GitHub with the lockfile. `apply` saves each confirmed ID before the
next write.

## Move a factory from `.copilot-factory/`

Earlier versions used `.copilot-factory/`. Move the complete folder,
**including the lockfile**. Without its IDs, `apply` creates duplicates.

```sh
git rm -r .copilot-factory/prompts
mkdir -p .github
git mv .copilot-factory .github/factory
```

Replace the old path in the Foreman worker and in hook paths. Then run
`gh factory plan`. It shows no changes to the automations if you changed only
paths.

## Keep the automation IDs

`.copilot-factory.lock.json` in the factory folder connects each automation
folder to its ID on GitHub. It also records a fingerprint of the last applied
configuration. Commit it after each `apply`, `import`, `delete`, `link` or
`forget`. Older versions of this tool reject a lockfile with fingerprints, so
update the tool in all checkouts and CI jobs together.
**Without the ID, `apply` creates a new automation.** GitHub permits two
automations with the same name.

If an older lockfile contains `verify`, read the
[upgrade instructions](../examples/starter-factory/README.md#upgrade-an-existing-factory)
before you run `apply`.

## Repair the saved IDs

Do not edit the lockfile. These commands change only the lockfile, not GitHub.

```sh
gh factory link SLUG
gh factory link SLUG --id ID
gh factory forget SLUG
```

- `link` without `--id` lists the automations that have no saved ID. With
  `--id`, it connects an automation to your local folder. Use it if `apply`
  lost the response to a create request, or if you lost an ID.
- `forget` removes a saved ID. Use it if someone deleted the automation on
  GitHub. The next `apply` creates it again. **If the automation still exists,
  the next `apply` creates a duplicate.** `forget` tells you what it found.

GitHub also reports "not found" if your token has no access. Check your access
before you use `forget`.

## Delete an automation

Delete its folder in `automations/`. If other automations use its name in
`automation_ids`, remove the name too. Then run:

```sh
gh factory plan
gh factory apply
```

`plan` lists the automation as a deletion. After you confirm, `apply` makes
all other changes first, then deletes the automation and its data on GitHub.
**You cannot undo this.** A bad merge can keep an ID in the lockfile but lose
its folder, so check each deletion in the plan.

`plan` and `apply` delete only automations with an ID in the lockfile. They
ignore other automations in the repository.

To delete one automation and keep its local files, run
`gh factory delete SLUG`. `SLUG` is the folder name. The command asks you to
confirm. Add `--yes` to skip the question. The next `apply`
creates the automation again.

## Import automations

```sh
gh factory import imported -R OWNER/REPO
```

This command copies the automations on GitHub into the new folder `imported`.
Commit the folder with its rendered automations and lockfile. A factory contains one type of
automation. If the repository has both, add `--type shared` or `--type personal`.

An import contains the final prompts. It cannot restore the original workers,
approval rules or stages. Add instructions to the Foreman worker before you
generate a skill from an import.

## Use automation groups

**Manage groups in GitHub's web UI.** GitHub documents the
[automation tags endpoint](https://docs.github.com/en/rest/agent-automations/agent-automations#list-automation-tags-in-a-repository),
but our [live requests](https://github.com/swnger/gh-factory/pull/2) returned
`404` with an empty body even when ordinary automation requests succeeded.
GitHub can return this response when a feature is disabled during rollout.

By default, `gh factory` leaves groups and memberships untouched. The
experimental flag opts into those API calls. To check access without
changing anything, run `gh factory validate --live --experimental-groups`.
The flag also applies to `plan`, `apply` and `import`. With it, `import`
can select `--group ID` or `--ungrouped`.
