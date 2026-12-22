# Use the reference factory

Keep requirements and decisions on the issue. Keep code and test evidence on
the pull request (PR). The factory starts a separate session for each event.
A label requests work. It gives no proof that a session started.

## Prepare the repository

1. Check the repository, model and reasoning level in `factory.yaml`.
2. Read the procedures in `stages/`. Give the workers access to the build
   and test instructions for your repository.
3. Check each tool list in `automations/`. Check the actor and write restrictions.
   Keep the observers read-only. Scheduled runs ignore the write scope.
4. Ask a maintainer to create the labels in the table. Use the Labels
   page in GitHub or run the commands below in the target repository.
5. Protect the default branch. Require reviews and CI checks. Confirm that
   the maintainers can verify the identity of each person who gives approval.

| Label | Item | What it means |
|---|---|---|
| `factory:triage` | Existing issue | A writer or an authorized Copilot session can request another investigation. |
| `factory:triage-input` | Issue | Triage sets this while waiting for a writer's answer. |
| `factory:needs-spec` | Issue | A writer or an authorized Copilot session can request a plan. |
| `factory:spec-input` | Issue | Spec sets this while waiting for a writer's answer. |
| `factory:ready` | Issue | A writer approves the latest proposal. Copilot events are excluded. |
| `factory:autofix` | PR | A writer or Copilot starts the check. A fresh request from a verified human writer takes priority over the factory report, regardless of who adds the label. |
| `factory:autofix-1`, `factory:autofix-2` | PR | Autofix reserves one round before each automatic push. Keep these labels on the PR. |
| `factory:needs-human` | PR | Review asks a maintainer to resolve what remains after the last round. |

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

To change the limit, edit the ordered marker list in `stages/pr.md` and
create the corresponding labels. Regenerate and apply both prompts together.
Only `factory:autofix` triggers the writer. The numbered labels and
`factory:needs-human` start no sessions.

## Check the changes

Run the commands from the repository root. If you selected a different
factory directory, give that directory to each command.

`init` installs `foreman`, `github-issue-artifacts`, `github-pr-artifacts`,
`github-reactions` and `technical-writing` in `.github/skills/`. Edit their sources in
`workers/foreman/` and `skills/`.
After customization, rebuild the prompts and skills and commit both with
the factory so Copilot can discover the skills in the repository.

```sh
gh factory validate
gh factory build
gh factory build --check
gh factory validate --live
gh factory plan
```

Read the diff of `prompts/` to see what each session reads. Apply refuses
when those files differ from the source.
The last two commands read GitHub data. Check model access separately.
Test the workflow in an isolated repository before deployment.
Review the plan and all existing automation IDs before you authorize a write.
Seven shared automations are enabled, including an automatic writer. Events
and the daily scan can cause charges. No native review ruleset or Actions
workflow is needed to route requests.

`plan` previews the factory map and communication rules in the repository's
root `AGENTS.md`. Edit the introduction and communication rules in `factory.yaml`
under `description` and each stage's summary under `outputs`.
The CLI derives the rest from enabled automations. `apply` updates only the
marked section locally and reconciles GitHub. Review and commit `AGENTS.md`
with the lockfile. Neither command commits or pushes.

For upgrades, finish pending revisions first and create any missing labels.
On open PRs, match past automatic pushes to their `Factory revision` reports
and add the corresponding numbered labels in order before enabling Autofix.
The existing `remediate` ID becomes **Factory / Autofix**. The old
`factory:revise` label no longer starts work.

**Review now handles verification.** If your lockfile still lists `verify`,
`plan` and `apply` stop when its local definition is missing. To keep the
old automation, retain its disabled definition. To remove it, first confirm
the repository and saved ID and get approval to delete the automation and
its data. Then run `gh factory delete verify --yes` for the default factory
or `gh factory delete verify DIR --yes` for a custom directory. Remove any
remaining `automations/verify/` directory and rebuild before you apply again.
Commit the updated lockfile with the factory.

Before enabling writes, test both sources of the same label with a read-only
listener in an isolated repository. Check delivery and whether GitHub exposes
the report author and the human request author's write access. The worker
does not need the labeler's identity. The label alone never authorizes a push.

If the report cannot be verified, use manual revisions only: end `review`
with `to: end`, remove its label tool and routing instructions, and set
`allow_copilot_triggers: false` on `remediate`. Regenerate prompts and check
the plan. If human authority cannot be verified, manual overrides are
unavailable. Do not relax the automatic limit.

## Read a request

Workers use simplified technical English in issue and PR comments, reviews,
replies, run summaries and documents. Workers show 👀 on the request while
they work and remove it when they stop, if they can tell it belongs to them.
Look for results, questions and blockers in the comments. The observers and
Foreman status checks make no writes.

