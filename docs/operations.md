# Operate a factory

Use this page when you select a GitHub host, change generated files or manage
the automations on GitHub. To set up a factory, start with the
[README](../README.md#go-live).

All commands use `.copilot-factory/` by default. To use a different folder,
give it to each command, for example `gh factory build ./factory`.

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

`init`, `pull`, `control` and `evals` look for the repository in this order:

1. The `-R [HOST/]OWNER/REPO` option.
2. The [`GH_REPO`](https://cli.github.com/manual/gh_help_environment)
   environment variable.
3. The Git remote. `origin` has priority. The remote URL also supplies the
   host, for example `octocorp@octocorp.ghe.com:acme/payments.git`.

If `-R` or `GH_REPO` gives no host, `GH_HOST` supplies it. Without `GH_HOST`,
the host is GitHub.com.

`init` and `pull` save the host in `factory.yaml` under `x-copilot.host`.
`validate`, `plan`, `apply` and `delete` read the repository and host only
from that file. Use a separate factory folder for each repository. The tool
rejects a lockfile that belongs to a different repository or host.

`gh` uses `GH_TOKEN` or `GITHUB_TOKEN` before a stored login. Unset these
variables when you change between stored accounts.

## Manage generated files

Edit the source files. Do not edit the generated files. `gh factory build`
writes them again, and `gh factory build --check` reports differences without
a change. Commit the source and the generated files together.

| Generated file | Source |
| --- | --- |
| `prompts/<automation>.md` in the factory folder | The worker, the automation and the stage instructions |
| `.github/skills/foreman/SKILL.md` | The Foreman worker |
| Other marked folders in `.github/skills/` | `skills/` in the factory folder |
| `.github/hooks/gh-factory.json` | The folders under `hooks` in `factory.yaml` |

- **Prompts:** GitHub gets exactly the text in the prompt file. If a prompt
  file is out of date, `plan` shows a warning and `apply` stops. `build`
  deletes the prompts of deleted automations.
- **Skills:** Copilot decides when to load a skill. Put mandatory rules in
  the worker file. `build` marks the skills that it generates and changes
  only those. It stops if your own skill has the same folder name, or if it
  finds a symbolic link. See an example of a
  [handwritten skill](handwritten-foreman/SKILL.md).
- **Hooks:** Copilot loads hooks only from the default branch. It runs them
  in each session in the repository, not only in the factory. See
  [Add hooks](copilot-profile.md#add-hooks).

`build` writes skills and hooks to the Git repository that contains the
factory. To see a preview of the skills in a different folder, run
`gh factory build --skills-dir preview/skills`.

## Update the automations on GitHub

`gh factory plan` compares your files with GitHub. If `factory.yaml` has a
`blueprint`, `plan` also shows the new section for `AGENTS.md`. Edit the
`description` and the stage `outputs` in `factory.yaml` to change that text.

`gh factory apply` makes the changes. It does not commit or push files. It
updates `AGENTS.md` before it writes to GitHub. If a write to GitHub fails,
`AGENTS.md` can describe automations that do not exist yet. Look at
**Agents → Automations** in the repository to see the real state.

Run only one `apply` or `delete` at a time, across all checkouts and CI jobs.
The lock protects only your local checkout.

If you do not know whether a write was successful, do not run it again. First
compare GitHub with the lockfile. `apply` saves each confirmed ID before the
next write.

## Keep the automation IDs

`.copilot-factory.lock.json` in the factory folder connects each automation
folder to its ID on GitHub. Commit it after each `apply`, `pull` or `delete`.
**Without the ID, `apply` creates a new automation.** GitHub permits two
automations with the same name.

If an older lockfile contains `verify`, follow the
[upgrade instructions](../examples/reference-factory/README.md#check-the-changes)
before you run `plan` or `apply`.

## Delete an automation

```sh
gh factory delete SLUG --yes
```

`SLUG` is the name of the automation folder. This command deletes the
automation and its data on GitHub. It keeps your local files, so the next
`apply` creates the automation again. To prevent this, also delete the local
folder and run `gh factory build`. If the other automations use its name in
`automation_ids`, remove the name first.

If you delete only the local folder, GitHub keeps the automation. `plan` and
`apply` then stop, because the lockfile still contains its ID.

## Import automations

```sh
gh factory pull imported -R OWNER/REPO
```

This command copies the automations on GitHub into the new folder `imported`.
Commit the folder with its prompts and lockfile. A factory contains one type of
automation. If the repository has both, add `--type shared` or `--type personal`.

An import contains the final prompts. It cannot restore the original workers,
approval rules or stages. Add instructions to the Foreman worker before you
generate a skill from an import.

## Use automation groups

Support for GitHub's automation groups is experimental. Add
`--experimental-groups` to `validate --live`, `plan`, `apply` or `pull`.
Without this option, the tool does not change groups or their members.
With it, `pull` can also select `--group ID` or `--ungrouped`.
