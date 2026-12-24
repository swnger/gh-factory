# Use the starter factory

Copilot proposes a change on an issue. **You approve the proposal and
decide whether to merge.** Each step runs in a fresh session, so the issue
holds the decision and the pull request holds the evidence for each commit.

| Automation | What starts it | Result |
|---|---|---|
| Triage | New issue, triage request or answer | Answer, proposed change or request for Spec |
| Spec | Planning request or answer | Proposal for a maintainer to approve |
| Implementation | `factory:ready` on an issue or `factory:revise` on a PR | One draft or a correction on the existing branch |
| Review | Implementation completes successfully or a person adds `factory:review` | Independent review and tests, then a correction request or a handoff to a person |

[Labels](#create-the-labels) · [Approve](#process-a-change) ·
[Request a fix](#request-or-check-a-revision) · [Recover](#check-publication)

> **Before [deployment](https://github.com/swnger/gh-factory/blob/main/docs/deploy.md),
> set `enabled: false` in all four automations.** Both optional observers
> already default to disabled. Existing deployment? [Upgrade in place](#upgrade-an-existing-factory)
> to keep the automation IDs and history.

## Create the labels

GitHub requires write access and excludes Copilot from `factory:ready` and
`factory:review` events. Approval belongs to the account that adds the label,
including when an agent acts for that account. **Even a momentary label
addition can start a paid run.** Never replace the label set or toggle labels
to retry.

| On | Label | Meaning |
|---|---|---|
| Issue | `factory:triage` | Investigate an existing issue. A new issue already requests triage. |
| Issue | `factory:needs-spec` | Request planning. Triage can add it when the requester allowed planning. |
| Issue | `factory:triage-input`, `factory:spec-input` | The named stage waits for an answer from a writer. |
| Issue | `factory:ready` | A person with write access approves the latest proposal. |
| PR | `factory:review` | A person requests review of the current factory PR after manual changes or a missed handoff. |
| PR | `factory:revise` | Implementation checks for a correction request from a person or from Review. The label alone does not authorize a push. |
| PR | `factory:revision-1`, `factory:revision-2` | Automatic revisions already used. Keep these labels on the PR. |
| PR | `factory:needs-human` | Blockers or failed checks remain after both rounds. Remove the label after you fix the problem. |

```sh
gh label create factory:triage
gh label create factory:triage-input
gh label create factory:needs-spec
gh label create factory:spec-input
gh label create factory:ready
gh label create factory:review
gh label create factory:revise
gh label create factory:revision-1
gh label create factory:revision-2
gh label create factory:needs-human
```

The numbered labels count used rounds. They never start work.
[Review](stages/review.md) requests a round. [Implementation](stages/implement.md)
reserves it just before pushing.

## Adapt it

| To change | Edit |
| --- | --- |
| Repository, model, stages and approvals | [factory.yaml](factory.yaml) |
| Role limits and offline build or test commands | [workers/](workers/) |
| Required outputs and handoffs | [stages/](stages/) |
| Triggers, tools, actor restrictions and write scope | [automations/](automations/) |
| Reusable guidance, such as how to write a PRD | [skills/](skills/) |

The optional read-only Observer watches Triage, Spec and Implementation
failures and scans up to 20 issues and 20 PRs daily at 07:15 UTC. The second
observer watches Review failures. Scheduled runs ignore write scope.
To change the generated `factory-orchestration` skill, edit
[the Foreman worker](workers/foreman/worker.md).

After each change, run `gh factory plan --offline` and `gh factory validate`
from the repository root. Add the factory folder if it is not
`.github/factory`. Read the exact prompts in `.github/automations/`, or in
`rendered/` for a factory in another folder.

## Process a change

1. Open an issue, or ask Copilot to find or file it with the
   `factory-orchestration` skill. Say whether planning is allowed. Workers
   show 👀 while they handle a request, when they can. Status checks and
   observers write nothing.
2. While an input label is present, a person with write access can answer in
   an issue comment. Only the waiting stage listens. Replies from Copilot do
   not resume it. After the label is gone, request triage or planning again
   if needed.
3. Read the latest proposal on the issue and each document version or
   snapshot it includes. A maintainer can narrow the
   scope in a comment, then add `factory:ready` once. For a different
   proposal, comment and request triage or planning again. A changed or
   unverifiable document needs a new proposal and approval.
4. Look for the issue comment linking the approved scope, draft PR and
   published commit. Implementation removes the approval label. Review and
   in-scope corrections need no second approval.
5. **Only a person merges.** Check that one independent review covers the
   approved proposal and current base and head commits. It should explain
   why no blockers remain and show that verification passed. Check required
   CI and open conversations separately. GitHub can require approval to run CI.

A comment can be the whole proposal. For larger decisions, Spec can write
issue artifacts for requirements (PRD), design options (RFC) and lasting
decisions (ADR). See the [templates](skills/technical-writing/reference/).
Spec updates PRDs and RFCs in place. A new decision gets a new ADR that
links to the old one.

## Request or check a revision

**From a person:** wait until no writer or `factory:revise` request is
active. Describe the change on the current PR, then add `factory:revise` if
it is absent. Name the report findings you want fixed. A request from a
person with write access works even after the last automatic round. It
neither uses nor resets a round.

**From Review:** a current report can request a fix and name the next round.
Review adds `factory:revise` after verifying the report.
Implementation reproduces the in-scope defects and reserves a round before
pushing. A failed push still spends the round. The PR comment links the
request to the published commit and gives the test results.
After two automatic rounds, remaining blockers or failed verification go to
a person. Recurring defects and uncertain evidence also need a person.

These are instructions in the prompts. GitHub does not enforce the limit or
prevent two writers at the same time.

## Check publication

Labels request work. Check the run actually started and published a result
before you retry.

**Opening a PR or pushing a commit does not start Review.** A successful
Implementation run can start a paid Review even when it published nothing.
Review follows the upstream run to its issue or PR comment and checks the
published head against GitHub. Without a unique match to that run, or when
the head has moved, it reports the gap in its run summary and writes nothing.
It skips an existing report for the same PR, proposal, base and head.

**Keep the PR in draft until the current commit has a review.** After a
manual push, changed base, incomplete report or missed completion, check for
partial writes and active sessions first. A person with write access can add
`factory:review` once to the open Copilot PR. Review still needs the original
issue handoff. It removes the label after confirming coverage. Duplicate
checks cannot prevent two concurrent sessions from racing.

| Symptom | What to check before you retry |
|---|---|
| Finished run, no draft PR | Read the run summary. Look for the pushed commit on the remote branch and for an existing PR. A local commit proves nothing. |
| PR not linked to the issue | Copilot can replace `Closes #N` in the description. Link the issue under **Development** in the PR sidebar. The workers still need the issue comment linking approval to the PR and commit. |
| `factory:revise` or `factory:review` stays on the PR | Compare the remote head, requests, markers and reports before clearing a handled label. Reconcile any unmatched reservation with a maintainer. |
| Work failed or stopped | Check the last confirmed write in the run summary and any enabled observer reports. |

## Upgrade an existing factory

**Keep the lockfile and every managed automation folder.** Dropping a
folder while its ID is saved plans permanent deletion of the automation and
its data. Do not run `init` over a deployment, forget IDs or reuse the old
Autofix ID for Implementation.

1. Pause deployments and new requests. Finish pending work, disable the old
   automations and confirm no writer is active. Save the current source and
   `.copilot-factory.lock.json`. Resolve pending `factory:autofix` requests.
   **Rename existing round labels in place** so PRs keep their used rounds:

   ```sh
   gh label edit factory:autofix-1 --name factory:revision-1
   gh label edit factory:autofix-2 --name factory:revision-2
   ```

   If both names exist for a round, reconcile the affected PRs against their
   revision reports before proceeding. Verify that every used round still
   counts and keep all `factory:needs-human` labels. Create any missing
   [labels](#create-the-labels) without applying request labels to PRs.
2. Merge the starter changes into your source, preserving repository settings,
   local policies, ownership type and slugs. Keep everything disabled. Update
   both observer definitions if managed. Remove references to retired stages
   and upstreams. For a saved `remediate` ID, replace the contents of
   `automations/remediate/automation.md` with this disabled definition.
   Keep the `observer` worker. For a saved `verify` ID, use the same pattern
   in its own folder with its original display name.

```markdown
---
displayName: Factory / Autofix
worker: observer
enabled: false
triggers: [{provider: github, event: manual}]
x-copilot: {tools: []}
---
Retired. Report this status only.
```

3. Run `gh factory plan --offline` and `gh factory validate`. These check
   local files only. Before deployment, run `gh factory plan` against GitHub.
   **Require zero deletions and no creates for existing automations.** Stop
   and restore missing definitions or IDs if the plan differs. Check that
   Review watches `implement` instead of PR opens and pushes, and that the
   old writer has no automatic triggers. Apply the disabled changes only
   after approval.
4. Check the saved IDs against your backup. Keep the retired definitions
   disabled in source. Review credit limits, then enable the four core
   automations together with approval. Plan and apply again, and commit the
   updated source, generated files and lockfile.

## If GitHub cannot verify authors

Keep any route whose authority you cannot verify disabled. To keep approved
issue work without PR corrections, remove only Implementation's PR trigger,
set `review.to` to `end` and have Review report its findings to a person
without requesting revisions. Regenerate and check both prompts before use.
