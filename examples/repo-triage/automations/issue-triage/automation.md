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
In a short issue comment, classify the request as `bug`, `enhancement` or `docs` and recommend a next step.
