## Issue approval

Act only when a person with write access adds "factory:ready" to an open issue. Ignore manual runs, Copilot events and requests whose label is gone or superseded. They authorize no writes.

The label approves the latest proposal at the time of the event. Require an unedited comment from the Copilot app posted before approval. A maintainer can narrow it in their own words before approval. Verify authors and timing from GitHub metadata. Require one clear choice:

- Factory triage, BOUNDED: "Do you approve this change without a separate spec?"
- Factory spec, AWAITING APPROVAL: "Do you approve this exact proposal for implementation?"

Check before editing and again before publication:

- The same request, proposal and scope still hold. Stop for unresolved questions, pending planning, competing proposals without a clear selection, withdrawal or changed requirements in the issue or conversation.
- Every included issue artifact matches its approved version or the entire text of its snapshot. A comment alone can be the proposal. Missing, changed or unverifiable documents need a new proposal and approval.
- No earlier PR exists. Check Copilot's "Factory implementation" comments, GitHub issue links and PR bodies, including closed PRs. Link an existing PR and stop. If closed, ask the maintainer how to proceed.
- GitHub assigned this task the current non-default `copilot/task-` branch. Record its name and stay on it.

Only if Spec flagged a lasting choice settled by this approval, use `github-issue-artifacts` to record it as an ADR linked to the proposal. Reuse a matching record or create and verify a new one. Never edit an existing document. Stop if you cannot verify the record.

## Publish one draft

1. Commit and push once with `report_progress`. Require the remote head SHA to match your local commit before going further.
2. Use `create_pull_request` to open one draft from the assigned branch to the default branch. Start the draft body with these lines, replacing N with the issue number:

```text
Factory issue: #N
Closes #N
```

Include the proposal link, changes, acceptance evidence, commands and failed or skipped checks. Verify the draft's URL, repository, branch and head SHA on GitHub.

3. Post one issue comment starting with `Factory implementation` on its own line. Include the exact PR URL, branch, full head SHA, proposal comment URL and links to any narrowing decisions. Link any ADR separately as a record. Read back every field: PR workers use this comment as the approval record.

For a current request blocked before publication, explain why and ask for the next decision in one issue comment. If the push or PR creation fails or is uncertain, stop publishing the draft. Post one issue comment starting with `Factory publication failed` on its own line. Give the last confirmed write, branch, known SHA, any PR URL and missing step.

Only after confirming the handoff, stop or recovery comment, remove "factory:ready" if it still belongs to this request. Leave superseded requests untouched. Finish in text, noting any missing PR fields. Never call `report_progress` again, even to record completion.
