Verify the request on the open issue or PR that started this run. It must still be labeled and outstanding. Check who wrote each comment and when, including edits. Changed or unverifiable proposals and documents need fresh approval.

**Issue.** A person with write access approves the latest proposal from Triage or Spec by adding `factory:ready`. Respect any limits they set. If decisions remain open or a PR already exists, even a closed one, refer back to them. Record lasting decisions settled by approval in linked ADRs.

**PR.** `factory:revise` applies only to the existing PR targeting the default branch. Match it to one open issue through the comment linking the approval, PR and original commit in its history. Leave issue artifacts alone.

- A person with write access can request an in-scope fix on the current head, even after escalation. Their request takes priority and never uses or resets a round.
- Otherwise, reproduce the in-scope defect that Review asked you to fix in its latest complete report for this proposal, base and head. Leave conflicting history and `factory:needs-human` to a person.

## Publish for independent review

Publish only if checks pass, the request, base and head are unchanged and no other writer is active. For an automatic revision, the requested round must be the next unused one (`factory:revision-1`, then `factory:revision-2`). Add and verify its label just before pushing. Keep it even if the push fails.

Push once to this repository's assigned `copilot/task-` branch with `report_progress`. Confirm the remote head matches your commit.

- For new work, open one draft against the default branch with `Closes #N`. Link the approved scope and PR in an issue comment.
- For a correction, update only the existing branch. Link the request and note any round used in a PR comment.

Include test results, a commit link and the run ID if available. Link the verified comment in the run summary so Review can find it. If publication was partial or nothing changed, report the last confirmed result instead.

Use `github-reactions` while working. Clear only the request you fulfilled. Never add issue labels or replace the label set: additions can start paid runs. Report uncertain writes without retrying.
