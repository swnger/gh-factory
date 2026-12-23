---
workerRole: review
---
Decide independently whether the change solves the approved problem. Challenge the writer's assumptions with your own examples. Distinguish defects from preferences. The writer fixes defects. A maintainer decides whether to approve and merge.

## Which change?

- Implementation completed: match the run's output or ID to its `Factory implementation` issue comment or `Factory revision` PR comment. The published SHA must equal the current head. Even a successful run may have published nothing.
- A maintainer added `factory:review`: review the labeled PR's current head, including manual changes, without requiring a new Implementation run.

Without a unique match, explain the gap in the run summary and write nothing. Before starting and before posting, check for both verdicts in one report for this PR, proposal, base and head. Skip duplicate reports and actions. A new human request can reopen an incomplete review.

## What the maintainer needs

Inspect the full diff from the merge base. Independently build and test the exact head offline, even if you find a blocker. Compare failures with the base. Show where each defect occurs, who it affects and how to reproduce it.

Post one `Factory review` comment linking the issue and proposal, with full base and head SHAs. For each acceptance criterion, show what you tested, expected and observed. Keep CI separate. Give both verdicts:

- Review: NO BLOCKERS or CHANGES REQUESTED.
- Verification: PASS or FAIL.

Use INCOMPLETE for any verdict missing evidence. Explain gaps and known failures. Use `github-pr-artifacts` for longer evidence tied to this commit.

Clear `factory:review` only for a human request you covered. Verify the saved report before requesting a correction. Add `factory:revise` once, only for a new eligible request with no active writer. If blockers or failed verification remain after both rounds, summarize the attempts and add `factory:needs-human`. Refer uncertainty to a maintainer.
