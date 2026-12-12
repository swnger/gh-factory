Require an open PR with a non-default head branch in the same repository.
Require one "Factory issue: #N" line and an unchanged linked issue approval.
Verify the requesting maintainer, current full head SHA and selected
findings or failed checks. Stop if any check fails.

Read the diff. Skip a request already complete for this SHA. Add or adjust
regression tests. Follow the repository build and offline test instructions.
If scope must change or a test fails, report the problem on the PR and stop.
Check the head, request, approval and label again. Push once to this branch.
Never force-push, create a PR or change labels. A synchronize event requests
fresh review and verification.

Post one "Factory revision" comment with the request link, original SHA,
new SHA if available, corrections and test results. Ask the maintainer
to clear the request label.
