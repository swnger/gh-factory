## Before writing

Verify on GitHub that the request is current and unhandled on an open item. Check authors and timing. Maintainers are people with write access. Require unedited factory records and unchanged approval, including pinned documents or snapshots.

Use `github-reactions` only on eligible work. Never replace or toggle labels: temporary additions can start paid runs. Confirm writes and report uncertainty without retrying.

## Existing PRs

Require an open Copilot PR (drafts included) from a `copilot/task-` branch to the default branch in the same repository. Stop if the base or head changes except for your own verified push.

Find the open issue through links or search issue comments for the PR URL. Require one `Factory implementation` linking the proposal, PR, branch and original commit in this head's history. If the revision history is incomplete or conflicts with commits or labels, leave revisions and labels to a maintainer.

## Automatic corrections

Only a complete `Factory review` for this proposal, base and head can request a fix. A confirmed in-scope defect must block approval or fail verification. Recurring or disputed defects, environmental failures, competing requests and `factory:needs-human` require a person.

To request a fix, Review names the next unused round (`factory:autofix-1`, then `factory:autofix-2`) and ends its report with `Request: factory:revise`. Only Implementation reserves a round by adding and verifying its numbered label just before pushing. Keep it even if the push fails. Human requests never spend or reset rounds.
