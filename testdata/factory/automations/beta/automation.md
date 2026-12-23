---
displayName: Beta
stage: second
enabled: true
triggers:
  - provider: github
    event: automation_completed
    filter: {automation_ids: [alpha]}
---
