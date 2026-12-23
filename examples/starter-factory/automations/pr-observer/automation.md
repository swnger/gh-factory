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
Did the failed Review leave work outstanding on the linked PR? Check whether the current change has an independent review and verification, and whether any correction took effect. If the run doesn't identify a PR, say so.
