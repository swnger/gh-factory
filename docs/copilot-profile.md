# GitHub Copilot execution profile for OFS

## Define a factory

Use one repository on GitHub.com or GitHub Enterprise Cloud with data
residency. Put the repository and execution defaults in `factory.yaml`.
This example defines one worker target without a Blueprint.

```yaml
schemaVersion: "0.2.0"
name: Issue intake
repositories:
  - owner: acme
    name: payments
workerDefaults:
  harness:
    type: github-copilot
    model: ""
    reasoningLevel: high
```

For `octocorp.ghe.com/acme/payments`, keep the same `owner` and `name` and
add the host to the top-level `x-copilot` mapping in `factory.yaml`:

```yaml
x-copilot:
  host: octocorp.ghe.com
```

Create `workers/lead/worker.md`. Exactly one worker must have the Foreman role.

```markdown
---
workerRole: foreman
description: Summarizes new issues and finds related work. Use for issue intake.
---
Summarize the request and its success criteria. Link related work when
available. Identify the next decision and who can make it. Make no changes.
```

Create `automations/intake/automation.md`. The directory name is the local
slug. Without an explicit target, the automation uses the Foreman.

```markdown
---
displayName: Issue intake
worker: lead
triggers:
  - provider: github
    event: issue_opened
    filter:
      query: "is:open"
    x-copilot:
      allow_copilot_triggers: false
x-copilot:
  tools: [github/issue_read]
---
Read the triggering issue. Put the result in the run summary.
```

Use UTF-8 and one YAML mapping per file or frontmatter block. Give each
key once. Use regular files inside the factory. Do not use symbolic links.

## Set execution defaults

Use `workerDefaults.model` for a model ID or `workerDefaults.harness` for
an explicit harness. Do not use both. Settings apply in this order.

1. Start with `workerDefaults`.
2. Apply the settings from `workers/<name>/worker.md`.
3. For a worker target, apply the settings from `automation.md`.

Omit a setting to inherit it. A null model or harness type also inherits.
An empty harness model lets GitHub select a model. An empty or null
`harness.reasoningLevel` clears inherited effort. The adapter sends the
result as `reasoning_effort`. Null `harness.auth` clears inherited credentials.
A list or map replaces the inherited value. Use `[]` or `{}` to clear it.
An automation adds its required repositories to the worker requirements.
Each reference must identify the declared repository.

A stage target selects its worker through `blueprint.stages`. Do not add
`worker`, `model`, `harness`, `runner`, `secrets`, `mcpServers` or
`requiredRepos` to a stage automation.

## Write prompts and skills

The compiler adds no text to a prompt. It joins the worker body, the
automation body and the stage procedure, in that order. The result must have
1 to 10,000 characters. `inputs` and `outputs` are not part of it. Give a
stage procedure inline or as a relative file, such as
`prompt: {file: stages/pr.md}`.

Give each worker its goal, its limits and the evidence that shows success.
Leave the approach to the model. Put shared limits in the worker and the
handoff rules in the stage or automation that needs them. `gh factory plan`
writes the final prompts to `.github/automations/` or, for a custom factory
directory, its `rendered/` folder. `apply --yes` refuses stale files.

Put skills in `skills/<name>/SKILL.md`, with a matching `name`, a
`description` and instructions. Other files in the folder, such as scripts,
belong to the skill. `gh factory plan` copies each folder to
`.github/skills/<name>/`. Copilot offers these skills to every session in the
repository, including code review, the CLI and chat, and loads one only when
its description fits the task. A skill therefore cannot carry a rule that a
worker must follow. The profile rejects `workers/<worker>/skills/`, because
Copilot cannot limit a skill to one automation.

For a Blueprint, `apply` writes a map of the factory to the checkout's root
`AGENTS.md`, and `plan` previews it. The map copies the `description` and the
stage `outputs`, lists the enabled events and draws the label routes. Dotted
lines show possible PR events after publication. The map grants no tools or
approvals. Keep one Blueprint per checkout. The CLI changes only the text
between the `<!-- gh-factory:begin -->` and `<!-- gh-factory:end -->` lines
and refuses ambiguous markers or a symbolic link.

## Connect events to stages

The [reference factory](../examples/reference-factory/factory.yaml) is a
complete Blueprint. Use the Foreman for `blueprint.worker` and `start.to` for
intake. Give each leaf stage a separate worker session with an automation
target, inputs, a procedure, outputs and an exit. A stage can also have direct
entry. A revision loop needs a path to `end`.

Use a single destination or an ordered list of `stage` and `when` pairs.
Write the same conditions, in the same order, in the stage procedure. Tell the
worker to follow the first match, and to stop and ask if none matches. The
compiler cannot prove that the prose matches the Blueprint.

