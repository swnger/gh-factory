# Use the starter factory

Copilot proposes a change on an issue. **You approve the proposal and
decide whether to merge.** Each step runs in a fresh session, so the issue
holds the decision and the pull request holds the evidence for each commit.

```text
Issue → Triage → Proposal
                    ↓ factory:ready
                 Draft PR
                    ↓
                 Review ←── Autofix
                    │          ↑
                    ├─ defects ┘
                    ↓
                 You merge
```

[Labels](#create-the-labels) · [Approve](#process-a-change) ·
[Request a fix](#request-or-check-a-revision) · [Recover](#check-publication)

> **Before [deployment](https://github.com/swnger/gh-factory/blob/main/docs/deploy.md),
> set `enabled: false` in every automation.** All seven default to enabled.
> Paid runs include the daily Observer and reviews of Copilot PRs opened
> outside this workflow.

## Create the labels

Only events from people with write access count. GitHub ignores
`factory:ready` when Copilot adds it. Approval is attributed to the account
that adds the label, including when an agent acts for that account.

| On | Label | Meaning |
|---|---|---|
| Issue | `factory:triage` | Investigate an existing issue. A new issue already requests triage. |
| Issue | `factory:needs-spec` | Request planning. Triage can add it when the requester allowed planning. |
| Issue | `factory:triage-input`, `factory:spec-input` | The named stage waits for an answer from a writer. |
| Issue | `factory:ready` | A person with write access approves the latest proposal. |
| PR | `factory:autofix` | Check for a revision request from a person or from Review. The label alone does not authorize a push. |
| PR | `factory:autofix-1`, `factory:autofix-2` | Used automatic rounds. Never remove these. |
| PR | `factory:needs-human` | All rounds are used and Review still reports `CHANGES REQUESTED` or `NO BLOCKERS + FAIL`. Remove the label after you fix the problem. |

```sh
gh label create factory:triage
gh label create factory:triage-input
gh label create factory:needs-spec
gh label create factory:spec-input
gh label create factory:ready
gh label create factory:autofix
gh label create factory:autofix-1
gh label create factory:autofix-2
gh label create factory:needs-human
```

Only `factory:autofix` starts a writer. To change the number of automatic
rounds, edit the ordered markers in [stages/pr.md](stages/pr.md), create the
matching labels and update Review and Autofix together.

## Adapt it

| To change | Edit |
| --- | --- |
| Repository, model, stages and approvals | [factory.yaml](factory.yaml) |
| Role limits and offline build or test commands | [workers/](workers/) |
| Required outputs and handoffs | [stages/](stages/) |
| Triggers, tools, actor restrictions and write scope | [automations/](automations/) |
| Reusable guidance, such as how to write a PRD | [skills/](skills/) |

Keep both observers read-only. Scheduled runs ignore write scope.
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
3. Read the latest `Factory triage` proposal or `Factory spec`, and each
   document version or snapshot that it lists. A maintainer can narrow the
   scope in a comment, then add `factory:ready` once. For a different
   proposal, comment and request triage or planning again. A changed or
   unverifiable document needs a new proposal and approval.
4. Check the `Factory implementation` comment on the issue. It links the
   proposal, the PR, the branch and the full head SHA. This comment is the
   handoff. The worker removes the approval label. Review and Autofix need no
   second approval.
5. Check the `Factory review` report on the draft PR. It covers the full diff
   from the merge base. Match the PR artifacts to the reviewed commit.
   **Only a person merges**, after checking `NO BLOCKERS` and `PASS` in one
   report for the current proposal, base and head, the required CI and the
   open conversations. GitHub can require approval to run CI.

A comment can be the whole proposal. For larger decisions, Spec can write
issue artifacts for requirements (PRD), design options (RFC) and lasting
decisions (ADR). See the [templates](skills/technical-writing/reference/).
Spec updates PRDs and RFCs in place. A new decision gets a new ADR that
links to the old one.

## Request or check a revision

**From a person:** wait until no writer or `factory:autofix` request is
active. Describe the change on the current PR, then add `factory:autofix` if
it is absent. Name the report findings you want fixed. A request from a
person with write access works even after the last automatic round. It
neither uses nor resets a round.

**From Review:** Autofix needs a current, unhandled review that asks to fix
confirmed defects within the approved scope. Autofix reproduces them and
reserves an unused round before it pushes. The round stays used even if the
push fails.

These are instructions in the prompts. GitHub does not enforce the limit or
prevent two writers at the same time.

## Check publication

Labels request work. Check the run actually started and published a result
before you retry.

**Keep the PR in draft until the current commit has a review.** In our
tests, GitHub started Review after only three of five automatic pushes. If
no report covers the new head, run Review manually with the PR URL and the
full head SHA.

| Symptom | What to check before you retry |
|---|---|
| Finished run, no draft PR | Read the issue, any `Factory publication failed` comment and the run summary. Look for the pushed commit on the remote branch and for an existing PR. A local commit proves nothing. |
| PR not linked to the issue | Copilot can replace `Factory issue: #N` and `Closes #N` in the description. Link the issue under **Development** in the PR sidebar. The PR workers still need the `Factory implementation` comment, which can arrive after the PR opens. |
| `factory:autofix` stays on the PR | Compare the remote head, the request, the numbered labels and the `Factory revision` reports before you remove the request. Never remove and add a label to retry. |
| Work failed or stopped | Read the run summaries of the observers for the last confirmed action. The daily scan at 07:15 UTC covers at most 20 issues and 20 PRs. |

## Upgrade an existing factory

Finish pending revisions first. On open PRs, match past automatic pushes to
`Factory revision` reports and add the numbered labels in order. The
`remediate` automation now runs Autofix. `factory:revise` no longer starts
work.

Review now also verifies the change. If the lockfile lists `verify`, keep its
disabled definition to keep its data. Removing `automations/verify/` plans a
permanent deletion. Check the saved ID and get approval before you confirm
`apply`.

## If GitHub cannot verify authors

Test label events from people and from Copilot with a read-only automation in
a test repository. Check that events arrive, who wrote the review and whether
the person who asked has write access. If you cannot verify a person's
request, do not allow manual revisions. If you cannot verify a review, use
manual revisions only:

1. Set `review.to` to `end` under `blueprint.stages`. Remove
   `github/update_issue_labels` and the routing instructions from the Review
   automation. Keep both verdicts and hand off to a person.
2. Remove the paragraph about automatic requests from `stages/pr.md`. In
   `remediate`, set `allow_copilot_triggers: false`, require a verified manual
   request and remove the automatic route and the reservation step. Keep the
   label cleanup.
3. If you can verify neither, also disable `remediate`. Generate the files,
   validate them and read both prompts before you apply.
