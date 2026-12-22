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
---
Search for existing work. For a new issue, prepare a draft for a writer.
Report the issue link and next owner. Do not approve or merge.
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
Summarize the new issue in the run summary. Make no changes.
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

Put skills for every Copilot session in `skills/<name>/SKILL.md`, with a
matching `name`, a `description` and instructions. Other files in the
folder, such as scripts, belong to the skill. `gh factory plan`
copies each folder whole into `.github/skills/<name>/`. Copilot offers a
repository skill to every session, including code review, the CLI and
chat, and loads it only when its description fits the task. So a skill
never goes into a prompt and cannot carry a rule a worker must follow.

The profile rejects `workers/<worker>/skills/`, because Copilot cannot
limit a skill to one automation. Put a worker's rules in its worker file.

Use inline stage instructions or a relative file such as
`prompt: {file: stages/pr.md}`.
The final run prompt must contain 1 to 10,000 characters.

The compiler adds no text to a prompt. It joins the worker body, the
automation body and the stage procedure, in that order. Put the stage
name, the entry check, the gate question and the next step in the worker
file or the stage procedure. Write the session and evidence rules in each
worker file, worded for its role, so you can change and evaluate one
worker without touching the others. `inputs` and `outputs` are not part
of the session prompt. `gh factory plan` writes
each automation's settings and final prompt to `.github/automations/<slug>.md`
for review, and `apply --yes` refuses when a file is stale.

For a Blueprint, `plan` previews and `apply` writes the repository map in
the checkout's root `AGENTS.md`. It copies the authored `description` and
stage `outputs`, lists enabled automation events and draws the resolved
label routes. Dotted lines show possible PR events after publication.
GitHub still checks the event filters. The map grants no tools or approvals.
Keep one Blueprint per checkout. The CLI preserves instructions outside
the `<!-- gh-factory:begin -->` and `<!-- gh-factory:end -->` lines and
refuses ambiguous markers or a symlink. Commit the map for cloud sessions.

## Connect events to stages

See the [complete Blueprint](../examples/reference-factory/factory.yaml).
Use the Foreman for `blueprint.worker`. Assign each leaf stage to a
separate session. Give each stage an automation target, inputs, a procedure,
outputs and an exit. A revision loop needs a path to `end`.
Use `start.to` for intake. A stage can also have direct entry.

Use a single destination or an ordered list of `stage` and `when` pairs.
Write the same conditions, in the same order, in the stage procedure.
Tell the worker to follow the first match, and to stop and ask for
clarification if evidence is missing or no condition matches.
The compiler cannot prove that the prose matches the Blueprint.

A session can request another stage on the same item. Give the destination
one matching label trigger. Use one label and compatible query filters.
Permit Copilot events explicitly. The source needs `github/update_issue_labels`.
The compiler never grants a tool or increases write scope.
Name the label in the stage procedure. Validation fails when a stage prompt
omits a label that starts the stage or its next stage, omits a gate
question, or names the label of a stage it does not route to.

For approval, put a named gate on the stage that publishes the proposal.
Give the question and expected answer, and quote the question in the
stage procedure. Refer to a conditional gate by name
in the condition for the next stage. Use one destination label event that
requires write access and excludes Copilot. GitHub checks who adds the
label, so adding it is the approval of the latest proposal. A comment can
narrow it in any words. The next session checks that the requirements did
not change after the proposal and asks in a comment if they did. Manual
entry cannot replace that event.

The reference triage and spec sessions use `issue_comment` filtered by
`is:open label:"factory:triage-input"` or `is:open label:"factory:spec-input"`.
The worker sets its own waiting label before asking a question. GitHub
excludes Copilot replies and requires write access. Any matching comment
can start a billable session, so the worker checks that it answers the
pending question. Spec can use the issue comment alone or include several
issue artifacts in one proposal. Workers check each included version or full
text snapshot before acting. Implementation has the issue artifact write tool
to record an architecture decision after approval. The instruction to create
only that record does not lock the other documents.