### Request the next stage

A session requests another stage on the same item with a label. Give the
destination one trigger with one label, a compatible query filter and
permission for Copilot events. The source needs `github/update_issue_labels`.
The compiler never grants a tool or increases the write scope.

Name the label in the stage procedure. Validation fails when a stage prompt
omits a label that starts the stage or its next stage, omits a gate question,
or names the label of a stage it does not route to.

### Ask for approval

Put a named gate on the stage that publishes the proposal. Give the question
and the expected answer, and quote the question in the stage procedure. Name a
conditional gate in the condition for the next stage. Use one label event that
requires write access and excludes Copilot. GitHub checks who adds the label,
so adding it approves the latest proposal. A manual run cannot replace that
event. A maintainer can narrow the proposal before approval. The next
session must verify the scope and each included document against its
approved version or full snapshot. Permission to write an issue artifact
does not restrict the worker to a particular document.

OFS permits several ordered gates in one stage. The profile rejects them,
because one label event cannot prove two answers. Use separate stages with
separate human events.

### Ask a question

The reference triage and spec sessions set a waiting label, then ask. An
`issue_comment` trigger with the filter `is:open label:"factory:triage-input"`
or `is:open label:"factory:spec-input"` starts the next session. GitHub
excludes Copilot replies and requires write access. Any comment that matches
can start a billable session, so the worker checks that it answers the
question.

### Publish to an existing PR

Without a person, a Blueprint can publish only through one route: a `review`
worker on PR open or synchronize events hands off to an `implement` worker on a
single label of the same PR. Both need writer-only actors, trigger scope and
the label tool. The compiler limits their tools:

| Tool | Reviewer | Writer |
|---|---|---|
| Read the PR, the issue, their artifacts and files. Search issues, comment, change labels and react to the PR. | Yes | Yes |
| Write PR artifacts and upload attachments | Yes | No |
| React to conversation or inline comments | No | Yes |
| `report_progress` | No | Yes |

