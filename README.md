# gh-factory

A [`gh`](https://cli.github.com/) extension for managing **GitHub Copilot Cloud Automations** and **Automation Groups** from Git. Each factory targets one GitHub.com repository, one ownership type, and optionally one group. [Open Factory Spec (OFS) v0.1](https://github.com/warpdotdev/open-factory-spec) is the model for our format: we aim to stay as close to OFS as possible while supporting a GitHub Copilot-specific subset. Factories are not strict OFS trees; for example, this profile omits workers and the foreman.

## Get started

From a clone named `gh-factory`, build with Go 1.25 or newer and install locally:

```shell
go build .
gh extension install .
```

Once a tagged binary release is available, use `gh extension install swnger/gh-factory` instead (no Go required). From the repository you want to manage:

```shell
gh factory init             # Creates .copilot-factory with a manual-only personal automation
gh factory validate         # Offline; no credentials required
gh factory validate --live  # Check the repository's policy, triggers and tools using gh auth
gh factory plan             # Preview only: no writes to GitHub or the lockfile
gh factory apply
gh factory plan             # No changes.
```

Commit the factory directory **including `.copilot-factory.lock.json`**. A fresh factory without those IDs creates new automations; it never adopts objects by display name. Run only one apply per factory at a time, including across checkouts or CI runs.

**Groups are experimental and off by default.** The group API is not yet reliably available in GitHub's public REST API, so every command skips it unless you pass `--experimental-groups`. A configured `x-copilot.group` (and any group ID or pending `group_create_key` in the lockfile) is kept but not applied: automations are reconciled normally, the CLI warns that grouping is skipped, and existing groups, memberships and lockfile IDs are never detached, changed or deleted. See [Groups (experimental)](#groups-experimental).

## Why

GitHub's Agent Automations REST API (`2026-03-10`) is imperative, allows duplicate display names, and identifies automations and groups by opaque server-generated UUIDs. `gh-factory` gives you:

- **Git-native authoring** — each automation is a Markdown prompt with YAML frontmatter.
- **Predictable reconciliation** — `validate`, `plan`, `apply`, and `pull` backed by a tiny committed lockfile (`.copilot-factory.lock.json`) mapping stable directory slugs to GitHub UUIDs.
- **Zero extra runtime** — ships as a precompiled `gh` extension binary via `cli/go-gh/v2` and reuses `gh auth`.

## Copilot factory layout

The [repo-triage example](examples/repo-triage) targets `swnger/gh-factory`. It puts the shared `issue-triage` and `pr-followup` automations in the `example-triage` group. Both inherit `gpt-6.2-sol` with high reasoning. From the repository root:

```shell
gh factory validate --live examples/repo-triage
gh factory plan examples/repo-triage
gh factory apply examples/repo-triage
```

By default these commands create the automations **ungrouped** and warn that `example-triage` is not applied. Add `--experimental-groups` to `validate --live`, `plan` and `apply` to manage the group as well.

To use it elsewhere, copy the example and change `repositories` in `factory.yaml` before applying.

```text
.copilot-factory/
├── factory.yaml                     # Target repository, optional defaults and group
├── .copilot-factory.lock.json       # Committed slug → UUID mapping for automations & automation-tags
└── automations/
    ├── issue-triage/
    │   └── automation.md            # Trigger frontmatter + Markdown prompt body (slug = "issue-triage")
    └── pr-followup/
        └── automation.md            # Can chain on `issue-triage` via `automation_completed`
```

### Example `factory.yaml`

```yaml
schemaVersion: "0.1"
name: Repo Triage Factory
description: Coordinated issue triage and PR review automations.
repositories:
  - owner: swnger
    name: gh-factory
defaults:
  model: gpt-6.2-sol
  x-copilot:
    reasoning_effort: high
    require_actor_write_permission: true
    write_scope: trigger              # "trigger" | "repository"
    tools:
      - github/get_file_contents
      - github/issue_read
x-copilot:
  type: shared                        # "shared" | "personal" (immutable after creation)
  group:                              # experimental: applied only with --experimental-groups
    name: example-triage
```

### Example `automations/issue-triage/automation.md`

```markdown
---
displayName: Issue Triage
enabled: true
triggers:
  - provider: github
    event: issue_opened
    filter:
      query: "is:open no:label"
    x-copilot:
      write_scope: trigger
      allow_copilot_triggers: false
x-copilot:
  continuous_history: false
  tools:
    - github/get_file_contents
    - github/issue_read
    - github/add_issue_comment
---

Inspect the newly opened issue, classify it as `bug`, `enhancement`, or `docs`,
and leave a concise triage comment with suggested next steps.
```

**Defaults:** Use the optional `defaults` block in `factory.yaml` for settings that automations share. Each automation overrides these settings directly. Omitted fields inherit; `model: null` also inherits the default model. A tools list replaces the entire inherited list (`[]` clears it). A trigger's explicit `write_scope` overrides the inherited scope. The Markdown body of `automation.md` is the complete, nonblank prompt for that automation. Ownership defaults to `personal`, and actor write permission is required unless explicitly disabled.

Use `provider: github` and a public REST event ID. The `filter` mapping accepts the event's REST fields. For `automation_completed` and `automation_failed`, write local slugs in `filter.automation_ids`, e.g. `[issue-triage]`; apply resolves them to remote IDs. `event: manual` is the local spelling for **no automatic triggers**. For a schedule, use e.g. `{provider: schedule, event: cron_fired, schedule: {cron: "15 9 * * 1"}}` (Monday 09:15 UTC). Hourly schedules run on the hour; daily and weekly schedules may use a quarter-hour.

## Import an existing factory

All commands take an optional directory (default `.copilot-factory`). `init` and `pull` require a **new** directory and infer the repository from Git unless `-R OWNER/REPO` is given. Other commands take their target from `factory.yaml`.

```shell
gh factory pull imported -R octo-org/octo-repo
gh factory plan imported
```

`pull` writes each automation’s effective settings and full prompt to its own `automation.md`. By default it does not read group membership or the group API, so the import is ungrouped (`--skip-groups` remains accepted and means the same). With `--experimental-groups`, `pull` also reads membership and imports the group; if a repository then contains multiple groups or ownership types, select `--group ID`, `--ungrouped`, or `--type personal|shared`. `--group` and `--ungrouped` require `--experimental-groups` and fail without it. Imports with references outside the selection fail rather than broadening a trigger.

**Recovery and removal:** Apply checkpoints each confirmed ID before the next write. If an automation create response is lost, the lockfile records `pending_automation`: inspect the repository, record the confirmed ID under `automations` if created, then clear the pending entry before retrying. For groups (with `--experimental-groups`), rerun apply with the same account and lockfile. An uncertain create keeps its idempotency key even if a replay is denied; the key is replaced only after GitHub confirms the original group was deleted. A definitive rejection on the first attempt does not leave a pending key. Apply does not prune remote objects: removing a locked slug stops apply, and with `--experimental-groups` so does removing a locked group from the manifest. A display-name change retains the ID; for a directory rename, move the corresponding lockfile entry too.

## Groups (experimental)

Without `--experimental-groups`, `validate --live`, `plan`, `apply` and `pull` never call the group (`automation-tags`) API and never request membership-inclusive automation reads. Regular automation reconciliation is unchanged, with these consequences:

- A configured `x-copilot.group` is ignored for execution but kept in YAML, and `validate` still checks it offline. Commands print a warning that grouping is not applied.
- Group IDs and any pending `group_create_key` in the lockfile are preserved; existing remote groups and memberships are left untouched, never detached or deleted.
- New automations are created with their configured `enabled` state rather than being held disabled until they join a group, and they stay ungrouped. Automations that depend on shared group artifacts need `--experimental-groups`.

With `--experimental-groups`, the existing group behavior applies unchanged (idempotent group creation, optimistic versions, one group per automation), after a read-only `GET automation-tags?per_page=1` preflight. A failed preflight, or any later group API error, stops the command; it never silently falls back to ungrouped behavior.

## Delete a managed automation

Use the automation's directory slug and the factory directory that holds its lockfile:

```shell
gh factory delete pr-followup path/to/factory --yes
gh factory delete issue-triage path/to/factory --yes
```

`--yes` confirms deletion of that exact remote automation and its dedicated data. The command only targets the ID recorded for the slug; it never adopts a display name or deletes a group. Delete downstream automations before their upstream dependencies. Apply and delete share the same local write guard.

After GitHub confirms deletion, the command removes only that automation's lockfile entry. Local definitions are retained, so a later `apply` recreates automations still defined locally. To remove one permanently from the desired configuration, also remove its local definition and any references to it. On a failed or uncertain deletion, its ID is retained: inspect GitHub before retrying. If GitHub deleted the automation but its response was lost, retries may return `404`; this can also mean missing access and is not proof of deletion. Remove only that slug's lockfile entry manually after independently confirming that its recorded ID was deleted. If deletion succeeds but the lockfile cannot be saved, the error identifies the confirmed-deleted ID to remove manually.

## Architecture & Reconciliation Contracts

Built against the public **GitHub Agent Automations REST API** (`X-GitHub-Api-Version: 2026-03-10`, base path `/agents/repos/{owner}/{repo}/automations` and `/automation-tags`):

| Concern | Design |
| :--- | :--- |
| **Identity & drift** | Names are non-unique in GitHub. Directory slug (`automations/<slug>`) is the canonical ID, bound to server UUIDs in `.copilot-factory.lock.json`. |
| **Two-phase apply** | Phase 1 creates/updates automations (and group tag) so every slug has a UUID; Phase 2 wires chained `automation_completed` / `automation_failed` `automation_ids` and group memberships. |
| **Full-state reads** | Plan reads each locked automation by ID; pull paginates IDs and fetches each detail, including `prompt` and `continuous_history`. Membership-aware reads add `?is_tag_membership_included=true` and happen only with `--experimental-groups` for a grouped factory (or `pull`). Default runs and ungrouped factory applies do not touch memberships. |
| **Group (`automation-tags`) invariants** | Experimental and opt-in via `--experimental-groups`. `POST` requires `idempotency_key`; `PATCH`/`DELETE` require `expected_tag_version`; attach/detach (`PUT`/`DELETE .../automations/{id}/tags/{tag_id}`) require `expected_tag_membership_version`. Each automation belongs to at most **one** tag (detach before re-attaching), and a tag cannot mix `shared` and `personal` automations. |
| **Profile validation** | Rejects unsupported constructs such as workers, blueprints, runners, webhooks, cloud providers and benchmarks, as well as duplicate YAML keys, symlinks and unsupported cron expressions. |
| **Policy & catalog checks** | `validate --live` checks repository automation enablement and the actor-write policy. Fine-grained tokens need **Copilot agent settings: read** for this check in addition to **Agent tasks** access. Built-in tool IDs and explicit repository MCP allowlists are matched exactly. For a wildcard MCP server, any qualified tool name is accepted; the CLI does not connect to MCP servers or verify tool availability at runtime. |

## Known REST API (`2026-03-10`) Limitations

Tracked so the CLI fails clearly rather than silently dropping config:

- **Group API availability:** Public automation-tag endpoints have separate rollout and access gates. A `404` with no response body can mean that GitHub has not enabled the public endpoint for this request, even when groups work in the Copilot app or hosted MCP. This is why groups are off by default. With `--experimental-groups`, `validate --live`, `plan`, and `apply` check the group catalog before proceeding for a grouped factory and never silently drop the group. Check public API availability and token permissions before retrying.
- **`issue_status_changed` trigger:** Currently rejected by the public REST API (`422 unsupported public trigger`; 33 public triggers vs. 34 in UI/hosted MCP). Workaround: trigger via `issue_labeled` or a GitHub Actions workflow on `issues: types: [status_changed]` calling `POST .../automations/{id}/tasks` (`event: "manual"` + `context`).
- **Token types for groups & revisions:** All `/automation-tags` and `/revisions` endpoints require a **user OAuth token or fine-grained PAT** — GitHub App installation tokens are not supported (unlike shared automation CRUD).
- **Not yet in public REST:** AI credit limits (UI-only), proposed improvements review workflow (UI-only), `allowed_custom_agents`, inline custom `mcp_servers`, and non-manual trigger simulation (`POST .../tasks` supports `event: "manual"` only).

## Development

- **Language & CLI:** Go + [`github.com/cli/go-gh/v2`](https://github.com/cli/go-gh) + Cobra
- **Validation:** Embedded Draft 2020-12 schemas for the Copilot profile, `x-copilot`, and REST trigger options. Run `python script/update_trigger_schema.py` to refresh the trigger schema from GitHub's public API description.
- **Packages:** `internal/ofs` (loader, frontmatter, inheritance), `internal/githubapi` (`2026-03-10` REST client), `internal/lockfile`, `internal/reconcile` (2-phase planner/applier)
- **Tests:** `go test ./...` (offline). GitHub Actions runs tests and vet on Linux and Windows.
- **Distribution:** Pushing a `v*` tag builds release assets with [`cli/gh-extension-precompile@v2`](https://github.com/cli/gh-extension-precompile).
