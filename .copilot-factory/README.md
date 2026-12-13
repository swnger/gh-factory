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
| `factory:ready` | Issue | A human maintainer must approve the current scope or plan first. |
| `factory:revise` | PR | A human maintainer must specify the full current SHA and the findings to correct. |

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
gh factory generate foreman --output-dir preview/foreman
gh factory generate foreman
gh factory generate foreman --check
gh factory validate --live
gh factory plan
```

Read the diff of `prompts/` to see what each session reads. Apply refuses
when those files differ from the source. Review the preview before you
generate the repository skill.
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
4. A maintainer posts APPROVED with the current proposal link or REVISE with
   feedback. After APPROVED, a maintainer adds the implementation label. The
   session checks the approval comment because it cannot see who added the
   label. After REVISE, add the triage or planning label for a new proposal.
   Remove the label after the run. Get a new decision if the requirements change.
5. Read the `Factory implementation` comment on the issue. Check the PR
   link, branch, full head SHA, approval and approved proposal. The PR
   event starts independent review and verification.
6. For a revision, post the full head SHA and selected findings. Add the
   revision label. Remove it after the run. One push requests both checks again.
   A human must compare the latest reports and CI results before merge.
7. Read both observers' run summaries for failures. At 07:15 UTC, the issue
   observer checks for delays and unresolved `Factory publication failed`
   comments. After a partial write, check the last confirmed result before
   a manual retry.
   Never toggle a label to retry. Label removal cannot cancel a run.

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

Review, verification and revision use the issue comment. They check the
original commit against the PR history after each revision. An open event
can arrive before the comment. The workers check again after a short wait.
If the evidence is missing or ambiguous, they stop without a write.
Check the run summaries for the cause of a missing report.

A completed run can lack a draft PR. If the PR is missing, read the issue
comments and the run summary. Check the remote branch for the commit.
A local commit gives no proof of a push. Search for an existing PR before
you request more work. The daily scan covers at most 20 issues and 20 PRs.
