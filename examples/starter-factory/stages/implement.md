Open one draft PR for the proposal as it stood when a maintainer added `factory:ready`. Changed or unverifiable scope needs fresh approval.

With `factory:revise`, update only the existing PR branch. The current head needs a revision request from a maintainer or a reproducible defect reported by Review. Leave issue artifacts unchanged.

Reserve automatic revisions just before pushing with `factory:revision-1`, then `factory:revision-2`. Failed pushes still count. `factory:needs-human` pauses automatic revisions. Human requests take priority and never spend or reset rounds.

Publish once per pending request, only with passing checks and no competing writer. Include the approved scope, PR, verified remote commit and test results in the issue or PR comment. Give Review the comment link in the run summary, or explain what didn't publish.

Clear only fulfilled requests. Never add issue labels or replace the label set.
