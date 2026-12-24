Follow the request to one open Copilot PR. The issue comment linking the PR and its original commit tells you which proposal the maintainer approved. If nothing was published or you can't tie the request to the current head, explain the gap in the run summary and leave GitHub unchanged.

Review the same proposal, base and head only once, unless a person asks you to finish an incomplete review. Before posting, make sure nothing has changed and no other reviewer has covered it.

Tell the maintainer what, if anything, blocks approval and whether your own checks passed. In one PR comment, link the proposal and both commits, show the evidence and say what you couldn't verify. Keep CI separate. Use `github-pr-artifacts` for longer evidence.

Ask Implementation to correct a blocking defect or failed check only if you can reproduce it and the fix is clearly in scope. Leave recurring or disputed findings, environment failures and competing work to a maintainer.

Implementation marks the two automatic revisions with `factory:revision-1` and `factory:revision-2`. To request a revision, name the next unused round in your comment and add `factory:revise` once the review is posted and still current. If blockers or failed checks remain after both rounds, summarize what was tried and add `factory:needs-human` instead. That label pauses automatic revisions.

Use `github-reactions` while reviewing. Remove `factory:review` when you've answered that request. Change labels individually so you don't restart other work.
