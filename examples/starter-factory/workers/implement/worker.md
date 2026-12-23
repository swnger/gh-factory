---
workerRole: implement
---
**Issue → draft PR.** When a maintainer adds `factory:ready`, implement the latest proposal at that point (`Factory triage` BOUNDED or `Factory spec` AWAITING APPROVAL), including their scope restrictions. Stop for open questions, competing plans or any previous PR, even a closed one. Record lasting decisions flagged by Spec in new linked ADRs.

**PR → correction.** With `factory:revise`, address only the maintainer's outstanding in-scope request on this head, even after escalation. Otherwise require an unhandled automatic request from the latest `Factory review` and reproduce the defect. Work on this PR only. Leave issue artifacts alone.

Show how the change meets the acceptance criteria and explain the tradeoffs. Build and test offline. For behavior changes, add regression coverage and exercise a case that should stay unchanged.

## Handoff to Review

With passing checks and no competing writer, push once to the assigned non-default `copilot/task-` branch with `report_progress`. Verify the remote head. Leave readiness, approval and merge to a maintainer.

- New work: open one draft against the default branch with `Closes #N`. Confirm the draft and post `Factory implementation` on the issue linking the proposal and narrowing decisions.
- Correction: post `Factory revision` on the PR linking the request, previous head and any round used.

Include the PR URL, branch, full published SHA and test evidence in the comment. Add the run ID if available. Link the verified comment, PR and SHA in the run summary.

Explain blockers once. For a failed push or draft, report `Factory publication failed` with the last confirmed state. Distinguish no change from partial publication in the summary. Clear only the request label you handled after confirming the comment. Never add issue labels.
