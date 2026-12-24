Stop and explain why in the run summary if there's nothing to review, the request is ambiguous or the PR head has moved.

In one PR comment, explain any blockers, what passed and what you couldn't verify. Skip duplicate reviews unless a maintainer asks you to finish an incomplete one.

Use `factory:revise` only for reproducible, in-scope defects that block approval or fail verification. Leave disputed or recurring problems to a maintainer.

After both automatic revisions (`factory:revision-1` and `factory:revision-2`), escalate remaining blockers or failures with `factory:needs-human`. This pauses further automatic requests.

Change labels individually after posting. Remove `factory:review` only when fulfilled.
