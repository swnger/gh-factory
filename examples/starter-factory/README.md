# Use the starter factory

The factory takes an issue to a reviewed draft pull request (PR). It keeps
decisions on the issue and evidence about a commit on the PR. Each event
starts a separate session. A label requests work. It does not prove a run
started, and a completed run does not prove it published a result.

## Prepare the repository

**All seven shared automations start enabled in the template.** Deploying
them can cost money, including for the daily scan and unrelated Copilot PRs.
For a first deployment, set `enabled: false` in each `automation.md`. Test in
an isolated repository and set credit limits before enabling runs.

Check the target, model and reasoning level in [factory.yaml](factory.yaml).
Give workers the repository's offline build and test instructions. Review the
tools, actor restrictions and write scope in [automations/](automations/).
Keep both observers read-only. Scheduled runs ignore write scope. Protect the
default branch with required reviews and CI checks.

Ask a maintainer to create these labels in the target repository. Only
events from actors with write access qualify. GitHub ignores approval
labels added by Copilot.

| On | Label | Meaning |
|---|---|---|
| Issue | `factory:triage` | Investigate an existing issue. Opening a new issue already requests triage. |
| Issue | `factory:needs-spec` | Request planning. Triage can do this when authorized. |
| Issue | `factory:triage-input`, `factory:spec-input` | The named stage is waiting for a writer's answer. |
| Issue | `factory:ready` | A person with write access approves the latest proposal. |
| PR | `factory:autofix` | Check for a manual or automatic revision request. The label alone cannot authorize a push. |
| PR | `factory:autofix-1`, `factory:autofix-2` | Reserved automatic rounds. Never remove these. |
| PR | `factory:needs-human` | Review confirmed all rounds are spent and reported `CHANGES REQUESTED` or `NO BLOCKERS + FAIL`. A maintainer can clear the label after resolving the problem. |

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

Only the unnumbered `factory:autofix` starts a PR writer. To change the
automatic limit, edit the ordered markers in [stages/pr.md](stages/pr.md),
create the matching labels and update Review and Autofix together.

## Check the changes

Edit [workers/](workers/) and [stages/](stages/) for policy. Edit
[skills/](skills/) for reusable guidance. `init` also generates the
`factory-orchestration` skill from [the Foreman worker](workers/foreman/worker.md). Run these commands from
the repository root, adding the factory path if it differs from `.github/factory`:

```sh
gh factory plan --offline
gh factory validate
```

Read the exact settings and prompts in `.github/automations/` (or `rendered/`
in a custom factory). Commit generated files and `.github/skills/` with the
source so Copilot can discover the skills on the default branch.

Before deploying, run `gh factory validate --live` and `gh factory plan`.
Both read GitHub without changing it. Check model access separately. Review
the target, saved IDs and changes, including the map for `AGENTS.md`. Its
introduction and stage summaries come from `description` and `outputs` in
`factory.yaml`.

After an authorized `gh factory apply`, commit the updated map and
`.copilot-factory.lock.json`. Losing the IDs can create duplicates. The CLI
never commits or pushes. For a first deployment, check that all seven
automations are off on GitHub. Set credit limits and get approval from the
person paying for runs before enabling them and applying again.

### Upgrading an existing factory

Finish pending revisions. On open PRs, match past automatic pushes to
`Factory revision` reports and add the numbered labels in order. The
`remediate` ID now runs Autofix. `factory:revise` no longer starts work.

Review now verifies the change. If the lockfile lists `verify`, keep its
disabled definition to retain its data. Removing `automations/verify/`
plans a permanent deletion. Check the saved ID and get approval for the
deletion before confirming `apply`.

### If GitHub cannot verify authors

Test human and Copilot label events with a read-only listener in an isolated
repository. Check delivery, the review author's identity and the human
requester's write access. If you cannot verify a human request, do not allow
a manual override. If you cannot verify a review, use manual revisions only:

1. Set `review.to` to `end` under `blueprint.stages`. Remove
   `github/update_issue_labels` and the routing instructions from the
   Review automation. Keep both verdicts and hand off to a person.
2. Remove the automatic request paragraph from `stages/pr.md`. In `remediate`,
   set `allow_copilot_triggers: false`, require a verified manual request and
   remove the automatic route and reservation step. Keep the label cleanup.
3. If neither form of authority can be verified, also disable `remediate`.
   Regenerate, validate and read both prompts before applying.

## Process a change

1. Open an issue or ask the `factory-orchestration` skill to find or file it. Say whether planning
   is authorized. Workers show 👀 while handling a request when possible.
   Status checks and observers make no writes.
2. While an input label is present, a person with write access can answer in
   an issue comment. Only the waiting stage listens. Copilot replies do not
   resume it. After the label clears, request triage or planning again if needed.
3. Read the latest `Factory triage` bounded proposal or `Factory spec` and
   each included version or full text snapshot. A maintainer can narrow the
   scope in a comment before adding `factory:ready` once. For a different
   proposal, comment and request triage or planning again. Changed or
   unverifiable documents need a new proposal and approval.
4. Check the `Factory implementation` issue comment for the proposal link,
   PR URL, assigned branch and full head SHA. This is the handoff. The worker
   removes the approval label. Review and Autofix need no second approval.
5. Check `Factory review` on the draft. It covers the full diff from the
   merge base, even if the latest commit is empty. Match PR artifacts to the
   reviewed commit. **Only a person merges**, after checking `NO BLOCKERS`
   and `PASS` in one report for the current proposal, base and head, required
   CI and unresolved conversations. GitHub may require approval to run CI.

A comment can be the entire proposal. For larger decisions, Spec can use
separate issue artifacts for requirements (PRD), design options (RFC) and
lasting decisions (ADR). See the [templates](skills/technical-writing/reference/).
Spec updates PRDs and RFCs in place. A new decision gets a new ADR that
links to the old one. Implementation records choices settled by approval.

## Request or check a revision

For a manual change, wait until no writer or `factory:autofix` request is
active. Describe the change on the current PR as a person with write access,
then add `factory:autofix` if absent. Name any report findings you want fixed.
A verified human request takes priority regardless of who added the label.
It neither spends nor resets automatic rounds and can follow the last round.

Otherwise, Autofix needs a current, unhandled review requesting a fix for
confirmed in-scope defects. It must reproduce them and reserve an unused
round before pushing. The round stays spent even if the push fails. These
are worker instructions. GitHub does not enforce the limit or exclude
concurrent writers.

## Check publication

**Keep the PR in draft until the current commit has a review.** In the
sandbox, GitHub started Review after only three of five automatic pushes.
If no report covers the new head, run Review manually with the PR URL and
full head SHA. A report from the retired verifier cannot replace it.

| Symptom | What to check before retrying |
|---|---|
| Completed run, no draft | Read the issue, `Factory publication failed` comment and run summary. Check the remote branch for the pushed commit and search for an existing PR. A local commit alone proves nothing was published. |
| Missing issue link | Copilot can replace `Factory issue: #N` and `Closes #N` in the description. Use **Development** in the PR sidebar to link the issue. The PR workers still need the verified implementation comment, which can arrive after the open event. |
| Stuck `factory:autofix` | Match the remote head, request, numbered markers and `Factory revision` reports before clearing the request. Never toggle a label to retry. |
| Failed or delayed work | Check the observers' run summaries for the last confirmed action. The daily scan at 07:15 UTC covers at most 20 issues and 20 PRs. |
