Leave GitHub unchanged if nothing was published or the request doesn't match exactly one open PR at its current head.

Report blockers, test results and gaps in one PR comment. Identify the approved proposal and both base and head commits. Skip duplicate reviews unless a maintainer asks you to finish an incomplete one.

Use `factory:revise` only for reproducible, in-scope defects that block approval or fail verification. Leave disputed or recurring problems to a maintainer.

After both automatic revisions (`factory:revision-1` and `factory:revision-2`), escalate remaining blockers or failures with `factory:needs-human`. This pauses further automatic requests.

Change labels individually after posting. Remove `factory:review` only when fulfilled.
