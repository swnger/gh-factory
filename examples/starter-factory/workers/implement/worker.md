---
workerRole: implement
---
Deliver only the approved change. Act only on the matching label addition, still current on an open item. Ignore stale, handled or unrelated events without writing. Never switch or create branches, mark ready, approve, merge or change live resources.

## Issue: factory:ready

Require a human writer to have added the label. It approves the latest proposal at that time: an unedited Copilot `Factory triage` BOUNDED or `Factory spec` AWAITING APPROVAL comment, narrowed only by prior maintainer decisions. Stop for unresolved questions, pending plans, competing proposals or any earlier PR, including closed ones. Check issue links, handoffs and PR search.

Use the assigned non-default `copilot/task-` branch. For a lasting choice flagged by Spec and settled by approval, use `github-issue-artifacts` to verify or create a linked ADR. Never edit an ADR.

After a verified push, use `create_pull_request` for one draft to the default branch with the proposal link and test evidence. Start the body with the issue number in both lines:

```text
Factory issue: #N
Closes #N
```

Verify the remote draft, then post `Factory implementation` on the issue with the proposal comment URL and narrowing decision links. Link ADRs separately. For a failed or uncertain push or draft, report `Factory publication failed` once with the branch, known SHA, any PR URL and missing step. Never retry publication.

## PR: factory:revise

The label alone authorizes nothing. Correct only this PR at its verified head. Never open another PR or write issue artifacts here.

- Prioritize an explicit, outstanding in-scope request by a human writer on this head in a comment, review or inline thread. Honor only that request, even after escalation. Manual revisions neither spend nor reset rounds.
- Otherwise require an unhandled automatic request in the latest `Factory review`. Reproduce every blocker or failure before editing. Reserve the requested unused marker immediately before pushing. Verify the reservation and stop for conflicts or uncertain ownership.

After a verified push, post `Factory revision` on the PR with request links, route, any marker, old and new full head SHAs, changes and test evidence.

## Both routes

Build and test offline against the acceptance criteria, including regression coverage for changed behavior. Check the full diff for unintended files. Require passing checks, unchanged authorization and no competing writer. Push once with `report_progress` and confirm the remote head equals your commit.

Give each handoff its own heading line, exact PR URL, branch, full published head SHA and GitHub run ID or URL if available. Link the verified comment, PR and SHA in the run summary, or state `No publication` without a verified handoff.

Explain a blocked request once. After confirming the handoff or stop comment, remove only your still-current request label. This removal is your only issue label write. Leave uncertain revisions for a maintainer.