Spec chooses the documents that help people make or remember a decision.
Each document lives in a separate issue artifact. A small fix may need none.
Workers can adapt the [Markdown templates](skills/technical-writing/reference/)
by adding, combining or omitting sections. Triage, Spec and Review can upload
images and videos to include in their artifacts.

- A Problem Requirements Document (PRD) describes the problem, who has it
  and how to tell if the change works.
- A Request for Comment (RFC) compares options and recommends a design.
- An Architecture Decision Record (ADR) explains a lasting choice. Spec
  records decisions a maintainer already made. If approval settles a choice
  that Spec flagged, Implementation records it after approval. A new decision
  gets a new record that links to the old one.

## Process a change

1. Open one issue. You can also ask the Foreman to find or record the work.
   Do not add a triage label to a new issue.
2. Read the triage result. While an input label is present, a writer can
   answer on the issue. For example: “Write for first-time contributors.
   Keep it to two sentences.” No command or label change is needed. Only
   the waiting stage listens. Copilot comments do not resume it.
3. Authorize planning if a decision needs more work. Spec updates each
   proposal in place. The approval comment lists the documents it includes.
   When GitHub omits a document's version history, Spec includes its full
   text in a collapsed snapshot in that comment.
4. Read the proposal and any included versions. A maintainer adds
   `factory:ready` once to approve them together. A comment before approval
   can narrow the scope. To revise a proposal after the input label clears,
   comment and request triage or planning again. If an approved document
   changes or the worker cannot verify it,
   the worker asks for a new decision instead of implementing.
5. Read the `Factory implementation` comment on the issue. Check the PR
   link, branch, full head SHA and the proposal it implements. The PR
   event starts one independent review, even on a draft.
6. Read both verdicts in `Factory review`. Check linked PR artifacts against
   the reviewed head commit. For confirmed in-scope defects,
   the reviewer adds `factory:autofix`. The implementation worker first checks
   for a verified human request on the current head and follows only that
   request if present. Otherwise it needs a current, unhandled factory report
   and an unused round. Check for a fresh review after each fix. In the
   sandbox, GitHub started Review after three of five automatic pushes.
   If no report covers the new head, run Review manually. Give the PR URL
   and the full head SHA as context. Keep the PR in draft until a report
   covers that commit. If the final review still finds blockers, it adds `factory:needs-human` and explains
   what remains. A maintainer can clear that label after resolving the issue.
   To request a manual revision, wait until no writer is active and the
   `factory:autofix` label is absent. Describe the change on the PR, then add
   the label if still absent. This works after the automatic limit and does not
   reset it. Ask explicitly if you want the worker to fix report findings.
   Only a person merges, after checking `NO BLOCKERS` and `PASS` for the
   current proposal, base and head, required CI and unresolved conversations.
7. Read both observers' run summaries for failures. At 07:15 UTC, the issue
   observer checks for delays and unresolved `Factory publication failed`
   comments. After a partial write, check the last confirmed result before
   a manual retry.
   If `factory:autofix` is stuck, reconcile the remote head and `Factory revision`
   comment before removing it. A reserved round stays spent even if the push
   fails. Never remove numbered labels or toggle the request label to retry.

## Check publication

GitHub assigns a branch to each implementation task. Keep the worker on
that branch. For a documentation change, check the approved text without
adding test files.

The worker calls `report_progress` to commit and push the change.
It checks the remote commit before it opens the draft PR. After it opens
the PR, it verifies the PR and the issue comment. It gives the final
summary as text without another call to `report_progress`.

The worker puts `Factory issue: #N` and `Closes #N` in the draft description.
It replaces N with the issue number. The second line links the issue to a
PR that targets the default branch. GitHub closes the issue on merge.
Copilot can replace the description. To keep the link after an edit, use
**Development** in the PR sidebar to link the issue directly.

The PR triggers use `is:open author:@copilot`. Other Copilot PRs can
start a billable run. Before a write, each worker checks the repository,
the `copilot/task-` branch prefix and the issue comment.

The reviewer checks the full diff from the merge base even if the last commit
is empty. A report from the retired verifier cannot replace either verdict.
The round limit and evidence checks are worker instructions. GitHub does
not enforce them as merge requirements or guarantee exactly one writer.

Review and revision find the issue through the implementation comment.
An open event can arrive before the comment, so the workers check again
after a short wait, then fall back to the issue that GitHub links to the
PR to locate the handoff. Implementation removes `factory:ready` after it
publishes the handoff. You do not need to confirm approval again. Review
and Autofix check the handoff against the proposal, documents and commits.
If they cannot verify the scope or handoff, or you withdraw approval, they
stop and explain why in one PR comment.

A completed run can lack a draft PR. If the PR is missing, read the issue
comments and the run summary. Check the remote branch for the commit.
A local commit gives no proof of a push. Search for an existing PR before
you request more work. The daily scan covers at most 20 issues and 20 PRs.
