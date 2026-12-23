# Use the starter factory

The starter factory takes an issue to a reviewed draft pull request (PR).
It is one example. Change it to fit your team, or keep only the stages you
need.

Each event starts a separate Copilot session that remembers nothing. The
sessions keep decisions on the issue and evidence about a commit on the PR.
A label requests work. It does not prove that a run started, and a finished
run does not prove that it published a result.

| Folder | What it decides |
| --- | --- |
| [workers/](workers/) | The goal and limits of each role, such as Triage or Review |
| [stages/](stages/) | What each stage must produce and how it hands off |
| [automations/](automations/) | When each automation runs and which tools it can use |
| [skills/](skills/) | Reusable guidance, such as how to write a PRD |
| [factory.yaml](factory.yaml) | The repository, the model, the stages and the approvals |

To deploy it, follow
[Go live](https://github.com/swnger/gh-factory#go-live).
**All seven automations start enabled in this template, and each run costs
money.** This includes the daily Observer and the reviews of Copilot PRs
that the factory did not create. Set `enabled: false` for the first
deployment.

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

- Give the workers your offline build and test commands.
- Check the tools, actor restrictions and write scope in each
  `automation.md`. Keep both observers read-only, because scheduled runs
  ignore the write scope.
- `init` generates the `factory-orchestration` skill from
  [the Foreman worker](workers/foreman/worker.md). Change the worker, not the
  skill.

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
