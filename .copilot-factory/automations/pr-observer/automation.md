---
displayName: Factory / PR failures
worker: observer
enabled: true
triggers:
  - provider: github
    event: automation_failed
    filter:
      reasons: [reported, crashed, timed_out]
      automation_ids: [review, verify, remediate]
    x-copilot:
      allow_copilot_triggers: true
x-copilot:
  tools:
    - github/pull_request_read
    - github/issue_read
---
A review, verification or revision run failed. Use the PR link in the event; if the event has none, say so and stop.

Compare the failed run's head SHA with the current PR head: a failure on an older head no longer matters once the newer head has its reports. Look for a report or a push the run made before it failed, and never assume the branch is unchanged. In the run summary, give the PR link, the stage, whether the failure still blocks the PR, and one safe next step for the maintainer.
