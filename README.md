# gh-copilot-factory

> **Status:** Design & specification — implementation coming next.

A declarative Go [`gh`](https://cli.github.com/) CLI extension for managing **GitHub Copilot Cloud Automations** and **Automation Groups** ("software factories") from Git using the [Open Factory Spec (OFS v0.1)](https://github.com/warpdotdev/open-factory-spec) plus an `x-copilot` extension schema.

## Why

GitHub's Agent Automations REST API (`2026-03-10`) is imperative, allows duplicate display names, and identifies automations and groups by opaque server-generated UUIDs. `gh-copilot-factory` gives you:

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
    description: Managed by gh-copilot-factory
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
    - github/issue_write
---

Inspect the newly opened issue, classify it as `bug`, `enhancement`, or `docs`,
and leave a concise triage comment with suggested next steps.
```

> **Inheritance (`SPEC.md §4`):** `factory.yaml (workerDefaults)` → `workers/<name>/worker.md` → `automations/<name>/automation.md`. Lists and maps replace rather than merge; worker prompt body prepends to the automation prompt body.

## Planned CLI

```bash
gh extension install swnger/gh-copilot-factory

gh copilot-factory init      [dir]   # Scaffold an OFS v0.1 + x-copilot factory
gh copilot-factory validate  [dir]   # Validate OFS v0.1 + x-copilot schemas & repo trigger/tool catalogs
gh copilot-factory plan      [dir]   # Diff desired OFS state vs live GitHub automations & group membership
gh copilot-factory apply     [dir]   # Reconcile automations, chained triggers, group tags, and lockfile
gh copilot-factory pull      [dir]   # Import existing repo automations & groups into OFS files + lockfile
```

## Architecture & Reconciliation Contracts

Built against the public **GitHub Agent Automations REST API** (`X-GitHub-Api-Version: 2026-03-10`, base path `/agents/repos/{owner}/{repo}/automations` and `/automation-tags`):

| Concern | Design |
| :--- | :--- |
| **Identity & drift** | Names are non-unique in GitHub. Directory slug (`automations/<slug>`) is the canonical ID, bound to server UUIDs in `.copilot-factory.lock.json`. |
| **Two-phase apply** | Phase 1 creates/updates automations (and group tag) so every slug has a UUID; Phase 2 wires chained `automation_completed` / `automation_failed` `automation_ids` and group memberships. |
| **Full-state reads** | `GET .../automations` omits `prompt` and `continuous_history`. `plan`/`pull` must hydrate each automation with `GET .../automations/{id}?is_tag_membership_included=true`. |
| **Group (`automation-tags`) invariants** | `POST` requires `idempotency_key`; `PATCH`/`DELETE` require `expected_tag_version`; attach/detach (`PUT`/`DELETE .../automations/{id}/tags/{tag_id}`) require `expected_tag_membership_version`. Each automation belongs to at most **one** tag (detach before re-attaching), and a tag cannot mix `shared` and `personal` automations. |
| **Fail-fast OFS subset** | Reject unsupported OFS v0.1 constructs during `validate`: `blueprint`, `runners`, `webhooks`, `cloudProviders`, `benchmarks`, non-GitHub providers/integrations, duplicate YAML keys, symlinks, and cron expressions outside Copilot's `hourly`/`daily`/`weekly` (`minute_utc ∈ {0, 15, 30, 45}`). |
| **Policy & catalog checks** | `validate` can optionally check live `/automations/configuration`, `/automations/available-triggers`, and `/automations/available-tools`. |

## Known REST API (`2026-03-10`) Limitations

Tracked so the CLI fails clearly rather than silently dropping config:

- **`issue_status_changed` trigger:** Currently rejected by the public REST API (`422 unsupported public trigger`; 33 public triggers vs. 34 in UI/hosted MCP). Workaround: trigger via `issue_labeled` or a GitHub Actions workflow on `issues: types: [status_changed]` calling `POST .../automations/{id}/tasks` (`event: "manual"` + `context`).
- **Token types for groups & revisions:** All `/automation-tags` and `/revisions` endpoints require a **user OAuth token or fine-grained PAT** — GitHub App installation tokens are not supported (unlike shared automation CRUD).
- **Not yet in public REST:** AI credit limits (UI-only), proposed improvements review workflow (UI-only), `allowed_custom_agents`, inline custom `mcp_servers`, and non-manual trigger simulation (`POST .../tasks` supports `event: "manual"` only).

## Planned Implementation Stack

- **Language & CLI:** Go + [`github.com/cli/go-gh/v2`](https://github.com/cli/go-gh) + Cobra
- **Validation:** Embedded OFS v0.1 + `x-copilot` JSON Schemas (Draft 2020-12)
- **Packages:** `internal/ofs` (loader, frontmatter, inheritance), `internal/githubapi` (`2026-03-10` REST client), `internal/lockfile`, `internal/reconcile` (2-phase planner/applier)
- **Distribution:** GitHub Actions CI + [`cli/gh-extension-precompile@v2`](https://github.com/cli/gh-extension-precompile)
