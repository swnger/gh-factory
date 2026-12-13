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
4. Ask a maintainer to create the four labels in the table. Use the Labels
   page in GitHub or run the commands below in the target repository.
5. Protect the default branch. Require reviews and CI checks. Confirm that
   the maintainers can verify the identity of each person who gives approval.

| Label | Item | Who can request the action |
|---|---|---|
| `factory:triage` | Existing issue | A writer or an authorized Copilot session can request another investigation. |
| `factory:needs-spec` | Issue | A writer or an authorized Copilot session can request a plan. |
| `factory:ready` | Issue | A writer approves the latest proposal by adding the label. Copilot cannot add it. |
| `factory:revise` | PR | A writer asks for changes in PR comments or a review, then adds the label. Copilot cannot add it. |

```sh
gh label create factory:triage
gh label create factory:needs-spec
gh label create factory:ready
gh label create factory:revise
```

## Check the changes

Run the commands from the repository root. If you selected a different
factory directory, give that directory to each command.

```sh
gh factory validate
gh factory generate prompts
gh factory generate skills --output-dir preview/skills
gh factory generate skills
gh factory generate skills --check
gh factory validate --live
gh factory plan
```

Read the diff of `prompts/` to see what each session reads. Apply refuses
when those files differ from the source. Review the preview before you
generate the repository skills.
The last two commands read GitHub data. Check model access separately.
Test the workflow in an isolated repository before deployment.
Review the plan and all existing automation IDs before you authorize a write.
The eight shared automations are enabled in the source files.
If you apply them, events and the daily scan can cause charges.

## Process a change

1. Open one issue. You can also ask the Foreman to find or record the work.
   Do not add a triage label to a new issue.
2. Read the triage result. Answer questions on the issue. Use the triage
   label once for a new investigation.
3. Authorize planning for a complex change. A bounded change can omit the plan.
4. To approve the latest proposal, a maintainer adds the implementation
   label. A comment before it can narrow the scope, in any words. To ask for
   changes, comment on the issue and add the triage or planning label for a
   new proposal. If the requirements changed after the proposal, the session
   asks instead of implementing.
5. Read the `Factory implementation` comment on the issue. Check the PR
   link, branch, full head SHA and the proposal it implements. The PR
   event starts independent review and verification.
6. For a revision, say what to change in PR comments or a review, in your
   own words, and add the revision label. One push requests both checks again.
   A human must compare the latest reports and CI results before merge.
7. Read both observers' run summaries for failures. At 07:15 UTC, the issue
   observer checks for delays and unresolved `Factory publication failed`
   comments. After a partial write, check the last confirmed result before
   a manual retry.
   Each worker removes its label when it finishes or stops, and a stopped
   worker says why in a comment. To retry, add the label again after the
   last run ended. Label removal cannot cancel a run.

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

Review and verification check the full PR diff. Compare the merge base
with the current head even if the last commit is empty. Check that both
reports give the current head SHA.

Review, verification and revision find the issue through that comment.
An open event can arrive before the comment, so the workers check again
after a short wait, then fall back to the issue that GitHub links to the
PR. If they still cannot tell which issue or proposal the PR implements,
they ask in one PR comment instead of stopping silently. They skip PRs
that are not from the factory without a comment.

A completed run can lack a draft PR. If the PR is missing, read the issue
comments and the run summary. Check the remote branch for the commit.
A local commit gives no proof of a push. Search for an existing PR before
you request more work. The daily scan covers at most 20 issues and 20 PRs.
