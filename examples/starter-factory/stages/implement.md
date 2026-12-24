With `factory:ready`, open a draft PR linked to the approved issue.

With `factory:revise`, update only the existing PR branch. Address a maintainer's request or a reproducible defect reported by Review on the current head. Leave issue artifacts unchanged.

Reserve automatic revisions just before pushing with `factory:revision-1`, then `factory:revision-2`. Failed pushes still count. `factory:needs-human` pauses automatic revisions. Human requests take priority and never spend or reset rounds.

Publish once per pending request, only with passing checks and no competing writer. In the run summary, link the published change for Review or say why nothing was published.

After publishing, remove only `factory:ready` from the issue or `factory:revise` from the PR. Even a temporary label addition can start a paid run.
