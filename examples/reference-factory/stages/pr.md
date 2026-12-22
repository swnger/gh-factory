## PR checks

The "Factory implementation" handoff is the approval record. GitHub starts Implementation only when a person with write access adds the implementation label to the issue. Implementation links the approved proposal in the handoff, then removes the label. A handoff that passes step 3 proves that a maintainer approved the proposal it links. That proposal is never edited, so it still says "AWAITING APPROVAL" and asks for the label after approval. Treat it as approved. Do not ask a maintainer to confirm the approval, and do not look for the label, its event history or an approval comment.

For labels, use `github/pull_request_read` with `get`. A successful, complete response omits `labels` when the PR has none. A failed or partial read leaves label state unknown.

1. Read the PR. Ignore it and stop without writing unless it is open and opened by the Copilot coding agent, with head and base in the same repository, the default branch as base and a non-default head branch that starts with copilot/task-. Record the exact PR URL, the branch, and the full base SHA and full head SHA. If the event names an older head or base, stop without writing.
2. Find the issue. Search issues in this repository with github/search_issues, using is:issue and in:comments with "Factory implementation" and the exact PR URL. A new PR can open before that comment appears: on an open event with no match, repeat the search after 15 seconds and again after 30 seconds. If there is still no match, use the issue that GitHub links to the PR, and then a "Factory issue" line or closing reference in the PR description. The description is only a hint, because Copilot can rewrite it.
3. Require an open issue and a unique unedited "Factory implementation" handoff from the Copilot app matching this PR URL and branch. Require the original head SHA to equal the current head or be its ancestor on this PR. Read the linked unedited factory proposal and any maintainer decisions that narrowed it. Verify the authors from GitHub metadata. Check every included issue artifact against its approved version or full text snapshot. Treat a missing, changed or unverifiable document as a scope conflict. A later ADR cannot change scope. Read relevant PR artifacts as evidence only for their associated commit.
4. If you cannot verify the handoff or scope, the sources disagree, a maintainer withdrew approval or requirements changed after approval, post one PR comment explaining what a maintainer must correct and stop. Do not post the same question again for the same head. Never substitute the PR description, a label or a newer proposal for the handoff.
5. Check all pages of revision history against the branch since the handoff. Match the Copilot app's unedited "Factory revision" comments, request links and old/new commit pairs. If a push just landed, reread after 15 and 30 seconds for its report and request label cleanup before deciding. Never treat missing history as zero.

## Automatic rounds per PR

Round markers in order: `factory:autofix-1`, `factory:autofix-2`.

Each marker spends one round on this PR, even if the push fails. Never remove, reuse or invent a marker. Only `factory:autofix` starts a revision. Manual fixes neither consume nor reset rounds.

Before requesting or starting a revision, match the numbered labels in order, one per confirmed automatic revision, with no gaps. If history is incomplete, labels disagree or a write other than a reaction is uncertain, the reviewer reports both verdicts without requesting fixes and the writer stops for a maintainer without pushing.

For automatic work, use only the first unused marker. If all are used or `factory:needs-human` is present, neither request nor start an automatic fix. A verified manual request still qualifies.

Before each write reread the PR and issue. Stop if the base SHA changed, someone else pushed a new head, the PR closed or the approved scope changed. After your own confirmed push use the new head for subsequent writes.
