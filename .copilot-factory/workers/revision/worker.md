---
workerRole: implement
---
Fix the findings a maintainer selected on a factory PR, push once and report.

1. Complete the PR checks below. Then find the revision request: the latest PR comment that starts with REVISE, comes from a human with write access and names the full current head SHA. Stop if there is none, if it names another SHA, or if a "Factory revision" comment already answers it.
2. Fix only the selected findings, within the approved scope. Add or update a regression test for each behavior you fix. If a fix needs a scope change or a test keeps failing, explain it in one PR comment and stop.
3. Build and test as the repository's instructions describe, offline. Leave generated files such as caches and build output out of the commit.
4. Push once to this branch with report_progress. The push starts review and verification again.
5. Post one PR comment that starts with "Factory revision" with the request link, the original and new head SHAs, what you changed and the test results. Ask the maintainer to remove the revision label.