The compiler checks this configuration. The workers check the event, scope,
verdicts and history at run time with
[one shared procedure](../examples/reference-factory/stages/pr.md). They find
the issue through the `Factory implementation` comment, because
[Copilot can replace the PR description](https://github.blog/changelog/2025-11-05-copilot-coding-agent-now-supports-pull-request-templates/).
The [implementation procedure](../examples/reference-factory/stages/implement.md)
puts `Factory issue: #N` and `Closes #N` in the draft body. Check the
[issue link](https://docs.github.com/en/issues/tracking-your-work-with-issues/using-issues/linking-a-pull-request-to-an-issue)
before merge. GitHub does not enforce the
[round limit](../examples/reference-factory/README.md#request-or-check-a-revision)
or guarantee a single writer.

### Filter Copilot PRs

Use `author:@copilot` in PR event filters, and check the `copilot/task-` branch
prefix in the worker. In our sandbox, two other filters failed:

- With `author:app/copilot-swe-agent`, a push to a Copilot PR started no run.
- With `head:copilot/task-` in the event filter, a push to a matching PR
  started no run. The same qualifier works in a search, so the scheduled
  observer uses it there.

### What the profile rejects

The profile rejects nested stages, inline Foreman sessions, runners, active
secrets, harness credentials, network policies, MCP server definitions,
webhooks, scorers and benchmarks. It resolves no shared Factory components, so
it also rejects `extends`, `params`, `agentDefaults`, `model: router:...`,
`imports/`, `routers/` and `@<alias>` override paths.

Do not use a transition list for parallel work. GitHub cannot guarantee an
automatic join, a suspended worker, a parent session or an atomic handoff.
Keep required reviews and CI checks in branch protection, because a prompt
cannot enforce human identity.

## Add hooks

Hooks run commands at fixed points in a Copilot session, such as before
each tool call, so they can enforce a rule that a prompt can only ask for.
List hook sources at the top level of `factory.yaml`.

```yaml
hooks:
  - format: copilot
    path: .github/factory/hooks
    repository: {owner: acme, name: payments}
```

`repository` must name the factory repository, and `path` is relative to
its root, without `..` segments or symbolic links. Each `*.json` file
directly in that directory uses the
[Copilot hook format](https://docs.github.com/en/copilot/reference/hooks-reference):
`version: 1` and a `hooks` object of event lists. A command entry needs a
nonblank `bash`, or a nonblank `command` without `bash`, because an explicit
`bash` wins on Linux; `type` defaults to `command`. An HTTP entry needs
`type: http` and an `https://` URL with a host. Commands run from the
repository root, so refer to scripts by their repository path, such as
`.github/factory/hooks/protect.sh`.

Use only events that Copilot cloud agent runs: `sessionStart`,
`sessionEnd`, `userPromptSubmitted`, `userPromptTransformed`, `preToolUse`,
`postToolUse`, `postToolUseFailure`, `agentStop`, `subagentStart`,
`subagentStop`, `errorOccurred` and `preCompact`. The profile also rejects
CLI-only fields such as `exec` and `args`, `disableAllHooks`, and fields
of the wrong type, because Copilot drops such an entry without an error.
It checks only that a `matcher` is a string: GitHub does not document the
regular expression dialect, so test each matcher in a Copilot session.

`gh factory plan` writes every entry into one file,
`.github/hooks/gh-factory.json` in the factory's Git repository, wherever
you run the command. Each event list holds the sources in their listed
order, and each source's files in name order. Copilot runs the entries of
one event list in that order. The generator owns only that file, replaces
it in one step and removes it when the factory declares no hooks. If
[another factory](operations.md#use-more-than-one-factory) provides the
skills and hooks, it leaves the file unchanged. Copilot
loads hooks only from the default branch, so a hook takes effect after you
merge the generated file.

Copilot cloud agent runs these hooks in every session in the repository,
not only in factory automations. Copilot CLI and other Copilot agents also
run them in local checkouts.

Copilot's failure handling differs from OFS for the sources it accepts,
which are not strict. A `preToolUse` command that crashes or exits with a
nonzero status denies the tool call, although OFS says an error in a
non-strict source does not by itself deny the action. A hook that times
out allows the call. Other events log a failure and continue.

The profile rejects hooks that Copilot cannot run as declared:

- `workerDefaults.hooks` and worker `hooks`, because a cloud agent session
  cannot limit hooks to one automation. An empty list is accepted.
- `strict: true`, because Copilot allows the action when a hook times out.
- `onAsk: fail_run`, because Copilot denies an unanswered request and
  continues the run.
- Other formats, such as `cursor`, and sources outside the factory
  repository or in `.github/hooks/` itself.

## Configure GitHub

Use `triggers[].provider`, `event` and `filter` for event selection.
All filter predicates must match. Put search queries, labels, paths,
comment filters and local upstream slugs in the filter. A failure trigger
accepts one to three upstream slugs in `automation_ids`. Dependencies on
automation IDs cannot form a cycle. Apply creates upstream automations first.

Use `provider: schedule`, `event: cron_fired` and `schedule.cron` for UTC.
The adapter supports hourly runs on the hour and daily or weekly runs at
quarter-hour intervals. Use `provider: github` and `event: manual` alone
for a manual automation.

Use only the following GitHub settings under `x-copilot`.

| Setting | Location and effect |
|---|---|
| `host` | Set the manifest's GitHub web hostname: `github.com` (default) or `TENANT.ghe.com`. |
| `type` | Select personal or shared ownership in the manifest. The default is personal. |
| `group` | Give the optional group name and description in the manifest. |
| `tools` | Set the allowed tools on worker defaults, a worker or an automation. The default list is empty. |
| `continuous_history` | Set history on the same levels as tools. The default is false. |
| `require_actor_write_permission` | Set the actor restriction on the manifest or any execution level. The default is true. |
| `write_scope` | Set the write scope at those levels or on a trigger. The default is trigger scope. |
| `allow_copilot_triggers` | Set this on a trigger. The default is false. |

Scheduled runs ignore trigger scope and actor restrictions.
Limit observer tools to read operations. Never store credentials in source files.

## Update the offline schemas

The [OFS source](https://github.com/warpdotdev/open-factory-spec/tree/131a6e04ef01c287967a0470a55a9cf48b05b907)
uses revision `131a6e04ef01c287967a0470a55a9cf48b05b907`, OFS 0.2.0.
Factories must declare `schemaVersion: "0.2.0"`, the only version the
compiler supports.
See [NOTICE](../internal/ofs/NOTICE) and [the license](../internal/ofs/schemas/LICENSE).

1. Check out the selected upstream revision. Compare `SPEC.md` with the previous revision.
2. Replace the JSON files in `internal/ofs/schemas/` with the upstream
   `schemas/*.json` files. Copy the upstream `LICENSE` into that directory.
3. Update the revision here and in `internal/ofs/NOTICE`. Review the changes
   to inheritance, references and execution rules. Keep adapter checks separate.
4. To update the GitHub trigger snapshot, run `python3 script/update_trigger_schema.py`.
   This step needs network access. Review the diff against the
   [GitHub REST contract](https://docs.github.com/en/rest/agent-automations/agent-automations).
5. Run the [offline checks](../README.md#develop-and-test). Review a fresh
   skills preview before you update the repository skills.
