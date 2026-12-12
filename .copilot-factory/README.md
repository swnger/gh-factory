# The gh-factory reference factory

An issue holds the requirements and decision history. A draft PR holds the code
and evidence for one revision. Copilot sessions can end between stages. Start
in GitHub or use the [Foreman skill](../.github/skills/foreman/SKILL.md) from
a session with this repository selected.

## Follow one change

Suppose a developer asks, “Use the foreman skill to investigate why an empty
tool list inherits defaults. Preserve explicit empty lists. A plan is OK.”
This example describes a hypothetical defect.

1. Foreman searches for related work and opens one issue if needed. Opening
   a new issue directly follows the same path. Do not label it for triage too.
2. [Triage](automations/triage/automation.md) checks the source and tests.
   It can answer, identify a duplicate, request input, or recommend a change.
   After clarification, append the decision and add `factory:triage` once.
3. For complex work with planning permission, triage adds `factory:needs-spec`.
   [Spec](automations/spec/automation.md) records numbered checks and a plan.
   A bounded change can skip this stage. No stage approves its own result.
4. A maintainer comments “I approve <permalink to current plan or bounded result>”
   and adds `factory:ready`. [Implement](automations/implement/automation.md)
   opens one draft PR with the standalone line `Factory issue: #42` for issue 42.
   The maintainer removes the label after the run. A label alone is insufficient.
5. [Review](automations/review/automation.md) and [verify](automations/verify/automation.md)
   independently report on the same head when the PR opens or receives commits.
   Review examines the diff. Verification maps requirements to test evidence.
6. For a revision the maintainer posts the full head SHA and selected findings,
   then adds `factory:revise` to the PR. [Remediate](automations/remediate/automation.md)
   makes one push. The maintainer removes the label after the run. New commits
   invalidate older reports. A human checks both reports and required CI before merge.
7. [Observer](automations/observer/automation.md) watches triage, spec and
   implementation failures. It also scans daily at 07:15 UTC. [PR observer](automations/pr-observer/automation.md)
   watches review, verification and revision failures. Each failure trigger
   accepts at most three upstream IDs. Both observers only write run summaries.

## Before deployment

The eight shared definitions are enabled in source. Committing these files does
not install automations. Applying them can start billable work on eligible events,
including new issues from writers, and daily observer runs.

- Provision the four request labels in the target repository. Use `factory:triage`
  and `factory:needs-spec` on issues for planning, `factory:ready` on issues
  for implementation and `factory:revise` on PRs for revision. Preserve other labels.
- Validate the repository policy, model, tools and trigger filters before apply.
  The tool names follow [GitHub's automation reference](https://github.com/github/lever/blob/main/skills/automate-it/reference.md).
  Confirm actor data, branch pushes and draft creation with trigger scope in a
  pilot. A local validation cannot prove these operations will succeed.
- Use an isolated test repository for a live pilot. Update the manifest target,
  skill reference and implementation prompt together. Check existing automations
  and lockfile IDs before applying. An initial apply creates new IDs.
- The write-access filter and exclusion of Copilot events reduce accidental
  dispatch. They cannot prove human identity. Prompt checks are best effort.
  Keep required reviews and protected branch rules in GitHub. Do not enable
  unattended code publication if stronger authorization is required.
- These handoffs have no transaction or lock. On partial failure, inspect the
  issue, branches, PRs and runs before a human retries. Never assume a label
  proves a run started. For changed scope, pause active work and obtain a fresh
  decision. Never rely on removing a label to cancel an active session.

Run these checks at the repository root. Only the last one needs GitHub access.

```sh
go run . validate .copilot-factory
go test ./...
go run . validate --live .copilot-factory
```

## Acceptance checks for a pilot

| Scenario | Expected evidence |
|---|---|
| New issue from each of Teams and Slack | Skill loaded, one issue, one triage run. Test explicit and natural requests separately. |
| Repeat request or ask for status | Same link and no duplicate work. Status makes no writes. |
| Ambiguous issue | One question. An answer plus a triage label resumes investigation. |
| Spec requested with planning allowed | A plan comment, no PR before a maintainer decision. |
| Copilot adds an authorization label | No implementation or revision run. |
| Approved change and one revision | One draft, two pairs of reports with distinct SHAs. No autonomous merge. |
| Failed run or inaccessible evidence | Observer records the last known state or an evidence gap. No automatic retry. |

## Handoff for the generator

Use this directory as input and the [capability reference](../.github/skills/foreman/factory-capabilities.md)
as the expected meaning of the output. Both are hand-authored today. Generate
facts from resolved definitions. Keep [routing policy](../.github/skills/foreman/routing.md)
under human control. The reusable skill refers to both. Do not infer business
policy from display names or free text. Keep the smaller repo-triage example
as a second fixture because it excludes Copilot intake. Test for drift in both.
