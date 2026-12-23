# Write a Copilot automation

Three files define a factory that summarizes new issues. The automation can
read the issue and report in the run summary. It has no tool to post a comment.
You can inspect the entire result offline, without installing the starter.

[Defaults](#set-execution-defaults) · [GitHub](#configure-github) ·
[Stages](#connect-events-to-stages) · [Hooks](#add-hooks) · [Limits](#what-the-profile-rejects)

## Define a factory

In a clean Git checkout with the [extension installed](../README.md#try-it-offline),
create the source directories. All paths below are relative to the repository root.

```sh
mkdir -p .github/factory/workers/lead
mkdir -p .github/factory/automations/intake
```

**`.github/factory/factory.yaml`** selects one repository and the model
defaults. Replace `acme/payments` with your target. An empty model lets
GitHub choose. For Enterprise Cloud with data residency, also set
[`x-copilot.host`](operations.md#choose-a-github-host).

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

**`.github/factory/workers/lead/worker.md`** defines the task. Exactly one
worker must have the `foreman` role. It handles automations without an
explicit target.

```markdown
---
workerRole: foreman
description: Summarizes new issues and finds related work. Use for issue intake.
---
Summarize the request and its success criteria. Link related work when
available. Identify the next decision and who can make it. Make no changes.
```

**`.github/factory/automations/intake/automation.md`** binds the worker to
an event and grants one tool. The folder name `intake` is the local slug.
Keep the automation disabled for the first deployment.

```markdown
---
displayName: Issue intake
enabled: false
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

From the repository root, compile and check the result:

```sh
gh factory plan --offline
gh factory validate
cat .github/automations/intake.md
```

Expect one disabled, personal automation with the `issue_opened` trigger,
`github/issue_read` and both instructions in order. To try a different
prompt, edit the worker, rerun the commands and compare the generated text.
See [First deployment](deploy.md) before enabling paid runs.

## Configuration reference

The compiler accepts [Open Factory Spec](https://github.com/warpdotdev/open-factory-spec/tree/131a6e04ef01c287967a0470a55a9cf48b05b907)
version `0.2.0` only. Use regular UTF-8 files inside the factory, no symlinks,
and one YAML mapping with unique keys per file or frontmatter block.

## Set execution defaults

Settings flow from `workerDefaults` to `worker.md` to `automation.md` for
worker targets. Choose either `workerDefaults.model` or `workerDefaults.harness`.

| Value | Effect |
| --- | --- |
| Omitted setting, null model or null harness type | Inherit the previous value. |
| `harness.model: ""` | Let GitHub choose. |
| Empty or null `harness.reasoningLevel` | Clear inherited effort. |
| `harness.auth: null` | Clear inherited credentials. |
| List or map | Replace the previous value. Use `[]` or `{}` to clear it. |
| `requiredRepos` on an automation | Add to the worker's requirements. Every reference must match the declared repository. |

GitHub receives the resolved effort as `reasoning_effort`.
A stage target selects its worker through `blueprint.stages`. Do not add
`worker`, `model`, `harness`, `runner`, `secrets`, `mcpServers` or
`requiredRepos` to a stage automation.

## Write prompts and skills

**Worker body → automation body → stage procedure.** The compiler adds no
instructions. The combined prompt must contain 1 to 10,000 characters.
`inputs` and `outputs` stay out of the prompt. Define the procedure inline
or by relative path, for example `prompt: {file: stages/implement.md}`.
OFS allows stages to share a file. The starter uses one file per stage so
you can read each handoff from the perspective of the worker making it.

Give each worker its goal, its limits and the evidence that shows success.
Leave the approach to the model. Put shared limits in the worker and the
handoff rules in the stage or automation that needs them. Review the
[generated files](operations.md#manage-generated-files) before deployment.

Put skills in `skills/<name>/SKILL.md`, with a matching `name`, a
`description` and instructions. Other files in the folder, such as scripts,
belong to the skill. `gh factory plan` copies each folder to
`.github/skills/<name>/`. Copilot offers these skills to every session in the
repository, including code review, the CLI and chat, and loads one only when
its description fits the task. A skill therefore cannot carry a rule that a
worker must follow. The profile rejects `workers/<worker>/skills/`, because
Copilot cannot limit a skill to one automation.

### The Blueprint map

For a Blueprint, `apply` writes a map of the factory to the checkout's root
`AGENTS.md`, and `plan` previews it. The map copies the `description` and the
stage `outputs`, lists the enabled events and draws declared stage transitions.
Dotted lines show possible PR events after publication. Neither proves a
handoff works. The map grants no tools or approvals. Keep one Blueprint per
checkout. The CLI changes only the text
between the `<!-- gh-factory:begin -->` and `<!-- gh-factory:end -->` lines
and refuses ambiguous markers or a symbolic link.

## Connect events to stages

The [starter factory](../examples/starter-factory/factory.yaml) is a
complete Blueprint. Each automation starts an independent session. Blueprint
transitions do not start sessions: configure the automations and handoffs you
need. `validate`, `plan` and `apply` warn about missing stages or automations,
disabled destinations, empty procedures and routes with no declared path to
`end`.

Use a single destination or an ordered list of `stage` and `when` pairs.
The compiler does not execute transition conditions or check prompt wording.

### Request the next stage

For a label handoff, give the sender a label tool and configure the receiver
to listen for that label from that actor. Tell the receiver where to find
the prior decision. The compiler never grants a tool or widens write scope.

### Ask for approval

OFS gates describe intent; Copilot automations do not enforce them. Configure
and verify approval separately.
The starter factory uses a label event restricted to writers and excluding
Copilot, and asks the next session to verify the proposal and its versions.
Keep required reviews and CI checks in GitHub branch protection.

### Ask a question

The starter's triage and spec sessions set a waiting label, then ask. An
`issue_comment` trigger with the filter `is:open label:"factory:triage-input"`
or `is:open label:"factory:spec-input"` starts the next session. GitHub
excludes Copilot replies and requires write access. Any comment that matches
can start a billable session, so the worker checks that it answers the
question.

### Publish to an existing PR

The starter gives Implementation two alternatives: `issue_labeled` with
`factory:ready` excludes Copilot, while `pull_request_labeled` with
`factory:revise` allows it. Review listens for `automation_completed` with
`filter.automation_ids: [implement]` and allows Copilot. The CLI resolves
the local slug to the saved GitHub ID. A human can also add `factory:review`
to the PR. Neither opening a PR nor pushing a commit starts Review.

Each trigger inherits `write_scope: trigger` and requires write access.
`allow_copilot_triggers` belongs under the individual trigger's `x-copilot`.
Implementation distinguishes an issue from a PR and checks the current
request on GitHub. It does not need the event to name the label in the prompt.
Tools apply to the entire automation. Only the prompt restricts draft
creation and issue artifact writes to the initial implementation.

| Tool | Reviewer | Writer |
|---|---|---|
| Read the PR, the issue, their artifacts and files. Search issues and PRs, comment, change labels and react to the PR. | Yes | Yes |
| Write PR artifacts and upload attachments | Yes | No |
| React to conversation or inline comments | No | Yes |
| `report_progress`, `create_pull_request` and issue artifact writes | No | Yes |

[Implementation](../examples/starter-factory/stages/implement.md) and
[Review](../examples/starter-factory/stages/review.md) use an issue comment
to link the approval, PR and commit because [Copilot can replace
the PR description](https://github.blog/changelog/2025-11-05-copilot-coding-agent-now-supports-pull-request-templates/).
See the starter for [issue linking](../examples/starter-factory/README.md#check-publication)
and [revision limits](../examples/starter-factory/README.md#request-or-check-a-revision).

### Filter Copilot PRs

Use `author:@copilot` in PR event filters. Check the `copilot/task-` branch
prefix in the worker. Neither `author:app/copilot-swe-agent` nor
`head:copilot/task-` triggered runs on matching pushes in tests. The latter
works in searches, where the scheduled observer uses it.

## What the profile rejects

- Execution settings: runners, active secrets, harness credentials, network
  policies, MCP server definitions, webhooks, scorers and benchmarks.
- Shared components: `extends`, `params`, `agentDefaults`, `model: router:...`,
  `imports/`, `routers/` and `@<alias>` override paths.

Do not use a transition list for parallel work. GitHub cannot guarantee an
automatic join, a suspended worker, a parent session or an atomic handoff.
Keep required reviews and CI checks in branch protection, because a prompt
cannot enforce human identity.

## Add hooks

**Hooks affect every Copilot cloud agent session in the repository.**
Copilot CLI and other agents also run them in local checkouts. To run a
command before each tool call, for example, declare the hook source at the
top level of `factory.yaml`:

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

### Hook failures

A crash or nonzero exit in `preToolUse` denies the call, unlike a non-strict
OFS hook error. **A timeout allows the call.** Other events log failures and
continue.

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

### Supported `x-copilot` settings

In `factory.yaml`, set `host` (`github.com` by default or `TENANT.ghe.com`),
`type` (`personal` by default or `shared`) and an optional `group` name and
description. [Group management](operations.md#use-automation-groups) is off by default.

In worker defaults, a worker or an automation:

- `tools` starts empty. List only the tools this task needs.
- `continuous_history` defaults to `false`.
- `require_actor_write_permission` defaults to `true`. You can also set it
  on the manifest.
- `write_scope` defaults to `trigger`. You can also set it on the manifest
  or an individual trigger.

Only triggers accept `allow_copilot_triggers`. It defaults to `false`.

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
