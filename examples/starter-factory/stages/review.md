## Which PR needs review?

- After Implementation, follow the run summary or match the run ID to one `Factory implementation` issue comment or `Factory revision` PR comment. Its published commit must still be the PR head. A successful run may have published nothing.
- When a person with write access requests `factory:review`, review the labeled PR's current head, including manual changes.

Require an open Copilot PR from a `copilot/task-` branch in this repository to its default branch. Follow issue links or search issue comments for the PR URL. Match the original `Factory implementation` on the open issue to the PR, branch and commit history. Verify authors, unedited factory comments and the approved proposal, including pinned documents or snapshots.

Without a unique match, explain the gap in the run summary and write nothing. Before starting and before posting, check that the base and head still match and no report already covers this PR, proposal and commit pair. A new human request can reopen an incomplete review.

## What should the maintainer know?

Post one `Factory review` comment linking the issue, proposal and exact base and head commits. For each acceptance criterion, compare expected and observed behavior. Keep CI separate. Use `github-pr-artifacts` for longer evidence. Give both verdicts:

- Review: NO BLOCKERS or CHANGES REQUESTED.
- Verification: PASS or FAIL.

Use INCOMPLETE for any verdict missing evidence and explain the gap.

## Who should act next?

Request a correction only for a confirmed in-scope defect that blocks approval or fails verification. Leave recurring or disputed defects, environmental failures, inconsistent history, `factory:needs-human` and competing requests or writers to a person.

Name the fix and next unused round in the report (`factory:autofix-1`, then `factory:autofix-2`). Verify the complete report still applies before adding `factory:revise` once. Only Implementation spends a round. If blockers or failed verification remain after both rounds, summarize the attempts and add `factory:needs-human` instead.

Use `github-reactions` while reviewing. Clear `factory:review` only for a human request you covered. Never replace or toggle labels: temporary additions can start paid runs. Verify writes and report uncertainty without retrying.
