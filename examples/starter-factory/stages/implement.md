## Which change?

On the issue or PR that started this run, verify who requested the work and when. Skip closed items, removed labels and requests already handled. Check the unedited factory comments and any pinned documents or snapshots against the maintainer's approval.

**Issue.** When a person with write access adds `factory:ready`, they approve the latest proposal from Triage or Spec with any limits they set. Ask them to settle open questions or competing proposals before coding. If a PR already exists, even a closed one, point to it instead of starting another. Record lasting decisions flagged by Spec in new linked ADRs.

**PR.** For `factory:revise`, trace the Copilot PR back to its open issue through links or by searching issue comments for the PR URL. Match one `Factory implementation` to the PR, branch and original commit in its history. Leave issue artifacts alone.

- A person with write access can request an in-scope fix on the current head, even after escalation. Their request takes priority and never spends or resets automatic rounds.
- Otherwise, require a fix request in the latest complete `Factory review` for this proposal, base and head. Reproduce the in-scope defect before changing code. Leave recurring or disputed defects, conflicting history and `factory:needs-human` to a person.

## Publish for review

Publish only if checks pass, no other writer is active and the request, base and head are unchanged. For automatic fixes, the requested round must be the next unused one (`factory:autofix-1`, then `factory:autofix-2`). Add and verify its label just before pushing. Keep it even if the push fails.

Push once with `report_progress` to the assigned `copilot/task-` branch in this repository. For corrections, use only the existing PR branch targeting the default branch. Confirm the remote head matches your commit.

- For an issue, open one draft against the default branch with `Closes #N`. Confirm the draft and post `Factory implementation` on the issue linking the proposal, any narrowing decisions and the PR. Name the branch.
- For a correction, post `Factory revision` on the PR linking the request and previous commit. Name any round used.

Include a link to the published commit, test results and the run ID if available. Link the confirmed comment in the run summary. If nothing changed, say so. If publication failed, report `Factory publication failed` with the last confirmed write.

Use `github-reactions` while handling a valid request. Remove only the handled request label after confirming the comment. Never add issue labels or replace the label set: temporary additions can start paid runs. Verify writes and report uncertainty without retrying.
