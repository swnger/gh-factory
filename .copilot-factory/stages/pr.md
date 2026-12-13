## PR checks

Do these checks first.

1. Read the PR. Ignore it and stop without writing unless it is open and opened by the Copilot coding agent, with head and base in the same repository and a non-default head branch that starts with copilot/task-. Record the exact PR URL, the branch, and the full base SHA and full head SHA. If the event names an older head than the current one, stop without writing: the newer head starts its own session.
2. Find the issue. Search issues in this repository with github/search_issues, using is:issue and in:comments with "Factory implementation" and the exact PR URL. A new PR can open before that comment appears: on an open event with no match, repeat the search after 15 seconds and again after 30 seconds. If there is still no match, use the issue that GitHub links to the PR, and then a "Factory issue" line or closing reference in the PR description. The description is only a hint, because Copilot can rewrite it.
3. Read the issue: the "Factory implementation" comment if there is one, the proposal it names or else the latest triage result marked BOUNDED or plan marked AWAITING APPROVAL, and any maintainer comment that narrows it. The handoff comment's original head SHA should be the current head or, after a revision, an ancestor of it on this PR.
4. If you cannot tell which issue or proposal the PR implements, or the sources disagree, post one PR comment that says what you found and what a maintainer should link or correct, and stop. Do not post the same question again for the same head.
5. If the requirements on the issue changed after the proposal, say so in your report. It does not stop the check.

When you read the PR again before a write, stop if the base SHA changed or someone else pushed a new head.

Your report ends this path, so start no other stage.
