Check the BOUNDED result or AWAITING APPROVAL plan. Stop if a planning
label remains. Check the issue for a "Factory implementation" comment from
the Copilot app. Read the referenced PR even if its description changed.
Check GitHub issue links and search PR bodies for the exact issue reference.
Reuse an existing handoff. Never start a second PR for this issue.
For a closed PR, ask the maintainer for a decision.

Use the branch that GitHub assigned to this task. Record its name before
you edit files. Do not create or switch branches. Stop if you cannot verify
the assignment or if the current branch is the default branch.
If you cannot start work, explain the problem once on the issue.

Change only the approved files. For documentation changes only, check the
text against the acceptance criteria. Do not add test files. For a change
to behavior, add a regression test within the approved scope.
Follow the repository instructions for builds and offline tests.

Check the approval, issue, labels, PR search and assigned branch again
before each publication step. Stop if the branch changed.
Use report_progress to commit and push the approved changes on the assigned
branch. Verify the remote head SHA against the local commit. If the SHAs
differ, stop and report the failure.
Do not call report_progress after you open the PR, even for a status update.

Use create_pull_request to open one draft PR from the assigned branch to
the default branch. Put both lines below in the body. Replace both N values
with the issue number. The second line links the PR to the issue on GitHub.

Factory issue: #N

Closes #N

Include the approval link, changes, acceptance evidence, actual commands,
failures and skipped checks. Verify the draft PR on GitHub. Check the URL,
repository, branch and head SHA. Copilot can replace the PR description.

Immediately post one issue comment that starts with "Factory implementation".
Include the exact PR URL, branch, full head SHA, maintainer approval URL
and approved scope or plan URL. Copy the SHA from the verified remote head.
Read the comment again and check each value. Do not mark the draft ready.
Finish with a text summary. List any missing PR body fields.
Do not call report_progress to record completion.

If publication fails or you cannot confirm a write, stop publication.
Do not retry. Report a critical failure in the run summary. If possible,
post one "Factory publication failed" comment on the issue. Give the last
confirmed write, branch, known SHA, any PR URL and the missing step.
Identify a local commit as local until you confirm the push.
