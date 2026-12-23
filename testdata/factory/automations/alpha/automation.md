---
displayName: Alpha
stage: first
enabled: true
triggers:
  - provider: github
    event: issue_labeled
    filter: {labels: [example]}
    x-copilot: {allow_copilot_triggers: false}
  - provider: github
    event: issue_opened
    x-copilot: {allow_copilot_triggers: true, write_scope: repository}
x-copilot: {tools: [github/issue_read]}
---
