# Operate a factory

Edit `.github/factory/`, review the generated diff, then compare it with
GitHub. **A merge alone doesn't update live automations.** For a new
repository, start with [First deployment](deploy.md).

| Command | Effect |
| --- | --- |
| `gh factory validate` | Fails on stale files. Writes nothing. |
| `gh factory plan --offline` | Regenerates local files. |
| `gh factory plan` | Regenerates files and previews changes against GitHub. |
| `gh factory apply` | Updates local files and GitHub after confirmation. |

[Recover IDs](#repair-the-saved-ids) · [Delete](#delete-an-automation) ·
[Import](#import-automations) · [Hosts](#choose-a-github-host)

## Manage generated files

After editing a worker, trigger or stage, run from the checkout root:

```sh
gh factory plan --offline
gh factory validate
git status --short -uall
git diff -- .github
```

Neither CLI command needs a login. Inspect new files separately because
`git diff` skips untracked files. Commit source and generated files together.
For a custom folder, pass it to each command, for example `gh factory plan --offline ./factory`.

The generator manages only its marked files and folders:

- `.github/automations/<slug>.md` combines `factory.yaml`, worker,
  automation and stage instructions.
- `.github/skills/factory-orchestration/SKILL.md` comes from the Foreman.
  Other generated skills come from the factory's `skills/` folder.
- `.github/hooks/gh-factory.json` combines the `hooks` sources in `factory.yaml`.

GitHub doesn't read the generated automation files. They show exactly what
`apply` sends. Skills and [hooks](copilot-profile.md#add-hooks) work across
the repository once merged into the default branch. Copilot loads skills
selectively, so put mandatory instructions in a worker or stage. See the
[technical writing skill](../examples/starter-factory/skills/technical-writing/SKILL.md).

The generator checks its destinations before writing. A conflicting
handwritten skill, symlink in a generated skill or invalid hook path blocks
the update. Writes are separate: after a partial failure, inspect `git diff`
and `git status`, fix the cause and rerun `gh factory plan --offline`.

### Use more than one factory

Outside `.github/factory/`, each factory writes automations to its own
`rendered/` folder. The first factory to generate skills and hooks owns
them for the repository. Check the marker in a generated `SKILL.md` for its
name. Other factories report the existing owner and leave those files alone.

## Update the automations on GitHub

1. Pull the latest commit. Run `gh factory plan` and check changed settings,
   prompt lines, deletions and paid triggers. A Blueprint also previews the
   root `AGENTS.md` section from `description` and stage `outputs`.
2. Resolve drift warnings. Someone may have edited GitHub since the last
   recorded deployment, or your checkout may be stale. **`apply` overwrites
   remote edits.** Bring any changes you want to keep into the source first.
3. Run `gh factory apply`. Review the plan again before typing `yes`. The
   CLI rechecks GitHub and stops if an automation changed during review.
   Commit the resulting files yourself. The CLI never commits or pushes.

Missing or disabled destinations produce warnings in `validate`, `plan` and
`apply` so you can deploy isolated stages. Enforce approvals separately:
Copilot doesn't enforce OFS gates.

In CI, `apply --yes` refuses stale generated files and deletions before
writing. Only add `--allow-delete` if you intend to delete live data.
Run only one `apply`, `delete`, `link` or `forget` at a time across checkouts
and jobs. The directory lock protects only one local factory.

### If a write fails

**Check GitHub before retrying.** `apply` writes `AGENTS.md` before GitHub
and saves each confirmed ID before the next request. Compare **Agents →
Automations** with the lockfile. A lost response can leave a live automation
without a saved ID. [Link it](#repair-the-saved-ids) before retrying.

## Keep the automation IDs

GitHub allows duplicate names. `apply` uses `.copilot-factory.lock.json` in
the factory folder to match local folders to live IDs and detect edits via
the last applied configuration's fingerprint. **Without the ID, `apply`
creates a new automation.**

Commit the lockfile after `apply`, `import`, `delete`, `link` or `forget`.
Upgrade all checkouts and CI jobs together: older versions reject fingerprints.
If the lockfile lists `remediate` or `verify`, follow the [starter upgrade instructions](../examples/starter-factory/README.md#upgrade-an-existing-factory)
before applying. Keep retired automations disabled under their original slugs.
Require zero deletions in the upgrade plan.

## Repair the saved IDs

Use the automation folder name for `SLUG`. These commands never write to
GitHub. Don't edit the lockfile by hand.

| Command | When to use it |
| --- | --- |
| `gh factory link SLUG` | List unmatched automations after losing an ID or a create response. |
| `gh factory link SLUG --id ID` | Save the ID once you've confirmed the match. |
| `gh factory forget SLUG` | Drop the ID after confirming deletion on GitHub. The next `apply` recreates the automation. |

Check token access before `forget`. GitHub can report “not found” for an
inaccessible automation. Forgetting a live ID leads to duplicates.

## Delete an automation

**Deletion permanently removes the automation and its data on GitHub.**
To pause new runs instead, [disable it](deploy.md#stop-new-runs).

- To remove it from the factory, delete its folder under `automations/`
  and its references in `automation_ids`. Run `gh factory plan`. Check
  every deletion: a bad merge can drop a folder but keep its ID. After
  confirmation, `gh factory apply` deletes only tracked IDs and only after
  all other changes succeed.
- To keep the local definition, run `gh factory delete SLUG`. It asks for
  confirmation unless you pass `--yes`. The next `apply` recreates it.

## Import automations

```sh
gh factory import imported -R OWNER/REPO
```

Commit the new `imported/` folder, including rendered automations and the
lockfile. If the repository mixes ownership types, choose `--type shared`
or `--type personal`. Each factory holds one type.

Imports preserve final prompts. They can't reconstruct workers, approvals
or stages. Add Foreman instructions before generating a skill.

## Use automation groups

Use GitHub's web UI. Our [live requests](https://github.com/swnger/gh-factory/pull/2)
to the [automation tags endpoint](https://docs.github.com/en/rest/agent-automations/agent-automations#list-automation-tags-in-a-repository)
returned empty `404` responses even when ordinary automation requests worked.
GitHub can return this during rollout.

By default the CLI leaves groups and memberships untouched. Test read access
with `gh factory validate --live --experimental-groups`. The flag also opts
`plan`, `apply` and `import` into group calls. With it, `import` accepts
`--group ID` or `--ungrouped`.

## Choose a GitHub host

GitHub.com is the default. For Enterprise Cloud with data residency, use
your tenant's web hostname. GitHub Enterprise Server isn't supported.

```sh
gh auth login --hostname octocorp.ghe.com
gh factory init -R octocorp.ghe.com/acme/payments
gh factory validate
```

The CLI sends requests to `https://api.octocorp.ghe.com`. Tests verify URL
construction only. Confirm automation availability with your administrator.

`init`, `import`, `control` and `evals` resolve the target in this order:

1. `-R [HOST/]OWNER/REPO`
2. [`GH_REPO`](https://cli.github.com/manual/gh_help_environment)
3. Git remote, preferring `origin`. The URL supplies the host, for example
   `octocorp@octocorp.ghe.com:acme/payments.git`.

If `-R` or `GH_REPO` omits the host, the CLI uses `GH_HOST`, then GitHub.com.
`GH_TOKEN` and `GITHUB_TOKEN` override stored logins. Unset them when switching
stored accounts.

`init` and `import` save the host as `x-copilot.host` in `factory.yaml`.
**`validate`, `plan`, `apply` and `delete` take their target only from that
file.** Keep a separate factory folder per repository. The CLI rejects a
lockfile for another host or repository.

## Move a factory from `.copilot-factory/`

Remove the old generated prompts and move the entire factory, including its
lockfile:

```sh
git rm -r .copilot-factory/prompts
mkdir -p .github
git mv .copilot-factory .github/factory
```

Update the Foreman worker and hook paths. If only paths changed,
`gh factory plan` should show no live automation changes.
