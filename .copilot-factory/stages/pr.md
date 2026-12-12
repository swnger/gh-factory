## Verify the issue and approval before you start work

Read the current PR. Require an open PR by the Copilot coding agent.
The head and base must belong to the same repository. Require a non-default
head branch that starts with copilot/task-. Record the exact PR URL, branch,
full base SHA and full head SHA. Stop on a stale event.

Search issues in this repository with github/search_issues. Use is:issue
and in:comments with "Factory implementation" and the exact PR URL.
If GitHub links an issue directly, also read its comments.
Read the matching comments with github/issue_read. A PR can open before
the comment appears. On an open event with no match, repeat the read
after 15 seconds and again after 30 seconds. Do not start another run.

Require one comment that starts with "Factory implementation" from the
Copilot app on one issue. Check the author from GitHub metadata. Count
the same comment URL only once. Match the complete PR URL and branch.
Verify the original head SHA against the current head. For a later revision,
verify that the original commit is an ancestor of the current head on this
PR. Compare full SHAs.

Follow the comment links to the maintainer approval and approved proposal
on that issue. Verify that a human maintainer with write access posted
APPROVED with a link to the current bounded scope or plan. Stop if a later
decision or a change to the requirements invalidates that approval.
The PR description can change. A missing issue line is acceptable.
If a factory issue line or a GitHub closing link exists, it must agree
with the verified issue. Neither can authorize work.

Stop without writing if evidence is missing, conflicting or stale, or
if more than one handoff matches. Report the reason in the run summary.
Before each write, check the handoff, approval and current PR head again.
If the base SHA changed, stop and report the change in the run summary.
