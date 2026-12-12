---
worker: assistant
displayName: Issue Triage
enabled: true
triggers:
  - provider: github
    event: issue_opened
    filter:
      query: "is:open no:label"
    x-copilot:
      write_scope: trigger
      allow_copilot_triggers: false
x-copilot:
  continuous_history: false
  tools:
    - github/get_file_contents
    - github/issue_read
    - github/add_issue_comment
---

Inspect the newly opened issue, classify it as `bug`, `enhancement`, or `docs`,
and leave a concise triage comment with suggested next steps.
