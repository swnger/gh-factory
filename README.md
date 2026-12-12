# gh-factory

**Proof of concept.** `gh-factory` reconciles declarative GitHub Copilot Cloud Automation definitions with GitHub. It is not a complete or production-ready tool.

The project implements a GitHub Copilot-specific subset of the [Open Factory Spec (OFS) v0.1](https://github.com/warpdotdev/open-factory-spec).

## Repository factory

The [reference factory](.copilot-factory/README.md) defines the development workflow for this repository. Its [Foreman skill](.github/skills/foreman/SKILL.md) handles conversational requests. The definitions describe intended behavior. Check the deployment before you send work.

Commands without a directory target this repository's `.copilot-factory`. Use an explicit directory for experiments. Review the plan before any apply.

## Declarative example

The [repo-triage example](examples/repo-triage) declares the target repository and the shared settings in `factory.yaml`:

```yaml
schemaVersion: "0.1"
name: Repo Triage Factory
repositories:
  - owner: swnger
    name: gh-factory
defaults:
  model: gpt-6.2-sol
  x-copilot:
    reasoning_effort: high
x-copilot:
  type: shared
  group:
    name: example-triage
```

Each automation uses YAML frontmatter and a Markdown prompt:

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
  continuous_history: false
  tools:
    - github/get_file_contents
    - github/issue_read
    - github/add_issue_comment
---

Inspect the new issue. Classify it as `bug`, `enhancement`, or `docs`.
Add a concise triage comment with the next steps.
```

The factory compares this local state with GitHub. It then reports or applies the required changes.

## Scope

This proof of concept provides these operations:

| Command | Operation |
| --- | --- |
| `init` | Create a manual-only factory. |
| `validate` | Validate local files without credentials. |
| `validate --live` | Check repository policy, triggers, and tools. |
| `plan` | Show changes without a write operation. |
| `apply` | Reconcile GitHub and update the lockfile. |
| `pull` | Import remote automations into a new factory directory. |
| `delete` | Delete one automation by its locked ID. |

Each factory targets one GitHub.com repository and one ownership type. A factory can also declare one automation group.

## Install

Use Go 1.25 or later. Build and install the extension from a local clone:

```shell
go build .
gh extension install .
```

## Use

Run these commands from the repository that contains the factory:

```shell
gh factory init
gh factory validate
gh factory validate --live
gh factory plan
gh factory apply
gh factory plan
```

The first `plan` reports the required changes. A later `plan` reports `No changes.` when the local and remote states match.

Pass a directory to manage a factory outside `.copilot-factory`:

```shell
gh factory validate examples/repo-triage
gh factory plan examples/repo-triage
```

Use `-R OWNER/REPO` with `init` or `pull` when Git cannot identify the target repository.

## Factory files

```text
.copilot-factory/
|-- factory.yaml
|-- .copilot-factory.lock.json
`-- automations/
    |-- issue-triage/
    |   `-- automation.md
    `-- pr-followup/
        `-- automation.md
```

The directory name of each automation is its local slug. The lockfile maps each slug to the GitHub-generated ID.

Commit the factory directory and the lockfile. Do not replace or remove the IDs during normal use. A factory without locked IDs creates new automations. It does not adopt automations by display name.

Use `defaults` in `factory.yaml` for shared settings. Put the complete prompt in the Markdown body of `automation.md`. A local `null` value inherits a default. A tools list replaces the inherited list. An empty tools list removes all inherited tools.

Use `event: manual` for an automation without automatic triggers. For a chained automation, put local slugs in `filter.automation_ids`. During apply, the tool converts those slugs to GitHub IDs.

## Groups

Automation groups are experimental. They are disabled by default.

Without `--experimental-groups`, commands keep group configuration and group IDs but do not apply them. Automations are reconciled without group membership. A command warns when it skips grouping.

Add `--experimental-groups` to `validate --live`, `plan`, `apply`, or `pull` to use the group API. The command stops if the API check fails. It does not fall back to ungrouped behavior.

```shell
gh factory plan --experimental-groups
gh factory apply --experimental-groups
```

## Identity and writes

Apply records each confirmed ID before it performs the next write. This behavior limits duplicate creation after an interrupted operation.

Apply does not delete remote automations that no longer exist in the local factory. To delete one managed automation, use its slug:

```shell
gh factory delete issue-triage --yes
```

Deletion keeps the local definition. A later apply recreates an automation that still has a local definition.

Run only one write operation for a factory at a time. The local write guard does not coordinate separate clones or CI jobs.

## Import

Use `pull` to create a local factory from remote state:

```shell
gh factory pull imported -R octo-org/octo-repo
gh factory validate imported
```

By default, `pull` does not read group membership. Use `--experimental-groups` to import groups. Use `--group`, `--ungrouped`, or `--type` when the repository contains more than one relevant set of automations.

## Development

Run the offline test suite:

```shell
go test ./...
```

The implementation uses Go, Cobra, and `go-gh`. It uses embedded JSON schemas for local validation. It calls the public Agent Automations REST API with `X-GitHub-Api-Version: 2026-03-10`.

## Known API limitations

- The `automation-tags` endpoints have separate rollout and access controls. GitHub may return `403` or an empty-body `404` even when groups work in the Copilot UI. For this reason, group operations are opt-in.
- The `issue_status_changed` trigger is not accepted by the public REST API. The local model does not override this rejection.
- The group and revision endpoints require a user OAuth token or a fine-grained personal access token. GitHub App installation tokens do not work with these endpoints.
- The REST API does not expose AI credit limits, the proposed-improvements review workflow, `allowed_custom_agents`, inline `mcp_servers`, or non-manual task simulation.
- The task creation API accepts `event: manual` only. It does not provide public equivalents for all UI trigger types.
- GitHub permits duplicate automation display names. `gh-factory` therefore identifies managed automations through the committed lockfile, not through display names.
