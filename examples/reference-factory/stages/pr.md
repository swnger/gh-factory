## PR checks for both Review and Autofix

Check these before acting. Recheck the issue and PR before each write. Stop on changes to scope, approval, base or head, or if the PR closes. After your own confirmed push use the new head.

**Target.** Require an open Copilot coding agent PR from a non-default `copilot/task-` branch to the default branch of the same repository. Record the exact PR URL, branch, full base SHA and full head SHA. Ignore other PRs and stale events without writing. Only a successful, complete `github/pull_request_read` (`get`) with no `labels` field means no labels. Failed or partial reads leave state unknown.

**Approval.** Search this repository with `github/search_issues`, `is:issue in:comments`, "Factory implementation" and the exact PR URL. On PR open, retry a missing result after 15 and 30 seconds. Then check GitHub's linked issue and any `Factory issue` or closing reference. Copilot can rewrite the PR description. Use it only to locate the handoff.

Require one open issue with a unique unedited `Factory implementation` comment from the Copilot app. Match the URL and branch. The original head SHA must equal or be an ancestor of this head. Read the linked unedited factory proposal and any narrowing decisions by maintainers. Verify authors from GitHub metadata. Compare every included issue artifact with its approved version or the entire text of its snapshot. Later ADRs cannot change scope. Use PR artifacts only for their associated commit.

This verified handoff proves approval. Implementation removes the label; the proposal can still say AWAITING APPROVAL. Do not require a second decision or substitute a newer proposal. If the handoff or scope cannot be verified, sources conflict, approval was withdrawn or requirements changed, ask for correction once per head in a PR comment and stop.

**Revision history.** Read all pages of commits and comments since the handoff. Match revisions to unedited `Factory revision` reports from the Copilot app, request links and old/new SHAs. After a recent push, recheck after 15 and 30 seconds for a missing report or label cleanup. Missing history is unknown, never zero.

Round markers in order: `factory:autofix-1`, `factory:autofix-2`.

Each reservation spends one round even if the push fails. Never remove, reuse or invent markers. Manual revisions neither spend nor reset rounds. Before requesting or starting a revision require one marker per confirmed automatic revision in order, without gaps. If history or labels are incomplete or inconsistent, or a previous write other than a reaction is uncertain, Review reports both verdicts without requesting fixes or changing labels. Autofix leaves the request for a maintainer without pushing.

**Automatic request.** Only a current `Factory review` can request one. Require an unused round, no `factory:needs-human`, and confirmed in-scope implementation defects only. Exclude recurring, disputed, ambiguous or environmental problems and CI status alone. The verdict pair must be CHANGES REQUESTED + PASS, CHANGES REQUESTED + FAIL or NO BLOCKERS + FAIL. The report names the first unused marker and ends with `Request: factory:autofix`. Only the writer reserves a marker.
