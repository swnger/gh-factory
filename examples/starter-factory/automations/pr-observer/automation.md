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
What did the failed Review leave unfinished? If the affected PR is unclear, say so.
