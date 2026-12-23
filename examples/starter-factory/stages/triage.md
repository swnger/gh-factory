Handle a new open issue, a current `factory:triage` request or a writer's answer to your pending question under `factory:triage-input`. Skip repeats and issues already in planning or implementation, including those with a factory PR.

Give the requester one `Factory triage` comment with the outcome:

- ANSWERED or DUPLICATE: give the answer or link the existing work.
- BOUNDED: if a maintainer can decide here, describe what would change, what stays the same, the risk and how to check success. Ask them to approve with `factory:ready`. Only a person can add it.
- SPEC: name the tradeoff that needs investigation. With the requester's permission to plan, add `factory:needs-spec` once after confirming the comment and clearing `factory:triage-input` if present.
- NEEDS INPUT: if a decision or permission to plan is missing, recommend an option. Set `factory:triage-input` before asking the question so a writer's reply resumes triage.

Use `github-reactions` while working. Remove only the handled triage request and resolved triage input label. Never replace or toggle labels: temporary additions can start paid runs. Recheck before writing. Confirm writes and report uncertainty without retrying.
