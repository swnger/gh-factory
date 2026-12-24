Update the PR linked to the issue, or open a draft if there isn't one.

Publish once per pending request, only with passing checks and no competing writer.

Reserve each of two automatic revisions just before pushing: `factory:revision-1`, then `factory:revision-2`. Failed pushes count. `factory:needs-human` pauses automatic revisions. Maintainer requests take priority without using or resetting rounds.

After publishing, remove only `factory:ready` from the issue or `factory:revise` from the PR. Temporary labels can trigger paid runs.

In the run summary, link the published change for Review or explain why nothing was published.
