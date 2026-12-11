# gh-factory

A [`gh`](https://cli.github.com/) extension for managing **GitHub Copilot Cloud Automations** and **Automation Groups** from Git. Each factory targets one GitHub.com repository, one ownership type, and optionally one group. Files use a supported subset of [Open Factory Spec v0.1](https://github.com/warpdotdev/open-factory-spec) plus `x-copilot` settings.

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

## Why

GitHub's Agent Automations REST API (`2026-03-10`) is imperative, allows duplicate display names, and identifies automations and groups by opaque server-generated UUIDs. `gh-factory` gives you:

- **Git-native authoring** — YAML frontmatter + plain Markdown prompts (standard OFS v0.1 layout, no HCL string escaping).
- **Predictable reconciliation** — `validate`, `plan`, `apply`, and `pull` backed by a tiny committed lockfile (`.copilot-factory.lock.json`) mapping stable directory slugs to GitHub UUIDs.
- **Zero extra runtime** — ships as a precompiled `gh` extension binary via `cli/go-gh/v2` and reuses `gh auth`.

## Factory Layout (OFS v0.1 + `x-copilot`)

OFS v0.1 strictly validates core fields while explicitly permitting `^x-` extension keys (`SPEC.md §1`):

```text
.copilot-factory/
├── factory.yaml                     # Factory metadata, target repo, workerDefaults, x-copilot group/defaults
├── .copilot-factory.lock.json       # Committed slug → UUID mapping for automations & automation-tags
├── workers/
│   └── foreman/
│       └── worker.md                # Required foreman worker (shared role/instructions & model defaults)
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
  - owner: octo-org
    name: octo-repo
workerDefaults:
  model: gpt-5.4
  x-copilot:
    reasoning_effort: high
    tools:
      - github/get_file_contents
      - github/issue_read
x-copilot:
  type: shared                        # "shared" | "personal" (immutable after creation)
  group:
    name: Repo Triage Factory
    description: Managed by gh-factory
  require_actor_write_permission: true
  write_scope: trigger                # "trigger" | "repository"
```

### Example `automations/issue-triage/automation.md`

```markdown
---
displayName: Issue Triage
enabled: true
worker: foreman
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

**Inheritance:** `workerDefaults` → worker → automation. Omitted settings inherit; a specified tools list replaces the inherited list (`[]` clears it). The worker prompt precedes the automation prompt. Exactly one worker declares `workerRole: foreman`; omitting `worker` selects it. The default ownership is `personal`, and actor write permission is required unless explicitly disabled.

Use `provider: github` and a public REST event ID. The `filter` mapping accepts the event's REST fields. For `automation_completed` and `automation_failed`, write local slugs in `filter.automation_ids`, e.g. `[issue-triage]`; apply resolves them to remote IDs. `event: manual` is the local spelling for **no automatic triggers**. For a schedule, use e.g. `{provider: schedule, event: cron_fired, schedule: {cron: "15 9 * * 1"}}` (Monday 09:15 UTC). Hourly schedules run on the hour; daily and weekly schedules may use a quarter-hour.

## Import an existing factory

All commands take an optional directory (default `.copilot-factory`). `init` and `pull` require a **new** directory and infer the repository from Git unless `-R OWNER/REPO` is given. Other commands take their target from `factory.yaml`.

```shell
gh factory pull imported -R octo-org/octo-repo
gh factory plan imported
```

`pull` writes flattened settings and full prompts, not a reconstruction of the original worker inheritance. If a repository contains multiple groups or ownership types, select `--group ID`, `--ungrouped`, or `--type personal|shared`. If the group API is unavailable, `--skip-groups` explicitly imports without managing membership. Imports with references outside the selection fail rather than broadening a trigger.

**Recovery and removal:** Apply checkpoints each confirmed ID before the next write. If a create response is lost, the lockfile records `pending_automation`: inspect the repository, record the confirmed ID under `automations` if created, then clear the pending entry before retrying. A new group uses a persisted idempotency key. This version does not prune remote objects: removing a locked slug or group from the manifest stops apply. A display-name change retains the ID; for a directory rename, move the corresponding lockfile entry too.

## Architecture & Reconciliation Contracts

Built against the public **GitHub Agent Automations REST API** (`X-GitHub-Api-Version: 2026-03-10`, base path `/agents/repos/{owner}/{repo}/automations` and `/automation-tags`):

| Concern | Design |
| :--- | :--- |
| **Identity & drift** | Names are non-unique in GitHub. Directory slug (`automations/<slug>`) is the canonical ID, bound to server UUIDs in `.copilot-factory.lock.json`. |
| **Two-phase apply** | Phase 1 creates/updates automations (and group tag) so every slug has a UUID; Phase 2 wires chained `automation_completed` / `automation_failed` `automation_ids` and group memberships. |
| **Full-state reads** | Plan reads each locked automation by ID; pull paginates IDs and fetches each detail, including `prompt` and `continuous_history`. Membership-aware reads add `?is_tag_membership_included=true`. Ungrouped factory applies do not touch memberships. |
| **Group (`automation-tags`) invariants** | `POST` requires `idempotency_key`; `PATCH`/`DELETE` require `expected_tag_version`; attach/detach (`PUT`/`DELETE .../automations/{id}/tags/{tag_id}`) require `expected_tag_membership_version`. Each automation belongs to at most **one** tag (detach before re-attaching), and a tag cannot mix `shared` and `personal` automations. |
| **Fail-fast OFS subset** | Reject unsupported OFS v0.1 constructs during `validate`: `blueprint`, `runners`, `webhooks`, `cloudProviders`, `benchmarks`, non-GitHub providers/integrations, duplicate YAML keys, symlinks, and cron expressions outside Copilot's `hourly`/`daily`/`weekly` (`minute_utc ∈ {0, 15, 30, 45}`). |
| **Policy & catalog checks** | `validate` can optionally check live `/automations/configuration`, `/automations/available-triggers`, and `/automations/available-tools`. |

## Known REST API (`2026-03-10`) Limitations

Tracked so the CLI fails clearly rather than silently dropping config:

- **`issue_status_changed` trigger:** Currently rejected by the public REST API (`422 unsupported public trigger`; 33 public triggers vs. 34 in UI/hosted MCP). Workaround: trigger via `issue_labeled` or a GitHub Actions workflow on `issues: types: [status_changed]` calling `POST .../automations/{id}/tasks` (`event: "manual"` + `context`).
- **Token types for groups & revisions:** All `/automation-tags` and `/revisions` endpoints require a **user OAuth token or fine-grained PAT** — GitHub App installation tokens are not supported (unlike shared automation CRUD).
- **Not yet in public REST:** AI credit limits (UI-only), proposed improvements review workflow (UI-only), `allowed_custom_agents`, inline custom `mcp_servers`, and non-manual trigger simulation (`POST .../tasks` supports `event: "manual"` only).

## Development

- **Language & CLI:** Go + [`github.com/cli/go-gh/v2`](https://github.com/cli/go-gh) + Cobra
- **Validation:** Embedded Draft 2020-12 schemas for the supported OFS subset, `x-copilot`, and REST trigger options. Run `python script/update_trigger_schema.py` to refresh the trigger schema from GitHub's public API description.
- **Packages:** `internal/ofs` (loader, frontmatter, inheritance), `internal/githubapi` (`2026-03-10` REST client), `internal/lockfile`, `internal/reconcile` (2-phase planner/applier)
- **Tests:** `go test ./...` (offline). GitHub Actions runs tests and vet on Linux and Windows.
- **Distribution:** Pushing a `v*` tag builds release assets with [`cli/gh-extension-precompile@v2`](https://github.com/cli/gh-extension-precompile).
