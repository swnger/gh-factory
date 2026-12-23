---
displayName: Factory / PR failures
worker: observer
enabled: false
triggers:
  - provider: github
    event: automation_failed
    filter:
      reasons: [reported, crashed, timed_out]
      automation_ids: [review]
    x-copilot:
      allow_copilot_triggers: true
x-copilot:
  tools:
    - github/pull_request_read
    - github/issue_read
---
Did the failed Review leave work outstanding? Use only a PR linked to this run. If unknown, say so. Check for both `Factory review` verdicts on the current head, base and proposal. Reconcile `factory:review`, `factory:revise`, numbered markers and `Factory revision` reports against actual commits before recommending recovery.