Workers can signal activity with reactions on the triggering issue, PR or
request comment. Reactions have no role in routing or approval. Both observers
remain read-only.

For example, this valid OFS gate list requires two ordered pauses.

```yaml
gates:
  design: {prompt: "Approve the design?", outputs: APPROVED}
  release: {prompt: "Approve the release?", outputs: APPROVED}
```

The profile rejects this list. One label event cannot prove both responses.
Use separate stages with separate human events. The profile also rejects
nested execution, inline Foreman sessions and unsupported runtime settings.
These include runners, active secrets, harness credentials, network policies,
MCP server definitions, webhooks, scorers and benchmarks. The compiler
resolves no shared Factory components, so it rejects `extends`, `params`,
`agentDefaults`, `model: router:...`, `imports/`, `routers/` and
`@<alias>` override paths.

Do not use a transition list for parallel work. The reference reviewer
checks the diff and runs verification in one session, separate from the
writer. A human compares both verdicts and required CI for the current
commits and proposal. GitHub cannot guarantee an automatic join,
a suspended worker, a parent session or an atomic handoff. Keep required
reviews and branch protection in GitHub. A prompt cannot enforce human identity.

## Identify the issue for a PR

The reference factory uses `is:open author:@copilot` for PR open,
synchronize and revision label events. One `remediate` automation targets the
`implement` worker when a writer adds `factory:autofix`. It allows Copilot
events too. GitHub filters triggers. The worker chooses what to fix from
the PR, without looking up who added the label. A fresh, explicit request
from a verified human writer takes priority. Only that request can authorize
a manual push after the automatic limit. Otherwise, a current, unhandled
factory report must name the next unused round. The worker rechecks the
request and reserves `factory:autofix-1` or `factory:autofix-2` before pushing.
If the final review still finds blockers, it adds `factory:needs-human`.
These three labels record state only. GitHub does not enforce the limit.

The only automatic publication route in a Blueprint is an explicit same-PR
handoff from a `review` worker on open or synchronize to an `implement`
worker on a single PR label. Both need writer-only actors, trigger scope and
the label tool. Both may read the PR, issue, their artifacts and files,
search issues, post a comment, react to the PR and change labels. Only the
reviewer may write PR artifacts and use `upload_attachment` to add images and
videos to them. Only the writer may react to conversation
or inline comments and use `report_progress`.
The compiler checks configuration. The PR workers check the event, handoff,
scope, verdicts and history at run time. A completed run alone never requests a fix.

Use `author:@copilot` in PR event filters. In the sandbox, a push to a
Copilot PR started no run with `author:app/copilot-swe-agent`.

Check the branch in the worker. In the sandbox, a search with
`head:copilot/task-` found the PR. With this qualifier in the event
filter, a push to the same PR did not start the worker. The scheduled
observer uses this qualifier only for search.

Both PR automations use [one procedure](../examples/reference-factory/stages/pr.md).
They search issue comments for the exact PR URL and check the Copilot
author, branch, original commit and proposal. If the comment is late, an
open event permits two more reads, then the workers check the linked issue
for the handoff. Implementation already checked the proposal at the human
gate. Neither PR worker needs the original label event or a separate approval
comment. Both stop if they cannot verify the handoff or scope, or if a
maintainer withdrew approval. The PR description alone cannot authorize a push.

Review and verification cover the full PR diff from the merge base to
the recorded head. The last commit can be empty. Use the PR base and
head SHAs for the comparison. If local history is incomplete, check all
pages of the PR file list. Report missing evidence as `INCOMPLETE`.

The implementation worker still supplies the issue line required by
[RFC 0001](rfcs/0001-ofs-blueprints.md#5-reference-workflow) and a closing
reference. [Copilot can replace the PR description](https://github.blog/changelog/2025-11-05-copilot-coding-agent-now-supports-pull-request-templates/).
Check the [GitHub issue link](https://docs.github.com/en/issues/tracking-your-work-with-issues/using-issues/linking-a-pull-request-to-an-issue)
before merge. A description edit alone cannot start the checks.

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
