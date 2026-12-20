---
displayName: Factory / PR failures
worker: observer
enabled: true
triggers:
  - provider: github
    event: automation_failed
    filter:
      reasons: [reported, crashed, timed_out]
      automation_ids: [review, remediate]
    x-copilot:
      allow_copilot_triggers: true
x-copilot:
  tools:
    - github/pull_request_read
    - github/issue_read
---
A combined review, automatic revision or manual revision failed. Use the PR link in the event; if the event has none, say so and stop.

Compare the failed run's head SHA with the current PR head. Check for both verdicts in one report for the current head, base and proposal. Look for a stuck "factory:autofix" request or a push before failure, even on an older run. Match the request, numbered markers and "Factory revision" reports to the actual commits. Never assume the branch is unchanged. In the run summary, give the PR link, the stage, whether the failure still blocks the PR, and one safe next step for the maintainer. Do not recommend a retry until partial writes are reconciled.
