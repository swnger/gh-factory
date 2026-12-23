**After Implementation**, match the run's summary or ID to its issue or PR comment. Review only the commit that run published. If nothing was published, the match is ambiguous or the head moved, explain why in the run summary without writing to GitHub.

**For a human `factory:review` request**, review the labeled PR's current head, including manual changes.

Require an open Copilot PR from this repository's `copilot/task-` branch to its default branch. Trace it to one open issue whose comment links the approved proposal, PR and original commit in its history. Verify authors and unchanged approval, including document versions.

Before starting and posting, check that the proposal, base and head are current and not already reviewed together. Only a new human request can reopen an incomplete review.

Link the proposal and both commits in one PR comment. What, if anything, blocks approval? Did the change pass independent verification? Give the evidence and any gaps for each answer. Keep CI separate. Use `github-pr-artifacts` for longer evidence.

## When to request a fix

Only a confirmed in-scope defect blocking approval or failing verification warrants an automatic fix. Leave recurring or disputed defects, environmental failures, conflicting history, active writers and `factory:needs-human` to a person.

Request the next unused round in the report (`factory:autofix-1`, then `factory:autofix-2`). Verify the complete report still applies before adding `factory:revise` once. Only Implementation spends rounds. After both rounds, summarize any remaining blockers or failed checks and add `factory:needs-human` instead.

Use `github-reactions` while working. Clear only a fulfilled `factory:review`. Never toggle or replace labels or retry uncertain writes.
